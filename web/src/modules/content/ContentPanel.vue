<script setup lang="ts">
import { computed, defineAsyncComponent, onBeforeUnmount, onMounted, provide, ref, watch, nextTick } from "vue";
import { useElementBounding, useWindowSize } from "@vueuse/core";
import { toast } from "@/lib/toast";
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRouter } from "vue-router";
import type { DropdownMenuItem, ModalProps, SplitterItem, TableColumn, TabsItem } from "@nuxt/ui";
import UAlert from "@nuxt/ui/components/Alert.vue";
import UButton from "@nuxt/ui/components/Button.vue";
import UCard from "@nuxt/ui/components/Card.vue";
import UDropdownMenu from "@nuxt/ui/components/DropdownMenu.vue";
import UEmpty from "@nuxt/ui/components/Empty.vue";
import UFormField from "@nuxt/ui/components/FormField.vue";
import UInput from "@nuxt/ui/components/Input.vue";
import UModal from "@nuxt/ui/components/Modal.vue";
import USplitter from "@nuxt/ui/components/Splitter.vue";
import UTable from "@nuxt/ui/components/Table.vue";
import UTabs from "@nuxt/ui/components/Tabs.vue";
import { contentPath } from "@/router";
import { useProjectsStore } from "@/modules/projects";
import { previewHref } from "@/core/previewOrigin";
import { BrowserFrame } from "@/components/ui/browser-frame";
import { TooltipProvider } from "reka-ui";
import { errorMessage, readPref, writePref } from "@orso/utils";
import { useDaemon } from "@/core/daemon";
import { useChangesStore } from "@/modules/changes";
import type { Change, ContentCollection, ContentNavNode } from "@/core/types";
import EntryList from "./EntryList.vue";
import MediaLibrary from "./MediaLibrary.vue";
import ContentNavNodes from "./ContentNavNodes.vue";
import { filterEntries } from "./entryList";
import { useEntryView } from "./entryView";
import { humanize } from "./labels";
import FrontmatterForm from "./FrontmatterForm.vue";
import { diffDraft, sameValue } from "./draft";
import { useContentHistoryStore } from "./history/store";
import VersionDiff from "./history/VersionDiff.vue";
import VersionsList from "./history/VersionsList.vue";
import { startingFields } from "./create";
import { filenameId, filenameSpec, patternExtension, primaryKey } from "./filename";
import { entryAssetPath } from "./markdown";
import { mediaAssetPath } from "./media";
import { useContentStore } from "./store";
import { localeItems } from "./translations";
import { DEFAULT_LOCALE, EDITING_LOCALE } from "./editingLocale";
import { IMAGE_REGISTRY } from "./ImageDialog.vue";
import { REFERENCE_ENTRIES } from "./references";
import { canRemoveItem } from "./readonly";
import { useAgentOutboxStore } from "@/modules/chat";
import { askAgentToSetupToolkit } from "./agentRequests";
// Tiptap and CodeMirror load with the first Markdown/MDX entry, not with the app shell.
const MarkdownBodyEditor = defineAsyncComponent(() => import("./MarkdownBodyEditor.vue"));
const props = defineProps<{projectId: string; collection?: string; entry?: string}>();
const store = useContentStore();
const router = useRouter();
const projects = useProjectsStore();
const daemon = useDaemon();
const changes = useChangesStore();
// Images inserted by the form or body editor stay pending in the draft until Save.
provide(IMAGE_REGISTRY, {
  add: image => store.addImage(image),
  resolve: src => resolveImage(src),
  get library() {
    return store.media.length
      ? { projectId: props.projectId, name: store.media[0]!.name }
      : null;
  },
});
provide(REFERENCE_ENTRIES, { entries: collection => store.referenceEntries[collection], load: collection => void store.loadReferenceEntries(collection) });
watch(() => props.projectId, id => void store.open(id), {immediate:true});
// Saving on the live branch waits for a task; which branch that is comes from the Changes store.
watch(() => changes.defaultBranch, branch => { store.liveBranch = branch; }, { immediate: true });
onBeforeRouteLeave(() => store.canLeave());
onBeforeRouteUpdate(() => store.canLeave());
// A save, create, rename or delete the Live site refuses starts a draft named after the entry (no
// naming prompt) and is retried there; a draft that can't start says why and leaves the edit as it
// is. One retry at a time: it sends the whole draft, so a refusal while it runs needs no other.
let startingDraft = false;
watch(() => store.needsChange, async needs => {
  if (!needs || startingDraft) return;
  startingDraft = true;
  try {
    const refused = openForm();
    let draft: Change;
    try { draft = await changes.ensureDraft(draftName()); }
    catch (e) { store.needsChange = false; toast.error("Couldn't start a draft to save on", { description: errorMessage(e) }); return; }
    // Another entry or project may be open by now: what was refused isn't its to repeat.
    if (openForm() === refused) await resume(draft);
  } finally { startingDraft = false; }
});
/** What is open, whichever of the languages kept in its one file is shown. */
const openForm = () => {
  const locale = openEntryCollection.value?.i18n?.scheme === "fields" ? "" : store.entry?.locale;
  return JSON.stringify([store.projectId, store.creating ? store.entry?.collection : entryKey.value, locale]);
};
/** The entry's saved title (a new entry's typed one), else its readable slug. */
function draftName(): string {
  const title = store.creating ? store.draftFields.title : store.entry?.fields?.title;
  return typeof title === "string" && title.trim() ? title.trim() : humanize(store.creation?.slug ?? store.entry?.id ?? "untitled");
}

/**
 * An entry opened on the Live site is saved on the draft a chat message or an upload started
 * since; while this panel starts one itself, its own retry carries the edit.
 */
const movedTo = () => (!startingDraft && store.entry?.branch === changes.defaultBranch ? currentBranch() : undefined);
async function save() {
  try {
    await store.saveDraft(store.creating ? currentBranch() : movedTo());
    showInUrl();
  } catch { /* recorded on the store; the draft stays */ }
}
/** Put what the store shows into the URL, after an action (create, rename, delete) changed it. */
function showInUrl() {
  const e = store.entry;
  void router.replace(contentPath(props.projectId, e?.collection ?? store.selectedCollection, e?.id));
}
/** A singleton's entry is update-only: it cannot be renamed or deleted. */
function removable(collection: string) {
  return !store.collections.find(x => x.name === collection)?.singleton;
}
/** A save, or the create of a new entry, is on its way. */
const saveBusy = computed(() => store.saving || !!store.creation?.busy);
const canRemove = computed(() => {
  const entry = store.entry;
  if (!entry || store.creating || !store.descriptor || store.readOnlyReason || !removable(entry.collection)) return false;
  // Delete acts on the default-language file; a translation's file is not deleted on its own.
  if (translationOpen.value) return false;
  return openEntryCollection.value?.operations?.delete !== false;
});
const openEntryCollection = computed(() => store.collections.find(c => c.name === store.entry?.collection));
/** A translated entry's languages: an existing one opens, a missing one is created from the default. */
const locales = computed(() => (store.entry ? localeItems(store.entry, openEntryCollection.value?.i18n) : []));
const currentLocale = computed(() => locales.value.find(l => l.current));
const localeMenu = computed<DropdownMenuItem[]>(() => {
  const from = locales.value.find(l => l.isDefault)?.label ?? "";
  return locales.value.map(l => ({
    label: l.exists ? `${l.label} ✓` : `${l.label} – create from ${from}`,
    icon: l.current ? "i-hugeicons-tick-02" : undefined,
    disabled: store.saving,
    "data-testid": `content-locale-${l.locale}`,
    "data-exists": String(l.exists),
    onSelect: () => void (l.exists ? store.switchLocale(l.locale) : store.createTranslation(l.locale)),
  }));
});
const previewReady = computed(
  () => projects.projects.find((p) => p.id === props.projectId)?.devserver === "ready",
);
const canOpenInPreview = computed(() => {
  const c = openEntryCollection.value;
  return !!store.entry && c?.hasPreviewPath === true && previewReady.value;
});
/**
 * Split preview: the entry's page on the live preview beside the editor. It reloads after each
 * save, so the frame follows saved edits.
 */
const SPLIT_KEY = "orso.content.splitPreview";
const splitPreview = ref(readPref(SPLIT_KEY) === "1");
watch(splitPreview, on => writePref(SPLIT_KEY, on ? "1" : null));
/** The preview's origin (framed as a browser), and the entry's page on it. */
const splitBase = ref<string | null>(null);
const splitPath = ref<string | null>(null);
const splitError = ref<string | null>(null);
const splitFrame = ref<{ open: (path: string) => void; reload: () => void } | null>(null);
watch(
  () => [splitPreview.value, canOpenInPreview.value, store.entry?.collection, store.entry?.id] as const,
  async ([on, ready, collection, id]) => {
    splitError.value = null;
    if (!on || !ready || !collection || !id) { splitPath.value = null; return; }
    try {
      const [{ path }, access] = await Promise.all([
        daemon.api.resolveContentPreviewPath(props.projectId, collection, id),
        daemon.api.previewAccess(props.projectId),
      ]);
      if (store.entry?.collection !== collection || store.entry?.id !== id) return;
      // No token in the frame's address: the Preview tab (always loaded) already holds the cookie.
      splitBase.value = previewHref(access, daemon.config.value.origin, "/");
      splitPath.value = path;
    } catch (e) {
      splitPath.value = null;
      splitError.value = e instanceof Error ? e.message : "Couldn't open the preview.";
    }
  },
  { immediate: true },
);
/** Open the entry's page in the frame whenever the entry (or the frame) changes. */
watch([splitFrame, splitPath], ([frame, path]) => { if (frame && path) frame.open(path); });
/** A save gives the entry a new hash: reload, since not every dev server reloads on a content file (Next.js). */
watch(() => store.entry && `${store.entry.collection}/${store.entry.id}@${store.entry.hash}`, (now, before) => {
  if (now && before && now !== before && now.split("@")[0] === before.split("@")[0]) splitFrame.value?.reload();
});

const lifecycleOpen = computed({
  // Hidden while waiting for Create Change so the form's prompt is reachable.
  get: () => !!store.lifecycle && !store.needsChange,
  set: open => { if (!open) store.cancelLifecycle(); },
});
const canConfirm = computed(() => {
  const l = store.lifecycle;
  if (!l?.impact || l.busy) return false;
  return !l.impact.references.length;
});
async function confirmLifecycle() { try { await store.confirmLifecycle(); showInUrl(); } catch { /* recorded on the store; the draft stays */ } }
/** The branch the project is on, as the Changes picker knows it. */
const currentBranch = () => changes.active?.branch ?? changes.defaultBranch;
/** The collections sidebar and the editor; panel ids and the auto-save id match the old resizable layout. */
const splitter = ref<{ panelsRef: ({ collapse?: () => void; expand?: () => void } | undefined)[] } | null>(null);
const COLLECTIONS_PANEL: SplitterItem = { id: "content-collections", slot: "collections", order: 1, defaultSize: 20, minSize: 14, maxSize: 35, collapsible: true, collapsedSize: 0 };
const EDITOR_PANEL: SplitterItem = { id: "content-editor", slot: "editor", order: 2, defaultSize: 80, minSize: 40 };
/** The sidebar's filter: collections by the name the writer reads, and the open collection's entries. */
const collectionQuery = ref("");
const validNames = computed(() => new Set(validCollections.value.map(c => c.name)));

/**
 * Keep the collections the catalog lists that match. A group stays while it holds any: whole when
 * its own name matches, else with just its matching entries.
 */
function filterNav(nodes: ContentNavNode[], q: string): ContentNavNode[] {
  const matches = (n: ContentNavNode) => navMatches(n, q);
  return nodes.flatMap((n): ContentNavNode[] => {
    if (n.type === "group") {
      const children = filterNav(n.children ?? [], matches(n) ? "" : q);
      return children.length ? [{ ...n, children }] : [];
    }
    const hasEntry = n.name === activeCollection.value?.name && filterEntries(entryRows.value, collectionQuery.value, activeCollection.value.view).length > 0;
    return validNames.value.has(n.name) && (matches(n) || hasEntry) ? [n] : [];
  });
}
const navMatches = (n: { name: string; label?: string | null }, q: string) => !q || (n.label || humanize(n.name)).toLowerCase().includes(q);
/** The open collection's entries are filtered too, unless its own name is the match. */
const entryQuery = computed(() => {
  const c = activeCollection.value;
  return c && navMatches(c, collectionQuery.value.trim().toLowerCase()) ? "" : collectionQuery.value;
});

const filteredNav = computed(() => {
  const q = collectionQuery.value.trim().toLowerCase();
  const source = store.nav.length
    ? store.nav
    : validCollections.value.map(c => ({
        name: c.name,
        label: c.label,
        type: (c.singleton ? "file" : "collection") as ContentNavNode["type"],
      }));
  return filterNav(source, q);
});

const sidebarOpen = ref(true);
function toggleSidebar() {
  const panel = splitter.value?.panelsRef[0];
  if (sidebarOpen.value) panel?.collapse?.(); else panel?.expand?.();
}
/** Split preview: the entry's page, full height beside the editor, with the same drag handle. */
/** In px, so the page never gets too narrow to read, whatever the window. */
const PREVIEW_PANEL: SplitterItem = { id: "content-split-preview", slot: "split-preview", order: 3, sizeUnit: "px", defaultSize: 480, minSize: 360 };
const showSplit = computed(() => splitPreview.value && !!store.entry && openEntryCollection.value?.hasPreviewPath === true);
const panels = computed<SplitterItem[]>(() => [
  COLLECTIONS_PANEL,
  EDITOR_PANEL,
  ...(showSplit.value ? [PREVIEW_PANEL] : []),
]);
function panelToggled(index: number, open: boolean) { if (index === 0) sidebarOpen.value = open; }
/** JSON, TOML, datagrid, and list files edit structured fields in the page. Code and raw edit the whole file. */
const listing = computed(() => !!openEntryCollection.value?.list || store.entry?.kind === "datagrid");
const codeFile = computed(() => store.entry?.kind === "code" || store.entry?.kind === "raw");
const pageFields = computed(() => {
  const kind = store.entry?.kind;
  return kind === "json" || kind === "toml" || kind === "datagrid" || listing.value;
});
/** Markdown, MDX, and YAML edit the body in the page and the fields beside it. */
const hasFieldsPanel = computed(() => !!store.descriptor && !!store.entry && !pageFields.value && !codeFile.value);
const history = useContentHistoryStore();
type EntryTab = "form" | "content" | "history";
/** The writer's choice, kept from entry to entry. */
const tab = ref<EntryTab>("form");
/** Markdown has a form and a body; data files are only a form, code files only their text. A new entry has no history. */
const entryTabs = computed<TabsItem[]>(() => (store.entry && store.descriptor ? [
  ...(codeFile.value ? [] : [{ label: "Form", icon: "i-hugeicons-text-creation", value: "form" }]),
  ...(hasFieldsPanel.value || codeFile.value ? [{ label: "Content", icon: "i-hugeicons-file-01", value: "content" }] : []),
  ...(store.creating ? [] : [{ label: "History", icon: "i-hugeicons-clock-04", value: "history" }]),
] : []));
const activeTab = computed(() => (entryTabs.value.some(t => t.value === tab.value) ? tab.value : entryTabs.value[0]?.value));
// A refused save marks its fields in the form, so bring the form up.
watch(() => Object.keys(store.fieldErrors).length, count => { if (count) tab.value = "form"; });
/** The browser can't point at an invalid field on a hidden tab: show the form, then let it ask again. */
function showInvalid() {
  if (activeTab.value === "form") return;
  tab.value = "form";
  void nextTick(() => editorForm.value?.reportValidity());
}
const entryKey = computed(() => (store.entry ? `${store.entry.collection}/${store.entry.id}` : null));
/** One entry form per entry (and language for field translations), so controls remount cleanly. */
const formKey = computed(() => {
  const base = store.creating ? `new:${store.entry?.collection ?? ""}` : (entryKey.value ?? "");
  return store.entry?.locale ? `${base}:${store.entry.locale}` : base;
});
/** Language the fields form is editing (`scheme: fields` unwraps localized maps to this). */
const editingLocale = computed(() => store.entry?.locale ?? openEntryCollection.value?.i18n?.default ?? "en");
const defaultLocale = computed(() => openEntryCollection.value?.i18n?.default ?? "en");
provide(EDITING_LOCALE, editingLocale);
provide(DEFAULT_LOCALE, defaultLocale);
/** The URL slug is the entry's file name; saving a new one renames the document. */
const slugDraft = ref("");
const slugDirty = computed(() => !!store.entry && slugDraft.value.trim() !== store.entry.id);
/** A collection that declares its own `slug` field uses that as the address, so do not show two. */
const schemaHasSlug = computed(() => !!store.descriptor?.properties?.slug);
const nameVisibility = computed(() => filenameSpec(openEntryCollection.value?.filename)?.field ?? "always");
/** A files-scheme translation file is open: rename and delete act on the default's file. Field-scheme languages share one file. */
const translationOpen = computed(() => {
  if (openEntryCollection.value?.i18n?.scheme === "fields") return false;
  return !!currentLocale.value && !currentLocale.value.isDefault;
});
const canRenameEntry = computed(() => {
  if (!store.entry || !removable(store.entry.collection) || schemaHasSlug.value) return false;
  if (translationOpen.value) return false;
  if (openEntryCollection.value?.operations?.rename === false && !store.creating) return false;
  if (nameVisibility.value === "hidden") return false;
  if (nameVisibility.value === "create" && !store.creating) return false;
  return true;
});
const showGeneratedName = computed(() => !!store.entry && (nameVisibility.value === "hidden" || translationOpen.value) || (nameVisibility.value === "create" && !store.creating && !!store.entry));
watch(entryKey, () => { slugDraft.value = store.entry?.id ?? ""; }, { immediate: true });
watch(() => store.draftFields, fields => {
  if (!store.creating) return;
  const c = openEntryCollection.value;
  const spec = filenameSpec(c?.filename);
  if (!c || spec?.field !== "hidden") return;
  const fallback = store.creation?.base || "untitled";
  const next = filenameId(spec.template, patternExtension(c.loader.pattern), primaryKey(c.view), fallback, fields, undefined, store.creation?.folder);
  if (next && next !== store.creation?.slug) store.setCreateSlug(next);
}, { deep: true });
/** Rename from the slug field; a dirty draft is saved first, and Create Change resumes it. */
async function commitSlug() {
  const entry = store.entry;
  const next = slugDraft.value.trim();
  if (!entry || !next || next === entry.id) { slugDraft.value = entry?.id ?? ""; return; }
  try { await store.renameEntry(next, movedTo()); showInUrl(); }
  catch { /* recorded on the store; the draft stays */ }
}
// History loads the first time its tab shows an entry; another entry drops the open version.
watch(() => [entryKey.value, activeTab.value] as const, ([key, side], old) => {
  if (key !== old?.[0]) history.close();
  const e = store.entry;
  if (e && !store.creating && side === "history" && history.key !== key) void history.open(props.projectId, e.collection, e.id);
}, { immediate: true });
// Get latest and branch switches move the file without a checkpoint event.
watch([entryKey, () => store.entry?.branch, () => store.entry?.hash], ([key], [oldKey]) => {
  if (key === oldKey && history.key === key) void history.reload();
});
onBeforeUnmount(() => history.close());
const versionDirty = computed(() => !!store.entry && diffDraft(store.entry, store.draftFields, store.draftBody, store.descriptor).changed);
const restoreReason = computed(() => {
  if (store.entry?.branch === changes.defaultBranch) return "Start a task to restore this version.";
  if (history.version && !history.version.parseable) return "This version can't be restored because it couldn't be parsed.";
  return undefined;
});
const confirmRestore = ref(false);
function restore() { if (versionDirty.value) confirmRestore.value = true; else applyRestore(); }
function applyRestore() {
  confirmRestore.value = false;
  if (!history.version) return;
  store.restoreVersion(history.version);
  tab.value = codeFile.value ? "content" : "form";
  void history.select(null);
}
const wordCount = computed(() => {
  if (!hasFieldsPanel.value) return null;
  const text = store.draftBody.trim();
  return text ? text.split(/\s+/).length : 0;
});
/** The open entry decides the surface; the URL is the only thing that opens one. */
const editing = computed(() => !!props.entry || store.creating);
/** The collection the URL names, when the sidebar is willing to show it. */
const activeCollection = computed(() => validCollections.value.find(c => c.name === props.collection) ?? null);
const singletonOf = (name: string) => store.collections.find(c => c.name === name)?.singleton ?? null;
/** Where closing an entry lands: its collection, or the index for a singleton. */
const backTo = computed(() => contentPath(props.projectId, props.collection && singletonOf(props.collection) ? undefined : props.collection));
/** Unsupported collections are left out of the tree and reported once in a toast; ones waiting for the preview stay listed. */
const unsupported = (c: ContentCollection) => c.supportedForEditing === false;
const validCollections = computed(() => store.collections.filter(c => !unsupported(c)));
const { rows: entryRows, menu: entryMenu, filterCount } = useEntryView(activeCollection, () => store.entries);
let reportedInvalid = "";
watch(() => store.collections, collections => {
  const invalid = collections.filter(unsupported);
  const key = `${props.projectId}:${invalid.map(c => c.name).join(",")}`;
  if (invalid.length && key !== reportedInvalid) {
    toast.warning(`${invalid.length === 1 ? "1 collection is" : `${invalid.length} collections are`} hidden`, {
      description: `${invalid.map(c => c.name).join(", ")}: ${[...new Set(invalid.map(c => c.reason))].join(" ")}`,
    });
  }
  reportedInvalid = key;
});
/** Open the first listed collection when the catalog arrives with nothing selected. */
function selectDefaultCollection(collections: ContentCollection[]) {
  if (props.collection || props.entry || store.selectedCollection) return;
  const first = collections[0];
  if (first) void router.replace(contentPath(props.projectId, first.name, first.singleton ?? undefined));
}
/** A deep link to a singleton collection has no list to show: send it to its one entry. */
watch(validCollections, collections => {
  selectDefaultCollection(collections);
  const name = props.collection;
  if (!name || props.entry) return;
  const singleton = collections.find(c => c.name === name)?.singleton;
  if (singleton) void router.replace(contentPath(props.projectId, name, singleton));
}, { immediate: true });
function openEntry(collection: string, id: string) {
  void router.push(contentPath(props.projectId, collection, id));
}
/** Opening a collection skips the one-row list a singleton would have. */
function openCollection(c: ContentCollection) {
  void router.push(contentPath(props.projectId, c.name, c.singleton ?? undefined));
}
/** The open collection's entries, folded away by the writer; another collection opens unfolded. */
const entriesFolded = ref(false);
watch(() => props.collection, () => { entriesFolded.value = false; });
/** The Media page (the project's media library) shows in place of a collection's list. */
const mediaOpen = ref(false);
// It closes when an entry opens or another collection is chosen; the index's redirects keep it.
watch(editing, open => { if (open) mediaOpen.value = false; });
watch(() => props.projectId, () => { mediaOpen.value = false; });
async function openMedia() {
  if (store.creating) { if (!store.canLeave()) return; }
  // Leave the entry first; a draft that must not be left keeps the editor open.
  else if (props.entry && await router.push(backTo.value)) return;
  mediaOpen.value = true;
}
function openNavLeaf(node: ContentNavNode) {
  const media = mediaOpen.value;
  mediaOpen.value = false;
  // The open collection only folds and unfolds: the entry beside it stays open.
  if (node.name === props.collection) { entriesFolded.value = !media && !entriesFolded.value; return; }
  const c = store.collections.find(x => x.name === node.name);
  if (c) openCollection(c);
  else void router.push(contentPath(props.projectId, node.name));
}
/** The URL names the open collection and entry; without one, restore the last list or open the first. */
async function follow(collection?: string, id?: string) {
  if (!collection) {
    const remembered = store.selectedCollection;
    if (store.projectId === props.projectId && remembered && !singletonOf(remembered)) {
      void router.replace(contentPath(props.projectId, remembered));
      return;
    }
    selectDefaultCollection(validCollections.value);
    return;
  }
  if (!id && singletonOf(collection)) { void router.replace(contentPath(props.projectId, collection, singletonOf(collection)!)); return; }
  if (store.selectedCollection !== collection || (!id && store.entry)) {
    await store.selectCollection(collection);
    if (store.selectedCollection !== collection) return;
  }
  if (id && store.entry?.id !== id) await store.selectEntry(id);
}
watch(() => [props.collection, props.entry, props.projectId] as const, ([collection, id]) => void follow(collection, id), { immediate: true });
/** Create is offered for multi-entry collections; this is why it is disabled, or null when it is not. */
function createBlocked(collection: ContentCollection): string | null {
  if (collection.singleton) return null;
  if (collection.operations?.create === false) return "Creating entries is turned off";
  if (!collection.editable || !collection.fields) return collection.reason ?? "This collection is read only";
  const start = startingFields(collection.fields, "");
  return "reason" in start ? start.reason : null;
}
/** A new entry opens as an unsaved draft; Save creates the file. */
async function newEntry(name: string, folder?: string) {
  mediaOpen.value = false;
  // Close the open entry first; a draft that must not be left keeps the editor open.
  if (props.entry) {
    if (await router.push(contentPath(props.projectId, name))) return;
    await nextTick();
  }
  store.startCreate(name, folder);
  // Its name and required fields come first.
  tab.value = "form";
}
/**
 * Saved image links are shown from the project's files: media library URLs (`/uploads/a.png`)
 * from the media folder, entry-relative links from beside the entry.
 */
function resolveImage(src: string): string {
  const e = store.entry; const path = mediaAssetPath(store.media, src) ?? (e ? entryAssetPath(e.path, src) : null);
  return path ? daemon.api.rawFileUrl(props.projectId, path) : src;
}
async function resume(change: Change) { try { await store.resumeSave(change.branch); showInUrl(); } catch { /* recorded on the store */ } }
const differences = computed(() => {
  const now = store.current; if (!now) return [];
  const mine = store.draftFields, theirs = now.fields ?? {};
  const rows = [...new Set([...Object.keys(mine), ...Object.keys(theirs)])]
    .filter(k => !sameValue(mine[k], theirs[k])).map(k => ({ name: k, draft: mine[k], current: theirs[k] }));
  if (now.kind !== "json" && store.draftBody !== now.body) rows.push({ name: "body", draft: store.draftBody, current: now.body });
  return rows;
});
const show = (v: unknown) => v === undefined ? "(not set)" : typeof v === "string" ? v : JSON.stringify(v);
/** Nuxt UI passes extra `content` keys to the dialog panel as attributes; this one names it for tests. */
const dialogTestId = (id: string) => ({ "data-testid": id }) as ModalProps["content"];
type Difference = { name: string; draft: unknown; current: unknown };
const differenceColumns: TableColumn<Difference>[] = [
  { accessorKey: "name", header: "Field" },
  { id: "draft", header: "Your draft", cell: ({ row }) => show(row.original.draft) },
  { id: "current", header: "On disk now", cell: ({ row }) => show(row.original.current) },
];
// The editor is a CSS container, so `fixed` would still place the bar against it, not the screen.
const editorForm = ref<HTMLFormElement | null>(null);
const { left: editorLeft, width: editorWidth } = useElementBounding(editorForm);
const { width: screenWidth } = useWindowSize();
/** The unsaved-changes bar's centre within the editor: the screen's centre, kept inside the editor. */
const unsavedCentre = computed(() => {
  const half = Math.min(448, editorWidth.value - 32) / 2;
  const centre = screenWidth.value / 2 - editorLeft.value;
  return Math.max(half + 16, Math.min(centre, editorWidth.value - half - 16));
});
function beforeUnload(event: BeforeUnloadEvent) { if (store.dirty || store.creating) { event.preventDefault(); event.returnValue = ""; } }
onMounted(() => window.addEventListener("beforeunload", beforeUnload));
// File events stop refreshing Content while the tab is closed; reopening it refreshes once.
onBeforeUnmount(() => { window.removeEventListener("beforeunload", beforeUnload); store.suspend(); });


/** "Ask AI" in the body editor: the selection goes to the assistant as a badge naming this file. */
const outbox = useAgentOutboxStore();
function askAI(text: string) {
  const path = store.entry?.path;
  if (path) outbox.send({ kind: "selection", path, text });
}
</script>
<template>
  <div class="h-full min-h-0" data-testid="content-panel">
    <USplitter
      ref="splitter"
      :items="panels"
      auto-save-id="content-entries"
      class="h-full min-h-0 overflow-hidden"
      :class="showSplit && 'pe-(--shell-chat)'"
      :ui="{ handle: 'flex items-center justify-center' }"
      @collapse="panelToggled($event, false)"
      @expand="panelToggled($event, true)"
    >
      <template #collections>
        <!-- The panel runs under the top bar and the chat, with or without an entry, so its columns never jump; each pads itself. -->
        <nav class="flex h-full min-h-0 w-full min-w-0 flex-col gap-2 px-1.5 pt-(--shell-top) pb-2" data-full-bleed aria-label="Content collections" data-testid="content-collections-sidebar">
          <div class="flex h-11 shrink-0 items-center gap-1.5">
            <UInput
              v-model="collectionQuery"
              icon="i-hugeicons-search-01"
              size="sm"
              class="min-w-0 flex-1"
              data-testid="content-collection-filter"
              placeholder="Filter content"
              aria-label="Filter content"
            />
            <UButton type="button" color="neutral" variant="ghost" square icon="i-hugeicons-sidebar-left" class="text-muted shrink-0" :aria-label="sidebarOpen ? 'Hide collections' : 'Show collections'" :title="sidebarOpen ? 'Hide collections' : 'Show collections'" data-testid="content-toggle-sidebar" @click="toggleSidebar" />
          </div>
          <UDropdownMenu v-if="entryMenu.length" :items="entryMenu" :modal="false" :content="{ align: 'start' }" :ui="{ content: 'min-w-48' }">
            <UButton
              type="button"
              color="neutral"
              variant="ghost"
              size="sm"
              icon="i-hugeicons-filter"
              :label="filterCount ? `Sort and filter (${filterCount})` : 'Sort and filter'"
              class="text-muted -mt-2 shrink-0 justify-start"
              :aria-label="filterCount ? `Sort and filter, ${filterCount} on` : 'Sort and filter'"
              data-testid="content-filter-menu"
            />
            <template #item-trailing="{ item }">
              <span v-if="typeof item.count === 'number'" class="text-muted text-xs tabular-nums">{{ item.count }}</span>
            </template>
          </UDropdownMenu>
          <UButton
            v-if="store.media.length"
            type="button"
            :color="mediaOpen ? 'info' : 'neutral'"
            :variant="mediaOpen ? 'soft' : 'ghost'"
            size="sm"
            icon="i-hugeicons-image-01"
            label="Media"
            class="mx-0.5 justify-start"
            :aria-current="mediaOpen ? 'page' : undefined"
            data-testid="content-media"
            @click="openMedia"
          />
          <div data-testid="content-collections" aria-label="Collections" class="min-h-0 flex-1 overflow-y-auto p-0.5">
            <ContentNavNodes
              :nodes="filteredNav"
              :selected="store.selectedCollection"
              :filtering="!!collectionQuery.trim()"
              :folded="entriesFolded"
              @open="openNavLeaf"
            >
              <template #entries>
                <EntryList
                  v-if="activeCollection && !activeCollection.singleton"
                  :collection="activeCollection"
                  :entries="store.entries"
                  :rows="entryRows"
                  :query="entryQuery"
                  :filtered="filterCount > 0"
                  :current="entry"
                  :loading="store.loading"
                  :create-hint="createBlocked(activeCollection)"
                  @open="openEntry(activeCollection.name, $event)"
                  @create="newEntry(activeCollection.name, $event)"
                />
              </template>
            </ContentNavNodes>
            <p v-if="!filteredNav.length" class="text-dimmed px-3 py-2 text-xs" data-testid="content-collections-empty">No matches</p>
          </div>
        </nav>
      </template>
      <template #resize-handle>
        <div
          class="bg-accented group-hover:bg-inverted/70 group-data-[resize-handle-state=drag]:bg-inverted h-8 w-1 rounded-full transition-colors"
          aria-hidden="true"
        />
      </template>
      <template #editor>
      <div class="@container/inset h-full min-h-0 w-full min-w-0 overflow-hidden">
      <div v-if="!editing" class="flex h-full min-h-0 flex-col pt-(--shell-top) pe-(--shell-chat)">
        <UAlert v-if="store.error" role="alert" color="error" variant="subtle" icon="i-hugeicons-alert-circle" :description="store.error" class="mx-4 mb-2 w-auto" />
        <MediaLibrary
          v-if="mediaOpen && store.media.length"
          :project-id="projectId"
          :library="store.media[0]!.name"
          :accept="store.media[0]!.extensions?.length ? store.media[0]!.extensions!.map(e => `.${e}`).join(',') : undefined"
          class="px-4 pt-1.5 pb-4"
        >
          <template v-if="!sidebarOpen" #leading>
            <UButton type="button" color="neutral" variant="ghost" square icon="i-hugeicons-sidebar-left" class="text-muted shrink-0" aria-label="Show collections" title="Show collections" data-testid="content-toggle-sidebar" @click="toggleSidebar" />
          </template>
        </MediaLibrary>
        <template v-else>
          <div v-if="!sidebarOpen" class="flex shrink-0 items-center px-2 pt-1.5">
            <UButton type="button" color="neutral" variant="ghost" square icon="i-hugeicons-sidebar-left" class="text-muted" aria-label="Show collections" title="Show collections" data-testid="content-toggle-sidebar" @click="toggleSidebar" />
          </div>
          <UEmpty v-if="!store.loading && !store.error && !store.collections.length" variant="naked" icon="i-hugeicons-file-01" title="No content collections" class="h-full" data-testid="content-empty-catalog">
            <template #description>
              Describe your content in <code>orso.yml</code> and its collections appear here.
              <a href="https://projectorso.cc/help/orso-yml-content/" target="_blank" rel="noopener" class="text-highlighted underline underline-offset-4" data-testid="content-help-link">How to describe content</a>
            </template>
            <template #actions>
              <UButton
                color="neutral"
                variant="outline"
                icon="i-hugeicons-sparkles"
                label="Ask the agent to set it up"
                data-testid="content-setup-toolkit"
                @click="askAgentToSetupToolkit"
              />
            </template>
          </UEmpty>
          <p v-else-if="store.loading" class="text-muted px-4 text-sm">Loading content…</p>
          <UEmpty v-else-if="activeCollection" variant="naked" icon="i-hugeicons-file-01" :description="store.entries.length ? 'Choose an entry.' : 'No entries yet.'" class="h-full" data-testid="content-choose-entry" />
          <UEmpty v-else variant="naked" icon="i-hugeicons-file-01" description="Choose a collection." class="h-full" data-testid="content-choose-collection" />
        </template>
      </div>
      <form v-else ref="editorForm" class="relative flex h-full min-h-0 flex-col" :data-testid="store.entry && store.descriptor ? 'content-form' : undefined" @invalid.capture="showInvalid" @submit.prevent="store.entry && store.descriptor && !store.readOnlyReason && save()" @keydown.esc="history.selectedSha && history.select(null)">
      <!-- Beside the split preview the editor isn't under the chat, so the bar only stops short of the chat without it. -->
      <header
        class="bar-fade pointer-events-none absolute start-2 top-(--shell-top) z-10 flex items-center justify-between gap-2 pt-1.5"
        :class="showSplit ? 'end-2 [--shell-chat:0px]' : 'end-[max(0.45rem,var(--shell-chat,0px))]'"
      >
        <div class="flex items-center px-1 py-0.5 pointer-events-auto min-w-0 gap-1 ps-2 pe-2" data-pill>
        <UButton v-if="!sidebarOpen" type="button" color="neutral" variant="ghost" size="sm" square icon="i-hugeicons-sidebar-left" class="text-muted" aria-label="Show collections" title="Show collections" data-testid="content-toggle-sidebar" @click="toggleSidebar" />
        <template v-if="store.entry">
          <div class="flex min-w-0 items-center gap-1 px-1">
            <h2 class="text-highlighted truncate text-sm font-medium" :title="[store.entry.path, store.entry.branch].filter(Boolean).join(' · ')" data-testid="content-entry-title">{{ humanize(store.entry.id) }}</h2>
          </div>
          <UDropdownMenu v-if="locales.length" :items="localeMenu" :content="{ align: 'start' }" :ui="{ content: 'min-w-48' }">
            <UButton
              type="button"
              color="neutral"
              variant="outline"
              size="sm"
              icon="i-hugeicons-translate"
              trailing-icon="i-hugeicons-arrow-down-01"
              :ui="{ trailingIcon: 'size-3.5 text-dimmed' }"
              :label="currentLocale?.label"
              :aria-label="`Language: ${currentLocale?.label ?? ''}`"
              data-testid="content-locale-menu"
            />
          </UDropdownMenu>
        </template>
        </div>
        <template v-if="store.entry">
          <div class="flex items-center px-1 py-0.5 pointer-events-auto ml-auto shrink-0 gap-1 empty:hidden" data-pill>
            <span v-if="wordCount !== null && activeTab === 'content'" class="text-muted hidden px-2 text-xs @lg/inset:inline" data-testid="content-word-count">{{ wordCount }} {{ wordCount === 1 ? "word" : "words" }}</span>
            <UButton
              v-if="openEntryCollection?.hasPreviewPath === true"
              type="button"
              color="neutral"
              :variant="splitPreview ? 'soft' : 'ghost'"
              size="sm"
              square
              icon="i-hugeicons-layout-2-column"
              class="text-muted"
              :aria-label="splitPreview ? 'Hide preview' : 'Show preview beside the editor'"
              :title="splitPreview ? 'Hide preview' : 'Show preview beside the editor'"
              :aria-pressed="splitPreview"
              data-testid="content-split-preview"
              @click="splitPreview = !splitPreview"
            />
            <UButton v-if="canRemove" type="button" color="neutral" variant="ghost" size="sm" square icon="i-hugeicons-delete-02" class="text-muted hover:text-error hover:bg-error/10" aria-label="Delete" data-testid="content-delete" :disabled="store.dirty" :title="store.dirty ? 'Save or discard your changes first' : 'Delete'" @click="store.startLifecycle()" />
            <UTabs
              v-if="entryTabs.length > 1"
              :items="entryTabs"
              :model-value="activeTab"
              :content="false"
              size="xs"
              color="neutral"
              variant="pill"
              class="shrink-0"
              :ui="{ list: 'p-0.5', indicator: 'inset-y-0.5 bg-info/15 shadow-none', trigger: 'px-2 py-1 data-[state=active]:text-info', leadingIcon: 'size-3.5' }"
              data-testid="content-tabs"
              @update:model-value="tab = $event as EntryTab"
            />
          </div>
        </template>
      </header>
      <div class="relative min-h-0 flex-1">
      <div class="h-full overflow-auto pt-[calc(var(--shell-top,0px)+3.1rem)] [container-type:size]" :class="showSplit ? undefined : 'pe-(--shell-chat)'">
      <div class="flex flex-col gap-3 px-4 empty:hidden">
        <UAlert v-if="store.error" role="alert" color="error" variant="subtle" icon="i-hugeicons-alert-circle" :description="store.error" />
        <p v-if="store.loading" class="text-muted text-sm">Loading content…</p>
        <UAlert v-if="store.entry && store.changedOnDisk" role="status" color="warning" variant="subtle" icon="i-hugeicons-information-circle" description="Content changed on disk. Your unsaved draft is preserved." />
        <template v-if="store.entry && store.descriptor">
          <UAlert v-if="store.readOnlyReason" role="status" color="neutral" variant="subtle" icon="i-hugeicons-square-lock-02" :description="store.readOnlyReason" data-testid="content-read-only" />
          <UAlert v-if="store.saveError" role="alert" color="error" variant="subtle" icon="i-hugeicons-alert-circle" :description="store.saveError" data-testid="content-save-error" />
          <UAlert v-if="Object.keys(store.fieldErrors).length" color="error" variant="subtle" data-testid="content-field-errors">
            <template #description>
              <ul class="text-xs">
                <li v-for="(msg, path) in store.fieldErrors" :key="path">{{ path }}: {{ msg }}</li>
              </ul>
            </template>
          </UAlert>
          <UAlert v-if="store.conflict" role="alert" color="error" variant="outline" icon="i-hugeicons-git-compare" data-testid="content-conflict">
            <template #description>
              <p>{{ store.conflict.message }}. Your edits are kept.<template v-if="store.conflict.branch"> Reload and Compare use {{ store.conflict.branch }}.</template></p>
              <div class="mt-2 flex gap-2">
                <UButton type="button" color="neutral" variant="outline" size="sm" label="Reload entry" data-testid="content-reload" @click="store.reload()" />
                <UButton type="button" color="neutral" variant="outline" size="sm" label="Compare" data-testid="content-compare" @click="store.compare()" />
              </div>
              <UTable v-if="store.current" :data="differences" :columns="differenceColumns" empty="No differences from the current file." class="mt-2 text-xs" data-testid="content-compare-table" />
            </template>
          </UAlert>
        </template>
      </div>
      <template v-if="store.entry">
        <!-- The tabs hide rather than unmount, so the draft's inputs and cursor survive switching. -->
        <div v-if="store.descriptor" class="@container mx-auto w-full px-4 pt-4 pb-8" :class="activeTab === 'content' ? 'ps-10' : !(activeTab === 'history' && history.version) && 'max-w-3xl'">
          <div v-show="activeTab === 'form'" data-testid="content-form-tab">
          <div v-if="hasFieldsPanel" data-testid="content-fields">
              <UFormField
                v-if="canRenameEntry"
                label="Slug"
                required
                :help="store.creating ? 'The page\'s address. Nothing is saved until you save.' : 'The page\'s address. Renaming moves the file and updates links.'"
                :ui="{ label: 'text-xs' }"
                class="mb-2"
                data-testid="content-slug-field"
              >
                <div class="flex gap-1">
                  <UInput
                    v-if="store.creating"
                    id="content-slug"
                    :model-value="store.creation?.slug"
                    data-testid="content-slug"
                    required
                    aria-required="true"
                    size="sm"
                    class="flex-1"
                    @update:model-value="store.setCreateSlug(String($event))"
                  />
                  <UInput v-else id="content-slug" v-model="slugDraft" data-testid="content-slug" required aria-required="true" size="sm" class="flex-1" @keydown.enter.prevent="commitSlug" />
                  <UButton v-if="!store.creating && slugDirty" type="button" size="sm" label="Rename" data-testid="content-slug-apply" :disabled="store.saving || !slugDraft.trim()" @click="commitSlug" />
                </div>
              </UFormField>
              <p v-else-if="showGeneratedName" class="text-muted mb-2 text-xs" data-testid="content-filename">{{ store.entry?.id }}</p>
            <FrontmatterForm :key="formKey" :descriptor="store.descriptor" :model-value="store.draftFields" :errors="store.fieldErrors" @update:model-value="store.draftFields = $event as Record<string, unknown>" />
          </div>
          <div v-else-if="listing" class="grid gap-4" data-testid="content-list">
            <div v-for="(item, index) in store.draftItems ?? []" :key="index" class="border-default rounded-md border p-3">
              <FrontmatterForm :descriptor="store.descriptor" :model-value="item" :errors="store.itemErrors(index)" @update:model-value="store.setItem(index, $event)" />
              <UButton v-if="canRemoveItem(store.descriptor ?? undefined, store.draftItems ?? [], index)" type="button" size="xs" color="neutral" variant="outline" label="Remove" :data-testid="`content-list-remove-${index}`" @click="store.removeItem(index)" />
            </div>
            <UButton type="button" size="sm" color="neutral" variant="outline" label="Add entry" data-testid="content-list-add" @click="store.addItem()" />
          </div>
          <FrontmatterForm v-else-if="!codeFile" :key="formKey" data-testid="content-fields" :descriptor="store.descriptor" :model-value="store.draftFields" :errors="store.fieldErrors" @update:model-value="store.draftFields = $event as Record<string, unknown>" />
          </div>
          <div v-show="activeTab === 'content'" data-testid="content-body-tab">
          <MarkdownBodyEditor v-if="hasFieldsPanel" :key="`${store.entry.collection}/${store.entry.id}`" :body="store.draftBody" :original="store.entry.body ?? ''" :kind="store.entry.kind as 'markdown' | 'mdx'" :rich="store.richBody" :resolve-image="resolveImage" @change="store.setBody($event.body)" @ask="askAI" />
          <textarea
            v-else-if="codeFile"
            class="border-default bg-default min-h-80 w-full rounded-md border p-3 font-mono text-sm"
            data-testid="content-code"
            :value="store.draftBody"
            @input="store.setBody(($event.target as HTMLTextAreaElement).value)"
          />
          </div>
          <div v-if="activeTab === 'history'" class="flex flex-col gap-6 @3xl:flex-row" data-testid="content-history-tab">
            <VersionsList class="w-full shrink-0" :class="history.version && '@3xl:w-72'" :versions="history.versions" :selected-sha="history.selectedSha" :loading="history.loading" :error="history.error" @select="history.select($event)" @retry="history.reload()" />
            <VersionDiff v-if="history.version" class="min-w-0 flex-1" :path="history.version.path" :old-source="history.version.source" :new-source="store.entry.source" :dirty="versionDirty" :can-restore="!restoreReason" :restore-reason="restoreReason" @back="history.select(null)" @restore="restore" />
          </div>
        </div>
        <pre v-else data-testid="content-source" class="text-default px-4 py-4 text-sm break-words whitespace-pre-wrap">{{ store.draftSource }}</pre>
      </template>
      <div v-if="store.entry && store.descriptor" class="h-24" aria-hidden="true" />
      </div>
      </div>
      <Transition enter-active-class="transition duration-150 ease-out" enter-from-class="translate-y-2 opacity-0" leave-active-class="transition duration-100 ease-out" leave-to-class="translate-y-2 opacity-0">
        <div v-if="store.creating || (store.entry && store.descriptor && (store.dirty || store.saving))" role="status" class="absolute bottom-4 z-20 w-[min(28rem,calc(100%-2rem))] -translate-x-1/2" :style="{ left: `${unsavedCentre}px` }" data-testid="content-unsaved">
          <UCard class="rounded-xl shadow-lg" :ui="{ body: 'flex w-full flex-col gap-2 py-2 pr-2 pl-4 sm:py-2 sm:pr-2 sm:pl-4' }">
            <UInput
              v-if="store.allowCustomMessage"
              v-model="store.commitMessage"
              data-testid="content-commit-message"
              size="sm"
              placeholder="Commit message (optional)"
              aria-label="Commit message"
              class="w-full"
              :disabled="saveBusy"
            />
            <div class="flex w-full items-center gap-2">
              <span class="bg-warning size-2 shrink-0 rounded-full" aria-hidden="true" />
              <span class="text-highlighted min-w-0 flex-1 truncate text-sm">Unsaved changes</span>
              <UButton type="button" color="neutral" variant="ghost" size="sm" label="Discard" data-testid="content-discard" :disabled="saveBusy" @click="store.discard()" />
              <UButton type="submit" size="sm" :label="saveBusy ? 'Saving…' : 'Save'" data-testid="content-save" :disabled="saveBusy || !!store.readOnlyReason || (!store.creating && !store.dirty)" :title="store.readOnlyReason ?? undefined" />
            </div>
          </UCard>
        </div>
      </Transition>
      </form>
      <UModal
        v-model:open="lifecycleOpen"
        :title="store.lifecycle ? `Delete ${store.lifecycle.collection}/${store.lifecycle.id}?` : undefined"
        description="The entry and its asset folder are removed. History can restore them."
        :close="false"
        :content="dialogTestId('content-lifecycle')"
      >
        <template #body>
          <div v-if="store.lifecycle" class="space-y-3 text-sm">
            <p v-if="!store.lifecycle.impact && !store.lifecycle.error" class="text-muted">Checking references…</p>
            <template v-if="store.lifecycle.impact">
              <section>
                <h3 class="text-highlighted font-medium">References</h3>
                <p v-if="store.lifecycle.impact.references.length" class="text-error">Remove these references before deleting.</p>
                <ul><li v-for="r in store.lifecycle.impact.references" :key="r.path + r.field">{{ r.collection }}/{{ r.id }} · {{ r.field }}</li></ul>
                <p v-if="!store.lifecycle.impact.references.length" class="text-muted">None</p>
              </section>
              <section>
                <h3 class="text-highlighted font-medium">Assets</h3>
                <ul><li v-for="a in store.lifecycle.impact.assets" :key="a" class="break-all">{{ a }}</li></ul>
                <p v-if="!store.lifecycle.impact.assets.length" class="text-muted">None</p>
              </section>
              <section v-if="store.lifecycle.impact.proseLinks.length">
                <h3 class="text-highlighted font-medium">Links in text (review by hand)</h3>
                <ul><li v-for="link in store.lifecycle.impact.proseLinks" :key="link.path + link.line">{{ link.path }}:{{ link.line }} → {{ link.url }}</li></ul>
              </section>
            </template>
            <UAlert v-if="store.lifecycle.error" role="alert" color="error" variant="subtle" :description="store.lifecycle.error" data-testid="content-lifecycle-error" />
          </div>
        </template>
        <template #footer>
          <div class="flex w-full justify-end gap-2">
            <UButton type="button" color="neutral" variant="outline" label="Cancel" data-testid="content-lifecycle-cancel" @click="lifecycleOpen = false" />
            <UButton type="button" color="error" :label="store.lifecycle?.busy ? 'Working…' : 'Delete'" :disabled="!canConfirm" data-testid="content-lifecycle-confirm" @click="confirmLifecycle" />
          </div>
        </template>
      </UModal>
      <UModal
        :ui="{ content: 'max-w-md' }"
        v-model:open="confirmRestore"
        title="Replace unsaved edits?"
        description="Your unsaved edits to this entry are replaced by this version. Nothing is saved until you choose Save."
        :close="false"
        :content="dialogTestId('content-restore-confirm')"
      >
        <template #footer>
          <div class="flex w-full justify-end gap-2">
            <UButton type="button" color="neutral" variant="outline" label="Cancel" @click="confirmRestore = false" />
            <UButton type="button" color="error" label="Replace" @click="applyRestore" />
          </div>
        </template>
      </UModal>
      </div>
      </template>
      <template #split-preview>
        <!-- The entry's page on the live preview, in the review page's browser frame (fits the width). -->
        <aside class="border-default flex h-full min-h-0 w-full flex-col border-s pt-(--shell-top)" data-testid="content-split-pane">
          <TooltipProvider v-if="splitPath && splitBase" :delay-duration="300">
          <BrowserFrame
            ref="splitFrame"
            :key="`${projectId}:${splitBase}`"
            :frames="[{ key: 'preview', label: 'Preview', url: splitBase }]"
            class="min-h-0 flex-1"
            data-testid="content-split-frame"
          />
          </TooltipProvider>
          <div v-else class="text-muted flex h-full items-center justify-center p-6 text-center text-sm" role="status">
            {{ splitError ?? (previewReady ? "Loading preview…" : "Start the preview to see this entry here.") }}
          </div>
        </aside>
      </template>
    </USplitter>
  </div>
</template>

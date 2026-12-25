import { defineStore } from "pinia";
import { computed, onScopeDispose, ref, shallowRef } from "vue";
import { useDaemon } from "@/core/daemon";
import { ApiError } from "@/core/api";
import type { ContentCollection, ContentEntry, ContentEntrySummary, ContentImpact, ContentNavNode, ContentVersion, FieldDescriptor, MediaConfig, SavedContentEntry } from "@/core/types";
import { errorMessage } from "@orso/utils";
import { toast } from "@/lib/toast";
import { diffDraft, cloneValue, sameValue } from "./draft";
import { localizeStartingFields, startingFields } from "./create";
import { filenameId, filenameSpec, patternExtension, primaryKey } from "./filename";
import { fieldErrors as draftFieldErrors } from "./validate";
import type { PendingImage } from "./ImageDialog.vue";
import { entryName } from "./labels";
import { useChangesStore } from "@/modules/changes";

/** How a submitted entry names a pending image; the daemon swaps in the saved path. */
const IMAGE_TOKEN = "orso-image:";
const INVALID_DRAFT = "Some fields need fixing before this can be saved";

/**
 * A failure that is not a field problem is a toast; a later success closes it. The id is one per
 * action, so a repeat failure replaces the toast instead of stacking.
 */
interface FailedAction { id: string; title: string }
/** What a failure belongs to: it is not shown once the designer is in another project or entry. */
interface Scope { project: string; entryId?: string }
const SAVE: FailedAction = { id: "content-save", title: "Couldn't save the page" };
const RENAME: FailedAction = { id: "content-rename", title: "Couldn't rename the page" };
const CREATE: FailedAction = { id: "content-create", title: "Couldn't create the page" };
const TRANSLATE: FailedAction = { id: "content-translate", title: "Couldn't create the translation" };
const RELOAD: FailedAction = { id: "content-reload", title: "Couldn't reload the page" };
const COMPARE: FailedAction = { id: "content-compare", title: "Couldn't compare with the saved page" };

export interface ContentConflict { reason: "branch_changed" | "stale_content"; message: string; branch?: string }
/** A new entry being named in the Create dialog. */
export interface ContentCreation {
  collection: string; title: string; slug: string; busy: boolean; error: string | null;
  /** The collection folder New entry was used from (`a/b`); "" is the collection's root. */
  folder: string;
  /** The untitled name (`untitled-2`) a template falls back to when the primary field is empty. */
  base: string;
  /** The slug it opened with. */
  firstSlug: string;
}
/** A delete awaiting confirmation; `impact` is the daemon's dry run. */
export interface ContentLifecycle {
  collection: string; id: string;
  impact: ContentImpact | null; busy: boolean; error: string | null;
}

/** File events within this window coalesce into one trailing refresh. */
export const REFRESH_DELAY_MS = 250;
const CONTENT_FILES = ["orso.yml", "astro.config.mjs", "src/content.config.ts"];
const CONTENT_DIRS = ["src/content", "src/assets"];
/** Whether a changed project path can change the catalog or an entry; "" is the watcher's overflow. */
export function affectsContent(path: string): boolean {
  return path === "" || CONTENT_FILES.includes(path)
    || CONTENT_DIRS.some(dir => path === dir || path.startsWith(`${dir}/`));
}

export const useContentStore = defineStore("content", () => {
  const daemon = useDaemon();
  const projectId = ref("");
  const collections = ref<ContentCollection[]>([]);
  const nav = ref<ContentNavNode[]>([]);
  /** The project's media libraries (`media` in `orso.yml`); empty keeps uploads beside the entry. */
  const media = ref<MediaConfig[]>([]);
  const entries = ref<ContentEntrySummary[]>([]);
  const selectedCollection = ref<string | null>(null);
  const entry = ref<ContentEntry | null>(null);
  const draftSource = ref("");
  /** Editable copy of the loaded entry's fields/body; `entry` itself stays the loaded value. */
  const draftFields = ref<Record<string, unknown>>({});
  /** Set when the open file is a top-level list; otherwise null. */
  const draftItems = ref<unknown[] | null>(null);
  const draftBody = ref("");
  const saving = ref(false);
  /** Optional commit subject when the open collection has `allowCustomMessage`. */
  const commitMessage = ref("");
  /** Shown with `fieldErrors` when a save fails on the fields. Any other failure is a toast. */
  const saveError = ref<string | null>(null);
  const fieldErrors = ref<Record<string, string>>({});
  const conflict = ref<ContentConflict | null>(null);
  /** The save was refused because the project is on main; waiting for a change to be created. */
  const needsChange = ref(false);
  /** Current on-disk entry fetched for comparison with the draft. */
  const current = ref<ContentEntry | null>(null);
  const lifecycle = ref<ContentLifecycle | null>(null);
  /** Images inserted into the draft, shown from local preview URLs until a save uploads them. */
  const pendingImages = shallowRef<PendingImage[]>([]);
  /** Pending images the draft still uses; one the writer deleted again is not uploaded. */
  const usedImages = computed(() => {
    const text = draftBody.value + JSON.stringify(draftFields.value) + JSON.stringify(draftItems.value);
    return pendingImages.value.filter(i => text.includes(i.previewUrl) || text.includes(IMAGE_TOKEN + i.clientId) || text.includes(`orso-file:${i.clientId}`));
  });
  function addImage(image: PendingImage) { pendingImages.value = [...pendingImages.value, image]; }
  /** What a save sends for the draft's images: their files, and `tokens` to put in place of their previews. */
  function imagesToSend() {
    const images = usedImages.value;
    return {
      images,
      tokens: (text: string) => images.reduce((t, i) => t.split(i.previewUrl).join(IMAGE_TOKEN + i.clientId), text),
      uploads: images.map(({ clientId, alt, filename, file }) => ({ clientId, alt, filename, file })),
    };
  }
  const draftNow = () => JSON.stringify([draftFields.value, draftBody.value, draftItems.value]);
  /**
   * Show the saved entry. Edits made since `submitted` was sent stay in the draft, on top of it;
   * the uploaded images' previews in them become their saved links.
   */
  function landSaved(saved: ContentEntry, submitted: string, images: PendingImage[], placed: SavedContentEntry["images"]) {
    if (draftNow() === submitted) return loadEntry(saved);
    const links = (text: string) => images.reduce((t, i) => placed?.[i.clientId] ? t.split(i.previewUrl).join(placed[i.clientId]!.link) : t, text);
    draftBody.value = links(draftBody.value);
    draftFields.value = JSON.parse(links(JSON.stringify(draftFields.value))) as Record<string, unknown>;
    if (draftItems.value) draftItems.value = JSON.parse(links(JSON.stringify(draftItems.value))) as unknown[];
    releaseImages(images);
    entry.value = saved; targetBranch = null; draftSource.value = saved.source; changedOnDisk.value = false; clearSaveState();
  }
  /** Revoke the previews of `done` (default: all) and stop tracking them. */
  function releaseImages(done: PendingImage[] = pendingImages.value) {
    for (const image of done) URL.revokeObjectURL(image.previewUrl);
    pendingImages.value = pendingImages.value.filter(i => !done.includes(i));
  }
  /** Which mutation a Create Change resumes. */
  let resumeAction: "save" | "rename" | "lifecycle" | "create" | "translate" = "save";
  /** The slug of a rename refused on main, kept so Create Change can retry it. */
  let renameSlug: string | null = null;
  const openCollection = computed(() => collections.value.find(x => x.name === entry.value?.collection)
    ?? collections.value.find(x => x.name === selectedCollection.value));
  /** Show the commit message box when the open collection allows a custom message. */
  const allowCustomMessage = computed(() => !!openCollection.value?.allowCustomMessage);
  /** The open entry's schema. A collection that is read only for now (preview not running) keeps it, so its draft stays a draft. */
  const descriptor = computed<FieldDescriptor | null>(() => {
    const c = openCollection.value;
    return c?.fields?.type === "object" ? c.fields : null;
  });
  /** Why the open entry cannot be saved right now, or null when it can. */
  const readOnlyReason = computed(() => {
    const c = openCollection.value;
    return !c || c.editable ? null : c.reason ?? "This collection is read only";
  });
  /** Markdown bodies get the rich editor; MDX and JSON stay raw. */
  const richBody = computed(() => entry.value?.kind === "markdown");
  /** Body text from the body editor; it only reports real edits, so opening an entry never dirties it. */
  function setBody(body: string) { draftBody.value = body; }
  /** Put an earlier version into the draft; nothing is written until Save. */
  function restoreVersion(v: ContentVersion) {
    if (Array.isArray(v.fields)) {
      draftItems.value = cloneValue(v.fields);
      draftFields.value = {};
    } else {
      draftItems.value = null;
      draftFields.value = cloneValue(v.fields);
    }
    if (entry.value?.kind !== "json" && entry.value?.kind !== "toml" && entry.value?.kind !== "datagrid") setBody(v.body);
  }
  const pending = computed(() => {
    const e = entry.value;
    if (!e) return null;
    if (draftItems.value) {
      const changed = !sameValue(draftItems.value, e.fields);
      return { changed, fields: {} as Record<string, unknown>, unset: [] as string[], items: draftItems.value };
    }
    return diffDraft(e, draftFields.value, draftBody.value, descriptor.value);
  });
  const dirty = computed(() => !!entry.value && (draftSource.value !== entry.value.source || !!pending.value?.changed || usedImages.value.length > 0));
  /**
   * Check the draft against the field rules before sending it; the daemon checks again on save.
   * Problems show under their fields and the save stops with the draft kept.
   */
  function checkDraft(fields: FieldDescriptor | null | undefined = descriptor.value) {
    // In a list file each key starts with the item's index (`1.sku`), as in the daemon's details.
    const found = draftItems.value
      ? Object.fromEntries(draftItems.value.flatMap((item, i) => Object.entries(draftFieldErrors(fields, item)).map(([k, m]) => [`${i}.${k}`, m])))
      : draftFieldErrors(fields, draftFields.value);
    if (!Object.keys(found).length) return;
    fieldErrors.value = found;
    saveError.value = INVALID_DRAFT;
    throw new Error(INVALID_DRAFT);
  }
  /** The field errors of item `index` in a list file, keyed from inside the item. */
  function itemErrors(index: number): Record<string, string> {
    const prefix = `${index}.`;
    return Object.fromEntries(Object.entries(fieldErrors.value).filter(([k]) => k.startsWith(prefix)).map(([k, m]) => [k.slice(prefix.length), m]));
  }
  function clearSaveState() { saveError.value = null; fieldErrors.value = {}; conflict.value = null; needsChange.value = false; current.value = null; }
  function loadEntry(next: ContentEntry) {
    releaseImages();
    targetBranch = null;
    // A freshly read entry belongs to the current branch.
    switchedTo = null;
    // Fields-scheme: keep the language the author was editing across save/reload/refresh/rename.
    const prev = entry.value;
    const kept = prev ? keepFieldsEditingLocale(prev, next) : next;
    draftSource.value = kept.source;
    const c = collections.value.find(x => x.name === kept.collection);
    if (Array.isArray(kept.fields)) {
      const items = cloneValue(kept.fields) as unknown[];
      draftItems.value = c?.fields && c.i18n?.scheme === "fields"
        ? items.map(item => (item && typeof item === "object" && !Array.isArray(item)
          ? localizeStartingFields(c.fields!, item as Record<string, unknown>, c.i18n!.default)
          : item))
        : items;
      draftFields.value = {};
      // Keep entry.fields in sync with promoted maps so opening a legacy scalar is not "dirty".
      entry.value = { ...kept, fields: cloneValue(draftItems.value) as unknown as Record<string, unknown> };
    } else {
      draftItems.value = null;
      const fields = cloneValue(kept.fields ?? {}) as Record<string, unknown>;
      draftFields.value = c?.fields && c.i18n?.scheme === "fields"
        ? localizeStartingFields(c.fields, fields, c.i18n.default)
        : fields;
      entry.value = { ...kept, fields: cloneValue(draftFields.value) };
    }
    draftBody.value = kept.body ?? "";
    commitMessage.value = "";
    changedOnDisk.value = false; clearSaveState();
  }
  const changedOnDisk = ref(false);
  /**
   * The change a Create Change → resume moved the open draft to. The draft keeps its opened hash
   * (the change was cut from main), but later saves go to this change. Ordinary branch switches
   * never set it. Null means the opened entry's own branch.
   */
  let targetBranch: string | null = null;
  const boundBranch = (e: ContentEntry) => targetBranch ?? e.branch;
  const error = ref<string | null>(null);
  const loading = ref(false);
  let selectionRequest = 0;
  let refreshRequest = 0;
  let selectionPending = false;
  /** The branch the project switched to, until a refresh has applied the switch to the open entry. */
  let switchedTo: string | null = null;
  function canLeave() {
    if (!dirty.value && !creating.value) return true;
    if (!window.confirm("Discard unsaved content changes?")) return false;
    if (creating.value) { discardCreate(); return true; }
    if (entry.value) loadEntry(entry.value);
    return true;
  }
  /** Whether the Content panel is mounted; file events refresh only while it is. */
  let active = false;
  let refreshTimer: ReturnType<typeof setTimeout> | null = null;
  function scheduleRefresh() {
    if (!active || !projectId.value) return;
    if (refreshTimer) clearTimeout(refreshTimer);
    refreshTimer = setTimeout(() => { refreshTimer = null; void refresh(); }, REFRESH_DELAY_MS);
  }
  /** The Content panel unmounted: stop following file events until it opens a project again. */
  function suspend() {
    active = false;
    if (refreshTimer) { clearTimeout(refreshTimer); refreshTimer = null; }
  }
  /** Show `id`; reopening the same project after a suspend refreshes it once. */
  /**
   * Reset the draft to the loaded entry, after confirming when pending images would be lost.
   * Not a fresh read: a Create Change target and an unapplied branch switch are kept, and a
   * stale entry is re-read by a refresh once it is clean.
   */
  function discard(): boolean {
    if (creating.value) { discardCreate(); return true; }
    const e = entry.value; if (!e || !dirty.value) return true;
    const images = pendingImages.value.length;
    if (images && !window.confirm(`Discard your changes and ${images === 1 ? "the image" : `${images} images`} not saved yet?`)) return false;
    const stale = changedOnDisk.value, target = targetBranch, switched = switchedTo;
    loadEntry(e);
    targetBranch = target; switchedTo = switched;
    if (stale) void refresh();
    return true;
  }
  async function open(id: string) {
    const resumed = !active; active = true;
    if (id === projectId.value) { if (resumed) await refresh(); return; }
    if (!canLeave()) return;
    ++selectionRequest;
    ++refreshRequest;
    selectionPending = false;
    releaseImages();
    switchedTo = null;
    targetBranch = null;
    referenceEntries.value = {};
    projectId.value = id; selectedCollection.value = null; entry.value = null; lifecycle.value = null; entries.value = []; collections.value = []; nav.value = [];
    draftSource.value = ""; draftFields.value = {}; draftItems.value = null; draftBody.value = ""; commitMessage.value = ""; changedOnDisk.value = false; clearSaveState();
    await refresh();
  }
  /** Entry ids per target collection for reference pickers, reloaded in place by each refresh. */
  const referenceEntries = ref<Record<string, string[]>>({});
  const referenceLoads = new Set<string>();
  async function fetchReferenceEntries(collection: string) {
    const id = projectId.value;
    if (!id || referenceLoads.has(collection)) return;
    referenceLoads.add(collection);
    try {
      const listed = await daemon.api.listContentEntries(id, collection);
      if (projectId.value === id) referenceEntries.value = { ...referenceEntries.value, [collection]: listed.map(e => e.id) };
    } catch { /* the picker keeps its last list or stays free text; the daemon checks references on save */ }
    finally { referenceLoads.delete(collection); }
  }
  async function loadReferenceEntries(collection: string) {
    if (!referenceEntries.value[collection]) await fetchReferenceEntries(collection);
  }
  async function refresh() {
    const id = projectId.value;
    if (!id) return;
    const version = ++refreshRequest;
    const selectionVersion = selectionRequest;
    const name = selectedCollection.value;
    const openedEntry = entry.value;
    // A delete in flight replaces the entry itself; do not re-read the old id.
    const canRefreshEntry = !selectionPending && !lifecycle.value?.busy;
    loading.value = true; error.value = null;
    try {
      const catalogApi = daemon.api as {
        listContentCatalog?: (project: string) => Promise<{ collections: ContentCollection[]; nav?: ContentNavNode[]; media?: MediaConfig | MediaConfig[] | null }>;
        listContentCollections: (project: string) => Promise<ContentCollection[]>;
      };
      const catalog = catalogApi.listContentCatalog
        ? await catalogApi.listContentCatalog(id)
        : { collections: await catalogApi.listContentCollections(id), nav: undefined as ContentNavNode[] | undefined, media: null };
      const nextCollections = catalog.collections;
      const nextEntries = name ? await daemon.api.listContentEntries(id, name) : [];
      if (version !== refreshRequest) return;
      // Hidden on purpose (`orso({ hide })`): not listed, and not reported as unsupported either.
      collections.value = nextCollections.filter(c => !c.hidden);
      const rawMedia = catalog.media;
      media.value = !rawMedia ? [] : Array.isArray(rawMedia) ? rawMedia : [{ ...rawMedia, name: rawMedia.name || "default" }];
      nav.value = catalog.nav?.length
        ? catalog.nav
        : collections.value.map(c => ({
            name: c.name,
            label: c.label,
            type: c.singleton ? "file" as const : "collection" as const,
          }));
      for (const target of Object.keys(referenceEntries.value)) void fetchReferenceEntries(target);
      // A refresh owns catalog loading; a user selection owns the detail view.
      if (selectionVersion !== selectionRequest) return;
      entries.value = nextEntries;
      // Any refresh that starts while a branch switch is unapplied applies it (fs events race it).
      const branch = switchedTo;
      if (openedEntry && canRefreshEntry && !selectionPending) {
        await reconcileEntry(id, branch, openedEntry, () => version === refreshRequest && selectionVersion === selectionRequest);
      } else if (!openedEntry && branch !== null && switchedTo === branch) switchedTo = null;
    } catch (e) { if (version === refreshRequest && selectionVersion === selectionRequest) error.value = errorMessage(e); }
    finally { if (version === refreshRequest) loading.value = false; }
  }
  /**
   * Re-read the open entry from disk. A clean entry reloads; after a branch switch it closes when
   * the branch does not have it. A draft is never discarded, replaced, or moved to another branch:
   * it keeps the branch and hash it was opened with (so Save conflicts elsewhere), and is flagged
   * while the file on disk is not the one it was opened from.
   */
  async function reconcileEntry(id: string, branch: string | null, opened: ContentEntry, current: () => boolean) {
    let next: ContentEntry | null = null;
    let missing: unknown = null;
    // A new entry has no file yet, so there is nothing to re-read; Save creates it on the open draft.
    if (creating.value) { if (switchedTo === branch) switchedTo = null; return; }
    try { next = await readEntry(id, opened); }
    catch (e) { if (!(e instanceof ApiError && e.code === "ENOENT")) throw e; missing = e; }
    if (!current() || entry.value !== opened) return;
    if (branch !== null && switchedTo === branch) switchedTo = null;
    if (dirty.value) changedOnDisk.value = !next || next.branch !== boundBranch(opened) || next.hash !== opened.hash;
    else if (next) loadEntry(next);
    else if (branch !== null) closeEntry();
    else throw missing;
  }
  /** Leave the detail view empty (no entry, no draft). */
  function closeEntry() {
    releaseImages(); targetBranch = null;
    entry.value = null; lifecycle.value = null; draftSource.value = ""; draftFields.value = {}; draftItems.value = null; draftBody.value = ""; commitMessage.value = ""; changedOnDisk.value = false; clearSaveState();
  }
  /** After the project switched to `branch` (change created or switched): reload Content from it. */
  async function refreshForBranch(branch: string) {
    if (!projectId.value) return;
    switchedTo = branch;
    await refresh();
  }
  async function selectCollection(name: string) {
    if (!canLeave()) return;
    const version = ++selectionRequest; selectionPending = true;
    releaseImages();
    // Closing an entry keeps its list on screen while it reloads.
    const sameList = selectedCollection.value === name;
    creation.value = null; selectedCollection.value = name; targetBranch = null; entry.value = null; lifecycle.value = null; draftSource.value = ""; draftFields.value = {}; draftItems.value = null; draftBody.value = ""; commitMessage.value = ""; if (!sameList) entries.value = []; changedOnDisk.value = false; error.value = null; clearSaveState();
    try { const next = await daemon.api.listContentEntries(projectId.value, name); if (version === selectionRequest) entries.value = next; }
    catch(e) { if (version === selectionRequest) error.value = errorMessage(e); }
    finally { if (version === selectionRequest) selectionPending = false; }
  }
  async function selectEntry(id: string) {
    if (!selectedCollection.value || !canLeave()) return;
    const version = ++selectionRequest; selectionPending = true; error.value = null;
    try {
      const next = await daemon.api.contentEntry(projectId.value, selectedCollection.value, id);
      if (version !== selectionRequest) return;
      lifecycle.value = null; loadEntry(next);
    } catch(e) { if (version === selectionRequest) error.value = errorMessage(e); }
    finally { if (version === selectionRequest) selectionPending = false; }
  }
  /** `e` was saved on `branch`: a New draft takes its name (F4.3), as one that starts from a save does. */
  function nameNewDraft(project: string, branch: string, e: ContentEntry) {
    void useChangesStore().nameNewDraft(project, branch, entryName(e.fields, e.id));
  }
  /**
   * Send only the changed fields, plus the pending images the draft uses (their previews become
   * tokens). Throws after recording the failure so the draft and its pending images stay intact.
   */
  async function saveDraft(branch?: string): Promise<ContentEntry> {
    if (creating.value) {
      const created = await confirmCreate(branch ?? liveBranch.value);
      if (!created) throw new Error("The entry could not be created");
      return created;
    }
    const e = entry.value; const change = pending.value;
    if (!e) throw new Error("No entry is open");
    if (!change?.changed) return e;
    const saved = { id: projectId.value, entryId: e.id };
    const submitted = draftNow();
    const { images, tokens, uploads } = imagesToSend();
    clearSaveState();
    // On the live branch the daemon asks for a change first, before it checks fields; the check runs once the change exists.
    if ((branch ?? boundBranch(e)) !== liveBranch.value) checkDraft();
    saving.value = true; resumeAction = "save";
    try {
      const message = allowCustomMessage.value ? commitMessage.value.trim() : "";
      const update = {
        project: saved.id, collection: e.collection, id: e.id, branch: branch ?? boundBranch(e), hash: e.hash,
        ...(translated(e) ? { locale: e.locale } : {}),
        fields: images.length ? JSON.parse(tokens(JSON.stringify(change.fields))) as Record<string, unknown> : change.fields,
        ...(change.items ? { items: JSON.parse(tokens(JSON.stringify(change.items))) as unknown[] } : {}),
        ...(change.body !== undefined ? { body: tokens(change.body) } : {}), ...(change.unset.length ? { unset: change.unset } : {}),
        ...(message ? { message } : {}),
      };
      const { images: placed, ...next } = await (uploads.length ? daemon.api.updateContentEntry(update, uploads) : daemon.api.updateContentEntry(update));
      nameNewDraft(saved.id, update.branch, e);
      if (projectId.value === saved.id && entry.value?.id === saved.entryId) {
        // `scheme: fields` keeps the editing language on the client; the server always returns the default.
        landSaved(keepFieldsEditingLocale(e, next), submitted, images, placed);
        commitMessage.value = "";
      }
      toast.dismiss(SAVE.id);
      return next;
    } catch (err) {
      recordFailure(err, branch, SAVE, { project: saved.id, entryId: saved.entryId });
      throw err;
    } finally { saving.value = false; }
  }
  /**
   * Map a refused mutation onto Create Change, conflict, or field errors; the draft stays. Any other
   * reason is a toast for `failed`, unless that is null because a dialog shows the reason itself,
   * or the project switched since it started.
   */
  function recordFailure(err: unknown, branch?: string, failed: FailedAction | null = SAVE, scope: Scope = { project: projectId.value, entryId: entry.value?.id }) {
    // A failure that stays inline closes an earlier toast of this action: the two would disagree.
    if (err instanceof ApiError) {
      // Only what is still open can be retried on a draft.
      if (err.code === "CHANGE_REQUIRED") { if (inScope(scope)) needsChange.value = true; dismissFailure(failed); }
      else if (err.reason === "branch_changed" || err.reason === "stale_content") { conflict.value = { reason: err.reason, message: err.message, ...(branch ? { branch } : {}) }; dismissFailure(failed); }
      else if (err.details?.some(d => Array.isArray(d.path))) {
        fieldErrors.value = Object.fromEntries(err.details.filter(d => Array.isArray(d.path)).map(d => [d.path.join("."), d.message]));
        saveError.value = err.message;
        dismissFailure(failed);
      } else toastFailure(failed, err.message, scope);
    } else toastFailure(failed, errorMessage(err), scope);
  }
  const inScope = (scope: Scope) => projectId.value === scope.project && (scope.entryId === undefined || entry.value?.id === scope.entryId);
  function dismissFailure(failed: FailedAction | null) { if (failed) toast.dismiss(failed.id); }
  function toastFailure(failed: FailedAction | null, reason: string, scope: Scope) {
    if (!failed || !inScope(scope)) return;
    toast.error(failed.title, { id: failed.id, description: reason });
  }
  /** Rename the open entry from its slug; a dirty draft is saved first and a refusal on main resumes after Create Change. */
  async function renameEntry(slug: string, branch?: string) {
    if (dirty.value) {
      try { await saveDraft(branch); } catch { return; }
    }
    const e = entry.value;
    const next = slug.trim();
    if (!e || !next || next === e.id) return;
    const saved = { id: projectId.value, entryId: e.id };
    const target = { project: saved.id, collection: e.collection, id: e.id, slug: next, branch: branch ?? boundBranch(e), hash: e.hash };
    renameSlug = next;
    resumeAction = "rename";
    clearSaveState();
    saving.value = true;
    try {
      const res = await daemon.api.renameContentEntry(target);
      nameNewDraft(saved.id, target.branch, e);
      if (projectId.value === saved.id) {
        entries.value = res.entries;
        selectedCollection.value = res.entry.collection;
        loadEntry(res.entry);
      }
      renameSlug = null; resumeAction = "save";
      toast.dismiss(RENAME.id);
    } catch (err) {
      recordFailure(err, branch, RENAME, { project: saved.id, entryId: saved.entryId });
      if (!needsChange.value) renameSlug = null;
      throw err;
    } finally { saving.value = false; }
  }
  /** Open the delete confirmation and load its dry-run impact. */
  async function startLifecycle() {
    const e = entry.value; if (!e || dirty.value) return;
    const opened = { collection: e.collection, id: e.id, impact: null, busy: false, error: null };
    lifecycle.value = opened;
    try {
      const impact = await daemon.api.contentImpact(projectId.value, e.collection, e.id);
      if (lifecycle.value?.id === e.id) lifecycle.value.impact = impact;
    } catch (err) { if (lifecycle.value?.id === e.id) lifecycle.value.error = errorMessage(err); }
  }
  function cancelLifecycle() { lifecycle.value = null; }
  /** Delete the opened entry with its opened branch and hash. Throws after recording the failure. */
  async function confirmLifecycle(branch?: string) {
    const l = lifecycle.value; const e = entry.value;
    if (!l || !e || !l.impact || dirty.value) return;
    const saved = { id: projectId.value, entryId: e.id };
    const target = { project: saved.id, collection: e.collection, id: e.id, branch: branch ?? boundBranch(e), hash: e.hash };
    resumeAction = "lifecycle";
    l.busy = true; l.error = null; clearSaveState();
    const stillOpen = () => projectId.value === saved.id && entry.value?.id === saved.entryId;
    try {
      const res = await daemon.api.deleteContentEntry(target);
      nameNewDraft(saved.id, target.branch, e);
      if (stillOpen()) {
        entries.value = res.entries; closeEntry();
      }
      lifecycle.value = null; resumeAction = "save";
    } catch (err) {
      recordFailure(err, branch, null, { project: saved.id, entryId: saved.entryId });
      if (!needsChange.value) l.error = errorMessage(err);
      throw err;
    } finally { l.busy = false; }
  }
  const creation = ref<ContentCreation | null>(null);
  /** The first `untitled` slug the collection has not taken. */
  function untitledSlug(taken: readonly string[]): string {
    if (!taken.includes("untitled")) return "untitled";
    for (let n = 2; n < 1000; n++) if (!taken.includes(`untitled-${n}`)) return `untitled-${n}`;
    return `untitled-${Date.now()}`;
  }
  /** True while a new entry is being filled in; nothing exists on disk until it is saved. */
  const creating = computed(() => !!creation.value);
  /** A new entry nobody typed in: there is nothing to save. Without its fields' rules, edits can't be told apart. */
  const untouched = computed(() => !!creation.value && !dirty.value && (!!descriptor.value || !!draftItems.value)
    && !commitMessage.value.trim() && creation.value.slug === creation.value.firstSlug);
  /** The project's live branch (its default branch, `main` unless the repo's is another); set by the panel from the Changes store. */
  const liveBranch = ref("main");
  /**
   * Open the editor for a new entry without writing anything: schema defaults fill the form,
   * required fields are marked by the descriptor, and Save creates the file. A taken slug walks
   * `untitled-2`, `untitled-3`, ….
   */
  function namedSlug(c: ContentCollection, fields: Record<string, unknown>, fallback: string, folder = ""): string {
    const spec = filenameSpec(c.filename);
    // A typed name is one name inside the folder; the daemon puts it there.
    if (!spec) return fallback;
    const where = spec.field === "hidden" ? folder : "";
    return filenameId(spec.template, patternExtension(c.loader.pattern), primaryKey(c.view), fallback, fields, undefined, where) || fallback;
  }
  function startCreate(collection: string, folder = "") {
    if (!canLeave()) return;
    const c = collections.value.find(x => x.name === collection);
    if (!c?.fields || !c.editable) return;
    if (c.operations?.create === false) return;
    // Names already taken where the entry will go: the folder New entry was used from, or the
    // collection's root for a template that starts with `/`.
    const spec = filenameSpec(c.filename);
    const prefix = folder && !spec?.template.startsWith("/") ? `${folder}/` : "";
    const fallback = untitledSlug(entries.value.map(e => e.id).filter(id => id.startsWith(prefix)).map(id => id.slice(prefix.length)).filter(name => !name.includes("/")));
    const start = startingFields(c.fields, "Untitled", undefined, fallback);
    if ("reason" in start) return;
    const locale = c.i18n?.default;
    const fields = locale ? localizeStartingFields(c.fields, start.fields, locale) : start.fields;
    const slug = namedSlug(c, fields, fallback, folder);
    releaseImages();
    clearSaveState();
    creation.value = { collection, title: "Untitled", slug, firstSlug: slug, busy: false, error: null, folder, base: fallback };
    draftSource.value = "";
    const listing = !!c.list || c.kind === "datagrid";
    draftItems.value = listing ? [cloneValue(fields)] : null;
    draftFields.value = listing ? {} : cloneValue(fields);
    draftBody.value = "";
    entry.value = {
      collection, id: slug, path: "", kind: c.kind, source: "",
      // A listing entry holds its rows where an entry holds fields.
      fields: listing ? (cloneValue(draftItems.value) as unknown as Record<string, unknown>) : cloneValue(fields),
      body: "", branch: "", hash: "",
      ...(c.i18n ? {
        locale: c.i18n.default,
        translations: c.i18n.locales.map(l => ({ locale: l, exists: true })),
      } : {}),
    };
    changedOnDisk.value = false;
  }
  /** Rename the not-yet-saved document; the header and the URL follow. */
  function setCreateSlug(slug: string) {
    const c = creation.value;
    if (!c) return;
    c.slug = slug;
    if (entry.value) entry.value = { ...entry.value, id: slug };
  }
  /** Leave the editor without creating anything. */
  function discardCreate() {
    if (!creating.value) return;
    releaseImages();
    creation.value = null;
    entry.value = null;
    draftSource.value = ""; draftFields.value = {}; draftItems.value = null; draftBody.value = "";
    commitMessage.value = "";
    clearSaveState();
  }
  /**
   * Create the named entry with schema defaults on `branch`, then open it. On main this records
   * `needsChange` so Create Change can resume it. Throws after recording the failure.
   */
  async function confirmCreate(branch: string): Promise<ContentEntry | undefined> {
    const c = creation.value; const id = projectId.value;
    const collection = collections.value.find(x => x.name === c?.collection);
    if (!c || c.busy || !collection?.fields) return;
    resumeAction = "create";
    c.error = null; clearSaveState();
    if (branch !== liveBranch.value) checkDraft(collection.fields);
    c.busy = true;
    try {
      const spec = filenameSpec(collection.filename);
      // A hidden name is made by the daemon from the template; the slug is only its fallback.
      const slug = spec?.field === "hidden" ? c.base : c.slug.trim();
      const listing = !!draftItems.value;
      const structured = collection.kind === "json" || collection.kind === "toml" || collection.kind === "datagrid";
      const message = allowCustomMessage.value ? commitMessage.value.trim() : "";
      const { images, tokens, uploads } = imagesToSend();
      const submitted = draftNow();
      const create = {
        project: id, collection: c.collection, slug, branch,
        ...(c.folder ? { folder: c.folder } : {}),
        fields: listing ? {} : JSON.parse(tokens(JSON.stringify(draftFields.value))) as Record<string, unknown>,
        ...(listing ? { items: JSON.parse(tokens(JSON.stringify(draftItems.value))) as unknown[] } : {}),
        ...(!structured ? { body: tokens(draftBody.value) } : {}),
        ...(message ? { message } : {}),
      };
      const { images: placed, ...saved } = await (uploads.length ? daemon.api.createContentEntry(create, uploads) : daemon.api.createContentEntry(create));
      nameNewDraft(id, branch, saved);
      // Discarded meanwhile, for another entry or project: that one stays open.
      if (creation.value !== c) return saved;
      resumeAction = "save";
      commitMessage.value = "";
      creation.value = null;
      ++selectionRequest; selectionPending = false;
      selectedCollection.value = saved.collection; lifecycle.value = null;
      landSaved(entry.value ? keepFieldsEditingLocale(entry.value, saved) : saved, submitted, images, placed);
      try { entries.value = await daemon.api.listContentEntries(id, saved.collection); } catch { /* the next refresh lists it */ }
      return saved;
    } catch (err) {
      recordFailure(err, branch, CREATE, { project: id });
      if (!needsChange.value) c.error = errorMessage(err);
      throw err;
    } finally { c.busy = false; }
  }
  /** After Create Change from main: retry the same save, rename, delete, or create on the new branch. */
  async function resumeSave(branch: string): Promise<unknown> {
    needsChange.value = false;
    if (resumeAction === "create" && creation.value) return confirmCreate(branch);
    // The writer created this change for the open draft: it stays the target even if this try fails.
    if (entry.value) { targetBranch = branch; changedOnDisk.value = false; }
    if (resumeAction === "rename" && renameSlug) return renameEntry(renameSlug, branch);
    if (resumeAction === "translate" && translateTo) return createTranslation(translateTo, branch);
    return resumeAction === "lifecycle" && lifecycle.value ? confirmLifecycle(branch) : saveDraft(branch);
  }
  async function compare() {
    const e = entry.value; if (!e) return;
    const scope = { project: projectId.value, entryId: e.id };
    try { current.value = await readEntry(scope.project, e); toast.dismiss(COMPARE.id); }
    catch (err) { toastFailure(COMPARE, errorMessage(err), scope); }
  }
  /** Whether `e` is a translation (not the default-language file) of a translated entry. */
  function translated(e: ContentEntry): boolean {
    const i18n = collections.value.find(c => c.name === e.collection)?.i18n;
    // Field-scheme languages share one file; the locale query is unused.
    if (!e.locale || !i18n || i18n.scheme === "fields") return false;
    return e.locale !== i18n.default;
  }
  /** Keep the language the author was editing after a fields-scheme save/rename (server returns default). */
  function keepFieldsEditingLocale(prev: ContentEntry, next: ContentEntry): ContentEntry {
    const i18n = collections.value.find(c => c.name === next.collection)?.i18n;
    if (i18n?.scheme !== "fields" || !prev.locale || prev.collection !== next.collection) return next;
    return { ...next, locale: prev.locale, translations: next.translations ?? prev.translations };
  }
  /** Read `e` again from disk, in the same language. */
  function readEntry(project: string, e: ContentEntry) {
    return translated(e) ? daemon.api.contentEntry(project, e.collection, e.id, e.locale) : daemon.api.contentEntry(project, e.collection, e.id);
  }
  /** Open the open entry's file in `locale` (an unsaved draft asks first). With `scheme: fields`,
   * every language shares one file and one draft, so only the editing language changes. */
  async function switchLocale(locale: string) {
    const e = entry.value;
    if (!e || e.locale === locale) return;
    const i18n = collections.value.find(c => c.name === e.collection)?.i18n;
    if (i18n?.scheme === "fields") {
      entry.value = { ...e, locale };
      return;
    }
    if (!canLeave()) return;
    const version = ++selectionRequest; selectionPending = true; error.value = null;
    try {
      const next = await daemon.api.contentEntry(projectId.value, e.collection, e.id, locale);
      if (version !== selectionRequest) return;
      lifecycle.value = null; loadEntry(next);
    } catch (err) { if (version === selectionRequest) error.value = errorMessage(err); }
    finally { if (version === selectionRequest) selectionPending = false; }
  }
  /** The language a refused Create translation resumes with after Create Change. */
  let translateTo: string | null = null;
  /** Create the open entry's missing `locale` file as a copy of the default language, then open it. */
  async function createTranslation(locale: string, branch?: string) {
    const e = entry.value;
    if (!e || (!branch && !canLeave())) return;
    const project = projectId.value;
    saving.value = true; clearSaveState(); resumeAction = "translate"; translateTo = locale;
    try {
      const target = branch ?? boundBranch(e);
      const next = await daemon.api.createContentTranslation({ project, collection: e.collection, id: e.id, locale, branch: target });
      nameNewDraft(project, target, e);
      resumeAction = "save"; translateTo = null;
      if (projectId.value === project && entry.value?.id === e.id) { lifecycle.value = null; loadEntry(next); }
      toast.dismiss(TRANSLATE.id);
    } catch (err) { recordFailure(err, branch, TRANSLATE, { project, entryId: e.id }); }
    finally { saving.value = false; }
  }
  /** Discard the draft in favour of the on-disk entry. */
  async function reload() {
    const e = entry.value; if (!e) return;
    const scope = { project: projectId.value, entryId: e.id };
    try { loadEntry(await readEntry(scope.project, e)); toast.dismiss(RELOAD.id); }
    catch (err) { toastFailure(RELOAD, errorMessage(err), scope); }
  }
  const offs = [
    daemon.on("fs.change", (e) => { if (e.projectId === projectId.value && affectsContent(e.path)) scheduleRefresh(); }),
    // Saving needs a ready preview, so any change in its state can change what is editable.
    daemon.on("devserver.status", (e) => { if (e.projectId === projectId.value) scheduleRefresh(); }),
    // Agent ctl / turn-end: re-fetch collections, entry lists, and the open entry now.
    daemon.on("content.refresh", (e) => { if (e.projectId === projectId.value) void refresh(); }),
    daemon.on("events.lagged", scheduleRefresh),
    daemon.onReconnected(scheduleRefresh),
  ];
  onScopeDispose(() => { suspend(); offs.forEach(off => off()); });
  function setItem(index: number, value: unknown) {
    draftItems.value = (draftItems.value ?? []).map((item, i) => (i === index ? value : item));
  }
  function addItem() {
    const d = descriptor.value;
    const start = d ? startingFields(d, "") : { fields: {} as Record<string, unknown> };
    let item = "fields" in start ? start.fields : {};
    const c = collections.value.find(x => x.name === selectedCollection.value);
    if (d && c?.i18n?.scheme === "fields") item = localizeStartingFields(d, item, c.i18n.default);
    draftItems.value = [...(draftItems.value ?? []), item];
  }
  function removeItem(index: number) {
    draftItems.value = (draftItems.value ?? []).filter((_, i) => i !== index);
    // Keep each message on its item: drop the removed item's, move later ones up by one.
    fieldErrors.value = Object.fromEntries(Object.entries(fieldErrors.value).flatMap(([k, m]) => {
      const [head, ...rest] = k.split(".");
      const i = Number(head);
      if (!rest.length || !Number.isInteger(i) || i < index) return [[k, m]];
      return i === index ? [] : [[[i - 1, ...rest].join("."), m]];
    }));
  }
  return { discard, suspend, referenceEntries, loadReferenceEntries, pendingImages, addImage, projectId, liveBranch, collections, nav, media, entries, selectedCollection, entry, draftSource, draftFields, draftItems, draftBody, richBody, setBody, restoreVersion, descriptor, readOnlyReason, saving, commitMessage, allowCustomMessage, saveError, fieldErrors, itemErrors, conflict, needsChange, current, dirty, changedOnDisk, error, loading, open, refresh, refreshForBranch, selectCollection, selectEntry, canLeave, saveDraft, renameEntry, resumeSave, compare, reload, lifecycle, startLifecycle, cancelLifecycle, confirmLifecycle, creation, creating, untouched, startCreate, setCreateSlug, discardCreate, confirmCreate, setItem, addItem, removeItem, switchLocale, createTranslation };
});

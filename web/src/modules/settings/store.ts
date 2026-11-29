import { defineStore } from "pinia";
import { computed, onScopeDispose, ref } from "vue";
import { useDaemon } from "@/core/daemon";
import { ApiError } from "@/core/api";
import type { ContentNode, SettingsDoc } from "@/core/types";
import { errorMessage } from "@orso/utils";

export interface SettingsConflict { reason: "stale_content" | "branch_changed"; message: string }
/** The known fields typed as text. */
export type TextField = "root" | "installDir" | "install" | "dev";
export type SettingsField = TextField | "mergeMethod" | "prLabels";
/**
 * The known fields as the form edits them. Text fields and `mergeMethod` use `""` for unset;
 * `prLabels` uses `null` for unset, so `[]` (labelling turned off) stays distinct.
 */
export type SettingsDraft = Record<TextField, string> & { mergeMethod: string; prLabels: string[] | null };

/** `null` means leave the file key untouched; a value (including `[]` / `{}`) is written on save. */
type ContentDraft = ContentNode[] | null;
type ComponentsDraft = Record<string, unknown> | null;

function contentFromDoc(d: SettingsDoc | null): ContentNode[] | undefined {
  const v = d?.settings.content;
  return Array.isArray(v) ? (v as ContentNode[]) : undefined;
}
/** Effective merge flag: contentMerge, else settings.content.merge, else keep unknown keys. */
function mergeFromDoc(d: SettingsDoc | null): boolean {
  const top = d?.settings.contentMerge;
  if (typeof top === "boolean") return top;
  const nested = d?.settings.settings;
  if (nested && typeof nested === "object" && !Array.isArray(nested)) {
    const content = (nested as Record<string, unknown>).content;
    if (content && typeof content === "object" && !Array.isArray(content)) {
      const merge = (content as Record<string, unknown>).merge;
      if (typeof merge === "boolean") return merge;
    }
  }
  return true;
}

function componentsFromDoc(d: SettingsDoc | null): Record<string, unknown> | undefined {
  const v = d?.settings.components;
  return v && typeof v === "object" && !Array.isArray(v) ? { ...(v as Record<string, unknown>) } : undefined;
}

export const SETTINGS_FILE = "orso.json";
export const SETTINGS_FIELDS: readonly SettingsField[] = ["root", "installDir", "install", "dev", "mergeMethod", "prLabels"];
/** Fields only Publish and Share read: a problem with them doesn't stop the dev server. */
export const PUBLISH_FIELDS: readonly string[] = ["mergeMethod", "prLabels"];
const isField = (key: string): key is SettingsField => (SETTINGS_FIELDS as readonly string[]).includes(key);
const isSet = (value: SettingsDraft[SettingsField]) => Array.isArray(value) || !!value;
const same = (a: SettingsDraft[SettingsField], b: SettingsDraft[SettingsField]) => JSON.stringify(a) === JSON.stringify(b);

/** The known fields as the file sets them; a value of the wrong type reads as unset. */
function draftOf(d: SettingsDoc | null): SettingsDraft {
  const value = (key: TextField | "mergeMethod") => { const v = d?.settings[key]; return typeof v === "string" ? v : ""; };
  const labels = d?.settings.prLabels;
  return {
    root: value("root"), installDir: value("installDir"), install: value("install"), dev: value("dev"),
    mergeMethod: value("mergeMethod"),
    prLabels: Array.isArray(labels) && labels.every(l => typeof l === "string") ? [...labels] : null,
  };
}

/** The repo-root `orso.json`: the known fields edited in a form, unknown keys kept as they are. */
export const useSettingsStore = defineStore("settings", () => {
  const daemon = useDaemon();
  const projectId = ref("");
  const doc = ref<SettingsDoc | null>(null);
  const draft = ref<SettingsDraft>(draftOf(null));
  /** null = not editing content; preserve file value on save. */
  const contentDraft = ref<ContentDraft>(null);
  const componentsDraft = ref<ComponentsDraft>(null);
  /** null = leave contentMerge as the file has it. */
  const contentMergeDraft = ref<boolean | null>(null);
  const loading = ref(false);
  const saving = ref(false);
  const error = ref<string | null>(null);
  const conflict = ref<SettingsConflict | null>(null);
  /** The save was refused because the project is on main; waiting for a change to be created. */
  const needsChange = ref(false);
  /** The file changed on disk while the draft was being edited. */
  const changedOnDisk = ref(false);
  /** Per-field problems from the last refused save; they replace the file's own errors until cleared. */
  const saveErrors = ref<Record<string, string> | null>(null);
  let request = 0;

  const dirty = computed(() => {
    const d = doc.value;
    if (!d) return false;
    const base = draftOf(d);
    if (SETTINGS_FIELDS.some(key => !same(draft.value[key], base[key]))) return true;
    if (contentDraft.value !== null && JSON.stringify(contentDraft.value) !== JSON.stringify(contentFromDoc(d) ?? [])) return true;
    if (componentsDraft.value !== null && JSON.stringify(componentsDraft.value) !== JSON.stringify(componentsFromDoc(d) ?? {})) return true;
    if (contentMergeDraft.value !== null && contentMergeDraft.value !== mergeFromDoc(d)) return true;
    return false;
  });
  /** A broken file can be overwritten even when the draft shows only defaults. */
  const canSave = computed(() => dirty.value || (!!doc.value?.exists && Object.keys(doc.value.errors).length > 0));
  const fieldErrors = computed<Record<string, string>>(() => saveErrors.value ?? doc.value?.errors ?? {});

  /** Effective content for the builder: draft override or file value or []. */
  const content = computed<ContentNode[]>(() => contentDraft.value ?? contentFromDoc(doc.value) ?? []);
  const components = computed<Record<string, unknown>>(() => componentsDraft.value ?? componentsFromDoc(doc.value) ?? {});
  const contentMerge = computed(() => contentMergeDraft.value ?? mergeFromDoc(doc.value));

  function clearSaveState() { error.value = null; conflict.value = null; needsChange.value = false; saveErrors.value = null; }
  function resetDraft(d: SettingsDoc | null) {
    draft.value = draftOf(d);
    contentDraft.value = null;
    componentsDraft.value = null;
    contentMergeDraft.value = null;
  }
  function apply(next: SettingsDoc) {
    doc.value = next; resetDraft(next); changedOnDisk.value = false; clearSaveState();
  }
  /** Map a refused read or write onto Create Change, conflict, field errors, or an error message; the draft stays. */
  function recordFailure(err: unknown) {
    if (err instanceof ApiError) {
      if (err.code === "CHANGE_REQUIRED") needsChange.value = true;
      else if (err.reason === "stale_content" || err.reason === "branch_changed") conflict.value = { reason: err.reason, message: err.message };
      else if (err.reason === "invalid_settings" && err.details?.length) {
        saveErrors.value = Object.fromEntries(err.details.map(d => [String(d.path[0] ?? "_file"), d.message]));
      }
      else error.value = err.message;
    } else error.value = errorMessage(err);
  }

  function setField<K extends SettingsField>(key: K, value: SettingsDraft[K]) { draft.value = { ...draft.value, [key]: value }; }
  function setContent(nodes: ContentNode[]) { contentDraft.value = nodes; }
  function setComponents(map: Record<string, unknown>) { componentsDraft.value = map; }
  function setContentMerge(value: boolean) { contentMergeDraft.value = value; }

  /** The file's keys in order with the draft's fields in place of the known ones; unset fields are left out. */
  function payload(d: SettingsDoc): Record<string, unknown> {
    const out: Record<string, unknown> = {};
    for (const [key, value] of Object.entries(d.settings)) {
      if (key === "content" || key === "components") {
        // Applied below from drafts; skip so null drafts still preserve via re-add.
        continue;
      }
      if (!isField(key)) out[key] = value;
      else if (isSet(draft.value[key])) out[key] = draft.value[key];
    }
    for (const key of SETTINGS_FIELDS) if (isSet(draft.value[key]) && !(key in out)) out[key] = draft.value[key];
    if (contentDraft.value !== null) out.content = contentDraft.value;
    else if ("content" in d.settings) out.content = d.settings.content;
    if (componentsDraft.value !== null) out.components = componentsDraft.value;
    else if ("components" in d.settings) out.components = d.settings.components;
    if (contentMergeDraft.value !== null) {
      out.contentMerge = contentMergeDraft.value;
      const nested = out.settings;
      if (nested && typeof nested === "object" && !Array.isArray(nested)) {
        const box = nested as Record<string, unknown>;
        const content = box.content;
        if (content && typeof content === "object" && !Array.isArray(content) && "merge" in content) {
          box.content = { ...(content as Record<string, unknown>), merge: contentMergeDraft.value };
        }
      }
    }
    return out;
  }

  /** Re-read the file. A draft is never replaced; it is flagged when the file is no longer the one it started from. */
  async function reload() {
    const id = projectId.value; if (!id) return;
    const version = ++request;
    loading.value = true; error.value = null;
    try {
      const next = await daemon.api.settings(id);
      if (version !== request) return;
      if (!dirty.value) apply(next);
      else if (next.hash !== doc.value?.hash) changedOnDisk.value = true;
    } catch (err) {
      if (version === request) recordFailure(err);
    } finally { if (version === request) loading.value = false; }
  }

  /** The writer chose to take the file as it is on disk: after confirming, it replaces the draft. */
  async function reloadFromDisk() {
    const id = projectId.value; if (!id) return;
    if (dirty.value && !window.confirm("Discard unsaved settings changes?")) return;
    const version = ++request;
    loading.value = true; error.value = null;
    try {
      const next = await daemon.api.settings(id);
      if (version === request) apply(next);
    } catch (err) {
      if (version === request) recordFailure(err);
    } finally { if (version === request) loading.value = false; }
  }

  /** The project moved to `branch`: a clean draft is re-read from it; a dirty one is kept and flagged. */
  async function refreshForBranch(_branch: string) {
    if (!projectId.value) return;
    if (dirty.value) { changedOnDisk.value = true; return; }
    await reload();
  }

  function canLeave() {
    if (!dirty.value) return true;
    if (!window.confirm("Discard unsaved settings changes?")) return false;
    resetDraft(doc.value);
    return true;
  }
  /** Put the draft back to the loaded file; a file known to have changed on disk is re-read. */
  function discard() {
    const stale = changedOnDisk.value;
    resetDraft(doc.value); changedOnDisk.value = false; clearSaveState();
    if (stale) void reload();
  }

  /** Show `id`'s settings; reopening the same project re-reads them. */
  async function open(id: string) {
    if (id === projectId.value) return reload();
    if (!canLeave()) return;
    ++request; ++generation; saving.value = false;
    projectId.value = id; doc.value = null; resetDraft(null); changedOnDisk.value = false; clearSaveState();
    await reload();
  }

  /** Bumped when another project is opened; a save only records its outcome while its generation is current. */
  let generation = 0;
  let flight: { generation: number; promise: Promise<SettingsDoc> } | null = null;
  async function write(d: SettingsDoc, branch: string | undefined, gen: number): Promise<SettingsDoc> {
    const submitted = JSON.stringify({ draft: draft.value, content: contentDraft.value, components: componentsDraft.value, contentMerge: contentMergeDraft.value });
    saving.value = true; clearSaveState();
    try {
      const next = await daemon.api.saveSettings({
        project: projectId.value, branch: branch ?? d.branch, ...(d.exists ? { hash: d.hash } : {}), settings: payload(d),
      });
      if (gen !== generation) return next;
      // Edits typed while the request was in flight stay in the draft, rebased on the saved file.
      const now = JSON.stringify({ draft: draft.value, content: contentDraft.value, components: componentsDraft.value, contentMerge: contentMergeDraft.value });
      if (now === submitted) apply(next);
      else { doc.value = next; changedOnDisk.value = false; clearSaveState(); }
      return next;
    } catch (err) {
      if (gen === generation) recordFailure(err);
      throw err;
    } finally { if (gen === generation) saving.value = false; }
  }
  /**
   * Write the draft to `branch ?? doc.branch`; a new file omits the hash. A save already in flight
   * for this project is shared, not repeated. Throws after recording the failure, the draft kept.
   */
  async function save(branch?: string): Promise<SettingsDoc> {
    const d = doc.value;
    if (!d) throw new Error("No settings are open");
    if (flight?.generation === generation) return flight.promise;
    if (!canSave.value) return d;
    const mine = { generation, promise: write(d, branch, generation) };
    flight = mine;
    try { return await mine.promise; } finally { if (flight === mine) flight = null; }
  }
  /** After Create Change from main: retry the same save on the new branch. */
  function resumeSave(branch: string) {
    needsChange.value = false;
    return save(branch);
  }

  const resync = () => { void reload(); };
  const offs = [
    daemon.on("fs.change", (e) => { if (e.projectId === projectId.value && e.path === SETTINGS_FILE) resync(); }),
    daemon.on("checkpoint.created", (e) => { if (e.projectId === projectId.value) resync(); }),
    daemon.on("events.lagged", resync),
    daemon.onReconnected(resync),
  ];
  onScopeDispose(() => offs.forEach(off => off()));

  return {
    projectId, doc, draft, content, components, contentMerge, dirty, canSave, loading, saving, error, conflict, needsChange, changedOnDisk, fieldErrors,
    open, setField, setContent, setComponents, setContentMerge, save, resumeSave, discard, reload, reloadFromDisk, refreshForBranch, canLeave,
  };
});

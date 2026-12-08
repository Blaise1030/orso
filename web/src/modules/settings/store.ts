import { defineStore } from "pinia";
import { computed, onScopeDispose, ref } from "vue";
import { useDaemon } from "@/core/daemon";
import { ApiError } from "@/core/api";
import type { SettingsDoc } from "@/core/types";
import { stringify } from "yaml";
import { parseSettings, schemaProblems, type SettingsProblem } from "./settingsLint";
import { errorMessage } from "@orso/utils";
import { toast } from "@/lib/toast";

export interface SettingsConflict { reason: "stale_content" | "branch_changed"; message: string }

/** The toast of a failed save: a repeat replaces it, and a later successful save closes it. */
const SAVE_TOAST = "settings-save";

/** The settings files, in the order the daemon looks for them. */
export const SETTINGS_FILES = ["orso.yml", "orso.json"] as const;
/** Fields only Publish and Share read: a problem with them doesn't stop the dev server. */
export const PUBLISH_FIELDS: readonly string[] = ["mergeMethod", "prLabels"];

/** The file's text as written; a missing file starts empty (`orso.yml`) or as `{}` (`orso.json`). */
export function settingsText(d: SettingsDoc | null): string {
  // A daemon from before orso.yml sends neither `file` nor `source`: show its settings as JSON.
  if (d?.exists) return d.source ?? `${JSON.stringify(d.settings, null, 2)}\n`;
  return settingsFile(d).endsWith(".json") ? "{}\n" : "";
}

/** The file being edited; an older daemon that doesn't name it only knew `orso.json`. */
/** Points editors at the schema from YAML, where `$schema` isn't a setting. */
export const YAML_SCHEMA_COMMENT = "# yaml-language-server: $schema=./schemas/orso.schema.json";

/** JSON settings text as the `orso.yml` it becomes: the schema comment, then the same keys in order. */
export function jsonToYaml(value: Record<string, unknown>): string {
  const { $schema: _schema, ...rest } = value;
  const body = Object.keys(rest).length ? stringify(rest, { lineWidth: 0 }) : "";
  return `${YAML_SCHEMA_COMMENT}\n${body}`;
}

export function settingsFile(d: SettingsDoc | null): string {
  if (!d) return "orso.yml";
  return d.file ?? "orso.json";
}

/** The repo-root settings file (`orso.yml`, or an older `orso.json`), edited as text and saved as typed. */
export const useSettingsStore = defineStore("settings", () => {
  const daemon = useDaemon();
  const projectId = ref("");
  const doc = ref<SettingsDoc | null>(null);
  /** The editor text; null until it is edited, so the loaded file shows through. */
  const textDraft = ref<string | null>(null);
  /** Set after Convert to orso.yml: the draft is YAML and Save moves the file. */
  const convertTo = ref<string | null>(null);
  const loading = ref(false);
  const saving = ref(false);
  const error = ref<string | null>(null);
  const conflict = ref<SettingsConflict | null>(null);
  /** The save was refused because the project is on main; waiting for a change to be created. */
  const needsChange = ref(false);
  /** The file changed on disk while the draft was being edited. */
  const changedOnDisk = ref(false);
  /** Problems from the last refused save; they replace the file's own errors until cleared. */
  const saveErrors = ref<SettingsProblem[] | null>(null);
  let request = 0;

  const text = computed(() => textDraft.value ?? settingsText(doc.value));
  const dirty = computed(() => !!doc.value && (convertTo.value !== null || (textDraft.value !== null && textDraft.value !== settingsText(doc.value))));
  const file = computed(() => convertTo.value ?? settingsFile(doc.value));
  /** A project still on `orso.json` can move to `orso.yml`. */
  const canConvert = computed(() => !convertTo.value && !!doc.value?.exists && settingsFile(doc.value) === "orso.json");
  const parsed = computed(() => parseSettings(text.value, file.value));
  /** What the editor checks itself: JSON syntax, then the zod schema. */
  const localProblems = computed<SettingsProblem[]>(() => {
    const p = parsed.value;
    return p.ok ? schemaProblems(p.value) : [{ path: [], message: p.message }];
  });
  /** What the daemon said: the last refused save, else the saved file's errors while the text is unedited. */
  const daemonProblems = computed<SettingsProblem[]>(() => {
    if (saveErrors.value) return saveErrors.value;
    if (dirty.value) return [];
    return Object.entries(doc.value?.errors ?? {}).map(([key, message]) => ({ path: key === "_file" ? [] : [key], message }));
  });
  /** A broken file can be overwritten even when the text is unedited, once the text itself is valid. */
  const canSave = computed(() =>
    (dirty.value || (!!doc.value?.exists && Object.keys(doc.value.errors).length > 0)) && localProblems.value.length === 0);

  function clearSaveState() { error.value = null; conflict.value = null; needsChange.value = false; saveErrors.value = null; }
  function resetDraft() { textDraft.value = null; convertTo.value = null; }
  function apply(next: SettingsDoc) {
    doc.value = next; resetDraft(); changedOnDisk.value = false; clearSaveState();
  }
  /**
   * Map a refused read or write onto Create Change, conflict, or problems; the draft stays. Any other
   * failure of a save is a toast, of a load the inline `error` (the panel has no document to show).
   */
  function recordFailure(err: unknown, kind: "save" | "load") {
    if (err instanceof ApiError) {
      if (err.code === "CHANGE_REQUIRED") needsChange.value = true;
      else if (err.reason === "stale_content" || err.reason === "branch_changed") conflict.value = { reason: err.reason, message: err.message };
      else if (err.reason === "invalid_settings" && err.details?.length) {
        saveErrors.value = err.details.map(d => ({ path: d.path, message: d.message }));
      }
      else fail(kind, err.message);
    } else fail(kind, errorMessage(err));
  }
  function fail(kind: "save" | "load", message: string) {
    if (kind === "load") error.value = message;
    else toast.error("Couldn't save settings", { id: SAVE_TOAST, description: message });
  }

  /**
   * Rewrite the draft as `orso.yml`: the same settings as YAML, unsaved, so they can be checked
   * first. Save then writes `orso.yml` and removes `orso.json` in one checkpoint; Discard undoes it.
   */
  function convertToYaml(): boolean {
    const p = parsed.value;
    if (!canConvert.value || !p.ok || !p.value || typeof p.value !== "object" || Array.isArray(p.value)) return false;
    const yaml = jsonToYaml(p.value as Record<string, unknown>);
    convertTo.value = "orso.yml";
    textDraft.value = yaml;
    saveErrors.value = null;
    return true;
  }

  function setText(value: string) {
    textDraft.value = value;
    saveErrors.value = null;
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
      if (version === request) recordFailure(err, "load");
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
      if (version === request) recordFailure(err, "load");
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
    resetDraft();
    return true;
  }
  /** Put the draft back to the loaded file; a file known to have changed on disk is re-read. */
  function discard() {
    const stale = changedOnDisk.value;
    resetDraft(); changedOnDisk.value = false; clearSaveState();
    if (stale) void reload();
  }

  /** Show `id`'s settings; reopening the same project re-reads them. */
  async function open(id: string) {
    if (id === projectId.value) return reload();
    if (!canLeave()) return;
    ++request; ++generation; saving.value = false;
    projectId.value = id; doc.value = null; resetDraft(); changedOnDisk.value = false; clearSaveState();
    await reload();
  }

  /** Bumped when another project is opened; a save only records its outcome while its generation is current. */
  let generation = 0;
  let flight: { generation: number; promise: Promise<SettingsDoc> } | null = null;
  async function write(d: SettingsDoc, branch: string | undefined, gen: number): Promise<SettingsDoc> {
    const p = parsed.value;
    if (!p.ok) throw new Error(p.message);
    const submitted = text.value;
    saving.value = true; clearSaveState();
    try {
      const next = await daemon.api.saveSettings({
        project: projectId.value, branch: branch ?? d.branch, ...(d.exists ? { hash: d.hash } : {}), source: text.value,
        ...(convertTo.value ? { file: convertTo.value } : {}),
      });
      if (gen !== generation) return next;
      toast.dismiss(SAVE_TOAST);
      // Edits typed while the request was in flight stay in the draft, rebased on the saved file.
      if (text.value === submitted) apply(next);
      else { doc.value = next; convertTo.value = null; changedOnDisk.value = false; clearSaveState(); }
      return next;
    } catch (err) {
      if (gen === generation) recordFailure(err, "save");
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
    daemon.on("fs.change", (e) => { if (e.projectId === projectId.value && (SETTINGS_FILES as readonly string[]).includes(e.path)) resync(); }),
    daemon.on("checkpoint.created", (e) => { if (e.projectId === projectId.value) resync(); }),
    daemon.on("events.lagged", resync),
    daemon.onReconnected(resync),
  ];
  onScopeDispose(() => offs.forEach(off => off()));

  return {
    projectId, doc, file, canConvert, text, parsed, dirty, canSave, localProblems, daemonProblems, loading, saving, error, conflict, needsChange, changedOnDisk,
    open, setText, convertToYaml, save, resumeSave, discard, reload, reloadFromDisk, refreshForBranch, canLeave,
  };
});

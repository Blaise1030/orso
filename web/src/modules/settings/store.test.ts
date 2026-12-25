// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from "vitest";
import { createPinia, setActivePinia } from "pinia";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";
import { ApiError } from "@/core/api";
import type { SettingsDoc } from "@/core/types";

const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));
const toastMock = vi.hoisted(() => ({ error: vi.fn(), success: vi.fn(), dismiss: vi.fn() }));
vi.mock("@/lib/toast", () => ({ toast: toastMock }));
import { parse, stringify } from "yaml";
import { jsonToYaml, settingsText, useSettingsStore, YAML_SCHEMA_COMMENT } from "./store";
import { useChangesStore } from "@/modules/changes";

const defaults = { root: ".", installDir: ".", install: "npm install --no-audit --no-fund --no-progress", dev: "npm run dev -- --port {port} --host {host} --ignore-lock", mergeMethod: "squash" as const, prLabels: ["orso"] };
/** A project on `orso.yml`; `source` follows `settings` unless given. */
const doc = (over: Partial<SettingsDoc> = {}): SettingsDoc => {
  const settings = over.settings ?? { root: "apps/web", extra: { keep: true } };
  return {
    exists: true, file: "orso.yml", source: `# site\n${stringify(settings)}`, settings, defaults, hash: "h1", branch: "content/a", errors: {}, siteRoot: "apps/web", ...over,
  };
};

function setup(api: Record<string, unknown> = {}) {
  h.daemon = createFakeDaemon({ settings: vi.fn(async () => doc()), saveSettings: vi.fn(async () => doc({ hash: "h2" })), ...api });
  setActivePinia(createPinia());
  const store = useSettingsStore();
  const fns = h.daemon.api as unknown as Record<"settings" | "saveSettings", ReturnType<typeof vi.fn>>;
  return { store, fns };
}
const fsChange = (path: string) => ({ type: "fs.change", projectId: "p", path, kind: "modify" }) as const;
const checkpoint = { type: "checkpoint.created", projectId: "p", sha: "s", summary: "x", author: "a", ts: 1 } as const;

beforeEach(() => { vi.restoreAllMocks(); vi.clearAllMocks(); });

/** Type a whole new file into the editor. */
const edit = (store: ReturnType<typeof useSettingsStore>, settings: Record<string, unknown>) =>
  store.setText(stringify(settings));
const base = { root: "apps/web", extra: { keep: true } };

describe("settings store", () => {
  it("open shows the file's text as written, comments included", async () => {
    const { store } = setup();
    await store.open("p");
    expect(store.text).toBe(settingsText(doc()));
    expect(store.text.startsWith("# site\n")).toBe(true);
    expect(parse(store.text)).toEqual(base);
    expect(store.file).toBe("orso.yml");
    expect(store.dirty).toBe(false);
  });

  it("a missing orso.yml starts empty; a missing orso.json as {}", async () => {
    const { store } = setup({ settings: vi.fn(async () => doc({ exists: false, settings: {}, source: "", hash: undefined })) });
    await store.open("p");
    expect(store.text).toBe("");
    expect(settingsText(doc({ exists: false, file: "orso.json", source: "" }))).toBe("{}\n");
  });

  it("an older daemon without file or source shows its settings as orso.json", async () => {
    const old = { ...doc({ settings: { root: "site" } }) } as Partial<SettingsDoc>;
    delete old.file; delete old.source;
    const { store } = setup({ settings: vi.fn(async () => old) });
    await store.open("p");
    expect(store.file).toBe("orso.json");
    expect(JSON.parse(store.text)).toEqual({ root: "site" });
    expect(store.localProblems).toEqual([]);
  });

  it("edits make the draft dirty until the text matches the file again", async () => {
    const { store } = setup();
    await store.open("p");
    edit(store, { ...base, install: "pnpm install" });
    expect(store.dirty).toBe(true);
    store.setText(settingsText(doc()));
    expect(store.dirty).toBe(false);
  });

  it("save sends the text as typed, with the hash", async () => {
    const { store, fns } = setup();
    await store.open("p");
    const text = "# why: pnpm\nroot: apps/web\ninstall: pnpm install\n";
    store.setText(text);
    await store.save();
    expect(fns.saveSettings).toHaveBeenCalledWith({ project: "p", branch: "content/a", hash: "h1", source: text });
    expect(store.dirty).toBe(false);
  });

  it("a project on orso.json is parsed as strict JSON", async () => {
    const { store } = setup({ settings: vi.fn(async () => doc({ file: "orso.json", source: '{"root":"apps/web"}\n' })) });
    await store.open("p");
    store.setText("root: site\n");
    expect(store.localProblems[0]!.message).toMatch(/^invalid JSON/);
    store.setText('{"root":"site"}');
    expect(store.localProblems).toEqual([]);
  });

  it("invalid YAML can't be saved and is reported as a problem", async () => {
    const { store, fns } = setup();
    await store.open("p");
    store.setText("root: [");
    expect(store.canSave).toBe(false);
    expect(store.localProblems).toHaveLength(1);
    await store.save();
    expect(fns.saveSettings).not.toHaveBeenCalled();
  });

  it("a schema problem blocks saving and names its path", async () => {
    const { store } = setup();
    await store.open("p");
    edit(store, { ...base, dev: "pnpm dev", content: [{ name: "posts" }] });
    expect(store.canSave).toBe(false);
    expect(store.localProblems).toEqual(expect.arrayContaining([
      { path: ["dev"], message: "must contain {port}" },
      { path: ["content", 0], message: "a collection needs a path" },
    ]));
  });

  it("a clean draft has nothing to save for a valid file", async () => {
    const { store, fns } = setup();
    await store.open("p");
    expect(store.canSave).toBe(false);
    await store.save();
    expect(fns.saveSettings).not.toHaveBeenCalled();
  });

  it("a file with daemon errors can be saved from a clean draft, overwriting it", async () => {
    const { store, fns } = setup({ settings: vi.fn(async () => doc({ errors: { root: "must be a relative path" } })) });
    await store.open("p");
    expect(store.canSave).toBe(true);
    await store.save();
    expect(fns.saveSettings).toHaveBeenCalledTimes(1);
  });

  it("save on a missing file omits the hash", async () => {
    const { store, fns } = setup({ settings: vi.fn(async () => doc({ exists: false, settings: {}, source: "", hash: undefined })) });
    await store.open("p");
    edit(store, { install: "pnpm install" });
    await store.save();
    const sent = fns.saveSettings.mock.calls[0]![0] as Record<string, unknown>;
    expect(sent).toEqual({ project: "p", branch: "content/a", source: stringify({ install: "pnpm install" }) });
  });

  it("a save the Live site refuses starts the draft \"Site settings\" and lands on it", async () => {
    const saveSettings = vi.fn()
      .mockRejectedValueOnce(new ApiError("CHANGE_REQUIRED", "create a change", 409))
      .mockResolvedValueOnce(doc({ settings: { ...base, dev: "x {port}" }, hash: "h2", branch: "content/site-settings" }));
    const createChange = vi.fn(async (_p: string, title: string) => ({ branch: "content/site-settings", title }));
    const { store } = setup({ settings: vi.fn(async () => doc({ branch: "main" })), saveSettings, createChange });
    useChangesStore().projectId = "p";
    await store.open("p");
    edit(store, { ...base, dev: "x {port}" });
    await store.save();
    expect(createChange.mock.calls).toEqual([["p", "Site settings"]]);
    expect(saveSettings).toHaveBeenCalledTimes(2);
    expect(saveSettings).toHaveBeenLastCalledWith(expect.objectContaining({ branch: "content/site-settings", hash: "h1", source: stringify({ ...base, dev: "x {port}" }) }));
    expect(store.doc?.branch).toBe("content/site-settings");
    expect(store.dirty).toBe(false);
    expect(store.changedOnDisk).toBe(false);
  });

  it("a draft that can't start toasts why and keeps the edit", async () => {
    const { store } = setup({
      settings: vi.fn(async () => doc({ branch: "main" })),
      saveSettings: vi.fn().mockRejectedValue(new ApiError("CHANGE_REQUIRED", "create a change", 409)),
      createChange: vi.fn(async () => { throw new Error("Couldn't reach GitHub"); }),
    });
    useChangesStore().projectId = "p";
    await store.open("p");
    edit(store, { ...base, dev: "x {port}" });
    await expect(store.save()).rejects.toThrow("Couldn't reach GitHub");
    expect(toastMock.error).toHaveBeenCalledWith("Couldn't save settings", { id: "settings-save", description: "Couldn't reach GitHub" });
    expect(parse(store.text).dev).toBe("x {port}");
  });

  it("stale_content sets conflict and keeps the draft", async () => {
    const saveSettings = vi.fn().mockRejectedValue(new ApiError("CONFLICT", "file changed", 409, { reason: "stale_content" }));
    const { store } = setup({ saveSettings });
    await store.open("p");
    edit(store, { ...base, dev: "x {port}" });
    await expect(store.save()).rejects.toBeInstanceOf(ApiError);
    expect(store.conflict).toEqual({ reason: "stale_content", message: "file changed" });
    expect(parse(store.text).dev).toBe("x {port}");
  });

  describe("a failed save is a toast; a failed load stays inline", () => {
    it("a refused save toasts the reason, sets no inline error, and keeps the draft", async () => {
      const saveSettings = vi.fn().mockRejectedValue(new ApiError("UNKNOWN", "disk full", 500));
      const { store } = setup({ saveSettings });
      await store.open("p");
      edit(store, { ...base, dev: "x {port}" });
      await expect(store.save()).rejects.toBeInstanceOf(ApiError);
      expect(toastMock.error).toHaveBeenCalledTimes(1);
      expect(toastMock.error).toHaveBeenCalledWith("Couldn't save settings", { id: "settings-save", description: "disk full" });
      expect(store.error).toBeNull();
      expect(parse(store.text).dev).toBe("x {port}");
      expect(store.dirty).toBe(true);
    });

    it("a save that fails without the daemon answering (a network error) toasts its message", async () => {
      const { store } = setup({ saveSettings: vi.fn().mockRejectedValue(new TypeError("Failed to fetch")) });
      await store.open("p");
      edit(store, { ...base, dev: "x {port}" });
      await expect(store.save()).rejects.toBeInstanceOf(TypeError);
      expect(toastMock.error).toHaveBeenCalledWith("Couldn't save settings", { id: "settings-save", description: "Failed to fetch" });
      expect(store.error).toBeNull();
    });

    it("refusals the panel answers itself (conflict, problems) toast nothing", async () => {
      for (const refusal of [
        new ApiError("CONFLICT", "file changed", 409, { reason: "stale_content" }),
        new ApiError("BADREQ", "invalid settings", 400, { reason: "invalid_settings", details: [{ path: ["root"], message: "nope" }] }),
      ]) {
        const { store } = setup({ saveSettings: vi.fn().mockRejectedValue(refusal) });
        await store.open("p");
        edit(store, { ...base, dev: "x {port}" });
        await expect(store.save()).rejects.toBe(refusal);
      }
      expect(toastMock.error).not.toHaveBeenCalled();
    });

    it("two failed saves leave one toast id, carrying the latest reason", async () => {
      const saveSettings = vi.fn()
        .mockRejectedValueOnce(new ApiError("UNKNOWN", "disk full", 500))
        .mockRejectedValueOnce(new ApiError("UNKNOWN", "permission denied", 500));
      const { store } = setup({ saveSettings });
      await store.open("p");
      edit(store, { ...base, dev: "x {port}" });
      await expect(store.save()).rejects.toBeInstanceOf(ApiError);
      await expect(store.save()).rejects.toBeInstanceOf(ApiError);
      expect(toastMock.error.mock.calls.map(c => c[1])).toEqual([
        { id: "settings-save", description: "disk full" },
        { id: "settings-save", description: "permission denied" },
      ]);
    });

    it("a save that then succeeds closes the failure toast", async () => {
      const saveSettings = vi.fn()
        .mockRejectedValueOnce(new ApiError("UNKNOWN", "disk full", 500))
        .mockResolvedValueOnce(doc({ hash: "h2" }));
      const { store } = setup({ saveSettings });
      await store.open("p");
      edit(store, { ...base, dev: "x {port}" });
      await expect(store.save()).rejects.toBeInstanceOf(ApiError);
      expect(toastMock.dismiss).not.toHaveBeenCalled();
      await store.save();
      expect(toastMock.dismiss).toHaveBeenCalledWith("settings-save");
    });

    it("a failure that arrives after another project was opened toasts nothing", async () => {
      window.confirm = vi.fn(() => true);
      let fail!: (err: unknown) => void;
      const saveSettings = vi.fn(() => new Promise<SettingsDoc>((_, reject) => { fail = reject; }));
      const { store } = setup({ saveSettings });
      await store.open("p");
      edit(store, { ...base, dev: "x {port}" });
      const pending = store.save();
      await store.open("q");
      fail(new ApiError("UNKNOWN", "disk full", 500));
      await expect(pending).rejects.toBeInstanceOf(ApiError);
      expect(toastMock.error).not.toHaveBeenCalled();
    });

    it("a settings file that can't be loaded shows inline, with no toast", async () => {
      const { store } = setup({ settings: vi.fn().mockRejectedValue(new ApiError("UNKNOWN", "cannot read orso.yml", 500)) });
      await store.open("p");
      expect(store.doc).toBeNull();
      expect(store.error).toBe("cannot read orso.yml");
      expect(toastMock.error).not.toHaveBeenCalled();
    });

    it("a background reload that fails with a document open shows inline, with no toast", async () => {
      const settings = vi.fn().mockResolvedValueOnce(doc()).mockRejectedValueOnce(new ApiError("UNKNOWN", "cannot read orso.yml", 500));
      const { store } = setup({ settings });
      await store.open("p");
      h.daemon.emit(fsChange("orso.yml"));
      await vi.waitFor(() => expect(store.error).toBe("cannot read orso.yml"));
      expect(store.doc).not.toBeNull();
      expect(toastMock.error).not.toHaveBeenCalled();
    });
  });

  it("daemon problems come from the file, then from a refused save, and clear on the next edit", async () => {
    const saveSettings = vi.fn().mockRejectedValue(new ApiError("BADREQ", "invalid settings", 400, {
      reason: "invalid_settings", details: [{ path: ["content", 0, "path"], message: "folder does not exist" }],
    }));
    const { store } = setup({ saveSettings, settings: vi.fn(async () => doc({ errors: { root: "must be a relative path", _file: "broken" } })) });
    await store.open("p");
    expect(store.daemonProblems).toEqual([{ path: ["root"], message: "must be a relative path" }, { path: [], message: "broken" }]);
    edit(store, { ...base, content: [{ name: "posts", path: "nope" }] });
    expect(store.daemonProblems).toEqual([]);
    await expect(store.save()).rejects.toBeInstanceOf(ApiError);
    expect(store.daemonProblems).toEqual([{ path: ["content", 0, "path"], message: "folder does not exist" }]);
    expect(store.error).toBeNull();
    edit(store, { ...base, root: "site" });
    expect(store.daemonProblems).toEqual([]);
  });

  it("an fs.change for orso.json reloads a clean draft and ignores other paths", async () => {
    const settings = vi.fn().mockResolvedValueOnce(doc()).mockResolvedValue(doc({ settings: { root: "site" }, hash: "h9" }));
    const { store } = setup({ settings });
    await store.open("p");
    h.daemon.emit(fsChange("src/pages/index.astro"));
    h.daemon.emit({ ...fsChange("orso.json"), projectId: "other" });
    await Promise.resolve();
    expect(settings).toHaveBeenCalledTimes(1);
    h.daemon.emit(fsChange("orso.json"));
    await vi.waitFor(() => expect(parse(store.text)).toEqual({ root: "site" }));
    expect(store.changedOnDisk).toBe(false);
  });

  it("an fs.change for orso.json with a dirty draft and a new hash flags changedOnDisk", async () => {
    const settings = vi.fn().mockResolvedValueOnce(doc()).mockResolvedValue(doc({ settings: { root: "site" }, hash: "h9" }));
    const { store } = setup({ settings });
    await store.open("p");
    edit(store, { ...base, dev: "x {port}" });
    h.daemon.emit(fsChange("orso.json"));
    await vi.waitFor(() => expect(store.changedOnDisk).toBe(true));
    expect(parse(store.text).dev).toBe("x {port}");
    expect(store.doc?.hash).toBe("h1");
  });

  it("a checkpoint with a dirty draft and the same hash leaves it alone; with a new hash flags it", async () => {
    const settings = vi.fn().mockResolvedValueOnce(doc()).mockResolvedValueOnce(doc()).mockResolvedValue(doc({ hash: "h9" }));
    const { store } = setup({ settings });
    await store.open("p");
    edit(store, { ...base, dev: "x {port}" });
    h.daemon.emit(checkpoint);
    await vi.waitFor(() => expect(settings).toHaveBeenCalledTimes(2));
    await Promise.resolve();
    expect(store.changedOnDisk).toBe(false);
    h.daemon.emit(checkpoint);
    await vi.waitFor(() => expect(store.changedOnDisk).toBe(true));
  });

  it("reloadFromDisk replaces a dirty draft after confirming", async () => {
    const settings = vi.fn().mockResolvedValueOnce(doc()).mockResolvedValue(doc({ settings: { root: "site" }, hash: "h9" }));
    const { store } = setup({ settings });
    await store.open("p");
    edit(store, { ...base, dev: "x {port}" });
    window.confirm = vi.fn(() => false);
    await store.reloadFromDisk();
    expect(window.confirm).toHaveBeenCalledWith("Discard unsaved settings changes?");
    expect(parse(store.text).dev).toBe("x {port}");
    window.confirm = vi.fn(() => true);
    await store.reloadFromDisk();
    expect(parse(store.text)).toEqual({ root: "site" });
    expect(store.doc?.hash).toBe("h9");
  });

  it("refreshForBranch reloads a clean draft and flags a dirty one", async () => {
    const settings = vi.fn().mockResolvedValueOnce(doc()).mockResolvedValue(doc({ branch: "content/b", hash: "h5" }));
    const { store } = setup({ settings });
    await store.open("p");
    await store.refreshForBranch("content/b");
    expect(store.doc?.branch).toBe("content/b");
    edit(store, { ...base, dev: "x {port}" });
    await store.refreshForBranch("content/c");
    expect(store.changedOnDisk).toBe(true);
    expect(settings).toHaveBeenCalledTimes(2);
  });

  it("canLeave confirms before discarding a dirty draft", async () => {
    const { store } = setup();
    await store.open("p");
    expect(store.canLeave()).toBe(true);
    edit(store, { ...base, dev: "x {port}" });
    window.confirm = vi.fn(() => false);
    expect(store.canLeave()).toBe(false);
    window.confirm = vi.fn(() => true);
    expect(store.canLeave()).toBe(true);
    expect(store.dirty).toBe(false);
  });

  it("converts an orso.json project to orso.yml as a draft, saved in one request", async () => {
    const json = { $schema: "./schemas/orso.schema.json", root: "site", prLabels: [] };
    const { store, fns } = setup({ settings: vi.fn(async () => doc({ file: "orso.json", source: `${JSON.stringify(json, null, 2)}\n`, settings: json })) });
    await store.open("p");
    expect(store.canConvert).toBe(true);
    expect(store.convertToYaml()).toBe(true);
    expect(store.file).toBe("orso.yml");
    expect(store.dirty).toBe(true);
    expect(store.canConvert).toBe(false);
    expect(store.text.startsWith(`${YAML_SCHEMA_COMMENT}\n`)).toBe(true);
    expect(parse(store.text)).toEqual({ root: "site", prLabels: [] });
    expect(store.localProblems).toEqual([]);
    const yaml = store.text;
    await store.save();
    expect(fns.saveSettings).toHaveBeenCalledWith({ project: "p", branch: "content/a", hash: "h1", source: yaml, file: "orso.yml" });
  });

  it("Discard undoes a conversion; a YAML project has nothing to convert", async () => {
    const { store } = setup({ settings: vi.fn(async () => doc({ file: "orso.json", source: '{"root":"site"}\n', settings: { root: "site" } })) });
    await store.open("p");
    store.convertToYaml();
    store.discard();
    expect(store.file).toBe("orso.json");
    expect(store.dirty).toBe(false);
    const yml = setup();
    await yml.store.open("p");
    expect(yml.store.canConvert).toBe(false);
    expect(yml.store.convertToYaml()).toBe(false);
  });

  it("jsonToYaml drops $schema and keeps key order", () => {
    expect(jsonToYaml({ $schema: "x", root: "site", content: [{ name: "posts", path: "a" }] }))
      .toBe(`${YAML_SCHEMA_COMMENT}\nroot: site\ncontent:\n  - name: posts\n    path: a\n`);
    expect(jsonToYaml({})).toBe(`${YAML_SCHEMA_COMMENT}\n`);
  });
});

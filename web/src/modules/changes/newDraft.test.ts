// @vitest-environment happy-dom
// F3: New draft starts an empty draft; what was typed on the draft it leaves is saved there first.
import { beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";
import { ApiError } from "@/core/api";
import type { Change, SettingsDoc } from "@/core/types";
import { gitDownloading } from "@/test/managedGit";

const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));
vi.mock("@/lib/toast", () => ({ toast: { info: vi.fn(), success: vi.fn(), warning: vi.fn(), error: vi.fn(), dismiss: vi.fn(), loading: vi.fn() } }));

import { toast } from "@/lib/toast";
import { useChatStore } from "@/modules/chat";
import { useContentStore } from "@/modules/content";
import { useDesignStore } from "@/modules/design";
import { useSettingsStore } from "@/modules/settings";
import { useChangesStore } from "./store";

const A: Change = { branch: "content/a", title: "A" };
const NEW: Change = { branch: "content/new-draft", title: "New draft" };
const BLOG = { name: "blog", kind: "markdown", editable: true, reason: null, fields: { type: "object", required: true, properties: { title: { type: "string", required: true } } } };

/** What the daemon was asked to write, in order. */
let calls: string[];
/** The branch checked out in the project. */
let branch: string;

const entry = (title: string) => ({ collection: "blog", id: "hello", path: "src/content/blog/hello.md", kind: "markdown", source: title, fields: { title }, body: "", branch, hash: title });
const settings = (source: string): SettingsDoc => ({ exists: true, file: "orso.yml", source, settings: {}, defaults: {} as SettingsDoc["defaults"], hash: source, branch, errors: {}, siteRoot: "." });
const design = (body: string) => ({ exists: true, tokens: {}, body, hash: body, branch });

function setup(active: Change | null, api: Record<string, unknown> = {}) {
  calls = [];
  branch = active?.branch ?? "main";
  h.daemon = createFakeDaemon({
    tree: async () => ({ entries: [] }),
    listContentCollections: async () => [BLOG],
    listContentEntries: async () => [entry("Hello")],
    contentEntry: async () => entry("Hello"),
    settings: async () => settings("root: .\n"),
    design: async () => design("Body"),
    updateContentEntry: async (u: { branch: string; fields: { title: string } }) => { calls.push(`entry ${u.fields.title} on ${u.branch}`); return entry(u.fields.title); },
    saveSettings: async (s: { branch: string; source: string }) => { calls.push(`settings on ${s.branch}`); return settings(s.source); },
    saveDesign: async (d: { branch: string; body: string }) => { calls.push(`design on ${d.branch}`); return design(d.body); },
    createChange: async (project: string, title: string) => { calls.push(`create "${title}" in ${project}`); branch = NEW.branch; return NEW; },
    stopChat: async (_p: string, chat: string) => { calls.push(`stop ${chat}`); return { stopped: true }; },
    ...api,
  });
  setActivePinia(createPinia());
  const store = useChangesStore();
  store.projectId = "site";
  store.active = active;
  return store;
}

async function typeTitle(title: string) {
  const content = useContentStore();
  await content.open("site");
  await content.selectCollection("blog");
  await content.selectEntry("hello");
  content.draftFields = { title };
  expect(content.dirty).toBe(true);
}

beforeEach(() => void vi.clearAllMocks());

describe("newDraft", () => {
  it("starts an unnamed draft from the Live site or another draft and makes it current (F3.1)", async () => {
    for (const from of [null, A]) {
      const store = setup(from);
      await store.newDraft();
      expect(calls).toEqual(['create "" in site']);
      expect(store.active).toEqual(NEW);
    }
  });

  it("starts one draft for two quick calls, and a save refused meanwhile lands on it", async () => {
    let finish!: (c: Change) => void;
    const createChange = vi.fn(() => new Promise<Change>((r) => { finish = r; }));
    const store = setup(null, { createChange });
    const all = [store.newDraft(), store.newDraft(), store.ensureDraft("Hello")];
    await flushPromises();
    finish(NEW);
    await Promise.all(all);
    expect(createChange.mock.calls).toEqual([["site", ""]]);
    expect(store.active).toEqual(NEW);
  });

  it("saves what was typed in Content, Settings and Design to the draft it leaves, then starts the new one without it (F3.2)", async () => {
    const store = setup(A);
    await typeTitle("Typed");
    await useSettingsStore().open("site");
    useSettingsStore().setText("root: web\n");
    await useDesignStore().open("site");
    useDesignStore().setBody("Typed body");

    await store.newDraft();

    expect(calls.slice(0, 3).sort()).toEqual(["design on content/a", "entry Typed on content/a", "settings on content/a"]);
    expect(calls[3]).toBe('create "" in site');
    expect(calls).toHaveLength(4);
    expect(useContentStore().draftFields).toEqual({ title: "Hello" });
    expect(useSettingsStore().text).toBe("root: .\n");
    expect(useDesignStore().draftBody).toBe("Body");
  });

  it("creates a new entry that was never saved on the draft it leaves (F3.2)", async () => {
    // Like the daemon: a create for any branch but the one checked out is refused.
    const createContentEntry = async (c: { branch: string; fields: { title: string } }) => {
      if (c.branch !== branch) throw new ApiError("CONFLICT", "The project moved to another branch", 409, { reason: "branch_changed" });
      calls.push(`new entry ${c.fields.title} on ${c.branch}`);
      return entry(c.fields.title);
    };
    const store = setup(A, { createContentEntry });
    const content = useContentStore();
    await content.open("site");
    await content.selectCollection("blog");
    content.startCreate("blog");
    content.draftFields = { title: "Fresh" };
    expect(content.creating).toBe(true);
    await store.newDraft();
    expect(calls).toEqual(["new entry Fresh on content/a", 'create "" in site']);
    expect(store.active).toEqual(NEW);
  });

  it("uploads a new entry's image to the draft it leaves, and starts no draft when that is refused", async () => {
    URL.revokeObjectURL = vi.fn();
    const image = { clientId: "c1", alt: "A cat", filename: "cat.png", file: new File(["cat"], "cat.png") };
    const createContentEntry = vi.fn()
      .mockRejectedValueOnce(new ApiError("BADREQ", "cat.png: not a valid PNG image", 400, { reason: "unsupported_image" }))
      .mockImplementationOnce(async (c: { branch: string }) => { calls.push(`new entry on ${c.branch}`); return entry("Untitled"); });
    const store = setup(A, { createContentEntry });
    const content = useContentStore();
    await content.open("site");
    await content.selectCollection("blog");
    content.startCreate("blog");
    content.addImage({ ...image, previewUrl: "blob:cat" });
    content.draftBody = "![A cat](blob:cat)\n";

    await expect(store.newDraft()).rejects.toThrow("Couldn't save your edits in Content");
    expect(toast.error).toHaveBeenCalledWith("Couldn't create the page", expect.objectContaining({ description: "cat.png: not a valid PNG image" }));
    expect(calls).toEqual([]);
    expect(content.creating).toBe(true);
    expect(content.draftBody).toBe("![A cat](blob:cat)\n");
    expect(content.pendingImages).toHaveLength(1);

    await store.newDraft();
    expect(createContentEntry).toHaveBeenLastCalledWith(expect.objectContaining({ branch: "content/a", body: "![A cat](orso-image:c1)\n" }), [image]);
    expect(calls).toEqual(["new entry on content/a", 'create "" in site']);
  });

  it("drops a new entry nobody typed in instead of saving it as Untitled", async () => {
    const createContentEntry = vi.fn();
    const store = setup(A, { createContentEntry });
    const content = useContentStore();
    await content.open("site");
    await content.selectCollection("blog");
    content.startCreate("blog");
    await store.newDraft();
    expect(createContentEntry).not.toHaveBeenCalled();
    expect(content.creating).toBe(false);
    expect(calls).toEqual(['create "" in site']);
    expect(store.active).toEqual(NEW);
  });

  it("saves a new entry when only its address was changed", async () => {
    const createContentEntry = vi.fn(async () => entry("Untitled"));
    const store = setup(A, { createContentEntry });
    const content = useContentStore();
    await content.open("site");
    await content.selectCollection("blog");
    content.startCreate("blog");
    content.setCreateSlug("my-page");
    await store.newDraft();
    expect(createContentEntry).toHaveBeenCalledWith(expect.objectContaining({ slug: "my-page", branch: "content/a" }));
    expect(store.active).toEqual(NEW);
  });

  it("never takes a new entry for untouched when something was typed", async () => {
    setup(A);
    const content = useContentStore();
    await content.open("site");
    await content.selectCollection("blog");
    content.startCreate("blog");
    expect(content.untouched).toBe(true);
    content.commitMessage = "Add a page";
    expect(content.untouched).toBe(false);
    content.commitMessage = "";
    content.draftFields = { title: "Typed" };
    // The collection left orso.yml meanwhile: what changed can't be told any more.
    content.collections = [];
    expect(content.untouched).toBe(false);
  });

  it("waits for a save already on its way instead of sending it twice", async () => {
    let finish!: () => void;
    const updateContentEntry = vi.fn(() => new Promise((r) => { finish = () => r(entry("Typed")); }));
    const store = setup(A, { updateContentEntry });
    await typeTitle("Typed");
    const saving = useContentStore().saveDraft();
    const starting = store.newDraft();
    await flushPromises();
    expect(calls).toEqual([]);
    finish();
    await Promise.all([saving, starting]);
    expect(updateContentEntry).toHaveBeenCalledTimes(1);
    expect(store.active).toEqual(NEW);
  });

  it("stays on the draft, edits kept, when they can't be saved", async () => {
    const store = setup(A, { updateContentEntry: async () => { throw new ApiError("IO", "disk full", 500); } });
    await typeTitle("Typed");
    await expect(store.newDraft()).rejects.toThrow(/Couldn't save your edits/);
    expect(calls).toEqual([]);
    expect(store.active).toEqual(A);
    expect(useContentStore().draftFields).toEqual({ title: "Typed" });

    // Settings with a typo can't be sent at all.
    const other = setup(A);
    await useSettingsStore().open("site");
    useSettingsStore().setText("root: [");
    await expect(other.newDraft()).rejects.toThrow(/Couldn't save your edits/);
    expect(calls).toEqual([]);
    expect(other.active).toEqual(A);
    expect(useSettingsStore().text).toBe("root: [");

    const third = setup(A, { saveDesign: async () => { throw new ApiError("IO", "disk full", 500); } });
    await useDesignStore().open("site");
    useDesignStore().setBody("Typed body");
    await expect(third.newDraft()).rejects.toThrow(/Couldn't save your edits/);
    expect(calls).toEqual([]);
    expect(third.active).toEqual(A);
    expect(useDesignStore().draftBody).toBe("Typed body");
  });

  it("leaves the project opened meanwhile alone when the draft lands", async () => {
    let finish!: (c: Change) => void;
    const store = setup(A, { createChange: () => new Promise<Change>((r) => { finish = r; }) });
    const starting = store.newDraft();
    await flushPromises();
    const other = { branch: "content/b", title: "B" };
    store.projectId = "other";
    store.active = other;
    finish(NEW);
    await starting;
    expect(store.projectId).toBe("other");
    expect(store.active).toEqual(other);
  });

  it("asks first while a chat is running, then stops it, saves the edits and starts the draft", async () => {
    const store = setup(A);
    await typeTitle("Typed");
    useChatStore().running.site = "c1";
    await store.newDraft();
    expect(calls).toEqual([]);
    expect(store.pendingSwitch).toMatchObject({ fromTitle: "A", toTitle: "a new draft" });
    await store.confirmSwitch();
    expect(calls).toEqual(["entry Typed on content/a", "stop c1", 'create "" in site']);
    expect(store.active).toEqual(NEW);
    expect(useContentStore().draftFields).toEqual({ title: "Hello" });
  });

  it("leaves the chat running when the edits can't be saved", async () => {
    const store = setup(A);
    await useSettingsStore().open("site");
    useSettingsStore().setText("root: [");
    useChatStore().running.site = "c1";
    await store.newDraft();
    await expect(store.confirmSwitch()).rejects.toThrow("Couldn't save your edits in Settings");
    expect(calls).toEqual([]);
  });

  it("starts a draft in the project opened while another project's draft is starting", async () => {
    const asked: string[] = [];
    const store = setup(null, { createChange: (project: string) => { asked.push(project); return new Promise<Change>(() => {}); } });
    void store.newDraft();
    store.projectId = "other";
    void store.newDraft();
    await flushPromises();
    expect(asked).toEqual(["site", "other"]);
  });

  it("does nothing while a switch is under way", async () => {
    const store = setup(A);
    store.switching = true;
    await store.newDraft();
    expect(calls).toEqual([]);
  });

  it("says when a draft is starting, and knows the new one has no edits to share", async () => {
    let finish!: (c: Change) => void;
    const store = setup(A, { createChange: () => new Promise<Change>((r) => { finish = r; }), changeHasEdits: async () => false });
    expect(store.hasEdits).toBe(true);
    const starting = store.newDraft();
    expect(store.startingDraft).toBe(true);
    await flushPromises();
    finish(NEW);
    await starting;
    await flushPromises();
    expect(store.startingDraft).toBe(false);
    expect(store.hasEdits).toBe(false);
  });

  it("says git is downloading instead of starting a draft without it", async () => {
    const store = setup(null);
    gitDownloading();
    await expect(store.newDraft()).rejects.toThrow("Downloading Git…");
    expect(calls).toEqual([]);
  });
});

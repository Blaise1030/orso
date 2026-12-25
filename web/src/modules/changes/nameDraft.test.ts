// @vitest-environment happy-dom
// F4.3, F4.4: a New draft is named by its first save, whatever saved it, and never over the writer's own name.
import { beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";
import { ApiError } from "@/core/api";
import type { Change, SettingsDoc } from "@/core/types";

const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));
vi.mock("@/lib/toast", () => ({ toast: { info: vi.fn(), success: vi.fn(), warning: vi.fn(), error: vi.fn(), dismiss: vi.fn(), loading: vi.fn() } }));

import { useContentStore } from "@/modules/content";
import { useDesignStore } from "@/modules/design";
import { useSettingsStore } from "@/modules/settings";
import { useChangesStore } from "./store";

const NEW: Change = { branch: "content/new-draft", title: "New draft" };
const BLOG = { name: "blog", kind: "markdown", editable: true, reason: null, fields: { type: "object", required: true, properties: { title: { type: "string", required: true } } } };

/** The names the daemon keeps, by branch. */
let names: Record<string, string>;
/** The branch checked out in the project. */
let branch: string;
/** Like the daemon: `ifNew` renames only a draft still called "New draft", and answers with its name. */
const renameChange = vi.fn(async (_project: string, on: string, title: string, opts?: { ifNew: boolean }): Promise<Change> => {
  if (!opts?.ifNew || names[on] === "New draft") names[on] = title;
  return { branch: on, title: names[on]! };
});

const entry = (title: string, id = "hello") => ({ collection: "blog", id, path: `src/content/blog/${id}.md`, kind: "markdown", source: title, fields: { title }, body: "", branch, hash: title });
const settings = (source: string): SettingsDoc => ({ exists: true, file: "orso.yml", source, settings: {}, defaults: {} as SettingsDoc["defaults"], hash: source, branch, errors: {}, siteRoot: "." });
const design = (body: string) => ({ exists: true, tokens: {}, body, hash: body, branch });

function setup(active: Change | null = NEW, api: Record<string, unknown> = {}) {
  branch = active?.branch ?? "main";
  names = active ? { [active.branch]: active.title } : {};
  h.daemon = createFakeDaemon({
    tree: async () => ({ entries: [] }),
    listContentCollections: async () => [BLOG],
    listContentEntries: async () => [entry("Introducing orso")],
    contentEntry: async () => entry("Introducing orso"),
    contentImpact: async () => ({ references: [] }),
    updateContentEntry: async (u: { fields: { title: string } }) => entry(u.fields.title),
    createContentEntry: async (c: { fields: { title: string } }) => entry(c.fields.title, "fresh"),
    createContentTranslation: async () => entry("Introducing orso"),
    renameContentEntry: async (r: { slug: string }) => ({ entry: entry("Introducing orso", r.slug), entries: [] }),
    deleteContentEntry: async () => ({ entries: [] }),
    settings: async () => settings("root: .\n"),
    saveSettings: async (s: { source: string }) => settings(s.source),
    design: async () => design("Body"),
    saveDesign: async (d: { body: string }) => design(d.body),
    createChange: async () => { branch = "content/new-draft-2"; names[branch] = "New draft"; return { branch, title: "New draft" }; },
    changeHasEdits: async () => true,
    activeChange: async () => ({ branch, title: names[branch]! }),
    renameChange,
    ...api,
  });
  setActivePinia(createPinia());
  const store = useChangesStore();
  store.projectId = "site";
  store.active = active;
  return store;
}

async function openEntry() {
  const content = useContentStore();
  await content.open("site");
  await content.selectCollection("blog");
  await content.selectEntry("hello");
  return content;
}
async function saveEntry(title = "Introducing orso, again") {
  const content = await openEntry();
  content.draftFields = { title };
  await content.saveDraft();
}
async function createEntry() {
  const content = useContentStore();
  await content.open("site");
  await content.selectCollection("blog");
  content.startCreate("blog");
  content.draftFields = { title: "Introducing orso" };
  await content.saveDraft(branch);
}
async function saveSettings() {
  await useSettingsStore().open("site");
  useSettingsStore().setText("root: web\n");
  await useSettingsStore().save();
}
async function saveDesign() {
  await useDesignStore().open("site");
  useDesignStore().setBody("Typed");
  await useDesignStore().save();
}

async function turnEnds(projectId = "site") {
  h.daemon.emit({ type: "chat.turn", projectId, chatId: "c1" });
  await flushPromises();
}

beforeEach(() => void vi.clearAllMocks());

describe("a New draft's first save names it (F4.3)", () => {
  it.each([
    ["an entry's edit", saveEntry, "Introducing orso"],
    ["a new entry", createEntry, "Introducing orso"],
    ["an entry's new address", async () => (await openEntry()).renameEntry("intro"), "Introducing orso"],
    ["a translation", async () => (await openEntry()).createTranslation("fr"), "Introducing orso"],
    ["a deleted entry", async () => { const content = await openEntry(); await content.startLifecycle(); await content.confirmLifecycle(); }, "Introducing orso"],
    ["settings", saveSettings, "Site settings"],
    ["design", saveDesign, "Design"],
  ])("%s", async (_source, save, name) => {
    const store = setup();
    await save();
    await flushPromises();
    expect(store.active).toEqual({ branch: "content/new-draft", title: name });
    expect(names).toEqual({ "content/new-draft": name });
  });

  it("an entry without a title names it by its address", async () => {
    const untitled = () => ({ ...entry("x", "about-us"), fields: {} });
    const store = setup(NEW, { contentEntry: async () => untitled(), updateContentEntry: async () => untitled() });
    await saveEntry();
    await flushPromises();
    expect(store.active?.title).toBe("About us");
  });

  it("a chat turn that saved edits: the daemon named it, and this window shows that", async () => {
    const store = setup();
    await turnEnds();
    expect(store.active?.title).toBe("New draft");
    names["content/new-draft"] = "Shorter hero";
    await turnEnds("other");
    expect(store.active?.title).toBe("New draft");
    await turnEnds();
    expect(store.active).toEqual({ branch: "content/new-draft", title: "Shorter hero" });
    expect(renameChange).not.toHaveBeenCalled();
  });

  it("a turn that ends as the writer opens another draft leaves that one's name alone", async () => {
    let answer!: (c: Change) => void;
    const store = setup(NEW, { activeChange: () => new Promise<Change>((r) => { answer = r; }) });
    h.daemon.emit({ type: "chat.turn", projectId: "site", chatId: "c1" });
    expect(answer).toBeTypeOf("function");
    store.active = { branch: "content/new-draft-2", title: "New draft" };
    answer({ branch: "content/new-draft", title: "Shorter hero" });
    await flushPromises();
    expect(store.active).toEqual({ branch: "content/new-draft-2", title: "New draft" });
  });

  it("the second save, a named draft and one named after something else keep their name", async () => {
    const store = setup();
    await saveSettings();
    await saveDesign();
    await flushPromises();
    expect(store.active?.title).toBe("Site settings");

    const named = setup({ branch: "content/launch", title: "Launch" });
    await saveSettings();
    expect(named.active?.title).toBe("Launch");
  });

  it("keeps the name the writer gave it, also in another window", async () => {
    const store = setup();
    await store.renameDraft("content/new-draft", "Launch post");
    await saveEntry();
    await flushPromises();
    expect(store.active?.title).toBe("Launch post");

    // This window hasn't heard of the rename: the save shows the writer's name, not the entry's.
    const stale = setup();
    names["content/new-draft"] = "Launch post";
    await saveEntry();
    await flushPromises();
    expect(names).toEqual({ "content/new-draft": "Launch post" });
    expect(stale.active?.title).toBe("Launch post");
  });

  it("keeps a name typed while the first save's was on its way", async () => {
    const store = setup();
    let answer!: (c: Change) => void;
    renameChange.mockImplementationOnce(() => new Promise((r) => { answer = r; }));
    await saveSettings();
    expect(renameChange).toHaveBeenCalledTimes(1);
    await store.renameDraft("content/new-draft", "Launch post");
    answer({ branch: "content/new-draft", title: "Site settings" });
    await flushPromises();
    expect(store.active?.title).toBe("Launch post");
  });

  it("a save still goes through when naming fails, and the next one names it", async () => {
    const store = setup();
    renameChange.mockRejectedValueOnce(new ApiError("GIT_ERR", "locked", 500));
    await saveSettings();
    await flushPromises();
    expect(renameChange).toHaveBeenCalledTimes(1);
    expect(useSettingsStore().dirty).toBe(false);
    expect(store.active?.title).toBe("New draft");
    await saveDesign();
    await flushPromises();
    expect(store.active?.title).toBe("Design");
  });

  it("names the draft that New draft leaves, and not the new one", async () => {
    const store = setup();
    const content = await openEntry();
    content.draftFields = { title: "Typed" };
    await store.newDraft();
    await flushPromises();
    expect(names).toEqual({ "content/new-draft": "Introducing orso", "content/new-draft-2": "New draft" });
    expect(store.active).toEqual({ branch: "content/new-draft-2", title: "New draft" });
  });

  it("a save on the live site of a local-only project names nothing", async () => {
    setup(null);
    await saveSettings();
    await flushPromises();
    expect(renameChange).not.toHaveBeenCalled();
  });
});

describe("renameDraft (F4.4)", () => {
  it("shows the new name on the current draft and in the switcher's list", async () => {
    const store = setup();
    store.items = [NEW, { branch: "content/a", title: "A" }];
    await store.renameDraft("content/new-draft", "Launch post");
    expect(renameChange.mock.calls).toEqual([["site", "content/new-draft", "Launch post"]]);
    expect(store.active).toEqual({ branch: "content/new-draft", title: "Launch post" });
    expect(store.items.map((c) => c.title)).toEqual(["Launch post", "A"]);
    await store.renameDraft("content/a", "B");
    expect(store.active?.title).toBe("Launch post");
    expect(store.items.map((c) => c.title)).toEqual(["Launch post", "B"]);
  });

  it("a list read before the rename doesn't bring the old name back", async () => {
    const answers: ((l: { changes: Change[] }) => void)[] = [];
    const store = setup(NEW, { listChanges: () => new Promise((r) => { answers.push(r); }) });
    const listing = store.list("site");
    await store.renameDraft("content/new-draft", "Launch post");
    answers[0]!({ changes: [NEW] });
    answers[1]?.({ changes: [{ ...NEW, title: "Launch post" }] });
    await listing;
    await flushPromises();
    expect(store.items.map((c) => c.title)).toEqual(["Launch post"]);
    expect(store.listing).toBe(false);
  });

  it("rejects when the daemon refuses, the name unchanged", async () => {
    const store = setup();
    renameChange.mockRejectedValueOnce(new ApiError("BADREQ", "Too long", 400));
    await expect(store.renameDraft("content/new-draft", "x")).rejects.toThrow("Too long");
    expect(store.active).toEqual(NEW);
  });

  it("leaves the project opened meanwhile alone", async () => {
    const store = setup();
    const renaming = store.renameDraft("content/new-draft", "Launch post");
    store.projectId = "other";
    await renaming;
    expect(store.active).toEqual(NEW);
  });
});

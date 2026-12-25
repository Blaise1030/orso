// @vitest-environment happy-dom
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { RouterView } from "vue-router";
import { contentRouter } from "@/test/contentRouter";
import { mount, flushPromises, type VueWrapper } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";
import { ApiError } from "@/core/api";
import { EditorView } from "@codemirror/view";
const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon, toastError: vi.fn() }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));
vi.mock("@/lib/toast", () => ({ toast: { warning: vi.fn(), success: vi.fn(), info: vi.fn(), dismiss: vi.fn(), loading: vi.fn(), error: h.toastError } }));
import { useContentStore } from "./store";
import { useChangesStore } from "@/modules/changes";

const collection = { name: "blog", kind: "markdown", editable: true, reason: null, fields: { type: "object", required: true, properties: {
  title: { type: "string", required: true }, subtitle: { type: "string", required: false },
} } };
const entry = (over = {}) => ({ collection: "blog", id: "welcome", path: "src/content/blog/welcome.md", kind: "markdown", source: "S", fields: { title: "Welcome", subtitle: "Sub" }, body: "Body", branch: "content/a", hash: "h1", ...over });
let w: VueWrapper;
const mounted: VueWrapper[] = [];
async function setup(api: Record<string, unknown> = {}, loaded = entry()) {
  h.daemon = createFakeDaemon({
    listContentCollections: async () => [collection], listContentEntries: async () => [loaded],
    contentEntry: async () => loaded, updateContentEntry: vi.fn(async () => entry({ hash: "h2" })), ...api,
  });
  setActivePinia(createPinia());
  // ProjectPage opens the project in the Changes store; a draft starts in it.
  useChangesStore().projectId = "p";
  const router = await contentRouter();
  w = mount(RouterView, { global: { plugins: [router] }, attachTo: document.body }); mounted.push(w);
  await flushPromises();
  await w.get('[data-testid="content-entry"]').trigger("click"); await flushPromises();
  // The body editor is an async chunk.
  if (loaded.kind !== "json") await vi.waitFor(() => w.get('[data-testid="body-editor"]'));
  await flushPromises();
  return w;
}
beforeEach(() => { document.body.innerHTML = ""; });
afterEach(() => { mounted.splice(0).forEach(x => x.unmount()); });
/** Replace the body through the editor's Raw Markdown view, as a writer would. */
async function setMode(which: "rich" | "raw") {
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  await (w.findComponent({ name: "MarkdownBodyEditor" }).vm as any).setMode(which); await flushPromises();
}
async function typeBody(text: string) {
  await setMode("raw");
  const view = EditorView.findFromDOM(w.get('[data-testid="body-raw"] .cm-editor').element as HTMLElement)!;
  view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: text }, userEvent: "input.type" });
  await flushPromises();
}
const update = () => (h.daemon.api as unknown as { updateContentEntry: ReturnType<typeof vi.fn> }).updateContentEntry;

it("saves only on explicit Save, sending just the changed fields and the opened branch and hash", async () => {
  await setup();
  await w.get('[data-testid="field-title"]').setValue("Hello");
  expect(update()).not.toHaveBeenCalled();
  await w.get('[data-testid="content-save"]').trigger("submit"); await flushPromises();
  expect(update()).toHaveBeenCalledWith({ project: "p", collection: "blog", id: "welcome", branch: "content/a", hash: "h1", fields: { title: "Hello" } });
  expect(useContentStore().dirty).toBe(false);
  expect(useContentStore().entry?.hash).toBe("h2");
});

it("sends cleared optional fields in unset and a changed body", async () => {
  await setup();
  await w.get('[data-testid="field-subtitle"]').setValue("");
  await typeBody("New body");
  await w.get('[data-testid="content-save"]').trigger("submit"); await flushPromises();
  expect(update()).toHaveBeenCalledWith(expect.objectContaining({ fields: {}, unset: ["subtitle"], body: "New body" }));
});

it("makes no mutation call when nothing changed, including after reverting an edit", async () => {
  await setup();
  await w.get('[data-testid="field-title"]').setValue("X");
  await w.get('[data-testid="field-title"]').setValue("Welcome");
  expect(w.find('[data-testid="content-save"]').exists()).toBe(false);
  await expect(useContentStore().saveDraft()).resolves.toMatchObject({ id: "welcome" });
  expect(update()).not.toHaveBeenCalled();
});

it("shows validation helper paths and keeps the draft", async () => {
  const bad = new ApiError("BADREQ", "invalid", 400, { reason: "invalid_schema", details: [{ path: ["title"], message: "Too short" }] });
  await setup({ updateContentEntry: vi.fn(async () => { throw bad; }) });
  await w.get('[data-testid="field-title"]').setValue("x");
  await w.get('[data-testid="content-save"]').trigger("submit"); await flushPromises();
  expect(w.get('[data-testid="field-title-error"]').text()).toBe("title: Too short");
  expect(w.get('[data-testid="content-field-errors"]').text()).toContain("title: Too short");
  expect((w.get('[data-testid="field-title"]').element as HTMLInputElement).value).toBe("x");
});

it("checks required and pattern rules before sending, showing each message under its field", async () => {
  const strict = { ...collection, fields: { type: "object", required: true, properties: {
    title: { type: "string", required: true, notEmpty: true },
    subtitle: { type: "string", required: false, pattern: "^[A-Z]", patternMessage: "Start with a capital" },
  } } };
  await setup({ listContentCollections: async () => [strict] });
  await w.get('[data-testid="field-title"]').setValue("");
  await w.get('[data-testid="field-subtitle"]').setValue("lower");
  await w.get('[data-testid="content-save"]').trigger("submit"); await flushPromises();
  expect(update()).not.toHaveBeenCalled();
  expect(w.get('[data-testid="field-title-error"]').text()).toBe("title: required");
  expect(w.get('[data-testid="field-subtitle-error"]').text()).toBe("subtitle: Start with a capital");
  await w.get('[data-testid="field-title"]').setValue("Fixed");
  await w.get('[data-testid="field-subtitle"]').setValue("Upper");
  await w.get('[data-testid="content-save"]').trigger("submit"); await flushPromises();
  expect(update()).toHaveBeenCalledOnce();
  expect(useContentStore().fieldErrors).toEqual({});
  expect(w.find('[data-testid="field-title-error"]').text()).toBe("");
});

it("shows a daemon refusal at a nested path under that nested field", async () => {
  const nested = { ...collection, fields: { type: "object", required: true, properties: {
    title: { type: "string", required: true },
    seo: { type: "object", required: true, properties: { title: { type: "string", required: true } } },
  } } };
  const bad = new ApiError("BADREQ", "invalid", 422, { reason: "invalid_schema", details: [{ path: ["seo", "title"], message: "required" }] });
  await setup({ listContentCollections: async () => [nested], updateContentEntry: vi.fn(async () => { throw bad; }) }, entry({ fields: { title: "Welcome", seo: { title: "SEO" } } }));
  await w.get('[data-testid="field-title"]').setValue("Changed");
  await w.get('[data-testid="content-save"]').trigger("submit"); await flushPromises();
  expect(w.get('[data-testid="field-seo.title-error"]').text()).toBe("seo.title: required");
  expect(w.find('[data-testid="field-title-error"]').text()).toBe("");
});

it("shows a list file's problems under the item that has them", async () => {
  const products = { name: "blog", kind: "json", list: true, editable: true, reason: null, fields: { type: "object", required: true, properties: {
    sku: { type: "string", required: true, notEmpty: true, pattern: "^[A-Z]{2}-[0-9]{3}$", patternMessage: "Use two capitals, a dash and three digits" },
  } } };
  await setup({ listContentCollections: async () => [products] }, entry({ kind: "json", fields: [{ sku: "AB-123" }, { sku: "CD-456" }] }));
  const items = () => w.get('[data-testid="content-list"]').findAll(":scope > div");
  await items()[1].get('[data-testid="field-sku"]').setValue("abc");
  await w.get('[data-testid="content-save"]').trigger("submit"); await flushPromises();
  expect(update()).not.toHaveBeenCalled();
  expect(useContentStore().fieldErrors).toEqual({ "1.sku": "Use two capitals, a dash and three digits" });
  expect(items()[0].find('[data-testid="field-sku-error"]').text()).toBe("");
  expect(items()[1].get('[data-testid="field-sku-error"]').text()).toBe("sku: Use two capitals, a dash and three digits");
  // Removing the first item moves the message up with its item.
  await items()[0].get("button").trigger("click"); await flushPromises();
  expect(useContentStore().fieldErrors).toEqual({ "0.sku": "Use two capitals, a dash and three digits" });
  expect(items()[0].get('[data-testid="field-sku-error"]').text()).toBe("sku: Use two capitals, a dash and three digits");
});

it("keeps the draft on a branch change and offers reload and compare", async () => {
  const conflict = new ApiError("CONFLICT", "The project is now on content/b; the entry was opened on content/a", 409, { reason: "branch_changed" });
  const disk = entry({ branch: "content/b", hash: "h9", fields: { title: "Disk", subtitle: "Sub" } });
  let reads = 0;
  await setup({ updateContentEntry: vi.fn(async () => { throw conflict; }), contentEntry: async () => (reads++ ? disk : entry()) });
  await w.get('[data-testid="field-title"]').setValue("Mine");
  await w.get('[data-testid="content-save"]').trigger("submit"); await flushPromises();
  expect(w.get('[data-testid="content-conflict"]').text()).toContain("Your edits are kept");
  expect((w.get('[data-testid="field-title"]').element as HTMLInputElement).value).toBe("Mine");
  await w.get('[data-testid="content-compare"]').trigger("click"); await flushPromises();
  expect(w.get('[data-testid="content-compare-table"]').text()).toMatch(/title\s*Mine\s*Disk/);
  expect((w.get('[data-testid="field-title"]').element as HTMLInputElement).value).toBe("Mine");
  await w.get('[data-testid="content-reload"]').trigger("click"); await flushPromises();
  expect((w.get('[data-testid="field-title"]').element as HTMLInputElement).value).toBe("Disk");
  expect(useContentStore().entry?.branch).toBe("content/b");
  expect(w.find('[data-testid="content-conflict"]').exists()).toBe(false);
});

it("treats a stale hash as a conflict that retains input", async () => {
  const stale = new ApiError("CONFLICT", "The entry changed since it was opened; reload to compare", 409, { reason: "stale_content" });
  await setup({ updateContentEntry: vi.fn(async () => { throw stale; }) });
  await w.get('[data-testid="field-title"]').setValue("Mine");
  await w.get('[data-testid="content-save"]').trigger("submit"); await flushPromises();
  expect(w.find('[data-testid="content-compare"]').exists()).toBe(true);
  expect(useContentStore().draftFields.title).toBe("Mine");
});

// F2.1, F2.3, F4.1: a save the Live site refuses starts a draft named after the entry, with no
// naming prompt, and lands on it.
it("on the Live site a save starts a draft named after the entry and saves there, asking nothing", async () => {
  const needs = new ApiError("CHANGE_REQUIRED", "Start a task first", 409);
  const saved = vi.fn()
    .mockRejectedValueOnce(needs)
    .mockResolvedValueOnce(entry({ branch: "content/welcome", hash: "h2", fields: { title: "Mine", subtitle: "Sub" } }));
  const createChange = vi.fn(async (_p: string, title: string) => ({ branch: "content/welcome", title }));
  await setup({ updateContentEntry: saved, createChange, listChanges: async () => ({ changes: [], defaultBranch: "main" }), activeChange: async () => null }, entry({ branch: "main" }));
  await w.get('[data-testid="field-title"]').setValue("Mine");
  await w.get('[data-testid="content-save"]').trigger("submit"); await flushPromises();
  expect(document.body.querySelector("[role=dialog]")).toBeNull();
  expect(createChange).toHaveBeenCalledTimes(1);
  expect(createChange).toHaveBeenCalledWith("p", "Welcome");
  expect(useChangesStore().active).toEqual({ branch: "content/welcome", title: "Welcome" });
  expect(saved).toHaveBeenCalledTimes(2);
  expect(saved.mock.calls[1][0]).toMatchObject({ branch: "content/welcome", hash: "h1", fields: { title: "Mine" } });
  expect(useContentStore().dirty).toBe(false);
  expect(useContentStore().needsChange).toBe(false);
});

// F2.4: two saves refused before the first draft exists start one draft, and the edits land on it.
it("two saves refused on the Live site start one draft", async () => {
  const needs = new ApiError("CHANGE_REQUIRED", "Start a task first", 409);
  const saved = vi.fn()
    .mockRejectedValueOnce(needs).mockRejectedValueOnce(needs)
    .mockResolvedValue(entry({ branch: "content/welcome", hash: "h2", fields: { title: "Mine", subtitle: "Sub" } }));
  const createChange = vi.fn(async (_p: string, title: string) => ({ branch: "content/welcome", title }));
  await setup({ updateContentEntry: saved, createChange, listChanges: async () => ({ changes: [], defaultBranch: "main" }), activeChange: async () => null }, entry({ branch: "main" }));
  // Two different edits, each sent before the first draft exists.
  await w.get('[data-testid="field-title"]').setValue("Mine");
  const form = w.get('[data-testid="content-save"]');
  const first = form.trigger("submit");
  await w.get('[data-testid="field-subtitle"]').setValue("Also mine");
  await Promise.all([first, form.trigger("submit")]); await flushPromises();
  expect(createChange).toHaveBeenCalledTimes(1);
  expect(saved.mock.calls.slice(0, 2).map(c => c[0].branch)).toEqual(["main", "main"]);
  expect(saved.mock.calls.slice(2).every(c => c[0].branch === "content/welcome")).toBe(true);
  expect(saved.mock.calls.at(-1)![0]).toMatchObject({ branch: "content/welcome", fields: { title: "Mine", subtitle: "Also mine" } });
  expect(useContentStore().dirty).toBe(false);
  expect(document.body.querySelector("[role=dialog]")).toBeNull();
});

// F2.4: a Save pressed again while the draft is starting adds no second retry (it would save the
// same edit twice against one hash and show a false conflict).
it("a save pressed while the draft is starting is retried once with the rest", async () => {
  const needs = new ApiError("CHANGE_REQUIRED", "Start a task first", 409);
  const saved = vi.fn()
    .mockRejectedValueOnce(needs).mockRejectedValueOnce(needs)
    .mockResolvedValue(entry({ branch: "content/welcome", hash: "h2", fields: { title: "Mine", subtitle: "Also mine" } }));
  let finish!: (c: { branch: string; title: string }) => void;
  const createChange = vi.fn(() => new Promise<{ branch: string; title: string }>(r => { finish = r; }));
  await setup({ updateContentEntry: saved, createChange }, entry({ branch: "main" }));
  await w.get('[data-testid="field-title"]').setValue("Mine");
  await w.get('[data-testid="content-save"]').trigger("submit"); await flushPromises();
  expect(createChange).toHaveBeenCalledTimes(1);
  // The draft is still starting: a second edit and Save, refused on the Live site too.
  await w.get('[data-testid="field-subtitle"]').setValue("Also mine");
  await w.get('[data-testid="content-save"]').trigger("submit"); await flushPromises();
  finish({ branch: "content/welcome", title: "Welcome" }); await flushPromises();
  expect(createChange).toHaveBeenCalledTimes(1);
  expect(saved.mock.calls.map(c => c[0].branch)).toEqual(["main", "main", "content/welcome"]);
  expect(saved.mock.calls[2][0]).toMatchObject({ fields: { title: "Mine", subtitle: "Also mine" } });
  expect(useContentStore().dirty).toBe(false);
});

// F2.5, F2.6: a save the daemon takes (on a draft, or on main in a local-only project) starts no draft.
it("a save the daemon takes starts no draft", async () => {
  const createChange = vi.fn();
  for (const branch of ["main", "content/a"]) {
    await setup({ createChange, updateContentEntry: vi.fn(async () => entry({ branch, hash: "h2", fields: { title: "Mine", subtitle: "Sub" } })) }, entry({ branch }));
    await w.get('[data-testid="field-title"]').setValue("Mine");
    await w.get('[data-testid="content-save"]').trigger("submit"); await flushPromises();
    expect(update()).toHaveBeenCalledWith(expect.objectContaining({ branch }));
    expect(useContentStore().dirty).toBe(false);
  }
  expect(createChange).not.toHaveBeenCalled();
});

// F2.5: an edit begun on the Live site is saved on the draft something else (a chat, an upload) started since.
it("an entry edited on the Live site saves on the draft a chat message started since", async () => {
  await setup({ updateContentEntry: vi.fn(async () => entry({ branch: "content/chat", hash: "h2", fields: { title: "Mine", subtitle: "Sub" } })) }, entry({ branch: "main" }));
  await w.get('[data-testid="field-title"]').setValue("Mine");
  useChangesStore().active = { branch: "content/chat", title: "Chat" };
  await w.get('[data-testid="content-save"]').trigger("submit"); await flushPromises();
  expect(update()).toHaveBeenCalledWith(expect.objectContaining({ branch: "content/chat", hash: "h1", fields: { title: "Mine" } }));
  expect(useContentStore().dirty).toBe(false);
});

// A draft that can't start says why and keeps the edit.
it("keeps the edit and says why when the draft can't start", async () => {
  const saved = vi.fn().mockRejectedValue(new ApiError("CHANGE_REQUIRED", "Start a task first", 409));
  const createChange = vi.fn(async () => { throw new Error("Couldn't reach GitHub"); });
  await setup({ updateContentEntry: saved, createChange }, entry({ branch: "main" }));
  await w.get('[data-testid="field-title"]').setValue("Mine");
  await w.get('[data-testid="content-save"]').trigger("submit"); await flushPromises();
  expect(h.toastError).toHaveBeenCalledWith("Couldn't start a draft to save on", { description: "Couldn't reach GitHub" });
  expect(useContentStore().draftFields.title).toBe("Mine");
  expect(useContentStore().needsChange).toBe(false);
});

it("takes the live branch from the Changes store, so a master repo's live site is master", async () => {
  await setup({}, entry({ branch: "master" }));
  expect(useContentStore().liveBranch).toBe("main");
  useChangesStore().defaultBranch = "master";
  await flushPromises();
  expect(useContentStore().liveBranch).toBe("master");
});

it("keeps edits typed while a save is in flight", async () => {
  let release!: (v: unknown) => void;
  const hold = new Promise(r => { release = r; });
  await setup({ updateContentEntry: vi.fn(async () => { await hold; return entry({ hash: "h2", fields: { title: "Hello", subtitle: "Sub" } }); }) });
  await w.get('[data-testid="field-title"]').setValue("Hello");
  await w.get('[data-testid="content-save"]').trigger("submit");
  await w.get('[data-testid="field-subtitle"]').setValue("Typed during save");
  release(null); await flushPromises();
  const store = useContentStore();
  expect(store.entry?.hash).toBe("h2");
  expect(store.draftFields.subtitle).toBe("Typed during save");
  expect(store.dirty).toBe(true);
  expect(update()).toHaveBeenCalledTimes(1);
});

it("keeps the draft and reports the new branch when the resumed save conflicts", async () => {
  const stale = new ApiError("CONFLICT", "The entry changed since it was opened; reload to compare", 409, { reason: "stale_content" });
  const saved = vi.fn().mockRejectedValueOnce(new ApiError("CHANGE_REQUIRED", "Start a task first", 409)).mockRejectedValueOnce(stale);
  const createChange = vi.fn(async (_p: string, title: string) => ({ branch: "content/new", title }));
  const disk = entry({ branch: "content/new", hash: "h9", fields: { title: "Disk", subtitle: "Sub" } });
  let reads = 0;
  await setup({ updateContentEntry: saved, createChange, contentEntry: async () => (reads++ ? disk : entry({ branch: "main" })) }, entry({ branch: "main" }));
  await w.get('[data-testid="field-title"]').setValue("Mine");
  await w.get('[data-testid="content-save"]').trigger("submit"); await flushPromises();
  expect(w.find('[data-testid="content-needs-change"]').exists()).toBe(false);
  expect(w.get('[data-testid="content-conflict"]').text()).toContain("content/new");
  expect(useContentStore().draftFields.title).toBe("Mine");
  await w.get('[data-testid="content-compare"]').trigger("click"); await flushPromises();
  expect(w.get('[data-testid="content-compare-table"]').text()).toMatch(/title\s*Mine\s*Disk/);
  await w.get('[data-testid="content-reload"]').trigger("click"); await flushPromises();
  expect(useContentStore().entry?.branch).toBe("content/new");
});

it("opens and toggles a Blog body without dirtying the draft, then saves a body edit", async () => {
  await setup({}, entry({ body: "Intro\n\n* one\n" }));
  expect(w.find('[data-testid="body-rich"]').exists()).toBe(true);
  await setMode("raw");
  await setMode("rich");
  expect(useContentStore().dirty).toBe(false);
  await typeBody("Intro\n\n* one\n* two\n");
  expect(useContentStore().dirty).toBe(true);
  await w.get('[data-testid="content-save"]').trigger("submit"); await flushPromises();
  expect(update()).toHaveBeenCalledWith(expect.objectContaining({ fields: {}, body: "Intro\n\n* one\n* two\n" }));
});

it("keeps section MDX bodies raw-only", async () => {
  const sections = { ...collection, name: "sections", kind: "mdx" };
  await setup({ listContentCollections: async () => [sections] }, entry({ collection: "sections", id: "hero", kind: "mdx", body: "Plain text\n" }));
  expect(w.find('[data-testid="body-rich"]').exists()).toBe(false);
  expect(w.find('[data-testid="body-raw"]').exists()).toBe(true);
  expect(useContentStore().dirty).toBe(false);
});

it("sends a custom commit message only when the collection allows it", async () => {
  const allowed = { ...collection, allowCustomMessage: true };
  await setup({ listContentCollections: async () => [allowed] });
  useContentStore().commitMessage = "custom: note";
  await w.get('[data-testid="field-title"]').setValue("Hello");
  await w.get('[data-testid="content-save"]').trigger("submit"); await flushPromises();
  expect(update()).toHaveBeenCalledWith(expect.objectContaining({ message: "custom: note" }));
});

it("does not send a leftover commit message when allowCustomMessage is off", async () => {
  await setup();
  useContentStore().commitMessage = "should not send";
  await w.get('[data-testid="field-title"]').setValue("Hello");
  await w.get('[data-testid="content-save"]').trigger("submit"); await flushPromises();
  expect(update()).toHaveBeenCalledWith({
    project: "p", collection: "blog", id: "welcome", branch: "content/a", hash: "h1", fields: { title: "Hello" },
  });
});

it("clears the commit message when discarding", async () => {
  const allowed = { ...collection, allowCustomMessage: true };
  await setup({ listContentCollections: async () => [allowed] });
  const store = useContentStore();
  store.commitMessage = "typed subject";
  await w.get('[data-testid="field-title"]').setValue("Hello");
  expect(store.discard()).toBe(true);
  expect(store.commitMessage).toBe("");
});

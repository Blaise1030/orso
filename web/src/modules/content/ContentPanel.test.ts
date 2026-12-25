// @vitest-environment happy-dom
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { RouterView } from "vue-router";
import UInput from "@nuxt/ui/components/Input.vue";
import { contentRouter } from "@/test/contentRouter";
import { mount, flushPromises, type VueWrapper } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";
import { ApiError } from "@/core/api";
import { useProjectsStore } from "@/modules/projects";
import { useChangesStore } from "@/modules/changes";
import type { Project } from "@/core/types";
const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon, toastError: vi.fn() }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));
vi.mock("@/lib/toast", () => ({ toast: { warning: vi.fn(), success: vi.fn(), info: vi.fn(), dismiss: vi.fn(), error: h.toastError } }));
import { toast } from "@/lib/toast";
import { useAgentOutboxStore } from "@/modules/chat";
import { SETUP_TOOLKIT_PROMPT } from "./agentRequests";
import { REFRESH_DELAY_MS, useContentStore } from "./store";
/** A Nuxt UI component wrapper; its generic props type does not survive `findComponent`. */
type AnyWrapper = Omit<VueWrapper, "props"> & { props(key: string): unknown };
beforeEach(() => { vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] }); });
afterEach(() => { vi.useRealTimers(); vi.unstubAllGlobals(); });
/** Emit a file event and let its debounced refresh start. */
function fsChange(path: string) { h.daemon.emit({type:"fs.change",projectId:"p",path,kind:"modify"}); vi.advanceTimersByTime(REFRESH_DELAY_MS); }
const welcome = { collection: "blog", id: "welcome", path: "src/content/blog/en/welcome.md", kind: "markdown", source: "Original", fields: {title: "Welcome"}, body: "Original", branch: "main", hash: "abc" };
const spring = { ...welcome, id: "spring-launch", path: "src/content/blog/en/spring-launch.md", source: "Spring source", hash: "s1" };
const blog = { name: "blog", kind: "markdown", editable: true, reason: null };
async function setup(api: Record<string, unknown> = {}, start = "/p/p/content") {
 h.daemon = createFakeDaemon({
  listContentCollections: async () => [blog],
  listContentEntries: async () => [welcome, spring],
  contentEntry: async (_p: string, _c: string, id: string) => id === "spring-launch" ? spring : welcome,
  ...api,
 });
 setActivePinia(createPinia());
 const router = await contentRouter(start);
 await router.addRoute({ path: "/p/:id/preview", name: "project-preview", component: { template: "<p>Preview</p>" } });
 return mount(RouterView, { global: { plugins: [router] } });
}
it("lists collections, then entries, then opens the editor", async () => {
 const w = await setup(); await flushPromises();
 expect(w.vm.$route.path).toBe("/p/p/content/blog");
 expect(w.get('[data-collection-name="blog"]').attributes("aria-expanded")).toBe("true");
 await w.get('[data-entry-id="welcome"]').trigger("click"); await flushPromises();
 expect(w.vm.$route.path).toBe("/p/p/content/blog/welcome");
 expect(w.get('[data-testid="content-entry-title"]').text()).toBe("Welcome");
 expect(w.find('[data-testid="content-entry-list"]').exists()).toBe(true);
 w.unmount();
});
it("sidebar is one flat list in the order the catalog gives", async () => {
 const posts = { name: "posts", kind: "markdown", editable: true, reason: null, label: "Posts" };
 const legal = { name: "legal", kind: "markdown", editable: true, reason: null, label: "Legal" };
 const w = await setup({
  listContentCatalog: async () => ({
   collections: [posts, legal],
   nav: [{ name: "legal", label: "Legal", type: "collection" }, { name: "posts", label: "Posts", type: "collection" }],
  }),
  listContentCollections: async () => [posts, legal],
  listContentEntries: async () => [],
 }); await flushPromises();
 expect(w.findAll('[data-testid="content-collection"]').map(b => b.attributes("data-collection-name"))).toEqual(["legal", "posts"]);
 expect(w.find('[data-testid="content-nav-group"]').exists()).toBe(false);
 w.unmount();
});
function groupedSetup() {
 const col = (name: string, label: string) => ({ name, label, kind: "markdown", editable: true, reason: null });
 const collections = [col("guides", "Guides"), col("endpoints", "Endpoints"), col("posts", "Posts")];
 return setup({
  listContentCatalog: async () => ({
   collections,
   nav: [
    { name: "docs", label: "Docs", type: "group", children: [
     { name: "guides", label: "Guides", type: "collection" },
     { name: "api", label: "API", type: "group", children: [{ name: "endpoints", label: "Endpoints", type: "collection" }] },
     { name: "gone", type: "collection" },
    ] },
    { name: "empty", label: "Empty", type: "group", children: [{ name: "missing", type: "collection" }] },
    { name: "posts", label: "Posts", type: "collection" },
   ],
  }),
  listContentCollections: async () => collections,
  listContentEntries: async () => [],
 }, "/p/p/content/posts");
}
const names = (w: VueWrapper) => w.findAll("[data-collection-name]").map(c => c.attributes("data-collection-name"));
it("groups show as headings with their collections under them", async () => {
 const w = await groupedSetup(); await flushPromises();
 const docs = w.get('[data-group-name="docs"]');
 expect(docs.attributes("data-testid")).toBe("content-nav-group");
 expect(docs.text()).toContain("Docs");
 expect(docs.attributes("aria-expanded")).toBe("true");
 expect(w.get('[data-group-name="api"]').text()).toContain("API");
 // Entries the catalog does not list are left out, and a group left with nothing is dropped.
 expect(names(w)).toEqual(["guides", "endpoints", "posts"]);
 expect(w.find('[data-group-name="empty"]').exists()).toBe(false);
 await w.get('[data-collection-name="endpoints"]').trigger("click"); await flushPromises();
 expect(w.vm.$route.path).toBe("/p/p/content/endpoints");
 w.unmount();
});
it("a group heading collapses and expands its collections", async () => {
 const w = await groupedSetup(); await flushPromises();
 await w.get('[data-group-name="docs"]').trigger("click");
 expect(w.get('[data-group-name="docs"]').attributes("aria-expanded")).toBe("false");
 expect(names(w)).toEqual(["posts"]);
 await w.get('[data-group-name="docs"]').trigger("click");
 expect(w.get('[data-group-name="docs"]').attributes("aria-expanded")).toBe("true");
 expect(names(w)).toEqual(["guides", "endpoints", "posts"]);
 w.unmount();
});
it("a collapsed group opens when one of its collections is selected", async () => {
 const w = await groupedSetup(); await flushPromises();
 await w.get('[data-group-name="docs"]').trigger("click");
 expect(names(w)).toEqual(["posts"]);
 await (w.vm.$router as { push(p: string): Promise<unknown> }).push("/p/p/content/endpoints"); await flushPromises();
 expect(w.get('[data-group-name="docs"]').attributes("aria-expanded")).toBe("true");
 expect(w.get('[data-collection-name="endpoints"]').attributes("aria-expanded")).toBe("true");
 w.unmount();
});
it("the writer can still fold the group holding the open collection", async () => {
 const w = await groupedSetup(); await flushPromises();
 await (w.vm.$router as { push(p: string): Promise<unknown> }).push("/p/p/content/guides"); await flushPromises();
 await w.get('[data-group-name="docs"]').trigger("click");
 expect(w.get('[data-group-name="docs"]').attributes("aria-expanded")).toBe("false");
 expect(names(w)).toEqual(["posts"]);
 w.unmount();
});
it("a collapsed group shows its matching collections while filtering, then folds again", async () => {
 const w = await groupedSetup(); await flushPromises();
 await w.get('[data-group-name="docs"]').trigger("click");
 await w.get('[data-testid="content-collection-filter"]').setValue("guides");
 expect(w.get('[data-group-name="docs"]').attributes("aria-expanded")).toBe("true");
 expect(names(w)).toEqual(["guides"]);
 await w.get('[data-testid="content-collection-filter"]').setValue("");
 expect(w.get('[data-group-name="docs"]').attributes("aria-expanded")).toBe("false");
 expect(names(w)).toEqual(["posts"]);
 w.unmount();
});
it("the filter keeps a group for a matching collection, and a matching group whole", async () => {
 const w = await groupedSetup(); await flushPromises();
 await w.get('[data-testid="content-collection-filter"]').setValue("endpoints");
 expect(names(w)).toEqual(["endpoints"]);
 expect(w.find('[data-group-name="docs"]').exists()).toBe(true);
 await w.get('[data-testid="content-collection-filter"]').setValue("docs");
 expect(names(w)).toEqual(["guides", "endpoints"]);
 w.unmount();
});
it("sidebar entries show their icon, the default for an unknown one, and create uses its label", async () => {
 const news = { name: "news", label: "News", kind: "markdown", editable: true, reason: null, create: { label: "Add a newsletter" } };
 const photos = { name: "photos", label: "Photos", kind: "markdown", editable: true, reason: null };
 const w = await setup({
  listContentCatalog: async () => ({
   collections: [news, photos],
   nav: [
    { name: "news", label: "News", type: "collection", icon: "News01" },
    { name: "media", label: "Media", type: "group", icon: "Image01", children: [{ name: "photos", label: "Photos", type: "collection", icon: "NotAnIcon" }] },
   ],
  }),
  listContentCollections: async () => [news, photos],
  listContentEntries: async () => [],
 }, "/p/p/content/news");
 await vi.waitFor(async () => {
  await flushPromises();
  expect(w.get('[data-collection-name="news"]').attributes("data-icon")).toBe("i-hugeicons-news-01");
 }, { timeout: 10_000 });
 expect(w.get('[data-group-name="media"]').attributes("data-icon")).toBe("i-hugeicons-image-01");
 expect(w.get('[data-collection-name="photos"]').attributes("data-icon")).toBe("i-hugeicons-folder-01");
 expect(w.get('[data-testid="content-new-entry"]').text()).toBe("Add a newsletter");
 await w.get('[data-collection-name="photos"]').trigger("click"); await flushPromises();
 expect(w.get('[data-testid="content-new-entry"]').text()).toBe("New entry");
 w.unmount();
});
it("clicking file leaf opens entry", async () => {
 const about = { collection: "about", id: "about", path: "src/data/about.json", kind: "json", source: "{}", fields: { title: "About" }, branch: "main", hash: "h1" };
 const blogCol = { name: "blog", kind: "markdown", editable: true, reason: null };
 const w = await setup({
  listContentCatalog: async () => ({
   collections: [blogCol, { name: "about", kind: "json", singleton: "about", editable: true, reason: null }],
   nav: [
    { name: "blog", type: "collection" },
    { name: "about", type: "file" },
   ],
  }),
  listContentCollections: async () => [blogCol, { name: "about", kind: "json", singleton: "about", editable: true, reason: null }],
  listContentEntries: async (_p: string, c: string) => (c === "about" ? [about] : [welcome, spring]),
  contentEntry: async () => about,
 }, "/p/p/content/blog"); await flushPromises();
 expect(w.vm.$route.path).toBe("/p/p/content/blog");
 await w.get('[data-collection-name="about"]').trigger("click"); await flushPromises();
 expect(w.vm.$route.path).toBe("/p/p/content/about/about");
 w.unmount();
});
it("missing nav falls back to flat collections list", async () => {
 const w = await setup({ listContentCollections: async () => [blog] }); await flushPromises();
 expect(w.find('[data-collection-name="blog"]').exists()).toBe(true);
 expect(w.find('[data-testid="content-nav-group"]').exists()).toBe(false);
 w.unmount();
});
it("selects the first collection when entering content with none chosen", async () => {
 const help = { ...blog, name: "helpDocs" };
 const w = await setup({ listContentCollections: async () => [help, blog] }); await flushPromises();
 expect(w.vm.$route.path).toBe("/p/p/content/helpDocs");
 expect(w.get('[data-collection-name="helpDocs"]').attributes("aria-expanded")).toBe("true");
 w.unmount();
});
it("opens the collection and entry named in the URL", async () => {
 const contentEntry = vi.fn(async () => welcome);
 const w = await setup({ contentEntry }, "/p/p/content/blog/welcome"); await flushPromises();
 expect(contentEntry).toHaveBeenCalledWith("p", "blog", "welcome");
 expect(w.get('[data-testid="content-source"]').text()).toBe("Original");
 expect(w.get('[data-testid="content-entry-title"]').text()).toBe("Welcome");
 w.unmount();
});
it("opens a singleton's entry, with no list under it", async () => {
 const site = { collection: "site", id: "site", path: "src/content/site.json", kind: "json", source: "{}", fields: { title: "Site" }, branch: "main", hash: "h1" };
 const w = await setup({
  listContentCollections: async () => [{ name: "site", kind: "json", singleton: "site", editable: true, reason: null }],
  listContentEntries: async () => [site],
  contentEntry: async () => site,
 }, "/p/p/content/site"); await flushPromises();
 expect(w.vm.$route.path).toBe("/p/p/content/site/site");
 expect(w.get('[data-testid="content-entry-title"]').text()).toBe("Site");
 expect(w.find('[data-testid="content-entry-list"]').exists()).toBe(false);
 w.unmount();
});
it("offers Remove on a list collection's items only after the last one holding a read-only value", async () => {
 const fields = { type: "object", required: true, properties: { id: { type: "string", required: true, readonly: true }, name: { type: "string", required: true } } };
 const team = { collection: "team", id: "team", path: "src/content/team.json", kind: "json", source: "[]", fields: [{ id: "", name: "a" }, { id: "x", name: "b" }, { id: "", name: "c" }], branch: "main", hash: "h1" };
 const w = await setup({
  listContentCollections: async () => [{ name: "team", kind: "json", singleton: "team", list: true, fields, editable: true, reason: null }],
  listContentEntries: async () => [team],
  contentEntry: async () => team,
 }, "/p/p/content/team"); await flushPromises();
 expect(w.find('[data-testid="content-list"]').exists()).toBe(true);
 // The daemon matches items by position, so removing item 0 would move item 1's id.
 expect(w.findAll('[data-testid^="content-list-remove-"]').map(b => b.attributes("data-testid"))).toEqual(["content-list-remove-2"]);
 w.unmount();
});
function deferred<T>() {
 let resolve!: (value: T) => void;
 const promise = new Promise<T>(done => { resolve = done; });
 return {promise, resolve};
}
it("shows the list for a deep link once the catalog arrives", async () => {
 const catalog = deferred<typeof blog[]>();
 const w = await setup({ listContentCollections: () => catalog.promise }, "/p/p/content/blog");
 await flushPromises();
 expect(w.findAll('[data-testid="content-entry"]')).toHaveLength(0);
 expect(w.text()).not.toContain("No content collections");
 catalog.resolve([blog]); await flushPromises();
 expect(w.findAll('[data-testid="content-entry"]')).toHaveLength(2);
 w.unmount();
});
it("keeps a dirty draft open when leaving for another entry is refused", async () => {
 const w = await setup({}, "/p/p/content/blog/welcome"); await flushPromises();
 const store = useContentStore();
 store.draftSource = "Draft";
 vi.stubGlobal("confirm", vi.fn(() => false));
 await w.get('[data-entry-id="spring-launch"]').trigger("click"); await flushPromises();
 expect(w.vm.$route.path).toBe("/p/p/content/blog/welcome");
 expect(store.draftSource).toBe("Draft");
 w.unmount();
});
it("shows the neutral pane for a collection the sidebar hides", async () => {
 const legacy = { name: "legacy", kind: "markdown", editable: false, supportedForEditing: false, reason: "Pattern is not supported" };
 const w = await setup({ listContentCollections: async () => [blog, legacy] }, "/p/p/content/legacy"); await flushPromises();
 expect(w.findAll('[data-collection-name]').map(c => c.attributes("data-collection-name"))).toEqual(["blog"]);
 expect(w.text()).toContain("Choose a collection.");
 w.unmount();
});
it("offers create in an empty list and opens a read-only collection", async () => {
 const fields = { type: "object", required: true, properties: {} };
 const empty = await setup({ listContentCollections: async () => [{ ...blog, fields }], listContentEntries: async () => [] }); await flushPromises();
 expect(empty.text()).toContain("No entries yet");
 expect(empty.get('[data-testid="content-new-entry"]').attributes("disabled")).toBeUndefined();
 empty.unmount();
 const readOnly = await setup({ listContentCollections: async () => [{ ...blog, fields, editable: false, supportedForEditing: true, reason: "This collection is read-only" }] }); await flushPromises();
 await readOnly.get('[data-entry-id="welcome"]').trigger("click"); await flushPromises();
 expect(readOnly.vm.$route.path).toBe("/p/p/content/blog/welcome");
 expect(readOnly.get('[data-testid="content-read-only"]').text()).toBe("This collection is read-only");
 readOnly.unmount();
});
it("labels the collection list and filters it as you type", async () => {
 const help = { ...blog, name: "helpDocs" };
 const w = await setup({ listContentCollections: async () => [blog, help] }); await flushPromises();
 expect(w.find('[aria-label="Content collections"]').exists()).toBe(true);
 expect((w.findAllComponents(UInput).find(i => i.find('[data-testid="content-collection-filter"]').exists()) as unknown as AnyWrapper).props("icon")).toBe("i-hugeicons-search-01");
 await w.get('[data-testid="content-collection-filter"]').setValue("help");
 expect(w.findAll("[data-collection-name]").map(c => c.attributes("data-collection-name"))).toEqual(["helpDocs"]);
 await w.get('[data-testid="content-collection-filter"]').setValue("zzz");
 expect(w.get('[data-testid="content-collections-empty"]').text()).toBe("No matches");
 w.unmount();
});

it("renames the document from its slug field", async () => {
 const fields = { type: "object", required: true, properties: { title: { type: "string", required: true } } };
 const renamed = { ...welcome, id: "welcome-again", path: "src/content/blog/en/welcome-again.md", hash: "h2" };
 const rename = vi.fn(async () => ({ entry: renamed, entries: [renamed] }));
 const w = await setup({
  listContentCollections: async () => [{ ...blog, fields }],
  renameContentEntry: rename,
 }, "/p/p/content/blog/welcome"); await flushPromises();
 expect((w.get('[data-testid="content-slug"]').element as HTMLInputElement).value).toBe("welcome");
 // UFormField draws the required asterisk in CSS; the input carries `required`.
 expect(w.get('label[for="content-slug"]').text()).toBe("Slug");
 expect(w.get('[data-testid="content-slug"]').attributes("required")).toBeDefined();
 expect(w.find('[data-testid="field-title"]').exists()).toBe(true);
 await w.get('[data-testid="content-slug"]').setValue("welcome-again");
 await w.get('[data-testid="content-slug-apply"]').trigger("click"); await flushPromises();
 expect(rename).toHaveBeenCalledWith({ project: "p", collection: "blog", id: "welcome", slug: "welcome-again", branch: "main", hash: "abc" });
 expect(useContentStore().entry?.id).toBe("welcome-again");
 expect(w.vm.$route.path).toBe("/p/p/content/blog/welcome-again");
 w.unmount();
});

it("a rename whose draft starts after another project was opened renames nothing there", async () => {
 const fields = { type: "object", required: true, properties: { title: { type: "string", required: true } } };
 const rename = vi.fn().mockRejectedValue(new ApiError("CHANGE_REQUIRED", "Start a task first", 409));
 let started!: (c: { branch: string; title: string }) => void;
 const createChange = vi.fn(() => new Promise<{ branch: string; title: string }>(r => { started = r; }));
 const w = await setup({
  listContentCollections: async () => [{ ...blog, fields }], renameContentEntry: rename, createChange,
 }, "/p/p/content/blog/welcome"); await flushPromises();
 useChangesStore().projectId = "p";
 await w.get('[data-testid="content-slug"]').setValue("welcome-again");
 await w.get('[data-testid="content-slug-apply"]').trigger("click"); await flushPromises();
 expect(createChange).toHaveBeenCalledTimes(1);
 await w.vm.$router.push("/p/q/content/blog/spring-launch"); await flushPromises();
 Object.assign(useChangesStore(), { projectId: "q", active: { branch: "content/q", title: "Q" } });
 expect(useContentStore().entry?.id).toBe("spring-launch");
 started({ branch: "content/welcome", title: "Welcome" }); await flushPromises();
 expect(rename).toHaveBeenCalledTimes(1);
 w.unmount();
});

it("a rename refused after another project was opened starts no draft and renames nothing there", async () => {
 const fields = { type: "object", required: true, properties: { title: { type: "string", required: true } } };
 let refuse!: (e: unknown) => void;
 const rename = vi.fn(() => new Promise((_, reject) => { refuse = reject; }));
 const createChange = vi.fn(async (_p: string, title: string) => ({ branch: "content/x", title }));
 const w = await setup({
  listContentCollections: async () => [{ ...blog, fields }], renameContentEntry: rename, createChange,
 }, "/p/p/content/blog/welcome"); await flushPromises();
 useChangesStore().projectId = "p";
 await w.get('[data-testid="content-slug"]').setValue("welcome-again");
 await w.get('[data-testid="content-slug-apply"]').trigger("click"); await flushPromises();
 await w.vm.$router.push("/p/q/content/blog/spring-launch"); await flushPromises();
 useChangesStore().projectId = "q";
 expect(useContentStore().entry?.id).toBe("spring-launch");
 refuse(new ApiError("CHANGE_REQUIRED", "Start a task first", 409)); await flushPromises();
 expect(createChange).not.toHaveBeenCalled();
 expect(rename).toHaveBeenCalledTimes(1);
 w.unmount();
});

it("a save is still retried when the writer switches field language while its draft starts", async () => {
 const fields = { type: "object", required: true, properties: { title: { type: "string", required: true } } };
 const i18n = { scheme: "fields", default: "en", locales: ["en", "fr"] };
 const update = vi.fn().mockRejectedValueOnce(new ApiError("CHANGE_REQUIRED", "Start a task first", 409)).mockResolvedValue({ ...welcome, branch: "content/welcome", hash: "h2" });
 let started!: (c: { branch: string; title: string }) => void;
 const w = await setup({
  listContentCollections: async () => [{ ...blog, fields, i18n }], updateContentEntry: update,
  createChange: () => new Promise<{ branch: string; title: string }>(r => { started = r; }),
 }, "/p/p/content/blog/welcome"); await flushPromises();
 useChangesStore().projectId = "p";
 const store = useContentStore();
 store.draftFields = { ...store.draftFields, title: "Edited" };
 await store.saveDraft().catch(() => {}); await flushPromises();
 await store.switchLocale("fr");
 started({ branch: "content/welcome", title: "Welcome" }); await flushPromises();
 expect(update).toHaveBeenLastCalledWith(expect.objectContaining({ branch: "content/welcome" }));
 w.unmount();
});

it("a slug rename with edits made on the Live site lands on the draft started since", async () => {
 const fields = { type: "object", required: true, properties: { title: { type: "string", required: true } } };
 const renamed = { ...welcome, id: "welcome-again", branch: "content/chat", hash: "h3" };
 const update = vi.fn(async () => ({ ...welcome, branch: "content/chat", hash: "h2" }));
 const rename = vi.fn(async () => ({ entry: renamed, entries: [renamed] }));
 const w = await setup({
  listContentCollections: async () => [{ ...blog, fields }], updateContentEntry: update, renameContentEntry: rename,
 }, "/p/p/content/blog/welcome"); await flushPromises();
 useChangesStore().projectId = "p";
 useContentStore().draftFields = { ...useContentStore().draftFields, title: "Edited" };
 useChangesStore().active = { branch: "content/chat", title: "Chat" };
 await w.get('[data-testid="content-slug"]').setValue("welcome-again");
 await w.get('[data-testid="content-slug-apply"]').trigger("click"); await flushPromises();
 expect(update).toHaveBeenCalledWith(expect.objectContaining({ branch: "content/chat" }));
 expect(rename).toHaveBeenCalledWith(expect.objectContaining({ slug: "welcome-again", branch: "content/chat", hash: "h2" }));
 w.unmount();
});

it("a slug rename on the Live site starts a draft named after the entry and renames there", async () => {
 const fields = { type: "object", required: true, properties: { title: { type: "string", required: true } } };
 const onMain = new ApiError("CHANGE_REQUIRED", "Start a task first", 409);
 const renamed = { ...welcome, id: "welcome-again", branch: "content/welcome", hash: "h2" };
 const rename = vi.fn().mockRejectedValueOnce(onMain).mockResolvedValue({ entry: renamed, entries: [renamed] });
 const createChange = vi.fn(async (_p: string, title: string) => ({ branch: "content/welcome", title }));
 const w = await setup({
  listContentCollections: async () => [{ ...blog, fields }],
  renameContentEntry: rename, createChange,
 }, "/p/p/content/blog/welcome"); await flushPromises();
 useChangesStore().projectId = "p";
 await w.get('[data-testid="content-slug"]').setValue("welcome-again");
 await w.get('[data-testid="content-slug-apply"]').trigger("click"); await flushPromises();
 expect(createChange).toHaveBeenCalledWith("p", "Welcome");
 expect(rename).toHaveBeenLastCalledWith(expect.objectContaining({ id: "welcome", slug: "welcome-again", branch: "content/welcome" }));
 expect(useContentStore().entry?.id).toBe("welcome-again");
 expect(document.body.querySelector("[role=dialog]")).toBeNull();
 w.unmount();
});

it("leaves the slug to the schema when the collection declares one", async () => {
 const fields = { type: "object", required: true, properties: { title: { type: "string", required: true }, slug: { type: "string", required: true } } };
 const w = await setup({ listContentCollections: async () => [{ ...blog, fields }] }, "/p/p/content/blog/welcome"); await flushPromises();
 expect(w.find('[data-testid="content-slug-field"]').exists()).toBe(false);
 expect(w.find('[data-testid="field-slug"]').exists()).toBe(true);
 w.unmount();
});

it("restores the last collection's list when the tab reopens", async () => {
 const w = await setup({}, "/p/p/content/blog/welcome"); await flushPromises();
 await w.vm.$router.push("/other"); await w.vm.$router.push("/p/p/content"); await flushPromises();
 expect(w.vm.$route.path).toBe("/p/p/content/blog");
 w.unmount();
});
it("preserves a dirty draft on filesystem refresh and cancelled navigation", async () => {
 let onDisk = welcome;
 const w = await setup({ contentEntry: async () => onDisk }); await flushPromises(); const store = useContentStore();
 await store.selectCollection("blog"); await store.selectEntry("welcome"); store.draftSource = "Draft";
 // An unrelated file event does not flag the draft; a change to its file does.
 fsChange("notes.txt"); await flushPromises();
 expect(store.changedOnDisk).toBe(false);
 onDisk = {...welcome, source: "Changed", hash: "def"};
 fsChange(welcome.path); await flushPromises();
 expect(store.draftSource).toBe("Draft"); expect(store.dirty).toBe(true); expect(store.changedOnDisk).toBe(true);
 vi.stubGlobal("confirm", vi.fn(() => false)); await store.selectCollection("blog"); expect(store.entry?.id).toBe("welcome");
 w.unmount();
});
it("blocks leaving the Content tab until a dirty draft is discarded", async () => {
 const w = await setup(); await flushPromises(); const store = useContentStore();
 await store.selectCollection("blog"); await store.selectEntry("welcome"); store.draftSource = "Draft";
 vi.stubGlobal("confirm", vi.fn(() => false));
 await w.vm.$router.push("/other");
 expect(w.vm.$route.path).toBe("/p/p/content/blog"); expect(store.draftSource).toBe("Draft");
 vi.stubGlobal("confirm", vi.fn(() => true));
 await w.vm.$router.push("/other"); expect(w.vm.$route.path).toBe("/other");
 expect(store.dirty).toBe(false); expect(store.draftSource).toBe("Original");
 w.unmount();
});
it.each(["selection-first", "refresh-first"])("keeps the user's entry selection and clears loading during %s overlap", async (ordering) => {
 const selection = deferred<typeof spring>();
 const catalog = deferred<{name:string;kind:string;editable:boolean;reason:null}[]>();
 let holdCatalog = false;
 const w = await setup({
  listContentCollections: async () => holdCatalog ? catalog.promise : [blog],
  contentEntry: async (_project: string, _collection: string, id: string) => id === "spring-launch" ? selection.promise : welcome,
 });
 await flushPromises(); const store = useContentStore();
 await store.selectCollection("blog"); await store.selectEntry("welcome");
 holdCatalog = true;
 let chosen: Promise<void>;
 if (ordering === "selection-first") {
  chosen = store.selectEntry("spring-launch");
  fsChange(welcome.path);
 } else {
  fsChange(welcome.path);
  chosen = store.selectEntry("spring-launch");
 }
 await flushPromises(); expect(store.loading).toBe(true);
 selection.resolve(spring); await chosen;
 catalog.resolve([blog]); await flushPromises();
 expect(store.entry?.id).toBe("spring-launch");
 expect(store.draftSource).toBe("Spring source");
 expect(store.loading).toBe(false);
 expect(w.text()).not.toContain("Loading content…");
 w.unmount();
});
it("keeps showing a draft's form with Save disabled while the collection turns read-only", async () => {
 const site = { collection: "site", id: "site", path: "src/content/site.json", kind: "json", source: "{}", fields: { title: "Site" }, branch: "content/a", hash: "h1" };
 const fields = { type: "object", required: true, properties: { title: { type: "string", required: true } } };
 let editable = true;
 const w = await setup({
  listContentCollections: async () => [{ name: "site", kind: "json", fields, editable, reason: editable ? null : "This collection is read-only" }],
  listContentEntries: async () => [site], contentEntry: async () => site,
 }, "/p/p/content/site/site"); await flushPromises();
 await w.get('[data-testid="field-title"]').setValue("Edited"); await flushPromises();
 expect(w.get('[data-testid="content-save"]').attributes("disabled")).toBeUndefined();
 editable = false;
 fsChange("src/content/blog/en/other.md"); await flushPromises();
 expect(w.find('[data-testid="content-form"]').exists()).toBe(true);
 expect((w.get('[data-testid="field-title"]').element as HTMLInputElement).value).toBe("Edited");
 expect(w.get('[data-testid="content-read-only"]').text()).toBe("This collection is read-only");
 expect(w.get('[data-testid="content-save"]').attributes("disabled")).toBeDefined();
 editable = true;
 fsChange("src/content/blog/en/other.md"); await flushPromises();
 expect(w.find('[data-testid="content-read-only"]').exists()).toBe(false);
 expect(w.get('[data-testid="content-save"]').attributes("disabled")).toBeUndefined();
 w.unmount();
});
it("keeps read-only supported collections listed and hides only unsupported ones", async () => {
 const w = await setup({ listContentCollections: async () => [
  { name: "blog", kind: "markdown", editable: false, supportedForEditing: true, reason: "This collection is read-only" },
  { name: "legacy", kind: "markdown", editable: false, supportedForEditing: false, reason: "Pattern is not supported" },
 ] }); await flushPromises();
 const names = w.findAll('[data-testid="content-collection"]').map(c => c.text());
 expect(names).toContain("Blog"); expect(names).not.toContain("Legacy");
 w.unmount();
});
it("leaves collections hidden on purpose out of the list without a warning", async () => {
 const { toast } = await import("@/lib/toast");
 vi.mocked(toast.warning).mockClear();
 const w = await setup({ listContentCollections: async () => [
  blog,
  { name: "blogI18n", kind: "markdown", editable: false, supportedForEditing: false, hidden: true, reason: "Collection is hidden from orso" },
 ] }); await flushPromises();
 expect(w.findAll('[data-collection-name]').map(c => c.attributes("data-collection-name"))).toEqual(["blog"]);
 expect(toast.warning).not.toHaveBeenCalled();
 w.unmount();
 const mixed = await setup({ listContentCollections: async () => [
  blog,
  { name: "blogI18n", kind: "markdown", editable: false, supportedForEditing: false, hidden: true, reason: "Collection is hidden from orso" },
  { name: "legacy", kind: "markdown", editable: false, supportedForEditing: false, reason: "Collection is read-only" },
 ] }); await flushPromises();
 expect(toast.warning).toHaveBeenCalledWith("1 collection is hidden", { description: "legacy: Collection is read-only" });
 mixed.unmount();
});
it("explains an empty catalog: describe the content in orso.yml, with a help link and an agent action", async () => {
 const w = await setup({ listContentCollections: async () => [] }); await flushPromises();
 const empty = w.get('[data-testid="content-empty-catalog"]');
 expect(empty.text()).toContain("orso.yml");
 expect(empty.text()).not.toMatch(/orso\(\)|orsoGlob|orso-astro|integration/);
 expect(empty.find('a[href$="/help/orso-yml-content/"]').exists()).toBe(true);
 expect(w.get('[data-testid="content-setup-toolkit"]').text()).toBe("Ask the agent to set it up");
 expect(w.text()).not.toContain("Select a collection and entry");
 w.unmount();
 const listed = await setup(); await flushPromises();
 expect(listed.find('[data-testid="content-empty-catalog"]').exists()).toBe(false);
 listed.unmount();
});

it("asks the agent to write content in orso.yml from the empty catalog", async () => {
 const w = await setup({ listContentCollections: async () => [] }); await flushPromises();
 await w.get('[data-testid="content-setup-toolkit"]').trigger("click");
 expect(useAgentOutboxStore().messages[0]).toEqual({
  kind: "text",
  text: SETUP_TOOLKIT_PROMPT,
  submit: true,
 });
 expect(toast.info).toHaveBeenCalledWith("Asked the agent to set up the content");
 w.unmount();
});
const blogPreview = { ...blog, hasPreviewPath: true };
function withDevserver(devserver: Project["devserver"]) {
 useProjectsStore().projects = [{ id: "p", name: "P", port: 4321, devserver, autoApprove: false, repo: null }];
}

it("offers the split preview only when the collection has a preview path", async () => {
 const w = await setup({}, "/p/p/content/blog/welcome"); withDevserver("ready"); await flushPromises();
 expect(w.find('[data-testid="content-split-preview"]').exists()).toBe(false);
 expect(w.find('[data-testid="content-open-preview"]').exists()).toBe(false);
 w.unmount();
});

it("asks to start the preview in the split pane while it isn't ready", async () => {
 localStorage.setItem("orso.content.splitPreview", "1");
 const w = await setup({
  listContentCollections: async () => [{ ...blogPreview, editable: true, reason: null }],
 }, "/p/p/content/blog/welcome");
 withDevserver("crashed"); await flushPromises();
 expect(w.get('[data-testid="content-split-pane"]').text()).toContain("Start the preview");
 localStorage.removeItem("orso.content.splitPreview");
 w.unmount();
});

it("shows the entry's preview beside the editor, and remembers the choice", async () => {
 localStorage.removeItem("orso.content.splitPreview");
 const w = await setup({
  listContentCollections: async () => [{ ...blogPreview, editable: true, reason: null }],
  resolveContentPreviewPath: vi.fn(async () => ({ path: "/blog/welcome/" })),
  previewAccess: async () => ({ port: 4999, token: "pt" }),
 }, "/p/p/content/blog/welcome");
 withDevserver("ready"); await flushPromises();
 expect(w.find('[data-testid="content-split-pane"]').exists()).toBe(false);
 await w.get('[data-testid="content-split-preview"]').trigger("click"); await flushPromises();
 // Full height beside the editor, in the browser frame, on the entry's page.
 const pane = w.get('[data-testid="content-split-pane"]');
 expect(pane.get("iframe").attributes("src")).toBe("http://127.0.0.1:4999/blog/welcome/");
 expect(localStorage.getItem("orso.content.splitPreview")).toBe("1");
 await w.get('[data-testid="content-split-preview"]').trigger("click"); await flushPromises();
 expect(w.find('[data-testid="content-split-pane"]').exists()).toBe(false);
 w.unmount();
});

it("reloads the split preview after a save, for sites that don't reload on a content file", async () => {
 localStorage.setItem("orso.content.splitPreview", "1");
 const w = await setup({
  listContentCollections: async () => [{ ...blogPreview, fields: { type: "object", required: true, properties: { title: { type: "string", required: true } } }, editable: true, reason: null }],
  resolveContentPreviewPath: vi.fn(async () => ({ path: "/blog/welcome/" })),
  previewAccess: async () => ({ port: 4999, token: "pt" }),
  updateContentEntry: vi.fn(async () => ({ ...welcome, fields: { title: "Edited" }, hash: "def" })),
 }, "/p/p/content/blog/welcome");
 withDevserver("ready"); await flushPromises();
 const before = w.get('[data-testid="content-split-pane"] iframe').element;
 await w.get('[data-testid="field-title"]').setValue("Edited");
 await w.get('[data-testid="content-save"]').trigger("submit"); await flushPromises();
 expect(w.get('[data-testid="content-split-pane"] iframe').element).not.toBe(before);
 localStorage.removeItem("orso.content.splitPreview");
 w.unmount();
});

it("says why in the split pane when the entry's page can't be found", async () => {
 localStorage.setItem("orso.content.splitPreview", "1");
 const w = await setup({
  listContentCollections: async () => [{ ...blogPreview, editable: true, reason: null }],
  resolveContentPreviewPath: vi.fn(async () => { throw new ApiError("UNKNOWN", "preview path failed", 502); }),
  previewAccess: async () => ({ port: 4999, token: "pt" }),
 }, "/p/p/content/blog/welcome");
 withDevserver("ready"); await flushPromises();
 expect(w.get('[data-testid="content-split-pane"]').text()).toContain("preview path failed");
 localStorage.removeItem("orso.content.splitPreview");
 w.unmount();
});

it("clears the previous project's catalog while the next project loads", async () => {
 const w = await setup(); await flushPromises(); const store = useContentStore();
 const opening = store.open("other");
 expect(store.collections).toEqual([]);
 await opening; w.unmount();
});
it("shows saved media library images from the project's media folder", async () => {
 const fields = { type: "object", required: true, properties: { title: { type: "string", required: true }, image: { type: "image", required: false } } };
 const withImage = { ...welcome, fields: { title: "Welcome", image: "/uploads/cover.png" }, body: "![Team](/uploads/team.png)\n" };
 const raw = (project: string, path: string) => `http://daemon/raw/${project}/${path}`;
 const w = await setup({
  listContentCatalog: async () => ({ collections: [{ ...blog, fields }], media: { input: "public/uploads", output: "/uploads" } }),
  listContentCollections: async () => [{ ...blog, fields }],
  contentEntry: async () => withImage,
  rawFileUrl: raw,
 }, "/p/p/content/blog/welcome"); await flushPromises();
 expect(w.get('[data-testid="field-image-uploader"] img').attributes("src")).toBe(raw("p", "public/uploads/cover.png"));
 expect(w.get('[data-testid="body-rich"] img').attributes("src")).toBe(raw("p", "public/uploads/team.png"));
 w.unmount();
});
it("opens Media from the sidebar in place of a collection, and leaves it for a collection", async () => {
 const listMedia = vi.fn(async () => ({ library: "default", input: "public/uploads", output: "/uploads", path: "", folders: [], files: [{ name: "b.png", path: "b.png", url: "/uploads/b.png", size: 8 }], page: 1, perPage: 60, total: 1 }));
 const w = await setup({
  listContentCatalog: async () => ({ collections: [blog], media: { input: "public/uploads", output: "/uploads" } }),
  listContentCollections: async () => [blog],
  listContentEntries: async () => [],
  listMedia,
  rawFileUrl: (project: string, path: string) => `http://daemon/raw/${project}/${path}`,
 }, "/p/p/content/blog"); await flushPromises();
 await w.get('[data-testid="content-media"]').trigger("click"); await flushPromises();
 expect(listMedia).toHaveBeenCalledWith("p", "default", expect.objectContaining({ path: "" }));
 expect(w.get('[data-testid="media-library"] [data-media-name="b.png"] img').attributes("src")).toBe("http://daemon/raw/p/public/uploads/b.png");
 await w.get('[data-collection-name="blog"]').trigger("click"); await flushPromises();
 expect(w.find('[data-testid="media-library"]').exists()).toBe(false);
 w.unmount();
});
it("lists no Media without a media library", async () => {
 const w = await setup({ listContentCatalog: async () => ({ collections: [blog] }), listContentCollections: async () => [blog], listContentEntries: async () => [] }); await flushPromises();
 expect(w.find('[data-testid="content-collections-sidebar"]').exists()).toBe(true);
 expect(w.find('[data-testid="content-media"]').exists()).toBe(false);
 w.unmount();
});
async function editSite(api: Record<string, unknown>, properties: Record<string, unknown> = { title: { type: "string", required: true, notEmpty: true } }) {
 const site = { collection: "site", id: "site", path: "src/content/site.json", kind: "json", source: "{}", fields: { title: "Site" }, branch: "content/a", hash: "h1" };
 const fields = { type: "object", required: true, properties };
 return setup({
  listContentCollections: async () => [{ name: "site", kind: "json", fields, editable: true, reason: null }],
  listContentEntries: async () => [site], contentEntry: async () => site, ...api,
 }, "/p/p/content/site/site");
}
it("shows a save that failed for a reason that is no field problem as a toast, not a box in the form", async () => {
 h.toastError.mockClear();
 const w = await editSite({ updateContentEntry: vi.fn(async () => { throw new ApiError("IO", "The disk is full", 500); }) }); await flushPromises();
 await w.get('[data-testid="field-title"]').setValue("Edited");
 await w.get('[data-testid="content-save"]').trigger("submit"); await flushPromises();
 expect(h.toastError).toHaveBeenCalledWith("Couldn't save the page", { id: "content-save", description: "The disk is full" });
 expect(w.find('[data-testid="content-save-error"]').exists()).toBe(false);
 expect(w.find('[data-testid="content-field-errors"]').exists()).toBe(false);
 expect((w.get('[data-testid="field-title"]').element as HTMLInputElement).value).toBe("Edited");
 w.unmount();
});
it("keeps a draft that breaks the field rules inline, under its fields, with no toast", async () => {
 h.toastError.mockClear();
 const updateContentEntry = vi.fn();
 const w = await editSite({ updateContentEntry }); await flushPromises();
 await w.get('[data-testid="field-title"]').setValue("");
 await w.get('[data-testid="content-save"]').trigger("submit"); await flushPromises();
 expect(updateContentEntry).not.toHaveBeenCalled();
 expect(w.get('[data-testid="content-save-error"]').text()).toContain("Some fields need fixing");
 expect(w.get('[data-testid="content-field-errors"]').text()).toContain("title: required");
 expect(h.toastError).not.toHaveBeenCalled();
 w.unmount();
});
it("keeps a refusal that names fields inline, under its fields, with no toast", async () => {
 h.toastError.mockClear();
 const bad = new ApiError("BADREQ", "invalid", 400, { reason: "invalid_schema", details: [{ path: ["title"], message: "Too short" }] });
 const w = await editSite({ updateContentEntry: vi.fn(async () => { throw bad; }) }); await flushPromises();
 await w.get('[data-testid="field-title"]').setValue("x");
 await w.get('[data-testid="content-save"]').trigger("submit"); await flushPromises();
 expect(w.get('[data-testid="content-field-errors"]').text()).toContain("title: Too short");
 expect(w.get('[data-testid="content-save-error"]').text()).toContain("invalid");
 expect(h.toastError).not.toHaveBeenCalled();
 w.unmount();
});
it("toasts when Reload entry or Compare fails from the conflict notice", async () => {
 h.toastError.mockClear();
 let reading: () => unknown = () => ({ collection: "site", id: "site", path: "src/content/site.json", kind: "json", source: "{}", fields: { title: "Site" }, branch: "content/a", hash: "h1" });
 const w = await editSite({
  contentEntry: async () => reading(),
  updateContentEntry: vi.fn(async () => { throw new ApiError("CONFLICT", "The entry changed", 409, { reason: "stale_content" }); }),
 }); await flushPromises();
 await w.get('[data-testid="field-title"]').setValue("Edited");
 await w.get('[data-testid="content-save"]').trigger("submit"); await flushPromises();
 expect(w.find('[data-testid="content-conflict"]').exists()).toBe(true);
 expect(h.toastError).not.toHaveBeenCalled();
 reading = () => { throw new Error("The daemon is not reachable"); };
 await w.get('[data-testid="content-reload"]').trigger("click"); await flushPromises();
 expect(h.toastError).toHaveBeenLastCalledWith("Couldn't reload the page", { id: "content-reload", description: "The daemon is not reachable" });
 await w.get('[data-testid="content-compare"]').trigger("click"); await flushPromises();
 expect(h.toastError).toHaveBeenLastCalledWith("Couldn't compare with the saved page", { id: "content-compare", description: "The daemon is not reachable" });
 expect(w.find('[data-testid="content-save-error"]').exists()).toBe(false);
 w.unmount();
});

it("lists the open collection's entries in the sidebar, which stays beside the editor", async () => {
 const w = await setup({
  listContentCollections: async () => [blog, { ...blog, name: "guides" }],
  listContentEntries: async (_p: string, c: string) => (c === "blog" ? [welcome, { ...welcome, id: "second-post" }] : []),
  contentEntry: async (_p: string, _c: string, id: string) => ({ ...welcome, id }),
 }, "/p/p/content/blog"); await flushPromises();
 const items = () => w.findAll("[data-testid=\"content-entry\"]").map(e => e.text());
 expect(items()).toEqual(["Second post", "Welcome"]);
 await w.get('[data-entry-id="welcome"]').trigger("click"); await flushPromises();
 expect(w.vm.$route.path).toBe("/p/p/content/blog/welcome");
 expect(w.get('[data-testid="content-entry-title"]').text()).toBe("Welcome");
 // The sidebar is still there: the entry is current in it, and another opens in its place.
 expect(w.get('[data-entry-id="welcome"]').attributes("aria-current")).toBe("page");
 await w.get('[data-entry-id="second-post"]').trigger("click"); await flushPromises();
 expect(w.get('[data-testid="content-entry-title"]').text()).toBe("Second post");
 // The filter finds entries too.
 await w.get('[data-testid="content-collection-filter"]').setValue("welc");
 expect(items()).toEqual(["Welcome"]);
 await w.get('[data-testid="content-collection-filter"]').setValue("");
 // Folding and unfolding the collection leaves the open entry alone.
 await w.get('[data-collection-name="blog"]').trigger("click");
 expect(items()).toEqual([]);
 await w.get('[data-collection-name="blog"]').trigger("click"); await flushPromises();
 expect(items()).toEqual(["Second post", "Welcome"]);
 expect(w.vm.$route.path).toBe("/p/p/content/blog/second-post");
 w.unmount();
});

it("starts a new entry from the sidebar while another is open, and Media asks before dropping it", async () => {
 const fields = { type: "object", required: true, properties: { title: { type: "string", required: true } } };
 const w = await setup({
  listContentCatalog: async () => ({ collections: [{ ...blog, fields }], nav: [], media: [{ name: "media", input: "public", output: "/" }] }),
  listContentCollections: async () => [{ ...blog, fields }],
 }, "/p/p/content/blog/welcome"); await flushPromises();
 const store = useContentStore();
 await w.get('[data-testid="content-new-entry"]').trigger("click"); await flushPromises();
 expect(store.creating).toBe(true);
 expect(w.vm.$route.path).toBe("/p/p/content/blog");
 // The names already in the list were still known when the new one was picked.
 expect(w.findAll('[data-testid="content-entry"]')).toHaveLength(2);
 vi.stubGlobal("confirm", vi.fn(() => false));
 await w.get('[data-testid="content-media"]').trigger("click"); await flushPromises();
 expect(store.creating).toBe(true);
 w.unmount();
});

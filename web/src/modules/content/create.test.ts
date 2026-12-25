// @vitest-environment happy-dom
import { afterEach, expect, it, vi } from "vitest";
import { RouterView } from "vue-router";
import { contentRouter } from "@/test/contentRouter";
import { mount, flushPromises, type VueWrapper } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";
import { ApiError } from "@/core/api";
import type { FieldDescriptor } from "@/core/types";
const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));
const toastMock = vi.hoisted(() => ({ error: vi.fn(), success: vi.fn(), warning: vi.fn(), info: vi.fn(), dismiss: vi.fn() }));
vi.mock("@/lib/toast", () => ({ toast: toastMock }));
import { useContentStore } from "./store";
import { useChangesStore } from "@/modules/changes";
import { localizeStartingFields, startingFields, today } from "./create";

const blogFields: FieldDescriptor = { type: "object", required: true, properties: {
  title: { type: "string", required: true },
  description: { type: "string", required: true },
  pubDate: { type: "date", required: true },
  coverImage: { type: "image", required: false },
  tags: { type: "array", required: false, default: [], items: { type: "string", required: true } },
} };
const blog = { name: "blog", kind: "markdown", editable: true, reason: null, loader: {}, fields: blogFields };
const site = { name: "site", kind: "json", singleton: "site", editable: true, reason: null, loader: {}, fields: { type: "object", required: true, properties: {} } };
const hero = { name: "heroes", kind: "markdown", editable: true, reason: null, loader: {}, fields: { type: "object", required: true, properties: {
  image: { type: "image", required: true },
} } };
const notes = { ...blog, name: "notes", fields: { type: "object", required: true, properties: { title: { type: "string", required: true } } } };
const saved = { collection: "blog", id: "spring-launch", path: "src/content/blog/en/spring-launch.md", kind: "markdown", source: "S", fields: { title: "Spring launch!" }, body: "", branch: "content/x", hash: "h1" };

it("starts entries from defaults, the title, today, and empty required values", () => {
  expect(startingFields(blogFields, "Hello", "2026-10-11")).toEqual({ fields: { title: "Hello", description: "", pubDate: "2026-10-11", tags: [] } });
  expect(today(new Date(2026, 0, 5))).toBe("2026-01-05");
  const section: FieldDescriptor = { type: "union", required: true, discriminator: "type", variants: [
    { type: "object", required: true, properties: { type: { type: "literal", required: true, values: ["hero"] }, heading: { type: "string", required: true }, count: { type: "number", required: true }, on: { type: "boolean", required: false } } },
  ] };
  expect(startingFields(section, "T", "2026-10-11")).toEqual({ fields: { type: "hero", heading: "", count: 0 } });
});

it("fills a schema slug field with the entry's own slug", () => {
  const withSlug: FieldDescriptor = { type: "object", required: true, properties: {
    title: { type: "string", required: true },
    slug: { type: "string", required: true },
    note: { type: "string", required: false },
  } };
  expect(startingFields(withSlug, "Untitled", "2026-10-31", "untitled")).toEqual({ fields: { title: "Untitled", slug: "untitled" } });
  // A nested slug is not the document's address and stays empty.
  const nested: FieldDescriptor = { type: "object", required: true, properties: {
    seo: { type: "object", required: true, properties: { slug: { type: "string", required: true } } },
  } };
  expect(startingFields(nested, "T", "2026-10-31", "untitled")).toEqual({ fields: { seo: { slug: "" } } });
});

it("starts required references and images empty, and refuses an unsupported one", () => {
  expect(startingFields(hero.fields as FieldDescriptor, "T")).toEqual({ fields: { image: "" } });
  expect(startingFields({ type: "object", required: true, properties: { custom: { type: "unsupported", required: true, reason: "Unknown refinement" } } }, "T"))
    .toEqual({ reason: expect.stringContaining("custom") });
  expect(startingFields({ type: "object", required: true, properties: { image: { type: "image", required: true, default: "./a.png" } } }, "T"))
    .toEqual({ fields: { image: "./a.png" } });
});

it("starts a required colour empty", () => {
  expect(startingFields({ type: "object", required: true, properties: { accent: { type: "color", required: true } } }, "T"))
    .toEqual({ fields: { accent: "" } });
});

it("wraps localized starting values as a map for the default language", () => {
  const schema = {
    type: "object" as const, required: true,
    properties: {
      title: { type: "string" as const, required: true, localized: true },
      price: { type: "number" as const, required: true },
    },
  };
  expect(localizeStartingFields(schema, { title: "Untitled", price: 0 }, "en"))
    .toEqual({ title: { en: "Untitled" }, price: 0 });
});

let w: VueWrapper | null = null;
afterEach(() => { w?.unmount(); w = null; document.body.innerHTML = ""; });
const el = <T extends HTMLElement = HTMLElement>(id: string) => document.body.querySelector(`[data-testid="${id}"]`) as T | null;
async function setup(api: Record<string, unknown> = {}, collections: object[] = [blog, site, hero], branch: string | null = "content/x") {
  h.daemon = createFakeDaemon({
    listContentCollections: async () => collections,
    listContentEntries: vi.fn(async () => []),
    contentEntry: async () => saved,
    createContentEntry: vi.fn(async () => saved),
    ...api,
  });
  setActivePinia(createPinia());
  useChangesStore().projectId = "p";
  if (branch) useChangesStore().active = { branch, title: "X" };
  const router = await contentRouter();
  w = mount(RouterView, { global: { plugins: [router] }, attachTo: document.body });
  await flushPromises();
  return w;
}
async function choose(name: string) {
  const button = document.body.querySelector<HTMLElement>(`[data-testid="content-collection"][data-collection-name="${name}"]`)!;
  // The first collection opens by itself; a click would fold it.
  if (button.getAttribute("aria-expanded") !== "true") button.click();
  await flushPromises();
}

const untitled = { ...saved, id: "untitled", path: "src/content/blog/en/untitled.md", fields: { title: "Untitled" } };

it("a file picked first in a new entry on the Live site keeps the entry open and fills its field", async () => {
  const guides = { name: "guides", kind: "markdown", editable: true, reason: null, loader: {}, fields: { type: "object", required: true, properties: {
    title: { type: "string", required: true }, brochure: { type: "file", required: false },
  } } };
  const listing = { library: "files", input: "public/files", output: "/files", path: "", folders: [], files: [], page: 1, perPage: 60, total: 0 };
  const stored = { name: "brochure.pdf", path: "brochure.pdf", url: "/files/brochure.pdf", size: 1 };
  const uploadMedia = vi.fn().mockRejectedValueOnce(new ApiError("CHANGE_REQUIRED", "Start a change first", 409)).mockResolvedValue({ files: [stored] });
  await setup({
    listMedia: async () => listing, uploadMedia,
    createChange: async (_p: string, title: string) => ({ branch: "content/media", title }),
    contentEntry: async () => { throw new ApiError("ENOENT", "No such entry", 404); },
  }, [guides], null);
  useContentStore().media = [{ name: "files", input: "public/files", output: "/files" }];
  await choose("guides");
  el("content-new-entry")!.click(); await flushPromises();
  const input = el<HTMLInputElement>("field-brochure-file")!;
  Object.defineProperty(input, "files", { value: [new File(["x"], "brochure.pdf", { type: "application/pdf" })], configurable: true });
  input.dispatchEvent(new Event("change", { bubbles: true })); await flushPromises();
  expect(uploadMedia).toHaveBeenCalledTimes(2);
  expect(useContentStore().creating).toBe(true);
  expect(useContentStore().draftFields.brochure).toBe("/files/brochure.pdf");
});

it("opens a new entry as an unsaved draft and creates it on save", async () => {
  const createContentEntry = vi.fn(async () => untitled);
  const w = await setup({ createContentEntry });
  await choose("blog");
  el("content-new-entry")!.click(); await flushPromises();
  // No file is written yet: the form opens with the schema's defaults.
  expect(createContentEntry).not.toHaveBeenCalled();
  expect(el<HTMLInputElement>("content-slug")!.value).toBe("untitled");
  expect(el<HTMLInputElement>("field-title")!.value).toBe("Untitled");
  expect(el("content-form")).not.toBeNull();
  const input = el<HTMLInputElement>("field-title")!;
  input.value = "Spring launch!";
  input.dispatchEvent(new Event("input")); await flushPromises();
  el("content-save")!.click(); await flushPromises();
  expect(createContentEntry).toHaveBeenCalledWith({
    project: "p", collection: "blog", slug: "untitled", branch: "content/x",
    fields: { title: "Spring launch!", description: "", pubDate: today(), tags: [] }, body: "",
  });
  expect(useContentStore().entry?.id).toBe("untitled");
  expect(useContentStore().creating).toBe(false);
  expect(w.vm.$route.path).toBe("/p/p/content/blog/untitled");
});

it("shows a refused create as a toast: the new entry's form has no other place for it", async () => {
  toastMock.error.mockClear();
  const createContentEntry = vi.fn(async () => { throw new ApiError("CONFLICT", "untitled already exists", 409); });
  await setup({ createContentEntry });
  await choose("blog");
  el("content-new-entry")!.click(); await flushPromises();
  el("content-save")!.click(); await flushPromises();
  expect(toastMock.error).toHaveBeenCalledWith("Couldn't create the page", { id: "content-create", description: "untitled already exists" });
  expect(useContentStore().creating).toBe(true);
  expect(el("content-save-error")).toBeNull();
});

it("discards a new entry without creating anything", async () => {
  const createContentEntry = vi.fn();
  await setup({ createContentEntry });
  await choose("blog");
  el("content-new-entry")!.click(); await flushPromises();
  el("content-discard")!.click(); await flushPromises();
  expect(createContentEntry).not.toHaveBeenCalled();
  expect(useContentStore().creating).toBe(false);
  expect(el("content-entry-list")).not.toBeNull();
});

it("asks before the page closes on a new entry, also when only its address changed", async () => {
  await setup();
  await choose("blog");
  const closes = () => window.dispatchEvent(new Event("beforeunload", { cancelable: true }));
  expect(closes()).toBe(true);
  el("content-new-entry")!.click(); await flushPromises();
  expect(useContentStore().dirty).toBe(false);
  expect(closes()).toBe(false);
  el("content-discard")!.click(); await flushPromises();
  expect(closes()).toBe(true);
});

it("walks past the untitled slugs the collection already has", async () => {
  await setup({ listContentEntries: async () => [{ ...saved, id: "untitled" }, { ...saved, id: "untitled-2" }] });
  await choose("blog");
  el("content-new-entry")!.click(); await flushPromises();
  expect(el<HTMLInputElement>("content-slug")!.value).toBe("untitled-3");
});

it("leaves the draft open when the collection rejects the save", async () => {
  const createContentEntry = vi.fn().mockRejectedValue(new ApiError("BADREQ", "Content does not match the collection schema", 422, {
    reason: "invalid_schema",
    details: [{ path: ["description"], message: "Required" }],
  }));
  await setup({ createContentEntry });
  await choose("blog");
  el("content-new-entry")!.click(); await flushPromises();
  el("content-save")!.click(); await flushPromises();
  const store = useContentStore();
  expect(store.creating).toBe(true);
  expect(el("content-field-errors")!.textContent).toContain("description: Required");
  expect(el("content-form")).not.toBeNull();
});

it("creates a document whose required reference has no default", async () => {
  const help = { name: "helpDocs", kind: "markdown", editable: true, reason: null, fields: {
    type: "object", required: true, properties: {
      title: { type: "string", required: true },
      section: { type: "reference", required: true, collection: "helpCategories" },
    },
  } };
  const createContentEntry = vi.fn(async () => ({ ...untitled, collection: "helpDocs", id: "untitled" }));
  await setup({ createContentEntry, listContentCollections: async () => [help], listContentEntries: async () => [] });
  await choose("helpDocs");
  expect(el<HTMLButtonElement>("content-new-entry")!.disabled).toBe(false);
  el("content-new-entry")!.click(); await flushPromises();
  expect(el("content-form")).not.toBeNull();
  expect(el("field-section")).not.toBeNull();
});

it("offers no Create for the singleton, but opens a form for a required image", async () => {
  await setup();
  await choose("site");
  expect(el("content-new-entry")).toBeNull();
  await choose("heroes");
  expect(el<HTMLButtonElement>("content-new-entry")!.disabled).toBe(false);
  el("content-new-entry")!.click(); await flushPromises();
  expect(el("field-image-uploader")).not.toBeNull();
});

it("disables create when a required field cannot be edited at all", async () => {
  const custom = { name: "raw", kind: "markdown", editable: true, reason: null, fields: {
    type: "object", required: true, properties: {
      title: { type: "string", required: true },
      custom: { type: "unsupported", required: true, reason: "Unknown refinement" },
    },
  } };
  await setup({ listContentCollections: async () => [custom] });
  await choose("raw");
  expect(el<HTMLButtonElement>("content-new-entry")!.disabled).toBe(true);
  expect(el<HTMLButtonElement>("content-new-entry")!.title).toContain("custom");
});

// F2.1, F2.3: saving a new entry on the Live site starts a draft named after it and creates it there.
it("on main saving a new entry starts a draft named after it, asking nothing", async () => {
  const createContentEntry = vi.fn()
    .mockRejectedValueOnce(new ApiError("CHANGE_REQUIRED", "Start a task first", 409))
    .mockResolvedValueOnce(untitled);
  const createChange = vi.fn(async (_p: string, title: string) => ({ branch: "content/spring-launch", title }));
  // The refused create wrote nothing, so the new draft has no such entry yet.
  const contentEntry = async () => { throw new ApiError("ENOENT", "no such entry", 404); };
  await setup({ createContentEntry, createChange, contentEntry }, [blog], null);
  await choose("blog");
  el("content-new-entry")!.click(); await flushPromises();
  const input = el<HTMLInputElement>("field-title")!;
  input.value = "Spring launch!";
  input.dispatchEvent(new Event("input")); await flushPromises();
  el("content-save")!.click(); await flushPromises();
  expect(document.body.querySelector("[role=dialog]")).toBeNull();
  expect(createChange).toHaveBeenCalledWith("p", "Spring launch!");
  await vi.waitFor(() => expect(createContentEntry).toHaveBeenCalledTimes(2));
  expect(createContentEntry).toHaveBeenLastCalledWith(expect.objectContaining({ branch: "content/spring-launch", slug: "untitled", fields: expect.objectContaining({ title: "Spring launch!" }) }));
  expect(useContentStore().entry?.id).toBe("untitled");
  expect(useContentStore().needsChange).toBe(false);
  expect(el("content-needs-change")).toBeNull();
});

const docsFields: FieldDescriptor = { type: "object", required: true, properties: { title: { type: "string", required: true } } };
const docs = (filename: string) => ({
  name: "docs", kind: "markdown", editable: true, reason: null, loader: { base: "docs", pattern: "**/*.md" }, fields: docsFields,
  filename, view: { fields: [], layout: "tree", node: "index.md", foldersFirst: true },
});
const doc = (id: string) => ({ collection: "docs", id, path: `docs/${id}.md`, kind: "markdown" });
const docEntries = async () => [doc("0-start"), doc("a/index"), doc("a/b")];

it("lists a tree collection by folder, folders first, and a folder's name opens its node entry", async () => {
  const contentEntry = vi.fn(async (_p: string, _c: string, id: string) => ({ ...saved, collection: "docs", id, path: `docs/${id}.md`, fields: { title: "Section A" } }));
  const w = await setup({ listContentEntries: docEntries, contentEntry }, [docs("{primary}.md")]);
  await choose("docs");
  const tree = el("content-entry-tree")!;
  const top = [...tree.children].map(li => li.getAttribute("data-tree-folder") ?? li.getAttribute("data-entry-id"));
  expect(top).toEqual(["a", "0-start"]);
  const folder = tree.querySelector<HTMLElement>('[data-tree-folder="a"]')!;
  expect(folder.getAttribute("aria-expanded")).toBe("false");
  expect(document.body.querySelector('[data-entry-id="a/b"]')).toBeNull();
  folder.querySelector<HTMLElement>('[data-testid="content-tree-toggle"]')!.click(); await flushPromises();
  expect(folder.getAttribute("aria-expanded")).toBe("true");
  expect(document.body.querySelector('[data-entry-id="a/b"]')).not.toBeNull();
  expect(document.body.querySelector('[data-entry-id="a/index"]')).toBeNull();
  folder.querySelector<HTMLElement>('[data-testid="content-tree-node"]')!.click(); await flushPromises();
  expect(contentEntry.mock.calls.map(c => c[2])).toContain("a/index");
  expect(w.vm.$route.path).toBe("/p/p/content/docs/a/index");
});

it("creates an entry inside the folder its New entry button belongs to", async () => {
  const createContentEntry = vi.fn(async () => ({ ...saved, collection: "docs", id: "a/hello", path: "docs/a/hello.md" }));
  await setup({ listContentEntries: docEntries, createContentEntry }, [docs("{primary}.md")]);
  await choose("docs");
  document.body.querySelector<HTMLElement>('[data-tree-folder="a"] [data-testid="content-tree-new-entry"]')!.click(); await flushPromises();
  const input = el<HTMLInputElement>("field-title")!;
  input.value = "Hello";
  input.dispatchEvent(new Event("input")); await flushPromises();
  expect(useContentStore().entry?.id).toBe("a/hello");
  el("content-save")!.click(); await flushPromises();
  expect(createContentEntry).toHaveBeenCalledWith(expect.objectContaining({ collection: "docs", folder: "a", slug: "untitled" }));
});

it("names an entry from the collection's root when the template starts with /, whatever the folder", async () => {
  const createContentEntry = vi.fn(async () => ({ ...saved, collection: "docs", id: "2026/hello", path: "docs/2026/hello.md" }));
  await setup({ listContentEntries: docEntries, createContentEntry }, [docs("/{year}/{primary}.md")]);
  await choose("docs");
  document.body.querySelector<HTMLElement>('[data-tree-folder="a"] [data-testid="content-tree-new-entry"]')!.click(); await flushPromises();
  const input = el<HTMLInputElement>("field-title")!;
  input.value = "Hello";
  input.dispatchEvent(new Event("input")); await flushPromises();
  expect(useContentStore().entry?.id).toBe(`${new Date().getFullYear()}/hello`);
});

it("offers an untitled name the folder does not have yet", async () => {
  await setup({ listContentEntries: async () => [doc("a/index"), doc("a/untitled")] }, [docs("")]);
  await choose("docs");
  document.body.querySelector<HTMLElement>('[data-tree-folder="a"] [data-testid="content-tree-new-entry"]')!.click(); await flushPromises();
  expect(el<HTMLInputElement>("content-slug")!.value).toBe("untitled-2");
});

it("names from the untitled base when the title is cleared, not from the generated path", async () => {
  const createContentEntry = vi.fn(async () => ({ ...saved, collection: "docs", id: "untitled/index", path: "docs/untitled/index.md" }));
  await setup({ listContentEntries: docEntries, createContentEntry }, [docs("{primary}/index.md")]);
  await choose("docs");
  el("content-new-entry")!.click(); await flushPromises();
  const input = el<HTMLInputElement>("field-title")!;
  input.value = "";
  input.dispatchEvent(new Event("input")); await flushPromises();
  expect(useContentStore().entry?.id).toBe("untitled/index");
  el("content-save")!.click(); await flushPromises();
  expect(createContentEntry).toHaveBeenCalledWith(expect.objectContaining({ slug: "untitled" }));
});

it("unfolds every folder while filtering, and its toggle says so", async () => {
  await setup({ listContentEntries: docEntries }, [docs("{primary}.md")]);
  await choose("docs");
  const filter = el<HTMLInputElement>("content-collection-filter")!;
  filter.value = "b";
  filter.dispatchEvent(new Event("input")); await flushPromises();
  expect(document.body.querySelector('[data-entry-id="a/b"]')).not.toBeNull();
  const toggle = document.body.querySelector<HTMLButtonElement>('[data-tree-folder="a"] [data-testid="content-tree-toggle"]')!;
  expect(toggle.getAttribute("aria-label")).toBe("Fold a");
  expect(toggle.disabled).toBe(true);
  // The folder's name still opens its node, which the filter left out.
  expect(document.body.querySelector('[data-tree-folder="a"] [data-testid="content-tree-node"]')!.getAttribute("data-node-id")).toBe("a/index");
});

it("counts untitled names at the root when the template starts with /", async () => {
  await setup({ listContentEntries: async () => [doc("a/index"), doc("untitled")] }, [docs("/{primary}.md")]);
  await choose("docs");
  document.body.querySelector<HTMLElement>('[data-tree-folder="a"] [data-testid="content-tree-new-entry"]')!.click(); await flushPromises();
  expect(useContentStore().creation?.base).toBe("untitled-2");
});

it("shows that a new entry is being saved, and takes no second Save or Discard until it is", async () => {
  let finish: (created: unknown) => void = () => {};
  await setup({ createContentEntry: vi.fn(() => new Promise((resolve) => { finish = resolve; })) }, [notes]);
  await choose("notes");
  el("content-new-entry")!.click(); await flushPromises();
  expect(el("content-save")!.textContent).toContain("Save");
  el("content-save")!.click(); await flushPromises();
  expect(el("content-save")!.textContent).toContain("Saving…");
  expect(el<HTMLButtonElement>("content-save")!.disabled).toBe(true);
  expect(el<HTMLButtonElement>("content-discard")!.disabled).toBe(true);
  finish({ ...saved, collection: "notes", fields: { title: "Untitled" } }); await flushPromises();
  expect(el("content-save")).toBeNull();
});

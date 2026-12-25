// @vitest-environment happy-dom
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { createPinia, setActivePinia } from "pinia";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";
import { ApiError } from "@/core/api";
const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));
const toastMock = vi.hoisted(() => ({ error: vi.fn(), success: vi.fn(), warning: vi.fn(), info: vi.fn(), dismiss: vi.fn() }));
vi.mock("@/lib/toast", () => ({ toast: toastMock }));
import { useContentStore } from "./store";

/** What a failed save, reload or compare tells the designer: a toast, or the field errors in the form. */
const blog = { name: "blog", kind: "markdown", editable: true, reason: null, fields: { type: "object", required: true, properties: {
  title: { type: "string", required: true, notEmpty: true },
} } };
const entry = (over = {}) => ({ collection: "blog", id: "welcome", path: "src/content/blog/en/welcome.md", kind: "markdown", source: "S", fields: { title: "Welcome" }, body: "Body", branch: "content/a", hash: "h1", ...over });

async function opened(api: Record<string, unknown> = {}) {
  h.daemon = createFakeDaemon({
    listContentCollections: async () => [blog], listContentEntries: async () => [entry()],
    contentEntry: async () => entry(), updateContentEntry: vi.fn(async () => entry({ hash: "h2" })), ...api,
  });
  setActivePinia(createPinia());
  const store = useContentStore();
  await store.open("p");
  await store.selectCollection("blog");
  await store.selectEntry("welcome");
  return store;
}
beforeEach(() => { vi.clearAllMocks(); });
afterEach(() => { vi.unstubAllGlobals(); });

it("toasts a save refused for a reason that is no field problem, and sets no inline error", async () => {
  const store = await opened({ updateContentEntry: vi.fn(async () => { throw new ApiError("IO", "The disk is full", 500); }) });
  store.draftFields.title = "Edited";
  await expect(store.saveDraft()).rejects.toThrow("The disk is full");
  expect(toastMock.error).toHaveBeenCalledTimes(1);
  expect(toastMock.error).toHaveBeenCalledWith("Couldn't save the page", { id: "content-save", description: "The disk is full" });
  expect(store.saveError).toBeNull();
  expect(store.fieldErrors).toEqual({});
  expect(store.draftFields.title).toBe("Edited");
});

it("toasts a save that never reached the daemon (a plain Error) with its message", async () => {
  const store = await opened({ updateContentEntry: vi.fn(async () => { throw new Error("Failed to fetch"); }) });
  store.draftFields.title = "Edited";
  await expect(store.saveDraft()).rejects.toThrow();
  expect(toastMock.error).toHaveBeenCalledWith("Couldn't save the page", { id: "content-save", description: "Failed to fetch" });
  expect(store.saveError).toBeNull();
});

it("keeps a draft that fails the field rules inline and toasts nothing", async () => {
  const updateContentEntry = vi.fn();
  const store = await opened({ updateContentEntry });
  store.draftFields.title = "";
  await expect(store.saveDraft()).rejects.toThrow("Some fields need fixing");
  expect(updateContentEntry).not.toHaveBeenCalled();
  expect(store.saveError).toBe("Some fields need fixing before this can be saved");
  expect(store.fieldErrors).toEqual({ title: "required" });
  expect(toastMock.error).not.toHaveBeenCalled();
});

it("keeps a refusal whose details name fields inline and toasts nothing", async () => {
  const bad = new ApiError("BADREQ", "invalid", 400, { reason: "invalid_schema", details: [{ path: ["title"], message: "Too short" }] });
  const store = await opened({ updateContentEntry: vi.fn(async () => { throw bad; }) });
  store.draftFields.title = "x";
  await expect(store.saveDraft()).rejects.toBe(bad);
  expect(store.fieldErrors).toEqual({ title: "Too short" });
  expect(store.saveError).toBe("invalid");
  expect(toastMock.error).not.toHaveBeenCalled();
});

it("leaves a conflict to the conflict view and a save on main to Create Change, with no toast", async () => {
  const conflict = new ApiError("CONFLICT", "The entry changed on disk", 409, { reason: "stale_content" });
  const store = await opened({ updateContentEntry: vi.fn(async () => { throw conflict; }) });
  store.draftFields.title = "Edited";
  await expect(store.saveDraft()).rejects.toBe(conflict);
  expect(store.conflict?.reason).toBe("stale_content");
  const needsChange = new ApiError("CHANGE_REQUIRED", "Start a change first", 409);
  (h.daemon.api as unknown as { updateContentEntry: ReturnType<typeof vi.fn> }).updateContentEntry.mockRejectedValueOnce(needsChange);
  await expect(store.saveDraft()).rejects.toBe(needsChange);
  expect(store.needsChange).toBe(true);
  expect(toastMock.error).not.toHaveBeenCalled();
});

it("a second failed save reuses the toast id with the latest reason, and a good save closes it", async () => {
  const updateContentEntry = vi.fn()
    .mockRejectedValueOnce(new Error("first reason")).mockRejectedValueOnce(new Error("second reason"))
    .mockResolvedValueOnce(entry({ hash: "h2" }));
  const store = await opened({ updateContentEntry });
  store.draftFields.title = "Edited";
  await expect(store.saveDraft()).rejects.toThrow(); await expect(store.saveDraft()).rejects.toThrow();
  expect(toastMock.error.mock.calls.map(c => [c[1].id, c[1].description])).toEqual([["content-save", "first reason"], ["content-save", "second reason"]]);
  expect(toastMock.dismiss).not.toHaveBeenCalled();
  await store.saveDraft();
  expect(toastMock.dismiss).toHaveBeenCalledWith("content-save");
});

it("ignores a save that fails after the project switched", async () => {
  let fail: (err: Error) => void = () => {};
  const store = await opened({ updateContentEntry: vi.fn(() => new Promise((_, reject) => { fail = reject; })) });
  store.draftFields.title = "Edited";
  const saving = store.saveDraft();
  vi.stubGlobal("confirm", () => true); // leaving a dirty draft asks first; the designer agrees
  await store.open("other");
  fail(new Error("too late"));
  await expect(saving).rejects.toThrow("too late");
  expect(toastMock.error).not.toHaveBeenCalled();
});

it("ignores a reload or compare that fails after the project switched", async () => {
  let fail: (err: Error) => void = () => {};
  let reading: () => Promise<unknown> = async () => entry();
  const store = await opened({ contentEntry: vi.fn(() => reading()) });
  reading = () => new Promise((_, reject) => { fail = reject; });
  const reloading = store.reload();
  await store.open("other");
  fail(new Error("too late"));
  await reloading;
  reading = () => new Promise((_, reject) => { fail = reject; });
  const comparing = store.compare();
  await store.open("another");
  fail(new Error("too late"));
  await comparing;
  expect(toastMock.error).not.toHaveBeenCalled();
});

it("toasts a failed rename and a failed translation under their own ids", async () => {
  const store = await opened({
    renameContentEntry: vi.fn(async () => { throw new ApiError("CONFLICT", "That name is taken", 409); }),
    createContentTranslation: vi.fn(async () => { throw new Error("No space left"); }),
  });
  await expect(store.renameEntry("hello")).rejects.toThrow("That name is taken");
  expect(toastMock.error).toHaveBeenLastCalledWith("Couldn't rename the page", { id: "content-rename", description: "That name is taken" });
  await store.createTranslation("fr");
  expect(toastMock.error).toHaveBeenLastCalledWith("Couldn't create the translation", { id: "content-translate", description: "No space left" });
  expect(store.saveError).toBeNull();
});

it("toasts a failed create, which has no dialog to show it, and leaves a failed delete to its dialog", async () => {
  const store = await opened({
    contentImpact: vi.fn(async () => ({ references: [], assets: [], proseLinks: [] })),
    deleteContentEntry: vi.fn(async () => { throw new ApiError("IO", "Cannot delete", 500); }),
    createContentEntry: vi.fn(async () => { throw new ApiError("CONFLICT", "welcome already exists", 409); }),
  });
  await store.startLifecycle();
  await expect(store.confirmLifecycle()).rejects.toThrow("Cannot delete");
  expect(store.lifecycle?.error).toBe("Cannot delete");
  expect(store.saveError).toBeNull();
  expect(toastMock.error).not.toHaveBeenCalled();
  store.cancelLifecycle();
  store.startCreate("blog");
  await expect(store.confirmCreate("content/a")).rejects.toThrow("welcome already exists");
  expect(toastMock.error).toHaveBeenCalledTimes(1);
  expect(toastMock.error).toHaveBeenCalledWith("Couldn't create the page", { id: "content-create", description: "welcome already exists" });
  expect(store.saveError).toBeNull();
});

it("closes an earlier save-failure toast when the next save ends inline instead", async () => {
  const updateContentEntry = vi.fn()
    .mockRejectedValueOnce(new Error("The disk is full"))
    .mockRejectedValueOnce(new ApiError("CONFLICT", "The entry changed", 409, { reason: "stale_content" }))
    .mockRejectedValueOnce(new ApiError("BADREQ", "invalid", 400, { reason: "invalid_schema", details: [{ path: ["title"], message: "Too short" }] }));
  const store = await opened({ updateContentEntry });
  store.draftFields.title = "Edited";
  await expect(store.saveDraft()).rejects.toThrow();
  expect(toastMock.dismiss).not.toHaveBeenCalled();
  await expect(store.saveDraft()).rejects.toThrow();
  expect(toastMock.dismiss).toHaveBeenCalledTimes(1);
  expect(toastMock.dismiss).toHaveBeenLastCalledWith("content-save");
  await expect(store.saveDraft()).rejects.toThrow();
  expect(toastMock.dismiss).toHaveBeenCalledTimes(2);
  expect(toastMock.error).toHaveBeenCalledTimes(1);
});

it("ignores a save that fails after another entry was opened", async () => {
  let fail: (err: Error) => void = () => {};
  const other = entry({ id: "spring", path: "src/content/blog/en/spring.md", hash: "s1" });
  const store = await opened({
    listContentEntries: async () => [entry(), other],
    contentEntry: async (_p: string, _c: string, id: string) => id === "spring" ? other : entry(),
    updateContentEntry: vi.fn(() => new Promise((_, reject) => { fail = reject; })),
  });
  store.draftFields.title = "Edited";
  const saving = store.saveDraft();
  vi.stubGlobal("confirm", () => true);
  await store.selectEntry("spring");
  expect(store.entry?.id).toBe("spring");
  fail(new Error("too late"));
  await expect(saving).rejects.toThrow("too late");
  expect(toastMock.error).not.toHaveBeenCalled();
});

it("toasts a failed reload and a failed compare, and a good one closes its own toast", async () => {
  let reading: () => unknown = () => entry();
  const store = await opened({ contentEntry: vi.fn(async () => reading()) });
  reading = () => { throw new Error("The daemon is not reachable"); };
  await store.reload();
  expect(toastMock.error).toHaveBeenLastCalledWith("Couldn't reload the page", { id: "content-reload", description: "The daemon is not reachable" });
  expect(store.saveError).toBeNull();
  reading = () => { throw new Error("Still down"); };
  await store.compare();
  expect(toastMock.error).toHaveBeenLastCalledWith("Couldn't compare with the saved page", { id: "content-compare", description: "Still down" });
  reading = () => entry();
  await store.reload();
  expect(toastMock.dismiss).toHaveBeenCalledWith("content-reload");
  await store.compare();
  expect(toastMock.dismiss).toHaveBeenCalledWith("content-compare");
  expect(toastMock.error).toHaveBeenCalledTimes(2);
});

/** A new entry with one image added but not saved: its preview address is `blob:cat`. */
const cat = { clientId: "c1", alt: "A cat", filename: "cat.png", file: new File(["cat"], "cat.png"), previewUrl: "blob:cat" };
const upload = { clientId: "c1", alt: "A cat", filename: "cat.png", file: cat.file };
async function newEntryWithImage(createContentEntry: unknown, collection: Record<string, unknown> = blog) {
  URL.revokeObjectURL = vi.fn();
  const store = await opened({ listContentCollections: async () => [collection], createContentEntry });
  store.startCreate("blog");
  store.addImage(cat);
  return store;
}

it("uploads the images of a new entry's fields and body when it is created, in place of their previews", async () => {
  const createContentEntry = vi.fn(async () => entry({ id: "cats" }));
  const store = await newEntryWithImage(createContentEntry);
  const dog = { ...cat, clientId: "d1", filename: "dog.png", previewUrl: "blob:dog" };
  store.addImage(dog);
  store.addImage({ ...cat, clientId: "gone", previewUrl: "blob:gone" }); // the writer took this one out again
  store.draftFields = { title: "Cats", cover: "blob:cat" };
  store.draftBody = "Look:\n\n![A dog](blob:dog)\n";
  await store.confirmCreate("content/a");
  expect(createContentEntry).toHaveBeenCalledTimes(1);
  expect(createContentEntry).toHaveBeenCalledWith(
    expect.objectContaining({ fields: { title: "Cats", cover: "orso-image:c1" }, body: "Look:\n\n![A dog](orso-image:d1)\n" }),
    [upload, { ...upload, clientId: "d1", filename: "dog.png" }],
  );
  expect(store.pendingImages).toEqual([]);
});

it("uploads the images of a new list file's items when it is created, and keeps their previews when it is refused", async () => {
  const createContentEntry = vi.fn()
    .mockRejectedValueOnce(new Error("Failed to fetch"))
    .mockResolvedValueOnce(entry({ id: "cats", kind: "json", fields: [] }));
  const store = await newEntryWithImage(createContentEntry, { ...blog, kind: "json", list: true });
  store.draftItems = [{ title: "One" }, { title: "Two", cover: "blob:cat" }];
  await expect(store.confirmCreate("content/a")).rejects.toThrow("Failed to fetch");
  expect(store.creating).toBe(true);
  expect(store.draftItems).toEqual([{ title: "One" }, { title: "Two", cover: "blob:cat" }]);
  expect(store.pendingImages).toEqual([cat]);
  await store.confirmCreate("content/a");
  expect(createContentEntry).toHaveBeenLastCalledWith(
    expect.objectContaining({ items: [{ title: "One" }, { title: "Two", cover: "orso-image:c1" }] }),
    [upload],
  );
});

it("keeps a new entry open with its image when the upload is refused, and the next save sends it again", async () => {
  const createContentEntry = vi.fn()
    .mockRejectedValueOnce(new ApiError("CHANGE_REQUIRED", "Start a change first", 409))
    .mockRejectedValueOnce(new ApiError("BADREQ", "cat.png: not a valid PNG image", 400, { reason: "unsupported_image" }))
    .mockResolvedValueOnce(entry({ id: "cats" }));
  const store = await newEntryWithImage(createContentEntry);
  store.draftBody = "![A cat](blob:cat)\n";
  const kept = () => {
    expect(store.creating).toBe(true);
    expect(store.draftBody).toBe("![A cat](blob:cat)\n");
    expect(store.pendingImages).toEqual([cat]);
    expect(URL.revokeObjectURL).not.toHaveBeenCalled();
  };
  await expect(store.confirmCreate("main")).rejects.toThrow("Start a change first");
  kept();
  await expect(store.resumeSave("content/a")).rejects.toThrow("not a valid PNG");
  kept();
  expect(toastMock.error).toHaveBeenCalledWith("Couldn't create the page", { id: "content-create", description: "cat.png: not a valid PNG image" });
  await store.confirmCreate("content/a");
  for (const call of createContentEntry.mock.calls) expect(call).toEqual([expect.objectContaining({ body: "![A cat](orso-image:c1)\n" }), [upload]]);
  expect(createContentEntry).toHaveBeenCalledTimes(3);
  expect(store.creating).toBe(false);
});

it("keeps what is typed and added to a new entry while it is being created, on top of the created entry", async () => {
  let finish: (created: unknown) => void = () => {};
  const createContentEntry = vi.fn(() => new Promise((resolve) => { finish = resolve; }));
  const store = await newEntryWithImage(createContentEntry);
  store.draftFields = { title: "Cats" };
  store.draftBody = "![A cat](blob:cat)\n";
  const saving = store.confirmCreate("content/a");
  const dog = { ...cat, clientId: "d1", previewUrl: "blob:dog" };
  store.addImage(dog);
  store.draftBody += "![A dog](blob:dog)\n";
  finish({ ...entry({ id: "cats", fields: { title: "Cats" }, body: "![A cat](cat.png)\n" }), images: { c1: { path: "src/cat.png", link: "cat.png" } } });
  await saving;
  expect(store.creating).toBe(false);
  expect(store.entry?.id).toBe("cats");
  expect(store.draftBody).toBe("![A cat](cat.png)\n![A dog](blob:dog)\n");
  expect(store.pendingImages).toEqual([dog]);
  expect(store.dirty).toBe(true);
});

it("leaves another new entry alone when the one discarded before it finishes being created", async () => {
  let finish: (created: unknown) => void = () => {};
  const store = await newEntryWithImage(vi.fn(() => new Promise((resolve) => { finish = resolve; })));
  const saving = store.confirmCreate("content/a");
  store.discardCreate();
  store.startCreate("blog");
  store.draftFields = { title: "Second" };
  finish(entry({ id: "first" }));
  await saving;
  expect(store.creating).toBe(true);
  expect(store.draftFields).toEqual({ title: "Second" });
});

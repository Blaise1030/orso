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

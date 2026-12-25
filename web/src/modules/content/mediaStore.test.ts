import { beforeEach, expect, it, vi } from "vitest";
import { createPinia, setActivePinia } from "pinia";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";
import { ApiError } from "@/core/api";
import type { MediaFile, MediaListing } from "@/core/types";
const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));
import { useMediaLibraryStore } from "./mediaStore";
import { useChangesStore } from "@/modules/changes";

const file = (name: string, path = name): MediaFile => ({ name, path, url: `/uploads/${path}`, size: 8 });
const listing = (files: MediaFile[], over: Partial<MediaListing> = {}): MediaListing => ({
  library: "default", input: "public/uploads", output: "/uploads", path: "", folders: [], files, page: 1, perPage: 2, total: files.length, ...over,
});

let listMedia: ReturnType<typeof vi.fn>;
beforeEach(() => {
  listMedia = vi.fn(async () => listing([file("a.png"), file("b.png")], { total: 3 }));
  h.daemon = createFakeDaemon({ listMedia });
  setActivePinia(createPinia());
});

it("opens a project's library and pages in more files", async () => {
  const media = useMediaLibraryStore();
  await media.open("p");
  expect(listMedia).toHaveBeenCalledWith("p", "default", { path: "", page: 1, perPage: expect.any(Number) });
  expect(media.files.map(f => f.name)).toEqual(["a.png", "b.png"]);
  expect(media.hasMore).toBe(true);
  listMedia.mockResolvedValueOnce(listing([file("c.png")], { page: 2, total: 3 }));
  await media.more();
  expect(listMedia).toHaveBeenLastCalledWith("p", "default", { path: "", page: 2, perPage: expect.any(Number) });
  expect(media.files.map(f => f.name)).toEqual(["a.png", "b.png", "c.png"]);
  expect(media.hasMore).toBe(false);
});

it("opens a folder in place of the current one", async () => {
  const media = useMediaLibraryStore();
  await media.open("p");
  listMedia.mockResolvedValueOnce(listing([file("d.png", "sub/d.png")], { path: "sub" }));
  await media.open("p", "sub");
  expect(listMedia).toHaveBeenLastCalledWith("p", "default", { path: "sub", page: 1, perPage: expect.any(Number) });
  expect(media.path).toBe("sub");
  expect(media.files.map(f => f.path)).toEqual(["sub/d.png"]);
});

it("uploads onto the active change, then shows the folder again", async () => {
  const uploadMedia = vi.fn(async () => ({ files: [file("new.png")] }));
  h.daemon = createFakeDaemon({ listMedia, uploadMedia });
  const media = useMediaLibraryStore();
  await media.open("p");
  const png = new File([new Uint8Array([1])], "new.png", { type: "image/png" });
  listMedia.mockResolvedValueOnce(listing([file("a.png"), file("new.png")]));
  await media.upload([png], "content/a");
  expect(uploadMedia).toHaveBeenCalledWith("p", "default", { branch: "content/a", path: "", files: [png] });
  expect(media.files.map(f => f.name)).toEqual(["a.png", "new.png"]);
  expect(media.error).toBeNull();
});

// F4.3: an upload or a delete that is a New draft's first save names it.
it.each([
  ["an upload", () => useMediaLibraryStore().upload([new File(["x"], "a.png", { type: "image/png" })], "content/new-draft")],
  ["a delete", () => useMediaLibraryStore().remove(file("a.png"), "content/new-draft")],
])("%s names a New draft Media", async (_what, run) => {
  const renameChange = vi.fn(async (_p: string, branch: string, title: string) => ({ branch, title }));
  h.daemon = createFakeDaemon({ listMedia, renameChange, uploadMedia: async () => ({ files: [] }), deleteMedia: async () => ({ path: "a.png" }) });
  const changes = useChangesStore();
  Object.assign(changes, { projectId: "p", active: { branch: "content/new-draft", title: "New draft" } });
  await useMediaLibraryStore().open("p");
  await run();
  await vi.waitFor(() => expect(changes.active?.title).toBe("Media"));
  expect(renameChange).toHaveBeenCalledWith("p", "content/new-draft", "Media", { ifNew: true });
});

it("on the Live site an upload starts one draft, and every batch lands on it once", async () => {
  // Like the daemon: a write must name the branch the project is on.
  let on = "main";
  const uploadMedia = vi.fn(async (_p: string, _l: string, body: { branch: string; files: File[] }) => {
    if (on === "main") throw new ApiError("CHANGE_REQUIRED", "Start a change first", 409);
    if (body.branch !== on) throw new ApiError("CONFLICT", `The project is now on ${on}`, 409, { reason: "branch_changed" });
    return { files: body.files.map(f => file(f.name)) };
  });
  const createChange = vi.fn(async (_p: string, title: string) => { on = "content/media"; return { branch: on, title }; });
  h.daemon = createFakeDaemon({ listMedia, uploadMedia, createChange });
  useChangesStore().projectId = "p";
  const media = useMediaLibraryStore();
  await media.open("p");
  const chosen = Array.from({ length: 21 }, (_, i) => new File(["x"], `${i}.png`, { type: "image/png" }));
  const uploaded = await media.upload(chosen, "main");
  expect(createChange.mock.calls).toEqual([["p", "Media"]]);
  expect(uploadMedia.mock.calls.map(c => [c[2].branch, c[2].files.length])).toEqual([["main", 20], ["content/media", 20], ["content/media", 1]]);
  expect(uploaded.map(f => f.name)).toEqual(chosen.map(f => f.name));
  expect(media.error).toBeNull();
});

it("on the Live site a delete starts a draft and lands on it", async () => {
  const deleteMedia = vi.fn().mockRejectedValueOnce(new ApiError("CHANGE_REQUIRED", "Start a change first", 409)).mockResolvedValue({ path: "a.png" });
  const createChange = vi.fn(async (_p: string, title: string) => ({ branch: "content/media", title }));
  h.daemon = createFakeDaemon({ listMedia, deleteMedia, createChange });
  useChangesStore().projectId = "p";
  const media = useMediaLibraryStore();
  await media.open("p");
  await media.remove(media.files[0]!, "main");
  expect(createChange.mock.calls).toEqual([["p", "Media"]]);
  expect(deleteMedia.mock.calls.map(c => c[2])).toEqual([{ branch: "main", path: "a.png" }, { branch: "content/media", path: "a.png" }]);
  expect(media.error).toBeNull();
});

it("says why when the draft for an upload can't start", async () => {
  const uploadMedia = vi.fn(async () => { throw new ApiError("CHANGE_REQUIRED", "Start a change first", 409); });
  h.daemon = createFakeDaemon({ listMedia, uploadMedia, createChange: async () => { throw new Error("Couldn't reach GitHub"); } });
  useChangesStore().projectId = "p";
  const media = useMediaLibraryStore();
  await media.open("p");
  const done = vi.fn();
  await media.upload([new File(["x"], "x.png")], "main", done);
  expect(done).toHaveBeenCalledWith("Couldn't reach GitHub");
  expect(media.loadError).toBeNull();
  expect(uploadMedia).toHaveBeenCalledTimes(1);
});

it("deletes a file and drops it from the list; a refusal is shown and the file stays", async () => {
  const deleteMedia = vi.fn(async () => ({ path: "a.png" }));
  h.daemon = createFakeDaemon({ listMedia, deleteMedia });
  const media = useMediaLibraryStore();
  await media.open("p");
  listMedia.mockResolvedValueOnce(listing([file("b.png")], { total: 2 }));
  await media.remove(media.files[0]!, "content/a");
  expect(deleteMedia).toHaveBeenCalledWith("p", "default", { branch: "content/a", path: "a.png" });
  expect(media.files.map(f => f.name)).toEqual(["b.png"]);
  expect(media.total).toBe(2);
  deleteMedia.mockRejectedValueOnce(new ApiError("CONFLICT", "The project is now on main", 409));
  await media.remove(media.files[0]!, "content/a");
  expect(media.error).toBe("The project is now on main");
  expect(media.files.map(f => f.name)).toEqual(["b.png"]);
});

it("shows a listing failure and keeps nothing stale", async () => {
  const media = useMediaLibraryStore();
  await media.open("p");
  listMedia.mockRejectedValueOnce(new ApiError("SANDBOX", "media paths stay inside the library", 403));
  await media.open("p", "x");
  expect(media.error).toBe("media paths stay inside the library");
  expect(media.files).toEqual([]);
});

it("lists the folder again after a delete, so paging in more files skips none", async () => {
  const deleteMedia = vi.fn(async () => ({ path: "a.png" }));
  h.daemon = createFakeDaemon({ listMedia, deleteMedia });
  const media = useMediaLibraryStore();
  await media.open("p");
  listMedia.mockResolvedValueOnce(listing([file("b.png"), file("c.png")], { total: 2 }));
  await media.remove(media.files[0]!, "content/a");
  expect(listMedia).toHaveBeenLastCalledWith("p", "default", { path: "", page: 1, perPage: expect.any(Number) });
  expect(media.files.map(f => f.name)).toEqual(["b.png", "c.png"]);
  expect(media.hasMore).toBe(false);
});

it("uploads many large images in batches each request can carry", async () => {
  const uploadMedia = vi.fn(async () => ({ files: [] }));
  h.daemon = createFakeDaemon({ listMedia, uploadMedia });
  const media = useMediaLibraryStore();
  await media.open("p");
  // Eight 8 MiB photos (64 MiB) and 25 small ones: more bytes, and more files, than one request takes.
  const sized = (name: string, size: number) => { const f = new File(["x"], name, { type: "image/png" }); Object.defineProperty(f, "size", { value: size }); return f; };
  const big = Array.from({ length: 8 }, (_, i) => sized(`big-${i}.png`, 8 * 1024 * 1024));
  const small = Array.from({ length: 25 }, (_, i) => sized(`s-${i}.png`, 1024));
  await media.upload([...big, ...small], "content/a");
  const batches = uploadMedia.mock.calls.map(c => (c as unknown as [string, string, { files: File[] }])[2].files);
  expect(batches.flat()).toEqual([...big, ...small]);
  for (const batch of batches) {
    expect(batch.length).toBeLessThanOrEqual(20);
    expect(batch.reduce((n, f) => n + f.size, 0)).toBeLessThanOrEqual(50 * 1024 * 1024);
  }
  expect(media.error).toBeNull();
});

it("sends an image over 10 MiB on its own, so the others still upload", async () => {
  const uploadMedia = vi.fn(async (_p: string, _l: string, body: { files: File[] }) => {
    if (body.files.some(f => f.name === "big.png")) throw new ApiError("BADREQ", "big.png is larger than 10 MiB", 400);
    return { files: [] };
  });
  h.daemon = createFakeDaemon({ listMedia, uploadMedia });
  const media = useMediaLibraryStore();
  await media.open("p");
  const sized = (name: string, size: number) => { const f = new File(["x"], name, { type: "image/png" }); Object.defineProperty(f, "size", { value: size }); return f; };
  const a = sized("a.png", 1024), big = sized("big.png", 12 * 1024 * 1024), b = sized("b.png", 1024);
  await media.upload([a, big, b], "content/a");
  const sent = uploadMedia.mock.calls.map(c => c[2].files);
  expect(sent).toContainEqual([big]);
  expect(sent.flat()).toEqual(expect.arrayContaining([a, b]));
  expect(media.error).toBe("big.png is larger than 10 MiB");
});

it("tells the caller that started an upload or delete how it ended, and `error` shows the failure", async () => {
  const uploadMedia = vi.fn<() => Promise<{ files: MediaFile[] }>>(async () => { throw new ApiError("BADREQ", "x.png is not a valid PNG", 400); });
  const deleteMedia = vi.fn(async () => { throw new ApiError("CONFLICT", "The project is now on main", 409); });
  h.daemon = createFakeDaemon({ listMedia, uploadMedia, deleteMedia });
  const media = useMediaLibraryStore();
  await media.open("p");
  const done = vi.fn();
  await media.upload([new File(["x"], "x.png")], "content/a", done);
  expect(done).toHaveBeenLastCalledWith("x.png is not a valid PNG");
  expect(media.error).toBe("x.png is not a valid PNG");
  expect(media.loadError).toBeNull();
  await media.remove(media.files[0]!, "content/a", done);
  expect(done).toHaveBeenLastCalledWith("The project is now on main");
  uploadMedia.mockResolvedValueOnce({ files: [file("x.png")] });
  await media.upload([new File(["x"], "x.png")], "content/a", done);
  expect(done).toHaveBeenLastCalledWith(null);
  expect(done).toHaveBeenCalledTimes(3);
});

it("keeps a failed listing in loadError, and a failed upload out of it", async () => {
  const uploadMedia = vi.fn(async () => { throw new ApiError("BADREQ", "no", 400); });
  h.daemon = createFakeDaemon({ listMedia, uploadMedia });
  const media = useMediaLibraryStore();
  await media.open("p");
  await media.upload([new File(["x"], "x.png")], "content/a");
  expect(media.error).toBe("no");
  expect(media.loadError).toBeNull();
  listMedia.mockRejectedValueOnce(new Error("down"));
  await media.open("p");
  expect(media.loadError).toBe("down");
  expect(media.error).toBe("down");
  await media.open("p");
  expect(media.loadError).toBeNull();
});

it("does not report an upload that has no files to send", async () => {
  const media = useMediaLibraryStore();
  await media.open("p");
  const done = vi.fn();
  await media.upload([], "content/a", done);
  expect(done).not.toHaveBeenCalled();
});

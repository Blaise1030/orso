// @vitest-environment happy-dom
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";
import type { MediaFile, MediaListing } from "@/core/types";
const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));
const toastMock = vi.hoisted(() => ({ error: vi.fn(), success: vi.fn(), warning: vi.fn(), info: vi.fn(), dismiss: vi.fn() }));
vi.mock("@/lib/toast", () => ({ toast: toastMock }));
import { ApiError } from "@/core/api";
import { useChangesStore } from "@/modules/changes";
import { useMediaLibraryStore } from "./mediaStore";
import MediaLibrary from "./MediaLibrary.vue";

const file = (name: string): MediaFile => ({ name, path: name, url: `/uploads/${name}`, size: 8 });
const listing = (files: MediaFile[]): MediaListing => ({ library: "default", input: "public/uploads", output: "/uploads", path: "", folders: [], files, page: 1, perPage: 60, total: files.length });
const $ = (selector: string) => document.body.querySelector(selector) as HTMLElement | null;
const tile = (name: string) => $(`[data-testid="media-file"][data-media-name="${name}"]`);

let w: VueWrapper | null = null;
let api: { listMedia: ReturnType<typeof vi.fn>; uploadMedia: ReturnType<typeof vi.fn>; deleteMedia: ReturnType<typeof vi.fn> };
beforeEach(() => {
  vi.clearAllMocks();
  api = {
    listMedia: vi.fn(async () => listing([file("a.png")])),
    uploadMedia: vi.fn(async () => ({ files: [file("new.png")] })),
    deleteMedia: vi.fn(async () => ({ path: "a.png" })),
  };
  h.daemon = createFakeDaemon({ ...api, rawFileUrl: (p: string, path: string) => `http://d/raw/${p}/${path}` });
  setActivePinia(createPinia());
});
afterEach(() => { w?.unmount(); w = null; document.body.innerHTML = ""; });
async function mountLibrary(branch: string | null) {
  if (branch) useChangesStore().active = { branch, title: "X" };
  w = mount(MediaLibrary, { props: { projectId: "p" }, attachTo: document.body });
  await flushPromises();
}

it("uploads chosen files onto the active change and shows them", async () => {
  await mountLibrary("content/a");
  api.listMedia.mockResolvedValueOnce(listing([file("a.png"), file("new.png")]));
  const input = $('[data-testid="media-upload-input"]') as HTMLInputElement;
  const png = new File([new Uint8Array([1])], "new.png", { type: "image/png" });
  Object.defineProperty(input, "files", { value: [png], configurable: true });
  input.dispatchEvent(new Event("change")); await flushPromises();
  expect(api.uploadMedia).toHaveBeenCalledWith("p", "default", { branch: "content/a", path: "", files: [png] });
  expect((tile("new.png")!.querySelector("img") as HTMLImageElement).src).toBe("http://d/raw/p/public/uploads/new.png");
});

it("deletes only after confirmation, and a cancel keeps the file", async () => {
  await mountLibrary("content/a");
  (tile("a.png")!.querySelector('[data-testid="media-delete"]') as HTMLElement).click(); await flushPromises();
  expect(api.deleteMedia).not.toHaveBeenCalled();
  expect(tile("a.png")).not.toBeNull();
  $('[data-testid="media-delete-cancel"]')!.click(); await flushPromises();
  expect(api.deleteMedia).not.toHaveBeenCalled();
  (tile("a.png")!.querySelector('[data-testid="media-delete"]') as HTMLElement).click(); await flushPromises();
  api.listMedia.mockResolvedValueOnce(listing([]));
  $('[data-testid="media-delete-confirm"]')!.click(); await flushPromises();
  expect(api.deleteMedia).toHaveBeenCalledWith("p", "default", { branch: "content/a", path: "a.png" });
  expect(tile("a.png")).toBeNull();
});

it("uploads and deletes on the Live site too, naming its branch", async () => {
  // A local-only project takes both on main; a GitHub one starts a draft (mediaStore.test.ts).
  useChangesStore().defaultBranch = "master";
  await mountLibrary(null);
  expect(document.body.textContent).not.toMatch(/start a change/i);
  expect(($('[data-testid="media-upload"]') as HTMLButtonElement).disabled).toBe(false);
  await upload();
  expect(api.uploadMedia).toHaveBeenCalledWith("p", "default", expect.objectContaining({ branch: "master" }));
  await confirmDelete();
  expect(api.deleteMedia).toHaveBeenCalledWith("p", "default", { branch: "master", path: "a.png" });
});

it("picks only images, and leaves uploading to the dialog's own Upload new", async () => {
  api.listMedia.mockResolvedValue(listing([file("a.png"), file("brochure.pdf")]));
  useChangesStore().active = { branch: "content/a", title: "X" };
  w = mount(MediaLibrary, { props: { projectId: "p", mode: "pick" }, attachTo: document.body });
  await flushPromises();
  expect(tile("a.png")).not.toBeNull();
  expect(tile("brochure.pdf")).toBeNull();
  expect($('[data-testid="media-upload"]')).toBeNull();
  expect($('[data-testid="media-delete"]')).toBeNull();
});

it("keeps Show more in reach when a page of the picker holds no images", async () => {
  api.listMedia.mockResolvedValue({ ...listing([file("a.pdf"), file("b.pdf")]), total: 3 });
  w = mount(MediaLibrary, { props: { projectId: "p", mode: "pick" }, attachTo: document.body });
  await flushPromises();
  expect($('[data-testid="media-empty"]')).toBeNull();
  expect($('[data-testid="media-more"]')).not.toBeNull();
});

async function upload(name = "new.png") {
  const input = $('[data-testid="media-upload-input"]') as HTMLInputElement;
  Object.defineProperty(input, "files", { value: [new File([new Uint8Array([1])], name, { type: "image/png" })], configurable: true });
  input.dispatchEvent(new Event("change")); await flushPromises();
}
async function confirmDelete(name = "a.png") {
  (tile(name)!.querySelector('[data-testid="media-delete"]') as HTMLElement).click(); await flushPromises();
  $('[data-testid="media-delete-confirm"]')!.click(); await flushPromises();
}

it("a refused upload is a toast with the reason, and the panel shows no error box", async () => {
  await mountLibrary("content/a");
  api.uploadMedia.mockRejectedValueOnce(new ApiError("BADREQ", "new.png is not a valid PNG image", 400));
  await upload();
  expect(toastMock.error).toHaveBeenCalledTimes(1);
  expect(toastMock.error).toHaveBeenCalledWith("Couldn't upload the file", { id: "media-upload", description: "new.png is not a valid PNG image" });
  expect($('[data-testid="media-error"]')).toBeNull();
});

it("a second refused upload reuses the toast id with the latest reason, and a good one closes it", async () => {
  await mountLibrary("content/a");
  api.uploadMedia.mockRejectedValueOnce(new ApiError("BADREQ", "first reason", 400)).mockRejectedValueOnce(new ApiError("BADREQ", "second reason", 400));
  await upload(); await upload();
  expect(toastMock.error.mock.calls.map(c => [c[1].id, c[1].description])).toEqual([["media-upload", "first reason"], ["media-upload", "second reason"]]);
  expect(toastMock.dismiss).not.toHaveBeenCalled();
  await upload();
  expect(toastMock.dismiss).toHaveBeenCalledWith("media-upload");
  expect(toastMock.error).toHaveBeenCalledTimes(2);
});

it("a refused delete is a toast with the reason, and the file stays", async () => {
  await mountLibrary("content/a");
  api.deleteMedia.mockRejectedValueOnce(new ApiError("CONFLICT", "The project is now on main", 409));
  await confirmDelete();
  expect(toastMock.error).toHaveBeenCalledTimes(1);
  expect(toastMock.error).toHaveBeenCalledWith("Couldn't delete the file", { id: "media-delete", description: "The project is now on main" });
  expect($('[data-testid="media-error"]')).toBeNull();
  expect(tile("a.png")).not.toBeNull();
});

it("a good delete closes an earlier delete failure", async () => {
  await mountLibrary("content/a");
  api.deleteMedia.mockRejectedValueOnce(new ApiError("CONFLICT", "The project is now on main", 409));
  await confirmDelete();
  expect(toastMock.error).toHaveBeenCalledTimes(1);
  expect(toastMock.dismiss).not.toHaveBeenCalled();
  await confirmDelete();
  expect(toastMock.dismiss).toHaveBeenCalledWith("media-delete");
  expect(toastMock.error).toHaveBeenCalledTimes(1);
});

it("a second refused delete reuses the toast id", async () => {
  await mountLibrary("content/a");
  api.deleteMedia.mockRejectedValueOnce(new ApiError("CONFLICT", "first", 409)).mockRejectedValueOnce(new ApiError("CONFLICT", "second", 409));
  await confirmDelete(); await confirmDelete();
  expect(toastMock.error.mock.calls.map(c => [c[1].id, c[1].description])).toEqual([["media-delete", "first"], ["media-delete", "second"]]);
});

it("toasts nothing for an upload or removal some other code started on the shared store", async () => {
  await mountLibrary("content/a");
  api.uploadMedia.mockRejectedValueOnce(new ApiError("BADREQ", "not allowed", 400));
  api.deleteMedia.mockRejectedValueOnce(new ApiError("CONFLICT", "on main", 409));
  const media = useMediaLibraryStore();
  await media.upload([new File(["x"], "x.png")], "content/a");
  expect(media.error).toBe("not allowed");
  await media.remove(media.files[0]!, "content/a");
  expect(media.error).toBe("on main");
  expect(toastMock.error).not.toHaveBeenCalled();
  expect($('[data-testid="media-error"]')).toBeNull();
});

it("ignores an upload that fails after the library moved to another project", async () => {
  await mountLibrary("content/a");
  let fail: (err: Error) => void = () => {};
  api.uploadMedia.mockImplementationOnce(() => new Promise((_, reject) => { fail = reject; }));
  const uploading = upload();
  await flushPromises();
  await w!.setProps({ projectId: "other" }); await flushPromises();
  fail(new ApiError("BADREQ", "too late", 400));
  await uploading; await flushPromises();
  expect(toastMock.error).not.toHaveBeenCalled();
});

it("a library that fails to load shows the reason in the panel and toasts nothing", async () => {
  api.listMedia.mockRejectedValue(new ApiError("SANDBOX", "media paths stay inside the library", 403));
  await mountLibrary("content/a");
  expect($('[data-testid="media-error"]')?.textContent).toContain("media paths stay inside the library");
  expect(toastMock.error).not.toHaveBeenCalled();
});

it("an upload that went through but whose listing then fails keeps that failure in the panel, not a toast", async () => {
  await mountLibrary("content/a");
  api.listMedia.mockRejectedValueOnce(new ApiError("SANDBOX", "listing broke", 500));
  await upload();
  expect($('[data-testid="media-error"]')?.textContent).toContain("listing broke");
  expect(toastMock.error).not.toHaveBeenCalled();
});

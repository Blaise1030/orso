// @vitest-environment happy-dom
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";
import type { MediaFile, MediaListing } from "@/core/types";
const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));
import { useChangesStore } from "@/modules/changes";
import MediaLibrary from "./MediaLibrary.vue";

const file = (name: string): MediaFile => ({ name, path: name, url: `/uploads/${name}`, size: 8 });
const listing = (files: MediaFile[]): MediaListing => ({ library: "default", input: "public/uploads", output: "/uploads", path: "", folders: [], files, page: 1, perPage: 60, total: files.length });
const $ = (selector: string) => document.body.querySelector(selector) as HTMLElement | null;
const tile = (name: string) => $(`[data-testid="media-file"][data-media-name="${name}"]`);

let w: VueWrapper | null = null;
let api: { listMedia: ReturnType<typeof vi.fn>; uploadMedia: ReturnType<typeof vi.fn>; deleteMedia: ReturnType<typeof vi.fn> };
beforeEach(() => {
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

it("turns upload and delete off without a change, and says why", async () => {
  await mountLibrary(null);
  expect(($('[data-testid="media-upload"]') as HTMLButtonElement).disabled).toBe(true);
  expect((tile("a.png")!.querySelector('[data-testid="media-delete"]') as HTMLButtonElement).disabled).toBe(true);
  expect($('[data-testid="media-needs-change"]')?.textContent).toMatch(/start a change/i);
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

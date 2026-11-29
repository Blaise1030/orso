// @vitest-environment happy-dom
import { expect, it, vi } from "vitest";
import { flushPromises, mount } from "@vue/test-utils";
import { ApiError } from "@/core/api";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";

const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));
import EntryPreview from "./EntryPreview.vue";

const props = { projectId: "p", collection: "blog", entryId: "welcome", ready: true, refreshKey: "abc" };

function mountPreview(api: Record<string, unknown> = {}, extra: Record<string, unknown> = {}, origin = window.location.origin) {
  h.daemon = createFakeDaemon({
    previewAccess: async () => ({ port: 4999, token: "pt" }),
    resolveContentPreviewPath: async () => ({ path: "/blog/welcome/" }),
    ...api,
  });
  h.daemon.config.value = { origin };
  return mount(EntryPreview, { props: { ...props, ...extra } });
}

it("frames the entry's page beside the editor", async () => {
  const resolveContentPreviewPath = vi.fn(async () => ({ path: "/blog/welcome/" }));
  const w = await mountPreview({ resolveContentPreviewPath });
  await flushPromises();
  expect(resolveContentPreviewPath).toHaveBeenCalledWith("p", "blog", "welcome");
  expect(w.get('[data-testid="content-preview-frame"]').attributes("src")).toBe(
    `http://${window.location.hostname}:4999/blog/welcome/?t=pt`,
  );
  expect(w.get('[data-testid="content-preview-path"]').text()).toBe("/blog/welcome/");
  w.unmount();
});

it("waits until the preview can serve the page", async () => {
  const resolveContentPreviewPath = vi.fn(async () => ({ path: "/blog/welcome/" }));
  const w = await mountPreview({ resolveContentPreviewPath }, { ready: false });
  await flushPromises();
  expect(resolveContentPreviewPath).not.toHaveBeenCalled();
  expect(w.find('[data-testid="content-preview-frame"]').exists()).toBe(false);
  expect(w.get('[data-testid="content-preview-status"]').text()).toBe("Start the preview to see this page.");
  await w.setProps({ ready: true });
  await flushPromises();
  expect(w.get('[data-testid="content-preview-frame"]').attributes("src")).toContain("/blog/welcome/?t=pt");
  w.unmount();
});

it("shows a failed path lookup in the pane", async () => {
  const w = await mountPreview({
    resolveContentPreviewPath: async () => { throw new ApiError("UNKNOWN", "preview path failed", 502); },
  });
  await flushPromises();
  expect(w.find('[data-testid="content-preview-frame"]').exists()).toBe(false);
  expect(w.get('[data-testid="content-preview-status"]').text()).toBe("preview path failed");
  w.unmount();
});

it("reloads the frame when the saved entry changes", async () => {
  const resolveContentPreviewPath = vi.fn(async () => ({ path: "/blog/welcome/" }));
  const w = await mountPreview({ resolveContentPreviewPath });
  await flushPromises();
  const before = w.get('[data-testid="content-preview-frame"]').element;
  await w.setProps({ refreshKey: "def" });
  await flushPromises();
  expect(resolveContentPreviewPath).toHaveBeenCalledTimes(2);
  expect(w.get('[data-testid="content-preview-frame"]').element).not.toBe(before);
  w.unmount();
});

it("reloads from the pane's button", async () => {
  const resolveContentPreviewPath = vi.fn(async () => ({ path: "/help/choose-an-assistant/" }));
  const w = await mountPreview({ resolveContentPreviewPath });
  await flushPromises();
  await w.get('[data-testid="content-preview-reload"]').trigger("click");
  await flushPromises();
  expect(resolveContentPreviewPath).toHaveBeenCalledTimes(2);
  expect(w.get('[data-testid="content-preview-frame"]').attributes("src")).toContain("/help/choose-an-assistant/?t=pt");
  w.unmount();
});

it("explains when this page cannot frame the preview", async () => {
  const resolveContentPreviewPath = vi.fn(async () => ({ path: "/blog/welcome/" }));
  const w = await mountPreview({ resolveContentPreviewPath }, {}, "https://daemon.example");
  await flushPromises();
  expect(resolveContentPreviewPath).not.toHaveBeenCalled();
  expect(w.find('[data-testid="content-preview-frame"]').exists()).toBe(false);
  expect(w.get('[data-testid="content-preview-status"]').text()).toContain("Open preview");
  expect(w.get('[data-testid="content-preview-reload"]').attributes("disabled")).toBeDefined();
  w.unmount();
});
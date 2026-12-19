// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises, mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { ApiError } from "@/core/api";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";

const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));
const toastMock = vi.hoisted(() => ({ error: vi.fn(), success: vi.fn(), info: vi.fn(), warning: vi.fn(), loading: vi.fn(), dismiss: vi.fn() }));
vi.mock("@/lib/toast", () => ({ toast: toastMock }));

import ConflictView from "./ConflictView.vue";
import { useChangesStore } from "./store";
import { useChatStore } from "@/modules/chat";
import type { ChatSummary } from "@/core/types";

const session = {
  id: "s1", projectId: "site", branch: "content/page", tip: "a", incoming: "b", base: "c",
  choices: {},
  files: [{ path: "src/content/sections/hero.mdx", binary: false, oursOid: "d", theirsOid: "e", baseOid: "f", patch: "diff --git a/x b/x\n--- a/x\n+++ b/x\n@@ -1 +1 @@\n-old\n+new\n" }],
};

beforeEach(() => {
  vi.clearAllMocks();
  h.daemon = createFakeDaemon({
    getConflict: vi.fn(async () => session),
    chooseConflict: vi.fn(async () => ({ tree: "tree", complete: true })),
    finishConflict: vi.fn(async () => ({ pushed: false })),
    abandonConflict: vi.fn(async () => ({ abandoned: true })),
    tree: vi.fn(async () => ({ entries: [] })),
  });
  setActivePinia(createPinia());
});

describe("ConflictView", () => {
  it("shows file choices and enables Finish only after every file has a choice", async () => {
    const store = useChangesStore();
    await store.openConflict("site", "s1");
    const wrapper = mount(ConflictView, { props: { projectId: "site" } });
    await flushPromises();
    expect(wrapper.text()).toContain("hero.mdx");
    expect(wrapper.get("[data-testid='finish-conflict']").attributes("disabled")).toBeDefined();
    await wrapper.get("[data-testid='keep-yours']").trigger("click");
    await flushPromises();
    expect((h.daemon.api as unknown as Record<string, unknown>).chooseConflict).toHaveBeenCalledWith("site", "s1", "src/content/sections/hero.mdx", "yours");
    expect(wrapper.get("[data-testid='finish-conflict']").attributes("disabled")).toBeUndefined();
    await wrapper.get("[data-testid='finish-conflict']").trigger("click");
    await flushPromises();
    expect((h.daemon.api as unknown as Record<string, unknown>).finishConflict).toHaveBeenCalledWith("site", "s1");
    expect(store.selectedConflictId).toBeNull();
  });

  it("speaks in pages and versions, never git terms or paths up front", async () => {
    const store = useChangesStore();
    await store.openConflict("site", "s1");
    const wrapper = mount(ConflictView, { props: { projectId: "site" } });
    await flushPromises();
    expect(wrapper.text()).toContain("You and a teammate both changed the Hero section.");
    expect(wrapper.get("[data-testid='conflict-item']").text()).toContain("Hero section");
    expect(wrapper.get("[data-testid='conflict-item']").text()).toContain("Needs a decision");
    expect(wrapper.get("[data-testid='conflict-progress']").text()).toBe("0 of 1 decided");
    expect(wrapper.get("[data-testid='finish-conflict']").attributes("title")).toBe("Choose a version for every part first.");
    // Everything outside the collapsed code block avoids the implementation's words.
    const visible = wrapper.text().replace(wrapper.get("[data-testid='conflict-code']").text(), "");
    expect(visible).not.toMatch(/\bmain\b|branch|merge|commit|conflict|content\/page|src\//i);

    await wrapper.get("[data-testid='use-latest']").trigger("click");
    await flushPromises();
    expect(wrapper.get("[data-testid='conflict-progress']").text()).toBe("1 of 1 decided");
    expect(wrapper.get("[data-testid='conflict-item']").text()).toContain("Live site version");
    expect(wrapper.get("[data-testid='use-latest']").attributes("aria-pressed")).toBe("true");
    expect(wrapper.get("[data-testid='keep-yours']").attributes("aria-pressed")).toBe("false");
  });

  it("disables the choices, Save and Cancel while the assistant is combining this change", async () => {
    const store = useChangesStore();
    await store.openConflict("site", "s1");
    const sync = (phase: string) => ({ id: "c1", kind: "sync", sync: { conflictSessionId: "s1", phase } }) as unknown as ChatSummary;
    useChatStore().chats = { site: [sync("working")] };
    const wrapper = mount(ConflictView, { props: { projectId: "site" } });
    await flushPromises();
    for (const id of ["keep-yours", "use-latest", "keep-both", "finish-conflict", "abandon-conflict"]) {
      expect(wrapper.get(`[data-testid='${id}']`).attributes("disabled"), id).toBeDefined();
    }
    useChatStore().chats = { site: [sync("ended")] };
    await flushPromises();
    for (const id of ["keep-yours", "use-latest", "keep-both"]) {
      expect(wrapper.get(`[data-testid='${id}']`).attributes("disabled"), id).toBeUndefined();
    }
  });

  it("offers Keep both only when both sides are text that still exists", async () => {
    const store = useChangesStore();
    await store.openConflict("site", "s1");
    store.currentConflict!.files[0]!.oursDeleted = true;
    const wrapper = mount(ConflictView, { props: { projectId: "site" } });
    await flushPromises();
    expect(wrapper.get("[data-testid='keep-yours']").text()).toBe("Keep your deletion");
    expect(wrapper.get("[data-testid='keep-both']").attributes("disabled")).toBeDefined();
    expect(wrapper.text()).toContain("You removed this, but it was changed on the live site since.");
  });

  it("abandon leaves the branch alone and closes the view", async () => {
    const store = useChangesStore();
    await store.openConflict("site", "s1");
    const wrapper = mount(ConflictView, { props: { projectId: "site" } });
    await wrapper.get("[data-testid='abandon-conflict']").trigger("click");
    await wrapper.get("[data-testid='confirm-abandon']").trigger("click");
    await flushPromises();
    expect((h.daemon.api as unknown as Record<string, unknown>).abandonConflict).toHaveBeenCalledWith("site", "s1");
    expect(store.selectedConflictId).toBeNull();
  });

  it("keeps preview routes and widths aligned, and blocks a confirmed invalid result", async () => {
    const daemon = h.daemon.api as unknown as Record<string, unknown>;
    daemon.conflictPreviews = vi.fn(async () => ({
      yours: { status: "ready", port: 5001, token: "ty" },
      latest: { status: "ready", port: 5002, token: "tl" },
      result: { status: "invalid", errors: "Build failed" },
    }));
    const store = useChangesStore();
    await store.openConflict("site", "s1");
    store.currentConflict!.files[0]!.path = "src/content/sections/hero.mdx";
    store.candidate = { tree: "candidate", complete: true };
    const wrapper = mount(ConflictView, { props: { projectId: "site" } });
    await flushPromises();
    expect(wrapper.get("[data-testid='finish-conflict']").attributes("disabled")).toBeDefined();
    await wrapper.get('input[aria-label="Preview page"]').setValue("/about/");
    const frames = wrapper.findAll("iframe");
    expect(frames).toHaveLength(2);
    // Each side at the root of its own origin (the daemon's host), first load with its token.
    expect(frames[0]!.attributes("src")).toBe("http://127.0.0.1:5001/about/?t=ty&section=hero#hero");
    expect(frames[1]!.attributes("src")).toBe("http://127.0.0.1:5002/about/?t=tl&section=hero#hero");
    await wrapper.findAll("button").find((button) => button.text() === "Mobile")!.trigger("click");
    expect(wrapper.findAll("iframe")[0]!.element.parentElement?.getAttribute("style")).toContain("390px");
  });

  it("warns and blocks Finish when the selected result page is missing", async () => {
    const daemon = h.daemon.api as unknown as Record<string, unknown>;
    daemon.conflictPreviews = vi.fn(async () => ({
      yours: { status: "ready", port: 5001, token: "ty" },
      latest: { status: "ready", port: 5002, token: "tl" },
      result: { status: "ready", port: 5003, token: "tr" },
    }));
    const store = useChangesStore();
    await store.openConflict("site", "s1");
    store.candidate = { tree: "candidate", complete: true };
    // The frames are cross-origin: whether a page exists comes from the daemon.
    const conflictPreviewPage = vi.fn(async (_p: string, _id: string, _source: string, path: string) => ({
      found: path === "/about/",
    }));
    daemon.conflictPreviewPage = conflictPreviewPage;
    const wrapper = mount(ConflictView, { props: { projectId: "site" } });
    await flushPromises();
    expect(wrapper.get("[data-testid='finish-conflict']").attributes("disabled")).toBeDefined();
    const frame = wrapper.get('iframe[title="result preview"]');
    await frame.trigger("load");
    await flushPromises();
    expect(conflictPreviewPage).toHaveBeenCalledWith("site", "s1", "result", "/");
    expect(wrapper.text()).toContain("This page is missing from the preview");
    expect(wrapper.get("[data-testid='finish-conflict']").attributes("disabled")).toBeDefined();
    await wrapper.get('input[aria-label="Preview page"]').setValue("/about/");
    await flushPromises();
    expect(wrapper.get("[data-testid='finish-conflict']").attributes("disabled")).toBeDefined();
    const nextFrame = wrapper.get('iframe[title="result preview"]');
    await nextFrame.trigger("load");
    await flushPromises();
    expect(wrapper.get("[data-testid='finish-conflict']").attributes("disabled")).toBeUndefined();
  });
  describe("a failed action is a toast and the view stays as it was; a failed load stays inline", () => {
    const api = () => h.daemon.api as unknown as Record<string, unknown>;
    const inlineError = (w: ReturnType<typeof mount>) => w.find("[role='alert']");

    it("a failed choice toasts the reason, shows no inline error, and leaves the file undecided", async () => {
      api().chooseConflict = vi.fn(async () => { throw new ApiError("UNKNOWN", "disk full", 500); });
      const store = useChangesStore();
      await store.openConflict("site", "s1");
      const wrapper = mount(ConflictView, { props: { projectId: "site" } });
      await flushPromises();
      await wrapper.get("[data-testid='keep-yours']").trigger("click");
      await flushPromises();
      expect(toastMock.error).toHaveBeenCalledWith("Couldn't save your choice", { id: "changes-conflict", description: "disk full" });
      expect(inlineError(wrapper).exists()).toBe(false);
      expect(wrapper.get("[data-testid='conflict-progress']").text()).toBe("0 of 1 decided");
      expect(wrapper.get("[data-testid='keep-yours']").attributes("aria-pressed")).toBe("false");
      expect(wrapper.get("[data-testid='keep-yours']").attributes("disabled")).toBeUndefined();
    });

    it("a failed Save and continue toasts the reason and keeps the view, its choices and the button", async () => {
      api().finishConflict = vi.fn(async () => { throw new ApiError("UNKNOWN", "merge failed", 500); });
      const store = useChangesStore();
      await store.openConflict("site", "s1");
      const wrapper = mount(ConflictView, { props: { projectId: "site" } });
      await flushPromises();
      await wrapper.get("[data-testid='keep-yours']").trigger("click");
      await flushPromises();
      await wrapper.get("[data-testid='finish-conflict']").trigger("click");
      await flushPromises();
      expect(toastMock.error).toHaveBeenCalledWith("Couldn't finish resolving", { id: "changes-conflict", description: "merge failed" });
      expect(inlineError(wrapper).exists()).toBe(false);
      expect(wrapper.find("[data-testid='conflict-file']").exists()).toBe(true);
      expect(wrapper.get("[data-testid='conflict-progress']").text()).toBe("1 of 1 decided");
      expect(wrapper.get("[data-testid='finish-conflict']").attributes("disabled")).toBeUndefined();
      expect(store.selectedConflictId).toBe("s1");
    });

    it("a failed abandon toasts the reason and keeps the view open for another try", async () => {
      const abandonConflict = vi.fn()
        .mockRejectedValueOnce(new ApiError("UNKNOWN", "disk full", 500))
        .mockRejectedValueOnce(new ApiError("UNKNOWN", "permission denied", 500));
      api().abandonConflict = abandonConflict;
      const store = useChangesStore();
      await store.openConflict("site", "s1");
      const wrapper = mount(ConflictView, { props: { projectId: "site" } });
      for (const _ of [1, 2]) {
        await wrapper.get("[data-testid='abandon-conflict']").trigger("click");
        await wrapper.get("[data-testid='confirm-abandon']").trigger("click");
        await flushPromises();
      }
      expect(toastMock.error.mock.calls).toEqual([
        ["Couldn't stop resolving", { id: "changes-conflict", description: "disk full" }],
        ["Couldn't stop resolving", { id: "changes-conflict", description: "permission denied" }],
      ]);
      expect(inlineError(wrapper).exists()).toBe(false);
      expect(wrapper.find("[data-testid='conflict-file']").exists()).toBe(true);
      expect(store.selectedConflictId).toBe("s1");
    });

    it("a conflict that can't be opened still shows its error in the header, with no toast", async () => {
      api().getConflict = vi.fn(async () => { throw new ApiError("UNKNOWN", "cannot read the session", 500); });
      const store = useChangesStore();
      await expect(store.openConflict("site", "s1")).rejects.toBeInstanceOf(ApiError);
      const wrapper = mount(ConflictView, { props: { projectId: "site" } });
      await flushPromises();
      expect(inlineError(wrapper).text()).toBe("cannot read the session");
      expect(toastMock.error).not.toHaveBeenCalled();
    });
  });
});

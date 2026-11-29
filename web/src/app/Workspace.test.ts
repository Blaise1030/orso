// @vitest-environment happy-dom
import { describe, expect, it, vi } from "vitest";
import { computed, defineComponent, h } from "vue";
import { flushPromises, mount } from "@vue/test-utils";
import { createMemoryHistory, createRouter } from "vue-router";
vi.mock("@/modules/changes/store", () => ({ useChangesStore: () => ({ selectedConflictId: null }) }));
const floatingLayout = vi.hoisted(() => {
  const { ref } = require("vue") as typeof import("vue");
  return ref(false);
});
vi.mock("@/lib/chatPanelLayout", () => {
  const { computed } = require("vue") as typeof import("vue");
  return {
    useChatPanelLayout: () => ({ floating: computed(() => floatingLayout.value) }),
  };
});
import Workspace from "./Workspace.vue";

const empty = { render: () => null };
const PreviewStub = defineComponent({
  name: "PreviewPanel",
  inheritAttrs: false,
  setup(_, { attrs }) {
    return () => h("div", { "data-testid": "preview-panel", ...attrs });
  },
});

const project = {
  id: "site",
  name: "Site",
  port: 4321,
  devserver: "ready" as const,
  autoApprove: false,
  repo: null,
};

async function setup(start: string) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/p/:id/preview", name: "project-preview", component: empty },
      {
        path: "/p/:id/content",
        name: "project-content",
        component: { template: '<div data-testid="content-surface" />' },
      },
      {
        path: "/p/:id/history",
        name: "project-history",
        component: { template: '<div data-testid="history-surface" />' },
      },
    ],
  });
  await router.push(start);
  await router.isReady();
  const w = mount(Workspace, {
    props: { project },
    global: { plugins: [router], stubs: { PreviewPanel: PreviewStub } },
  });
  await flushPromises();
  return { w, router };
}

describe("Workspace", () => {
  it("keeps the preview laid out instead of hiding it with display:none", async () => {
    const { w, router } = await setup("/p/site/preview");
    const preview = w.get('[data-testid="preview-panel"]');
    const surface = w.get('[data-testid="workspace-surface"]');
    expect(preview.classes()).not.toContain("invisible");
    expect(preview.attributes("inert")).toBeUndefined();
    expect((surface.element as HTMLElement).style.display).toBe("none");

    await router.push("/p/site/content");
    await flushPromises();
    expect(preview.classes()).toContain("invisible");
    expect(preview.attributes("inert")).toBeDefined();
    expect((preview.element as HTMLElement).style.display).not.toBe("none");
    expect((surface.element as HTMLElement).style.display).not.toBe("none");

    await router.push("/p/site/preview");
    await flushPromises();
    expect(preview.classes()).not.toContain("invisible");
    expect((surface.element as HTMLElement).style.display).toBe("none");
    w.unmount();
  });

  it("frames the inset with horizontal padding and clears the floating session bar", async () => {
    floatingLayout.value = false;
    const { w } = await setup("/p/site/preview");
    const root = () => w.get("[data-testid='workspace-root']");
    expect(root().classes()).toContain("px-2");
    expect(root().classes()).not.toContain("pb-2");
    expect(root().classes()).not.toContain("pb-9");
    expect(root().classes()).toContain("bg-sidebar");

    floatingLayout.value = true;
    await flushPromises();
    expect(root().classes()).toContain("px-2");
    expect(root().classes()).toContain("pb-9");
    expect(w.get("[data-testid='workspace-surface']").classes()).not.toContain("pb-11");

    floatingLayout.value = false;
    await flushPromises();
    expect(root().classes()).toContain("px-2");
    expect(root().classes()).not.toContain("pb-9");
    w.unmount();
  });

  it("outlines non-preview tabs with the inset shell", async () => {
    const { w, router } = await setup("/p/site/content");
    const surface = () => w.get("[data-testid='workspace-surface']");
    expect(surface().classes()).toContain("border");
    expect(surface().classes()).toContain("border-default");
    expect(surface().classes()).toContain("shadow-sm");
    expect(surface().classes()).toContain("rounded-xl");
    expect(surface().classes()).not.toContain("border-b-0");

    await router.push("/p/site/preview");
    await flushPromises();
    expect((surface().element as HTMLElement).style.display).toBe("none");
    w.unmount();
  });

  it("uses full top rounding on History and Review", async () => {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: "/p/:id/history", name: "project-history", component: empty },
        { path: "/p/:id/review", name: "project-review", component: empty },
      ],
    });
    await router.push("/p/site/history");
    await router.isReady();
    const w = mount(Workspace, {
      props: { project },
      global: { plugins: [router], stubs: { PreviewPanel: PreviewStub } },
    });
    await flushPromises();
    expect(w.get("[data-testid='workspace-surface']").classes()).toContain("rounded-xl");

    await router.push("/p/site/review");
    await flushPromises();
    const reviewSurface = w.get("[data-testid='workspace-surface']");
    expect(reviewSurface.classes()).toContain("rounded-xl");
    expect(reviewSurface.classes()).not.toContain("ring-inset");

    await router.push("/p/site/history");
    await flushPromises();
    expect(w.get("[data-testid='workspace-surface']").classes()).not.toContain("ring-inset");

    await router.push("/p/site/content");
    await flushPromises();
    expect(w.get("[data-testid='workspace-surface']").classes()).toContain("ring-inset");
    w.unmount();
  });

  it("reserves bottom inset on History when floating layout is active", async () => {
    floatingLayout.value = true;
    const { w } = await setup("/p/site/history");
    expect(w.get("[data-testid='workspace-root']").classes()).toContain("pb-9");
    floatingLayout.value = false;
    w.unmount();
  });
});
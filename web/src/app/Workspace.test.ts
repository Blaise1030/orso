// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h } from "vue";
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
import { setFeature } from "@/lib/features";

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

/** How many times each counted page was set up from scratch. */
const mounts: Record<string, number> = {};
/** A route page named like the real one, counting its fresh mounts. */
const counted = (name: string) =>
  defineComponent({
    name,
    setup() {
      mounts[name] = (mounts[name] ?? 0) + 1;
      return () => h("div", { "data-testid": `${name}-surface` });
    },
  });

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
      { path: "/p/:id/history", name: "project-history", component: counted("CheckpointsPanel") },
      { path: "/p/:id/code", name: "project-code", component: counted("FilesPanel") },
      { path: "/p/:id/changes", name: "project-changes", component: counted("ChangesPage") },
      { path: "/p/:id/design", name: "project-design", component: counted("DesignPanel") },
      { path: "/p/:id/plugins", name: "project-plugins", component: empty },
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
  afterEach(() => {
    setFeature("plugins", false);
    localStorage.clear();
  });

  it("leaves the Plugins page for the first tab, in the viewer's order, when Plugins is turned off", async () => {
    localStorage.setItem("orso.rail.order", JSON.stringify(["content", "preview"]));
    setFeature("plugins", true);
    const { router } = await setup("/p/site/plugins");
    expect(router.currentRoute.value.name).toBe("project-plugins");
    setFeature("plugins", false);
    await flushPromises();
    expect(router.currentRoute.value.path).toBe("/p/site/content");
  });

  it("keeps the code, changes and history pages loaded when switching away and back", async () => {
    for (const k of Object.keys(mounts)) delete mounts[k];
    const { w, router } = await setup("/p/site/changes");
    for (const path of ["code", "history", "content", "changes", "code", "history", "changes"]) {
      await router.push(`/p/site/${path}`);
      await flushPromises();
    }
    expect(w.find('[data-testid="ChangesPage-surface"]').exists()).toBe(true);
    expect(mounts).toEqual({ ChangesPage: 1, FilesPanel: 1, CheckpointsPanel: 1 });
  });

  it("rebuilds the other pages each time they open", async () => {
    for (const k of Object.keys(mounts)) delete mounts[k];
    const { router } = await setup("/p/site/design");
    for (const path of ["content", "design"]) {
      await router.push(`/p/site/${path}`);
      await flushPromises();
    }
    expect(mounts).toEqual({ DesignPanel: 2 });
  });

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

  it("frames the inset the same whether the agent is docked or floating", async () => {
    for (const floating of [false, true]) {
      floatingLayout.value = floating;
      const { w } = await setup("/p/site/content");
      const root = w.get("[data-testid='workspace-root']");
      expect(root.classes()).toContain("px-0");
      expect(root.classes()).toContain("pb-0");
      expect(w.get("[data-testid='workspace-surface']").classes()).toContain("rounded-t-xl");
      w.unmount();
    }
    floatingLayout.value = false;
  });

  it("outlines non-preview tabs with the inset shell", async () => {
    const { w, router } = await setup("/p/site/content");
    const surface = () => w.get("[data-testid='workspace-surface']");
    expect(surface().classes()).toContain("border");
    expect(surface().classes()).toContain("border-default");
    expect(surface().classes()).not.toContain("shadow-sm");
    expect(surface().classes()).toContain("rounded-t-xl");
    expect(surface().classes()).toContain("rounded-b-none");
    expect(surface().classes()).not.toContain("rounded-xl");

    await router.push("/p/site/preview");
    await flushPromises();
    expect((surface().element as HTMLElement).style.display).toBe("none");
    w.unmount();
  });

  it("uses top-only rounding on History and Review when docked", async () => {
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
    expect(w.get("[data-testid='workspace-surface']").classes()).toContain("rounded-t-xl");
    expect(w.get("[data-testid='workspace-surface']").classes()).toContain("rounded-b-none");

    await router.push("/p/site/review");
    await flushPromises();
    const reviewSurface = w.get("[data-testid='workspace-surface']");
    expect(reviewSurface.classes()).toContain("rounded-t-xl");
    expect(reviewSurface.classes()).toContain("rounded-b-none");
    expect(reviewSurface.classes()).not.toContain("ring-inset");

    await router.push("/p/site/history");
    await flushPromises();
    expect(w.get("[data-testid='workspace-surface']").classes()).not.toContain("after:ring-inset");

    await router.push("/p/site/content");
    await flushPromises();
    expect(w.get("[data-testid='workspace-surface']").classes()).toContain("border-default");
    w.unmount();
  });

});
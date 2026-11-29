// @vitest-environment happy-dom
import { describe, expect, it, vi } from "vitest";
import { defineComponent, h } from "vue";
import { flushPromises, mount } from "@vue/test-utils";
import { createMemoryHistory, createRouter } from "vue-router";
vi.mock("@/modules/changes/store", () => ({ useChangesStore: () => ({ selectedConflictId: null }) }));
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
        path: "/p/:id/design",
        name: "project-design",
        component: { template: '<div data-testid="design-surface" />' },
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

  it("pads the workspace when the floating chat is shown", async () => {
    const { w, router } = await setup("/p/site/content");
    const root = () => w.get("[data-testid='workspace-root']");
    expect(root().classes()).not.toContain("pb-11");
    expect(root().classes()).toContain("px-2");
    expect(root().classes()).not.toContain("pt-1");
    expect(root().classes()).not.toContain("pt-2");
    expect(root().classes()).toContain("bg-sidebar");

    await router.push("/p/site/design");
    await flushPromises();
    await w.setProps({ floatingChat: true });
    await flushPromises();
    expect(root().classes()).not.toContain("pb-11");
    expect(root().classes()).not.toContain("px-2");
    expect(w.get("[data-testid='workspace-surface']").find("> div").classes()).toContain("pb-11");

    await w.setProps({ floatingChat: false });
    await flushPromises();
    expect(root().classes()).not.toContain("pb-11");
    expect(root().classes()).toContain("px-2");
    w.unmount();
  });

  it("outlines non-preview tabs with the inset shell", async () => {
    const { w, router } = await setup("/p/site/content");
    const surface = () => w.get("[data-testid='workspace-surface']");
    expect(surface().classes()).toContain("border-x");
    expect(surface().classes()).toContain("border-accented");
    expect(surface().classes()).toContain("border-t-0");
    expect(surface().classes()).toContain("border-b-0");
    expect(surface().classes()).toContain("rounded-t-none");
    expect(surface().classes()).not.toContain("shadow-sm");

    await router.push("/p/site/preview");
    await flushPromises();
    expect((surface().element as HTMLElement).style.display).toBe("none");
    w.unmount();
  });

  it("uses flush top docking on History and Review", async () => {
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
    expect(w.get("[data-testid='workspace-root']").classes()).not.toContain("pt-1");
    expect(w.get("[data-testid='workspace-surface']").classes()).toContain("rounded-t-none");

    await router.push("/p/site/review");
    await flushPromises();
    expect(w.get("[data-testid='workspace-surface']").classes()).toContain("rounded-t-none");
    w.unmount();
  });
});

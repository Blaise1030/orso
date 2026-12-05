// @vitest-environment happy-dom
import { afterEach, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, RouterView } from "vue-router";
import { flushPromises, mount } from "@vue/test-utils";
import { defineComponent, h } from "vue";
import { createPinia, setActivePinia } from "pinia";
import { createFakeDaemon } from "@/test/fakeDaemon";
import { queryPlugin } from "@/test/queryClient";

const hoisted = vi.hoisted(() => ({ daemon: null as unknown }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => hoisted.daemon }));

import ProjectRail from "./ProjectRail.vue";

const Page = defineComponent({ props: { id: String }, setup: (props) => () => h(ProjectRail, { projectId: props.id! }) });
const empty = { render: () => null };

async function setup(start: string, waiting = 0) {
  hoisted.daemon = createFakeDaemon({
    reviews: vi.fn(async () =>
      Array.from({ length: waiting }, (_, i) => ({ number: i + 1, myState: "new" })).concat([
        { number: 99, myState: "greenlit" },
      ]),
    ),
  });
  setActivePinia(createPinia());
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/", component: empty },
      { path: "/settings", component: empty },
      { path: "/p/:id", component: Page, props: true, children: [
        { path: "preview", name: "project-preview", component: empty },
        { path: "content/:rest(.*)?", name: "project-content", component: empty },
        { path: "code/:rest(.*)?", name: "project-code", component: empty },
        { path: "history", name: "project-history", component: empty },
        { path: "review/:number?", name: "project-review", component: empty },
      ] },
    ],
  });
  await router.push(start);
  const w = mount(RouterView, { global: { plugins: [router, queryPlugin().plugin] } });
  await flushPromises();
  return { w, router };
}

it("links each tab and marks the current one, including nested pages", async () => {
  const { w, router } = await setup("/p/my%20site/content/blog/welcome");
  expect(w.get('[data-testid="workspace-tab-content"]').attributes("aria-current")).toBe("page");
  expect(w.get('[data-testid="workspace-tab-preview"]').attributes("aria-current")).toBeUndefined();
  expect(w.get('[data-testid="workspace-tab-code"]').attributes("href")).toBe("/p/my%20site/code");

  await w.get('[data-testid="workspace-tab-code"]').trigger("click"); await flushPromises();
  expect(router.currentRoute.value.name).toBe("project-code");
  expect(w.get('[data-testid="workspace-tab-code"]').attributes("aria-current")).toBe("page");

});

it("shows the label only on the selected tab, animated open", async () => {
  const { w } = await setup("/p/site/content");
  const label = (id: string) => w.get(`[data-testid="rail-tab-label"][data-tab="${id}"]`);
  expect(label("content").text()).toBe("Content");
  expect(label("content").classes()).toEqual(expect.arrayContaining(["opacity-100", "max-w-24", "transition-all", "text-sm"]));
  expect(label("preview").classes()).toEqual(expect.arrayContaining(["opacity-0", "max-w-0"]));
  expect(w.get('[data-testid="workspace-tab-content"]').classes()).toContain("transition-all");

  await w.get('[data-testid="workspace-tab-code"]').trigger("click");
  await flushPromises();
  expect(label("code").classes()).toContain("opacity-100");
  expect(label("content").classes()).toContain("opacity-0");
});

it("renders Settings as the last tab, linking to the project's settings", async () => {
  const { w } = await setup("/p/my%20site/preview");
  // Review lives in the footer, so it is left out here.
  const tabs = w.findAll('[data-testid^="workspace-tab-"]:not([data-testid="workspace-tab-review"])');
  expect(tabs.at(-1)!.attributes("data-testid")).toBe("workspace-tab-settings");
  expect(tabs.at(-1)!.attributes("href")).toBe("/p/my%20site/settings");
  expect(tabs.at(-1)!.attributes("aria-label")).toBe("Settings");
});

it("is a horizontal strip for the top bar, not a full-height column", async () => {
  const { w } = await setup("/p/site/preview");
  const rail = w.get('[data-testid="project-rail"]');
  expect(rail.classes()).toContain("items-center");
  expect(rail.classes()).toContain("justify-between");
  expect(rail.classes()).not.toContain("flex-col");
  expect(rail.classes()).not.toContain("w-14");
  expect(rail.classes()).not.toContain("h-full");
  expect(rail.attributes("data-tauri-drag-region")).toBeUndefined();
});

it("starts with what you're working on, then the tabs", async () => {
  const { w } = await setup("/p/site/preview");
  const start = w.get('[data-testid="project-rail-start"]').element;
  const divider = w.get('[data-testid="project-rail-home-divider"]').element;
  const first = w.get('[data-testid="rail-tab-item-preview"]').element;
  // Working on (with back, inside a task) → divider → first tab.
  expect(w.find('[data-testid="project-rail-home"]').exists()).toBe(false);
  expect(start.compareDocumentPosition(divider) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  expect(divider.compareDocumentPosition(first) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  expect(w.find('[data-testid="project-rail-back"]').exists()).toBe(false);
  expect(w.find('[data-testid="project-rail-forward"]').exists()).toBe(false);
});

it("keeps Review out of the edit tabs, in a Reviews | My work switch with its count", async () => {
  const { w } = await setup("/p/site/preview", 2);
  expect(order(w)).toEqual(["preview", "content", "design", "code", "plugins", "settings"]);
  expect(w.find('[data-testid="workspace-tab-review"]').exists()).toBe(false);
  expect(w.find('[data-testid="workspace-tab-history"]').exists()).toBe(false);
  expect(w.get('[data-testid="mode-switch"]').text()).toMatch(/Reviews\s*2\s*My work/);
  expect(w.get('[data-testid="place-build"]').attributes("aria-current")).toBe("page");
});

it("in Review hides the task picker and edit tabs, and My work goes back to the last tab", async () => {
  const { w, router } = await setup("/p/site/content", 2);
  await router.push("/p/site/review"); await flushPromises();
  expect(w.get('[data-testid="place-review"]').attributes("aria-current")).toBe("page");
  expect(w.find('[data-testid="project-rail-start"]').exists()).toBe(false);
  expect(order(w)).toEqual([]);
  expect(w.get('[data-testid="place-build"]').attributes("href")).toBe("/p/site/content");
});

it("reloads the review inbox when the project changes", async () => {
  const { w, router } = await setup("/p/one/preview", 1);
  const reviews = (hoisted.daemon as { api: { reviews: ReturnType<typeof vi.fn> } }).api.reviews;
  expect(reviews).toHaveBeenLastCalledWith("one");
  await router.push("/p/two/preview"); await flushPromises();
  expect(reviews).toHaveBeenLastCalledWith("two");
  w.unmount();
});

const order = (w: Awaited<ReturnType<typeof setup>>["w"]) =>
  w
    .findAll('[data-testid^="workspace-tab-"]')
    .map((t) => t.attributes("data-testid")!.slice("workspace-tab-".length));

/** happy-dom has no DataTransfer; the rail only needs these fields. */
const transfer = (dropEffect = "move") => ({ setData() {}, effectAllowed: "", dropEffect });

afterEach(() => localStorage.clear());

it("reorders tabs by dragging and remembers the order", async () => {
  const { w } = await setup("/p/site/preview");
  const item = (id: string) => w.get(`[data-testid="rail-tab-item-${id}"]`);
  const dataTransfer = transfer();

  await item("code").trigger("dragstart", { dataTransfer });
  await item("preview").trigger("dragover", { dataTransfer });
  expect(order(w)).toEqual(["code", "preview", "content", "design", "plugins", "settings"]);
  await item("code").trigger("dragend", { dataTransfer });

  expect(JSON.parse(localStorage.getItem("orso.rail.order")!)).toEqual(order(w));
  const again = await setup("/p/site/preview");
  expect(order(again.w)[0]).toBe("code");
});

it("puts the order back when a drag is cancelled", async () => {
  const { w } = await setup("/p/site/preview");
  const item = (id: string) => w.get(`[data-testid="rail-tab-item-${id}"]`);
  await item("code").trigger("dragstart", { dataTransfer: transfer() });
  await item("preview").trigger("dragover", { dataTransfer: transfer() });
  // Escape, or a drop outside the rail: the browser reports no drop effect.
  await item("code").trigger("dragend", { dataTransfer: transfer("none") });

  expect(order(w)).toEqual(["preview", "content", "design", "code", "plugins", "settings"]);
  expect(localStorage.getItem("orso.rail.order")).toBeNull();
});

it("moves a focused tab with Alt+Left and Alt+Right, and ignores plain arrows", async () => {
  const { w } = await setup("/p/site/preview");
  await w.get('[data-testid="workspace-tab-content"]').trigger("keydown", { key: "ArrowRight" });
  expect(order(w)[1]).toBe("content");

  await w.get('[data-testid="workspace-tab-content"]').trigger("keydown", { key: "ArrowRight", altKey: true });
  expect(order(w).slice(0, 3)).toEqual(["preview", "design", "content"]);
  await w.get('[data-testid="workspace-tab-preview"]').trigger("keydown", { key: "ArrowLeft", altKey: true });
  expect(order(w)[0]).toBe("preview");
});

it("keeps tabs missing from a saved order, and drops unknown ones", async () => {
  localStorage.setItem("orso.rail.order", JSON.stringify(["code", "gone", "preview"]));
  const { w } = await setup("/p/site/preview");
  expect(order(w)).toEqual(["code", "preview", "content", "design", "plugins", "settings"]);
});

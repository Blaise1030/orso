// @vitest-environment happy-dom
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, RouterView } from "vue-router";
import { flushPromises, mount } from "@vue/test-utils";
import { defineComponent, h } from "vue";
import { createPinia, setActivePinia } from "pinia";
import { clearBinding, resetOverrides, setBinding } from "@/lib/keybindings";
import { setFeature } from "@/lib/features";
import { createFakeDaemon } from "@/test/fakeDaemon";
import { queryPlugin } from "@/test/queryClient";

const hoisted = vi.hoisted(() => ({ daemon: null as unknown }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => hoisted.daemon }));

import ProjectRail from "./ProjectRail.vue";

const Page = defineComponent({ props: { id: String }, setup: (props) => () => h(ProjectRail, { projectId: props.id! }) });
const empty = { render: () => null };

const mounted: { unmount(): void }[] = [];
beforeEach(() => {
  setFeature("plugins", false);
  setFeature("code", true);
  resetOverrides();
  vi.stubGlobal("navigator", { platform: "MacIntel", userAgent: "" });
});
const press = (init: KeyboardEventInit) => {
  const e = new KeyboardEvent("keydown", { bubbles: true, cancelable: true, ...init });
  window.dispatchEvent(e);
  return e;
};
const modDigit = (n: number) => press({ key: String(n), code: `Digit${n}`, metaKey: true });
const modShiftR = () => press({ key: "R", code: "KeyR", metaKey: true, shiftKey: true });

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
        { path: "design", name: "project-design", component: empty },
        { path: "plugins", name: "project-plugins", component: empty },
        { path: "settings", name: "project-settings", component: empty },
        { path: "history", name: "project-history", component: empty },
        { path: "review/:number?", name: "project-review", component: empty },
      ] },
    ],
  });
  await router.push(start);
  const w = mount(RouterView, { global: { plugins: [router, queryPlugin().plugin] } });
  mounted.push(w);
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

it("shows the label only on the selected tab, without animating", async () => {
  const { w } = await setup("/p/site/content");
  const label = (id: string) => w.find(`[data-testid="rail-tab-label"][data-tab="${id}"]`);
  expect(label("content").text()).toBe("Content");
  expect(label("preview").exists()).toBe(false);
  expect(w.get('[data-testid="workspace-tab-content"]').classes()).not.toContain("transition-all");

  await w.get('[data-testid="workspace-tab-code"]').trigger("click");
  await flushPromises();
  expect(label("code").text()).toBe("Code");
  expect(label("content").exists()).toBe(false);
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
  expect(order(w)).toEqual(["preview", "content", "design", "code", "settings"]);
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

afterEach(() => {
  mounted.splice(0).forEach((w) => w.unmount());
  document.body.innerHTML = "";
  localStorage.clear();
  vi.unstubAllGlobals();
});

it("cannot be reordered: tabs are not draggable and Alt+arrows do nothing", async () => {
  const { w } = await setup("/p/site/preview");
  expect(w.find('[draggable="true"]').exists()).toBe(false);
  await w.get('[data-testid="workspace-tab-content"]').trigger("keydown", { key: "ArrowRight", altKey: true });
  expect(order(w)).toEqual(["preview", "content", "design", "code", "settings"]);
  expect(localStorage.getItem("orso.rail.order")).toBeNull();
});

it("keeps tabs missing from a saved order, and drops unknown ones", async () => {
  localStorage.setItem("orso.rail.order", JSON.stringify(["code", "gone", "preview"]));
  const { w } = await setup("/p/site/preview");
  expect(order(w)).toEqual(["code", "preview", "content", "design", "settings"]);
});

it("has no Code tab until Code is turned on in Settings", async () => {
  setFeature("code", false);
  const { w } = await setup("/p/site/preview");
  expect(order(w)).toEqual(["preview", "content", "design", "settings"]);
  setFeature("code", true);
  await flushPromises();
  expect(order(w)).toContain("code");
});

it("has no Plugins tab or key until Plugins is turned on, then shows it at once", async () => {
  // Not on the first tab, so a key that opened Plugins and got sent back would still show.
  const { w, router } = await setup("/p/site/content");
  expect(order(w)).not.toContain("plugins");
  const push = vi.spyOn(router, "push");
  modDigit(5);
  await flushPromises();
  expect(push).not.toHaveBeenCalled();
  expect(router.currentRoute.value.name).toBe("project-content");

  setFeature("plugins", true);
  await flushPromises();
  expect(order(w)).toEqual(["preview", "content", "design", "code", "plugins", "settings"]);
  modDigit(5);
  await flushPromises();
  expect(router.currentRoute.value.name).toBe("project-plugins");
});

it.each([
  [1, "project-preview"],
  [2, "project-content"],
  [3, "project-design"],
  [4, "project-code"],
  [5, "project-plugins"],
  [6, "project-settings"],
])("Mod+%i opens %s in My work", async (n, name) => {
  setFeature("plugins", true);
  const { router } = await setup("/p/site/history");
  const e = modDigit(n);
  await flushPromises();
  expect(e.defaultPrevented).toBe(true);
  expect(router.currentRoute.value.name).toBe(name);
});

it("keeps a Go to key on its tab when the rail's saved order changes", async () => {
  localStorage.setItem("orso.rail.order", JSON.stringify(["code", "preview", "content", "design", "plugins", "settings"]));
  const { w, router } = await setup("/p/site/preview");
  // The saved order is in effect: Code is drawn first, yet Mod+2 is still Content, not the tab in second place.
  expect(order(w)[0]).toBe("code");
  modDigit(2);
  await flushPromises();
  expect(router.currentRoute.value.name).toBe("project-content");
});

it("ignores the Go to keys in Reviews", async () => {
  const { w, router } = await setup("/p/site/review");
  for (const n of [1, 2, 3, 4, 5, 6]) modDigit(n);
  await flushPromises();
  expect(router.currentRoute.value.name).toBe("project-review");
  expect(w.find('[data-testid="workspace-tab-preview"]').exists()).toBe(false);
});

it("Mod+Shift+R goes to Reviews, and back to the tab it left", async () => {
  const { router } = await setup("/p/site/code");
  modShiftR();
  await flushPromises();
  expect(router.currentRoute.value.name).toBe("project-review");
  modShiftR();
  await flushPromises();
  expect(router.currentRoute.value.name).toBe("project-code");
});

it("Mod+Shift+R from Reviews opens the first tab when there is no tab to return to", async () => {
  const { router } = await setup("/p/site/review");
  modShiftR();
  await flushPromises();
  expect(router.currentRoute.value.name).toBe("project-preview");
});

it("handles none of its keys once the rail is gone, and leaves them to the browser", async () => {
  const { w, router } = await setup("/p/site/content");
  const push = vi.spyOn(router, "push");
  w.unmount();
  const keys = [modDigit(1), modShiftR()];
  await flushPromises();
  expect(keys.map((e) => e.defaultPrevented)).toEqual([false, false]);
  expect(push).not.toHaveBeenCalled();
});

// The tooltip opens after a pause on the tab, and its text is teleported to the body.
async function hoverTab(w: Awaited<ReturnType<typeof setup>>["w"], testid: string) {
  vi.useFakeTimers();
  try {
    await w.get(`[data-testid="${testid}"]`).trigger("pointermove", { pointerType: "mouse" });
    await vi.advanceTimersByTimeAsync(400);
  } finally {
    vi.useRealTimers();
  }
  await flushPromises();
  return document.body.querySelector('[role="tooltip"]')?.textContent ?? null;
}

it("hovering a tab that is not selected shows its name and key (F3.1)", async () => {
  const { w } = await setup("/p/site/preview");
  expect(await hoverTab(w, "workspace-tab-content")).toBe("Content ⌘2");
});

it("shows Ctrl+2 outside macOS (F3.1)", async () => {
  vi.stubGlobal("navigator", { platform: "Win32", userAgent: "" });
  const { w } = await setup("/p/site/preview");
  expect(await hoverTab(w, "workspace-tab-content")).toBe("Content Ctrl+2");
});

it("keeps a tab's key with the tab when the rail is reordered (F3.1)", async () => {
  localStorage.setItem("orso.rail.order", JSON.stringify(["code", "preview", "content", "design", "plugins", "settings"]));
  const { w } = await setup("/p/site/preview");
  expect(await hoverTab(w, "workspace-tab-code")).toBe("Code ⌘4");
});

it("shows a tab's new key without a reload, and none when it has none (F3.3)", async () => {
  const { w } = await setup("/p/site/preview");
  setBinding("go:content", "Mod+Shift+K");
  await flushPromises();
  expect(await hoverTab(w, "workspace-tab-content")).toBe("Content ⇧⌘K");
  clearBinding("go:content");
  await flushPromises();
  expect(await hoverTab(w, "workspace-tab-content")).toBe("Content");
});

it("the mode you are not in shows the key that switches to it, and follows a changed key (F3.1, F3.3)", async () => {
  const { w } = await setup("/p/site/preview");
  // In My work the key goes to Reviews, so only Reviews carries it.
  expect(w.get('[data-testid="place-review"]').attributes("title")).toBe("Reviews (⇧⌘R)");
  expect(w.get('[data-testid="place-build"]').attributes("title")).toBe("My work");
  setBinding("reviewMode", "Mod+Shift+K");
  await flushPromises();
  expect(w.get('[data-testid="place-review"]').attributes("title")).toBe("Reviews (⇧⌘K)");
  clearBinding("reviewMode");
  await flushPromises();
  expect(w.get('[data-testid="place-review"]').attributes("title")).toBe("Reviews");
});

it("in Reviews, My work carries the switch key and Reviews does not (F3.1)", async () => {
  const { w } = await setup("/p/site/review");
  expect(w.get('[data-testid="place-build"]').attributes("title")).toBe("My work (⇧⌘R)");
  expect(w.get('[data-testid="place-review"]').attributes("title")).toBe("Reviews");
});

it("gives the selected tab no tooltip, as before (F3.1)", async () => {
  const { w } = await setup("/p/site/content");
  expect(await hoverTab(w, "workspace-tab-content")).toBeNull();
});

it("writes the Reviews / My work key the Ctrl way outside macOS (F3.1)", async () => {
  vi.stubGlobal("navigator", { platform: "Win32", userAgent: "" });
  const { w } = await setup("/p/site/preview");
  expect(w.get('[data-testid="place-review"]').attributes("title")).toBe("Reviews (Ctrl+Shift+R)");
});

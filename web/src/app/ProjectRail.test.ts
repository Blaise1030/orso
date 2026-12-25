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
import { readText } from "@/test/readText";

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
  const w = mount(RouterView, { attachTo: document.body, global: { plugins: [router, queryPlugin().plugin] } });
  mounted.push(w);
  await flushPromises();
  return { w, router };
}

type Rail = Awaited<ReturnType<typeof setup>>["w"];
const trigger = (w: Rail) => w.get('[data-testid="rail-tabs"]');
/** A tab in the open menu, which is teleported to the body. */
const tab = (id: string) => document.body.querySelector<HTMLElement>(`[data-testid="workspace-tab-${id}"]`);
const tabIds = () =>
  [...document.body.querySelectorAll('[data-testid^="workspace-tab-"]')].map((t) => t.getAttribute("data-testid")!.slice("workspace-tab-".length));
async function openMenu(w: Rail) {
  await trigger(w).trigger("click");
  await flushPromises();
}

it("links each tab in the menu and marks the current one, including nested pages", async () => {
  const { w, router } = await setup("/p/my%20site/content/blog/welcome");
  await openMenu(w);
  expect(tab("content")!.getAttribute("aria-current")).toBe("page");
  expect(tab("preview")!.getAttribute("aria-current")).toBeNull();
  expect(tab("code")!.getAttribute("href")).toBe("/p/my%20site/code");

  tab("code")!.click();
  await flushPromises();
  expect(router.currentRoute.value.name).toBe("project-code");
  await openMenu(w);
  expect(tab("code")!.getAttribute("aria-current")).toBe("page");
});

it("names the open tab on the menu button, and follows it", async () => {
  const { w, router } = await setup("/p/site/content");
  expect(trigger(w).text()).toBe("Content");
  expect(trigger(w).attributes("aria-label")).toBe("Go to: Content");
  await router.push("/p/site/code");
  await flushPromises();
  expect(trigger(w).text()).toBe("Code");
});

it("still offers the menu on a page that is not one of the tabs", async () => {
  const { w } = await setup("/p/site/history");
  expect(trigger(w).text()).toBe("Go to");
});

it("lists Settings last, linking to the project's settings", async () => {
  const { w } = await setup("/p/my%20site/preview");
  await openMenu(w);
  expect(tabIds().at(-1)).toBe("settings");
  expect(tab("settings")!.getAttribute("href")).toBe("/p/my%20site/settings");
  expect(tab("settings")!.textContent).toContain("Settings");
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

it("keeps Review out of the edit tabs, in a Reviews · Drafts switch with its count (F8.3)", async () => {
  const { w } = await setup("/p/site/preview", 2);
  await openMenu(w);
  expect(tabIds()).toEqual(["preview", "content", "design", "code", "settings"]);
  expect(w.get('[data-testid="mode-switch"]').text()).toMatch(/Reviews\s*2\s*Drafts/);
  expect(w.get('[data-testid="place-build"]').attributes("aria-current")).toBe("page");
});

it("in Review hides the edit tabs, and Drafts goes back to the last tab", async () => {
  const { w, router } = await setup("/p/site/content", 2);
  await router.push("/p/site/review"); await flushPromises();
  expect(w.get('[data-testid="place-review"]').attributes("aria-current")).toBe("page");
  expect(w.find('[data-testid="rail-tabs"]').exists()).toBe(false);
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

afterEach(() => {
  mounted.splice(0).forEach((w) => w.unmount());
  document.body.innerHTML = "";
  localStorage.clear();
  vi.unstubAllGlobals();
});


it("keeps tabs missing from a saved order, and drops unknown ones", async () => {
  localStorage.setItem("orso.rail.order", JSON.stringify(["code", "gone", "preview"]));
  const { w } = await setup("/p/site/preview");
  await openMenu(w);
  expect(tabIds()).toEqual(["code", "preview", "content", "design", "settings"]);
});

it("has no Code tab until Code is turned on in Settings", async () => {
  setFeature("code", false);
  const { w } = await setup("/p/site/preview");
  await openMenu(w);
  expect(tabIds()).toEqual(["preview", "content", "design", "settings"]);
  setFeature("code", true);
  await flushPromises();
  expect(tabIds()).toContain("code");
});

it("has no Plugins tab or key until Plugins is turned on, then shows it at once", async () => {
  // Not on the first tab, so a key that opened Plugins and got sent back would still show.
  const { w, router } = await setup("/p/site/content");
  await openMenu(w);
  expect(tabIds()).not.toContain("plugins");
  const push = vi.spyOn(router, "push");
  modDigit(5);
  await flushPromises();
  expect(push).not.toHaveBeenCalled();
  expect(router.currentRoute.value.name).toBe("project-content");

  setFeature("plugins", true);
  await flushPromises();
  expect(tabIds()).toEqual(["preview", "content", "design", "code", "plugins", "settings"]);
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
])("Mod+%i opens %s in Drafts", async (n, name) => {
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
  await openMenu(w);
  expect(tabIds()[0]).toBe("code");
  modDigit(2);
  await flushPromises();
  expect(router.currentRoute.value.name).toBe("project-content");
});

it("ignores the Go to keys in Reviews", async () => {
  const { w, router } = await setup("/p/site/review");
  for (const n of [1, 2, 3, 4, 5, 6]) modDigit(n);
  await flushPromises();
  expect(router.currentRoute.value.name).toBe("project-review");
  expect(w.find('[data-testid="rail-tabs"]').exists()).toBe(false);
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

/** The keys a tab shows beside its name in the menu. */
const keysOf = (id: string) => [...tab(id)!.querySelectorAll("kbd")].map((k) => k.textContent!.trim()).join(" ");

it("shows each tab's key in the menu (F3.1)", async () => {
  const { w } = await setup("/p/site/preview");
  await openMenu(w);
  expect(tab("content")!.textContent).toContain("Content");
  expect(keysOf("content")).toBe("⌘2");
});

it("shows Ctrl+2 outside macOS (F3.1)", async () => {
  vi.stubGlobal("navigator", { platform: "Win32", userAgent: "" });
  const { w } = await setup("/p/site/preview");
  await openMenu(w);
  expect(keysOf("content")).toBe("Ctrl+2");
});

it("keeps a tab's key with the tab when the rail is reordered (F3.1)", async () => {
  localStorage.setItem("orso.rail.order", JSON.stringify(["code", "preview", "content", "design", "plugins", "settings"]));
  const { w } = await setup("/p/site/preview");
  await openMenu(w);
  expect(keysOf("code")).toBe("⌘4");
});

it("shows a tab's new key without a reload, and none when it has none (F3.3)", async () => {
  const { w } = await setup("/p/site/preview");
  await openMenu(w);
  setBinding("go:content", "Mod+Shift+K");
  await flushPromises();
  expect(keysOf("content")).toBe("⇧⌘K");
  clearBinding("go:content");
  await flushPromises();
  expect(keysOf("content")).toBe("");
});

it("the mode you are not in shows the key that switches to it, and follows a changed key (F3.1, F3.3)", async () => {
  const { w } = await setup("/p/site/preview");
  // In Drafts the key goes to Reviews, so only Reviews carries it.
  expect(w.get('[data-testid="place-review"]').attributes("title")).toBe("Reviews (⇧⌘R)");
  expect(w.get('[data-testid="place-build"]').attributes("title")).toBe("Drafts");
  setBinding("reviewMode", "Mod+Shift+K");
  await flushPromises();
  expect(w.get('[data-testid="place-review"]').attributes("title")).toBe("Reviews (⇧⌘K)");
  clearBinding("reviewMode");
  await flushPromises();
  expect(w.get('[data-testid="place-review"]').attributes("title")).toBe("Reviews");
});

it("in Reviews, Drafts carries the switch key and Reviews does not (F3.1)", async () => {
  const { w } = await setup("/p/site/review");
  expect(w.get('[data-testid="place-build"]').attributes("title")).toBe("Drafts (⇧⌘R)");
  expect(w.get('[data-testid="place-review"]').attributes("title")).toBe("Reviews");
});


it("writes the Reviews / Drafts key the Ctrl way outside macOS (F3.1)", async () => {
  vi.stubGlobal("navigator", { platform: "Win32", userAgent: "" });
  const { w } = await setup("/p/site/preview");
  expect(w.get('[data-testid="place-review"]').attributes("title")).toBe("Reviews (Ctrl+Shift+R)");
});

it.each(["/p/site/preview", "/p/site/review"])("says nothing about tasks on %s (F8.1)", async (path) => {
  const { w } = await setup(path, 2);
  if (w.find('[data-testid="rail-tabs"]').exists()) await openMenu(w);
  const text = readText();
  expect(text).toContain("Drafts");
  expect(text).not.toMatch(/task/i);
});

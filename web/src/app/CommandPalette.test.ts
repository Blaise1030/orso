// @vitest-environment happy-dom
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { flushPromises, mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { createMemoryHistory, createRouter } from "vue-router";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";
import { readText } from "@/test/readText";
import { setFeature } from "@/lib/features";
import { clearBinding, resetOverrides, setBinding } from "@/lib/keybindings";

const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon, toastError: vi.fn() }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));
vi.mock("@/lib/toast", () => ({ toast: { success: vi.fn(), error: h.toastError, warning: vi.fn() } }));

import CommandPalette from "./CommandPalette.vue";
import { assistantDialogOpen } from "@/modules/assistant";
import { useChangesStore } from "@/modules/changes";
import { useProjectsStore } from "@/modules/projects";

const empty = { render: () => null };

async function setup(start: string) {
  h.daemon = createFakeDaemon({
    listContentCollections: vi.fn(async () => [{ name: "blog" }]),
    listContentEntries: vi.fn(async () => [{ collection: "blog", id: "launch-week", path: "src/content/blog/launch-week.md", kind: "markdown" }]),
    tree: vi.fn(async () => ({ entries: [{ kind: "file", name: "index.astro", path: "src/pages/index.astro" }] })),
  });
  const pinia = createPinia();
  setActivePinia(pinia);
  useProjectsStore().projects = [
    { id: "site", name: "Site", port: 1, devserver: "running", autoApprove: false, repo: null },
    { id: "docs", name: "Docs", port: 2, devserver: "running", autoApprove: false, repo: "acme/docs" },
  ] as never;
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/", component: empty },
      { path: "/settings", component: empty },
      { path: "/p/:id/:rest(.*)*", component: empty },
    ],
  });
  await router.push(start);
  const w = mount(CommandPalette, { attachTo: document.body, global: { plugins: [pinia, router] } });
  mounted = w;
  return { w, router };
}

let mounted: { unmount(): void } | null = null;
afterEach(() => {
  mounted?.unmount();
  mounted = null;
  document.body.innerHTML = "";
  resetOverrides();
});

const press = (init: KeyboardEventInit = { metaKey: true }) =>
  window.dispatchEvent(new KeyboardEvent("keydown", { key: "k", code: "KeyK", bubbles: true, ...init }));
const palette = () => document.querySelector('[data-testid="command-palette"]');
const item = (id: string) => document.querySelector<HTMLElement>(`[data-testid="command-${id}"]`);
async function type(text: string) {
  const input = document.querySelector<HTMLInputElement>('[data-testid="command-palette-input"]')!;
  input.value = text;
  input.dispatchEvent(new Event("input"));
  await flushPromises();
}

beforeEach(() => {
  localStorage.clear();
  setFeature("code", true);
  assistantDialogOpen.value = false;
  vi.stubGlobal("navigator", { platform: "MacIntel", userAgent: "" });
  vi.stubGlobal("matchMedia", () => ({ matches: false, addEventListener() {}, removeEventListener() {} }));
});

it("toggles with ⌘K", async () => {
  await setup("/");
  press();
  await flushPromises();
  expect(palette()).not.toBeNull();
  press();
  await flushPromises();
  expect(palette()).toBeNull();
});

it("shows only global groups outside a project", async () => {
  await setup("/");
  press();
  await flushPromises();
  expect(item("nav:content")).toBeNull();
  expect(item("action:get-latest")).toBeNull();
  expect(item("project:site")).not.toBeNull();
  expect(item("theme:dark")).not.toBeNull();
  expect(item("action:app-settings")).not.toBeNull();
});

it("opens app settings from the root command group", async () => {
  const { router } = await setup("/");
  press();
  await flushPromises();
  item("action:app-settings")!.click();
  await flushPromises();
  expect(router.currentRoute.value.path).toBe("/settings");
});

it("navigates to tabs, entries and files inside a project", async () => {
  const { router } = await setup("/p/site/preview");
  press();
  await flushPromises();
  expect(item("project:site")).toBeNull();
  expect(item("entry:blog/launch-week")).toBeNull();

  expect(item("nav:history")).toBeNull();
  item("nav:design")!.click();
  await flushPromises();
  expect(router.currentRoute.value.path).toBe("/p/site/design");

  press();
  await flushPromises();
  await type("launch");
  item("entry:blog/launch-week")!.click();
  await flushPromises();
  expect(router.currentRoute.value.path).toBe("/p/site/content/blog/launch-week");

  press();
  await flushPromises();
  await type("index");
  item("file:src/pages/index.astro")!.click();
  await flushPromises();
  expect(router.currentRoute.value.path).toBe("/p/site/code/src/pages/index.astro");
});

it("switches the theme", async () => {
  await setup("/");
  press();
  await flushPromises();
  item("theme:dark")!.click();
  await flushPromises();
  expect(document.documentElement.classList.contains("dark")).toBe(true);
  expect(localStorage.getItem("orso.theme")).toBe("dark");
});

it("offers assistant setup and opens the dialog", async () => {
  await setup("/");
  press();
  await flushPromises();
  expect(item("action:assistant-setup")?.textContent).toContain("Set up your assistant");
  item("action:assistant-setup")!.click();
  await flushPromises();
  expect(assistantDialogOpen.value).toBe(true);
});

it("opens on the key it is rebound to, and no longer on ⌘K", async () => {
  await setup("/");
  setBinding("palette", "Mod+P");
  press();
  await flushPromises();
  expect(palette()).toBeNull();
  press({ metaKey: true, key: "p", code: "KeyP" });
  await flushPromises();
  expect(palette()).not.toBeNull();
});

it("does not open on Ctrl+K on a Mac, where Mod is ⌘", async () => {
  await setup("/");
  press({ ctrlKey: true });
  await flushPromises();
  expect(palette()).toBeNull();
});

it("asks for a new draft from its New draft row, inside a project, and says why when it can't (F3.1)", async () => {
  await setup("/p/site/preview");
  const newDraft = vi.spyOn(useChangesStore(), "newDraft").mockResolvedValueOnce().mockRejectedValueOnce(new Error("GitHub can't be reached"));
  press();
  await flushPromises();
  expect(item("action:new-change")!.textContent).toContain("New draft");
  item("action:new-change")!.click();
  await flushPromises();
  expect(newDraft).toHaveBeenCalledTimes(1);
  expect(palette()).toBeNull();
  press();
  await flushPromises();
  item("action:new-change")!.click();
  await flushPromises();
  expect(h.toastError).toHaveBeenCalledWith("GitHub can't be reached");
});

const keyOf = (id: string) => item(id)?.querySelector("kbd")?.textContent ?? null;

it("shows an action's key on its row (F3.2)", async () => {
  await setup("/p/site/preview");
  press();
  await flushPromises();
  expect(keyOf("action:new-change")).toBe("⌘N");
  expect(keyOf("nav:content")).toBe("⌘2");
  expect(keyOf("nav:home")).toBe("⇧⌘O");
  expect(keyOf("action:app-settings")).toBe("⌘,");
});

it("shows no key on a row that has no action, or whose action has no key (F3.2, F3.3)", async () => {
  await setup("/p/site/preview");
  clearBinding("newTask");
  press();
  await flushPromises();
  // Both rows are drawn; neither has a key.
  expect(item("action:get-latest")).not.toBeNull();
  expect(item("action:new-change")).not.toBeNull();
  expect(keyOf("action:get-latest")).toBeNull();
  expect(keyOf("action:new-change")).toBeNull();
});

it("shows a changed key without a reload (F3.3)", async () => {
  await setup("/p/site/preview");
  press();
  await flushPromises();
  expect(keyOf("action:new-change")).toBe("⌘N");
  setBinding("newTask", "Mod+Shift+K");
  await flushPromises();
  expect(keyOf("action:new-change")).toBe("⇧⌘K");
});

it("writes keys the Ctrl way outside macOS (F3.2)", async () => {
  vi.stubGlobal("navigator", { platform: "Win32", userAgent: "" });
  await setup("/p/site/preview");
  press({ ctrlKey: true });
  await flushPromises();
  expect(keyOf("action:new-change")).toBe("Ctrl+N");
});

it("offers drafts, never tasks, on both of its pages (F8.1)", async () => {
  await setup("/p/site/preview");
  Object.assign(h.daemon.api, { listChanges: async () => ({ changes: [{ branch: "content/a", title: "Fix hero" }], defaultBranch: "main" }) });
  press();
  await flushPromises();
  expect(readText()).toContain("Sync with live site");
  expect(readText()).not.toMatch(/task/i);
  item("action:switch-change")!.click();
  await flushPromises();
  expect(readText()).toContain("Fix hero");
  expect(readText()).not.toMatch(/task/i);
});

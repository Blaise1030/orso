// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { enableAutoUnmount, flushPromises, mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { ref } from "vue";
import { createMemoryHistory, createRouter } from "vue-router";
import { createFakeDaemon } from "@/test/fakeDaemon";
import type { SetupStatus } from "@/core/types";

const h = vi.hoisted(() => ({ daemon: null as unknown }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));

import App from "./App.vue";
import { clearBinding, resetOverrides } from "@/lib/keybindings";
import { SETUP_WAIT_MS, closeOnboarding, dismissSetup, openOnboarding } from "./app/setup";

const complete: SetupStatus = {
  git: true,
  gh: true,
  githubSignedIn: true,
  providers: [{ id: "claude", name: "Claude", available: true, chatReady: true }],
  projectsDir: "/p",
};

function mountWith(status: SetupStatus | (() => Promise<SetupStatus>)) {
  const setupStatus = vi.fn(typeof status === "function" ? status : async () => status);
  h.daemon = {
    ...createFakeDaemon({
      setupStatus,
      dismissSetup: vi.fn(async () => ({ dismissed: true as const })),
      githubStatus: vi.fn(async () => ({ configured: false, deviceFlow: false, source: null, user: null })),
    }),
    reason: ref(null),
    start: vi.fn(),
    stop: vi.fn(),
  };
  setActivePinia(createPinia());
  const w = mount(App, {
    global: { stubs: { RouterView: { template: "<main data-testid='shell' />" }, CommandPalette: true, AssistantDialog: true, Toaster: true } },
  });
  return { w, setupStatus };
}

enableAutoUnmount(afterEach);
afterEach(() => {
  localStorage.clear();
  closeOnboarding();
});

describe("App screenshots", () => {
  it("answers an agent's screenshot request on whatever page is open", async () => {
    const { w } = mountWith(complete);
    await flushPromises();
    expect(w.find("[data-testid='screenshot-host']").exists()).toBe(false);
    // The app on the daemon's own origin: a cross-site window answers without a frame.
    (h.daemon as ReturnType<typeof createFakeDaemon>).config.value = { origin: window.location.origin };
    (h.daemon as ReturnType<typeof createFakeDaemon>).emit({
      type: "preview.capture",
      projectId: "site-1",
      requestId: "r1",
      path: "/",
      device: "desktop",
    });
    await flushPromises();
    expect(w.findAll("[data-testid='screenshot-host']")).toHaveLength(1);
  });
});

describe("App setup gate", () => {
  it("shows onboarding on demand from settings, even when setup is complete, and leaves it on Start building", async () => {
    const { w } = mountWith(complete);
    await flushPromises();
    expect(w.find("[data-testid='shell']").exists()).toBe(true);

    openOnboarding();
    await flushPromises();
    expect(w.find("[data-testid='setup-check']").exists()).toBe(true);

    // Start building on the last step emits `continue`; there is no Skip.
    w.findComponent({ name: "SetupCheck" }).vm.$emit("continue");
    await flushPromises();
    expect(w.find("[data-testid='setup-check']").exists()).toBe(false);
    expect(w.find("[data-testid='shell']").exists()).toBe(true);
  });

  it("shows the setup check when something required is missing", async () => {
    const { w } = mountWith({
      ...complete,
      providers: [{ id: "claude", name: "Claude", available: true, chatReady: false }],
    });
    await flushPromises();
    expect(w.find("[data-testid='setup-check']").exists()).toBe(true);
    expect(w.find("[data-testid='shell']").exists()).toBe(false);
  });

  it("shows setup when GitHub isn't signed in, even with an assistant and the site builder", async () => {
    const { w } = mountWith({ ...complete, githubSignedIn: false });
    await flushPromises();
    expect(w.find("[data-testid='setup-check']").exists()).toBe(true);
    expect(w.find("[data-testid='shell']").exists()).toBe(false);
  });

  it("opens the shell when only the GitHub CLI is missing", async () => {
    const { w } = mountWith({ ...complete, gh: false });
    await flushPromises();
    expect(w.find("[data-testid='setup-check']").exists()).toBe(false);
    expect(w.find("[data-testid='shell']").exists()).toBe(true);
  });

  it("honors a daemon-backed dismiss even when setup is still incomplete", async () => {
    const { w } = mountWith({
      ...complete,
      setupDismissed: true,
      providers: [{ id: "claude", name: "Claude", available: true, chatReady: false }],
    });
    await flushPromises();
    expect(w.find("[data-testid='setup-check']").exists()).toBe(false);
    expect(w.find("[data-testid='shell']").exists()).toBe(true);
  });

  it("shows the setup check when an assistant is installed but not ready to chat", async () => {
    const { w } = mountWith({
      ...complete,
      providers: [{ id: "claude", name: "Claude", available: true, chatReady: false }],
    });
    await flushPromises();
    expect(w.find("[data-testid='setup-check']").exists()).toBe(true);
    expect(w.find("[data-testid='shell']").exists()).toBe(false);
  });

  it("shows the setup check when an assistant is installed but not ready to chat", async () => {
    const { w } = mountWith({
      ...complete,
      providers: [{ id: "claude", name: "Claude", available: true, chatReady: false }],
    });
    await flushPromises();
    expect(w.find("[data-testid='setup-check']").exists()).toBe(true);
    expect(w.find("[data-testid='shell']").exists()).toBe(false);
  });

  it("goes to the shell when everything is ready", async () => {
    const { w } = mountWith(complete);
    await flushPromises();
    expect(w.find("[data-testid='setup-check']").exists()).toBe(false);
    expect(w.find("[data-testid='shell']").exists()).toBe(true);
  });

  it("holds the shell back while the check is in flight", async () => {
    const { w } = mountWith(() => new Promise<SetupStatus>(() => {}));
    await flushPromises();
    const pending = w.find("[data-testid='setup-pending']");
    expect(pending.exists()).toBe(true);
    expect(pending.attributes("role")).toBe("status");
    expect(pending.text()).toContain("Loading…");
    expect(w.find("[data-testid='shell']").exists()).toBe(false);
    expect(w.find("[data-testid='setup-check']").exists()).toBe(false);
  });

  it("goes to the shell when the check fails", async () => {
    const { w } = mountWith(async () => {
      throw new Error("boom");
    });
    await flushPromises();
    expect(w.find("[data-testid='shell']").exists()).toBe(true);
    expect(w.text()).not.toContain("boom");
  });

  it("goes to the shell when the check takes too long", async () => {
    vi.useFakeTimers();
    try {
      const { w } = mountWith(() => new Promise<SetupStatus>(() => {}));
      await vi.advanceTimersByTimeAsync(SETUP_WAIT_MS);
      expect(w.find("[data-testid='shell']").exists()).toBe(true);
    } finally {
      vi.useRealTimers();
    }
  });

  it("opens the shell immediately once dismissed", () => {
    dismissSetup();
    const { w, setupStatus } = mountWith({
      ...complete,
      providers: [{ id: "claude", name: "Claude", available: true, chatReady: false }],
    });
    expect(w.find("[data-testid='shell']").exists()).toBe(true);
    expect(setupStatus).not.toHaveBeenCalled();
  });

  it("remembers the dismissal and opens the shell", async () => {
    const { w } = mountWith({
      ...complete,
      providers: [{ id: "claude", name: "Claude", available: true, chatReady: false }],
    });
    await flushPromises();
    w.findComponent({ name: "SetupCheck" }).vm.$emit("continue");
    await flushPromises();
    expect(w.find("[data-testid='shell']").exists()).toBe(true);
    expect(localStorage.length).toBe(1);
  });
});

describe("App menu shortcuts", () => {
  beforeEach(() => vi.stubGlobal("navigator", { platform: "MacIntel", userAgent: "" }));
  afterEach(() => vi.unstubAllGlobals());

  async function mountRouted() {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [{ path: "/", component: { template: "<p />" } }, { path: "/settings", component: { template: "<p />" } }],
    });
    await router.push("/");
    const { w } = mountWith(complete);
    w.unmount();
    const app = mount(App, {
      global: { plugins: [router], stubs: { RouterView: true, CommandPalette: true, AssistantDialog: true, Toaster: true } },
    });
    await flushPromises();
    return { app, router };
  }

  it("opens app settings with ⌘, and from the app menu's Settings…", async () => {
    const { router } = await mountRouted();
    window.dispatchEvent(new KeyboardEvent("keydown", { key: ",", code: "Comma", metaKey: true }));
    await flushPromises();
    expect(router.currentRoute.value.path).toBe("/settings");

    await router.push("/");
    window.dispatchEvent(new Event("orso:open-settings"));
    await flushPromises();
    expect(router.currentRoute.value.path).toBe("/settings");
  });

  afterEach(() => resetOverrides());

  it("does nothing on ⌘, once the action is unbound (F1.5)", async () => {
    const { router } = await mountRouted();
    clearBinding("settings");
    window.dispatchEvent(new KeyboardEvent("keydown", { key: ",", code: "Comma", metaKey: true }));
    await flushPromises();
    expect(router.currentRoute.value.path).toBe("/");
    // The app menu still opens it: it dispatches the event, whatever the key is.
    window.dispatchEvent(new Event("orso:open-settings"));
    await flushPromises();
    expect(router.currentRoute.value.path).toBe("/settings");
  });

  it("leaves ⌘F to the browser off the settings page (F1.2)", async () => {
    await mountRouted();
    const press = new KeyboardEvent("keydown", { key: "f", code: "KeyF", metaKey: true, cancelable: true });
    window.dispatchEvent(press);
    expect(press.defaultPrevented).toBe(false);
  });

  it("opens the projects page with ⇧⌘O and from the app menu's Projects", async () => {
    const { router } = await mountRouted();
    await router.push("/settings");
    window.dispatchEvent(new KeyboardEvent("keydown", { key: "O", code: "KeyO", metaKey: true, shiftKey: true }));
    await flushPromises();
    expect(router.currentRoute.value.path).toBe("/");

    await router.push("/settings");
    window.dispatchEvent(new Event("orso:open-projects"));
    await flushPromises();
    expect(router.currentRoute.value.path).toBe("/");
  });
});

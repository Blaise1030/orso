// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { enableAutoUnmount, flushPromises, mount } from "@vue/test-utils";
import { createMemoryHistory, createRouter } from "vue-router";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";
import type { UpdateStatus } from "@/core/types";

const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));

import { resetDesktopUpdateStore, startDesktopUpdates } from "@/app/desktopUpdateStore";
import AboutSettings from "./AboutSettings.vue";

// Nuxt UI links need a router, also for outside addresses.
const router = createRouter({ history: createMemoryHistory(), routes: [{ path: "/", component: { render: () => null } }] });
const NOTES = "https://github.com/Blaise1030/orso/releases/tag/v1.2.3";
const restartToUpdate = vi.fn(async () => {});

enableAutoUnmount(afterEach);
beforeEach(() => {
  restartToUpdate.mockClear();
  document.documentElement.dataset.desktop = "macos";
});
afterEach(() => {
  resetDesktopUpdateStore();
  delete document.documentElement.dataset.desktop;
});

async function open(status: UpdateStatus) {
  h.daemon = createFakeDaemon({ updates: async () => status, toursSeen: async () => [], restartToUpdate });
  startDesktopUpdates();
  const w = mount(AboutSettings, { global: { plugins: [router] } });
  await flushPromises();
  return w.find("[data-testid='about-update']");
}

describe("AboutSettings update row", () => {
  it("F1.3, F1.4: offers a ready update, also after its notice was closed", async () => {
    const row = await open({ state: "ready", version: "1.2.3", notesUrl: NOTES, dismissed: true });
    expect(row.exists()).toBe(true);
    expect(row.text()).toContain("Orso v1.2.3 is ready");
    expect(row.get("a").text()).toBe("What's new");
    expect(row.get("a").attributes("href")).toBe(NOTES);
    expect(row.get("button").text()).toBe("Restart to update");
    await row.get("button").trigger("click");
    expect(restartToUpdate).toHaveBeenCalledExactlyOnceWith(false);
  });

  it("F5.1: shows Download update when Orso can't update itself", async () => {
    const row = await open({ state: "manual", version: "1.2.3" });
    expect(row.text()).toContain("orso v1.2.3 is ready to download.");
    expect(row.findAll("button").map((b) => b.text())).toEqual(["Download update"]);
    const openWindow = vi.spyOn(window, "open").mockReturnValue(null);
    await row.get("button").trigger("click");
    expect(openWindow.mock.calls[0]?.[0]).toBe("https://github.com/Blaise1030/orso/releases/latest");
    openWindow.mockRestore();
  });

  it("F2.3: says so when an update failed, with Download update", async () => {
    const row = await open({ state: "swap_failed", version: "1.2.3", dismissed: true });
    expect(row.text()).toContain("Orso couldn't update itself to v1.2.3");
    expect(row.text()).not.toContain("Update available");
    expect(row.findAll("button").map((b) => b.text())).toEqual(["Download update"]);
  });

  it("F5.5: a browser tab shows no row", async () => {
    delete document.documentElement.dataset.desktop;
    h.daemon = createFakeDaemon({ toursSeen: async () => [] });
    startDesktopUpdates();
    const w = mount(AboutSettings, { global: { plugins: [router] } });
    h.daemon.emit({ type: "update.changed", state: "ready", version: "1.2.3" });
    await flushPromises();
    expect(w.find("[data-testid='about-update']").exists()).toBe(false);
  });

  it("shows no row without an update", async () => {
    expect((await open({ state: "none" })).exists()).toBe(false);
  });
});

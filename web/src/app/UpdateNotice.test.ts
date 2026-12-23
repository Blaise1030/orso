// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { enableAutoUnmount, flushPromises, mount } from "@vue/test-utils";
import { createMemoryHistory, createRouter } from "vue-router";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";
import { ApiError } from "@/core/api";
import type { UpdateStatus } from "@/core/types";
import { toast } from "@/lib/toast";

const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));

import UpdateNotice from "./UpdateNotice.vue";
import { resetDesktopUpdateStore, startDesktopUpdates } from "./desktopUpdateStore";

// Nuxt UI links need a router, also for outside addresses.
const router = createRouter({ history: createMemoryHistory(), routes: [{ path: "/", component: { render: () => null } }] });
const NOTES = "https://github.com/Blaise1030/orso/releases/tag/v1.2.3";
const ready: UpdateStatus = { state: "ready", version: "1.2.3", notesUrl: NOTES };
const manual: UpdateStatus = { state: "manual", version: "1.2.3", notesUrl: NOTES };

const updates = vi.fn<() => Promise<UpdateStatus>>();
const dismissUpdate = vi.fn<(version: string) => Promise<void>>();
const restartToUpdate = vi.fn<(force: boolean) => Promise<void>>();

enableAutoUnmount(afterEach);

beforeEach(() => {
  updates.mockReset().mockResolvedValue(ready);
  dismissUpdate.mockReset().mockResolvedValue();
  restartToUpdate.mockReset().mockResolvedValue();
  h.daemon = createFakeDaemon({ updates, dismissUpdate, restartToUpdate });
  document.documentElement.dataset.desktop = "macos";
  document.documentElement.dataset.desktopArch = "aarch64";
});

afterEach(() => {
  resetDesktopUpdateStore();
  delete document.documentElement.dataset.desktop;
  delete document.documentElement.dataset.desktopArch;
  vi.restoreAllMocks();
});

async function open(status: UpdateStatus = ready) {
  updates.mockResolvedValue(status);
  startDesktopUpdates();
  const w = mount(UpdateNotice, { global: { plugins: [router] } });
  await flushPromises();
  const button = (name: string) => w.findAll("button").find((b) => b.text() === name);
  return { w, button, notice: () => w.find("[data-testid='update-notice']") };
}

describe("UpdateNotice", () => {
  it("F1.3: a ready update says so, with Restart to update and What's new", async () => {
    const { w, button, notice } = await open();
    expect(notice().exists()).toBe(true);
    expect(notice().attributes("role")).toBe("status");
    expect(notice().text()).toContain("Orso v1.2.3 is ready");
    expect(button("Restart to update")).toBeDefined();
    expect(button("Download update")).toBeUndefined();
    const link = w.get("a");
    expect(link.text()).toBe("What's new");
    expect(link.attributes()).toMatchObject({ href: NOTES, target: "_blank" });
  });

  it("F1.3: leaves out What's new without a release page", async () => {
    const { w, notice } = await open({ state: "ready", version: "1.2.3" });
    expect(notice().exists()).toBe(true);
    expect(w.find("a").exists()).toBe(false);
  });

  it("F1.3: stays hidden until an update.changed event says one is ready", async () => {
    const { notice } = await open({ state: "none" });
    expect(notice().exists()).toBe(false);
    h.daemon.emit({ type: "update.changed", ...ready });
    await flushPromises();
    expect(notice().exists()).toBe(true);
    expect(notice().text()).toContain("Orso v1.2.3 is ready");
  });

  it("asks once per window, and again after the socket reconnects", async () => {
    const { notice } = await open({ state: "none" });
    startDesktopUpdates();
    await flushPromises();
    expect(updates).toHaveBeenCalledTimes(1);
    updates.mockResolvedValue(ready);
    h.daemon.simulateReconnect();
    await flushPromises();
    expect(updates).toHaveBeenCalledTimes(2);
    expect(notice().exists()).toBe(true);
  });

  it("keeps an event that arrives while the status is still loading", async () => {
    let answer!: (s: UpdateStatus) => void;
    updates.mockReturnValue(new Promise((resolve) => (answer = resolve)));
    startDesktopUpdates();
    const w = mount(UpdateNotice, { global: { plugins: [router] } });
    h.daemon.emit({ type: "update.changed", ...ready });
    answer({ state: "none" });
    await flushPromises();
    expect(w.find("[data-testid='update-notice']").exists()).toBe(true);
  });

  it("F1.4: stays hidden for a version that was closed before", async () => {
    const { notice } = await open({ ...ready, dismissed: true });
    expect(notice().exists()).toBe(false);
    h.daemon.emit({ type: "update.changed", ...manual, dismissed: true });
    await flushPromises();
    expect(notice().exists()).toBe(false);
    // Only that version: the next one shows again.
    h.daemon.emit({ type: "update.changed", ...ready, version: "1.2.4" });
    await flushPromises();
    expect(notice().text()).toContain("Orso v1.2.4 is ready");
  });

  it("F1.4: closing hides the notice at once and tells the daemon the version", async () => {
    dismissUpdate.mockReturnValue(new Promise(() => {}));
    const { w, notice } = await open();
    await w.get("button[aria-label='Dismiss']").trigger("click");
    expect(notice().exists()).toBe(false);
    expect(dismissUpdate.mock.calls).toEqual([["1.2.3"]]);
    // Only that version was closed: a newer one shows without a relaunch.
    h.daemon.emit({ type: "update.changed", ...ready, version: "1.2.4" });
    await flushPromises();
    expect(notice().text()).toContain("Orso v1.2.4 is ready");
  });

  it("F5.1: an update Orso can't install itself links this Mac's download", async () => {
    const openWindow = vi.spyOn(window, "open").mockReturnValue(null);
    const { button, notice } = await open(manual);
    expect(notice().text()).toContain("Update available");
    expect(notice().text()).toContain("orso v1.2.3 is ready to download.");
    expect(button("Restart to update")).toBeUndefined();
    await button("Download update")!.trigger("click");
    expect(openWindow).toHaveBeenCalledWith(
      "https://github.com/Blaise1030/orso/releases/latest/download/orso-aarch64-apple-darwin.dmg",
      "_blank",
      "noopener,noreferrer",
    );
  });

  it("F5.5: a browser tab asks nothing and shows nothing", async () => {
    delete document.documentElement.dataset.desktop;
    const { notice } = await open();
    h.daemon.emit({ type: "update.changed", ...ready });
    await flushPromises();
    expect(updates).not.toHaveBeenCalled();
    expect(notice().exists()).toBe(false);
  });

  it("restarts once, and stays busy after the daemon accepts", async () => {
    const { button } = await open();
    const restart = button("Restart to update")!;
    // Two clicks before Vue can redraw the button as disabled.
    restart.element.click();
    restart.element.click();
    await flushPromises();
    expect(restartToUpdate.mock.calls).toEqual([[false]]);
    expect(button("Restart to update")!.attributes("disabled")).toBeDefined();
  });

  it("F4.3: a copy refused at restart turns into Download update", async () => {
    const error = vi.spyOn(toast, "error");
    restartToUpdate.mockRejectedValue(new ApiError("CONFLICT", "not ready", 409, { reason: "not_ready" }));
    const { button } = await open();
    updates.mockResolvedValue(manual);
    await button("Restart to update")!.trigger("click");
    await flushPromises();
    expect(button("Restart to update")).toBeUndefined();
    expect(button("Download update")).toBeDefined();
    expect(error).not.toHaveBeenCalled();
    // The next update can be installed: its button isn't stuck busy.
    h.daemon.emit({ type: "update.changed", ...ready, version: "1.2.4" });
    await flushPromises();
    expect(button("Restart to update")!.attributes("disabled")).toBeUndefined();
  });

  it("F4.3: ready turning manual by event replaces the button too", async () => {
    const { button } = await open();
    expect(button("Restart to update")).toBeDefined();
    h.daemon.emit({ type: "update.changed", ...manual });
    await flushPromises();
    expect(button("Restart to update")).toBeUndefined();
    expect(button("Download update")).toBeDefined();
  });

  it("says so when the restart fails, and lets the person try again", async () => {
    const error = vi.spyOn(toast, "error");
    restartToUpdate.mockRejectedValueOnce(new ApiError("IO", "disk full", 500));
    const { button } = await open();
    await button("Restart to update")!.trigger("click");
    await flushPromises();
    expect(error).toHaveBeenCalledWith("Couldn't restart to update", { description: "disk full" });
    expect(button("Restart to update")!.attributes("disabled")).toBeUndefined();
    await button("Restart to update")!.trigger("click");
    expect(restartToUpdate).toHaveBeenCalledTimes(2);
  });
});

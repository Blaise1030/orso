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

import UpdateActions from "./UpdateActions.vue";
import UpdateNotice from "./UpdateNotice.vue";
import { resetDesktopUpdateStore, startDesktopUpdates } from "./desktopUpdateStore";

// Nuxt UI links need a router, also for outside addresses.
const router = createRouter({ history: createMemoryHistory(), routes: [{ path: "/", component: { render: () => null } }] });
const NOTES = "https://github.com/Blaise1030/orso/releases/tag/v1.2.3";
const ready: UpdateStatus = { state: "ready", version: "1.2.3", notesUrl: NOTES };
const manual: UpdateStatus = { state: "manual", version: "1.2.3", notesUrl: NOTES };

const swapFailed: UpdateStatus = { state: "swap_failed", version: "1.2.3" };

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

  it("F2.3: a failed update says so, with Download update", async () => {
    const openWindow = vi.spyOn(window, "open").mockReturnValue(null);
    const { w, button, notice } = await open(swapFailed);
    expect(notice().text()).toContain("Orso couldn't update itself to v1.2.3");
    expect(notice().text()).not.toContain("Update available");
    expect(button("Restart to update")).toBeUndefined();
    await button("Download update")!.trigger("click");
    expect(openWindow).toHaveBeenCalledTimes(1);
    await w.get("button[aria-label='Dismiss']").trigger("click");
    expect(notice().exists()).toBe(false);
    expect(dismissUpdate.mock.calls).toEqual([["1.2.3"]]);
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

  it("F2.7: the restart isn't stuck busy when Orso stays open after all", async () => {
    const { button } = await open();
    await button("Restart to update")!.trigger("click");
    await flushPromises();
    h.daemon.emit({ type: "update.changed", ...manual });
    h.daemon.emit({ type: "update.changed", ...ready, version: "1.2.4" });
    await flushPromises();
    expect(button("Restart to update")!.attributes("disabled")).toBeUndefined();
  });

  it("F2.7: nor when nothing more is heard: Orso closes within 20 seconds or not at all", async () => {
    const { button } = await open();
    vi.useFakeTimers();
    try {
      await button("Restart to update")!.trigger("click");
      await vi.advanceTimersByTimeAsync(20_000);
      expect(button("Restart to update")!.attributes("disabled")).toBeDefined();
      await vi.advanceTimersByTimeAsync(10_000);
      expect(button("Restart to update")!.attributes("disabled")).toBeUndefined();
    } finally {
      vi.useRealTimers();
    }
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

describe("Restart to update asks before losing work", () => {
  const AGENT = "An agent is still working. Restarting stops it.";
  const UNSAVED = "You have unsaved changes. Restarting discards them.";
  const agentRunning = () => new ApiError("CONFLICT", "an agent is still working", 409, { reason: "agent_running" });
  // What the content, design and project settings editors do while they hold an unsaved draft.
  const editorGuard = (event: Event) => {
    event.preventDefault();
    (event as BeforeUnloadEvent).returnValue = "";
  };

  // The dialog is outside the notice, on the page's body.
  const dialogs = () => [...document.querySelectorAll<HTMLElement>("[role='dialog']")];
  const text = () => dialogs().map((d) => d.textContent).join("|");
  async function pick(name: string) {
    const found = dialogs().flatMap((d) => [...d.querySelectorAll("button")]).filter((b) => b.textContent?.trim() === name);
    expect(found, `"${name}" buttons in ${dialogs().length} dialogs`).toHaveLength(1);
    found[0].click();
    await flushPromises();
  }

  afterEach(() => window.removeEventListener("beforeunload", editorGuard));

  async function clickRestart(status: UpdateStatus = ready) {
    const page = await open(status);
    const restart = async () => {
      await page.button("Restart to update")!.trigger("click");
      await flushPromises();
    };
    await restart();
    return { ...page, restart };
  }

  it("F3.1, F3.2: asks when an agent works; Not now changes nothing, Restart anyway forces it", async () => {
    const error = vi.spyOn(toast, "error");
    restartToUpdate.mockRejectedValueOnce(agentRunning()).mockRejectedValueOnce(agentRunning());
    const { button, notice, restart } = await clickRestart();
    expect(dialogs()).toHaveLength(1);
    expect(text()).toContain(AGENT);
    expect(text()).not.toContain(UNSAVED);

    await pick("Not now");
    expect(dialogs()).toHaveLength(0);
    expect(restartToUpdate.mock.calls).toEqual([[false]]);
    expect(notice().text()).toContain("Orso v1.2.3 is ready");
    expect(button("Restart to update")!.attributes("disabled")).toBeUndefined();

    await restart();
    await pick("Restart anyway");
    expect(dialogs()).toHaveLength(0);
    expect(restartToUpdate.mock.calls).toEqual([[false], [false], [true]]);
    expect(button("Restart to update")!.attributes("disabled")).toBeDefined();
    expect(error).not.toHaveBeenCalled();
  });

  it("F3.1: says so when Restart anyway fails, and lets the person try again", async () => {
    const error = vi.spyOn(toast, "error");
    restartToUpdate.mockRejectedValueOnce(agentRunning()).mockRejectedValueOnce(new ApiError("IO", "no helper", 500));
    const { button } = await clickRestart();
    await pick("Restart anyway");
    expect(error).toHaveBeenCalledWith("Couldn't restart to update", { description: "no helper" });
    expect(dialogs()).toHaveLength(0);
    expect(button("Restart to update")!.attributes("disabled")).toBeUndefined();
  });

  it("F3.2: Escape is the same as Not now", async () => {
    restartToUpdate.mockRejectedValueOnce(agentRunning());
    const { button } = await clickRestart();
    dialogs()[0].dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
    await flushPromises();
    expect(dialogs()).toHaveLength(0);
    expect(restartToUpdate.mock.calls).toEqual([[false]]);
    expect(button("Restart to update")!.attributes("disabled")).toBeUndefined();
  });

  it("F3.2: gives keyboard focus back to the button that asked", async () => {
    restartToUpdate.mockImplementationOnce(async () => {
      (document.activeElement as HTMLElement).blur(); // a real browser does this when the busy button is disabled
      throw agentRunning();
    });
    updates.mockResolvedValue(ready);
    startDesktopUpdates();
    const w = mount(UpdateNotice, { attachTo: document.body, global: { plugins: [router] } });
    await flushPromises();
    const button = w.get<HTMLButtonElement>("[data-testid='update-restart']");
    button.element.focus();
    await button.trigger("click");
    await flushPromises();
    await pick("Not now");
    await vi.waitFor(() => expect(document.activeElement).toBe(button.element));
  });

  it("F3.1: a double click on Restart anyway sends one restart", async () => {
    restartToUpdate.mockRejectedValueOnce(agentRunning());
    await clickRestart();
    const anyway = [...document.querySelectorAll("button")].find((b) => b.textContent?.trim() === "Restart anyway")!;
    anyway.click();
    anyway.click();
    await flushPromises();
    expect(restartToUpdate.mock.calls).toEqual([[false], [true]]);
  });

  it("F3.3: asks about unsaved changes before it sends a restart", async () => {
    window.addEventListener("beforeunload", editorGuard);
    const { button, restart } = await clickRestart();
    expect(dialogs()).toHaveLength(1);
    expect(text()).toContain(UNSAVED);
    expect(text()).not.toContain(AGENT);
    await pick("Not now");
    expect(dialogs()).toHaveLength(0);
    expect(restartToUpdate).not.toHaveBeenCalled();
    expect(button("Restart to update")!.attributes("disabled")).toBeUndefined();

    // They agreed to lose the edits only, so an agent that started meanwhile is still asked about.
    restartToUpdate.mockRejectedValueOnce(agentRunning());
    await restart();
    await pick("Restart anyway");
    expect(restartToUpdate.mock.calls).toEqual([[false]]);
    expect(text()).toContain(AGENT);
    await pick("Restart anyway");
    expect(restartToUpdate.mock.calls).toEqual([[false], [true]]);
  });

  it("F3.4: one dialog says both, before it sends a restart", async () => {
    window.addEventListener("beforeunload", editorGuard);
    // The agent started after the page last heard from the daemon.
    const { restart } = await clickRestart();
    await pick("Not now");
    updates.mockResolvedValue({ ...ready, agentRunning: true });
    await restart();
    expect(dialogs()).toHaveLength(1);
    expect(text()).toContain(AGENT);
    expect(text()).toContain(UNSAVED);
    expect(restartToUpdate).not.toHaveBeenCalled();
    await pick("Restart anyway");
    expect(restartToUpdate.mock.calls).toEqual([[true]]);
  });

  it("F3.3: sends nothing when it can't ask the daemon about agents", async () => {
    const error = vi.spyOn(toast, "error");
    window.addEventListener("beforeunload", editorGuard);
    const page = await open();
    updates.mockRejectedValueOnce(new ApiError("IO", "no answer", 500));
    await page.button("Restart to update")!.trigger("click");
    await flushPromises();
    expect(error).toHaveBeenCalledWith("Couldn't restart to update", { description: "no answer" });
    expect(restartToUpdate).not.toHaveBeenCalled();
    expect(page.button("Restart to update")!.attributes("disabled")).toBeUndefined();
  });

  it("F3.1: About's button opens the same single dialog, also when the notice is closed", async () => {
    restartToUpdate.mockRejectedValue(agentRunning());
    const { notice } = await open({ ...ready, dismissed: true });
    expect(notice().exists()).toBe(false);
    const about = mount(UpdateActions, { global: { plugins: [router] } });
    await about.get("[data-testid='update-restart']").trigger("click");
    await flushPromises();
    expect(dialogs()).toHaveLength(1);
    expect(text()).toContain(AGENT);
  });
});

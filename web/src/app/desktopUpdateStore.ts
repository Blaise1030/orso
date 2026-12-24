import { errorMessage } from "@orso/utils";
import { computed, ref } from "vue";
import type { UpdateStatus } from "@/core/types";
import { ApiError, useDaemon } from "@/infrastructure";
import { isMacDesktop } from "@/lib/desktop";
import { toast } from "@/lib/toast";

/** The Mac app's own update, as the daemon tells it; shared by the corner notice and About settings. */
export const desktopUpdate = ref<UpdateStatus>({ state: "none" });
/** What the corner notice and About settings both say. */
export const updateTitle = computed(() => {
  const { state, version } = desktopUpdate.value;
  if (state === "ready") return `Orso v${version} is ready`;
  if (state === "swap_failed") return `Orso couldn't update itself to v${version}`;
  return "Update available";
});
/** A restart was asked for. Stays on once the daemon accepts it: the app is about to quit. */
export const restarting = ref(false);
/** What a restart would lose, while the dialog asks about it. */
export const restartWarning = ref<{ agent: boolean; unsaved: boolean } | null>(null);
/** Orso ends itself 20 seconds after it accepts a restart, so a window still open by now stays open. */
const CLOSED_BY_NOW_MS = 30_000;

let askedFrom: HTMLElement | null = null;
let started = false;
/** Counts changes, so a slow `GET` never overwrites an event that arrived after it was sent. */
let changes = 0;

function apply(status: UpdateStatus) {
  changes++;
  desktopUpdate.value = status;
  if (status.state !== "ready") restarting.value = false; // the installer couldn't start after all
}

async function load() {
  const before = changes;
  try {
    const status = await useDaemon().api.updates();
    if (before === changes) apply(status);
  } catch {
    /* keep what we have; the next event or reconnect brings it up to date */
  }
}

/** Follow the daemon's update status. Once per window, and only in the Mac app's. */
export function startDesktopUpdates() {
  if (!isMacDesktop() || started) return;
  started = true;
  const daemon = useDaemon();
  daemon.on("update.changed", apply);
  daemon.onReconnected(() => void load());
  void load();
}

/** Close the corner notice for this version. About settings keeps offering it. */
export function dismissDesktopUpdate() {
  const { version } = desktopUpdate.value;
  if (!version) return;
  apply({ ...desktopUpdate.value, dismissed: true });
  void useDaemon().api.dismissUpdate(version).catch(() => {
    /* hidden in this window; it may show again after a restart */
  });
}

/** Asks the open editors' own `beforeunload` guards, which cancel the event while they hold a draft. */
function hasUnsavedChanges() {
  return !window.dispatchEvent(new Event("beforeunload", { cancelable: true }));
}

/** Restart into the update, or ask first when that loses work. */
export async function restartToUpdate() {
  if (restarting.value) return;
  askedFrom = document.activeElement as HTMLElement | null;
  restarting.value = true;
  if (!hasUnsavedChanges()) return send(false);
  // `force: false` restarts at once when no agent works, so with unsaved changes only read the status, then ask.
  try {
    const { agentRunning = false } = await useDaemon().api.updates();
    restartWarning.value = { agent: agentRunning, unsaved: true };
  } catch (e) {
    toast.error("Couldn't restart to update", { description: errorMessage(e) });
  }
  restarting.value = false;
}

/** Gives focus back after the dialog: the button lost it when it was disabled, before the dialog opened. */
export function focusWhereAsked(event: Event) {
  event.preventDefault();
  askedFrom?.focus();
}

/** "Restart anyway". Forces only past an agent the dialog named: one may have started since. */
export async function restartAnyway() {
  if (!restartWarning.value) return; // a second click while the dialog closes
  const { agent } = restartWarning.value;
  restartWarning.value = null;
  restarting.value = true;
  await send(agent);
}

async function send(force: boolean) {
  try {
    await useDaemon().api.restartToUpdate(force);
    setTimeout(() => (restarting.value = false), CLOSED_BY_NOW_MS);
  } catch (e) {
    const reason = e instanceof ApiError ? e.reason : undefined;
    if (reason === "agent_running") restartWarning.value = { agent: true, unsaved: hasUnsavedChanges() };
    else if (reason === "not_ready") await load();
    else toast.error("Couldn't restart to update", { description: errorMessage(e) });
    restarting.value = false;
  }
}

/** Test helper. */
export function resetDesktopUpdateStore() {
  desktopUpdate.value = { state: "none" };
  restarting.value = false;
  restartWarning.value = null;
  started = false;
}

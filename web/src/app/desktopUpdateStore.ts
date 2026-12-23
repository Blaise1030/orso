import { errorMessage } from "@orso/utils";
import { ref } from "vue";
import type { UpdateStatus } from "@/core/types";
import { ApiError, useDaemon } from "@/infrastructure";
import { isMacDesktop } from "@/lib/desktop";
import { toast } from "@/lib/toast";

/** The Mac app's own update, as the daemon tells it; shared by the corner notice and About settings. */
export const desktopUpdate = ref<UpdateStatus>({ state: "none" });
/** A restart was asked for. Stays on once the daemon accepts it: the app is about to quit. */
export const restarting = ref(false);

let started = false;
/** Counts changes, so a slow `GET` never overwrites an event that arrived after it was sent. */
let changes = 0;

function apply(status: UpdateStatus) {
  changes++;
  desktopUpdate.value = status;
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

export async function restartToUpdate() {
  if (restarting.value) return;
  restarting.value = true;
  try {
    await useDaemon().api.restartToUpdate(false);
  } catch (e) {
    if (e instanceof ApiError && e.reason === "not_ready") await load();
    else toast.error("Couldn't restart to update", { description: errorMessage(e) });
    restarting.value = false;
  }
}

/** Test helper. */
export function resetDesktopUpdateStore() {
  desktopUpdate.value = { state: "none" };
  restarting.value = false;
  started = false;
}

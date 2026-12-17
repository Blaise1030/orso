import { defineStore } from "pinia";
import { computed, onScopeDispose, ref } from "vue";
import { useLocalStorage } from "@vueuse/core";
import { useDaemon } from "@/core/daemon";
import type { DevserverState } from "@/core/types";
import { errorMessage, readPref, writePref } from "@orso/utils";
import { useAgentOutboxStore } from "@/modules/chat";
import { elementPrompt, type PickedElement } from "./elementPicker";
import { DEVICE_WIDTH, type Device } from "@/components/ui/browser-frame";
import { crashPrompt, pageErrorPrompt, type PageError } from "./pageErrors";


export const usePreviewStore = defineStore("preview", () => {
  const daemon = useDaemon();
  const outbox = useAgentOutboxStore();

  /**
   * The saved device, one value for the whole machine like `dark`. Canvas has its own key below,
   * so a user who saved Canvas before this key existed keeps it.
   */
  const savedDevice = useLocalStorage<string>("orso.preview.device", "desktop");
  /** The device shown; a saved value that isn't one of the devices reads as Desktop. */
  const device = computed<Device>({
    get: () => (Object.hasOwn(DEVICE_WIDTH, savedDevice.value) ? (savedDevice.value as Device) : "desktop"),
    set: (next) => {
      savedDevice.value = next;
    },
  });
  /** Canvas mode: every device side by side on a pan/zoom board, instead of one frame. */
  const canvas = useLocalStorage("orso.preview.canvas", false);
  /** Force right-to-left layout in the preview. */
  const rtl = ref(false);
  /** Preview in dark mode (`prefers-color-scheme: dark` and a `dark` class on `<html>`). */
  const dark = useLocalStorage("orso.preview.dark", false);
  /** Bumping this remounts the iframe. */
  const reloadNonce = ref(0);
  /** Bumping this asks the mounted preview to open `paths[project]`, ignoring frame history. */
  const navigateNonce = ref(0);
  /**
   * The page each project's frame last showed. A cross-origin frame cannot be read, so this is
   * what the reload reopens and what the address bar shows until the frame reports in.
   */
  const paths = ref<Record<string, string>>({});
  const pathKey = (projectId: string) => `orso.preview.path.${projectId}`;
  function framePathFor(projectId: string): string {
    return paths.value[projectId] ?? readPref(pathKey(projectId)) ?? "/";
  }
  function setFramePath(projectId: string, path: string) {
    paths.value = { ...paths.value, [projectId]: path };
    writePref(pathKey(projectId), path);
  }
  /** Open `path` in the live frame. Unlike `setFramePath`, this is a navigation, not a report. */
  function openPath(projectId: string, path: string) {
    setFramePath(projectId, path);
    navigateNonce.value++;
  }
  /** Live dev-server state per project, from `devserver.status` events. */
  const status = ref<Record<string, DevserverState>>({});
  const message = ref<Record<string, string | undefined>>({});
  const restarting = ref(false);
  const error = ref<string | null>(null);
  /** Element-picker mode in the preview frame. */
  const picking = ref(false);

  function setDevice(next: Device) {
    device.value = next;
    canvas.value = false;
  }

  function setCanvas(on: boolean) {
    canvas.value = on;
    // The picker restarts on whichever frame the board hands the bridge.
    picking.value = false;
  }

  function toggleRtl() {
    rtl.value = !rtl.value;
  }

  function toggleDark() {
    dark.value = !dark.value;
  }

  function setPicking(on: boolean) {
    picking.value = on;
  }

  function pick(element: PickedElement) {
    outbox.send({ kind: "element", element });
    picking.value = false;
  }

  /** The picked element's screenshot was saved: its badge now names the file for the agent. */
  function attachPickScreenshot(element: PickedElement, screenshot: string) {
    outbox.replace(elementPrompt(element).trim(), elementPrompt({ ...element, screenshot }).trim());
  }

  /** Put a fix request for a page error in the agent's input, to edit before sending. */
  function fixPageError(error: PageError, path: string) {
    outbox.send({ kind: "text", text: pageErrorPrompt(error, path) });
  }

  /** Put a preview-checks finding fix request in the agent's input. */
  function fixCheck(text: string) {
    const trimmed = text.trim();
    if (!trimmed) return;
    outbox.send({ kind: "text", text: trimmed });
  }

  function fixCrash(projectId: string) {
    outbox.send({ kind: "text", text: crashPrompt(message.value[projectId]) });
  }

  function reload() {
    reloadNonce.value++;
  }

  /** Sync a project's state from the project list (which itself tracks the same events). */
  function seed(projectId: string, state: DevserverState) {
    status.value[projectId] = state;
  }

  async function restart(projectId: string) {
    restarting.value = true;
    error.value = null;
    try {
      await daemon.api.restartDevserver(projectId);
      status.value[projectId] = "starting";
    } catch (e) {
      error.value = errorMessage(e);
    } finally {
      restarting.value = false;
    }
  }

  /**
   * Missed `devserver.status` events: forget the event-derived state so the panel falls back to
   * the (freshly reloaded) project list, and reload the frame in case the server restarted.
   */
  function resync() {
    status.value = {};
    message.value = {};
    reload();
  }

  const offs = [
    daemon.onReconnected(resync),
    daemon.on("events.lagged", resync),
    daemon.on("preview.reload", (e) => {
      // Remount when this project's preview is (or was) tracked, or when nothing is seeded yet.
      if (e.projectId in status.value || Object.keys(status.value).length === 0) reload();
    }),
    daemon.on("devserver.status", (e) => {
      const before = status.value[e.projectId];
      status.value[e.projectId] = e.state;
      message.value[e.projectId] = e.message;
      // The iframe loaded a 502 while the server was booting; reload once it is up.
      if (e.state === "ready" && before !== "ready") reload();
    }),
  ];
  onScopeDispose(() => offs.forEach((off) => off()));

  return {
    device,
    canvas,
    setCanvas,
    rtl,
    dark,
    reloadNonce,
    navigateNonce,
    framePathFor,
    setFramePath,
    openPath,
    status,
    message,
    restarting,
    error,
    picking,
    setDevice,
    toggleRtl,
    toggleDark,
    setPicking,
    pick,
    attachPickScreenshot,
    fixPageError,
    fixCheck,
    fixCrash,
    reload,
    seed,
    restart,
  };
});

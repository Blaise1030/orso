<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef, watch } from "vue";
import { BrowserFrame, DESKTOP_MIN_WIDTH, DEVICE_WIDTH, type Device } from "@/components/ui/browser-frame";
import { isCrossSite } from "@/core/config";
import { useDaemon } from "@/core/daemon";
import { previewOrigin } from "@/core/previewOrigin";

/**
 * Takes the screenshots agents ask for (`orso ctl screenshot`). The daemon can't see the page, so
 * it sends `preview.capture` to every open window; this is the window's answer. It loads the
 * page in a frame of its own that nobody sees, lays it out at the asked device's size, asks the page's
 * bridge for its first screen, sends the PNG back and removes the frame. The preview frame the
 * person is looking at is never touched. Mounted once in the app shell, so any open window
 * answers whatever route it is showing; the daemon keeps the first answer and ignores the rest.
 */
const daemon = useDaemon();

/** The frame's own key, so its test id never collides with a visible frame's. */
const KEY = "capture";
/** Viewport heights per device (CSS px); widths are the preview's own (DEVICE_WIDTH). */
const HEIGHT: Record<Device, number> = { desktop: 900, tablet: 1024, mobile: 844 };
const viewport = (device: Device) => ({ width: DEVICE_WIDTH[device] ?? DESKTOP_MIN_WIDTH, height: HEIGHT[device] });
/** How long the page gets to load and say its bridge is ready, then how long the capture gets. */
const READY_MS = 5_000;
const CAPTURE_MS = 3_000;
const NOT_LOADED = "The page didn't load in time, try again.";
const NO_BRIDGE = "This page can't screenshot itself (no orso bridge).";

interface Job {
  projectId: string;
  requestId: string;
  /** The preview origin's root. */
  base: string;
  /** The page the agent asked for (checked by the daemon); the frame keeps it on `base`'s origin. */
  path: string;
  device: Device;
}
const job = shallowRef<Job | null>(null);
/** Set while a request is being handled (even before its frame is mounted): one at a time. */
let busy = false;
/** The app went away: whatever is still on its way is dropped. */
let gone = false;
let readyTimer: ReturnType<typeof setTimeout> | undefined;
/** The capture frame has loaded a page (whether or not its bridge answered). */
let loaded = false;
const onLoad = (e: Event) => (loaded ||= e.target instanceof HTMLIFrameElement);

const box = ref<HTMLElement | null>(null);
const frame = ref<{
  canCapture: (side: string) => boolean;
  captureSide: (side: string, rect: { x: number; y: number; width: number; height: number }, timeoutMs?: number) => Promise<string>;
} | null>(null);
const frames = computed(() => (job.value ? [{ key: KEY, label: "Screenshot", url: job.value.base }] : []));

/** Frame, timer and listeners gone; the next request may start. */
function finish() {
  clearTimeout(readyTimer);
  readyTimer = undefined;
  loaded = false;
  job.value = null;
  busy = false;
}

/** End `current` and tell the daemon: the PNG, or why there isn't one. A late answer's 404 is fine. */
function answer(current: Job, result: Blob | { error: string }) {
  finish();
  daemon.api.answerScreenshot(current.projectId, current.requestId, result).catch(() => {});
}

function pngBlob(dataUrl: string): Blob | null {
  const [head, data] = dataUrl.split(",");
  if (head !== "data:image/png;base64" || data === undefined) return null;
  try {
    return new Blob([Uint8Array.from(atob(data), (c) => c.charCodeAt(0))], { type: "image/png" });
  } catch {
    return null;
  }
}

async function capture(current: Job) {
  clearTimeout(readyTimer);
  readyTimer = undefined;
  try {
    const el = box.value?.querySelector<HTMLIFrameElement>(`iframe[data-testid='browser-frame-iframe-${KEY}']`);
    if (!el || !frame.value) throw new Error(NOT_LOADED);
    // The frame's own rectangle, cut at the viewport: the first screen and no more.
    const { left, top, width, height } = el.getBoundingClientRect();
    const size = viewport(current.device);
    const first = { x: left, y: top, width: Math.min(width, size.width), height: Math.min(height, size.height) };
    const dataUrl = await frame.value.captureSide(KEY, first, CAPTURE_MS);
    const png = pngBlob(dataUrl);
    if (!png) throw new Error("The page didn't give a PNG.");
    if (job.value === current) answer(current, png);
  } catch (e) {
    let error = e instanceof Error ? e.message : String(e);
    // BrowserFrame's words for its timeout (CAPTURE_MS).
    if (error === "The preview didn't answer.") error = "The page took too long to capture.";
    if (job.value === current) answer(current, { error });
  }
}

// The bridge said it is ready (and can capture): take the shot.
watch(
  () => !!frame.value && !!job.value && frame.value.canCapture(KEY),
  (ready) => {
    if (ready && job.value) void capture(job.value);
  },
);

function answerError(e: { projectId: string; requestId: string }, error: string) {
  daemon.api.answerScreenshot(e.projectId, e.requestId, { error }).catch(() => {});
}

async function onRequest(e: { projectId: string; requestId: string; path: string; device: Device }) {
  if (busy) return;
  busy = true;
  try {
    if (!Object.hasOwn(HEIGHT, e.device)) throw new Error(`Unknown device "${e.device}".`);
    // The preview origin's cookie is SameSite=Lax: a frame here would get only 401s. Say so only
    // after the time a page gets, so a window that can take the shot answers first (first answer wins).
    if (isCrossSite(window.location.origin, daemon.config.value.origin)) {
      readyTimer = setTimeout(() => {
        finish();
        answerError(e, "This orso window is on another site than the preview, so it can't load the page.");
      }, READY_MS);
      return;
    }
    const access = await daemon.api.previewAccess(e.projectId);
    if (gone) return;
    const base = `${previewOrigin(access, daemon.config.value.origin)}/`;
    const current: Job = { projectId: e.projectId, requestId: e.requestId, base, path: e.path, device: e.device };
    job.value = current;
    readyTimer = setTimeout(
      // A page that loaded but never said it can capture has no bridge that can.
      () => job.value === current && answer(current, { error: loaded ? NO_BRIDGE : NOT_LOADED }),
      READY_MS,
    );
  } catch (err) {
    busy = false;
    answerError(e, err instanceof Error ? err.message : String(err));
  }
}

const off = daemon.on("preview.capture", onRequest);
onBeforeUnmount(() => {
  gone = true;
  off();
  finish();
});
</script>

<template>
  <!-- Never seen or reached, but laid out and loaded like any frame (a frame taken out of the layout may not load). -->
  <div
    v-if="job"
    ref="box"
    @load.capture="onLoad"
    inert
    aria-hidden="true"
    data-testid="screenshot-host"
    :style="{
      position: 'fixed',
      left: '0',
      top: '0',
      zIndex: -1,
      width: `${viewport(job.device).width}px`,
      height: `${viewport(job.device).height}px`,
      opacity: 0,
      pointerEvents: 'none',
      overflow: 'hidden',
    }"
  >
    <BrowserFrame ref="frame" :frames="frames" :device="job.device" :start-path="job.path" bare />
  </div>
</template>

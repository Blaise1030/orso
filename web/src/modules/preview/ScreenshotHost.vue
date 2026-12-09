<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef, watch } from "vue";
import { BrowserFrame } from "@/components/ui/browser-frame";
import { useDaemon } from "@/core/daemon";
import { previewOrigin } from "@/core/previewOrigin";

/**
 * Takes the screenshots agents ask for (`orso ctl screenshot`). The daemon can't see the page, so
 * it sends `preview.capture` to every open window; this is the window's answer. It loads the
 * page in a frame of its own that nobody sees, lays it out at desktop size, asks the page's
 * bridge for its first screen, sends the PNG back and removes the frame. The preview frame the
 * person is looking at is never touched. Mounted once in the app shell, so any open window
 * answers whatever route it is showing; the daemon keeps the first answer and ignores the rest.
 */
const daemon = useDaemon();

/** The frame's own key, so its test id never collides with a visible frame's. */
const KEY = "capture";
/** Desktop size, as the preview lays it out (CSS px). */
const VIEWPORT = { width: 1440, height: 900 };
/** How long the page gets to load and say its bridge is ready, then how long the capture gets. */
const READY_MS = 5_000;
const CAPTURE_MS = 3_000;

interface Job {
  projectId: string;
  requestId: string;
  /** The preview origin's root; the frame opens its home page. */
  base: string;
}
const job = shallowRef<Job | null>(null);
/** Set while a request is being handled (even before its frame is mounted): one at a time. */
let busy = false;
/** The app went away: whatever is still on its way is dropped. */
let gone = false;
let readyTimer: ReturnType<typeof setTimeout> | undefined;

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
    if (!el || !frame.value) throw new Error("The page didn't load in time, try again.");
    // The frame's own rectangle, cut at the viewport: the first screen and no more.
    const { left, top, width, height } = el.getBoundingClientRect();
    const first = { x: left, y: top, width: Math.min(width, VIEWPORT.width), height: Math.min(height, VIEWPORT.height) };
    const dataUrl = await frame.value.captureSide(KEY, first, CAPTURE_MS);
    const png = pngBlob(dataUrl);
    if (!png) throw new Error("The page didn't give a PNG.");
    if (job.value === current) answer(current, png);
  } catch (e) {
    if (job.value === current) answer(current, { error: e instanceof Error ? e.message : String(e) });
  }
}

// The bridge said it is ready (and can capture): take the shot.
watch(
  () => !!frame.value && !!job.value && frame.value.canCapture(KEY),
  (ready) => {
    if (ready && job.value) void capture(job.value);
  },
);

async function onRequest(e: { projectId: string; requestId: string }) {
  if (busy) return;
  busy = true;
  try {
    const access = await daemon.api.previewAccess(e.projectId);
    if (gone) return;
    const base = `${previewOrigin(access, daemon.config.value.origin)}/`;
    const current: Job = { projectId: e.projectId, requestId: e.requestId, base };
    job.value = current;
    readyTimer = setTimeout(
      () => job.value === current && answer(current, { error: "The page didn't load in time, try again." }),
      READY_MS,
    );
  } catch (err) {
    busy = false;
    daemon.api
      .answerScreenshot(e.projectId, e.requestId, { error: err instanceof Error ? err.message : String(err) })
      .catch(() => {});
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
    inert
    aria-hidden="true"
    data-testid="screenshot-host"
    :style="{
      position: 'fixed',
      left: '0',
      top: '0',
      zIndex: -1,
      width: `${VIEWPORT.width}px`,
      height: `${VIEWPORT.height}px`,
      opacity: 0,
      pointerEvents: 'none',
      overflow: 'hidden',
    }"
  >
    <BrowserFrame ref="frame" :frames="frames" bare />
  </div>
</template>

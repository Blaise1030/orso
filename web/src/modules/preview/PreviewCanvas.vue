<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, shallowReactive, shallowRef, watch } from "vue";
import { useLocalStorage, useResizeObserver } from "@vueuse/core";
import UButton from "@nuxt/ui/components/Button.vue";
import UIcon from "@nuxt/ui/components/Icon.vue";
import UTooltip from "@nuxt/ui/components/Tooltip.vue";
import type { Device } from "@/components/ui/browser-frame";
import CommentComposer from "./CommentComposer.vue";
import PinMenu from "./PinMenu.vue";
import { bridgePin, pinsForFrame, type PinMenuView } from "./pinState";
import type { CommentSpot, Composer } from "./comments";
import type { KeyInput } from "./commentKeys";
import { BRIDGE_TYPE, isBridgeMessage } from "./frameBridge";
import { commentDisabledReason, type FrameHealth } from "./commentAvailability";
import type { CanvasPin } from "./pinClient";
import { fitView, frameBounds, layoutFrames, wheelZoomFactor, zoomAt, type CanvasView } from "./canvas";

/**
 * Canvas mode: the page once per device on a board you pan (scroll / drag) and zoom (pinch,
 * ⌘/Ctrl+scroll). Built for speed:
 * - Pan and zoom never re-render: the board's transform and the dot grid are written straight to
 *   the DOM once per animation frame.
 * - Frames ignore the pointer until you click one, so scrolling over them pans the board and the
 *   idle frames cost nothing; only the active frame takes input.
 * - While the board moves, frames take no input and the board is promoted to its own GPU layer;
 *   it is dropped again at rest so the pages re-rasterise crisp at the new zoom.
 * - A frame loads only once it first comes into view, then stays loaded (unloading would reload).
 */
const props = defineProps<{
  /** The page to load in every frame. */
  href: string;
  dark: boolean;
  /** Changing this reloads every frame. */
  reloadKey: string;
  /** The element picker is on: a frame must be active to take the click. */
  picking?: boolean;
  /** The framed pages' origin: the only one the board posts to or hears from. */
  origin?: string | null;
  /** The comment tool is on: every frame takes the pointer, and a click opens a composer. */
  commenting?: boolean;
  /** Pins to draw: each frame shows the ones left on it (the bridge keeps to the frame's page). */
  pins?: CanvasPin[];
  /** "Show resolved" is on: resolved pins are drawn, dimmed. */
  showResolved?: boolean;
  /** The open comment composer, if any, and whether it is being submitted. */
  composer?: Composer | null;
  submitting?: boolean;
  commentError?: string | null;
  /** The clicked pin's menu, if one is open: which pin, where it sits in its frame, and what to show. */
  menu?: PinMenuView | null;
  /** Why the comment tool is disabled on the whole board (no frame can take a comment), if it is. */
  commentReason?: string | null;
}>();
const emit = defineEmits<{
  open: [device: Device];
  /** The frame the app's bridge should drive: the active one, else Desktop. */
  target: [frame: HTMLIFrameElement | null];
  /** A frame finished loading a page. */
  load: [frame: HTMLIFrameElement];
  /** The Comment button in the toolbar. */
  toggleComment: [];
  /** Comment mode: a click landed on a frame. `screenshot` is a PNG data URL of the element. */
  spot: [spot: CommentSpot, screenshot?: string];
  /** A shortcut key pressed inside a frame (the page is cross-origin, so the app can't hear it). */
  key: [input: KeyInput];
  text: [text: string];
  submit: [];
  dismiss: [];
  discard: [];
  /** A pin was clicked in a frame: its number and where its marker is in that frame. */
  pin: [device: Device, number: number, at: { cx: number; cy: number }];
  deletePin: [];
  resolvePin: [];
  reopenPin: [];
  /** The Show resolved button in the toolbar. */
  toggleResolved: [];
  closePin: [];
  /** Why each frame can't take comments (`null`: it can), whenever that changes; `{}` when the board goes away. */
  reasons: [reasons: Partial<Record<Device, string | null>>];
}>();

const frames = layoutFrames();
const bounds = frameBounds(frames);

const root = ref<HTMLElement | null>(null);
const world = ref<HTMLElement | null>(null);
const view: CanvasView = { x: 0, y: 0, scale: 1 };
/** Shown in the zoom control; the only reactive state pan/zoom touches. */
const zoomPercent = ref(100);
/** 1 / zoom, for the comment composer's placement (the CSS variable can't be read by script). Only the composer reads it. */
const inverseScale = shallowRef(1);
/** The frame taking pointer input, if any. */
const active = ref<Device | null>(null);
/** Same icons as the viewport switcher in the preview toolbar. */
const DEVICE_ICONS: Record<Device, string> = {
  desktop: "i-hugeicons-computer",
  tablet: "i-hugeicons-tablet-01",
  mobile: "i-hugeicons-smart-phone-01",
};
/** Frames that have come into view at least once. */
const loaded = reactive<Record<string, boolean>>({});
/** Frames grow to their page's full height (reported by the bridge), up to this. */
const MAX_FRAME_HEIGHT = 20000;
/** Each page's reported height; a frame without one shows the device's own height. */
const heights = reactive<Partial<Record<Device, number>>>({});
/**
 * Frames show the whole page (as tall as it is), or only the device's screen with the page
 * scrolling inside it. Switching reloads the frames: a full-height page has its viewport units
 * pinned, which only a fresh load undoes.
 */
const fullHeight = useLocalStorage("orso.preview.canvas.fullHeight", true);
const frameHeight = (f: (typeof frames)[number]) => (fullHeight.value ? (heights[f.device] ?? f.height) : f.height);
const frameKey = computed(() => `${props.reloadKey}:${fullHeight.value ? "full" : "screen"}`);
function toggleHeight() {
  fullHeight.value = !fullHeight.value;
  for (const d of Object.keys(heights) as Device[]) delete heights[d];
}

// --- Can a frame take comments? ----------------------------------------------------------------

/** A page's bridge answers `hello` at once; one that hasn't after this long has nothing running behind it. */
const BRIDGE_SILENT_AFTER_MS = 3000;
const freshHealth = (): FrameHealth => ({ buildError: false, silent: false });
/** What each frame's page has told the board: its bridge's version, a build error, or nothing at all. */
const health = reactive<Record<Device, FrameHealth>>({ desktop: freshHealth(), tablet: freshHealth(), mobile: freshHealth() });
const silenceTimers: Partial<Record<Device, ReturnType<typeof setTimeout>>> = {};
/** A page loaded: forget what the last one said, and wait for this one's bridge to answer. */
function watchBridge(device: Device) {
  clearTimeout(silenceTimers[device]);
  health[device] = freshHealth();
  silenceTimers[device] = setTimeout(() => (health[device].silent = true), BRIDGE_SILENT_AFTER_MS);
}
/** Why each frame can't take a comment now. A frame that hasn't come into view has no page to judge. */
const reasons = computed(() => {
  const out: Partial<Record<Device, string | null>> = {};
  for (const f of frames) out[f.device] = loaded[f.device] ? commentDisabledReason(health[f.device]) : null;
  return out;
});
watch(
  () => JSON.stringify(reasons.value),
  () => emit("reasons", { ...reasons.value }),
  { immediate: true },
);

/** A frame loaded a page: back to the device height, then (full height) ask the page for its height. */
function onFrameLoad(f: (typeof frames)[number], el: HTMLIFrameElement) {
  delete heights[f.device];
  // A fresh page: its address is not known until the bridge reports it.
  delete framePaths[f.device];
  // The panel says hello on `load` first, so the bridge knows who is asking.
  emit("load", el);
  if (props.origin && fullHeight.value) {
    el.contentWindow?.postMessage({ type: BRIDGE_TYPE, op: "fullpage", height: f.height }, props.origin);
  }
  // A fresh page has no pins and no comment mode yet.
  sendPins(f.device);
  watchBridge(f.device);
  if (props.commenting) toFrame(el, "pick:start", { comment: true });
}

function toFrame(el: HTMLIFrameElement | undefined, op: string, extra: Record<string, unknown> = {}) {
  if (!el || !props.origin) return;
  el.contentWindow?.postMessage({ type: BRIDGE_TYPE, op, ...extra }, props.origin);
}

/** The frame a message came from. */
function frameOf(source: MessageEventSource | null) {
  return frames.find((f) => iframes[f.device]?.contentWindow === source);
}

function onMessage(e: MessageEvent) {
  if (!e.source || !props.origin || e.origin !== props.origin) return;
  if (!isBridgeMessage(e.data)) return;
  const frame = frameOf(e.source);
  if (!frame) return;
  const data = e.data;
  if (data.op === "ready") {
    clearTimeout(silenceTimers[frame.device]);
    health[frame.device].version = data.version;
    health[frame.device].silent = false;
  } else if (data.op === "error") {
    if (data.error.kind === "build") health[frame.device].buildError = true;
  } else if (data.op === "error-cleared") {
    health[frame.device].buildError = false;
  } else if (data.op === "size") {
    if (!fullHeight.value) return;
    heights[frame.device] = Math.min(MAX_FRAME_HEIGHT, Math.max(frame.height, Math.round(data.height)));
  } else if (data.op === "pick" && data.point && props.commenting) {
    const { screenshot, ...element } = data.element;
    emit("spot", { device: frame.device, path: data.path ?? "/", element, point: data.point }, screenshot);
  } else if (data.op === "path") {
    // Where each frame is, so it is sent only the pins left on that page (and hides them elsewhere).
    // A page can send anything here, so a URL that doesn't parse is ignored.
    const path = URL.canParse(data.url) ? new URL(data.url).pathname : undefined;
    if (path === undefined) return;
    framePaths[frame.device] = path;
    // The open menu's pin is no longer on screen once its frame shows another page.
    const open = props.menu?.device === frame.device ? (props.pins ?? []).find((p) => p.number === props.menu!.number) : undefined;
    if (open && !pinsForFrame([open], frame.device, framePaths[frame.device], props.showResolved).length) emit("closePin");
    sendPins(frame.device);
  } else if (data.op === "pin") {
    const number = Number(data.id);
    if (data.cx === undefined || data.cy === undefined || !(props.pins ?? []).some((p) => p.number === number && p.device === frame.device)) return;
    emit("pin", frame.device, number, { cx: data.cx, cy: data.cy });
  } else if (data.op === "key") {
    emit("key", { key: data.key, editable: data.editable, ctrlKey: false, metaKey: false, altKey: false });
  }
}

// --- Comments --------------------------------------------------------------------------------

/** Every loaded frame is in comment mode while the tool is on, so the first click lands. */
function armFrames(on: boolean) {
  for (const f of frames) {
    // A frame that can't take a comment is left alone: an old bridge would start the plain picker.
    if (on && reasons.value[f.device]) continue;
    toFrame(iframes[f.device], on ? "pick:start" : "pick:stop", on ? { comment: true } : {});
  }
}
// A frame that can't take comments any more stops being armed; one that can again is armed.
watch(reasons, (now, before) => {
  if (!props.commenting) return;
  for (const f of frames) {
    const d = f.device;
    if (!!now[d] === !!before[d]) continue;
    toFrame(iframes[d], now[d] ? "pick:stop" : "pick:start", now[d] ? {} : { comment: true });
  }
});
watch(
  () => props.commenting,
  (on, was) => {
    if (on || was) armFrames(!!on);
  },
);

/** The page each frame last reported; the bridge says so on load and on every navigation. */
const framePaths: Partial<Record<Device, string>> = {};

/**
 * One click activates an idle frame. The cover swallows it, so a pin under it would need a second
 * click: tell the page where the click landed (frame px) and it opens the pin there, if any.
 */
function activate(device: Device, e: MouseEvent) {
  active.value = device;
  // A key press on the cover (no pointer, detail 0) has no position.
  if (e.detail > 0 && Number.isFinite(e.offsetX) && Number.isFinite(e.offsetY)) toFrame(iframes[device], "pin:at", { x: e.offsetX, y: e.offsetY });
}

/** The pins left on `device`'s frame and the page it is showing, as the bridge draws them. */
function sendPins(device: Device) {
  const pins = pinsForFrame(props.pins ?? [], device, framePaths[device], props.showResolved).map((p) => bridgePin(p, props.menu?.number === p.number));
  sentScale = view.scale;
  toFrame(iframes[device], "pins", { pins, scale: view.scale });
}
/** The zoom the frames last heard about; markers undo it, so a new zoom needs telling. */
let sentScale = 1;
let scaleTimer: ReturnType<typeof setTimeout> | undefined;
function sendScaleSoon() {
  clearTimeout(scaleTimer);
  scaleTimer = setTimeout(() => frames.forEach((f) => sendPins(f.device)), 120);
}
watch(
  () => [props.pins, props.menu?.number, props.showResolved] as const,
  () => frames.forEach((f) => sendPins(f.device)),
  { deep: true },
);

/** The mounted iframes, by device. */
const iframes = shallowReactive<Partial<Record<Device, HTMLIFrameElement>>>({});
function setIframe(device: Device, el: unknown) {
  if (el instanceof HTMLIFrameElement) iframes[device] = el;
  else delete iframes[device];
}
const target = computed(() => iframes[active.value ?? "desktop"] ?? null);
watch(target, (el) => emit("target", el), { immediate: true });

// Picking needs a frame that takes the pointer: with none active, use Desktop.
watch(
  () => props.picking,
  (on) => {
    if (on && !active.value) {
      active.value = "desktop";
      loaded.desktop = true;
    }
  },
  { immediate: true },
);

/** Once the reader pans or zooms, resizing the panel no longer refits the board. */
let moved = false;

// --- Rendering ------------------------------------------------------------------------------

let frameRequest = 0;
function schedule() {
  if (!frameRequest) frameRequest = requestAnimationFrame(apply);
}
function apply() {
  frameRequest = 0;
  const el = world.value;
  const bg = root.value;
  if (!el || !bg) return;
  el.style.transform = `translate3d(${view.x}px, ${view.y}px, 0) scale(${view.scale})`;
  // Labels and outlines stay the same size on screen whatever the zoom.
  el.style.setProperty("--canvas-inv", String(1 / view.scale));
  if (inverseScale.value !== 1 / view.scale) inverseScale.value = 1 / view.scale;
  // Dot grid: 24px at 100%, doubling its step when zoomed out so it never turns to noise.
  let step = 24 * view.scale;
  while (step < 12) step *= 2;
  bg.style.backgroundSize = `${step}px ${step}px`;
  bg.style.backgroundPosition = `${view.x}px ${view.y}px`;
  if (view.scale !== sentScale && props.pins?.length) sendScaleSoon();
  const percent = Math.round(view.scale * 100);
  if (zoomPercent.value !== percent) zoomPercent.value = percent;
}

// --- Moving -----------------------------------------------------------------------------------

let settleTimer: ReturnType<typeof setTimeout> | undefined;
/** Mark the board as moving: frames stop taking input and the board gets its own layer. */
function moving() {
  moved = true;
  const el = root.value;
  if (el && !el.dataset.moving) el.dataset.moving = "";
  clearTimeout(settleTimer);
  settleTimer = setTimeout(settle, 160);
}
function settle() {
  if (dragging) return;
  delete root.value?.dataset.moving;
}

function set(next: CanvasView) {
  view.x = next.x;
  view.y = next.y;
  view.scale = next.scale;
  schedule();
}

/** A CSS length in px set on the canvas or an ancestor (`--shell-top` etc.); 0 when unset. */
const insetPx = (el: HTMLElement, name: string) => parseFloat(getComputedStyle(el).getPropertyValue(name)) || 0;

/** Fits the frames into what the floating top bar, chat and toolbar leave visible. */
function fit() {
  const el = root.value;
  if (!el) return;
  const top = insetPx(el, "--shell-top");
  const right = insetPx(el, "--shell-chat") + insetPx(el, "--details-w");
  const bottom = insetPx(el, "--canvas-bottom");
  const next = fitView(bounds, el.clientWidth - right, el.clientHeight - top - bottom);
  set({ ...next, y: next.y + top });
}

function zoomBy(factor: number) {
  const el = root.value;
  if (!el) return;
  moving();
  set(zoomAt(view, factor, el.clientWidth / 2, el.clientHeight / 2));
}

function onWheel(e: WheelEvent) {
  e.preventDefault();
  moving();
  if (e.ctrlKey || e.metaKey) {
    // A trackpad pinch arrives as a ctrl+wheel.
    const rect = root.value!.getBoundingClientRect();
    set(zoomAt(view, wheelZoomFactor(e.deltaY, e.deltaMode), e.clientX - rect.left, e.clientY - rect.top));
  } else {
    const k = e.deltaMode === 1 ? 16 : 1;
    set({ ...view, x: view.x - e.deltaX * k, y: view.y - e.deltaY * k });
  }
}

let dragging = false;
let last = { x: 0, y: 0 };
function onPointerDown(e: PointerEvent) {
  if (e.button !== 0 && e.button !== 1) return;
  // Clicking the board itself (not a frame) releases the active frame and starts a pan.
  if ((e.target as HTMLElement).closest("[data-canvas-frame]")) return;
  active.value = null;
  dragging = true;
  last = { x: e.clientX, y: e.clientY };
  (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
  moving();
}
function onPointerMove(e: PointerEvent) {
  if (!dragging) return;
  moving();
  set({ ...view, x: view.x + e.clientX - last.x, y: view.y + e.clientY - last.y });
  last = { x: e.clientX, y: e.clientY };
}
function onPointerUp() {
  dragging = false;
  settle();
}

function onKeydown(e: KeyboardEvent) {
  if (e.key === "Escape") active.value = null;
  else if (e.key === "0" && (e.metaKey || e.ctrlKey)) {
    e.preventDefault();
    fit();
  }
}

// --- Lazy loading --------------------------------------------------------------------------

const frameEls = new Map<Device, HTMLElement>();
let observer: IntersectionObserver | null = null;
function track(device: Device, el: unknown) {
  if (!(el instanceof HTMLElement) || frameEls.get(device) === el) return;
  frameEls.set(device, el);
  observer?.observe(el);
}

onMounted(() => {
  fit();
  apply();
  // Root is the board's viewport; the margin starts a frame loading just before it scrolls in.
  observer = new IntersectionObserver(
    (entries) => {
      for (const entry of entries) {
        const device = (entry.target as HTMLElement).dataset.device as Device;
        if (entry.isIntersecting && !loaded[device]) {
          loaded[device] = true;
          observer?.unobserve(entry.target);
        }
      }
    },
    { root: root.value, rootMargin: "25%" },
  );
  for (const el of frameEls.values()) observer.observe(el);
  root.value?.addEventListener("wheel", onWheel, { passive: false });
  window.addEventListener("message", onMessage);
});

onBeforeUnmount(() => {
  observer?.disconnect();
  root.value?.removeEventListener("wheel", onWheel);
  window.removeEventListener("message", onMessage);
  cancelAnimationFrame(frameRequest);
  clearTimeout(settleTimer);
  clearTimeout(scaleTimer);
  for (const t of Object.values(silenceTimers)) clearTimeout(t);
  emit("reasons", {});
});

useResizeObserver(root, () => {
  if (!moved) fit();
});

// A new page releases the active frame; loaded frames follow the new address, the rest load when seen.
watch(
  () => props.href,
  () => (active.value = null),
);

const frameStyle = computed(() => ({
  colorScheme: props.dark ? "dark" : "light",
}));
</script>

<template>
  <div
    ref="root"
    class="preview-board relative h-full w-full touch-none overflow-hidden outline-none select-none"
    tabindex="0"
    role="region"
    aria-label="Preview canvas: every device side by side. Scroll or drag to pan, pinch or Command-scroll to zoom."
    data-testid="preview-board"
    @pointerdown="onPointerDown"
    @pointermove="onPointerMove"
    @pointerup="onPointerUp"
    @pointercancel="onPointerUp"
    @keydown="onKeydown"
  >
    <div ref="world" class="preview-board-world absolute top-0 left-0 origin-top-left">
      <section
        v-for="f in frames"
        :key="f.device"
        :ref="(el) => track(f.device, el)"
        data-canvas-frame
        :data-device="f.device"
        :data-active="active === f.device ? '' : undefined"
        class="preview-board-frame absolute"
        :class="{ 'z-10': (composer && composer.device === f.device) || (menu && menu.device === f.device) }"
        :style="{ left: `${f.x}px`, top: `${f.y}px`, width: `${f.width}px`, height: `${frameHeight(f)}px` }"
        :data-testid="`board-frame-${f.device}`"
      >
        <button
          type="button"
          class="preview-board-label text-muted hover:text-highlighted absolute bottom-full left-0 flex items-center gap-[0.5em] whitespace-nowrap"
          :title="`Open ${f.label} on its own`"
          :data-testid="`board-label-${f.device}`"
          @dblclick="emit('open', f.device)"
          @click="active = f.device"
        >
          <UIcon :name="DEVICE_ICONS[f.device]" class="size-[1.15em] shrink-0" aria-hidden="true" />
          <span class="text-highlighted font-medium">{{ f.label }}</span>
          <span class="tabular-nums">{{ f.width }} × {{ f.height }}</span>
        </button>
        <p
          v-if="reasons[f.device]"
          class="preview-board-reason text-warning absolute top-full left-0 flex w-full items-start gap-[0.5em]"
          role="status"
          :data-testid="`board-frame-reason-${f.device}`"
        >
          <UIcon name="i-hugeicons-alert-02" class="mt-[0.15em] size-[1.15em] shrink-0" aria-hidden="true" />
          <span>{{ reasons[f.device] }}</span>
        </p>
        <iframe
          v-if="loaded[f.device]"
          :key="frameKey"
          :ref="(el) => setIframe(f.device, el)"
          :src="href"
          :title="`Site preview, ${f.label}`"
          class="block h-full w-full border-0"
          :class="dark ? 'bg-neutral-950' : 'bg-white'"
          :style="frameStyle"
          :data-testid="`board-iframe-${f.device}`"
          @load="onFrameLoad(f, $event.target as HTMLIFrameElement)"
        />
        <div v-else class="bg-elevated h-full w-full" aria-hidden="true" />
        <CommentComposer
          v-if="composer && composer.device === f.device"
          :composer="composer"
          :frame="{ width: f.width, height: frameHeight(f) }"
          :scale="inverseScale"
          :submitting="!!submitting"
          :error="commentError ?? null"
          @update:text="emit('text', $event)"
          @submit="emit('submit')"
          @dismiss="emit('dismiss')"
          @discard="emit('discard')"
        />
        <PinMenu
          v-if="menu && menu.device === f.device"
          :point="{ x: menu.cx, y: menu.cy }"
          :note="menu.note"
          :orphaned="menu.orphaned"
          :error="menu.error"
          :deleting="menu.deleting"
          :resolved="menu.resolved"
          :resolving="menu.resolving"
          :frame="{ width: f.width, height: frameHeight(f) }"
          :scale="inverseScale"
          @delete="emit('deletePin')"
          @resolve="emit('resolvePin')"
          @reopen="emit('reopenPin')"
          @close="emit('closePin')"
        />
        <!-- Idle frames are covered: the board keeps the wheel and drag, and one click activates. -->
        <button
          v-if="active !== f.device && (!commenting || reasons[f.device])"
          type="button"
          class="absolute inset-0 cursor-default"
          :aria-label="`Use the ${f.label} preview`"
          :data-testid="`board-activate-${f.device}`"
          @click="activate(f.device, $event)"
        />
      </section>
    </div>

    <p
      v-if="commentReason"
      class="bg-default border-default text-warning pointer-events-none absolute bottom-[calc(var(--canvas-bottom,0px)+3.5rem)] left-[calc((100%-calc(var(--shell-chat,0px)+var(--details-w,0px)))/2)] flex max-w-[90%] -translate-x-1/2 items-center gap-1.5 rounded-md border px-2.5 py-1 text-xs shadow-xs"
      role="status"
      data-testid="board-comment-reason"
    >
      <UIcon name="i-hugeicons-alert-02" class="size-3.5 shrink-0" aria-hidden="true" />
      <span>{{ commentReason }}</span>
    </p>
    <div
      class="bg-background/90 border-default shadow-pill absolute bottom-[calc(var(--canvas-bottom,0px)+0.5rem)] left-[calc((100%-calc(var(--shell-chat,0px)+var(--details-w,0px)))/2)] flex -translate-x-1/2 items-center gap-0.5 rounded-full border p-1 backdrop-blur-xl"
      data-pill
      data-testid="board-zoom"
      @pointerdown.stop
    >
      <UTooltip text="Zoom out">
        <UButton color="neutral" variant="ghost" size="xs" icon="i-hugeicons-zoom-out-area" aria-label="Zoom out" @click="zoomBy(1 / 1.25)" />
      </UTooltip>
      <UTooltip text="Fit all (⌘0)">
        <UButton
          color="neutral"
          variant="ghost"
          size="xs"
          class="min-w-12 justify-center tabular-nums"
          :label="`${zoomPercent}%`"
          aria-label="Fit all frames"
          data-testid="board-fit"
          @click="fit()"
        />
      </UTooltip>
      <UTooltip text="Zoom in">
        <UButton color="neutral" variant="ghost" size="xs" icon="i-hugeicons-zoom-in-area" aria-label="Zoom in" @click="zoomBy(1.25)" />
      </UTooltip>
      <div class="bg-accented mx-0.5 h-4 w-px" aria-hidden="true" />
      <UTooltip :text="commentReason ?? (commenting ? 'Stop commenting (Esc)' : 'Comment on the page (C)')">
        <UButton
          color="neutral"
          :variant="commenting ? 'soft' : 'ghost'"
          size="xs"
          icon="i-hugeicons-comment-add-01"
          aria-label="Comment"
          :aria-pressed="!!commenting"
          :disabled="!!commentReason"
          data-testid="board-comment"
          @click="emit('toggleComment')"
        />
      </UTooltip>
      <UTooltip :text="showResolved ? 'Hide resolved comments' : 'Show resolved comments'">
        <UButton
          color="neutral"
          :variant="showResolved ? 'soft' : 'ghost'"
          size="xs"
          icon="i-hugeicons-checkmark-circle-02"
          aria-label="Show resolved"
          :aria-pressed="!!showResolved"
          data-testid="board-show-resolved"
          @click="emit('toggleResolved')"
        />
      </UTooltip>
      <UTooltip :text="fullHeight ? 'Showing full page height: show screen height' : 'Showing screen height: show full page height'">
        <UButton
          color="neutral"
          :variant="fullHeight ? 'soft' : 'ghost'"
          size="xs"
          :icon="fullHeight ? 'i-hugeicons-unfold-vertical' : 'i-hugeicons-fold-vertical'"
          aria-label="Full page height"
          :aria-pressed="fullHeight"
          data-testid="board-height"
          @click="toggleHeight()"
        />
      </UTooltip>
    </div>
  </div>
</template>

<style scoped>
.preview-board {
  background-color: var(--ui-bg);
  background-image: radial-gradient(circle, var(--ui-border-accented) 1px, transparent 1.25px);
}
/* While the board moves: no frame takes input, and the board composites as one layer. */
.preview-board[data-moving] .preview-board-world {
  will-change: transform;
}
.preview-board[data-moving] iframe {
  pointer-events: none;
}
.preview-board-frame {
  /* A hairline that stays one screen pixel at any zoom. */
  box-shadow: 0 0 0 calc(1px * var(--canvas-inv, 1)) var(--ui-border-accented);
  /* Layout only: paint containment would clip the label drawn above the frame. This makes the frame a
     stacking context, so the frame holding the comment composer is raised (z-10) above its neighbours. */
  contain: layout;
}
.preview-board-frame[data-active] {
  box-shadow: 0 0 0 calc(2px * var(--canvas-inv, 1)) var(--ui-primary);
}
.preview-board-reason {
  font-size: calc(12px * var(--canvas-inv, 1));
  padding-top: calc(8px * var(--canvas-inv, 1));
}
.preview-board-label {
  font-size: calc(12px * var(--canvas-inv, 1));
  padding-bottom: calc(8px * var(--canvas-inv, 1));
}
</style>

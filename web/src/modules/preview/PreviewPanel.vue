<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from "vue";
import { useElementSize, useEventListener } from "@vueuse/core";
import type { DropdownMenuItem } from "@nuxt/ui";
import UButton from "@nuxt/ui/components/Button.vue";
import UAlert from "@nuxt/ui/components/Alert.vue";
import UChip from "@nuxt/ui/components/Chip.vue";
import UDropdownMenu from "@nuxt/ui/components/DropdownMenu.vue";
import UEmpty from "@nuxt/ui/components/Empty.vue";
import UIcon from "@nuxt/ui/components/Icon.vue";
import UInput from "@nuxt/ui/components/Input.vue";
import UTooltip from "@nuxt/ui/components/Tooltip.vue";
import { isCrossSite } from "@/core/config";
import { useDaemon } from "@/core/daemon";
import { type PreviewAccess, previewHref, previewOrigin } from "@/core/previewOrigin";
import type { DevserverState, PreviewActEvent } from "@/core/types";
import { CleanupChangeButton } from "@/modules/changes";
import { frameHref, framePath } from "@orso/utils";
import { type PickedElement, relativeFile } from "./elementPicker";
import { BRIDGE_TYPE, dataUrlToBlob, isBridgeMessage, type BridgeMessage } from "./frameBridge";
import { useChatPanelLayout } from "@/lib/chatPanelLayout";
import { isMacPlatform } from "@/lib/desktop";
import { useActionHandler } from "@/lib/keybindingDispatch";
import { bindingFor, bindingKbds, matchesEvent } from "@/lib/keybindings";
import { insetShellClass } from "@/lib/insetShell";
import { auditHtml, type PageAudit } from "./checks/auditDocument";
import type { Finding } from "./checks/findings";
import type { PageMeta } from "./checks/meta";
import type { ResourceSummary } from "./checks/resourceSummary";
import { DESKTOP_MIN_WIDTH, DEVICE_WIDTH, frameFit, type Device } from "@/components/ui/browser-frame";
import { useFrameHistory } from "./frameHistory";
import PageDetailsSidebar from "./PageDetailsSidebar.vue";
import PreviewCanvas from "./PreviewCanvas.vue";
import { newPagePrompt } from "./newPage";
import { useCommentsStore, type CommentSpot } from "./comments";
import { usePinMenuStore } from "./pinMenu";
import type { PinMenuView } from "./pinState";
import { isEditableTarget, type KeyInput } from "./commentKeys";
import type { CanvasPin } from "./pinClient";
import { useAgentOutboxStore } from "@/modules/chat";
import type { PageError } from "./pageErrors";
import { usePreviewStore } from "./store";

const props = defineProps<{ projectId: string; devserver?: DevserverState }>();

const store = usePreviewStore();
const comments = useCommentsStore();
const pinMenu = usePinMenuStore();
/** One array for "no pins", so the canvas isn't handed a new one on every render. */
const NO_PINS: CanvasPin[] = [];
const panelLayout = useChatPanelLayout();
/** Floating agent chrome sits under the preview, so the shell gets a full radius again. */
const shellClass = computed(() =>
  insetShellClass(panelLayout.floating.value, {
    flushTop: panelLayout.floating.value,
    extra: "relative flex min-h-0 flex-1 flex-col bg-transparent",
  }),
);
const daemon = useDaemon();

watch(
  () => [props.projectId, props.devserver] as const,
  ([id, state]) => {
    if (state) store.seed(id, state);
  },
  { immediate: true },
);

const state = computed<DevserverState>(
  () => store.status[props.projectId] ?? props.devserver ?? "starting",
);

/**
 * The daemon serves the preview at the root of an origin of its own (a loopback port that
 * proxies the dev server), so the site runs with base `/` as in production. The frame is
 * therefore always cross-origin: everything the panel does inside it (picking, appearance,
 * address, errors, Page details) goes through the bridge orso injects
 * into every dev page (see `packages/bridge/bridge.js`), and messages are exchanged with
 * that origin only.
 */
const access = ref<PreviewAccess | null>(null);
const accessError = ref<string | null>(null);
let accessRun = 0;

async function loadAccess() {
  const run = ++accessRun;
  try {
    const next = await daemon.api.previewAccess(props.projectId);
    if (run !== accessRun) return;
    accessError.value = null;
    // Keep the object when nothing changed, so the frame is not remounted.
    if (next.port !== access.value?.port || next.token !== access.value?.token) access.value = next;
  } catch (e) {
    if (run !== accessRun) return;
    accessError.value = e instanceof Error ? e.message : String(e);
  }
}

watch(
  () => props.projectId,
  () => {
    access.value = null;
    void loadAccess();
  },
  { immediate: true },
);
// A restart can follow a project being removed and re-added; ask again once it is up.
watch(state, (now, before) => {
  if (now === "ready" && before !== "ready") void loadAccess();
});

const daemonOrigin = computed(() => daemon.config.value.origin);
/** The framed page's origin: the only one the panel posts to or accepts messages from. */
const frameOrigin = computed(() => (access.value ? previewOrigin(access.value, daemonOrigin.value) : null));
// The preview origin's cookie is `SameSite=Lax`: a page on another site than the daemon (hosted
// PWA at `app.<domain>` driving a loopback daemon) can frame it, but the browser neither stores
// nor sends that cookie there, so every request inside the frame 401s. Explain instead of
// showing a wall of 401s; the user may override (sibling subdomains are same-site but look
// cross-site to us).
const forceFrame = ref(false);
const crossSite = computed(
  () => !forceFrame.value && isCrossSite(window.location.origin, daemonOrigin.value),
);
/** The area the frame sits in: the page is laid out at the device width and scaled to fit it. */
const viewport = ref<HTMLElement | null>(null);
const viewportSize = useElementSize(viewport);
const fit = computed(() =>
  frameFit(store.device, viewportSize.width.value, viewportSize.height.value),
);
const zoomed = computed(() => fit.value.scale < 1);
/** Switching device glides the site card from its old width to the new one; the page inside is
 *  already laid out at the new size, so the card reveals it. Starts from wherever a running glide is. */
const siteCard = ref<HTMLElement | null>(null);
let glide: Animation | undefined;
watch(
  () => store.device,
  async () => {
    const el = siteCard.value;
    if (!el || typeof el.animate !== "function" || window.matchMedia?.("(prefers-reduced-motion: reduce)").matches) return;
    const from = el.offsetWidth;
    glide?.cancel();
    await nextTick();
    const to = el.offsetWidth;
    if (from !== to) glide = el.animate({ width: [`${from}px`, `${to}px`] }, { duration: 300, easing: "cubic-bezier(0.32, 0.72, 0, 1)" });
  },
);
const zoomPercent = computed(() => Math.round(fit.value.scale * 100));

const DEVICES: { id: Device; label: string; icon: string }[] = [
  { id: "desktop", label: "Desktop", icon: "i-hugeicons-computer" },
  { id: "tablet", label: "Tablet", icon: "i-hugeicons-tablet-01" },
  { id: "mobile", label: "Mobile", icon: "i-hugeicons-smart-phone-01" },
];
const CANVAS = { label: "Canvas", icon: "i-hugeicons-artboard" };
const device = computed(() =>
  store.canvas ? CANVAS : (DEVICES.find((d) => d.id === store.device) ?? DEVICES[0]!),
);
/** The single frame's zoom readout; the board has its own. */
const showZoom = computed(() => zoomed.value && !store.canvas);

const deviceItems = computed<DropdownMenuItem[][]>(() => [
  DEVICES.map((d) => ({
    type: "checkbox",
    label: d.label,
    icon: d.icon,
    checked: !store.canvas && store.device === d.id,
    width: DEVICE_WIDTH[d.id] ? `${DEVICE_WIDTH[d.id]}px` : `${DESKTOP_MIN_WIDTH}px+`,
    onUpdateChecked: () => store.setDevice(d.id),
  })),
  [
    {
      type: "checkbox",
      label: CANVAS.label,
      icon: CANVAS.icon,
      checked: store.canvas,
      width: "All",
      testid: "viewport-canvas",
      onUpdateChecked: () => store.setCanvas(true),
    },
  ],
]);

/** Light/dark behave as a radio pair; right-to-left is an independent toggle. */
const appearanceItems = computed<DropdownMenuItem[][]>(() => [
  [
    {
      type: "checkbox",
      label: "Light",
      icon: "i-hugeicons-sun-03",
      testid: "preview-light",
      checked: !store.dark,
      onUpdateChecked: () => store.dark && store.toggleDark(),
    },
    {
      type: "checkbox",
      label: "Dark",
      icon: "i-hugeicons-moon-02",
      testid: "preview-dark",
      checked: store.dark,
      onUpdateChecked: () => !store.dark && store.toggleDark(),
    },
  ],
  [
    {
      type: "checkbox",
      label: "Right-to-left",
      icon: "i-hugeicons-paragraph",
      testid: "preview-rtl",
      checked: store.rtl,
      onUpdateChecked: () => store.toggleRtl(),
    },
  ],
]);

const DOT: Record<DevserverState, string> = {
  starting: "bg-warning animate-pulse",
  ready: "bg-success",
  crashed: "bg-error",
  needsSetup: "bg-muted",
};
const LABEL: Record<DevserverState, string> = {
  starting: "Dev server starting",
  ready: "Dev server ready",
  crashed: "Dev server crashed",
  needsSetup: "Project needs setup",
};

// --- Browser shell ---------------------------------------------------------------------------

const frame = ref<HTMLIFrameElement | null>(null);
const offNavigate = daemon.on("preview.navigate", (e) => {
  if (e.projectId === props.projectId) goTo(framePath(new URL(e.path, "http://frame.invalid").href, "/"));
});
onBeforeUnmount(offNavigate);
/** The agent is driving the page (`orso ctl click|hover|type`): shows the glow. */
const controlling = ref(false);
const offAct = daemon.on("preview.act", (e) => {
  // Only a preview the person can see acts, and only the window that claims the request first.
  if (e.projectId !== props.projectId || !isShown()) return;
  void daemon.api.claimAction(e.projectId, e.requestId).then(
    () => {
      controlling.value = true;
      return actInFrame(e)
        .catch((err: unknown) => ({ error: err instanceof Error ? err.message : String(err) }))
        .then((answer) => daemon.api.answerAction(e.projectId, e.requestId, answer))
        .catch(() => {})
        .finally(() => setTimeout(() => (controlling.value = false), 300));
    },
    () => {},
  );
});
onBeforeUnmount(offAct);
/**
 * On the canvas: the frame the bridge drives (the one you clicked into, else Desktop). Picking,
 * page details and the address bar follow it; appearance goes to every canvas frame.
 */
const canvasTarget = ref<HTMLIFrameElement | null>(null);
const canvasFrames = new Set<HTMLIFrameElement>();
const bridgeFrame = computed(() => (store.canvas ? canvasTarget.value : frame.value));
const history = useFrameHistory();
/** The last path the frame showed, per project, so the preview reopens where the user left it. */
const lastPath = computed(() => store.framePathFor(props.projectId));
/** What the address bar shows: the frame's page, or the restored one until the frame reports in. */
const currentPath = computed(() =>
  history.entries.value.length ? history.current.value : lastPath.value,
);
/** The page's address on the preview origin, as the reader would see it. */
const pageHref = (path: string) =>
  access.value ? previewHref(access.value, daemonOrigin.value, path) : "";
/**
 * The address the app loads the frame with: also carries the origin's first-load token, which
 * the origin trades for its own cookie and drops from the address before the page sees it.
 */
const loadHref = (path: string) =>
  access.value ? previewHref(access.value, daemonOrigin.value, path, true) : "";
/** The page a load address points at, without the first-load token it carries. */
function loadedPath(href: string): string | null {
  if (!href) return null;
  const url = new URL(href);
  url.searchParams.delete("t");
  return framePath(url.href, "/");
}
/** Where the frame starts when (re)mounted: a reload keeps the page the user was on. */
const startHref = ref("");
/** Remounts the frame to retry a navigation the page being left cancelled (see the bridge). */
const retryNonce = ref(0);
const MAX_NAV_RETRIES = 3;
let retries = 0;
const draft = ref<string | null>(null);

watch(
  frameOrigin,
  (_now, before) => {
    // A different origin is a different site: start its history afresh. The first origin to
    // arrive keeps what the reader already did (typed an address while the preview opened).
    if (before) history.reset();
    startHref.value = loadHref(before ? lastPath.value : (history.destination() ?? currentPath.value));
  },
  { immediate: true },
);

watch(
  () => history.entries.value.length && history.current.value,
  (path) => {
    if (path) store.setFramePath(props.projectId, path);
  },
);

watch(
  () => store.reloadNonce,
  () => {
    // The frame's page is only known from what the bridge reported; without it a reload would
    // return the reader to the address it started at.
    // A back/forward step still on its way (the dev server came up, the agent checkpointed)
    // must still land where the reader asked.
    startHref.value = loadHref(history.destination() ?? currentPath.value);
  },
);

watch(
  () => store.navigateNonce,
  () => {
    // A content "open in preview" must win over the frame's back stack. `setFramePath` alone is
    // also how the bridge reports the page the frame is already on, so it must not navigate.
    // Where the frame is: its reported page, else the page it was loaded with.
    const leaving = history.entries.value.length ? history.current.value : loadedPath(startHref.value);
    history.reset();
    history.navigate(lastPath.value, leaving);
    retries = 0;
    startHref.value = loadHref(lastPath.value);
  },
);

// --- Bridge ------------------------------------------------------------------------------------

/** Drive the framed page over `postMessage`, addressed to its origin only. */
function postToFrame(op: string, extra: Record<string, unknown> = {}, to = bridgeFrame.value) {
  const origin = frameOrigin.value;
  if (!origin) return;
  to?.contentWindow?.postMessage({ type: BRIDGE_TYPE, op, ...extra }, origin);
}

/** A canvas frame finished loading: introduce the app; the bridged one gets the full setup. */
function onCanvasLoad(el: HTMLIFrameElement) {
  canvasFrames.add(el);
  if (el === canvasTarget.value) return onLoad();
  postToFrame("hello", {}, el);
  postToFrame("appearance", { rtl: store.rtl, dark: store.dark }, el);
}

/** The canvas moved the bridge to another frame: picking (if on) moves with it. */
watch(canvasTarget, (now, before) => {
  if (before && store.picking) postToFrame("pick:stop", {}, before);
  if (!now) return;
  postToFrame("hello", {}, now);
  syncPicker();
  refreshPageDetails();
});

/**
 * The page the frame is on, from its bridge: it feeds the address bar
 * and the reload target, and it is the only way the back/forward stack learns where the reader went.
 */
function onFramePath(url: string) {
  const path = framePath(url, "/");
  if (!history.visit(path)) {
    // The page the frame was sent away from reported in again: either late, or it reloaded
    // itself and cancelled the navigation (the dev server tells open pages to reload after a
    // save). Load the requested page again; a few tries, so a page that sends the frame
    // straight back can't loop.
    const want = history.awaiting();
    if (want && retries < MAX_NAV_RETRIES) {
      retries++;
      retryNonce.value++;
      startHref.value = loadHref(want);
    }
    return;
  }
  retries = 0;
  store.setFramePath(props.projectId, history.current.value);
  // Re-audit after client-side navigations reported by the bridge.
  refreshPageDetails();
}

// --- The agent using the page through the bridge (iframe preview) -----------------------------

type ActReply = Extract<BridgeMessage, { op: "act:at" | "act:done" }>;
const actWaits = new Map<number, (reply: ActReply | null) => void>();
let actSeq = 0;

/**
 * The whole action's time limit, under the daemon's 9 s wait: an action still running when the
 * daemon gives up would land after the agent was told it failed, and a retry would click twice.
 */
const ACT_BUDGET_MS = 7000;

/** Send an act op to the page and wait for its reply (null: no answer within `ms`). */
function askFrame(op: "act:find" | "act:do", extra: Record<string, unknown>, ms: number): Promise<ActReply | null> {
  const id = ++actSeq;
  return new Promise((resolve) => {
    const timer = setTimeout(() => {
      actWaits.delete(id);
      resolve(null);
    }, Math.max(ms, 0));
    actWaits.set(id, (reply) => {
      clearTimeout(timer);
      actWaits.delete(id);
      resolve(reply);
    });
    postToFrame(op, { id, ...extra });
  });
}

/**
 * The agent's pointer over the frame: where it is (frame viewport px), how long its glide takes,
 * its caption, and whether it is pressing. Drawn by the app over the iframe, never in the page.
 */
const agentPointer = ref<{ x: number; y: number; glide: number; caption: string; pressing: boolean; shown: boolean } | null>(null);
let pointerFade: ReturnType<typeof setTimeout> | undefined;
const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

/** `orso ctl click|hover|type` on the iframe preview: find, glide there, then act. */
async function actInFrame(e: PreviewActEvent): Promise<{ action: string; element: string } | { error: string }> {
  if (!frameOrigin.value || !frame.value || state.value !== "ready") return { error: "The preview isn't showing a page right now." };
  const deadline = Date.now() + ACT_BUDGET_MS;
  const still = matchMedia("(prefers-reduced-motion: reduce)").matches;
  const findId = actSeq + 1;
  const found = await askFrame("act:find", { action: e.action, selector: e.selector, smooth: !still }, deadline - Date.now());
  if (!found) return { error: "The page didn't answer: it may still be loading, or orso's preview script isn't in it." };
  if ("error" in found && found.error) return { error: found.error };
  if (!("x" in found)) return { error: "The page didn't answer." };
  clearTimeout(pointerFade);
  const from = agentPointer.value ?? { x: frame.value.clientWidth / 2, y: frame.value.clientHeight / 2 };
  const dist = Math.hypot(found.x - from.x, found.y - from.y);
  // Too little time left to glide and act: say so rather than click after the daemon gave up.
  const glide = still ? 0 : Math.round(Math.min(Math.max(dist / 1.2, 250), 650));
  if (deadline - Date.now() < glide + 1500) return { error: "The page took too long to answer, so nothing was done." };
  const verb = e.action === "click" ? "Clicking" : e.action === "hover" ? "Pointing at" : "Typing into";
  agentPointer.value = { x: from.x, y: from.y, glide: 0, caption: `${verb} ${found.name}`, pressing: false, shown: true };
  await nextTick();
  agentPointer.value = { ...agentPointer.value, x: found.x, y: found.y, glide };
  // Hover follows the pointer along its eased path.
  const steps = glide ? 10 : 1;
  for (let i = 1; i <= steps; i++) {
    const t = i / steps;
    const k = t < 0.5 ? 2 * t * t : 1 - (-2 * t + 2) ** 2 / 2;
    setTimeout(() => postToFrame("act:move", { x: from.x + (found.x - from.x) * k, y: from.y + (found.y - from.y) * k }), glide * t);
  }
  await sleep(glide + 80);
  if (e.action !== "hover") {
    agentPointer.value = { ...agentPointer.value, pressing: true };
    setTimeout(() => agentPointer.value && (agentPointer.value = { ...agentPointer.value, pressing: false }), 180);
  }
  // `find` ties this step to its act:find, so a late act:do can't act on a newer action's element.
  const done = await askFrame("act:do", { action: e.action, find: findId, x: found.x, y: found.y, text: e.text, smooth: !still }, deadline - Date.now());
  pointerFade = setTimeout(() => agentPointer.value && (agentPointer.value = { ...agentPointer.value, shown: false }), 1500);
  if (!done) return { error: "The page didn't answer: it may have navigated away mid-action." };
  if ("error" in done && done.error) return { error: done.error };
  return { action: e.action, element: found.element };
}

function onFrameMessage(e: MessageEvent) {
  // Only the framed page, and only while it is on the preview origin.
  if (!e.source || e.source !== bridgeFrame.value?.contentWindow) return;
  if (!frameOrigin.value || e.origin !== frameOrigin.value) return;
  if (!isBridgeMessage(e.data)) return;
  switch (e.data.op) {
    case "ready":
      return;
    case "path":
      return onFramePath(e.data.url);
    case "act:at":
    case "act:done":
      actWaits.get(e.data.id)?.(e.data);
      return;
    case "snapshot":
      applyAudit(auditHtml(e.data.html, framePath(e.data.url, "/"), e.data.url));
      return;
    case "cancel":
      store.setPicking(false);
      return;
    case "shortcut":
      // Only this shortcut is taken from the page, so a site can't drive the rest of the app.
      if (matchesEvent(bindingFor("selectElement"), e.data as unknown as KeyboardEvent, isMacPlatform())) togglePicking();
      return;
    case "fix":
      store.fixCheck(e.data.text);
      return;
    case "error":
      onPageError(e.data.error);
      return;
    case "error-cleared":
      if (pageError.value?.kind === "build") pageError.value = null;
      return;
    case "pick":
      // A comment-mode click belongs to the canvas, not to the chat's input.
      if (e.data.point) return;
      pickElement(e.data.element, e.data.shot);
      return;
    case "pick-shot": {
      const mention = shotsComing.get(e.data.id);
      shotsComing.delete(e.data.id);
      if (mention) void attachScreenshot(mention, e.data.screenshot);
      return;
    }
  }
}

useEventListener(window, "message", onFrameMessage);

/** Esc leaves picking wherever the focus is; the page handles its own copy inside the frame. */
function onKeydown(e: KeyboardEvent) {
  if (e.key === "Escape" && store.picking) store.setPicking(false);
  if (e.key === "Escape") pinMenu.close();
}

useEventListener(window, "keydown", onKeydown);

// --- Comments ----------------------------------------------------------------------------------

/** The panel stays mounted, hidden and inert, behind another tab. */
const panelRoot = ref<HTMLElement | null>(null);
const isShown = () => !!panelRoot.value && !panelRoot.value.closest("[inert]");

/** `C`, `V` and `Esc` drive the comment tool on the canvas, unless the designer is typing. */
function onCommentKey(e: KeyboardEvent) {
  if (!store.canvas || state.value !== "ready" || !isShown()) return;
  comments.handleKey({
    key: e.key,
    editable: isEditableTarget(e.target) || isEditableTarget(document.activeElement),
    ctrlKey: e.ctrlKey,
    metaKey: e.metaKey,
    altKey: e.altKey,
  });
}
useEventListener(window, "keydown", onCommentKey);

/** A key pressed inside a frame (the bridge forwards it): ignored while the app's own focus is in a field. */
function onFrameKey(input: KeyInput) {
  if (state.value !== "ready" || !isShown()) return;
  if (input.key === "Escape" && !input.editable) pinMenu.close();
  comments.handleKey({ ...input, editable: input.editable || isEditableTarget(document.activeElement) });
}

/** The select-element shortcut: same as the toolbar button, while the preview is on screen. */
function togglePicking() {
  if (state.value !== "ready" || crossSite.value || !isShown()) return;
  store.setPicking(!store.picking);
}
useActionHandler("selectElement", togglePicking);

function toggleComment() {
  store.setPicking(false);
  comments.setCommenting(!comments.commenting);
}

function onSpot(spot: CommentSpot, screenshot?: string) {
  comments.open(spot, screenshot);
}

// --- Pins --------------------------------------------------------------------------------------

// The project's saved pins, so they are back after the app restarts or reloads.
watch(
  () => props.projectId,
  (id) => void pinMenu.loadPins(id),
  { immediate: true },
);

/** The open pin menu as the canvas draws it; none for another project's pin. */
const pinMenuView = computed<PinMenuView | null>(() => {
  const sel = pinMenu.selected;
  const pin = pinMenu.pin;
  if (!sel || !pin || sel.projectId !== props.projectId) return null;
  return {
    number: sel.number,
    device: sel.device,
    cx: sel.cx,
    cy: sel.cy,
    note: pin.note,
    orphaned: pinMenu.orphaned,
    error: pinMenu.error,
    deleting: pinMenu.deleting,
    resolved: pin.resolved,
    resolving: pinMenu.resolving,
  };
});

/** A pin was clicked in a frame: show its chat and its menu. */
function onPin(_device: unknown, number: number, at: { cx: number; cy: number }) {
  void pinMenu.openPin(props.projectId, number, at);
}

/** A press anywhere in the app but the pin menu closes it. */
useEventListener(
  window,
  "pointerdown",
  (e: PointerEvent) => {
    if (!pinMenu.selected) return;
    if ((e.target as Element | null)?.closest?.("[data-pin-menu]")) return;
    pinMenu.close();
  },
  { capture: true },
);
watch(
  () => [store.canvas, props.projectId] as const,
  () => pinMenu.close(),
);

/** A press anywhere in the app but the composer closes an empty composer ("click away"). */
useEventListener(
  window,
  "pointerdown",
  (e: PointerEvent) => {
    if (!comments.composer) return;
    if ((e.target as Element | null)?.closest?.("[data-comment-composer]")) return;
    comments.dismiss();
  },
  { capture: true },
);

// The tool lives on the canvas, and shares the page with the element picker: one at a time.
watch(
  () => [store.canvas, state.value, props.projectId] as const,
  ([canvas, now]) => {
    if (!canvas || now !== "ready") comments.setCommenting(false);
  },
);
watch(
  () => props.projectId,
  () => comments.setCommenting(false),
);
watch(
  () => store.picking,
  (on) => {
    if (on) comments.setCommenting(false);
  },
);
watch(
  () => comments.commenting,
  (on) => {
    if (on) store.setPicking(false);
  },
);

/** orso started a page load in the frame (new address, reload, navigate or retry) that hasn't finished. */
const frameLoading = ref(true);
watch(
  () => [props.projectId, startHref.value, store.reloadNonce, store.navigateNonce, retryNonce.value],
  () => (frameLoading.value = true),
);

function onLoad() {
  frameLoading.value = false;
  // The previous document's error went with it.
  pageError.value = null;
  // Introduce the app, so the bridge answers this origin from now on (and replays the page's
  // address and any error it saw before it knew where to send them).
  postToFrame("hello");
  syncPicker();
  syncAppearance();
  refreshPageDetails();
}

// --- Page details (SEO snapshot + findings) ----------------------------------------------------

const detailsOpen = ref(false);
/** The details island's width; with the chat's, it is what the page and canvas keep clear of. */
const detailsCard = ref<InstanceType<typeof PageDetailsSidebar> | null>(null);
const detailsWidth = useElementSize(() => detailsCard.value?.$el as HTMLElement | undefined, undefined, { box: "border-box" }).width;
const pageMeta = ref<PageMeta | null>(null);
const pageFindings = ref<Finding[]>([]);
const pageResources = ref<ResourceSummary | null>(null);
const errorCount = computed(
  () => pageFindings.value.filter((f) => f.severity === "error").length,
);
const warningCount = computed(
  () => pageFindings.value.filter((f) => f.severity === "warning").length,
);

function applyAudit(audit: PageAudit) {
  pageMeta.value = audit.meta;
  pageFindings.value = audit.findings;
  pageResources.value = audit.resources;
}

/** Ask the bridge for the page's HTML; the audit runs here when it arrives. */
function refreshPageDetails() {
  postToFrame("snapshot");
}

function togglePageDetails() {
  detailsOpen.value = !detailsOpen.value;
  if (detailsOpen.value) refreshPageDetails();
}

// --- Page errors -------------------------------------------------------------------------------

/** The error to offer a fix for: an error overlay wins over uncaught errors. */
const pageError = ref<PageError | null>(null);

function onPageError(error: PageError) {
  if (error.kind === "build" || pageError.value?.kind !== "build") pageError.value = error;
}

function fixPageError() {
  if (!pageError.value) return;
  store.fixPageError(pageError.value, currentPath.value);
  pageError.value = null;
}

// --- RTL / dark mode -----------------------------------------------------------------------------

function syncAppearance() {
  const extra = { rtl: store.rtl, dark: store.dark };
  if (!store.canvas) return postToFrame("appearance", extra);
  for (const el of canvasFrames) {
    if (el.isConnected) postToFrame("appearance", extra, el);
    else canvasFrames.delete(el);
  }
}

watch(() => [store.rtl, store.dark], () => syncAppearance());

// --- Element picker ----------------------------------------------------------------------------

/** Ask the page to start or stop picking to match `store.picking`; the page owns the overlay. */
function syncPicker() {
  // The comment tool keeps every frame in its own picker mode; a stop here would end it.
  if (!store.picking && comments.commenting) return;
  if (store.picking && state.value !== "ready") {
    store.setPicking(false);
    return;
  }
  postToFrame(store.picking ? "pick:start" : "pick:stop");
}

/** Picks whose screenshot the page is still taking, by the `shot` number it gave them. */
const shotsComing = new Map<number, PickedElement>();

/**
 * Mention a picked element at once. Its screenshot (a PNG data URL, sent with the pick by an
 * older bridge or after it as `pick-shot`) is saved by the daemon later, and the badge then
 * names the saved file for the agent.
 */
function pickElement(picked: PickedElement, shot?: number) {
  const { screenshot, ...rest } = picked;
  const mention: PickedElement = rest;
  if (mention.file) mention.file = relativeFile(mention.file, props.projectId);
  store.setPicking(false);
  store.pick(mention);
  if (screenshot) void attachScreenshot(mention, screenshot);
  else if (shot !== undefined) shotsComing.set(shot, mention);
}

async function attachScreenshot(mention: PickedElement, dataUrl: string) {
  const blob = dataUrlToBlob(dataUrl);
  if (!blob) return;
  try {
    store.attachPickScreenshot(mention, await daemon.api.attachChatFile(props.projectId, blob));
  } catch (e) {
    // The mention is still useful without the picture.
    console.warn("element screenshot failed", e);
  }
}

watch(() => store.picking, syncPicker);
// A remount (reload, project switch) replaces the document; `onLoad` asks the new one.
watch(() => [props.projectId, store.reloadNonce, store.navigateNonce, state.value], () => {
  if (state.value !== "ready") store.setPicking(false);
});
onBeforeUnmount(() => {
  store.setPicking(false);
});

/**
 * Step the frame back/forward. The frame's own history is hidden from the app (and shared with
 * the app's session history), so the app navigates it to the path it recorded instead.
 */
function step(direction: "back" | "forward") {
  const path = history.target(direction === "back" ? -1 : 1);
  if (!path) return;
  if (direction === "back") history.back(); else history.forward();
  startHref.value = loadHref(path);
}

function goBack() { step("back"); }
function goForward() { step("forward"); }

function navigate() {
  if (draft.value === null) return;
  // Resolved on its own, so typing works before the preview origin is known.
  const path = framePath(new URL(frameHref(draft.value, "/"), "http://frame.invalid").href, "/");
  draft.value = null;
  goTo(path);
}

/** Open `path` in the frame, as typing it in the address bar does (the agent's navigate too). */
function goTo(path: string) {
  // The page the frame is showing or still loading: its report may arrive after this one.
  const leaving = currentPath.value;
  // The frame hides its path: remember the one we asked for, so a reload, a pick session and
  // the back button know it even before (or without) the page's bridge reporting in. Its later
  // report of the same path is not a new entry.
  store.setFramePath(props.projectId, path);
  history.navigate(path, leaving);
  retries = 0;
  startHref.value = loadHref(path);
}

/**
 * The page on its preview origin, with the first-load token: a browser tab (or the default
 * browser the desktop shell hands loopback links to) has no cookie for that origin yet.
 */
function openExternal() {
  const href = loadHref(currentPath.value);
  if (href) window.open(href, "_blank", "noopener");
}

// New page: the agent interviews the person (purpose, address, sections) and builds it.
function newPage() {
  useAgentOutboxStore().send({ kind: "text", text: newPagePrompt(currentPath.value), submit: true, newChat: true });
}

</script>

<template>
  <div ref="panelRoot" class="flex h-full min-h-0 flex-col" data-testid="preview-panel">
    <div data-testid="preview-shell" :class="shellClass" :style="{ '--details-w': `${detailsOpen ? detailsWidth + 8 : 0}px` }">
      <div class="bg-island/90 backdrop-blur-xl border border-default rounded-full shadow-pill absolute bottom-2 left-[calc((100%-calc(var(--shell-chat,0px)+var(--details-w,0px)))/2)] z-20 flex w-[min(48rem,calc(100%-calc(var(--shell-chat,0px)+var(--details-w,0px))-1rem))] -translate-x-1/2 items-center gap-0.5 p-1" data-pill data-testid="preview-toolbar">
        <UTooltip text="Back">
          <UButton
            color="neutral"
            variant="ghost"
            size="sm"
            icon="i-hugeicons-arrow-left-01"
            aria-label="Back"
            :disabled="!history.canGoBack.value"
            @click="goBack"
          />
        </UTooltip>
        <UTooltip text="Forward">
          <UButton
            color="neutral"
            variant="ghost"
            size="sm"
            icon="i-hugeicons-arrow-right-01"
            aria-label="Forward"
            :disabled="!history.canGoForward.value"
            @click="goForward"
          />
        </UTooltip>
        <UTooltip text="Reload">
          <UButton
            color="neutral"
            variant="ghost"
            size="sm"
            icon="i-hugeicons-reload"
            aria-label="Reload preview"
            @click="store.reload()"
          />
        </UTooltip>

        <form class="mx-1 flex min-w-0 flex-1" @submit.prevent="navigate">
          <UInput
            :model-value="draft ?? currentPath"
            size="sm"
            variant="soft"
            class="min-w-0 flex-1"
            :ui="{ base: 'rounded-full bg-elevated' }"
            aria-label="Preview address"
            spellcheck="false"
            autocomplete="off"
            data-testid="preview-address"
            @update:model-value="draft = String($event)"
            @focus="($event.target as HTMLInputElement).select()"
            @blur="draft = null"
            @keydown.esc="draft = null; ($event.target as HTMLInputElement).blur()"
          >
            <template #leading>
              <UTooltip :text="LABEL[state]">
                <span
                  class="size-1.5 shrink-0 rounded-full"
                  :class="DOT[state]"
                  :data-state="state"
                  role="status"
                  :aria-label="LABEL[state]"
                  data-testid="status-dot"
                />
              </UTooltip>
            </template>
          </UInput>
        </form>

        <CleanupChangeButton :project-id="projectId" />

        <UDropdownMenu :items="deviceItems" :content="{ align: 'end', side: 'top' }">
          <UButton
            color="neutral"
            variant="ghost"
            size="sm"
            :icon="device.icon"
            :square="!showZoom"
            :aria-label="`Viewport: ${device.label}${showZoom ? `, ${zoomPercent}%` : ''}`"
            data-testid="viewport-size"
          >
            <span v-if="showZoom" class="text-muted text-xs tabular-nums">{{ zoomPercent }}%</span>
          </UButton>
          <template #item-trailing="{ item }">
            <span class="text-muted pl-3 text-xs">{{ item.width }}</span>
          </template>
          <template #item-label="{ item }">
            <span :data-testid="item.testid">{{ item.label }}</span>
          </template>
        </UDropdownMenu>
        <UDropdownMenu :items="appearanceItems" :content="{ align: 'end', side: 'top' }">
          <UButton
            color="neutral"
            :variant="store.rtl || store.dark ? 'soft' : 'ghost'"
            size="sm"
            :icon="store.dark ? 'i-hugeicons-moon-02' : 'i-hugeicons-sun-03'"
            aria-label="Appearance"
            data-testid="preview-appearance"
          />
          <template #item-label="{ item }">
            <span :data-testid="item.testid">{{ item.label }}</span>
          </template>
        </UDropdownMenu>
        <UTooltip
          :text="store.picking ? 'Cancel selection (Esc)' : 'Select an element to mention in the chat'"
          :kbds="store.picking ? undefined : bindingKbds('selectElement')"
        >
          <UButton
            color="neutral"
            :variant="store.picking ? 'soft' : 'ghost'"
            size="sm"
            icon="i-hugeicons-cursor-pointer-01"
            aria-label="Select an element"
            :aria-pressed="store.picking"
            :disabled="state !== 'ready' || crossSite"
            data-testid="element-picker"
            @click="store.setPicking(!store.picking)"
          />
        </UTooltip>
        <UTooltip text="Page details">
          <UChip
            :show="errorCount + warningCount > 0"
            :color="errorCount > 0 ? 'error' : 'warning'"
            size="3xl"
            inset
            :ui="{ base: 'px-0.5 tabular-nums' }"
          >
            <UButton
              color="neutral"
              :variant="detailsOpen ? 'soft' : 'ghost'"
              size="sm"
              icon="i-hugeicons-file-search"
              aria-label="Page details"
              :aria-pressed="detailsOpen"
              :disabled="state !== 'ready' || crossSite"
              data-testid="page-details-toggle"
              @click="togglePageDetails"
            />
            <template #content>
              <span data-testid="page-details-badge">{{ errorCount + warningCount }}</span>
            </template>
          </UChip>
        </UTooltip>
        <UTooltip text="Open in new tab">
          <UButton
            color="neutral"
            variant="ghost"
            size="sm"
            icon="i-hugeicons-link-square-02"
            aria-label="Open in new tab"
            @click="openExternal"
          />
        </UTooltip>
        <UTooltip text="New page">
          <UButton
            color="primary"
            variant="solid"
            size="sm"
            square
            icon="i-hugeicons-plus-sign"
            aria-label="New page"
            data-testid="preview-new-page"
            @click="newPage"
          />
        </UTooltip>
      </div>

      <!-- The page (or canvas) fills the whole preview; the details island and its handle float over it. -->
      <div class="absolute inset-0 flex min-h-0 flex-col" data-testid="preview-stage">
          <div class="relative flex h-full min-h-0 min-w-0 flex-col">
            <!-- The canvas fills the whole outlet and the islands float on it; a single page sits in a padded card. -->
            <div
              ref="viewport"
              class="flex min-h-0 flex-1 justify-center overflow-clip"
              :class="store.canvas ? undefined : 'ps-3 pe-[max(0.675rem,calc(var(--shell-chat,0px)+var(--details-w,0px)))] pt-[calc(var(--shell-top,0px)+0.25rem)] pb-13'"
            >
              <UEmpty
                v-if="state === 'crashed'"
                variant="naked"
                icon="i-hugeicons-server-stack-03"
                :title="`The dev server crashed${store.message[projectId] ? `: ${store.message[projectId]}` : '.'}`"
                :description="store.error ?? undefined"
                :ui="{ description: 'text-error' }"
                role="alert"
              >
                <template #actions>
                  <UButton
                    :loading="store.restarting"
                    :label="store.restarting ? 'Restarting…' : 'Restart dev server'"
                    @click="store.restart(projectId)"
                  />
                  <UButton
                    color="neutral"
                    variant="outline"
                    icon="i-hugeicons-sparkles"
                    label="Fix this with your assistant"
                    data-testid="fix-crash"
                    @click="store.fixCrash(projectId)"
                  />
                </template>
              </UEmpty>
              <UEmpty
                v-else-if="state === 'starting'"
                variant="naked"
                title="Starting dev server…"
                data-testid="preview-starting"
              >
                <template #leading>
                  <UIcon
                    name="i-hugeicons-loading-03"
                    class="text-muted size-5 animate-spin"
                    role="status"
                    aria-label="Loading"
                  />
                </template>
              </UEmpty>
              <UEmpty
                v-else-if="crossSite"
                variant="naked"
                icon="i-hugeicons-shield-alert"
                title="Live preview isn't available from this page"
                :description="`The daemon at ${daemonOrigin} is on a different site than this app, so the browser won't keep the preview's sign-in cookie in this frame. Open the daemon link directly (the one printed at startup) to use the live preview.`"
                class="max-w-md"
                role="note"
                data-testid="preview-cross-site"
              >
                <template #actions>
                  <UButton color="neutral" variant="outline" size="sm" label="Try anyway" @click="forceFrame = true" />
                </template>
              </UEmpty>
              <UEmpty
                v-else-if="!startHref"
                variant="naked"
                :icon="accessError ? 'i-hugeicons-alert-02' : undefined"
                :title="accessError ? 'The preview could not be opened.' : 'Opening the preview…'"
                :description="accessError ?? undefined"
                :ui="{ description: 'text-error' }"
                data-testid="preview-opening"
              >
                <template v-if="accessError" #actions>
                  <UButton color="neutral" variant="outline" size="sm" label="Try again" @click="loadAccess()" />
                </template>
              </UEmpty>
              <PreviewCanvas
                v-else-if="store.canvas"
                style="--canvas-bottom: 48px"
                :href="startHref"
                :dark="store.dark"
                :reload-key="`${projectId}:${store.reloadNonce}:${store.navigateNonce}`"
                :picking="store.picking"
                :origin="frameOrigin"
                :commenting="comments.commenting"
                :pins="comments.pins[projectId] ?? NO_PINS"
                :composer="comments.composer"
                :submitting="comments.submitting"
                :comment-error="comments.error"
                :menu="pinMenuView"
                :show-resolved="pinMenu.showResolved"
                :comment-reason="comments.disabledReason"
                @reasons="comments.setFrameReasons($event)"
                @toggle-comment="toggleComment"
                @pin="onPin"
                @delete-pin="pinMenu.deletePin()"
                @resolve-pin="pinMenu.resolvePin()"
                @reopen-pin="pinMenu.reopenPin()"
                @toggle-resolved="pinMenu.setShowResolved(!pinMenu.showResolved)"
                @close-pin="pinMenu.close()"
                @spot="onSpot"
                @key="onFrameKey"
                @text="comments.setText($event)"
                @submit="comments.submit(projectId)"
                @dismiss="comments.dismiss()"
                @discard="comments.discard()"
                @open="store.setDevice($event)"
                @target="canvasTarget = $event"
                @load="onCanvasLoad"
              />
              <!-- Sized to the scaled frame, so the panel centres and clips what is actually shown.
                   `overflow-clip` (here and on the viewport), not hidden/auto: a focus or
                   scrollIntoView inside the framed page also scrolls the parent's scroll
                   containers, and WebKit then shifts the scaled frame off to one side. -->
              <div
                v-else
                ref="siteCard"
                class="relative h-full shrink-0 overflow-clip rounded-xl shadow-pill border border-accented"
                data-testid="preview-canvas"
                :style="zoomed ? { width: `${fit.width! * fit.scale}px` } : { width: fit.width ? `${fit.width}px` : '100%' }"
              >
                <!-- The frame backdrop stands in for the framed site's own page background in the
                     chosen preview scheme, not the app theme, so it keeps fixed colours on purpose. -->
                <iframe
                  ref="frame"
                  :key="`${projectId}:${store.reloadNonce}:${store.navigateNonce}:${retryNonce}`"
                  :src="startHref"
                  title="Site preview"
                  class="h-full origin-top-left border-0"
                  :class="store.dark ? 'bg-neutral-950' : 'bg-white'"
                  :style="{
                    width: fit.width ? `${fit.width}px` : '100%',
                    ...(zoomed ? { height: `${fit.height}px`, transform: `scale(${fit.scale})` } : {}),
                    // An iframe's `color-scheme` sets `prefers-color-scheme` inside the framed page.
                    colorScheme: store.dark ? 'dark' : 'light',
                  }"
                  data-testid="preview-frame"
                  @load="onLoad"
                />
                <!-- Painted in the frame's own backdrop so the page doesn't flash; the spinner waits a beat, so fast loads show nothing. -->
                <Transition leave-active-class="transition-opacity duration-150" leave-to-class="opacity-0">
                  <div
                    v-if="frameLoading"
                    class="pointer-events-none absolute inset-0 flex items-center justify-center"
                    :class="store.dark ? 'bg-neutral-950 text-neutral-400' : 'bg-white text-neutral-500'"
                    data-testid="preview-frame-loading"
                  >
                    <div class="preview-loading-hint flex items-center gap-2 text-sm" role="status">
                      <UIcon name="i-hugeicons-loading-03" class="size-4 animate-spin" aria-hidden="true" />
                      <span>Loading page…</span>
                    </div>
                  </div>
                </Transition>
                <!-- The agent is driving the page: a glow inside the frame's edge. -->
                <div
                  v-if="controlling"
                  class="preview-agent-glow pointer-events-none absolute inset-0"
                  data-testid="preview-agent-glow"
                  aria-hidden="true"
                />
                <span class="sr-only" role="status">{{ controlling ? "The assistant is using the preview" : "" }}</span>
                <!-- The agent's pointer over the preview. -->
                <div
                  v-if="agentPointer"
                  class="preview-agent-pointer pointer-events-none absolute top-0 left-0"
                  :class="{ 'opacity-0': !agentPointer.shown }"
                  :style="{
                    transform: `translate(${agentPointer.x * (zoomed ? fit.scale : 1)}px, ${agentPointer.y * (zoomed ? fit.scale : 1)}px)`,
                    transitionDuration: `${agentPointer.glide}ms, 300ms`,
                  }"
                  data-testid="preview-agent-pointer"
                  aria-hidden="true"
                >
                  <svg width="15" height="21" viewBox="-1 -1 15 21" class="block transition-transform duration-100" :class="{ 'scale-[0.82]': agentPointer.pressing }" style="transform-origin: 0 0">
                    <path d="M0 0 L0 17 L4.5 12.5 L7.5 19 L10 18 L7 11.5 L13 11.5 Z" fill="black" stroke="white" stroke-width="1.5" stroke-linejoin="round" />
                  </svg>
                  <span class="absolute top-5 left-4 rounded-md bg-neutral-900/90 px-2 py-1 text-xs font-medium whitespace-nowrap text-white">{{ agentPointer.caption }}</span>
                </div>
              </div>
            </div>

            <UAlert
              v-if="pageError && state === 'ready'"
              color="error"
              variant="outline"
              orientation="horizontal"
              icon="i-hugeicons-alert-02"
              :title="pageError.kind === 'build' ? 'This page failed to build' : 'This page threw an error'"
              :description="pageError.message"
              class="bg-default absolute start-3 end-[max(0.675rem,calc(var(--shell-chat,0px)+var(--details-w,0px)))] bottom-14 z-20 w-auto rounded-xl shadow-pill"
              :ui="{ description: 'text-muted line-clamp-2 font-mono text-xs break-words' }"
              role="alert"
              data-testid="page-error"
            >
              <template #actions>
                <UButton
                  size="sm"
                  icon="i-hugeicons-sparkles"
                  label="Fix this with your assistant"
                  data-testid="fix-page-error"
                  @click="fixPageError"
                />
                <UButton
                  color="neutral"
                  variant="ghost"
                  size="sm"
                  icon="i-hugeicons-cancel-01"
                  aria-label="Dismiss error"
                  @click="pageError = null"
                />
              </template>
            </UAlert>
          </div>
      </div>
      <!-- An island beside the chat's, under the floating top bar: 18–24rem, growing with the window. -->
      <div
        v-if="detailsOpen"
        class="pointer-events-none absolute inset-0 z-10 flex justify-end pt-(--shell-top) pb-3 pe-[max(0.675rem,var(--shell-chat,0px))]"
      >
        <PageDetailsSidebar
          ref="detailsCard"
          class="pointer-events-auto w-[clamp(18rem,25vw,24rem)] bg-island/90 border-default shadow-pill overflow-hidden rounded-xl border backdrop-blur-xl"
          :meta="pageMeta"
          :findings="pageFindings"
          :resources="pageResources"
          :path="currentPath"
          :page-url="pageHref(currentPath)"
          @close="detailsOpen = false"
          @refresh="refreshPageDetails"
          @fix="store.fixCheck($event)"
        />
      </div>
    </div>
  </div>
</template>

<style scoped>
/* The agent is driving the preview: a blue inner glow that breathes. */
.preview-agent-glow {
  /* Tailwind blue-500, written out: an unused theme variable isn't emitted. */
  --agent-glow: oklch(62.3% 0.214 259.815);
  box-shadow:
    inset 0 0 0 2px color-mix(in oklab, var(--agent-glow) 85%, transparent),
    inset 0 0 18px 2px color-mix(in oklab, var(--agent-glow) 55%, transparent);
  animation: preview-agent-glow 1.6s ease-in-out infinite alternate;
}
@keyframes preview-agent-glow {
  from { opacity: 0.6; }
  to { opacity: 1; }
}
.preview-agent-pointer {
  transition-property: transform, opacity;
  transition-timing-function: cubic-bezier(0.45, 0, 0.55, 1), ease;
  filter: drop-shadow(0 1px 2px rgb(0 0 0 / 0.35));
}
.preview-loading-hint {
  animation: preview-loading-hint 0.2s ease-out 0.25s both;
}
@keyframes preview-loading-hint {
  from { opacity: 0; }
}
@media (prefers-reduced-motion: reduce) {
  .preview-agent-glow { animation: none; }
}
</style>

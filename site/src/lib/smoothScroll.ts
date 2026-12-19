/**
 * Landing-page in-page links. The header and footer point at `/#section`, which the view
 * transitions router treats as a navigation and cuts the CSS smooth scroll short. This
 * intercepts those clicks and eases to the section. Smooth discrete wheel steps separately.
 */

const HOME = "data-home";

let frame = 0;
let stop: (() => void) | undefined;

function reducedMotion() {
  return matchMedia("(prefers-reduced-motion: reduce)").matches;
}

function durationMs() {
  const raw = getComputedStyle(document.documentElement).getPropertyValue("--transition-duration-slow").trim();
  const value = Number.parseFloat(raw);
  return raw.endsWith("ms") ? value : value * 1000;
}

/** Sample `--ease-settle`: cubic-bezier(0.16, 1, 0.3, 1). */
function settle(t: number) {
  if (t <= 0) return 0;
  if (t >= 1) return 1;
  const cx = 3 * 0.16;
  const bx = 3 * (0.3 - 0.16) - cx;
  const ax = 1 - cx - bx;
  const cy = 3 * 1;
  const by = 3 * (1 - 1) - cy;
  const ay = 1 - cy - by;
  const sampleX = (u: number) => ((ax * u + bx) * u + cx) * u;
  const sampleY = (u: number) => ((ay * u + by) * u + cy) * u;
  const sampleDX = (u: number) => (3 * ax * u + 2 * bx) * u + cx;
  let u = t;
  for (let i = 0; i < 6; i++) {
    const x = sampleX(u) - t;
    const d = sampleDX(u);
    if (Math.abs(x) < 1e-5 || Math.abs(d) < 1e-5) break;
    u -= x / d;
  }
  return sampleY(u);
}

function headerOffset() {
  return Number.parseFloat(getComputedStyle(document.documentElement).scrollPaddingTop) || 0;
}

function destination(id: string) {
  const target = document.getElementById(id);
  if (!target) return undefined;
  const top = target.getBoundingClientRect().top + window.scrollY - headerOffset();
  const max = Math.max(0, document.documentElement.scrollHeight - window.innerHeight);
  return { target, top: Math.min(max, Math.max(0, top)) };
}

function samePageHash(link: HTMLAnchorElement) {
  if (link.target && link.target !== "_self") return undefined;
  if (link.origin !== location.origin) return undefined;
  if (link.pathname !== location.pathname) return undefined;
  const id = decodeURIComponent(link.hash.slice(1));
  return id || undefined;
}

function cancelScroll() {
  if (frame) cancelAnimationFrame(frame);
  frame = 0;
  stop?.();
  stop = undefined;
}

function scrollToY(top: number, duration = durationMs() || 700) {
  cancelScroll();
  const from = window.scrollY;
  const delta = top - from;
  if (reducedMotion() || Math.abs(delta) < 1) {
    window.scrollTo({ top, behavior: "instant" });
    return;
  }
  const started = performance.now();
  const onInterrupt = () => cancelScroll();
  window.addEventListener("touchstart", onInterrupt, { passive: true });
  window.addEventListener("keydown", onInterrupt);
  window.addEventListener("pointerdown", onInterrupt);
  stop = () => {
    wheelTarget = undefined;
    window.removeEventListener("keydown", onInterrupt);
    window.removeEventListener("pointerdown", onInterrupt);
    window.removeEventListener("touchstart", onInterrupt);
  };
  const tick = (now: number) => {
    const t = Math.min(1, (now - started) / duration);
    window.scrollTo({ top: from + delta * settle(t), behavior: "instant" });
    if (t < 1) frame = requestAnimationFrame(tick);
    else cancelScroll();
  };
  frame = requestAnimationFrame(tick);
}

let wheelTarget: number | undefined;
function onWheel(event: WheelEvent) {
  const { deltaMode, deltaX, deltaY } = event;
  // Browsers report most trackpad gestures as small or fractional pixel deltas.
  const discrete = deltaMode === WheelEvent.DOM_DELTA_LINE ||
    (deltaMode === WheelEvent.DOM_DELTA_PIXEL && Math.abs(deltaY) >= 100 && deltaY % 100 === 0);
  const target = event.target;
  if (!discrete || !deltaY || deltaX || event.ctrlKey || event.shiftKey || event.metaKey ||
      event.defaultPrevented || !event.cancelable || reducedMotion() ||
      !(target instanceof Element) || !target.closest("main, header, footer") ||
      document.querySelector('[role="dialog"][data-state="open"]')) {
    cancelScroll();
    return;
  }
  for (let el: Element | null = target; el && el !== document.body; el = el.parentElement) {
    if (el.scrollHeight > el.clientHeight && /auto|scroll/.test(getComputedStyle(el).overflowY)) {
      cancelScroll();
      return;
    }
  }
  const delta = deltaMode === WheelEvent.DOM_DELTA_LINE ? deltaY * 40 : deltaY;
  const max = document.documentElement.scrollHeight - window.innerHeight;
  const base = wheelTarget !== undefined && (wheelTarget - window.scrollY) * delta > 0 ? wheelTarget : window.scrollY;
  const top = Math.max(0, Math.min(max, base + delta));
  event.preventDefault();
  scrollToY(top, 240);
  if (frame) wheelTarget = top;
}

function onClick(event: MouseEvent) {
  if (event.defaultPrevented || event.button !== 0) return;
  if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
  if (!document.documentElement.hasAttribute(HOME)) return;
  const link = (event.target as Element | null)?.closest("a");
  if (!(link instanceof HTMLAnchorElement)) return;
  const id = samePageHash(link);
  if (!id) return;
  const dest = destination(id);
  if (!dest) return;
  event.preventDefault();
  event.stopImmediatePropagation();
  history.pushState(null, "", `#${id}`);
  scrollToY(dest.top);
}

export function bindSmoothScroll() {
  if (!document.documentElement.hasAttribute(HOME)) return;
  if (document.documentElement.dataset.smoothScroll === "") return;
  document.documentElement.dataset.smoothScroll = "";
  document.addEventListener("click", onClick, true);
  window.addEventListener("wheel", onWheel, { passive: false });
  document.addEventListener(
    "astro:before-swap",
    () => {
      cancelScroll();
      document.removeEventListener("click", onClick, true);
      window.removeEventListener("wheel", onWheel);
      delete document.documentElement.dataset.smoothScroll;
    },
    { once: true },
  );
}

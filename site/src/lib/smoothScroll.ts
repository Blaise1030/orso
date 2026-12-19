/**
 * Landing-page in-page links. The header and footer point at `/#section`, which the view
 * transitions router treats as a navigation and cuts the CSS smooth scroll short. This
 * intercepts those clicks and eases to the section. Vertical wheel and trackpad input
 * share a moving target so continuous gestures never restart the animation.
 */

const HOME = "data-home";

let frame = 0;
let stop: (() => void) | undefined;

function reducedMotion() {
  return matchMedia("(prefers-reduced-motion: reduce)").matches;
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

function startScroll(tick: FrameRequestCallback) {
  cancelScroll();
  // Each instant scrollTo can emit scrollend. Let Astro save the viewport once
  // per glide instead of exhausting WebKit's history.replaceState quota.
  let pendingEnd = false;
  const deferEnd = (event: Event) => {
    if (event.target !== document && event.target !== window) return;
    pendingEnd = true;
    event.stopImmediatePropagation();
  };
  window.addEventListener("scrollend", deferEnd, true);
  const onInterrupt = () => cancelScroll();
  window.addEventListener("touchstart", onInterrupt, { passive: true });
  window.addEventListener("keydown", onInterrupt);
  window.addEventListener("pointerdown", onInterrupt);
  stop = () => {
    wheel = undefined;
    window.removeEventListener("keydown", onInterrupt);
    window.removeEventListener("pointerdown", onInterrupt);
    window.removeEventListener("touchstart", onInterrupt);
    window.removeEventListener("scrollend", deferEnd, true);
    if (pendingEnd) document.dispatchEvent(new Event("scrollend", { bubbles: true }));
  };
  frame = requestAnimationFrame(tick);
}

function scrollToY(top: number) {
  const from = window.scrollY;
  const delta = top - from;
  if (reducedMotion() || Math.abs(delta) < 1) {
    cancelScroll();
    window.scrollTo({ top, behavior: "instant" });
    return;
  }
  const duration = 1200;
  const started = performance.now();
  const tick = (now: number) => {
    const t = Math.min(1, (now - started) / duration);
    window.scrollTo({ top: from + delta * settle(t), behavior: "instant" });
    if (t < 1) frame = requestAnimationFrame(tick);
    else cancelScroll();
  };
  startScroll(tick);
}

let wheel: { position: number; target: number; time: number } | undefined;

function glide(now: number) {
  if (!wheel) return;
  const elapsed = Math.max(0, now - wheel.time);
  wheel.time = now;
  // Keep fractional movement between frames, even on high-refresh-rate screens.
  wheel.position += (wheel.target - wheel.position) * (1 - Math.exp(-elapsed / 145));
  const done = Math.abs(wheel.target - wheel.position) < 0.5;
  window.scrollTo({ top: done ? wheel.target : wheel.position, behavior: "instant" });
  if (done) cancelScroll();
  else frame = requestAnimationFrame(glide);
}

function onWheel(event: WheelEvent) {
  const { deltaMode, deltaX, deltaY } = event;
  const target = event.target;
  if (deltaMode === WheelEvent.DOM_DELTA_PAGE || Math.abs(deltaY) <= Math.abs(deltaX) ||
      event.ctrlKey || event.shiftKey || event.metaKey ||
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
  const delta = (deltaMode === WheelEvent.DOM_DELTA_LINE ? deltaY * 40 : deltaY) * 0.65;
  const max = document.documentElement.scrollHeight - window.innerHeight;
  event.preventDefault();
  if (!wheel) {
    startScroll(glide);
    wheel = { position: window.scrollY, target: window.scrollY, time: performance.now() };
  }
  const reversing = (wheel.target - wheel.position) * delta < 0;
  const base = reversing ? wheel.position : wheel.target;
  wheel.target = Math.max(0, Math.min(max, base + delta));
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

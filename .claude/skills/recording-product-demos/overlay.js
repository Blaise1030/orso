// @ts-check
/**
 * The demo overlay, shared by demo-kit.ts (Playwright recordings) and wizard.html (live preview),
 * so the wizard shows exactly what a recording will look like.
 *
 * `installOverlay` is serialised and run inside the page (Playwright's page.evaluate, or eval in
 * the wizard's preview frame), so it must not reference anything outside its own body.
 */

/** @typedef {typeof DEFAULT_THEME} Theme */

export const DEFAULT_THEME = {
  cursor: { style: "arrow", size: 26, fill: "#111111", stroke: "#ffffff", shadow: true },
  click: { style: "ripple", color: "#3b82f6", size: 36, duration: 550 },
  motion: { move: 650, easing: "cubic-bezier(0.65, 0, 0.35, 1)" },
  zoom: { scale: 1.8, padding: 48, duration: 900 },
  caption: {
    position: "bottom",
    background: "#111111",
    opacity: 0.88,
    color: "#ffffff",
    fontSize: 15,
    radius: 24,
    font: "system-ui, sans-serif",
  },
  typing: { delay: 55 },
};

/**
 * Fill a partial theme (e.g. a saved demo-theme.json) in from the defaults.
 * @param {any} [partial]
 * @returns {Theme}
 */
export function mergeTheme(partial = {}) {
  /** @type {any} */
  const out = {};
  for (const [key, defaults] of Object.entries(DEFAULT_THEME)) {
    out[key] = { ...defaults, ...(partial?.[key] ?? {}) };
  }
  return out;
}

/**
 * The transform that makes `rect` fill the frame, capped at `scale`, without revealing anything
 * past the page's edges. Coordinates are in the unzoomed page ("scene") space.
 * @param {{x:number,y:number,width:number,height:number}} rect
 * @param {{width:number,height:number}} vp
 * @param {number} scale
 * @param {number} padding
 */
export function zoomFor(rect, vp, scale, padding) {
  const fit = Math.min(vp.width / (rect.width + padding * 2), vp.height / (rect.height + padding * 2));
  const s = Math.max(1, Math.min(scale, fit));
  const clamp = (/** @type {number} */ v, /** @type {number} */ size) => Math.min(0, Math.max(size - s * size, v));
  return {
    scale: s,
    tx: clamp(vp.width / 2 - s * (rect.x + rect.width / 2), vp.width),
    ty: clamp(vp.height / 2 - s * (rect.y + rect.height / 2), vp.height),
  };
}

/**
 * Draw the cursor/caption layer into the current document, once. Re-running is a no-op, so
 * callers invoke it before every action (it comes back after a navigation).
 * @param {[number, number, number, number, number, Theme]} args cursor x/y, zoom scale/tx/ty, theme
 */
export function installOverlay([x0, y0, s0, tx0, ty0, theme]) {
  /** @type {any} */
  const w = window;
  if (w.__demo) return;
  const root = document.documentElement;
  const rgba = (/** @type {string} */ hex, /** @type {number} */ a) => {
    const n = parseInt(hex.replace("#", "").slice(0, 6), 16);
    return `rgba(${(n >> 16) & 255}, ${(n >> 8) & 255}, ${n & 255}, ${a})`;
  };

  const layer = document.createElement("div");
  layer.setAttribute("data-demo-overlay", "");
  layer.style.cssText = "position:fixed;inset:0;pointer-events:none;z-index:2147483647;contain:layout;";
  const cursor = document.createElement("div");
  cursor.style.cssText = "position:absolute;left:0;top:0;width:0;height:0;will-change:transform;";

  const c = theme.cursor;
  const shadow = c.shadow ? "filter:drop-shadow(0 2px 3px rgba(0,0,0,.35));" : "";
  const k = c.size / 26;
  if (c.style === "dot") {
    const d = c.size * 0.7;
    cursor.innerHTML =
      `<div data-demo-pointer style="position:absolute;left:${-d / 2}px;top:${-d / 2}px;width:${d}px;height:${d}px;` +
      `border-radius:50%;background:${rgba(c.fill, 0.85)};border:2px solid ${c.stroke};transition:transform 120ms;${shadow}"></div>`;
  } else if (c.style === "arrow") {
    // Tip of the arrow sits on the point; the outline keeps it visible on light and dark UIs.
    cursor.innerHTML =
      `<svg data-demo-pointer width="${c.size}" height="${c.size}" viewBox="0 0 26 26" ` +
      `style="position:absolute;left:${-3 * k}px;top:${-2 * k}px;transform-origin:${3 * k}px ${2 * k}px;transition:transform 120ms;${shadow}">` +
      `<path d="M4 2 L4 21 L9 16.5 L12.5 24 L16 22.5 L12.6 15 L19.5 15 Z" fill="${c.fill}" stroke="${c.stroke}" ` +
      `stroke-width="1.6" stroke-linejoin="round"/></svg>`;
  }

  const t = theme.caption;
  const caption = document.createElement("div");
  caption.style.cssText =
    "position:fixed;transform-origin:0 0;opacity:0;transition:opacity 250ms;" +
    `padding:${t.fontSize * 0.66}px ${t.fontSize * 1.2}px;border-radius:${t.radius}px;` +
    `background:${rgba(t.background, t.opacity)};color:${t.color};` +
    `font:500 ${t.fontSize}px/1.3 ${t.font};box-shadow:0 6px 24px rgba(0,0,0,.25);` +
    "pointer-events:none;z-index:2147483647;white-space:nowrap;";

  layer.append(cursor);
  // Both live inside <html>, so they zoom with the scene: the cursor is meant to; the caption is
  // re-placed and counter-scaled on every zoom so it stays pinned to the edge of the frame.
  root.append(layer, caption);
  const place = (/** @type {number} */ x, /** @type {number} */ y) =>
    (cursor.style.transform = `translate(${x}px, ${y}px)`);
  const applyZoom = (/** @type {number} */ s, /** @type {number} */ tx, /** @type {number} */ ty) => {
    const zoomed = s !== 1 || tx !== 0 || ty !== 0;
    root.style.transformOrigin = "0 0";
    root.style.transform = zoomed ? `translate(${tx}px, ${ty}px) scale(${s})` : "";
    root.style.overflow = zoomed ? "hidden" : "";
    const top = t.position === "top";
    caption.style.left = `${(innerWidth / 2 - tx) / s}px`;
    caption.style.top = `${((top ? 28 : innerHeight - 28) - ty) / s}px`;
    caption.style.transform = `scale(${1 / s}) translate(-50%, ${top ? "0" : "-100%"})`;
  };
  place(x0, y0);
  applyZoom(s0, tx0, ty0);

  w.__demo = {
    move(/** @type {number} */ x, /** @type {number} */ y, /** @type {number} */ d) {
      cursor.style.transition = `transform ${d}ms ${theme.motion.easing}`;
      place(x, y);
    },
    press() {
      const pointer = /** @type {HTMLElement | null} */ (cursor.querySelector("[data-demo-pointer]"));
      if (pointer) {
        pointer.style.transform = "scale(.82)";
        setTimeout(() => (pointer.style.transform = ""), 160);
      }
      const k = theme.click;
      if (k.style === "none") return;
      const ring = document.createElement("div");
      ring.style.cssText =
        `position:absolute;left:${-k.size / 2}px;top:${-k.size / 2}px;width:${k.size}px;height:${k.size}px;` +
        `border-radius:50%;border:2px solid ${rgba(k.color, 0.9)};` +
        (k.style === "ripple" ? `background:${rgba(k.color, 0.35)};` : "");
      cursor.prepend(ring);
      ring
        .animate(
          [
            { transform: "scale(.2)", opacity: 1 },
            { transform: "scale(1.5)", opacity: 0 },
          ],
          { duration: k.duration, easing: "ease-out" },
        )
        .finished.then(() => ring.remove());
    },
    zoom(/** @type {number} */ s, /** @type {number} */ tx, /** @type {number} */ ty, /** @type {number} */ d) {
      const e = theme.motion.easing;
      root.style.transition = `transform ${d}ms ${e}`;
      caption.style.transition = `opacity 250ms, left ${d}ms ${e}, top ${d}ms ${e}, transform ${d}ms ${e}`;
      applyZoom(s, tx, ty);
    },
    caption(/** @type {string | null} */ text) {
      if (text) caption.textContent = text;
      caption.style.opacity = text ? "1" : "0";
    },
    cursorVisible(/** @type {boolean} */ v) {
      cursor.style.opacity = v ? "1" : "0";
    },
  };
}

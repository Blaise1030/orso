/**
 * Self-capture for PR preview builds (`ORSO_PREVIEW=1`), injected with the preview bridge so
 * orso can screenshot an area of the deployed preview without asking to share the screen.
 *
 * The visible page is copied with its computed styles inlined and same-origin images inlined
 * as data URLs, drawn through an SVG `foreignObject` onto a canvas, and the requested area is
 * cut out. Known gaps: web fonts fall back to system fonts; CSS background images, pseudo
 * elements, video, canvas, iframes and cross-origin images don't show. The parent falls back
 * to another capture when this throws or comes out blank.
 */
async function __orsoCaptureRect(rect, maxSide = 1600) {
  const SVG_NS = "http://www.w3.org/2000/svg";
  const XHTML_NS = "http://www.w3.org/1999/xhtml";
  const width = innerWidth;
  const height = innerHeight;

  /** A copy of `el` with every element's computed style written inline. */
  function copy(el) {
    const clone = el.cloneNode(false);
    if (el.nodeType !== 1) return clone;
    const tag = el.tagName.toLowerCase();
    if (tag === "script" || tag === "noscript" || tag === "template") return null;
    const style = getComputedStyle(el);
    let css = "";
    for (let i = 0; i < style.length; i++) {
      const name = style[i];
      css += `${name}:${style.getPropertyValue(name)};`;
    }
    clone.setAttribute("style", css);
    clone.removeAttribute("class");
    for (const child of el.childNodes) {
      const c = copy(child);
      if (c) clone.append(c);
    }
    if (tag === "input" || tag === "textarea") clone.setAttribute("value", el.value);
    return clone;
  }

  /** `src` of every same-origin image as a data URL (others are left out of the picture). */
  async function inlineImages(root) {
    await Promise.all(
      [...root.querySelectorAll("img")].map(async (img) => {
        try {
          const src = img.currentSrc || img.src;
          if (!src || new URL(src, location.href).origin !== location.origin) throw new Error("cross-origin");
          const blob = await (await fetch(src)).blob();
          const url = await new Promise((resolve, reject) => {
            const reader = new FileReader();
            reader.onload = () => resolve(reader.result);
            reader.onerror = () => reject(reader.error);
            reader.readAsDataURL(blob);
          });
          img.setAttribute("src", url);
          img.removeAttribute("srcset");
        } catch {
          img.removeAttribute("src");
          img.removeAttribute("srcset");
        }
      }),
    );
  }

  const body = copy(document.body);
  // The body becomes a block in an XHTML document, scrolled where the reader is.
  const page = document.createElementNS(XHTML_NS, "div");
  const htmlStyle = getComputedStyle(document.documentElement);
  page.setAttribute(
    "style",
    `width:${width}px;height:${height}px;overflow:hidden;background:${htmlStyle.backgroundColor || "#fff"};`,
  );
  const inner = document.createElementNS(XHTML_NS, "div");
  inner.setAttribute("style", `transform:translate(${-scrollX}px,${-scrollY}px);`);
  inner.append(body);
  page.append(inner);
  await inlineImages(page);

  const svg = document.createElementNS(SVG_NS, "svg");
  svg.setAttribute("width", String(width));
  svg.setAttribute("height", String(height));
  const fo = document.createElementNS(SVG_NS, "foreignObject");
  fo.setAttribute("width", "100%");
  fo.setAttribute("height", "100%");
  fo.append(page);
  svg.append(fo);
  const markup = new XMLSerializer().serializeToString(svg);
  const image = new Image();
  image.decoding = "sync";
  await new Promise((resolve, reject) => {
    image.onload = resolve;
    image.onerror = () => reject(new Error("The page couldn't be drawn."));
    image.src = `data:image/svg+xml;charset=utf-8,${encodeURIComponent(markup)}`;
  });

  const x = Math.max(0, Math.min(width, rect.x));
  const y = Math.max(0, Math.min(height, rect.y));
  const w = Math.max(1, Math.min(width - x, rect.width));
  const h = Math.max(1, Math.min(height - y, rect.height));
  const scale = Math.min(Math.max(devicePixelRatio || 1, 1), maxSide / Math.max(w, h));
  const canvas = document.createElement("canvas");
  canvas.width = Math.max(1, Math.round(w * scale));
  canvas.height = Math.max(1, Math.round(h * scale));
  const ctx = canvas.getContext("2d");
  ctx.drawImage(image, x, y, w, h, 0, 0, canvas.width, canvas.height);
  if (isBlank(ctx, canvas.width, canvas.height)) throw new Error("The capture came out blank.");
  return canvas.toDataURL("image/png");
}

/** One colour everywhere: nothing was drawn worth sending. */
function isBlank(ctx, width, height) {
  const { data } = ctx.getImageData(0, 0, width, height);
  for (let i = 4; i < data.length; i += 4) {
    if (data[i] !== data[0] || data[i + 1] !== data[1] || data[i + 2] !== data[2] || data[i + 3] !== data[3]) {
      return false;
    }
  }
  return true;
}

/**
 * Preview bridge, injected inline into every page by `orso()` during `astro dev` and into
 * pull request preview builds (`ORSO_PREVIEW=1`), together with `capture.js`.
 *
 * orso serves every preview at the root of an origin of its own, so the app's frame is always
 * cross-origin and the app cannot touch the page. This script is the only way in: it drives
 * the element picker and the appearance overrides, reports the page's address, its errors and
 * its HTML (Page details), and screenshots areas of itself (picked elements, review shots)
 * without asking to share the screen.
 *
 * It talks only to orso. Under orso's dev server, `__orsoAppOrigins` names the app origins
 * (`ORSO_APP_ORIGINS`, set by the daemon): messages from any other origin are ignored, and
 * messages go out to those origins by name, never to `*`. A deployed preview build has no
 * such list and answers a loopback parent (orso's own app) once it has said hello.
 */
(() => {
  const TYPE = "orso:preview";
  /** Exact app origins, when the daemon named them. */
  const APP_ORIGINS =
    typeof __orsoAppOrigins !== "undefined" && Array.isArray(__orsoAppOrigins) ? __orsoAppOrigins : [];
  const OVERLAY_ID = "__orso-picker";
  const MAX_TEXT = 80;
  const MAX_TAG = 120;
  const MAX_CLASSES = 2;

  let parentOrigin = null;
  let picking = false;
  /**
   * Comment mode of the picker: also returns where the click landed, takes a click on blank
   * space, and stays on after a click (the app turns it off) so the next click can't reach the page.
   */
  let commenting = false;
  /** A comment click is still being described (its picture is being taken). */
  let describing = false;
  let overlay = null;
  let badge = null;
  let hovered = null;
  let prevCursor = "";
  let appearance = null;
  let original = null;
  const OVERLAY_TAG = "vite-error-overlay";
  const MAX_MESSAGE = 1000;
  const MAX_STACK_LINES = 12;

  const isLoopback = (origin) => {
    try {
      const host = new URL(origin).hostname;
      return (
        host === "localhost" ||
        host === "127.0.0.1" ||
        host === "::1" ||
        host === "[::1]" ||
        host.endsWith(".localhost")
      );
    } catch {
      return false;
    }
  };

  /** Whether a message from `origin` is from orso's app. */
  const trusted = (origin) => (APP_ORIGINS.length ? APP_ORIGINS.includes(origin) : isLoopback(origin));

  const classes = (el) => [...el.classList].filter((c) => !/^astro-[a-z0-9]+$/i.test(c));

  function label(el) {
    const tag = el.tagName.toLowerCase();
    if (el.id) return `${tag}#${el.id}`;
    const cls = classes(el).slice(0, MAX_CLASSES);
    return cls.length ? `${tag}.${cls.join(".")}` : tag;
  }

  function openingTag(el) {
    const attrs = [...el.attributes]
      .filter((a) => !a.name.startsWith("data-astro-"))
      .map((a) => {
        const value = a.name === "class" ? classes(el).join(" ") : a.value;
        return value ? `${a.name}="${value}"` : a.name;
      })
      .filter((a) => a !== 'class=""' && a !== "class");
    const tag = `<${[el.tagName.toLowerCase(), ...attrs].join(" ")}>`;
    return tag.length > MAX_TAG ? `${tag.slice(0, MAX_TAG - 2)}…>` : tag;
  }

  function selector(el) {
    const parts = [];
    let node = el;
    while (node && node.tagName !== "BODY" && node.tagName !== "HTML") {
      if (node.id) {
        parts.unshift(`#${CSS.escape(node.id)}`);
        return parts.join(" > ");
      }
      const tag = node.tagName.toLowerCase();
      const parent = node.parentElement;
      const same = parent ? [...parent.children].filter((c) => c.tagName === node.tagName) : [];
      parts.unshift(same.length > 1 ? `${tag}:nth-of-type(${same.indexOf(node) + 1})` : tag);
      node = parent;
    }
    parts.unshift("body");
    return parts.join(" > ");
  }

  function describe(el) {
    const raw = "innerText" in el ? el.innerText : null;
    const text = (raw || el.textContent || "").replace(/\s+/g, " ").trim();
    const source = el.closest("[data-astro-source-file]");
    const file = source && source.getAttribute("data-astro-source-file");
    const loc = source && source.getAttribute("data-astro-source-loc");
    const element = {
      label: label(el),
      tag: openingTag(el),
      selector: selector(el),
      text: text.length > MAX_TEXT ? `${text.slice(0, MAX_TEXT - 1)}…` : text,
    };
    if (file) element.file = file;
    if (loc) element.loc = loc;
    return element;
  }

  function place() {
    if (!hovered || !hovered.isConnected) {
      if (overlay) overlay.style.display = "none";
      return;
    }
    const r = hovered.getBoundingClientRect();
    Object.assign(overlay.style, {
      display: "block",
      top: `${r.top}px`,
      left: `${r.left}px`,
      width: `${r.width}px`,
      height: `${r.height}px`,
    });
    badge.textContent = label(hovered);
    Object.assign(
      badge.style,
      r.top < 20 ? { bottom: "auto", top: "100%", marginTop: "2px" } : { bottom: "100%", top: "auto" },
    );
  }

  function target(e) {
    const el = e.target;
    const bare = !el || el.nodeType !== 1 || el === document.documentElement || el === document.body;
    // A comment can be left anywhere: blank space is the nearest element, else the body.
    if (bare) return commenting ? document.body : null;
    return el;
  }

  const clamp01 = (n) => Math.min(1, Math.max(0, n));

  /** Where a click landed: page px (`x`, `y`), the frame's viewport px (`cx`, `cy`), and fractions of the element's box. */
  function pointOf(e, el) {
    const r = el.getBoundingClientRect();
    const x = +e.clientX || 0;
    const y = +e.clientY || 0;
    return {
      x: Math.round(x + (typeof scrollX === "number" ? scrollX : 0)),
      y: Math.round(y + (typeof scrollY === "number" ? scrollY : 0)),
      cx: Math.round(x),
      cy: Math.round(y),
      fx: r.width > 0 ? clamp01((x - r.left) / r.width) : 0.5,
      fy: r.height > 0 ? clamp01((y - r.top) / r.height) : 0.5,
    };
  }

  function swallow(e) {
    e.preventDefault();
    e.stopPropagation();
  }

  function onMove(e) {
    hovered = target(e);
    place();
  }

  /** Whether `el` is part of this bridge's own pin layer. */
  const isPin = (el) => !!(el && el.closest && el.closest(`#${PINS_ID}`));

  async function onClick(e) {
    // A pin marker takes its own click; it is not an element of the page to comment on.
    if (isPin(e.target)) return;
    swallow(e);
    const el = target(e);
    if (!el) return;
    if (describing) return;
    const element = describe(el);
    const point = commenting ? pointOf(e, el) : null;
    if (!commenting) stop();
    else describing = true;
    try {
      // A picture of the element goes with the mention when the page can take one.
      const shot = await shoot(el);
      if (shot) element.screenshot = shot;
    } finally {
      describing = false;
    }
    post("pick", point ? { element, point, path: location.pathname } : { element });
  }

  /** A PNG data URL of the visible part of `el`, or null. */
  async function shoot(el) {
    if (typeof __orsoCaptureRect !== "function") return null;
    const r = el.getBoundingClientRect();
    if (r.width < 1 || r.height < 1) return null;
    try {
      return await withoutPins(() => __orsoCaptureRect({ x: r.left, y: r.top, width: r.width, height: r.height }));
    } catch {
      // The mention is still useful without the picture.
      return null;
    }
  }

  function onKey(e) {
    if (e.key !== "Escape") return;
    // Comment mode leaves Esc to the app, which knows whether a note is half typed.
    if (commenting) return;
    swallow(e);
    stop();
    post("cancel");
  }

  const capture = { capture: true };

  function start(comment) {
    if (picking) {
      // Already on in the other mode: switch, don't ignore.
      if (commenting === !!comment) return;
      stop();
    }
    picking = true;
    commenting = !!comment;
    document.getElementById(OVERLAY_ID)?.remove();
    overlay = document.createElement("div");
    overlay.id = OVERLAY_ID;
    overlay.setAttribute(
      "style",
      "position:fixed;z-index:2147483647;pointer-events:none;display:none;box-sizing:border-box;" +
        "border:2px solid #10b981;background:rgba(16,185,129,.12);border-radius:2px;",
    );
    badge = document.createElement("div");
    badge.setAttribute(
      "style",
      "position:absolute;left:-2px;bottom:100%;margin-bottom:2px;padding:1px 6px;border-radius:3px;" +
        "background:#10b981;color:#fff;font:500 11px/16px ui-sans-serif,system-ui,sans-serif;" +
        "white-space:nowrap;",
    );
    overlay.append(badge);
    document.documentElement.append(overlay);
    prevCursor = document.documentElement.style.cursor;
    document.documentElement.style.cursor = "crosshair";
    document.addEventListener("mousemove", onMove, capture);
    document.addEventListener("click", onClick, capture);
    document.addEventListener("mousedown", swallow, capture);
    document.addEventListener("pointerdown", swallow, capture);
    document.addEventListener("keydown", onKey, capture);
    addEventListener("scroll", place, capture);
    addEventListener("resize", place);
  }

  function stop() {
    if (!picking) return;
    picking = false;
    commenting = false;
    hovered = null;
    document.removeEventListener("mousemove", onMove, capture);
    document.removeEventListener("click", onClick, capture);
    document.removeEventListener("mousedown", swallow, capture);
    document.removeEventListener("pointerdown", swallow, capture);
    document.removeEventListener("keydown", onKey, capture);
    removeEventListener("scroll", place, capture);
    removeEventListener("resize", place);
    document.documentElement.style.cursor = prevCursor;
    if (overlay) overlay.remove();
    overlay = null;
    badge = null;
  }

  function applyAppearance(next) {
    appearance = next;
    const root = document.documentElement;
    if (!original) {
      original = { dir: root.getAttribute("dir"), dark: root.classList.contains("dark") };
    }
    const dir = next.rtl ? "rtl" : original.dir;
    if (dir === null) root.removeAttribute("dir");
    else root.setAttribute("dir", dir);
    root.classList.toggle("dark", !!next.dark || original.dark);
  }

  /** The framing page's origin as the referrer names it, when it is one of the app origins. */
  const referrerOrigin = (() => {
    try {
      const origin = new URL(document.referrer).origin;
      return APP_ORIGINS.includes(origin) ? origin : null;
    } catch {
      return null;
    }
  })();

  /**
   * Send to the app: to the origin that last spoke to us, else to the app origin the referrer
   * names, else to each named app origin (the browser delivers only to the one that matches the
   * parent). Never to `*`: a page that frames this one without being orso hears nothing.
   */
  function post(op, extra) {
    const message = Object.assign({ type: TYPE, op }, extra);
    const targets = parentOrigin ? [parentOrigin] : referrerOrigin ? [referrerOrigin] : APP_ORIGINS;
    for (const origin of targets) {
      try {
        parent.postMessage(message, origin);
      } catch {
        // A malformed origin in the list: skip it.
      }
    }
  }

  /** An area of this page (its own CSS px) as a PNG, or why not. */
  async function captureArea(id, rect) {
    if (typeof __orsoCaptureRect !== "function") {
      post("capture", { id, ok: false, error: "This preview can't capture itself." });
      return;
    }
    try {
      const r = rect || {};
      const area = { x: +r.x || 0, y: +r.y || 0, width: +r.width || 0, height: +r.height || 0 };
      post("capture", { id, ok: true, dataUrl: await withoutPins(() => __orsoCaptureRect(area)) });
    } catch (err) {
      post("capture", { id, ok: false, error: String((err && err.message) || err) });
    }
  }

  // --- Comment pins (review) -----------------------------------------------------------------
  // The app sends the review's pinned comments for this device; each is drawn over the area it
  // was left on, in the page's own px, so it scrolls with the page. Only the current page's are
  // shown, and they follow navigation. Clicking one tells the app which.

  const PINS_ID = "__orso-pins";
  const MAX_PINS = 200;
  let pins = [];
  /** The markers on screen, each with what clicking it does. */
  let markers = [];
  /** How far the app has zoomed this frame out (1 = actual size): comment markers undo it so they stay readable. */
  let zoom = 1;

  const trimSlash = (p) => String(p || "/").replace(/\/+$/, "") || "/";
  const px = (v) => {
    const n = +v;
    return Number.isFinite(n) && n >= 0 ? Math.round(n) : 0;
  };

  const fraction = (v) => {
    const n = +v;
    return Number.isFinite(n) ? Math.min(1, Math.max(0, n)) : 0;
  };

  /**
   * Where a comment pin sits now, in page px: at its fraction of the box its selector finds, or,
   * when nothing is found, at the point it was left (never moved, never removed). Pins without a
   * selector stay where they were left and are not Detached.
   */
  function anchor(p) {
    if (!p.selector) return { x: p.x, y: p.y, detached: false };
    let el = null;
    try {
      el = document.querySelector(p.selector);
    } catch {
      // A selector the page rejects finds nothing.
    }
    if (!el) return { x: p.x, y: p.y, detached: true };
    const r = el.getBoundingClientRect();
    const sx = typeof scrollX === "number" ? scrollX : 0;
    const sy = typeof scrollY === "number" ? scrollY : 0;
    return { x: Math.round(r.left + sx + r.width * p.fx), y: Math.round(r.top + sy + r.height * p.fy), detached: false };
  }

  function setPins(list, scale) {
    zoom = +scale > 0 && +scale <= 8 ? +scale : 1;
    pins = (Array.isArray(list) ? list : []).slice(0, MAX_PINS).map((p) => ({
      id: String(p && p.id),
      n: String(p && p.n),
      path: trimSlash(p && p.path),
      x: px(p && p.x),
      y: px(p && p.y),
      w: Math.max(1, px(p && p.w)),
      h: Math.max(1, px(p && p.h)),
      title: String((p && p.title) || ""),
      // Review pins mark an area; a canvas comment marks one point.
      kind: p && p.kind === "comment" ? "comment" : "area",
      // The pin whose menu is open in the app (comment pins only).
      selected: !!(p && p.kind === "comment" && p.selected === true),
      // A resolved comment pin (sent only while the app shows resolved pins) is drawn dimmed.
      resolved: !!(p && p.kind === "comment" && p.resolved === true),
      // A comment pin follows the element it was left on: the selector, and where in that
      // element's box it sits (fractions of its width and height).
      selector: p && p.kind === "comment" && typeof p.selector === "string" ? p.selector : "",
      fx: fraction(p && p.fx),
      fy: fraction(p && p.fy),
    }));
    drawPins();
  }

  function drawPins() {
    const old = document.getElementById(PINS_ID);
    if (old) old.remove();
    markers = [];
    const here = trimSlash(location.pathname);
    const shown = pins.filter((p) => p.path === here);
    if (!shown.length || !document.createElement) return;
    const layer = document.createElement("div");
    layer.id = PINS_ID;
    layer.setAttribute(
      "style",
      "position:absolute;top:0;left:0;width:0;height:0;overflow:visible;z-index:2147483646;pointer-events:none;",
    );
    for (const p of shown) {
      const comment = p.kind === "comment";
      const at = comment ? anchor(p) : { x: p.x, y: p.y, detached: false };
      const box = document.createElement("div");
      box.setAttribute(
        "style",
        comment
          ? `position:absolute;left:${at.x}px;top:${at.y}px;width:0;height:0;`
          : `position:absolute;left:${p.x}px;top:${p.y}px;width:${p.w}px;height:${p.h}px;box-sizing:border-box;` +
              "border:2px solid rgba(245,158,11,.95);background:rgba(245,158,11,.10);border-radius:4px;",
      );
      const dot = document.createElement("button");
      dot.setAttribute("type", "button");
      const note = at.detached ? "Element not found" : p.title;
      dot.setAttribute("title", note);
      dot.setAttribute("aria-label", `Comment ${p.n}${note ? `: ${note}` : ""}`);
      dot.setAttribute(
        "style",
        "position:absolute;left:-13px;top:-13px;min-width:26px;height:26px;padding:0 6px;box-sizing:border-box;" +
          `border:2px solid #fff;border-radius:13px 13px 13px 3px;background:${comment ? (at.detached ? "#e7e5e4" : "#10b981") : "#f59e0b"};color:#1c1917;` +
          "font:700 12px/22px ui-sans-serif,system-ui,sans-serif;text-align:center;cursor:pointer;" +
          "pointer-events:auto;" +
          (p.selected ? "box-shadow:0 0 0 3px rgba(16,185,129,.55),0 1px 4px rgba(0,0,0,.3);" : "box-shadow:0 1px 4px rgba(0,0,0,.3);"),
      );
      if (p.selected) dot.setAttribute("data-selected", "true");
      if (at.detached) {
        // The element is gone from this page: a grey, dashed marker at the point it was left.
        dot.setAttribute("data-detached", "true");
        dot.style.border = "2px dashed #78716c";
        dot.style.opacity = "0.9";
      }
      if (p.resolved) {
        // Done with: still there, still clickable, but quiet. Wins over Detached's opacity.
        dot.setAttribute("data-resolved", "true");
        dot.style.opacity = "0.4";
      }
      if (comment) {
        // The board may be zoomed out far: keep the marker one size on screen, around its point.
        dot.style.transform = `scale(${Math.round((1 / zoom) * 100) / 100})`;
        dot.style.transformOrigin = "13px 13px";
      }
      dot.textContent = p.n;
      const open = () => {
        if (!comment) return post("pin", { id: p.id });
        // A comment pin also says where its marker is in this frame, so the app can open a menu beside it.
        const r = dot.getBoundingClientRect();
        post("pin", { id: p.id, cx: Math.round(r.left + r.width / 2), cy: Math.round(r.top + r.height / 2) });
      };
      dot.addEventListener("click", (e) => {
        e.preventDefault();
        e.stopPropagation();
        open();
      });
      if (comment) markers.push({ dot, open });
      box.append(dot);
      layer.append(box);
    }
    document.documentElement.append(layer);
  }

  /** Open the topmost comment pin whose marker covers (`x`, `y`) in the frame's viewport px. */
  function openPinAt(x, y) {
    if (!Number.isFinite(x) || !Number.isFinite(y)) return;
    for (let i = markers.length - 1; i >= 0; i--) {
      const r = markers[i].dot.getBoundingClientRect();
      if (x >= r.left && x <= r.left + r.width && y >= r.top && y <= r.top + r.height) return markers[i].open();
    }
  }

  /** Runs `take` (a screenshot) with the pins hidden, so they never end up in the picture. */
  async function withoutPins(take) {
    const layer = document.getElementById ? document.getElementById(PINS_ID) : null;
    if (!layer) return take();
    const before = layer.style.display;
    layer.style.display = "none";
    try {
      return await take();
    } finally {
      layer.style.display = before;
    }
  }

  function postSnapshot() {
    post("snapshot", {
      url: location.href,
      html: document.documentElement.outerHTML,
    });
  }

  // --- Full-page frames (the app's canvas) ---------------------------------------------------
  // The canvas sizes a frame to the whole page. Viewport units would then grow with the frame
  // (a 100vh hero as tall as the page, forever), so they are first pinned to the device's real
  // height in px; then the page's height is reported whenever it changes.

  const VH = /(-?\d*\.?\d+)(?:d|s|l)?vh\b/g;
  let fullPageBase = 0;
  let lastHeight = 0;
  let measureQueued = false;
  let sizeObserver = null;
  let styleObserver = null;

  const pinVh = (value) => value.replace(VH, (_, n) => `${(parseFloat(n) * fullPageBase) / 100}px`);

  function pinDeclarations(style) {
    for (let i = 0; i < style.length; i++) {
      const prop = style[i];
      const value = style.getPropertyValue(prop);
      if (value.includes("vh")) style.setProperty(prop, pinVh(value), style.getPropertyPriority(prop));
    }
  }

  function pinRules(rules) {
    for (const rule of rules) {
      if (rule.style) pinDeclarations(rule.style);
      // Media and supports blocks: their conditions stay, their declarations are pinned.
      if (rule.cssRules) pinRules(rule.cssRules);
    }
  }

  function pinViewportUnits() {
    for (const sheet of document.styleSheets) {
      try {
        pinRules(sheet.cssRules);
      } catch {
        // A cross-origin stylesheet hides its rules; leave it be.
      }
    }
    for (const el of document.querySelectorAll('[style*="vh"]')) pinDeclarations(el.style);
  }

  function measure() {
    measureQueued = false;
    const height = Math.ceil(document.documentElement.scrollHeight);
    if (height === lastHeight) return;
    lastHeight = height;
    post("size", { height });
  }
  const queueMeasure = () => {
    if (measureQueued) return;
    measureQueued = true;
    requestAnimationFrame(measure);
  };

  function startFullPage(base) {
    fullPageBase = base;
    lastHeight = 0;
    pinViewportUnits();
    if (!sizeObserver && typeof ResizeObserver === "function") {
      sizeObserver = new ResizeObserver(queueMeasure);
      sizeObserver.observe(document.documentElement);
      if (document.body) sizeObserver.observe(document.body);
    }
    // Styles the dev server swaps in (hot reload) need pinning too.
    if (!styleObserver && typeof MutationObserver === "function") {
      styleObserver = new MutationObserver(() => {
        pinViewportUnits();
        queueMeasure();
      });
      styleObserver.observe(document.head, { childList: true, subtree: true, characterData: true });
    }
    queueMeasure();
  }

  addEventListener("message", (e) => {
    if (e.source !== parent || !trusted(e.origin) || !e.data || e.data.type !== TYPE) return;
    parentOrigin = e.origin;
    if (e.data.op === "fullpage") {
      const base = +e.data.height;
      if (base > 0) startFullPage(base);
    } else if (e.data.op === "pick:start") start(!!e.data.comment);
    else if (e.data.op === "pick:stop") stop();
    else if (e.data.op === "appearance") {
      applyAppearance({ rtl: !!e.data.rtl, dark: !!e.data.dark });
    } else if (e.data.op === "snapshot") {
      postSnapshot();
    } else if (e.data.op === "hello") {
      // The handshake: orso learns the bridge is here and whether it can capture itself, then
      // where the page is and what went wrong so far (earlier reports may have had no origin
      // to go to).
      post("ready", { version: 4, capture: typeof __orsoCaptureRect === "function", pins: true });
      reportPath();
      if (lastError) post("error", { error: lastError });
    } else if (e.data.op === "capture") {
      captureArea(e.data.id, e.data.rect);
    } else if (e.data.op === "where") {
      // How far the page is scrolled, so the app can place a picked area on the whole page.
      post("where", {
        id: e.data.id,
        x: typeof scrollX === "number" ? scrollX : 0,
        y: typeof scrollY === "number" ? scrollY : 0,
      });
    } else if (e.data.op === "pins") {
      setPins(e.data.pins, e.data.scale);
    } else if (e.data.op === "pin:at") {
      // The app covers a frame that isn't in use, so a click on one of its pins never reaches the
      // page: the app says where the click landed (frame px) and the pin under it opens.
      openPinAt(+e.data.x, +e.data.y);
    }
  });

  // The page is cross-origin, so the app never sees its keys. The few the canvas uses are
  // forwarded, with whether focus is in a field where typing is just typing.
  const FORWARDED_KEYS = { c: "c", v: "v", Escape: "Escape" };
  function isEditable(el) {
    // Focus inside a shadow tree shows up as its host: look through to the focused element.
    while (el && el.shadowRoot && el.shadowRoot.activeElement) el = el.shadowRoot.activeElement;
    if (!el) return false;
    return ["INPUT", "TEXTAREA", "SELECT"].includes(el.tagName) || !!el.isContentEditable;
  }
  document.addEventListener(
    "keydown",
    (e) => {
      if (e.ctrlKey || e.metaKey || e.altKey || e.repeat) return;
      const key = FORWARDED_KEYS[String(e.key).length === 1 ? String(e.key).toLowerCase() : e.key];
      if (!key) return;
      post("key", { key, editable: isEditable(document.activeElement) });
    },
    capture,
  );

  // Astro's router copies the next page's `<html>` attributes over ours.
  for (const event of ["astro:page-load", "astro:after-swap"]) {
    document.addEventListener(event, () => {
      if (appearance) applyAppearance(appearance);
    });
  }

  // A cross-origin frame hides its location from the app, so the app cannot keep the reader's
  // page across a reload unless the page says where it is. Report on every navigation.
  function reportPath() {
    post("path", { url: location.href });
    if (pins.length) drawPins();
  }
  addEventListener("load", reportPath);
  addEventListener("popstate", reportPath);
  addEventListener("hashchange", reportPath);
  document.addEventListener("astro:page-load", reportPath);
  reportPath();

  // --- Page errors: the dev server's error overlay and uncaught errors -----------------------

  let lastError = null;
  let overlayEl = null;

  function clip(text, max = MAX_MESSAGE) {
    const t = text == null ? "" : String(text).trim();
    if (!t) return undefined;
    return t.length > max ? `${t.slice(0, max)}…` : t;
  }

  function clipStack(stack) {
    const lines = stack == null ? [] : String(stack).trim().split("\n");
    if (!lines.length || !lines[0]) return undefined;
    return lines.length > MAX_STACK_LINES ? [...lines.slice(0, MAX_STACK_LINES), "    …"].join("\n") : lines.join("\n");
  }

  function firstText(root, selectors) {
    for (const s of selectors) {
      const el = root.querySelector(s);
      const text = clip(el && el.textContent);
      if (text) return text;
    }
    return undefined;
  }

  /** Read an error overlay: Astro's ids first, then Vite's classes. */
  function readOverlay(el) {
    const root = el.shadowRoot || el;
    const title = firstText(root, ["#title"]);
    const body = firstText(root, ["#message-content", ".message-body"]);
    const message =
      [title !== "An error occurred." ? title : undefined, body].filter(Boolean).join(": ") ||
      clip(root.textContent) ||
      "The page failed to build.";
    // Astro puts the absolute location in the code header's `title`.
    const header = root.querySelector("#code header h2");
    const file = clip(header && header.getAttribute("title")) || firstText(root, ["#code header h2", ".file"]);
    const error = { kind: "build", message };
    if (file) error.file = file;
    const stack = clipStack(firstText(root, ["#stack-content", ".stack"]));
    if (stack) error.stack = stack;
    const hint = firstText(root, ["#hint-content"]);
    if (hint) error.hint = hint;
    return error;
  }

  function fromThrown(reason, fallback) {
    if (reason && typeof reason === "object" && "message" in reason) {
      const error = { kind: "runtime", message: clip(`${reason.name || "Error"}: ${reason.message}`) };
      const stack = clipStack(reason.stack);
      if (stack) error.stack = stack;
      return error;
    }
    return { kind: "runtime", message: clip(reason) || fallback };
  }

  function reportError(error) {
    lastError = error;
    post("error", { error });
  }

  function scanOverlay() {
    const found = document.querySelector(OVERLAY_TAG);
    if (found === overlayEl) return;
    overlayEl = found;
    if (found) reportError(readOverlay(found));
    else if (lastError && lastError.kind === "build") {
      lastError = null;
      post("error-cleared");
    }
  }

  addEventListener("error", (e) => {
    // Resource load errors (a missing image) are not script errors.
    if (typeof ErrorEvent === "function" && !(e instanceof ErrorEvent)) return;
    const error = e.error ? fromThrown(e.error, e.message) : fromThrown(e.message, "Script error");
    if (e.filename) error.file = [e.filename, e.lineno, e.colno].filter(Boolean).join(":");
    reportError(error);
  });
  addEventListener("unhandledrejection", (e) => reportError(fromThrown(e.reason, "Unhandled promise rejection")));
  // Inside orso's frame the page is part of an app: no rubber-band bounce past its edges (the
  // app's own scrollers turn it off too). Opened on its own, the page keeps the browser's default.
  const root = document.documentElement;
  if (window.parent !== window && root && root.style) root.style.overscrollBehavior = "none";
  if (typeof MutationObserver === "function" && document.documentElement) {
    new MutationObserver(scanOverlay).observe(document.documentElement, { childList: true, subtree: true });
    scanOverlay();
  }
})();


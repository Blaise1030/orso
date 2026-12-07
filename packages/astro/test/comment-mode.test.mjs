/**
 * The bridge's canvas-comment side (docs/specs/2026-12-06-canvas-comments.md, slice 2):
 * comment mode of the element picker (F1.2), the `key` op (F1.1), comment-kind pins, and that
 * the review (area) pins and the plain picker still work as before.
 */
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import vm from "node:vm";

const noop = () => {};
const SOURCE = readFileSync(new URL("../src/bridge.js", import.meta.url), "utf8");
const APP = "http://127.0.0.1:7800";

/** Just enough DOM for the bridge: elements with a tree, a box, attributes and listeners. */
function fakePage({ scrollX = 0, scrollY = 0, pathname = "/pricing", capture = false } = {}) {
  const byId = {};
  const posted = [];
  const winListeners = {};
  const docListeners = {};
  let nextId = 0;

  const make = (tag, { id = "", parent = null, rect, attrs = {}, text = "", editable = false } = {}) => {
    const el = {
      nodeType: 1,
      tagName: tag.toUpperCase(),
      id,
      parentElement: parent,
      children: [],
      classList: [],
      attributes: Object.entries(attrs).map(([name, value]) => ({ name, value })),
      isContentEditable: editable,
      attrs: {},
      listeners: {},
      style: {},
      textContent: text,
      innerText: text,
      getBoundingClientRect: () => rect || { left: 0, top: 0, width: 0, height: 0 },
      getAttribute(name) {
        return attrs[name] ?? null;
      },
      closest(selector) {
        const byId = selector.startsWith("#");
        const name = selector.replace(/^\[|\]$/g, "");
        for (let n = el; n; n = n.parentElement) {
          if (byId ? n.id === selector.slice(1) : n.getAttribute(name) !== null) return n;
        }
        return null;
      },
      setAttribute(k, v) {
        el.attrs[k] = String(v);
      },
      append(...kids) {
        el.children.push(...kids);
        for (const k of kids) if (k.id) byId[k.id] = k;
      },
      addEventListener(type, fn) {
        el.listeners[type] = fn;
      },
      remove() {
        delete byId[el.id];
        const p = el.parentElement || html;
        p.children = p.children.filter((c) => c !== el);
      },
    };
    if (parent) parent.children.push(el);
    return el;
  };
  const html = make("html");
  const body = make("body", { parent: html });
  html.children = [body];
  // `append` on the root (the bridge's overlay and pin layer) sets the parent for `remove`.
  const append = html.append;
  html.append = (...kids) => {
    for (const k of kids) k.parentElement = html;
    append(...kids);
  };

  const document = {
    documentElement: html,
    body,
    activeElement: body,
    referrer: "",
    createElement: (tag) => make(tag, { id: "" }),
    getElementById: (id) => byId[id] ?? null,
    querySelector: () => null,
    addEventListener: (type, fn) => (docListeners[type] ||= []).push(fn),
    removeEventListener: (type, fn) => {
      docListeners[type] = (docListeners[type] || []).filter((f) => f !== fn);
    },
  };
  // The bridge looks ids up through `byId`, which `append` only fills for ids set before append.
  const createElement = document.createElement;
  document.createElement = (tag) => {
    const el = createElement(tag);
    Object.defineProperty(el, "id", {
      get: () => el._id || "",
      set: (v) => {
        el._id = v;
        byId[v] = el;
      },
    });
    return el;
  };

  const parent = { postMessage: (m, target) => posted.push({ ...JSON.parse(JSON.stringify(m)), target }) };
  const context = {
    addEventListener: (type, fn) => (winListeners[type] = fn),
    removeEventListener: noop,
    document,
    location: { href: `https://site.test${pathname}`, pathname },
    parent,
    URL,
    CSS: { escape: (s) => s },
    scrollX,
    scrollY,
  };
  context.window = context;
  const prelude = capture ? "async function __orsoCaptureRect() { return 'data:image/png;base64,AA'; }" : "";
  vm.runInNewContext(
    `(() => { const __orsoAppOrigins = ["${APP}"]; ${prelude}\n${SOURCE}\n})();`,
    context,
  );

  const send = async (data) => {
    winListeners.message({ source: parent, origin: APP, data: { type: "orso:preview", ...data } });
    await new Promise((r) => setTimeout(r, 0));
  };
  const events = (type) => docListeners[type] || [];
  /** A DOM event that remembers whether the page was kept from seeing it. */
  const domEvent = (props) => {
    const e = { prevented: false, stopped: false, ...props };
    e.preventDefault = () => (e.prevented = true);
    e.stopPropagation = () => (e.stopped = true);
    return e;
  };
  const dispatch = async (type, props) => {
    const e = domEvent(props);
    for (const fn of [...events(type)]) await fn(e);
    await new Promise((r) => setTimeout(r, 0));
    return e;
  };
  return { make, html, body, document, posted, send, dispatch, layer: () => byId["__orso-pins"] ?? null };
}

const messages = (page, op) => page.posted.filter((m) => m.op === op);

test("F1.2: in comment mode a click returns the element and the click point, and the page never sees it", async () => {
  const page = fakePage({ scrollY: 1000 });
  const main = page.make("main", { parent: page.body });
  const h1 = page.make("h1", {
    parent: main,
    rect: { left: 100, top: 60, width: 200, height: 40 },
    text: "Pricing",
    attrs: { "data-astro-source-file": "src/pages/pricing.astro", "data-astro-source-loc": "4:3" },
  });
  await page.send({ op: "pick:start", comment: true });
  assert.equal(page.html.style.cursor, "crosshair", "the page shows the comment cursor");

  // The press that starts the click is kept from the page too, so a first click on a frame
  // that was never clicked into lands on the bridge and does nothing else.
  const down = await page.dispatch("pointerdown", { target: h1, clientX: 120, clientY: 80 });
  const click = await page.dispatch("click", { target: h1, clientX: 120, clientY: 80 });

  assert.ok(down.prevented && down.stopped, "pointerdown is swallowed");
  assert.ok(click.prevented && click.stopped, "click is swallowed");
  const [pick] = messages(page, "pick");
  assert.equal(pick.element.label, "h1");
  assert.equal(pick.element.selector, "body > main > h1");
  assert.equal(pick.element.file, "src/pages/pricing.astro");
  assert.equal(pick.element.loc, "4:3");
  // The point is in page px (scroll added), with where it sits inside the element's box.
  assert.deepEqual(pick.point, { x: 120, y: 1080, cx: 120, cy: 80, fx: 0.1, fy: 0.5 });
  assert.equal(pick.path, "/pricing");
});

test("F1.2: a click on a link or a button is swallowed, so it neither navigates nor presses", async () => {
  const page = fakePage();
  const link = page.make("a", { parent: page.body, rect: { left: 0, top: 0, width: 50, height: 20 }, attrs: { href: "/x" } });
  const button = page.make("button", { parent: page.body, rect: { left: 0, top: 30, width: 50, height: 20 } });

  for (const target of [link, button]) {
    await page.send({ op: "pick:start", comment: true });
    const click = await page.dispatch("click", { target, clientX: 5, clientY: 5 });
    assert.ok(click.prevented && click.stopped, target.tagName);
  }
  assert.deepEqual(messages(page, "pick").map((m) => m.element.label), ["a", "button"]);
});

test("F1.2: blank space uses the element under the click, and body when nothing else is there", async () => {
  const page = fakePage();
  page.body.getBoundingClientRect = () => ({ left: 0, top: 0, width: 800, height: 2000 });
  await page.send({ op: "pick:start", comment: true });

  await page.dispatch("click", { target: page.body, clientX: 400, clientY: 500 });
  assert.equal(messages(page, "pick")[0].element.label, "body");
  assert.deepEqual(messages(page, "pick")[0].point, { x: 400, y: 500, cx: 400, cy: 500, fx: 0.5, fy: 0.25 });

  await page.send({ op: "pick:start", comment: true });
  await page.dispatch("click", { target: page.html, clientX: 10, clientY: 10 });
  assert.equal(messages(page, "pick")[1].element.label, "body");
});

test("F1.2: comment mode stays on after a click until the app turns it off, and carries the picture", async () => {
  const page = fakePage({ capture: true });
  const h1 = page.make("h1", { parent: page.body, rect: { left: 0, top: 0, width: 100, height: 40 } });
  await page.send({ op: "pick:start", comment: true });

  await page.dispatch("click", { target: h1, clientX: 1, clientY: 1 });
  const second = await page.dispatch("click", { target: h1, clientX: 2, clientY: 2 });

  assert.ok(second.prevented, "the next click still can't reach the page");
  const picks = messages(page, "pick");
  assert.equal(picks.length, 2);
  assert.equal(picks[0].element.screenshot, "data:image/png;base64,AA");

  await page.send({ op: "pick:stop" });
  assert.notEqual(page.html.style.cursor, "crosshair", "the cursor goes back");
  const after = await page.dispatch("click", { target: h1, clientX: 3, clientY: 3 });
  assert.equal(after.prevented, false, "once off, clicks reach the page again");
  assert.equal(messages(page, "pick").length, 2);
});

test("the plain element picker still returns just the element, and ignores blank space", async () => {
  const page = fakePage();
  const h1 = page.make("h1", { parent: page.body, rect: { left: 0, top: 0, width: 100, height: 40 } });
  await page.send({ op: "pick:start" });

  await page.dispatch("click", { target: page.body, clientX: 5, clientY: 500 });
  assert.equal(messages(page, "pick").length, 0, "body is not an element to pick");
  await page.dispatch("click", { target: h1, clientX: 5, clientY: 5 });

  const [pick] = messages(page, "pick");
  assert.equal(pick.element.label, "h1");
  assert.equal("point" in pick, false);
});

test("F1.1: C, V and Esc are forwarded to the app, with whether focus is in an editable field", async () => {
  const page = fakePage();
  const key = (props) => page.dispatch("keydown", { key: "c", ctrlKey: false, metaKey: false, altKey: false, ...props });

  await key({ key: "c" });
  await key({ key: "V" });
  await key({ key: "Escape" });
  const input = page.make("input", { parent: page.body });
  page.document.activeElement = input;
  await key({ key: "c" });
  const editable = page.make("div", { parent: page.body, editable: true });
  page.document.activeElement = editable;
  await key({ key: "v" });
  // Focus inside a component's shadow tree is typing too.
  const host = page.make("my-field", { parent: page.body });
  host.shadowRoot = { activeElement: page.make("input", { parent: host }) };
  page.document.activeElement = host;
  await key({ key: "c" });
  for (const tag of ["textarea", "select"]) {
    page.document.activeElement = page.make(tag, { parent: page.body });
    await key({ key: "c" });
  }

  assert.deepEqual(
    messages(page, "key").map(({ key, editable }) => [key, editable]),
    [["c", false], ["v", false], ["Escape", false], ["c", true], ["v", true], ["c", true], ["c", true], ["c", true]],
  );
});

test("F1.1: shortcuts with a modifier, and every other key, are not forwarded", async () => {
  const page = fakePage();
  const key = (props) => page.dispatch("keydown", { ctrlKey: false, metaKey: false, altKey: false, ...props });

  await key({ key: "c", metaKey: true });
  await key({ key: "c", ctrlKey: true });
  await key({ key: "v", altKey: true });
  await key({ key: "a" });
  await key({ key: "Enter" });

  assert.deepEqual(messages(page, "key"), []);
});

test("a review (area) pin still draws its box and posts pin; a comment pin is a marker at its point", async () => {
  const page = fakePage();
  await page.send({
    op: "pins",
    pins: [
      { id: "r1-1", n: 1, path: "/pricing", x: 10, y: 1800, w: 300, h: 120, title: "Hero is cut off" },
      { id: "c-2", n: 2, path: "/pricing", x: 640, y: 90, kind: "comment", title: "make this bigger" },
      { id: "c-3", n: 3, path: "/other", x: 5, y: 5, kind: "comment", title: "elsewhere" },
    ],
  });

  const [area, comment] = page.layer().children;
  assert.equal(page.layer().children.length, 2, "only this page's pins");
  assert.match(area.attrs.style, /left:10px;top:1800px;width:300px;height:120px/);
  assert.match(area.attrs.style, /border:2px solid/, "the area box is drawn");
  assert.equal(area.children[0].textContent, "1");

  assert.doesNotMatch(comment.attrs.style, /border|background|width:[1-9]/, "a comment pin has no area box");
  assert.match(comment.attrs.style, /left:640px;top:90px/);
  const dot = comment.children[0];
  assert.equal(dot.textContent, "2");
  assert.equal(dot.attrs.title, "make this bigger");

  dot.listeners.click({ preventDefault: noop, stopPropagation: noop });
  area.children[0].listeners.click({ preventDefault: noop, stopPropagation: noop });
  assert.deepEqual(
    messages(page, "pin").map((m) => m.id),
    ["c-2", "r1-1"],
  );
});

test("a comment pin undoes the board's zoom so it stays readable; a review pin is left alone", async () => {
  const page = fakePage();
  const pin = [
    { id: "r1-1", n: 1, path: "/pricing", x: 10, y: 10, w: 30, h: 30, title: "" },
    { id: "c-2", n: 2, path: "/pricing", x: 60, y: 60, kind: "comment", title: "" },
  ];

  await page.send({ op: "pins", pins: pin, scale: 0.25 });
  let [area, comment] = page.layer().children;
  assert.equal(comment.children[0].style.transform, "scale(4)");
  assert.equal(area.children[0].style.transform, undefined);

  await page.send({ op: "pins", pins: pin });
  [, comment] = page.layer().children;
  assert.equal(comment.children[0].style.transform, "scale(1)", "no scale given: actual size");

  await page.send({ op: "pins", pins: pin, scale: -3 });
  [, comment] = page.layer().children;
  assert.equal(comment.children[0].style.transform, "scale(1)", "nonsense scale is ignored");
});

test("switching between the plain picker and comment mode takes effect, whichever is on", async () => {
  const page = fakePage();
  const h1 = page.make("h1", { parent: page.body, rect: { left: 0, top: 0, width: 100, height: 40 } });

  await page.send({ op: "pick:start" });
  await page.send({ op: "pick:start", comment: true });
  await page.dispatch("click", { target: h1, clientX: 1, clientY: 1 });
  assert.ok(messages(page, "pick")[0].point, "now in comment mode");

  await page.send({ op: "pick:start" });
  await page.dispatch("click", { target: h1, clientX: 1, clientY: 1 });
  assert.equal("point" in messages(page, "pick")[1], false, "back to the plain picker");
});

test("Esc in comment mode is left to the app: the frame stays armed and says nothing but the key", async () => {
  const page = fakePage();
  const h1 = page.make("h1", { parent: page.body, rect: { left: 0, top: 0, width: 100, height: 40 } });
  await page.send({ op: "pick:start", comment: true });

  await page.dispatch("keydown", { key: "Escape", ctrlKey: false, metaKey: false, altKey: false });

  assert.deepEqual(messages(page, "cancel"), []);
  assert.equal(messages(page, "key").length, 1);
  const click = await page.dispatch("click", { target: h1, clientX: 1, clientY: 1 });
  assert.ok(click.prevented, "still armed");
  assert.equal(messages(page, "pick").length, 1);
});

test("the plain picker still ends on Esc and tells the app", async () => {
  const page = fakePage();
  await page.send({ op: "pick:start" });
  await page.dispatch("keydown", { key: "Escape", ctrlKey: false, metaKey: false, altKey: false });
  assert.equal(messages(page, "cancel").length, 1);
});

test("a click on a pin marker is the marker's own, not a comment on the bridge's button", async () => {
  const page = fakePage();
  await page.send({ op: "pins", pins: [{ id: "c-1", n: 1, path: "/pricing", x: 5, y: 5, kind: "comment", title: "" }] });
  const marker = page.layer().children[0].children[0];
  marker.parentElement = page.layer();
  page.layer().parentElement = page.html;
  await page.send({ op: "pick:start", comment: true });

  const click = await page.dispatch("click", { target: marker, clientX: 5, clientY: 5 });

  assert.deepEqual(messages(page, "pick"), []);
  assert.equal(click.prevented, false, "left alone, so the marker's own handler runs");
});

test("the handshake says this bridge speaks version 4", async () => {
  const page = fakePage();
  await page.send({ op: "hello" });
  assert.equal(messages(page, "ready")[0].version, 4);
});

// --- Slice 3: click a pin to reopen its chat --------------------------------------------------

/** The `pin` posts, without the envelope every post carries. */
const pinPosts = (page) =>
  messages(page, "pin").map(({ type: _type, op: _op, target: _target, ...rest }) => rest);

test("F2.1: clicking a comment pin tells the app which pin and where it sits in the frame, and the page never sees the click", async () => {
  const page = fakePage();
  await page.send({
    op: "pins",
    pins: [{ id: "c-2", n: 2, path: "/pricing", x: 640, y: 90, kind: "comment", title: "make this bigger" }],
  });
  const dot = page.layer().children[0].children[0];
  dot.getBoundingClientRect = () => ({ left: 627, top: 77, width: 26, height: 26 });
  const seen = { prevented: false, stopped: false };

  dot.listeners.click({
    preventDefault: () => (seen.prevented = true),
    stopPropagation: () => (seen.stopped = true),
  });

  assert.deepEqual(pinPosts(page), [{ id: "c-2", cx: 640, cy: 90 }]);
  assert.deepEqual(seen, { prevented: true, stopped: true }, "no link or button under it fires: the frame does not navigate");
});

test("F2.1: the selected pin is marked, and only that one; selecting another moves the mark", async () => {
  const page = fakePage();
  const pins = (selected) => [
    { id: "c-1", n: 1, path: "/pricing", x: 5, y: 5, kind: "comment", title: "", selected: selected === 1 },
    { id: "c-2", n: 2, path: "/pricing", x: 50, y: 50, kind: "comment", title: "", selected: selected === 2 },
  ];
  const marked = () => page.layer().children.map((box) => box.children[0].attrs["data-selected"] === "true");

  await page.send({ op: "pins", pins: pins(1) });
  assert.deepEqual(marked(), [true, false]);
  await page.send({ op: "pins", pins: pins(2) });
  assert.deepEqual(marked(), [false, true]);
  await page.send({ op: "pins", pins: pins(null) });
  assert.deepEqual(marked(), [false, false]);
});

test("a review (area) pin still draws its box and posts exactly `pin` with its id, whatever else is sent", async () => {
  const page = fakePage();
  await page.send({
    op: "pins",
    pins: [{ id: "r1-1", n: 1, path: "/pricing", x: 10, y: 1800, w: 300, h: 120, title: "Hero", selected: true }],
  });
  const [area] = page.layer().children;
  assert.match(area.attrs.style, /left:10px;top:1800px;width:300px;height:120px/);
  assert.match(area.attrs.style, /border:2px solid/);
  assert.notEqual(area.children[0].attrs["data-selected"], "true", "selection is a comment-pin idea");

  area.children[0].getBoundingClientRect = () => ({ left: 1, top: 1, width: 26, height: 26 });
  area.children[0].listeners.click({ preventDefault: noop, stopPropagation: noop });

  assert.deepEqual(pinPosts(page), [{ id: "r1-1" }], "no position: a review pin posts what it always did");
});

test("F2.1: a click the app took over the page (the frame was idle) opens the pin under it, and only a pin", async () => {
  const page = fakePage();
  await page.send({
    op: "pins",
    pins: [
      { id: "c-1", n: 1, path: "/pricing", x: 100, y: 100, kind: "comment", title: "" },
      { id: "c-2", n: 2, path: "/pricing", x: 400, y: 100, kind: "comment", title: "" },
      { id: "r1-1", n: 3, path: "/pricing", x: 0, y: 0, w: 900, h: 500, title: "an area over both" },
    ],
  });
  const [one, two, area] = page.layer().children.map((box) => box.children[0]);
  area.getBoundingClientRect = () => ({ left: 0, top: 0, width: 900, height: 500 });
  one.getBoundingClientRect = () => ({ left: 87, top: 87, width: 26, height: 26 });
  two.getBoundingClientRect = () => ({ left: 387, top: 87, width: 26, height: 26 });

  await page.send({ op: "pin:at", x: 405, y: 95 });
  await page.send({ op: "pin:at", x: 250, y: 95 });
  await page.send({ op: "pin:at", x: 100, y: 200 });
  await page.send({ op: "pin:at", x: "nope", y: 95 });
  await page.send({ op: "pin:at", x: 100, y: 100 });

  assert.deepEqual(pinPosts(page), [
    { id: "c-2", cx: 400, cy: 100 },
    { id: "c-1", cx: 100, cy: 100 },
  ]);
});

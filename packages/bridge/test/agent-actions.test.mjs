/**
 * The bridge's side of `orso ctl click|hover|type`: act:find checks the element and says where it
 * is, act:do sends the events. A fake page with just enough DOM, like comment-mode.test.mjs.
 */
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import vm from "node:vm";

const noop = () => {};
const SOURCE = readFileSync(new URL("../bridge.js", import.meta.url), "utf8");
const APP = "http://127.0.0.1:7800";

class FakeEvent {
  constructor(type, init = {}) {
    Object.assign(this, init);
    this.type = type;
  }
}

function fakePage() {
  const posted = [];
  const listeners = {};
  const typed = [];
  const matches = {};
  let top = null;
  const el = (tag, { rect = { left: 100, top: 40, width: 80, height: 20 }, text = "", field = false, disabled = false, visibility = "visible" } = {}) => {
    const node = {
      visibility,
      tagName: tag.toUpperCase(),
      innerText: text,
      value: field ? "" : undefined,
      disabled,
      isConnected: true,
      isContentEditable: false,
      events: [],
      focused: false,
      getBoundingClientRect: () => ({ ...rect, right: rect.left + rect.width, bottom: rect.top + rect.height }),
      getAttribute: () => null,
      matches: (sel) => field && sel.includes("input"),
      contains: (other) => other === node,
      scrollIntoView: noop,
      focus() {
        node.focused = true;
      },
      dispatchEvent(e) {
        node.events.push(e.type);
        return true;
      },
    };
    return node;
  };
  const doc = {
    addEventListener: noop,
    removeEventListener: noop,
    documentElement: { style: {} },
    querySelectorAll(sel) {
      if (sel === "((") throw new SyntaxError("bad");
      return matches[sel] || [];
    },
    elementFromPoint: () => top,
    execCommand(cmd, _ui, text) {
      typed.push([cmd, text]);
      return true;
    },
  };
  const parent = { postMessage: (m) => posted.push(JSON.parse(JSON.stringify(m))) };
  const context = {
    __orsoAppOrigins: [APP],
    addEventListener: (type, fn) => (listeners[type] = fn),
    removeEventListener: noop,
    document: doc,
    location: { href: "http://localhost:4321/", pathname: "/" },
    parent,
    URL,
    innerWidth: 1280,
    innerHeight: 800,
    getComputedStyle: (node) => ({ visibility: node.visibility }),
    MouseEvent: FakeEvent,
    PointerEvent: FakeEvent,
    InputEvent: FakeEvent,
    Event: FakeEvent,
    setTimeout,
  };
  context.window = context;
  vm.runInNewContext(SOURCE, context);
  const send = async (data) => {
    listeners.message({ source: parent, origin: APP, data: { type: "orso:preview", ...data } });
    await new Promise((r) => setTimeout(r, 0));
    return posted.at(-1);
  };
  return {
    el,
    send,
    typed,
    put: (sel, ...els) => (matches[sel] = els),
    onTop: (node) => (top = node),
  };
}

test("act:find says where the one matching element is, and names it", async () => {
  const page = fakePage();
  const buy = page.el("button", { text: "  Buy   now " });
  page.put("#buy", buy);
  page.onTop(buy);
  const at = await page.send({ op: "act:find", id: 1, selector: "#buy", action: "click" });
  assert.deepEqual(at, { type: "orso:preview", op: "act:at", id: 1, x: 140, y: 50, element: "<button> Buy now", name: "Buy now" });
});

test("act:find refuses what a person couldn't click, saying why", async () => {
  const page = fakePage();
  const a = page.el("a");
  const b = page.el("a");
  const covered = page.el("button");
  const off = page.el("button", { disabled: true });
  const tiny = page.el("div", { rect: { left: 0, top: 0, width: 0, height: 0 } });
  const label = page.el("p");
  page.put("a", a, b);
  page.put("#covered", covered);
  page.put("#off", off);
  page.put("#tiny", tiny);
  page.put("#label", label);
  const why = async (selector, action = "click", onTop = null) => {
    page.onTop(onTop);
    return (await page.send({ op: "act:find", id: 2, selector, action })).error;
  };
  assert.match(await why("(("), /not a valid CSS selector/);
  assert.match(await why("#none"), /Nothing on the page matches/);
  assert.match(await why("a", "click", a), /2 elements match/);
  assert.match(await why("#tiny", "click", tiny), /is hidden/);
  assert.match(await why("#covered", "click", page.el("div")), /covered by <div>/);
  assert.match(await why("#off", "click", off), /is disabled/);
  assert.equal(await why("#off", "hover", off), undefined, "hovering a disabled element is fine");
  assert.match(await why("#label", "type", label), /not a text field/);
  const ghost = page.el("button", { visibility: "hidden" });
  page.put("#ghost", ghost);
  assert.match(await why("#ghost", "click", ghost), /is hidden/);
  // Refused means untouched: nothing was sent to any of them.
  for (const node of [a, b, covered, off, tiny, label, ghost]) assert.deepEqual(node.events, []);
});

test("act:do clicks the found element like a person, and hover only points at it", async () => {
  const page = fakePage();
  const buy = page.el("button");
  page.put("#buy", buy);
  page.onTop(buy);
  await page.send({ op: "act:find", id: 3, selector: "#buy", action: "click" });
  const done = await page.send({ op: "act:do", id: 3, find: 3, action: "click", x: 140, y: 50 });
  assert.deepEqual(done, { type: "orso:preview", op: "act:done", id: 3 });
  assert.deepEqual(buy.events, ["pointerover", "mouseover", "pointermove", "mousemove", "pointerdown", "mousedown", "pointerup", "mouseup", "click"]);
  assert.ok(buy.focused);

  const menu = page.el("a");
  page.put("#menu", menu);
  page.onTop(menu);
  await page.send({ op: "act:find", id: 4, selector: "#menu", action: "hover" });
  await page.send({ op: "act:do", id: 4, find: 4, action: "hover", x: 140, y: 50 });
  assert.ok(!menu.events.includes("click") && !menu.events.includes("mousedown"), menu.events.join());
  assert.ok(menu.events.includes("mouseover"));
});

test("act:do types into the field it clicked, then reports the change", async () => {
  const page = fakePage();
  const q = page.el("input", { field: true });
  page.put("input[name=q]", q);
  page.onTop(q);
  await page.send({ op: "act:find", id: 5, selector: "input[name=q]", action: "type" });
  const done = await page.send({ op: "act:do", id: 5, find: 5, action: "type", text: "hello world", x: 140, y: 50 });
  assert.deepEqual(done, { type: "orso:preview", op: "act:done", id: 5 });
  assert.deepEqual(page.typed, [["insertText", "hello world"]]);
  assert.deepEqual(q.events.slice(-2), ["click", "change"]);
});

test("act:do without a found element says so and sends nothing", async () => {
  const page = fakePage();
  const done = await page.send({ op: "act:do", id: 6, action: "click", x: 1, y: 1 });
  assert.match(done.error, /went away/);
});

test("act:find never names a field by what is typed in it, so a password can't reach the agent", async () => {
  const page = fakePage();
  const pw = page.el("input", { field: true });
  pw.value = "hunter2";
  page.put("#pw", pw);
  page.onTop(pw);
  const at = await page.send({ op: "act:find", id: 7, selector: "#pw", action: "type" });
  assert.equal(at.op, "act:at");
  assert.ok(!JSON.stringify(at).includes("hunter2"), JSON.stringify(at));
  assert.equal(at.element, "<input>");
});

test("a late act:do can't act on the element a newer act:find found", async () => {
  const page = fakePage();
  const first = page.el("button");
  const second = page.el("button");
  page.put("#first", first);
  page.put("#second", second);
  page.onTop(first);
  await page.send({ op: "act:find", id: 8, selector: "#first", action: "click" });
  page.onTop(second);
  await page.send({ op: "act:find", id: 9, selector: "#second", action: "click" });
  const late = await page.send({ op: "act:do", id: 10, find: 8, action: "click", x: 140, y: 50 });
  assert.match(late.error, /went away/);
  assert.deepEqual(second.events, []);
  const done = await page.send({ op: "act:do", id: 11, find: 9, action: "click", x: 140, y: 50 });
  assert.equal(done.error, undefined);
  assert.ok(second.events.includes("click"));
});

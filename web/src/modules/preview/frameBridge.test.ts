import { describe, expect, it } from "vitest";

import { BRIDGE_TYPE, isBridgeMessage } from "./frameBridge";

const element = {
  label: "h1#title",
  tag: '<h1 id="title">',
  selector: "body > h1",
  text: "Hello",
};

describe("isBridgeMessage", () => {
  it("accepts a picked element", () => {
    expect(isBridgeMessage({ type: "orso:preview", op: "pick", element })).toBe(true);
  });

  it("accepts a cancel", () => {
    expect(isBridgeMessage({ type: "orso:preview", op: "cancel" })).toBe(true);
    expect(isBridgeMessage({ type: "orso:preview", op: "fix", text: "Fix the title." })).toBe(true);
    expect(isBridgeMessage({ type: "orso:preview", op: "fix", text: "  " })).toBe(false);
    expect(isBridgeMessage({ type: "orso:preview", op: "fix" })).toBe(false);
  });

  it("accepts the page's own address, and only an http(s) URL", () => {
    const href = "http://127.0.0.1:56066/preview/site-1/blog/?q=1#top";
    expect(isBridgeMessage({ type: "orso:preview", op: "path", url: href })).toBe(true);
    expect(isBridgeMessage({ type: "orso:preview", op: "path" })).toBe(false);
    expect(isBridgeMessage({ type: "orso:preview", op: "path", url: "/blog/" })).toBe(false);
    expect(isBridgeMessage({ type: "orso:preview", op: "path", url: 3 })).toBe(false);
  });

  it("accepts an HTML snapshot for Page details", () => {
    const href = "http://127.0.0.1:56066/preview/site-1/";
    expect(
      isBridgeMessage({ type: "orso:preview", op: "snapshot", url: href, html: "<html></html>" }),
    ).toBe(true);
    expect(isBridgeMessage({ type: "orso:preview", op: "snapshot", url: href, html: "" })).toBe(
      false,
    );
    expect(isBridgeMessage({ type: "orso:preview", op: "snapshot", url: "/x", html: "<html></html>" })).toBe(
      false,
    );
  });

  it("rejects unrelated messages", () => {
    expect(isBridgeMessage(null)).toBe(false);
    expect(isBridgeMessage({ type: "other", op: "pick", element })).toBe(false);
    expect(isBridgeMessage({ type: "orso:preview", op: "pick" })).toBe(false);
    expect(isBridgeMessage({ type: "orso:preview", op: "pick", element: {} })).toBe(false);
    expect(
      isBridgeMessage({ type: "orso:preview", op: "pick", element: { ...element, file: 3 } }),
    ).toBe(false);
    expect(isBridgeMessage({ type: "orso:preview", op: "scroll" })).toBe(false);
  });
});

describe("isBridgeMessage: size", () => {
  it("accepts a positive finite page height and nothing else", () => {
    const size = (height: unknown) => isBridgeMessage({ type: BRIDGE_TYPE, op: "size", height });
    expect(size(3200)).toBe(true);
    expect([size(0), size(-1), size(Infinity), size(Number.NaN), size("3200")]).toEqual([false, false, false, false, false]);
  });
});

describe("isBridgeMessage: comments", () => {
  const point = { x: 120, y: 1080, cx: 120, cy: 80, fx: 0.1, fy: 0.5 };

  it("accepts a comment-mode pick with its point and page, and refuses a malformed point", () => {
    const ok = { type: "orso:preview", op: "pick", element, point, path: "/pricing" };
    expect(isBridgeMessage(ok)).toBe(true);
    expect(isBridgeMessage({ ...ok, point: { ...point, fx: "0.1" } })).toBe(false);
    expect(isBridgeMessage({ ...ok, point: { ...point, cy: Infinity } })).toBe(false);
    expect(isBridgeMessage({ ...ok, point: { ...point, cx: 1e12 } })).toBe(false);
    expect(isBridgeMessage({ ...ok, point: { x: 1 } })).toBe(false);
    expect(isBridgeMessage({ ...ok, point: null })).toBe(false);
    expect(isBridgeMessage({ ...ok, path: "pricing" })).toBe(false);
  });

  it("accepts a forwarded key only for the keys the canvas uses", () => {
    const key = (k: unknown, editable: unknown = false) => ({ type: "orso:preview", op: "key", key: k, editable });
    expect(isBridgeMessage(key("c"))).toBe(true);
    expect(isBridgeMessage(key("v", true))).toBe(true);
    expect(isBridgeMessage(key("Escape"))).toBe(true);
    expect(isBridgeMessage(key("a"))).toBe(false);
    expect(isBridgeMessage(key("c", "yes"))).toBe(false);
  });
});

describe("isBridgeMessage: pin clicks", () => {
  const pin = (extra: Record<string, unknown>) => ({ type: "orso:preview", op: "pin", ...extra });

  it("accepts a pin click with its id and, for a comment pin, where its marker is", () => {
    expect(isBridgeMessage(pin({ id: "3" }))).toBe(true);
    expect(isBridgeMessage(pin({ id: "3", cx: 640, cy: 90 }))).toBe(true);
  });

  it("refuses a click with no id, or a position that is not a sane number", () => {
    expect(isBridgeMessage(pin({}))).toBe(false);
    expect(isBridgeMessage(pin({ id: 3 }))).toBe(false);
    expect(isBridgeMessage(pin({ id: "3", cx: "640", cy: 90 }))).toBe(false);
    expect(isBridgeMessage(pin({ id: "3", cx: 640 }))).toBe(false);
    expect(isBridgeMessage(pin({ id: "3", cx: Infinity, cy: 1 }))).toBe(false);
    expect(isBridgeMessage(pin({ id: "3", cx: 1e12, cy: 1 }))).toBe(false);
  });
});

describe("isBridgeMessage: agent actions", () => {
  const msg = (op: string, rest: Record<string, unknown>) => ({ type: BRIDGE_TYPE, op, ...rest });
  it("takes where the element is, or why not", () => {
    expect(isBridgeMessage(msg("act:at", { id: 1, x: 10, y: 20, element: "<a> Blog", name: "Blog" }))).toBe(true);
    expect(isBridgeMessage(msg("act:at", { id: 1, error: "Nothing matches" }))).toBe(true);
    expect(isBridgeMessage(msg("act:done", { id: 2 }))).toBe(true);
    expect(isBridgeMessage(msg("act:done", { id: 2, error: "gone" }))).toBe(true);
  });
  it("refuses bad ids, numbers and oversized page text", () => {
    expect(isBridgeMessage(msg("act:at", { id: 0, x: 1, y: 1, element: "a", name: "a" }))).toBe(false);
    expect(isBridgeMessage(msg("act:at", { id: 1, x: NaN, y: 1, element: "a", name: "a" }))).toBe(false);
    expect(isBridgeMessage(msg("act:at", { id: 1, x: 1, y: 1, element: "a".repeat(201), name: "a" }))).toBe(false);
    expect(isBridgeMessage(msg("act:at", { id: 1, x: 1, y: 1 }))).toBe(false);
    expect(isBridgeMessage(msg("act:done", { id: 1, error: 5 }))).toBe(false);
  });
});

import { describe, expect, it } from "vitest";
import type { CanvasPin } from "./pinClient";
import { bridgePin, pinsForFrame, sessionAvailable } from "./pinState";

const pin = (number: number, over: Partial<CanvasPin> = {}): CanvasPin => ({
  number,
  path: "/pricing",
  device: "desktop",
  selector: "h1",
  fx: 0,
  fy: 0,
  x: 1,
  y: 2,
  sessionId: `s${number}`,
  note: `note ${number}`,
  createdAt: 1,
  resolved: false,
  ...over,
});

describe("F3.3: which pins a frame is sent", () => {
  it("only the pins left on that frame's device and page path, in number order", () => {
    const pins = [
      pin(1),
      pin(2, { device: "tablet" }),
      pin(3, { path: "/about" }),
      pin(4),
    ];
    expect(pinsForFrame(pins, "desktop", "/pricing").map((p) => p.number)).toEqual([1, 4]);
    expect(pinsForFrame(pins, "desktop", "/about").map((p) => p.number)).toEqual([3]);
    expect(pinsForFrame(pins, "tablet", "/pricing").map((p) => p.number)).toEqual([2]);
    expect(pinsForFrame(pins, "mobile", "/pricing")).toEqual([]);
  });

  it("treats a trailing slash on either side as the same page", () => {
    expect(pinsForFrame([pin(1, { path: "/pricing/" })], "desktop", "/pricing").map((p) => p.number)).toEqual([1]);
    expect(pinsForFrame([pin(1, { path: "/" })], "desktop", "/").map((p) => p.number)).toEqual([1]);
  });

  it("leaves resolved pins out, so the bridge's 200-pin cap can't cut open ones", () => {
    const pins = [pin(1, { resolved: true }), ...Array.from({ length: 200 }, (_, i) => pin(i + 2))];
    const sent = pinsForFrame(pins, "desktop", "/pricing");
    expect(sent).toHaveLength(200);
    expect(sent.some((p) => p.number === 1)).toBe(false);
  });

  it("F4.2: with Show resolved on, resolved pins are sent too (open ones first stay in number order)", () => {
    const pins = [pin(1, { resolved: true }), pin(2), pin(3, { resolved: true, device: "tablet" })];
    expect(pinsForFrame(pins, "desktop", "/pricing", true).map((p) => p.number)).toEqual([1, 2]);
    expect(pinsForFrame(pins, "desktop", "/pricing", false).map((p) => p.number)).toEqual([2]);
  });

  it("sends every pin of the device when the frame has not reported its page yet (the bridge keeps to its own page)", () => {
    expect(pinsForFrame([pin(1), pin(2, { path: "/about" })], "desktop", undefined).map((p) => p.number)).toEqual([1, 2]);
  });
});

describe("F4.2: how a resolved pin reaches the bridge", () => {
  it("is marked resolved so the bridge dims it, and an open pin is not", () => {
    expect(bridgePin(pin(1, { resolved: true }), false).resolved).toBe(true);
    expect(bridgePin(pin(2), false).resolved).toBe(false);
  });
});

describe("F2.3 and F2.5: whether a pin's chat is still there", () => {
  const sessions = (from: number, to: number) => Array.from({ length: to - from + 1 }, (_, i) => ({ id: `s${from + i}` }));

  it("a session in the list is available; one missing from it is orphaned", () => {
    expect(sessionAvailable(pin(2), sessions(1, 3))).toBe(true);
    expect(sessionAvailable(pin(9), sessions(1, 3))).toBe(false);
    expect(sessionAvailable(pin(1), [])).toBe(false);
  });

  it("F2.5: when a 51st chat pushes the oldest out of a 50-session history, the oldest pin is orphaned and the newest is not", () => {
    const before = sessions(1, 50);
    const after = sessions(2, 51);
    expect(sessionAvailable(pin(1), before)).toBe(true);
    expect(sessionAvailable(pin(1), after)).toBe(false);
    expect(sessionAvailable(pin(2), after)).toBe(true);
    expect(sessionAvailable(pin(51), after)).toBe(true);
  });

  it("says nothing is wrong while the history hasn't loaded", () => {
    expect(sessionAvailable(pin(1), undefined)).toBe(true);
  });
});

describe("F3.1 and F3.2: what the bridge is told so a pin can follow its element", () => {
  it("F3.1: sends the selector and the fraction of the element's box, so the bridge can put the pin on the element's new position", () => {
    const sent = bridgePin(pin(3, { selector: "body > section > h1", fx: 0.25, fy: 0.5, x: 120, y: 90 }), false);
    expect(sent).toMatchObject({ id: "3", n: 3, kind: "comment", selector: "body > section > h1", fx: 0.25, fy: 0.5 });
  });

  it("F3.2: sends the stored last point too, so the bridge can keep the pin there when the selector finds nothing", () => {
    const sent = bridgePin(pin(3, { selector: "body > gone", x: 120, y: 90 }), false);
    expect(sent).toMatchObject({ x: 120, y: 90, path: "/pricing" });
  });

  it("carries the note as the title and whether its menu is open", () => {
    expect(bridgePin(pin(4, { note: "make it bigger" }), true)).toMatchObject({ title: "make it bigger", selected: true });
    expect(bridgePin(pin(4), false).selected).toBe(false);
  });
});

import { describe, expect, it } from "vitest";
import { placeComposer } from "./composerPlacement";

const size = { width: 288, height: 170 };
const desktop = { width: 1280, height: 800 };
const mobile = { width: 390, height: 844 };

describe("placeComposer", () => {
  it("opens at the click when it fits", () => {
    expect(placeComposer({ point: { x: 100, y: 80 }, frame: desktop, size, scale: 1 })).toEqual({ left: 100, top: 80, scale: 1 });
  });

  it("flips to the left of the click near the right edge", () => {
    const p = placeComposer({ point: { x: 1200, y: 80 }, frame: desktop, size, scale: 1 });
    expect(p).toEqual({ left: 1200 - 288, top: 80, scale: 1 });
    expect(p.left + 288).toBeLessThanOrEqual(desktop.width);
  });

  it("flips above the click near the bottom edge", () => {
    const p = placeComposer({ point: { x: 100, y: 780 }, frame: desktop, size, scale: 1 });
    expect(p).toEqual({ left: 100, top: 780 - 170, scale: 1 });
  });

  it("flips both ways in the bottom-right corner", () => {
    const p = placeComposer({ point: { x: 1279, y: 799 }, frame: desktop, size, scale: 1 });
    expect(p.left + 288).toBeLessThanOrEqual(desktop.width);
    expect(p.top + 170).toBeLessThanOrEqual(desktop.height);
  });

  it("clamps when flipping would leave the frame on the other side", () => {
    // 390px wide: x=200 fits neither to the right (488) nor flipped left (-88): clamp to the frame.
    expect(placeComposer({ point: { x: 200, y: 10 }, frame: mobile, size, scale: 1 })).toEqual({ left: 0, top: 10, scale: 1 });
    expect(placeComposer({ point: { x: 380, y: 10 }, frame: mobile, size, scale: 1 }).left).toBe(92);
  });

  it("keeps a tall composer inside a short frame", () => {
    const p = placeComposer({ point: { x: 10, y: 50 }, frame: { width: 1280, height: 120 }, size, scale: 1 });
    expect(p.top).toBeGreaterThanOrEqual(0);
    expect(p.top + 170 * p.scale).toBeLessThanOrEqual(120 + 1e-9);
  });

  it("accounts for the inverse scale: zoomed out the composer is bigger in frame pixels", () => {
    // Zoom 50% → inverse 2 → 576 x 340 in frame pixels.
    const p = placeComposer({ point: { x: 1200, y: 700 }, frame: desktop, size, scale: 2 });
    expect(p).toEqual({ left: 1200 - 576, top: 700 - 340, scale: 2 });
  });

  it("shrinks to fit a frame narrower than the composer", () => {
    // Mobile at 50% zoom: 576px wide would not fit in 390.
    const p = placeComposer({ point: { x: 300, y: 100 }, frame: mobile, size, scale: 2 });
    expect(p.scale).toBeCloseTo(390 / 288, 10);
    expect(p.left).toBeCloseTo(0, 10);
    expect(p.left + 288 * p.scale).toBeLessThanOrEqual(mobile.width + 1e-9);
  });

  it("does not grow past the requested scale", () => {
    expect(placeComposer({ point: { x: 0, y: 0 }, frame: desktop, size, scale: 0.5 }).scale).toBe(0.5);
  });

  it("falls back to the click when the size is not known yet", () => {
    expect(placeComposer({ point: { x: 30, y: 40 }, frame: desktop, size: { width: 0, height: 0 }, scale: 1 })).toEqual({
      left: 30,
      top: 40,
      scale: 1,
    });
  });
});

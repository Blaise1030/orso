import { describe, expect, it } from "vitest";
import {
  LABEL_HEIGHT,
  MAX_SCALE,
  MIN_SCALE,
  fitView,
  frameBounds,
  layoutFrames,
  wheelZoomFactor,
  zoomAt,
} from "./canvas";

describe("layoutFrames", () => {
  it("lays desktop, tablet and mobile out left to right, top-aligned, without overlap", () => {
    const frames = layoutFrames();
    expect(frames.map((f) => [f.device, f.width])).toEqual([
      ["desktop", 1440],
      ["tablet", 768],
      ["mobile", 390],
    ]);
    expect(new Set(frames.map((f) => f.y))).toEqual(new Set([LABEL_HEIGHT]));
    for (let i = 1; i < frames.length; i++) {
      expect(frames[i]!.x).toBeGreaterThan(frames[i - 1]!.x + frames[i - 1]!.width);
    }
  });

  it("bounds include the labels above the frames", () => {
    const b = frameBounds(layoutFrames());
    expect(b.y).toBe(0);
    expect(b.height).toBe(LABEL_HEIGHT + 1024);
  });
});

describe("fitView", () => {
  const bounds = { x: 0, y: 0, width: 1000, height: 500 };

  it("scales the board down to fit and centres it", () => {
    const v = fitView(bounds, 600, 400, 50);
    expect(v.scale).toBe(0.5);
    expect(v.x).toBe(50);
    expect(v.y).toBe((400 - 250) / 2);
  });

  it("never zooms in past 100%", () => {
    expect(fitView(bounds, 4000, 3000).scale).toBe(1);
  });

  it("survives an empty viewport", () => {
    expect(fitView(bounds, 0, 0).scale).toBe(MIN_SCALE);
  });
});

describe("zoomAt", () => {
  it("keeps the point under the cursor in place", () => {
    const view = { x: 10, y: 20, scale: 0.5 };
    const next = zoomAt(view, 2, 110, 70);
    const worldBefore = { x: (110 - view.x) / view.scale, y: (70 - view.y) / view.scale };
    expect(worldBefore.x * next.scale + next.x).toBeCloseTo(110);
    expect(worldBefore.y * next.scale + next.y).toBeCloseTo(70);
    expect(next.scale).toBe(1);
  });

  it("clamps the zoom", () => {
    expect(zoomAt({ x: 0, y: 0, scale: 1 }, 100, 0, 0).scale).toBe(MAX_SCALE);
    expect(zoomAt({ x: 0, y: 0, scale: 1 }, 0.0001, 0, 0).scale).toBe(MIN_SCALE);
  });
});

describe("wheelZoomFactor", () => {
  it("zooms in on a negative delta and out on a positive one", () => {
    expect(wheelZoomFactor(-10, 0)).toBeGreaterThan(1);
    expect(wheelZoomFactor(10, 0)).toBeLessThan(1);
  });

  it("caps one notch of a line-mode mouse wheel", () => {
    expect(wheelZoomFactor(5, 1)).toBeCloseTo(Math.exp(-0.5));
  });
});

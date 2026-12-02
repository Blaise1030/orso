import { describe, expect, it } from "vitest";
import { FAB_MARGIN, FAB_SIZE, fabBox, panelBox, snap } from "./fabPosition";

const W = 1200;
const H = 800;

describe("fab position", () => {
  it("snaps a dropped button to the nearest edge, keeping how far along it was", () => {
    expect(snap(20, 400, W, H).edge).toBe("left");
    expect(snap(1190, 400, W, H)).toMatchObject({ edge: "right" });
    expect(snap(600, 5, W, H).edge).toBe("top");
    const bottom = snap(600, 790, W, H);
    expect(bottom.edge).toBe("bottom");
    expect(bottom.along).toBeCloseTo(0.5, 1);
  });

  it("places the button inside the margin on its edge", () => {
    expect(fabBox({ edge: "right", along: 1 }, W, H)).toEqual({ x: W - FAB_MARGIN - FAB_SIZE, y: H - FAB_MARGIN - FAB_SIZE });
    expect(fabBox({ edge: "top", along: 0 }, W, H)).toEqual({ x: FAB_MARGIN, y: FAB_MARGIN });
  });

  it("opens the panel beside the button, on the inside of its edge, kept on screen", () => {
    const right = panelBox({ edge: "right", along: 1 }, W, H);
    expect(right.x + right.width).toBeLessThan(W - FAB_MARGIN - FAB_SIZE);
    expect(right.y + right.height).toBeLessThanOrEqual(H - FAB_MARGIN);
    const left = panelBox({ edge: "left", along: 0 }, W, H);
    expect(left.x).toBeGreaterThan(FAB_MARGIN + FAB_SIZE);
    expect(left.y).toBe(FAB_MARGIN);
    const bottom = panelBox({ edge: "bottom", along: 0.5 }, W, H);
    expect(bottom.y + bottom.height).toBeLessThan(H - FAB_MARGIN - FAB_SIZE);
    expect(bottom.x + bottom.width / 2).toBeCloseTo(W / 2, 0);
  });
});

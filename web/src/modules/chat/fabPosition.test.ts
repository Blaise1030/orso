// @vitest-environment happy-dom
import { beforeEach, describe, expect, it } from "vitest";
import { DEFAULT_FAB, FAB_KEY, FAB_MARGIN, nudge, place, readFab, writeFab } from "./fabPosition";

const area = { left: 100, top: 50, width: 1200, height: 800 };
const card = (x: number, y: number) => ({ left: area.left + x, top: area.top + y, width: 480, height: 100 });

describe("floating assistant position", () => {
  beforeEach(() => localStorage.clear());

  it("stays where it is put, away from the edges too", () => {
    expect(place(card(360, 350), area)).toEqual({ x: 0.5, y: 0.5 });
    expect(place(card(188, 183), area)).toEqual({ x: 0.25, y: 0.25 });
  });

  it("is kept inside the margins, also when the card fills the area", () => {
    expect(place(card(-50, 900), area)).toEqual({ x: 0, y: 1 });
    expect(place({ ...area, height: area.height - FAB_MARGIN }, area).y).toBe(0);
  });

  it("moves a step at a time from the keyboard", () => {
    expect(nudge({ x: 0.5, y: 1 }, -1, 1)).toEqual({ x: 0.4, y: 1 });
  });

  it("is remembered, and starts over from a position saved the old way", () => {
    writeFab({ x: 0.3, y: 0.7 });
    expect(readFab()).toEqual({ x: 0.3, y: 0.7 });
    localStorage.setItem(FAB_KEY, JSON.stringify({ edge: "left", along: 0.5 }));
    expect(readFab()).toEqual(DEFAULT_FAB);
  });
});

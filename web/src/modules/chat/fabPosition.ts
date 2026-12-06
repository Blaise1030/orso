import { readPref, writePref } from "@orso/utils";

/**
 * Where the assistant button sits: on one edge of the workspace, a fraction of the way along it.
 * Dragging it anywhere snaps it back to the nearest edge, like a chat head.
 */
export type Edge = "left" | "right" | "top" | "bottom";
export interface FabPosition { edge: Edge; along: number }

export const FAB_KEY = "orso.chat.fab";
export const FAB_SIZE = 36;
export const FAB_MARGIN = 16;
const GAP = 10;
const PANEL_W = 384;
const PANEL_H = 640;

/** Bottom-right corner. */
export const DEFAULT_FAB: FabPosition = { edge: "right", along: 1 };

export function readFab(): FabPosition {
  try {
    const v = JSON.parse(readPref(FAB_KEY) ?? "null") as Partial<FabPosition> | null;
    if (v && ["left", "right", "top", "bottom"].includes(v.edge as string) && typeof v.along === "number") {
      return { edge: v.edge as Edge, along: Math.min(1, Math.max(0, v.along)) };
    }
  } catch { /* fall through */ }
  return DEFAULT_FAB;
}

export function writeFab(p: FabPosition) { writePref(FAB_KEY, JSON.stringify(p)); }

const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v));

/** The button's top-left corner inside a `w`×`h` area. */
export function fabBox(p: FabPosition, w: number, h: number): { x: number; y: number } {
  const lo = FAB_MARGIN;
  const maxX = Math.max(lo, w - FAB_MARGIN - FAB_SIZE);
  const maxY = Math.max(lo, h - FAB_MARGIN - FAB_SIZE);
  switch (p.edge) {
    case "left": return { x: lo, y: lo + p.along * (maxY - lo) };
    case "right": return { x: maxX, y: lo + p.along * (maxY - lo) };
    case "top": return { x: lo + p.along * (maxX - lo), y: lo };
    case "bottom": return { x: lo + p.along * (maxX - lo), y: maxY };
  }
}

/** The nearest edge to a point (the button's centre when dropped), and how far along it. */
export function snap(cx: number, cy: number, w: number, h: number): FabPosition {
  const d = { left: cx, right: w - cx, top: cy, bottom: h - cy };
  const edge = (Object.keys(d) as Edge[]).reduce((a, b) => (d[b] < d[a] ? b : a));
  const lo = FAB_MARGIN + FAB_SIZE / 2;
  const frac = (v: number, len: number) => (len - 2 * lo <= 0 ? 0 : clamp((v - lo) / (len - 2 * lo), 0, 1));
  return { edge, along: edge === "left" || edge === "right" ? frac(cy, h) : frac(cx, w) };
}

/**
 * The panel's box: beside the button, on the inside of its edge, centred on it along the edge
 * and kept inside the area. `origin` is the CSS transform origin, so it grows out of the button.
 */
export function panelBox(p: FabPosition, w: number, h: number) {
  const fab = fabBox(p, w, h);
  const m = FAB_MARGIN;
  const width = Math.max(0, Math.min(PANEL_W, w - 2 * m));
  const vertical = p.edge === "left" || p.edge === "right";
  const height = Math.max(0, Math.min(PANEL_H, h - 2 * m - (vertical ? 0 : FAB_SIZE + GAP)));
  const cx = fab.x + FAB_SIZE / 2;
  const cy = fab.y + FAB_SIZE / 2;
  const fitX = (x: number) => clamp(x, m, Math.max(m, w - m - width));
  const fitY = (y: number) => clamp(y, m, Math.max(m, h - m - height));
  let x: number;
  let y: number;
  if (p.edge === "right") { x = fitX(fab.x - GAP - width); y = fitY(cy - height / 2); }
  else if (p.edge === "left") { x = fitX(fab.x + FAB_SIZE + GAP); y = fitY(cy - height / 2); }
  else if (p.edge === "bottom") { y = fitY(fab.y - GAP - height); x = fitX(cx - width / 2); }
  else { y = fitY(fab.y + FAB_SIZE + GAP); x = fitX(cx - width / 2); }
  return { x, y, width, height, origin: `${cx - x}px ${cy - y}px` };
}

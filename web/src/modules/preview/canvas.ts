import type { Device } from "@/components/ui/browser-frame";

/**
 * Canvas mode: the current page laid out once per device on a pannable, zoomable board.
 * Pure geometry only; the component owns events and the DOM.
 */

/** Where the board is: screen = world * scale + (x, y). */
export interface CanvasView {
  x: number;
  y: number;
  scale: number;
}

export interface CanvasFrame {
  device: Device;
  label: string;
  width: number;
  height: number;
  /** Top-left of the frame (below its label) in world px. */
  x: number;
  y: number;
}

export const MIN_SCALE = 0.05;
export const MAX_SCALE = 2;
/** Space above each frame for its label, in world px. */
export const LABEL_HEIGHT = 36;
const GAP = 120;

const SIZES: { device: Device; label: string; width: number; height: number }[] = [
  { device: "desktop", label: "Desktop", width: 1440, height: 900 },
  { device: "tablet", label: "Tablet", width: 768, height: 1024 },
  { device: "mobile", label: "Mobile", width: 390, height: 844 },
];

/** The device frames in one top-aligned row, left to right. */
export function layoutFrames(): CanvasFrame[] {
  let x = 0;
  return SIZES.map((size) => {
    const frame = { ...size, x, y: LABEL_HEIGHT };
    x += size.width + GAP;
    return frame;
  });
}

/** The box around every frame and its label, in world px. */
export function frameBounds(frames: CanvasFrame[]) {
  const right = Math.max(...frames.map((f) => f.x + f.width));
  const bottom = Math.max(...frames.map((f) => f.y + f.height));
  const left = Math.min(...frames.map((f) => f.x));
  const top = Math.min(...frames.map((f) => f.y - LABEL_HEIGHT));
  return { x: left, y: top, width: right - left, height: bottom - top };
}

export const clampScale = (scale: number) => Math.min(MAX_SCALE, Math.max(MIN_SCALE, scale));

/** The view that shows `bounds` whole and centred in the viewport, never zoomed past 100%. */
export function fitView(
  bounds: { x: number; y: number; width: number; height: number },
  viewportWidth: number,
  viewportHeight: number,
  padding = 48,
): CanvasView {
  const w = Math.max(1, viewportWidth - padding * 2);
  const h = Math.max(1, viewportHeight - padding * 2);
  const scale = clampScale(Math.min(1, w / bounds.width, h / bounds.height));
  return {
    scale,
    x: (viewportWidth - bounds.width * scale) / 2 - bounds.x * scale,
    y: (viewportHeight - bounds.height * scale) / 2 - bounds.y * scale,
  };
}

/** Zoom by `factor`, keeping the world point under the screen point (px, py) where it is. */
export function zoomAt(view: CanvasView, factor: number, px: number, py: number): CanvasView {
  const scale = clampScale(view.scale * factor);
  const k = scale / view.scale;
  return { scale, x: px - (px - view.x) * k, y: py - (py - view.y) * k };
}

/** Wheel delta to a zoom factor: smooth for trackpad pinches, a fixed step for mouse wheels. */
export function wheelZoomFactor(deltaY: number, deltaMode: number): number {
  const px = deltaMode === 1 ? deltaY * 16 : deltaY;
  return Math.exp(-Math.max(-50, Math.min(50, px)) * 0.01);
}

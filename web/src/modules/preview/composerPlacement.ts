/** A width and height, in the unit the caller works in. */
interface Size {
  width: number;
  height: number;
}

export interface ComposerPlacementInput {
  /** The click, in the frame's own pixels (the frame box's top-left is 0,0). */
  point: { x: number; y: number };
  /** The frame's box in the same pixels (world pixels: the board's zoom is not applied). */
  frame: Size;
  /** The composer's layout size at scale 1. */
  size: Size;
  /** The scale that keeps the composer one size on screen: 1 / the board's zoom. */
  scale: number;
}

export interface ComposerPlacement {
  /** Top-left corner inside the frame's box. */
  left: number;
  top: number;
  /** The scale to draw at: `scale`, or less when even that would be wider or taller than the frame. */
  scale: number;
}

/**
 * Where to draw the comment composer so it stays inside the frame it was opened on. It opens at
 * the click, flips to the left of the click (and above it) when it would run past the right (or
 * bottom) edge, and is clamped to the frame. When the frame is too small for the composer at the
 * scale that keeps it readable (a narrow Mobile frame at low zoom), the composer shrinks to fit
 * rather than spill onto the next frame.
 */
export function placeComposer({ point, frame, size, scale }: ComposerPlacementInput): ComposerPlacement {
  const fit = Math.min(scale, size.width > 0 ? frame.width / size.width : scale, size.height > 0 ? frame.height / size.height : scale);
  const s = fit > 0 ? fit : scale;
  const width = size.width * s;
  const height = size.height * s;
  const left = point.x + width > frame.width ? point.x - width : point.x;
  const top = point.y + height > frame.height ? point.y - height : point.y;
  return {
    left: Math.max(0, Math.min(left, frame.width - width)),
    top: Math.max(0, Math.min(top, frame.height - height)),
    scale: s,
  };
}

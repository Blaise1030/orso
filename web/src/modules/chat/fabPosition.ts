import { readPref, writePref } from "@orso/utils";

/**
 * Where the floating assistant sits, as fractions of the free space around it: 0 is left/top, 1 is
 * right/bottom. Used for both the offset and the card's own size, so a card of any height, in a
 * window of any size, stays inside the workspace.
 */
export interface FabPosition { x: number; y: number }

export const FAB_KEY = "orso.chat.fab";
/** Space kept between the card and the workspace's edges. */
export const FAB_MARGIN = 16;

/** Bottom-right corner. */
export const DEFAULT_FAB: FabPosition = { x: 1, y: 1 };

const clamp = (v: number) => Math.min(1, Math.max(0, v));

export function readFab(): FabPosition {
  try {
    const v = JSON.parse(readPref(FAB_KEY) ?? "null") as Partial<FabPosition> | null;
    if (typeof v?.x === "number" && typeof v.y === "number") return { x: clamp(v.x), y: clamp(v.y) };
  } catch { /* fall through */ }
  return DEFAULT_FAB;
}

export function writeFab(p: FabPosition) { writePref(FAB_KEY, JSON.stringify(p)); }

interface Box { left: number; top: number; width: number; height: number }

/** The position of a card at this place in the area, kept inside its margins. */
export function place(card: Box, area: Box): FabPosition {
  const frac = (at: number, free: number) => (free <= 0 ? 0 : clamp(at / free));
  return {
    x: frac(card.left - area.left - FAB_MARGIN, area.width - 2 * FAB_MARGIN - card.width),
    y: frac(card.top - area.top - FAB_MARGIN, area.height - 2 * FAB_MARGIN - card.height),
  };
}

/** Moved a step in a direction (-1, 0 or 1 each way), for the arrow keys. */
export function nudge(p: FabPosition, dx: number, dy: number): FabPosition {
  return { x: clamp(p.x + dx * 0.1), y: clamp(p.y + dy * 0.1) };
}

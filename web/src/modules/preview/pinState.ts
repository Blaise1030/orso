import type { Device } from "@/components/ui/browser-frame";
import type { CanvasPin } from "./pinClient";

const samePage = (a: string, b: string) => (a.replace(/\/+$/, "") || "/") === (b.replace(/\/+$/, "") || "/");

/**
 * The pins to send one frame: those left on that device and that page path, still open, and the
 * resolved ones too only while "Show resolved" is on. The bridge draws at most 200, so with the
 * toggle off a frame is never sent pins of another page, nor resolved ones that could push open
 * pins out (with it on, open and resolved pins share the 200). `path` is the
 * page the frame reported; before it has, the device's pins are all sent and the bridge keeps to
 * the page it is on.
 */
export function pinsForFrame(pins: readonly CanvasPin[], device: Device, path: string | undefined, showResolved = false): CanvasPin[] {
  return pins.filter((p) => p.device === device && (showResolved || !p.resolved) && (path === undefined || samePage(p.path, path)));
}

/**
 * One pin as the bridge draws it. It gets the element the pin was left on (`selector`) and where
 * in its box (`fx`, `fy`), so the pin follows the element after the page changes, and the point it
 * was left at (`x`, `y`), where the bridge keeps it when the selector finds nothing. That point is
 * the one stored with the comment and is never updated.
 */
export function bridgePin(p: CanvasPin, selected: boolean) {
  return {
    id: String(p.number),
    n: p.number,
    path: p.path,
    x: p.x,
    y: p.y,
    kind: "comment" as const,
    title: p.note,
    selected,
    /** The bridge draws a resolved pin dimmed. */
    resolved: p.resolved,
    selector: p.selector,
    fx: p.fx,
    fy: p.fy,
  };
}

/**
 * Whether a pin's chat session is still in the project's chat history. The daemon keeps the 50
 * newest sessions, so an old pin's chat can drop out of it. While the history hasn't loaded
 * nothing is known, so the session counts as there.
 */
export function sessionAvailable(pin: Pick<CanvasPin, "sessionId">, sessions: readonly { id: string }[] | undefined): boolean {
  return !sessions || sessions.some((s) => s.id === pin.sessionId);
}

/** What the pin menu needs to draw. */
export interface PinMenuView {
  number: number;
  device: Device;
  /** The pin's marker, in its frame's px. */
  cx: number;
  cy: number;
  note: string;
  /** The pin's chat has dropped out of history. */
  orphaned: boolean;
  error: string | null;
  deleting: boolean;
  /** The pin is resolved: the menu offers Reopen instead of Resolve. */
  resolved: boolean;
  /** A resolve or reopen is in flight. */
  resolving: boolean;
}

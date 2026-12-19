import type { PickedElement } from "./elementPicker";
import type { PageError } from "./pageErrors";

/** Tag on every `postMessage` between the app and the injected preview bridge. */
export const BRIDGE_TYPE = "orso:preview";

/**
 * Where a comment-mode click landed: page px (`x`, `y`, scroll included), the frame's viewport
 * px (`cx`, `cy`, where the composer opens), and fractions (0 to 1) of the element's box.
 */
export interface PickPoint {
  x: number;
  y: number;
  cx: number;
  cy: number;
  fx: number;
  fy: number;
}

/** The keys the bridge forwards from the page, which the app can't hear (it is cross-origin). */
export type BridgeKey = "c" | "v" | "Escape";

/** Messages the bridge in the framed page sends back to the app. */
export type BridgeMessage =
  | { type: typeof BRIDGE_TYPE; op: "ready"; version: number; capture: boolean }
  /**
   * `element.screenshot`, when present, is a PNG data URL the page took of the element. Comment
   * mode adds where the click landed and the page it was on.
   */
  | { type: typeof BRIDGE_TYPE; op: "pick"; element: PickedElement; point?: PickPoint; path?: string; shot?: number }
  /** The picture of the pick numbered `id` (`shot` on its `pick`), sent once the page took it. */
  | { type: typeof BRIDGE_TYPE; op: "pick-shot"; id: number; screenshot: string }
  /** A shortcut key pressed inside the page, and whether focus was in a field there. */
  | { type: typeof BRIDGE_TYPE; op: "key"; key: BridgeKey; editable: boolean }
  /** A ⌘/Ctrl key pressed inside the frame, so an app shortcut still works while the page has focus. */
  | { type: typeof BRIDGE_TYPE; op: "shortcut"; key: string; code: string; metaKey: boolean; ctrlKey: boolean; altKey: boolean; shiftKey: boolean }
  /**
   * A pin in the page was clicked. A canvas comment pin also says where its marker is in the
   * frame (`cx`, `cy`, the frame's viewport px); a review pin sends only its id.
   */
  | { type: typeof BRIDGE_TYPE; op: "pin"; id: string; cx?: number; cy?: number }
  | { type: typeof BRIDGE_TYPE; op: "cancel" }
  | { type: typeof BRIDGE_TYPE; op: "path"; url: string }
  | { type: typeof BRIDGE_TYPE; op: "fix"; text: string }
  | { type: typeof BRIDGE_TYPE; op: "snapshot"; url: string; html: string }
  | { type: typeof BRIDGE_TYPE; op: "error"; error: PageError }
  | { type: typeof BRIDGE_TYPE; op: "error-cleared" }
  /** Full-page mode (the canvas): the page's whole height in CSS px. */
  | { type: typeof BRIDGE_TYPE; op: "size"; height: number }
  /**
   * The element an agent action (`act:find`) names, scrolled into view: where its centre is in
   * the frame's viewport px, and how to describe it; or why it can't be used.
   */
  | { type: typeof BRIDGE_TYPE; op: "act:at"; id: number; x: number; y: number; element: string; name: string }
  | { type: typeof BRIDGE_TYPE; op: "act:at"; id: number; error: string }
  /** The action's input landed (`act:do`), or why it didn't. */
  | { type: typeof BRIDGE_TYPE; op: "act:done"; id: number; error?: string };

const isString = (value: unknown): value is string => typeof value === "string";
const optionalString = (value: unknown) => value === undefined || isString(value);
const PNG_DATA_URL = /^data:image\/png;base64,[A-Za-z0-9+/=]+$/;

/**
 * Narrow an untrusted `MessageEvent.data` to a bridge message. Callers must also check the
 * event's `source` and `origin`: this only checks the shape.
 */
export function isBridgeMessage(data: unknown): data is BridgeMessage {
  if (!data || typeof data !== "object") return false;
  const message = data as Record<string, unknown>;
  if (message.type !== BRIDGE_TYPE) return false;
  if (message.op === "cancel" || message.op === "error-cleared") return true;
  if (message.op === "ready") return typeof message.version === "number";
  if (message.op === "key") {
    return (message.key === "c" || message.key === "v" || message.key === "Escape") && typeof message.editable === "boolean";
  }
  if (message.op === "shortcut") {
    return (
      isString(message.key) && isString(message.code) &&
      ["metaKey", "ctrlKey", "altKey", "shiftKey"].every((k) => typeof message[k] === "boolean")
    );
  }
  if (message.op === "pin") {
    const sane = (n: unknown) => typeof n === "number" && Number.isFinite(n) && Math.abs(n) <= 1e7;
    const positioned = message.cx !== undefined || message.cy !== undefined;
    return isString(message.id) && (!positioned || (sane(message.cx) && sane(message.cy)));
  }
  if (message.op === "size") {
    return typeof message.height === "number" && Number.isFinite(message.height) && message.height > 0;
  }
  // The page's own address; only its path survives `framePath`, so no origin is trusted.
  if (message.op === "path") return isString(message.url) && /^https?:\/\//i.test(message.url);
  // Cross-origin page HTML for Page details (parent runs readPageMeta / auditPage).
  if (message.op === "snapshot") {
    return (
      isString(message.url) &&
      /^https?:\/\//i.test(message.url) &&
      isString(message.html) &&
      message.html.length > 0
    );
  }
  // Preview-checks "Fix this" — plain-language prompt for the agent outbox.
  if (message.op === "fix") return isString(message.text) && message.text.trim().length > 0;
  if (message.op === "error") {
    const error = message.error as Record<string, unknown> | null;
    return (
      !!error &&
      (error.kind === "build" || error.kind === "runtime") &&
      isString(error.message) &&
      optionalString(error.file) &&
      optionalString(error.stack) &&
      optionalString(error.hint)
    );
  }
  const shotId = (n: unknown) => typeof n === "number" && Number.isInteger(n) && n > 0;
  // Agent actions: text from the page is only shown and handed to the agent (tidied by the daemon), capped here.
  const short = (v: unknown, max: number) => isString(v) && v.length <= max;
  if (message.op === "act:at") {
    if (!shotId(message.id)) return false;
    if (message.error !== undefined) return short(message.error, 1000);
    const sane = (n: unknown) => typeof n === "number" && Number.isFinite(n) && Math.abs(n) <= 1e7;
    return sane(message.x) && sane(message.y) && short(message.element, 200) && short(message.name, 200);
  }
  if (message.op === "act:done") return shotId(message.id) && (message.error === undefined || short(message.error, 1000));
  if (message.op === "pick-shot") return shotId(message.id) && isString(message.screenshot) && PNG_DATA_URL.test(message.screenshot);
  if (message.op !== "pick") return false;
  if (message.shot !== undefined && !shotId(message.shot)) return false;
  const element = message.element as Record<string, unknown> | null;
  const point = message.point as Record<string, unknown> | undefined;
  if (point !== undefined) {
    const numbers = ["x", "y", "cx", "cy", "fx", "fy"];
    if (!point || !numbers.every((k) => typeof point[k] === "number" && Number.isFinite(point[k] as number) && Math.abs(point[k] as number) <= 1e7)) return false;
  }
  if (!(message.path === undefined || (isString(message.path) && message.path.startsWith("/")))) return false;
  return (
    !!element &&
    isString(element.label) &&
    isString(element.tag) &&
    isString(element.selector) &&
    isString(element.text) &&
    optionalString(element.file) &&
    optionalString(element.loc) &&
    (element.screenshot === undefined ||
      (isString(element.screenshot) && PNG_DATA_URL.test(element.screenshot)))
  );
}

/** A PNG data URL (from the bridge's self-capture) as a Blob; null when it isn't one. */
export function dataUrlToBlob(dataUrl: string): Blob | null {
  if (!PNG_DATA_URL.test(dataUrl)) return null;
  try {
    const bytes = atob(dataUrl.slice(dataUrl.indexOf(",") + 1));
    const out = new Uint8Array(bytes.length);
    for (let i = 0; i < bytes.length; i++) out[i] = bytes.charCodeAt(i);
    return new Blob([out], { type: "image/png" });
  } catch {
    return null;
  }
}

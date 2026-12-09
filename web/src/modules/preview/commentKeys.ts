/** What a key press means for the comment tool. Pure, so the app's own keys and the keys the
 *  bridge forwards from the page go through one rule. */
export interface KeyInput {
  key: string;
  /** Focus is in a field (an input, the chat, the page's own): typing is just typing. */
  editable: boolean;
  ctrlKey: boolean;
  metaKey: boolean;
  altKey: boolean;
}

export type CommentKeyAction = "on" | "off" | null;

/** `C` turns the tool on; `V` and `Esc` turn it off. Nothing while typing or with a modifier. */
export function commentKeyAction(input: KeyInput): CommentKeyAction {
  if (input.editable || input.ctrlKey || input.metaKey || input.altKey) return null;
  switch (input.key) {
    case "c":
    case "C":
      return "on";
    case "v":
    case "V":
    case "Escape":
      return "off";
    default:
      return null;
  }
}

/** Whether a key press landed in something you type into. */
export function isEditableTarget(target: EventTarget | null): boolean {
  const el = target as HTMLElement | null;
  if (!el || typeof el.tagName !== "string") return false;
  if (["INPUT", "TEXTAREA", "SELECT"].includes(el.tagName)) return true;
  return el.isContentEditable === true || el.getAttribute?.("contenteditable") === "true";
}

import { isMacPlatform } from "@/lib/desktop";
import { ACTIONS, bindingFor, clearBinding, resetBinding, setBinding, type ActionId } from "@/lib/keybindings";
import { canonicalBinding, refusalOf } from "@/lib/keybindingOverrides";

/**
 * The editing logic behind Settings → Keybindings: what a key press means while recording, which
 * action already holds a key, and how Change, Replace and Reset update the registry. No DOM and
 * no component state, so each rule can be tested on its own.
 */

export type RecordResult =
  | { kind: "key"; key: string }
  | { kind: "cancel" }
  | { kind: "ignore" }
  | { kind: "refused"; reason: string };

const MODIFIER_KEYS = new Set(["Shift", "Control", "Alt", "Meta", "AltGraph", "CapsLock", "Fn", "OS"]);
const PUNCTUATION = /^[,./;'[\]\\\-=`]$/;

/** The key's own name in a binding: a letter or digit by its physical key, punctuation by its character; `null` when it has none. */
function keyToken(e: KeyboardEvent): string | null {
  const letter = /^Key([A-Z])$/.exec(e.code);
  if (letter) return letter[1]!;
  const digit = /^Digit([0-9])$/.exec(e.code);
  if (digit) return digit[1]!;
  return PUNCTUATION.test(e.key) ? e.key : null;
}

/** What one key press means while a key is being recorded. */
export function recordKey(e: KeyboardEvent, mac: boolean = isMacPlatform()): RecordResult {
  // A held key repeats and an input method is composing: neither is a choice.
  if (e.repeat || e.isComposing || e.keyCode === 229) return { kind: "ignore" };
  if (MODIFIER_KEYS.has(e.key)) return { kind: "ignore" };
  const bare = !e.metaKey && !e.ctrlKey && !e.altKey && !e.shiftKey;
  if (e.key === "Escape" && bare) return { kind: "cancel" };

  const mod = mac ? e.metaKey : e.ctrlKey;
  const ctrl = mac && e.ctrlKey;
  if (!mac && e.metaKey) return { kind: "refused", reason: "The Windows key can't be part of a shortcut." };

  // Fixed keys: Mod+Enter sends, Alt+↑/↓ reorders a list.
  if (e.key === "Enter" && mod) return { kind: "refused", reason: "That key is reserved: Enter sends." };
  if ((e.key === "ArrowUp" || e.key === "ArrowDown") && e.altKey) {
    return { kind: "refused", reason: "That key is reserved for reordering lists." };
  }

  const token = keyToken(e);
  if (!token) return { kind: "refused", reason: "That key can't be used for a shortcut." };
  const key = [mod ? "Mod" : "", ctrl ? "Ctrl" : "", e.altKey ? "Alt" : "", e.shiftKey ? "Shift" : "", token]
    .filter(Boolean)
    .join("+");
  const reason = refusalOf(key, mac);
  return reason ? { kind: "refused", reason } : { kind: "key", key };
}

/** An action that holds the key someone else wants: Replace takes it, Cancel leaves it. */
export interface Conflict {
  other: ActionId;
  key: string;
}

function holderOf(id: ActionId, key: string, mac: boolean): ActionId | null {
  const want = canonicalBinding(key, mac);
  if (want === null) return null;
  for (const action of ACTIONS) {
    if (action.id === id) continue;
    const held = bindingFor(action.id);
    if (held !== null && canonicalBinding(held, mac) === want) return action.id;
  }
  return null;
}

function assign(id: ActionId, key: string): void {
  if (key === ACTIONS.find((a) => a.id === id)!.defaultKey) resetBinding(id);
  else setBinding(id, key);
}

/** Gives `id` the key when nobody holds it; otherwise changes nothing and names the holder. */
export function requestBinding(id: ActionId, key: string, mac: boolean = isMacPlatform()): Conflict | null {
  const other = holderOf(id, key, mac);
  if (other) return { other, key };
  assign(id, key);
  return null;
}

/** Brings an action's default back, asking first when another action holds that key. */
export function requestReset(id: ActionId, mac: boolean = isMacPlatform()): Conflict | null {
  return requestBinding(id, ACTIONS.find((a) => a.id === id)!.defaultKey, mac);
}

/** Replace: `id` takes the key and the action that held it has none. */
export function confirmBinding(id: ActionId, key: string, other: ActionId): void {
  clearBinding(other);
  assign(id, key);
}

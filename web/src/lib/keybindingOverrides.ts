import { readPref, writePref } from "@orso/utils";
import { watch } from "vue";
import { isMacPlatform } from "./desktop";
import { ACTIONS, bindingFor, clearBinding, parseBinding, resetOverrides, setBinding, type ActionId } from "./keybindings";

/**
 * The bindings the designer chose in Settings, as they are kept: a map of action id → key string,
 * or `null` for no key. This file reads and checks that map and keeps a copy in local storage, so a
 * key works from the first paint. The registry (`keybindings.ts`) holds the bindings in memory.
 */

export type Overrides = Partial<Record<ActionId, string | null>>;

export const KEYBINDINGS_KEY = "orso.keybindings";

/** Mod plus one of these is the platform's own app-menu or editing key. */
const RESERVED_LETTERS = new Set(["Q", "W", "H", "M", "C", "V", "X", "Z", "A"]);

/** Why a key can't be a binding, in words for the designer; `null` when it can. */
export function refusalOf(key: string, mac: boolean = isMacPlatform()): string | null {
  const b = parseBinding(key);
  if (!b) return "That isn't a key we can use.";
  if (!b.mod && !b.ctrl && !b.alt) {
    return mac ? "Include ⌘, ⌃ or ⌥, so it doesn't fire while you type." : "Include Ctrl or Alt, so it doesn't fire while you type.";
  }
  if (b.mod && !b.ctrl && !b.alt && !b.shift && RESERVED_LETTERS.has(b.key)) {
    return "That key is reserved for the app menu and editing.";
  }
  return null;
}

/** A key in one spelling, so two strings for the same press compare equal (off a Mac, Mod is Ctrl). */
export function canonicalBinding(key: string, mac: boolean = isMacPlatform()): string | null {
  const b = parseBinding(key);
  if (!b) return null;
  const ctrl = b.ctrl || (b.mod && !mac);
  const mod = b.mod && mac;
  return [ctrl ? "Ctrl" : "", b.alt ? "Alt" : "", b.shift ? "Shift" : "", mod ? "Mod" : "", b.key].filter(Boolean).join("+");
}

/**
 * Reads saved overrides, dropping what is no longer valid: an unknown action, a value that isn't a
 * key string or null, an unreadable or refused key. When two saved actions hold one key, the one
 * earlier in the action table keeps it and the other has none.
 */
export function sanitizeOverrides(saved: unknown, mac: boolean = isMacPlatform()): Overrides {
  const out: Overrides = {};
  if (typeof saved !== "object" || saved === null || Array.isArray(saved)) return out;
  const map = saved as Record<string, unknown>;
  const taken = new Set<string>();
  for (const { id } of ACTIONS) {
    if (!Object.hasOwn(map, id)) continue;
    const value = map[id];
    if (value === null) {
      out[id] = null;
      continue;
    }
    if (typeof value !== "string" || refusalOf(value, mac) !== null) continue;
    const canonical = canonicalBinding(value, mac)!;
    if (taken.has(canonical)) {
      out[id] = null;
      continue;
    }
    taken.add(canonical);
    out[id] = value;
  }
  return out;
}

/** The registry's bindings that differ from their defaults: what is worth keeping. */
export function currentOverrides(): Overrides {
  const out: Overrides = {};
  for (const { id, defaultKey } of ACTIONS) {
    const now = bindingFor(id);
    if (now !== defaultKey) out[id] = now;
  }
  return out;
}

function readLocal(): unknown {
  try {
    return JSON.parse(readPref(KEYBINDINGS_KEY) ?? "null");
  } catch {
    // A bad value: nothing saved.
    return null;
  }
}

/** Puts overrides into the registry, replacing what it holds. */
export function applyOverrides(overrides: Overrides): void {
  resetOverrides();
  for (const { id } of ACTIONS) {
    const value = overrides[id];
    if (value === undefined) continue;
    if (value === null) clearBinding(id);
    else setBinding(id, value);
  }
}

let keeping = false;

/**
 * Read the local copy into the registry, then keep it up to date: every change to a binding is
 * written to local storage as it happens. Call once at start, before the first paint.
 */
export function loadKeybindingOverrides(): void {
  applyOverrides(sanitizeOverrides(readLocal()));
  if (keeping) return;
  keeping = true;
  watch(
    () => JSON.stringify(currentOverrides()),
    (json) => writePref(KEYBINDINGS_KEY, json),
    // Written in the same tick as the change, so a reload straight after still reads it.
    { flush: "sync" },
  );
}

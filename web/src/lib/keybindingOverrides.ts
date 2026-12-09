import { readPref, writePref } from "@orso/utils";
import { watch } from "vue";
import { isMacPlatform } from "./desktop";
import { ACTIONS, bindingFor, clearBinding, parseBinding, resetOverrides, setBinding, type ActionId } from "./keybindings";
import { toast } from "./toast";

/**
 * The bindings the designer chose in Settings, as they are kept: a map of action id → key string,
 * or `null` for no key. This file reads and checks that map and keeps a copy in local storage, so a
 * key works from the first paint, and in the daemon, which is where they survive a desktop relaunch
 * (the UI's origin, and with it local storage, changes every launch). The registry
 * (`keybindings.ts`) holds the bindings in memory.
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

/** True while overrides are being put into the registry from a saved copy: not a change by the designer. */
let applying = false;

/** Puts overrides into the registry, replacing what it holds. */
export function applyOverrides(overrides: Overrides): void {
  applying = true;
  try {
    resetOverrides();
    for (const { id } of ACTIONS) {
      const value = overrides[id];
      if (value === undefined) continue;
      if (value === null) clearBinding(id);
      else setBinding(id, value);
    }
  } finally {
    applying = false;
  }
}

/** Where the overrides are kept beyond this browser (the daemon). */
export interface OverridesStore {
  /** The saved overrides; `null` when none were ever saved. */
  load(): Promise<Record<string, string | null> | null>;
  save(overrides: Overrides): Promise<unknown>;
}

const SAVE_TOAST = "keybindings-save";

let keeping = false;
let remote: OverridesStore | null = null;
/** The actions changed before the daemon's copy was read; `null` once it has been. */
let changedEarly: Set<ActionId> | null = new Set();
/** The daemon was asked for its copy and didn't answer; it is asked again before anything is saved. */
let loadFailed = false;
let saves: Promise<unknown> = Promise.resolve();

/**
 * Read the local copy into the registry, then keep it up to date: every change to a binding is
 * written to local storage as it happens, and to the daemon once `connectKeybindingOverrides` has
 * run. Call once at start, before the first paint.
 */
export function loadKeybindingOverrides(): void {
  remote = null;
  loadFailed = false;
  applyOverrides(sanitizeOverrides(readLocal()));
  changedEarly = new Set();
  if (keeping) return;
  keeping = true;
  watch(
    () => JSON.stringify(currentOverrides()),
    (json, before) => {
      writePref(KEYBINDINGS_KEY, json);
      if (applying) return;
      if (changedEarly) {
        const was = JSON.parse(before) as Overrides;
        const now = JSON.parse(json) as Overrides;
        for (const { id } of ACTIONS) if (was[id] !== now[id]) changedEarly.add(id);
        // Nothing is sent over a copy that was never read: read it again first.
        if (loadFailed) syncAfterChange();
      } else {
        saveToDaemon();
      }
    },
    // Written in the same tick as the change, so a reload straight after still reads it.
    { flush: "sync" },
  );
}

const reportSaveFailed = () =>
  toast.error("Couldn't save keybindings", { id: SAVE_TOAST, description: "They still work here, but may not be there after a restart." });

/** A change while the daemon's copy is unread: ask for it again, then save on top of it. */
function syncAfterChange() {
  const store = remote;
  if (!store) return;
  saves = saves.then(() => readDaemonCopy(store)).then((read) => (read ? toast.dismiss(SAVE_TOAST) : reportSaveFailed()));
}

/** Sends the bindings as they are now; one save at a time, so the daemon ends on the last. */
function saveToDaemon() {
  const store = remote;
  if (!store) return;
  const overrides = currentOverrides();
  saves = saves
    .then(() => store.save(overrides))
    .then(
      () => toast.dismiss(SAVE_TOAST),
      reportSaveFailed,
    );
}

/** The daemon's overrides with the designer's own changes laid over them. */
function withEarlyChanges(daemon: Overrides, changed: Set<ActionId>): Overrides {
  const merged: Overrides = { ...daemon };
  const taken = new Set<string>();
  for (const id of changed) {
    const key = bindingFor(id);
    merged[id] = key;
    if (key) taken.add(canonicalBinding(key)!);
  }
  // A key they chose is taken from whichever of the daemon's actions held it.
  for (const { id } of ACTIONS) {
    const key = merged[id];
    if (!changed.has(id) && key && taken.has(canonicalBinding(key)!)) merged[id] = null;
  }
  return merged;
}

/**
 * Bring the daemon's overrides into the registry, which a desktop relaunch needs because its
 * local storage starts empty. With none saved there, the local ones are sent up, so nobody loses
 * theirs. A change made while this waited is kept, laid over what the daemon had, and saved.
 * Never throws: when the daemon can't be reached the local copy stands, and a change made then is
 * not saved over a copy that was never read (it waits until the daemon answers).
 */
export async function connectKeybindingOverrides(store: OverridesStore): Promise<void> {
  remote = store;
  const read = await readDaemonCopy(store);
  // Changes made while waiting could not be saved: say so, and try again on the next one.
  if (!read && changedEarly && changedEarly.size > 0) reportSaveFailed();
}

/** Reads the daemon's copy and applies it; `false` when it couldn't be read. */
async function readDaemonCopy(store: OverridesStore): Promise<boolean> {
  let saved: Record<string, string | null> | null;
  try {
    saved = await store.load();
  } catch {
    loadFailed = true;
    return false;
  }
  loadFailed = false;
  const changed = changedEarly ?? new Set<ActionId>();
  changedEarly = null;
  let send = changed.size > 0;
  if (saved) {
    const daemon = sanitizeOverrides(saved);
    applyOverrides(changed.size > 0 ? withEarlyChanges(daemon, changed) : daemon);
  } else if (Object.keys(currentOverrides()).length > 0) {
    send = true;
  }
  if (send) saveToDaemon();
  return true;
}

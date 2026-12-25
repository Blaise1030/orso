import { ref } from "vue";
import { isMacPlatform } from "./desktop";
import { DEFAULT_TAB_ORDER, HIDDEN_TABS } from "./tabOrder";

/**
 * The registry of keyboard shortcuts: every action, its label and default key, and the binding
 * it has now. Pure (no DOM listener): `keybindingDispatch.ts` turns key presses into actions.
 *
 * A key is a string such as `Mod+Shift+O`. Mod is ⌘ on macOS and Ctrl elsewhere; Ctrl, Alt and
 * Shift are the literal keys. Letters and digits are matched on the physical key
 * (`KeyboardEvent.code`), so Alt+K is K and not "˚"; punctuation is matched on the character.
 */

/** The rail's tabs that have a "Go to" action: the editing tabs, not the hidden Review and History. */
type GoTab = "preview" | "content" | "design" | "code" | "plugins" | "settings";
const GO_LABEL: Record<GoTab, string> = {
  preview: "Preview",
  content: "Content",
  design: "Design",
  code: "Code",
  plugins: "Plugins",
  settings: "Project settings",
};
/** Preview … Project settings, in the rail's default order. Their keys are Mod+1 … Mod+6 in that order and then stay with the tab. */
export const GO_TABS = DEFAULT_TAB_ORDER.filter((t) => !HIDDEN_TABS.has(t)) as GoTab[];

type Action = { id: string; label: string; defaultKey: string };
const goActions = GO_TABS.map((tab, i) => ({
  id: `go:${tab}` as const,
  label: `Go to ${GO_LABEL[tab]}`,
  defaultKey: `Mod+${i + 1}`,
}));

export const ACTIONS: readonly (Action & { id: ActionId })[] = [
  { id: "palette", label: "Command palette", defaultKey: "Mod+K" },
  { id: "settings", label: "App settings", defaultKey: "Mod+," },
  { id: "projects", label: "Projects", defaultKey: "Mod+Shift+O" },
  { id: "settingsSearch", label: "Search settings", defaultKey: "Mod+F" },
  { id: "newTask", label: "New draft", defaultKey: "Mod+N" },
  { id: "chat", label: "Show or hide chat", defaultKey: "Mod+J" },
  { id: "reviewMode", label: "Switch between Drafts and Reviews", defaultKey: "Mod+Shift+R" },
  { id: "selectElement", label: "Select an element in the preview", defaultKey: "Mod+Shift+C" },
  ...goActions,
];

export type ActionId =
  | "palette"
  | "settings"
  | "projects"
  | "settingsSearch"
  | "newTask"
  | "chat"
  | "reviewMode"
  | "selectElement"
  | `go:${GoTab}`;

export interface ParsedBinding {
  mod: boolean;
  ctrl: boolean;
  alt: boolean;
  shift: boolean;
  /** One upper-case letter, one digit, or one punctuation character. */
  key: string;
}

const MODIFIERS = new Set(["Mod", "Ctrl", "Alt", "Shift"]);
const KEY_TOKEN = /^(?:[A-Z0-9]|[,./;'[\]\\\-=`])$/;

/** Reads a key string; `null` when it is not one (no key, two keys, an unknown modifier). */
export function parseBinding(text: string): ParsedBinding | null {
  const parts = text.split("+");
  // "Mod++" has no key we support, and an empty part means a stray "+".
  const key = parts.pop();
  if (key === undefined || !KEY_TOKEN.test(key)) return null;
  const seen = new Set<string>();
  for (const part of parts) {
    if (!MODIFIERS.has(part) || seen.has(part)) return null;
    seen.add(part);
  }
  return { mod: seen.has("Mod"), ctrl: seen.has("Ctrl"), alt: seen.has("Alt"), shift: seen.has("Shift"), key };
}

/** How a key reads on screen: ⇧⌘O on a Mac, Ctrl+Shift+O elsewhere. Nothing for no key. */
export function formatBinding(text: string | null, mac: boolean): string {
  const b = text === null ? null : parseBinding(text);
  if (!b) return "";
  if (mac) return `${b.ctrl ? "⌃" : ""}${b.alt ? "⌥" : ""}${b.shift ? "⇧" : ""}${b.mod ? "⌘" : ""}${b.key}`;
  const parts = [b.ctrl || b.mod ? "Ctrl" : "", b.alt ? "Alt" : "", b.shift ? "Shift" : "", b.key];
  return parts.filter(Boolean).join("+");
}

/** Whether a key press is this binding. The modifiers must match exactly. */
export function matchesEvent(text: string | null, e: KeyboardEvent, mac: boolean): boolean {
  const b = text === null ? null : parseBinding(text);
  if (!b) return false;
  const wantMeta = b.mod && mac;
  const wantCtrl = b.ctrl || (b.mod && !mac);
  if (e.metaKey !== wantMeta || e.ctrlKey !== wantCtrl || e.altKey !== b.alt || e.shiftKey !== b.shift) return false;
  if (/^[A-Z]$/.test(b.key)) return e.code === `Key${b.key}`;
  if (/^[0-9]$/.test(b.key)) return e.code === `Digit${b.key}`;
  return e.key === b.key;
}

/** Overrides in memory: action id → a key string, or `null` for no key. Nothing is saved yet. */
const overrides = ref<Partial<Record<ActionId, string | null>>>({});

const defaultOf = (id: ActionId): string => ACTIONS.find((a) => a.id === id)!.defaultKey;

/** The key an action has now: its override, else its default; `null` when it has none. */
export function bindingFor(id: ActionId): string | null {
  const o = overrides.value[id];
  return o === undefined ? defaultOf(id) : o;
}

/** The key an action has now as it reads on screen (⇧⌘R, Ctrl+Shift+R); empty when it has none. Reads the overrides, so a view that calls it redraws when a binding changes. */
export function bindingHint(id: ActionId, mac: boolean = isMacPlatform()): string {
  return formatBinding(bindingFor(id), mac);
}

/** `bindingHint` as the list a tooltip's `kbds` takes: one entry, or none when the action has no key. */
export function bindingKbds(id: ActionId, mac: boolean = isMacPlatform()): string[] {
  const hint = bindingHint(id, mac);
  return hint ? [hint] : [];
}

export function setBinding(id: ActionId, key: string): void {
  overrides.value = { ...overrides.value, [id]: key };
}

export function clearBinding(id: ActionId): void {
  overrides.value = { ...overrides.value, [id]: null };
}

export function resetBinding(id: ActionId): void {
  const { [id]: _dropped, ...rest } = overrides.value;
  overrides.value = rest;
}

/** Every action back to its default. */
export function resetOverrides(): void {
  overrides.value = {};
}

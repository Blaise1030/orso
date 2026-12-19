import { readonly, ref } from "vue";
import { createSharedComposable } from "@vueuse/core";
import { clackety, switches, type Keyboard, type SwitchName } from "clackety";
import { readPref, writePref } from "@orso/utils";

// Switch packs from clackety (MIT). Each pack is a lazy chunk, so only the chosen one is downloaded.

export const TYPING_SOUND_KEY = "orso.typingSound";

export type SoundPack = SwitchName;
export type TypingSoundSetting = SoundPack | "off";
export const SOUND_PACKS: readonly SoundPack[] = switches;

const DEFAULT_PACK: SoundPack = "drop-holy-panda";

export const SOUND_LABELS: Record<SoundPack, string> = {
  "alps-skcm-blue": "Alps SKCM Blue",
  "cherry-mx-black-abs": "Cherry MX Black (ABS)",
  "cherry-mx-black-pbt": "Cherry MX Black (PBT)",
  "cherry-mx-blue-abs": "Cherry MX Blue (ABS)",
  "cherry-mx-blue-pbt": "Cherry MX Blue (PBT)",
  "cherry-mx-brown-abs": "Cherry MX Brown (ABS)",
  "cherry-mx-brown-pbt": "Cherry MX Brown (PBT)",
  "cherry-mx-red-abs": "Cherry MX Red (ABS)",
  "cherry-mx-red-pbt": "Cherry MX Red (PBT)",
  "drop-holy-panda": "Holy Panda",
  "durock-alpaca": "Durock Alpaca",
  "everglide-crystal-purple": "Everglide Crystal Purple",
  "everglide-oreo": "Everglide Oreo",
  "gateron-ink-black": "Gateron Ink Black",
  "gateron-ink-red": "Gateron Ink Red",
  "gateron-turquoise-tealios": "Gateron Turquoise Tealios",
  "ibm-buckling-spring": "IBM Buckling Spring",
  "kailh-box-navy": "Kailh Box Navy",
  "novelkeys-cream": "NovelKeys Cream",
  "quirky-quack": "Quirky Quack",
  "topre-purple-hybrid-pbt": "Topre Purple Hybrid (PBT)",
  topre: "Topre",
  "type-joy": "Type Joy",
};

// Pack ids saved before clackety, so a saved choice survives the switch.
const LEGACY: Record<string, SoundPack> = {
  "holy-panda": "drop-holy-panda",
  "gateron-black-ink": "gateron-ink-black",
  "mx-black-pbt": "cherry-mx-black-pbt",
  "mx-blue": "cherry-mx-blue-abs",
};

const SPECIAL_KEYS = new Set([" ", "Enter", "Backspace", "Delete"]);

let keyboard: Keyboard | null = null;

/** Fetch and decode a pack and make it current; rejects where Web Audio is unavailable. */
export function loadPack(id: SoundPack): Promise<void> {
  keyboard ??= clackety({ switch: id, volume: 0.6, pitch: 0.05 });
  return keyboard.setSwitch(id);
}

/** Play the current pack's press or release for a `KeyboardEvent.code`. */
export function playKey(code: string, phase: "down" | "up") {
  keyboard?.play(code, phase).catch(() => {});
}

/** Whether a keydown types (or deletes) rather than being a shortcut, navigation or IME composition. */
export function typesText(event: KeyboardEvent) {
  if (event.metaKey || event.ctrlKey || event.altKey || event.isComposing || event.repeat) return false;
  return event.key.length === 1 || SPECIAL_KEYS.has(event.key);
}

export function parseSetting(value: string | null): TypingSoundSetting {
  if (value === "off") return "off";
  if (value && value in LEGACY) return LEGACY[value]!;
  return value && (SOUND_PACKS as readonly string[]).includes(value) ? (value as SoundPack) : DEFAULT_PACK;
}

/** The rich editor's typing sound: a switch pack, or off. */
export const useTypingSound = createSharedComposable(() => {
  const setting = ref<TypingSoundSetting>(parseSetting(readPref(TYPING_SOUND_KEY)));
  function set(next: TypingSoundSetting) {
    setting.value = next;
    writePref(TYPING_SOUND_KEY, next === DEFAULT_PACK ? null : next);
    // Play one key so the choice is heard straight away.
    if (next !== "off") loadPack(next).then(() => {
      playKey("KeyA", "down");
      setTimeout(() => playKey("KeyA", "up"), 90);
    }).catch(() => {});
  }
  return { setting: readonly(setting), set };
});

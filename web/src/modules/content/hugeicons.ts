import { ref, shallowRef } from "vue";
import type { ContentNavNode } from "@/core/types";

/** Hugeicons names (`news-01`, …) the app can draw. */
export type IconNames = ReadonlySet<string>;

const pascal = (kebab: string) => kebab.split("-").map(s => s.charAt(0).toUpperCase() + s.slice(1)).join("");
const kebab = (name: string) => name.replace(/([a-z])([A-Z0-9])/g, "$1-$2").replace(/([0-9])([A-Z])/g, "$1-$2").toLowerCase();

/** PascalCase → name, for names the plain rule can't split back (`3dPrinter`, `ArrowDownAZ`). */
const indexes = new WeakMap<IconNames, Map<string, string>>();
function pascalIndex(known: IconNames) {
  let index = indexes.get(known);
  if (!index) {
    index = new Map();
    for (const name of known) if (!index.has(pascal(name))) index.set(pascal(name), name);
    indexes.set(known, index);
  }
  return index;
}

/**
 * The `i-hugeicons-*` class for a Hugeicons name as Pages CMS writes it (`News01`), its React
 * export (`News01Icon`) or its kebab name (`news-01`). Null when Hugeicons has no such icon.
 */
export function hugeicon(name: string | undefined, known: IconNames): string | null {
  if (!name) return null;
  const bare = name.length > 4 && name.endsWith("Icon") ? name.slice(0, -4) : name;
  for (const candidate of [name, bare]) {
    const found = known.has(candidate) ? candidate
      : /^[A-Z0-9]/.test(candidate) ? (known.has(kebab(candidate)) ? kebab(candidate) : pascalIndex(known).get(candidate))
      : undefined;
    if (found) return `i-hugeicons-${found}`;
  }
  return null;
}

const DEFAULTS: Record<ContentNavNode["type"], string | undefined> = {
  collection: "i-hugeicons-folder-01",
  file: "i-hugeicons-file-01",
  group: undefined,
};

/** A sidebar entry's icon: its own when Hugeicons has it (and the set has loaded), else the default. */
export function navIcon(node: Pick<ContentNavNode, "type" | "icon"> & { name?: string }, known: IconNames | null): string | undefined {
  return (known && hugeicon(node.icon, known)) || DEFAULTS[node.type];
}

/** The loaded icon set, or null until an entry with an icon asks for it. */
export const iconNames = shallowRef<IconNames | null>(null);
const loading = ref(false);

/**
 * Load every Hugeicons icon (a separate chunk, so only projects that set icons pay for it) and
 * register them so `UIcon` draws them offline, the way the scanned icons are.
 */
export async function loadHugeicons(): Promise<void> {
  if (iconNames.value || loading.value) return;
  loading.value = true;
  try {
    const [{ default: set }, { addCollection }] = await Promise.all([
      import("@iconify-json/hugeicons/icons.json"),
      import("@iconify/vue"),
    ]);
    addCollection(set);
    iconNames.value = new Set([...Object.keys(set.icons), ...Object.keys(set.aliases ?? {})]);
  } finally {
    loading.value = false;
  }
}

/** Whether any entry in the tree names an icon. */
export function wantsIcons(nodes: ContentNavNode[]): boolean {
  return nodes.some(n => !!n.icon || wantsIcons(n.children ?? []));
}

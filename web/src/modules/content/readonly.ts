import type { FieldDescriptor } from "@/core/types";

/**
 * Whether `value` holds a read-only value the daemon refuses to drop (`wails/content/validate.go`,
 * `held_readonly`): absent, null, "", [] and {} hold none.
 */
export function holdsReadonly(d: FieldDescriptor | undefined, value: unknown): boolean {
  if (!d) return false;
  if (d.readonly) {
    if (value === undefined || value === null || value === "") return false;
    return typeof value !== "object" || Object.keys(value).length > 0;
  }
  const record = value && typeof value === "object" && !Array.isArray(value) ? value as Record<string, unknown> : {};
  if (Object.entries(d.properties ?? {}).some(([name, child]) => holdsReadonly(child, record[name]))) return true;
  if (d.type === "union" && d.discriminator) {
    const tag = record[d.discriminator];
    const held = d.variants?.find(v => v.properties?.[d.discriminator!]?.values?.includes(tag));
    if (holdsReadonly(held, value)) return true;
  }
  return Array.isArray(value) && value.some(item => holdsReadonly(d.items, item));
}

/**
 * The daemon matches list items by position, so removing an item moves every later one: it is
 * refused when this item or any later one holds a read-only value.
 */
export function canRemoveItem(items: FieldDescriptor | undefined, list: unknown[], index: number): boolean {
  return !list.slice(index).some(item => holdsReadonly(items, item));
}

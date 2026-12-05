import type { FieldDescriptor } from "@/core/types";

/**
 * A list item's one-line summary from a Pages CMS `collapsible.summary` template:
 * `{index}` is the 1-based position, `{fields.<path>}` (or a bare `{<path>}`) an item field,
 * `{value}` a plain item. Unknown names read as empty; no template gives "Item N".
 */
export function itemSummary(template: string | undefined, item: unknown, index: number): string {
  if (!template) return `Item ${index + 1}`;
  return template.replace(/\{([^{}]+)\}/g, (_, raw: string) => {
    const name = raw.trim();
    if (name === "index") return String(index + 1);
    if (name === "value") return item !== null && typeof item === "object" ? "" : String(item ?? "");
    const path = name.replace(/^fields\./, "").split(".");
    let at: unknown = item;
    for (const key of path) at = at && typeof at === "object" ? (at as Record<string, unknown>)[key] : undefined;
    return at === undefined || at === null || typeof at === "object" ? "" : String(at);
  });
}

/** Another item may be removed while the list stays at or above `minItems`. */
export function canRemove(d: FieldDescriptor, count: number): boolean {
  return d.minItems === undefined || count > d.minItems;
}

/** Another item may be added while the list stays at or below `maxItems`. */
export function canAdd(d: FieldDescriptor, count: number): boolean {
  return d.maxItems === undefined || count < d.maxItems;
}

/** `list` with the item at `from` moved to `to`; out-of-range moves return the list as is. */
export function moveItem<T>(list: readonly T[], from: number, to: number): T[] {
  const next = [...list];
  if (from < 0 || from >= next.length || to < 0 || to >= next.length) return next;
  const [item] = next.splice(from, 1);
  next.splice(to, 0, item as T);
  return next;
}

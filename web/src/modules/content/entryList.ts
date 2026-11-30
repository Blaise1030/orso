import type { Component } from "vue";
import { hugeicon } from "@/lib/hugeicon";
import type { ContentCollection, ContentEntrySummary, ContentView, FieldDescriptor } from "@/core/types";
import { humanize } from "./labels";

const Copy = hugeicon("i-hugeicons-copy-01");
const FileText = hugeicon("i-hugeicons-file-01");
const Link = hugeicon("i-hugeicons-link-01");
const Trash2 = hugeicon("i-hugeicons-delete-02");

/** One row of an entry's menu; `"separator"` draws a divider. */
export type EntryAction = "separator" | {
  id: string;
  label: string;
  icon?: Component;
  destructive?: boolean;
  disabled?: boolean;
  /** Why the action is disabled, shown under it. */
  hint?: string | null;
  run: () => void;
};

/** What each menu item does; the panel owns the copy and the lifecycle calls. */
export interface EntryActionHandlers {
  open: () => void;
  copyLink: () => void;
  copyPath: () => void;
  remove: () => void;
}

/** Why a delete is refused while the open entry has unsaved edits. */
const PENDING = "Save or discard your changes first";

/** Main label field for a view-driven list. */
export function primaryField(view: ContentView): string {
  if (view.primary) return view.primary;
  if (view.fields.includes("title")) return "title";
  return "id";
}

/** Display a projected cell value. */
export function formatCell(value: unknown): string {
  if (value === null || value === undefined) return "";
  if (typeof value === "boolean") return value ? "Yes" : "No";
  if (typeof value === "number") return String(value);
  if (typeof value === "string") {
    const asDate = Date.parse(value);
    if (/^\d{4}-\d{2}-\d{2}/.test(value) && Number.isFinite(asDate)) {
      return new Date(value.includes("T") ? value : `${value}T00:00:00`).toLocaleDateString();
    }
    return value;
  }
  try {
    const text = JSON.stringify(value);
    return text.length > 48 ? `${text.slice(0, 45)}…` : text;
  } catch {
    return String(value);
  }
}

function searchHaystack(entry: ContentEntrySummary, view?: ContentView): string {
  if (!view?.fields?.length) return entry.id;
  const keys = view.search?.length ? view.search : [...view.fields, "id"];
  const parts = keys.map(key => {
    if (key === "id") return entry.id;
    const v = entry.values?.[key];
    return v === null || v === undefined ? "" : String(v);
  });
  return parts.join("\0");
}

/** Entries matching `query`; with `view`, searches configured fields (+ id). Empty query keeps every row. */
export function filterEntries(
  entries: readonly ContentEntrySummary[],
  query: string,
  view?: ContentView,
): ContentEntrySummary[] {
  const needle = query.trim().toLowerCase();
  if (!needle) return entries.slice();
  return entries.filter(e => searchHaystack(e, view).toLowerCase().includes(needle));
}

/** A column the list can be narrowed by, with the values offered as checkboxes. */
export interface EntryFacet {
  field: string;
  label: string;
  options: { value: unknown; label: string }[];
}

const FACET_TYPES = new Set(["enum", "boolean", "reference"]);

function facetDescriptor(descriptor?: FieldDescriptor): FieldDescriptor | undefined {
  if (!descriptor) return undefined;
  if (FACET_TYPES.has(descriptor.type)) return descriptor;
  if (descriptor.type === "array" && descriptor.items && FACET_TYPES.has(descriptor.items.type)) return descriptor.items;
  return undefined;
}

/** Values in one cell; array fields (multi-references) contribute each item. */
function cellValues(entry: ContentEntrySummary, field: string): unknown[] {
  const v = entry.values?.[field];
  if (v === null || v === undefined || v === "") return [];
  return Array.isArray(v) ? v : [v];
}

/**
 * Filters for a view's columns, from the collection schema: enum, boolean and reference columns
 * (or arrays of them). Options are the schema's values plus any value found in the entries.
 */
export function entryFacets(
  collection: Pick<ContentCollection, "view" | "fields">,
  entries: readonly ContentEntrySummary[],
): EntryFacet[] {
  const view = collection.view;
  if (!view?.fields?.length) return [];
  const primary = primaryField(view);
  const facets: EntryFacet[] = [];
  for (const field of view.fields) {
    if (field === primary || field === "id") continue;
    const descriptor = collection.fields?.properties?.[field];
    const kind = facetDescriptor(descriptor);
    if (!kind) continue;
    const values: unknown[] = kind.type === "boolean" ? [true, false] : [...(kind.values ?? [])];
    for (const entry of entries) {
      for (const v of cellValues(entry, field)) if (!values.includes(v)) values.push(v);
    }
    if (!values.length) continue;
    facets.push({
      field,
      label: descriptor?.label ?? humanize(field),
      options: values.map(value => ({ value, label: kind.type === "reference" ? humanize(String(value)) : formatCell(value) })),
    });
  }
  return facets;
}

/** Entries whose every filtered column holds one of its selected values. Empty selections are ignored. */
export function applyFacets(
  entries: readonly ContentEntrySummary[],
  selected: Readonly<Record<string, readonly unknown[]>>,
): ContentEntrySummary[] {
  const active = Object.entries(selected).filter(([, values]) => values.length);
  if (!active.length) return entries.slice();
  return entries.filter(entry =>
    active.every(([field, values]) => cellValues(entry, field).some(v => values.includes(v))));
}

function cellSortKey(entry: ContentEntrySummary, key: string): string | number {
  if (key === "id") return humanize(entry.id);
  const v = entry.values?.[key];
  if (typeof v === "number") return v;
  if (v === null || v === undefined) return "";
  return String(v);
}

/** Sort by view default or an explicit key; without view, sort by humanized id. */
export function sortEntries(
  entries: readonly ContentEntrySummary[],
  view?: ContentView,
  sortKey?: string,
  order?: "asc" | "desc",
): ContentEntrySummary[] {
  if (!view?.fields?.length) {
    return entries
      .slice()
      .sort((a, b) => humanize(a.id).localeCompare(humanize(b.id), undefined, { sensitivity: "base" }));
  }
  const key = sortKey ?? view.default?.sort ?? primaryField(view);
  const dir = (order ?? (view.default?.order === "desc" ? "desc" : "asc")) === "desc" ? -1 : 1;
  return entries.slice().sort((a, b) => {
    const av = cellSortKey(a, key);
    const bv = cellSortKey(b, key);
    const aMissing = av === "";
    const bMissing = bv === "";
    if (aMissing && bMissing) return 0;
    if (aMissing) return 1;
    if (bMissing) return -1;
    if (typeof av === "number" && typeof bv === "number") return (av - bv) * dir;
    return String(av).localeCompare(String(bv), undefined, { sensitivity: "base", numeric: true }) * dir;
  });
}

/** The menu for one entry row: open and share always, path when known, delete unless the collection is a singleton. */
export function entryActions(ctx: {
  singleton: boolean;
  path?: string;
  dirty: boolean;
  /** Omitted means delete is offered. */
  allowDelete?: boolean;
  handlers: EntryActionHandlers;
}): EntryAction[] {
  const { singleton, path, dirty, handlers } = ctx;
  const allowDelete = ctx.allowDelete !== false;
  const blocked = dirty ? PENDING : null;
  const actions: EntryAction[] = [
    { id: "open", label: "Open", icon: FileText, run: handlers.open },
    "separator",
    { id: "copy-link", label: "Copy link", icon: Link, run: handlers.copyLink },
  ];
  if (path) actions.push({ id: "copy-path", label: "Copy file path", icon: Copy, run: handlers.copyPath });
  if (!singleton && allowDelete) actions.push(
    "separator",
    { id: "delete", label: "Delete", icon: Trash2, destructive: true, disabled: dirty, hint: blocked, run: handlers.remove },
  );
  return actions;
}

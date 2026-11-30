import type { Component } from "vue";
import { hugeicon } from "@/lib/hugeicon";
import type { ContentEntrySummary, ContentView, FieldDescriptor } from "@/core/types";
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

/** The field a view column names (`seo.title` walks nested objects); undefined for `id` or an unknown name. */
export function fieldAt(schema: FieldDescriptor | undefined, path: string): FieldDescriptor | undefined {
  let node = schema;
  for (const part of path.split(".")) {
    node = node?.properties?.[part];
    if (!node) return undefined;
  }
  return node;
}

/** A column's heading: the field's configured label, else its name made readable. */
export function columnLabel(schema: FieldDescriptor | undefined, path: string): string {
  if (path === "id") return "Name";
  return fieldAt(schema, path)?.label ?? humanize(path.split(".").at(-1) ?? path);
}

const toDate = (value: string) => new Date(/^\d{4}-\d{2}-\d{2}$/.test(value) ? `${value}T00:00:00` : value);
const short = (text: string) => (text.length > 48 ? `${text.slice(0, 45)}…` : text);

/**
 * A projected cell value as text, formatted by its field's type when the column's field is
 * known (dates, yes/no, lists, references, file names), else by what the value looks like.
 */
export function formatCell(value: unknown, field?: FieldDescriptor): string {
  if (value === null || value === undefined || value === "") return "";
  switch (field?.type) {
    case "boolean":
      return value ? "Yes" : "No";
    case "date": {
      const date = toDate(String(value));
      if (Number.isNaN(date.getTime())) return String(value);
      return /T\d/.test(String(value)) ? date.toLocaleString() : date.toLocaleDateString();
    }
    case "reference":
      return Array.isArray(value) ? value.map(v => humanize(String(v))).join(", ") : humanize(String(value));
    case "image":
    case "file":
      return (Array.isArray(value) ? value : [value]).map(v => String(v).split("/").at(-1)).join(", ");
    case "array":
      if (Array.isArray(value)) return short(value.map(v => formatCell(v, field.items)).filter(Boolean).join(", "));
      break;
    case "number":
      return typeof value === "number" ? value.toLocaleString() : String(value);
    case "string":
    case "enum":
      if (typeof value === "string") return value;
  }
  if (typeof value === "boolean") return value ? "Yes" : "No";
  if (typeof value === "number") return String(value);
  if (typeof value === "string") {
    if (/^\d{4}-\d{2}-\d{2}/.test(value) && Number.isFinite(Date.parse(value))) return toDate(value).toLocaleDateString();
    return value;
  }
  if (Array.isArray(value) && value.every(v => typeof v !== "object")) return short(value.join(", "));
  try {
    return short(JSON.stringify(value));
  } catch {
    return String(value);
  }
}

/** Entries with each column's configured `default` filled in where the entry leaves it out. */
export function withDefaults(
  entries: readonly ContentEntrySummary[],
  columns: readonly { path: string; field?: FieldDescriptor }[],
): ContentEntrySummary[] {
  const defaults = columns.filter(c => c.field?.default !== undefined);
  if (!defaults.length) return entries.slice();
  return entries.map(e => {
    const missing = defaults.filter(c => e.values?.[c.path] === undefined || e.values?.[c.path] === null || e.values?.[c.path] === "");
    if (!missing.length) return e;
    return { ...e, values: { ...e.values, ...Object.fromEntries(missing.map(c => [c.path, c.field!.default])) } };
  });
}

/**
 * A cell shown as tags: choices, references and lists of short values. `null` keeps the cell as
 * text (titles, dates, numbers, long or nested values).
 */
export function cellTags(value: unknown, field?: FieldDescriptor): string[] | null {
  if (value === null || value === undefined || value === "") return null;
  const item = field?.type === "array" ? field.items : field;
  const tagType = ["enum", "reference"].includes(item?.type ?? "") || (field?.type === "array" && item?.type === "string");
  const list = Array.isArray(value) ? value : [value];
  if (!tagType && !(field === undefined && Array.isArray(value))) return null;
  if (!list.every(v => ["string", "number", "boolean"].includes(typeof v))) return null;
  return list.map(v => (item?.type === "reference" ? humanize(String(v)) : String(v))).filter(Boolean);
}

/** Status-like words get a colour; every other tag is neutral. */
export function tagColor(tag: string): "success" | "warning" | "error" | "info" | "neutral" {
  const t = tag.toLowerCase();
  if (["published", "live", "active", "done", "public", "approved"].includes(t)) return "success";
  if (["draft", "pending", "scheduled", "in review", "review", "wip"].includes(t)) return "warning";
  if (["archived", "deprecated", "hidden", "private", "unpublished"].includes(t)) return "neutral";
  if (["error", "failed", "blocked"].includes(t)) return "error";
  return "neutral";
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

/** One value a column can be filtered by, with how many entries have it. */
export interface FilterOption { value: string; label: string; count: number }
/** A table column that can be filtered, with the values found in the entries. */
export interface FilterGroup { path: string; label: string; kind: "date" | "values"; options: FilterOption[] }
/** `is`: the entry has any chosen value. `not`: it has none of them. */
export type FilterOp = "is" | "not";
/** One column's filter: AND across columns, any of the chosen values within one. */
export interface EntryFilter { op: FilterOp; values: string[] }
export type EntryFilters = Record<string, EntryFilter>;

/** How a filter reads in its chip, Linear style: "is", "is any of", "is not", "is none of". */
export function opLabel(op: FilterOp, count: number): string {
  if (op === "not") return count > 1 ? "is none of" : "is not";
  return count > 1 ? "is any of" : "is";
}

const DAY = 24 * 60 * 60 * 1000;
/** Date columns filter by range rather than by each date. */
export const DATE_RANGES = [
  { value: "past-7", label: "Past 7 days" },
  { value: "past-30", label: "Past 30 days" },
  { value: "this-year", label: "This year" },
  { value: "upcoming", label: "Upcoming" },
] as const;
/** Free-text columns are offered only while they have few distinct values (a status, an author). */
const MAX_TEXT_OPTIONS = 12;

function inRange(value: unknown, range: string, now: Date): boolean {
  if (value === null || value === undefined || value === "") return false;
  const t = toDate(String(value)).getTime();
  if (Number.isNaN(t)) return false;
  switch (range) {
    case "past-7": return t <= now.getTime() && t > now.getTime() - 7 * DAY;
    case "past-30": return t <= now.getTime() && t > now.getTime() - 30 * DAY;
    case "this-year": return new Date(t).getFullYear() === now.getFullYear();
    case "upcoming": return t > now.getTime();
    default: return false;
  }
}

/** The filter keys a cell holds: each list item, `true`/`false` for yes/no, the text otherwise. */
function cellKeys(value: unknown): string[] {
  if (value === null || value === undefined || value === "") return [];
  if (Array.isArray(value)) return value.flatMap(cellKeys);
  if (typeof value === "object") return [];
  return [String(value)];
}

const isDateColumn = (field: FieldDescriptor | undefined, values: unknown[]) =>
  field?.type === "date" || (!field && values.length > 0 && values.every(v => typeof v === "string" && /^\d{4}-\d{2}-\d{2}/.test(v) && Number.isFinite(Date.parse(v))));

/**
 * The filters a table offers, built from the entries on hand: every non-primary column with
 * values to choose from. Dates offer ranges; yes/no, choices, references and lists offer each
 * value found; plain text only while it has few distinct values.
 */
export function filterGroups(
  entries: readonly ContentEntrySummary[],
  columns: readonly { path: string; label: string; field?: FieldDescriptor }[],
  primary: string,
  now = new Date(),
): FilterGroup[] {
  const groups: FilterGroup[] = [];
  for (const col of columns) {
    if (col.path === "id" || col.path === primary) continue;
    const values = entries.map(e => e.values?.[col.path]).filter(v => v !== null && v !== undefined && v !== "");
    if (!values.length) continue;
    if (isDateColumn(col.field, values)) {
      const options = DATE_RANGES.map(r => ({ value: r.value, label: r.label, count: values.filter(v => inRange(v, r.value, now)).length }));
      groups.push({ path: col.path, label: col.label, kind: "date", options });
      continue;
    }
    const itemField = col.field?.type === "array" ? col.field.items : col.field;
    const counts = new Map<string, number>();
    for (const v of values) for (const key of new Set(cellKeys(v))) counts.set(key, (counts.get(key) ?? 0) + 1);
    if (!counts.size) continue;
    const choice = ["boolean", "enum", "reference"].includes(itemField?.type ?? "") || col.field?.type === "array" || values.some(v => Array.isArray(v) || typeof v === "boolean");
    if (!choice && counts.size > MAX_TEXT_OPTIONS) continue;
    const label = (key: string) => (itemField?.type === "boolean" || key === "true" || key === "false"
      ? (key === "true" ? "Yes" : "No")
      : formatCell(key, itemField?.type === "reference" ? itemField : undefined));
    const options = [...counts].map(([value, count]) => ({ value, label: label(value), count }))
      .sort((a, b) => a.label.localeCompare(b.label, undefined, { sensitivity: "base", numeric: true }));
    groups.push({ path: col.path, label: col.label, kind: "values", options });
  }
  return groups;
}

/** Entries matching every column's chosen values; a column with nothing chosen does not filter. */
export function applyFilters(
  entries: readonly ContentEntrySummary[],
  filters: EntryFilters,
  dateColumns: ReadonlySet<string>,
  now = new Date(),
): ContentEntrySummary[] {
  const active = Object.entries(filters).filter(([, f]) => f.values.length);
  if (!active.length) return entries.slice();
  return entries.filter(e => active.every(([path, { op, values }]) => {
    const value = e.values?.[path];
    const keys = cellKeys(value);
    const hit = values.some(c => (dateColumns.has(path) ? inRange(value, c, now) : keys.includes(c)));
    return op === "not" ? !hit : hit;
  }));
}

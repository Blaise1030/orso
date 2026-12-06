import type { ContentNode } from "@/core/types";

export type FieldAuthoring = {
  name: string;
  type?: string;
  component?: string;
  label?: string;
  description?: string;
  required?: boolean;
  hidden?: boolean;
  readonly?: boolean;
  /** A regular expression, or `{ regex, message }` with the message shown when it fails. */
  pattern?: string | { regex: string; message?: string };
  fields?: FieldAuthoring[];
  [key: string]: unknown;
};

/** The field's pattern as its regex and optional message. */
export function patternParts(f: FieldAuthoring): { regex: string; message: string } {
  const p = f.pattern;
  if (typeof p === "string") return { regex: p, message: "" };
  return { regex: p?.regex ?? "", message: p?.message ?? "" };
}

/** The `pattern` value for a regex and message: a plain string when there is no message. */
export function patternValue(regex: string, message: string): FieldAuthoring["pattern"] {
  if (!regex && !message) return undefined;
  return message ? { regex, message } : regex;
}

export function emptyCollection(): ContentNode {
  return { name: "", type: "collection", path: "", pattern: "*.md", kind: "markdown", fields: [] };
}

export function emptyFile(): ContentNode {
  return { name: "", type: "file", path: "", kind: "json", fields: [] };
}

export function emptyGroup(): ContentNode {
  return { name: "", type: "group", content: [] };
}

export function emptyField(): FieldAuthoring {
  return { name: "", type: "string", required: true };
}

export function emptyComponentDef(): FieldAuthoring {
  return { name: "", type: "object", fields: [] };
}

/** The key a group lists its entries under: `items` when it uses it, else orso's `content`. */
export function childKey(group: ContentNode): "items" | "content" {
  return group.items !== undefined ? "items" : "content";
}

/** A group's entries, from whichever key it uses. */
export function childrenOf(node: ContentNode): ContentNode[] {
  return node[childKey(node)] ?? [];
}

export function addChild(parent: ContentNode, child: ContentNode): ContentNode {
  const key = childKey(parent);
  return { ...parent, [key]: [...childrenOf(parent), child] };
}

/** A deep copy. The tree is plain settings data, often behind Vue proxies `structuredClone` refuses. */
function cloneTree(tree: ContentNode[]): ContentNode[] {
  return JSON.parse(JSON.stringify(tree)) as ContentNode[];
}

function at(tree: ContentNode[], path: number[]): { parent: ContentNode[] | ContentNode; index: number } | null {
  if (path.length === 0) return null;
  let nodes = tree;
  for (let i = 0; i < path.length - 1; i++) {
    const idx = path[i]!;
    const node = nodes[idx];
    if (!node) return null;
    const key = childKey(node);
    node[key] ??= [];
    nodes = node[key]!;
  }
  const index = path[path.length - 1]!;
  return { parent: nodes, index };
}

export function updateNode(tree: ContentNode[], path: number[], patch: Partial<ContentNode>): ContentNode[] {
  const next = cloneTree(tree);
  const loc = at(next, path);
  if (!loc || !Array.isArray(loc.parent)) return next;
  const cur = loc.parent[loc.index];
  if (!cur) return next;
  loc.parent[loc.index] = { ...cur, ...patch };
  return next;
}

export function removeNode(tree: ContentNode[], path: number[]): ContentNode[] {
  const next = cloneTree(tree);
  const loc = at(next, path);
  if (!loc || !Array.isArray(loc.parent)) return next;
  loc.parent.splice(loc.index, 1);
  return next;
}

export function moveNode(tree: ContentNode[], from: number[], to: number[]): ContentNode[] {
  if (from.length !== to.length) return tree;
  const next = cloneTree(tree);
  const fromLoc = at(next, from);
  if (!fromLoc || !Array.isArray(fromLoc.parent)) return next;
  const [item] = fromLoc.parent.splice(fromLoc.index, 1);
  if (!item) return next;
  // `to` is the destination index after removal (same parent).
  const toPath = [...to];
  if (!from.slice(0, -1).every((v, i) => v === to[i])) {
    fromLoc.parent.splice(fromLoc.index, 0, item);
    return next;
  }
  const toLoc = at(next, toPath);
  if (!toLoc || !Array.isArray(toLoc.parent)) {
    fromLoc.parent.splice(fromLoc.index, 0, item);
    return next;
  }
  toLoc.parent.splice(toLoc.index, 0, item);
  return next;
}

export function updateField(fields: unknown[], index: number, patch: Partial<FieldAuthoring>): unknown[] {
  return fields.map((f, i) => (i === index && f && typeof f === "object" ? { ...(f as object), ...patch } : f));
}

export type ClientIssue = { path: string[]; message: string };

export function validateClient(
  tree: ContentNode[],
  _components: Record<string, unknown>,
): ClientIssue[] {
  const issues: ClientIssue[] = [];
  const names = new Map<string, string[]>();

  function walk(nodes: ContentNode[], path: string[]) {
    for (const node of nodes) {
      const here = [...path, node.name || "(unnamed)"];
      if (node.name) {
        const prev = names.get(node.name);
        if (prev) issues.push({ path: here, message: `duplicate name ${JSON.stringify(node.name)}` });
        else names.set(node.name, here);
      }
      const t = node.type ?? "collection";
      if (t === "group") {
        if (node.path) issues.push({ path: here, message: "group must not have a path" });
        walk(childrenOf(node), here);
        continue;
      }
      if (!node.path?.trim()) issues.push({ path: here, message: "needs a path" });
      const fields = Array.isArray(node.fields) ? node.fields : [];
      for (const raw of fields) {
        if (!raw || typeof raw !== "object") continue;
        const f = raw as FieldAuthoring;
        if (f.type && f.component) {
          issues.push({ path: [...here, f.name || "(field)"], message: "must not set both type and component" });
        }
      }
    }
  }

  walk(tree, []);
  return issues;
}

// Lists and options: both spellings are read, and each field is written back in its own.
// orso's spelling is `type: array` + `items` (limits on the array); Pages CMS's is
// `list: true | {min, max, default, collapsible}` on the field itself.

/** A list's limits and collapsible cards, from either spelling. */
export type ListSettings = { min?: number; max?: number; collapsed?: boolean; summary?: string };

/** Keys that describe the field itself and stay on the outside of a list. */
const OUTER_KEYS = ["name", "label", "description", "required", "hidden"] as const;

function isRecord(value: unknown): value is Record<string, unknown> {
  return !!value && typeof value === "object" && !Array.isArray(value);
}

function defined<T extends Record<string, unknown>>(value: T): T {
  return Object.fromEntries(Object.entries(value).filter(([, v]) => v !== undefined)) as T;
}

function limitsOf(source: Record<string, unknown>): ListSettings {
  const c = source.collapsible;
  return defined({
    min: typeof source.min === "number" ? source.min : undefined,
    max: typeof source.max === "number" ? source.max : undefined,
    collapsed: c === true ? false : isRecord(c) && typeof c.collapsed === "boolean" ? c.collapsed : undefined,
    summary: isRecord(c) && typeof c.summary === "string" ? c.summary : undefined,
  });
}

/** The limits as written: `{min, max, collapsible: {collapsed, summary}}`, unset keys left out. */
function limitsValue(s: ListSettings): Record<string, unknown> {
  const collapsible = s.collapsed !== undefined || s.summary ? defined({ collapsed: s.collapsed, summary: s.summary || undefined }) : undefined;
  return defined({ min: s.min, max: s.max, collapsible });
}

/** `list: …` → `type: array` with the field (less its name and label) as `items`. */
export function listToArray(f: FieldAuthoring): FieldAuthoring {
  if (f.list === undefined || f.list === false) return f;
  const { list, ...rest } = f;
  const outer: Record<string, unknown> = {};
  for (const key of OUTER_KEYS) if (key in rest) { outer[key] = rest[key]; delete rest[key]; }
  // As the daemon reads `list:`: a required list's items must each be filled in too.
  if (outer.required === true) rest.required = true;
  const limits = isRecord(list) ? defined({ min: list.min, max: list.max, collapsible: list.collapsible, default: list.default }) : {};
  return { ...outer, type: "array", ...limits, items: rest } as unknown as FieldAuthoring;
}

/** `type: array` + `items` → the item field with `list: true` (or `list: {limits}`). */
export function arrayToList(f: FieldAuthoring): FieldAuthoring {
  if (f.type !== "array" || !isRecord(f.items)) return f;
  const { type: _type, items, min, max, collapsible, default: def, ...outer } = f;
  const limits = defined({ min, max, collapsible, default: def });
  return { ...items, ...outer, list: Object.keys(limits).length ? limits : true } as FieldAuthoring;
}

/** The field's list settings, or `null` when it is not a list. */
export function listOf(f: FieldAuthoring): ListSettings | null {
  if (f.list === true) return {};
  if (isRecord(f.list)) return limitsOf(f.list);
  if (f.type === "array" && isRecord(f.items)) return limitsOf(f);
  return null;
}

/** New list settings, written where the field keeps them now. */
export function withList(f: FieldAuthoring, s: ListSettings): FieldAuthoring {
  const limits = limitsValue(s);
  if (f.type === "array") {
    const { min: _min, max: _max, collapsible: _c, ...rest } = f;
    return { ...rest, ...limits };
  }
  const keep = isRecord(f.list) && f.list.default !== undefined ? { default: f.list.default } : {};
  const list = { ...limits, ...keep };
  return { ...f, list: Object.keys(list).length ? list : true };
}

/** Turn a field into a list of itself (orso's spelling) or back into a single value. */
export function setRepeatable(f: FieldAuthoring, on: boolean): FieldAuthoring {
  if (on) return listOf(f) ? f : listToArray({ ...f, list: true });
  const single = f.type === "array" ? arrayToList(f) : f;
  const { list: _list, ...rest } = single;
  return rest;
}

/** Choice, reference and media settings, from `options` or the flat keys. */
export type FieldOptions = {
  values?: unknown[];
  multiple?: boolean;
  collection?: string;
  /** Media library name, or `false` to hide browse/upload. */
  media?: string | false;
};

export function optionsOf(f: FieldAuthoring): FieldOptions {
  const src = isRecord(f.options) ? f.options : f;
  return defined({
    values: Array.isArray(src.values) ? src.values : undefined,
    multiple: typeof src.multiple === "boolean" ? src.multiple : undefined,
    collection: typeof src.collection === "string" ? src.collection : undefined,
    media: src.media === false || typeof src.media === "string" ? src.media as string | false : undefined,
  });
}

/** Set options in `options` when the field uses it, else as flat keys; `undefined` removes one. */
export function withOptions(f: FieldAuthoring, patch: FieldOptions): FieldAuthoring {
  const nested = isRecord(f.options);
  const target: Record<string, unknown> = nested ? { ...(f.options as Record<string, unknown>) } : { ...f };
  for (const [key, value] of Object.entries(patch)) {
    if (value === undefined) delete target[key];
    else target[key] = value;
  }
  return nested ? { ...f, options: target } : (target as FieldAuthoring);
}

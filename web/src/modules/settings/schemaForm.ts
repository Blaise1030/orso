import type { z } from "zod";
import { Document, isMap, isSeq, parseDocument } from "yaml";
import type { FormMeta } from "./orsoSchema";
import { isYamlFile, type JsonPath, type SettingsProblem } from "./settingsLint";

/**
 * The settings form is generated from `orsoSchema` (zod) alone: each schema node becomes one
 * of the shapes below, and its label, help text and placeholder come from the schema's `.meta()`.
 * Only `z.unknown()` (a value of any shape) is edited as a YAML snippet.
 */
export type FormNode = { meta: FormMeta; required: boolean } & (
  | { kind: "string" }
  | { kind: "number" }
  | { kind: "boolean" }
  | { kind: "enum"; options: unknown[] }
  | { kind: "object"; shape: Record<string, z.ZodType> }
  | { kind: "array"; element: z.ZodType }
  | { kind: "record"; value: z.ZodType }
  | { kind: "tuple"; items: z.ZodType[] }
  | { kind: "union"; options: z.ZodType[] }
  | { kind: "raw" }
);

type Def = { type: string; [key: string]: unknown };
const defOf = (s: z.ZodType): Def => (s as unknown as { _zod: { def: Def } })._zod.def;
const metaOf = (s: z.ZodType): FormMeta | undefined => (s as unknown as { meta?: () => FormMeta | undefined }).meta?.();

/**
 * Strip optional, default, lazy and pipe wrappers down to the schema that holds the value,
 * gathering metadata on the way (the outermost wins) and whether the value may be left out.
 */
export function unwrap(schema: z.ZodType): { schema: z.ZodType; meta: FormMeta; required: boolean } {
  let s = schema;
  let meta: FormMeta = {};
  let required = true;
  for (let i = 0; i < 20; i++) {
    meta = { ...metaOf(s), ...meta };
    const d = defOf(s);
    if (d.type === "optional" || d.type === "nullable" || d.type === "default" || d.type === "readonly") {
      if (d.type !== "readonly") required = false;
      s = d.innerType as z.ZodType;
    } else if (d.type === "lazy") s = (d.getter as () => z.ZodType)();
    else if (d.type === "pipe") s = d.in as z.ZodType;
    else break;
  }
  return { schema: s, meta, required };
}

const scalarValues = (d: Def): unknown[] | null => {
  if (d.type === "literal") return d.values as unknown[];
  if (d.type === "enum") return Object.values(d.entries as Record<string, unknown>);
  if (d.type === "boolean") return [true, false];
  return null;
};

export function formNode(schema: z.ZodType): FormNode {
  const { schema: s, meta, required } = unwrap(schema);
  const d = defOf(s);
  const base = { meta, required };
  switch (d.type) {
    case "string": return { ...base, kind: "string" };
    case "number": case "int": case "bigint": return { ...base, kind: "number" };
    case "boolean": return { ...base, kind: "boolean" };
    case "enum": case "literal": return { ...base, kind: "enum", options: scalarValues(d)! };
    case "object": return { ...base, kind: "object", shape: d.shape as Record<string, z.ZodType> };
    case "array": return { ...base, kind: "array", element: d.element as z.ZodType };
    case "record": return { ...base, kind: "record", value: d.valueType as z.ZodType };
    case "tuple": return { ...base, kind: "tuple", items: d.items as z.ZodType[] };
    case "union": {
      const options = d.options as z.ZodType[];
      // Fixed values only (true | false | "create"): one choice, not a variant picker.
      const values = options.map(o => scalarValues(defOf(unwrap(o).schema)));
      if (values.every(v => v)) return { ...base, kind: "enum", options: values.flat() };
      return { ...base, kind: "union", options };
    }
    default: return { ...base, kind: "raw" };
  }
}

/** Is this field a single line of input (rendered as a row) rather than a nested section? */
export const isScalar = (n: FormNode) =>
  n.kind === "string" || n.kind === "number" || n.kind === "boolean" || n.kind === "enum" || n.kind === "tuple";

/** A key as a label when the schema gives no title: `mergeMethod` → "Merge method". */
export function humanize(key: string): string {
  const words = key.replace(/^\$/, "").replace(/([a-z0-9])([A-Z])/g, "$1 $2").replace(/[-_]/g, " ").toLowerCase();
  return words.charAt(0).toUpperCase() + words.slice(1);
}

export const labelFor = (key: string, node: FormNode) => node.meta.title ?? humanize(key);

/** Shown in an empty input: the default the daemon falls back to, else the schema's first example. */
export function placeholderOf(node: FormNode): string | undefined {
  const v = node.meta.default !== undefined ? node.meta.default : node.meta.examples?.[0];
  if (v === undefined || v === "" || typeof v === "object") return undefined;
  return String(v);
}

/** How a fixed value reads in a choice list. */
export const valueLabel = (v: unknown) => (v === true ? "Yes" : v === false ? "No" : v === "" ? "(empty)" : String(v));

/** A variant of a union, as its schema titles it or by its shape. */
export function variantLabel(schema: z.ZodType): string {
  const n = formNode(schema);
  if (n.meta.title) return n.meta.title;
  return ({ string: "Text", number: "Number", boolean: "Yes / no", object: "Options", array: "List", record: "Map", tuple: "Pair" } as Record<string, string>)[n.kind] ?? n.kind;
}

/** The variant a value currently matches: the first that parses it, else the first of its shape. */
export function activeVariant(options: z.ZodType[], value: unknown): number {
  const exact = options.findIndex(o => (o as unknown as { safeParse: (v: unknown) => { success: boolean } }).safeParse(value).success);
  if (exact >= 0) return exact;
  const shape = (v: unknown) => (Array.isArray(v) ? "list" : v !== null && typeof v === "object" ? "object" : typeof v);
  const kindShape: Record<string, string> = { string: "string", number: "number", boolean: "boolean", object: "object", record: "object", array: "list", tuple: "list" };
  const byShape = options.findIndex(o => kindShape[formNode(o).kind] === shape(value));
  return Math.max(0, byShape);
}

/** A list item's title: the first text property its schema lists that is set, else its position. */
export function itemTitle(schema: z.ZodType, value: unknown, index: number): string {
  if (typeof value === "string" && value) return value;
  const n = formNode(schema);
  if (n.kind === "object" && value && typeof value === "object" && !Array.isArray(value)) {
    const v = value as Record<string, unknown>;
    const key = Object.keys(n.shape).find(k => formNode(n.shape[k]!).kind === "string" && typeof v[k] === "string" && v[k]);
    if (key) return String(v[key]);
  }
  return `Item ${index + 1}`;
}

/** A fresh value for a new list item, key or variant, shaped by its schema. */
export function emptyValue(schema: z.ZodType): unknown {
  const n = formNode(schema);
  if (n.meta.default !== undefined && typeof n.meta.default !== "object") return n.meta.default;
  switch (n.kind) {
    case "object": case "record": return {};
    case "array": return [];
    case "tuple": return n.items.map(emptyValue);
    case "union": return emptyValue(n.options[0]!);
    case "boolean": return false;
    case "number": return 0;
    case "enum": return n.options[0] ?? "";
    default: return "";
  }
}

/**
 * Write one value into the settings text and return the new text. YAML goes through the document
 * model so comments and key order survive; `undefined` removes the key. JSON is re-serialised.
 */
export function editSettingsText(text: string, file: string, path: JsonPath, value: unknown): string {
  if (isYamlFile(file)) {
    // An empty file starts as a block-style map, not the flow-style `{}` a parse of "{}" would give.
    const doc = text.trim() ? parseDocument(text) : new Document({});
    if (value === undefined) doc.deleteIn(path);
    else {
      // A key on an empty or scalar root needs a map to live in.
      if (!isMap(doc.contents) && path.length) doc.contents = doc.createNode({}) as unknown as typeof doc.contents;
      ensureContainers(doc, path);
      doc.setIn(path, doc.createNode(value));
    }
    const out = doc.toString();
    return out.trim() === "{}" ? "" : out;
  }
  const root = text.trim() ? JSON.parse(text) : {};
  setPath(root, path, value);
  return JSON.stringify(root, null, 2) + "\n";
}

/** `setIn` creates missing parents as maps; make sure an index in the path gets a list instead. */
function ensureContainers(doc: Document, path: JsonPath) {
  for (let i = 1; i < path.length; i++) {
    const parent = path.slice(0, i);
    if (doc.getIn(parent, true) === undefined) {
      doc.setIn(parent, doc.createNode(typeof path[i] === "number" ? [] : {}));
    }
    const node = doc.getIn(parent, true);
    if (typeof path[i] === "number" && !isSeq(node)) return;
  }
}

function setPath(root: Record<string, unknown>, path: JsonPath, value: unknown) {
  let cur: Record<string | number, unknown> = root;
  for (let i = 0; i < path.length - 1; i++) {
    const k = path[i]!;
    if (cur[k] === undefined || cur[k] === null || typeof cur[k] !== "object") cur[k] = typeof path[i + 1] === "number" ? [] : {};
    cur = cur[k] as Record<string | number, unknown>;
  }
  const last = path[path.length - 1]!;
  if (value === undefined) {
    if (Array.isArray(cur) && typeof last === "number") cur.splice(last, 1);
    else delete cur[last];
  } else cur[last] = value;
}

/** Problems reported exactly at a path (shown under that field). */
export function problemsAt(problems: SettingsProblem[], path: JsonPath): string[] {
  return problems.filter(p => p.path.length === path.length && p.path.every((k, i) => k === path[i])).map(p => p.message);
}

/** How many problems sit at or below a path (shown on collapsed sections). */
export function problemsUnder(problems: SettingsProblem[], path: JsonPath): number {
  return problems.filter(p => p.path.length >= path.length && path.every((k, i) => p.path[i] === k)).length;
}

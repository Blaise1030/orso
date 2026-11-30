import { z } from "zod";

/**
 * `orso.json` as zod, mirroring `schemas/orso.schema.json` and the daemon's checks in
 * `src/settings.rs`. Objects are loose: the daemon keeps unknown keys, so they are allowed here.
 * The daemon stays the authority on save; this schema drives the editor's inline lint.
 */

const nonEmpty = z.string().min(1, "must not be empty");

export type OrsoField = {
  name?: string;
  type?: string;
  component?: string;
  items?: OrsoField;
  fields?: OrsoField[];
  properties?: Record<string, OrsoField>;
  blocks?: { name: string; label?: string; fields?: OrsoField[] }[];
  [key: string]: unknown;
};

export const fieldSchema: z.ZodType<OrsoField> = z.lazy(() =>
  z.looseObject({
    name: z.string().optional(),
    type: z.string().optional(),
    component: z.string().optional(),
    label: z.string().optional(),
    description: z.string().optional(),
    required: z.boolean().optional(),
    hidden: z.boolean().optional(),
    readonly: z.boolean().optional(),
    pattern: z.string().optional(),
    values: z.array(z.unknown()).optional(),
    collection: z.string().optional(),
    items: fieldSchema.optional(),
    fields: z.array(fieldSchema).optional(),
    properties: z.record(z.string(), fieldSchema).optional(),
    language: z.string().optional(),
    blocks: z.array(z.looseObject({ name: nonEmpty, label: z.string().optional(), fields: z.array(fieldSchema).optional() })).optional(),
  }).superRefine((f, ctx) => {
    if (f.type === undefined && f.component === undefined) ctx.addIssue({ code: "custom", message: "needs a type or a component", path: [] });
    if (f.type !== undefined && f.component !== undefined) ctx.addIssue({ code: "custom", message: "set type or component, not both", path: ["component"] });
    if (f.type === "rich-text" && f.name !== "body") ctx.addIssue({ code: "custom", message: "rich-text is only allowed on the field named body", path: ["type"] });
  }),
);

const filenameSchema = z.union([
  nonEmpty,
  z.strictObject({ template: nonEmpty, field: z.union([z.boolean(), z.literal("create")]).optional() }),
]);

const viewSchema = z.looseObject({
  fields: z.array(z.string()),
  primary: z.string().optional(),
  sort: z.array(z.string()).optional(),
  search: z.array(z.string()).optional(),
  default: z.looseObject({
    sort: z.string().optional(),
    order: z.enum(["asc", "desc"]).optional(),
    search: z.string().optional(),
  }).optional(),
});

const PATTERN = /^(\*\*\/)?\*\.[A-Za-z0-9]+$|^[^*\s/]+\.[A-Za-z0-9]+$/;

export type OrsoContentNode = {
  name: string;
  type?: "collection" | "file";
  path?: string;
  fields?: OrsoField[];
  [key: string]: unknown;
};

/** One entry in `content`: a collection or a single file. Groups are not supported: the list is flat. */
export const contentNodeSchema: z.ZodType<OrsoContentNode> = z.looseObject({
  name: nonEmpty,
  label: z.string().optional(),
  type: z.enum(["collection", "file"], { error: "use \"collection\" or \"file\" (groups are not supported)" }).optional(),
  path: nonEmpty.optional(),
  pattern: z.string().regex(PATTERN, "use a glob like *.md, **/*.md or a file name").optional(),
  kind: z.enum(["markdown", "mdx", "json", "yaml", "toml", "datagrid", "code", "raw"]).optional(),
  format: z.enum(["yaml-frontmatter", "json-frontmatter", "toml-frontmatter", "yaml", "json", "toml", "datagrid", "code", "raw"]).optional(),
  delimiters: z.union([nonEmpty, z.tuple([nonEmpty, nonEmpty])]).optional(),
  subfolders: z.boolean().optional(),
  exclude: z.array(nonEmpty).optional(),
  filename: filenameSchema.optional(),
  list: z.boolean().optional(),
  operations: z.strictObject({ create: z.boolean().optional(), rename: z.boolean().optional(), delete: z.boolean().optional() }).optional(),
  preview: nonEmpty.optional(),
  singleton: z.boolean().optional(),
  fields: z.array(fieldSchema).optional(),
  view: viewSchema.optional(),
}).superRefine((n, ctx) => {
  if (n.path === undefined) ctx.addIssue({ code: "custom", message: `a ${n.type ?? "collection"} needs a path`, path: [] });
});

export const orsoSchema = z.looseObject({
  $schema: z.string().optional(),
  root: z.string().optional(),
  installDir: z.string().optional(),
  install: z.string().optional(),
  dev: z.string().refine(v => v === "" || v.includes("{port}"), "must contain {port}").optional(),
  mergeMethod: z.enum(["squash", "merge", ""], { error: "use \"squash\" or \"merge\"" }).optional(),
  prLabels: z.array(z.string().max(50, "at most 50 characters")).optional(),
  content: z.array(contentNodeSchema).optional(),
  components: z.record(z.string(), fieldSchema).optional(),
  contentMerge: z.boolean().optional(),
});

type Issue = { path: (string | number)[]; message: string };
const isObj = (v: unknown): v is Record<string, unknown> => !!v && typeof v === "object" && !Array.isArray(v);
const arr = (v: unknown): unknown[] => (Array.isArray(v) ? v : []);

/**
 * Rules across the file that JSON Schema can't express: unique node names, known and acyclic
 * components. They run on the raw value, so they still report while other parts are invalid.
 */
export function crossFieldIssues(doc: unknown): Issue[] {
  if (!isObj(doc)) return [];
  const issues: Issue[] = [];
  const components = isObj(doc.components) ? doc.components : {};
  const seen = new Set<string>();

  const walkFields = (fields: unknown, path: (string | number)[]) => arr(fields).forEach((f, i) => walkField(f, [...path, i]));
  function walkField(f: unknown, path: (string | number)[]) {
    if (!isObj(f)) return;
    if (typeof f.component === "string" && !(f.component in components)) {
      issues.push({ path: [...path, "component"], message: `unknown component "${f.component}"` });
    }
    if (isObj(f.items)) walkField(f.items, [...path, "items"]);
    walkFields(f.fields, [...path, "fields"]);
    if (isObj(f.properties)) for (const [k, p] of Object.entries(f.properties)) walkField(p, [...path, "properties", k]);
    arr(f.blocks).forEach((b, i) => { if (isObj(b)) walkFields(b.fields, [...path, "blocks", i, "fields"]); });
  }
  const walkNodes = (nodes: unknown, path: (string | number)[]) => arr(nodes).forEach((node, i) => {
    if (!isObj(node)) return;
    const at = [...path, i];
    if (typeof node.name === "string" && node.name) {
      if (seen.has(node.name)) issues.push({ path: [...at, "name"], message: `duplicate content name "${node.name}"` });
      seen.add(node.name);
    }
    if ("content" in node) issues.push({ path: [...at, "content"], message: "groups are not supported: list these entries directly under content" });
    walkFields(node.fields, [...at, "fields"]);
  });
  walkNodes(doc.content, ["content"]);

  const refs = (f: unknown): string[] => !isObj(f) ? [] : [
    ...(typeof f.component === "string" ? [f.component] : []),
    ...refs(f.items),
    ...arr(f.fields).flatMap(refs),
    ...(isObj(f.properties) ? Object.values(f.properties).flatMap(refs) : []),
    ...arr(f.blocks).flatMap(b => (isObj(b) ? arr(b.fields).flatMap(refs) : [])),
  ];
  for (const name of Object.keys(components)) {
    walkField(components[name], ["components", name]);
    const visited = new Set([name]);
    const loops = (current: string): boolean => refs(components[current]).some(next => {
      if (next === name) return true;
      if (visited.has(next) || !(next in components)) return false;
      visited.add(next);
      return loops(next);
    });
    if (loops(name)) issues.push({ path: ["components", name], message: `component "${name}" refers back to itself` });
  }
  return issues;
}

export type OrsoSettings = z.infer<typeof orsoSchema>;

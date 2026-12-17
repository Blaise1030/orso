import { z } from "zod";

/**
 * `orso.json` as zod, mirroring `schemas/orso.schema.json` and the daemon's checks in
 * `wails/settings/settings.go`. Objects are loose: the daemon keeps unknown keys, so they are allowed here.
 * The daemon stays the authority on save; this schema drives the editor's inline lint.
 */

const nonEmpty = z.string().min(1, "must not be empty");

/**
 * Form metadata lives on the schema (`.meta()`), so the settings form is generated from this file
 * alone: `title` labels a field (else its key), `help` is the one line shown under it, `description`
 * is the full text (behind an info icon) and matches `schemas/orso.schema.json`, `options` lists
 * known values for a free-text setting (picked from a dropdown, other values still allowed), `default` is what the daemon uses when the key is missing, and
 * `examples[0]` is the placeholder when there is no default. `hidden` keeps a key out of the form.
 */
export type FormMeta = { title?: string; description?: string; help?: string; default?: unknown; examples?: unknown[]; options?: string[]; hidden?: boolean };
const meta = (m: FormMeta) => m;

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

const FIELD_TYPES = ["string", "text", "rich-text", "number", "boolean", "date", "literal", "enum", "select", "array", "object", "union", "reference", "image", "block", "code", "file", "uuid"];

export const fieldSchema: z.ZodType<OrsoField> = z.lazy(() =>
  z.looseObject({
    name: z.string().optional().meta(meta({ help: "Key in the file.", description: "Field name as stored in frontmatter or the document. Every usable field needs one; the daemon skips nameless fields when building the editor schema.", examples: ["title"] })),
    type: z.string().optional().meta(meta({ help: "How editors fill it in.", description: "Field type (see the field description for the known set).", examples: ["string"], options: FIELD_TYPES })),
    component: z.string().optional().meta(meta({ help: "Use a component instead of a type.", description: "Name of a reusable definition in the top-level components object. Must not be combined with type.", examples: ["seo"] })),
    label: z.string().optional().meta(meta({ help: "Shown above the field.", description: "Form label. Defaults to the field name.", examples: ["Title"] })),
    description: z.string().optional().meta(meta({ description: "Help text stored with the field.", examples: ["Shown under the field"] })),
    required: z.boolean().optional().meta(meta({ help: "Editors must fill it in.", description: "Whether a value is needed to save. Defaults to true (present, may be empty); true written out also refuses an empty value.", default: true })),
    hidden: z.boolean().optional().meta(meta({ help: "Hide it from editors.", description: "Omit this field from the entry form. Its value is kept on save.", default: false })),
    readonly: z.boolean().optional().meta(meta({ title: "Read-only", help: "Editors can see it but not change it.", description: "Show this field read-only in the entry form, along with every field inside it. A save that changes it is refused.", default: false })),
    localized: z.boolean().optional().meta(meta({ title: "Localized", help: "One value per language.", description: "With i18n.scheme fields: store one value per language (title: {en, fr}). Shared fields omit this. Do not nest localized inside localized.", default: false })),
    pattern: z.union([
      z.string().meta(meta({ title: "Pattern", examples: ["^[a-z0-9-]+$"] })),
      z.strictObject({
        regex: z.string().meta(meta({ examples: ["^[a-z0-9-]+$"] })),
        message: z.string().optional().meta(meta({ examples: ["Use lowercase letters, digits and dashes"] })),
      }).meta(meta({ title: "Pattern and message" })),
    ]).optional().meta(meta({ help: "Values must match it to save.", description: "Regular expression the value must match before saving, or { regex, message } to show your own message.", examples: ["^[a-z0-9-]+$"] })),
    values: z.array(z.unknown()).optional().meta(meta({ help: "Choices for enum and select fields.", description: "Allowed values for enum/select fields." })),
    collection: z.string().optional().meta(meta({ help: "Collection to pick entries from.", description: "For reference fields, the collection entry ids are picked from.", examples: ["authors"] })),
    list: z.union([
      z.boolean().meta(meta({ title: "Repeat" })),
      z.strictObject({
        min: z.number().int().min(0).optional().meta(meta({ help: "Fewest items." })),
        max: z.number().int().min(0).optional().meta(meta({ help: "Most items." })),
        default: z.array(z.unknown()).optional().meta(meta({ help: "Items a new entry starts with." })),
        collapsible: z.union([
      z.boolean().meta(meta({ title: "Collapsible" })),
      z.strictObject({
        collapsed: z.boolean().optional().meta(meta({ help: "Start each item closed." })),
        summary: z.string().optional().meta(meta({ help: "Text on each card.", examples: ["{index}. {fields.title}"] })),
      }).meta(meta({ title: "Collapsible with summary" })),
    ]).optional(),
      }).meta(meta({ title: "Repeat with limits" })),
    ]).optional().meta(meta({ help: "Editors can add several.", description: "Repeat this field: true, or { min, max, default, collapsible: { collapsed, summary } }. The value is stored as a list; the same as type array with this field as items." })),
    min: z.number().int().min(0).optional().meta(meta({ help: "Fewest items.", description: "For array fields, the fewest items an entry may save with." })),
    max: z.number().int().min(0).optional().meta(meta({ help: "Most items.", description: "For array fields, the most items an entry may save with." })),
    collapsible: z.union([
      z.boolean().meta(meta({ title: "Collapsible" })),
      z.strictObject({
        collapsed: z.boolean().optional().meta(meta({ help: "Start each item closed." })),
        summary: z.string().optional().meta(meta({ help: "Text on each card.", examples: ["{index}. {fields.title}"] })),
      }).meta(meta({ title: "Collapsible with summary" })),
    ]).optional().meta(meta({ help: "Items open and close.", description: "For array fields, show items as cards that open and close: true, or { collapsed, summary }. summary is shown on each card, with {index} (from 1) and {fields.name}." })),
    multiple: z.boolean().optional().meta(meta({ help: "Editors can choose several.", description: "For select and reference fields, choose several values; the value is stored as a list.", default: false })),
    options: z.looseObject({
      values: z.array(z.unknown()).optional(),
      multiple: z.boolean().optional(),
      collection: z.string().optional(),
      format: z.string().optional(),
    }).optional().meta(meta({ help: "Pages CMS settings for the type.", description: "Pages CMS spelling of the type's settings: values and multiple (select), collection and multiple (reference), format (code). The same as the flat keys." })),
    items: fieldSchema.optional().meta(meta({ help: "Each item of the list.", description: "For array fields, the definition of each item (a nested field definition)." })),
    fields: z.array(fieldSchema).optional().meta(meta({ help: "Fields inside this one.", description: "Nested fields for object fields. On a union field without blocks, each entry is one variant: an object field named for the variant." })),
    properties: z.record(z.string(), fieldSchema).optional().meta(meta({ description: "Nested field definitions by name, in descriptor shape." })),
    language: z.string().optional().meta(meta({ description: "Language a code field is highlighted in, such as css, javascript, typescript, json, yaml, html or markdown. Unknown names show as plain text. options.format (the Pages CMS spelling) is read the same way when language is not set.", examples: ["html"], options: ["html", "css", "javascript", "typescript", "json", "yaml", "markdown", "astro", "vue", "svelte", "shell"] })),
    blocks: z.array(z.looseObject({
      name: nonEmpty.meta(meta({ examples: ["hero"] })),
      label: z.string().optional().meta(meta({ examples: ["Hero"] })),
      fields: z.array(fieldSchema).optional(),
    })).optional().meta(meta({ description: "Shapes allowed in a block field (stored as a list of objects with a type discriminator) or a union field (one object; its discriminator key is type unless discriminator names another). Each entry has a name and fields. On a union, names must be unique and no field may share the discriminator's name, or the field is shown read-only." })),
  }).superRefine((f, ctx) => {
    if (f.type === undefined && f.component === undefined) ctx.addIssue({ code: "custom", message: "needs a type or a component", path: [] });
    if (f.type !== undefined && f.component !== undefined) ctx.addIssue({ code: "custom", message: "set type or component, not both", path: ["component"] });
    if (f.type === "rich-text" && f.name !== "body") ctx.addIssue({ code: "custom", message: "rich-text is only allowed on the field named body", path: ["type"] });
  }),
);

/** Why a filename template can't name files (the daemon checks the same): one leading `/`, then plain names. */
function templateProblem(template: string): string | null {
  if (template.startsWith("//")) return "must not start with more than one /";
  if (template.includes("\\")) return "use / between folders, not \\";
  const segments = (template.startsWith("/") ? template.slice(1) : template).split("/");
  if (segments.some(s => !s)) return "every folder and file name needs a name";
  if (segments.some(s => s === "." || s === "..")) return "must not use . or .. as a folder";
  return null;
}
const template = nonEmpty.superRefine((v, ctx) => {
  const problem = templateProblem(v);
  if (problem) ctx.addIssue({ code: "custom", message: problem });
});

const filenameSchema = z.union([
  template.meta(meta({ title: "Template", examples: ["{year}-{slug}"] })),
  z.strictObject({
    template: template.meta(meta({ help: "Like {year}-{slug}.", description: "File name template. Tokens: {primary}, {slug}, {year}, {month}, {day}, {hour}, {minute}, {second}, {fields.name}, and {name}.", examples: ["{year}-{slug}"] })),
    field: z.union([z.boolean(), z.literal("create")]).optional().meta(meta({ title: "Name field", help: "When editors can edit the name.", description: "false hides the name, \"create\" shows it only while creating, true shows it while creating and editing.", default: false })),
  }).meta(meta({ title: "Template and name field" })),
]);

const nodeFile = z.string().regex(/^[^/\\\0]+$/, "use a file name such as index.md").refine(v => v !== "." && v !== "..", "use a file name such as index.md");

const viewSchema = z.looseObject({
  fields: z.array(z.string().meta(meta({ examples: ["title"] }))).optional().meta(meta({ title: "Columns", help: "Fields shown as columns.", description: "Columns of the entry list, as field names or dotted paths." })),
  primary: z.string().optional().meta(meta({ help: "Column that opens the entry.", description: "Column that opens the entry. Defaults to title when listed in fields, else the entry id.", examples: ["title"] })),
  sort: z.array(z.string().meta(meta({ examples: ["title"] }))).optional().meta(meta({ help: "Columns you can sort by.", description: "Fields the list may be sorted by. Defaults to fields." })),
  search: z.array(z.string().meta(meta({ examples: ["title"] }))).optional().meta(meta({ help: "Fields search looks in.", description: "Fields the list search matches against. Defaults to fields plus the entry id." })),
  default: z.looseObject({
    sort: z.string().optional().meta(meta({ description: "Field the list is initially sorted by.", examples: ["title"] })),
    order: z.enum(["asc", "desc"]).optional().meta(meta({ description: "Initial sort order: asc or desc.", default: "asc" })),
    search: z.string().optional().meta(meta({ description: "Initial search text." })),
  }).optional().meta(meta({ title: "Initial view" })),
  layout: z.enum(["list", "tree"]).optional().meta(meta({ help: "A flat list, or a folder tree.", description: "list (the default) shows entries as a flat list or table. tree shows nested folders, which can be folded.", default: "list" })),
  node: z.union([
    nodeFile.meta(meta({ title: "File name", examples: ["index.md"] })),
    z.strictObject({
      filename: nodeFile.meta(meta({ help: "Like index.md.", description: "The file that stands for its folder, such as index.md or _index.md.", examples: ["index.md"] })),
      hideDirs: z.enum(["nodes", "others", "all"]).optional().meta(meta({ title: "Hide folders", help: "Folders left out of the tree.", description: "Folders the tree leaves out: nodes (folders with a node file, shown as that entry), others (folders without one), or all." })),
    }).meta(meta({ title: "File name and hidden folders" })),
  ]).optional().meta(meta({ title: "Folder file", help: "The file that stands for its folder.", description: "Tree layout: the file that stands for its folder (index.md), so a folder's name opens it. A file name, or { filename, hideDirs }." })),
  foldersFirst: z.boolean().optional().meta(meta({ title: "Folders first", help: "List folders before entries.", description: "Tree layout: true lists folders before entries.", default: false })),
});

const LOCALE = /^[A-Za-z]{2,3}([-_][A-Za-z0-9]{1,8})*$/;
const localeList = (description: string) => z.array(z.string().regex(LOCALE, "use a language code like en or pt-BR").meta(meta({ examples: ["en"] })))
  .min(1, "list at least one language")
  .refine(list => new Set(list).size === list.length, "lists a language twice")
  .meta(meta({ help: "Language codes, like en or fr.", description }));

/** Root `i18n`: the site's languages. */
const i18nSchema = z.looseObject({
  locales: localeList("Language codes, like en, fr or pt-BR."),
  default: z.string().optional().meta(meta({ help: "Translations are copied from it.", description: "The language new entries are written in and translations are copied from. One of locales; defaults to the first.", examples: ["en"] })),
}).superRefine((v, ctx) => {
  if (v.default !== undefined && Array.isArray(v.locales) && !v.locales.includes(v.default)) ctx.addIssue({ code: "custom", message: "must be one of locales", path: ["default"] });
});

/** Version-control folders a translation path must not enter. Matches the daemon. */
const VERSION_CONTROL = [".git", ".hg", ".svn", ".bzr", "_darcs", ".fossil", ".jj"];

const i18nPathSchema = z.looseObject({
  type: z.enum(["filename", "folder"]).optional().meta(meta({ help: "In the file name, or a folder per language.", description: "filename: the language is in the file name (about.fr.md). folder: each language has a folder (fr/about.md). Default filename.", default: "filename" })),
  position: z.enum(["prefix", "suffix", "root", "collection", "parent", "custom"]).optional().meta(meta({ help: "Where the language goes.", description: "For filename: suffix (about.fr.md, the default) or prefix (fr.about.md). For folder: collection (the collection's path/fr/about.md, the default), root (fr/ before the collection's path), parent (a fr folder beside the file, for nested entries) or custom (template)." })),
  separator: nonEmpty.refine(v => !/[/\\\0]/.test(v), "must not contain / or \\").optional().meta(meta({ help: "Joins the language and the name.", description: "For filename: what joins the language and the name. Default \".\".", default: "." })),
  default: z.enum(["omit", "explicit"]).optional().meta(meta({ title: "Default language file", help: "Plain name, or with the language too.", description: "omit (the default): the default language's file has the plain name (about.md). explicit: it carries the language too (about.en.md, en/about.md).", default: "omit" })),
  template: z.string().regex(/\{locale\}/, "must contain {locale}")
    .refine(t => !t.replace(/^\/+|\/+$/g, "").split("/").some(p => p === "" || p === ".." || VERSION_CONTROL.includes(p.toLowerCase())), "must be a folder inside the site, not .. or a .git folder")
    .optional().meta(meta({ help: "Folder per language, with {locale}.", description: "For position custom: the folder of each language's files, containing {locale}, like src/content/{locale}/blog.", examples: ["src/content/{locale}/blog"] })),
}).superRefine((v, ctx) => {
  if (v.position === "custom" && v.template === undefined) ctx.addIssue({ code: "custom", message: "a custom position needs a template", path: ["template"] });
  const filename = v.type === undefined || v.type === "filename";
  if (v.position !== undefined && filename !== ["prefix", "suffix"].includes(v.position)) ctx.addIssue({ code: "custom", message: filename ? "use prefix or suffix for filename" : "use root, collection, parent or custom for folder", path: ["position"] });
});

/** A collection's `i18n`: `true`, or how its translations are stored. */
const contentI18nSchema = z.union([
  z.literal(true).meta(meta({ title: "Use the site languages" })),
  z.looseObject({
    scheme: z.enum(["files", "fields"]).optional().meta(meta({ help: "One file per language, or language keys inside one file.", description: "files: one file per language (about.fr.md). fields: language keys inside one file (title: {en, fr}). Default files.", default: "files" })),
    locales: localeList("This collection's languages, instead of the root's.").optional(),
    default: z.string().optional().meta(meta({ help: "Instead of the site's default.", description: "This collection's default language, instead of the root's.", examples: ["en"] })),
    path: i18nPathSchema.optional().meta(meta({ title: "Files", help: "Where each language's file lives (scheme files).", description: "Where each language's file lives when scheme is files." })),
  }).meta(meta({ title: "Settings" })),
]);

const PATTERN = /^(\*\*\/)?\*\.[A-Za-z0-9]+$|^[^*\s/]+\.[A-Za-z0-9]+$/;

export type OrsoContentNode = {
  name: string;
  type?: "collection" | "file" | "group";
  path?: string;
  fields?: OrsoField[];
  items?: OrsoContentNode[];
  content?: OrsoContentNode[];
  [key: string]: unknown;
};

/** Keys that describe a collection's or file's entries; a group must not set them. Matches the daemon. */
const COLLECTION_ONLY_KEYS = ["kind", "pattern", "format", "delimiters", "subfolders", "exclude", "filename", "list", "operations", "preview", "singleton", "view", "create", "i18n", "commit"] as const;

const commitSettingsSchema = z.strictObject({
  identity: z.enum(["app", "user"]).optional().meta(meta({
    help: "Accepted for Pages CMS compatibility; ignored.",
    description: "Pages CMS app | user. orso always commits as the signed-in user, so this value is ignored.",
  })),
  allowCustomMessage: z.boolean().optional().meta(meta({
    help: "Show a commit message box on save.",
    description: "When true, authors can type the commit message when saving content.",
  })),
  templates: z.strictObject({
    create: z.string().optional(),
    update: z.string().optional(),
    delete: z.string().optional(),
    rename: z.string().optional(),
  }).optional().meta(meta({
    help: "Commit message templates with {action}, {path}, {filename}, …",
    description: "Per-action templates. Tokens: {action}, {path}, {filename}, {oldPath}, {newPath}, {oldFilename}, {newFilename}, {name}, {owner}, {repo}, {branch}, {userName}, {userEmail}.",
  })),
}).meta(meta({ title: "Commit", help: "Commit message templates for content saves." }));

/** One entry in `content`: a collection, a single file, or a group nesting entries under `items` (or `content`). */
export const contentNodeSchema: z.ZodType<OrsoContentNode> = z.lazy(() => z.looseObject({
  name: nonEmpty.meta(meta({ help: "Unique id, used in links.", description: "Stable id for the node (API and routes). Must be unique across the whole tree, groups included; the daemon rejects duplicates.", examples: ["posts"] })),
  label: z.string().optional().meta(meta({ help: "Shown in the sidebar.", description: "Sidebar label. Defaults to name.", examples: ["Posts"] })),
  type: z.enum(["collection", "file", "group"], { error: "use \"collection\", \"file\" or \"group\"" }).optional().meta(meta({ help: "Many files, one file, or a heading over other entries.", description: "collection: many files under path matching pattern. file: the single file at path, edited as a singleton. group: a heading in the Content sidebar that nests other entries under items (or content); it has no path or fields.", default: "collection" })),
  path: nonEmpty.optional().meta(meta({ help: "Folder, or file, under the site folder.", description: "Directory (collection) or file (file) under the root folder. Required for collection and file entries; a group must not have one.", examples: ["src/content/posts"] })),
  pattern: z.string().regex(PATTERN, "use a glob like *.md, **/*.md or a file name").optional().meta(meta({ help: "Which files to list, like *.md.", description: "Glob under path for a collection. Flat forms are *.md, *.mdx, *.json, *.yml, *.yaml, *.toml, *.csv, or *.ext for code and raw. **/*.ext is allowed when subfolders is true. A literal filename is allowed for a single data file. The daemon checks the pattern against kind.", examples: ["*.md"] })),
  kind: z.enum(["markdown", "mdx", "json", "yaml", "toml", "datagrid", "code", "raw"]).optional().meta(meta({ help: "Worked out from the pattern when not set.", description: "Entry format. Inferred from pattern (or, for a file, from path) when omitted. format can name a frontmatter variant or an alternate encoding of the same kind." })),
  format: z.enum(["yaml-frontmatter", "json-frontmatter", "toml-frontmatter", "yaml", "json", "toml", "datagrid", "code", "raw"]).optional().meta(meta({ help: "How the file is read and written.", description: "How the file is parsed and written. Frontmatter formats use kind markdown (or mdx). datagrid is CSV. code and raw store the whole file as text." })),
  delimiters: z.union([
    nonEmpty.meta(meta({ title: "Same marker", examples: ["+++"] })),
    z.tuple([nonEmpty.meta(meta({ title: "Open", examples: ["---"] })), nonEmpty.meta(meta({ title: "Close", examples: ["---"] }))]).meta(meta({ title: "Open and close" })),
  ]).optional().meta(meta({ help: "Markers around the frontmatter.", description: "Custom frontmatter delimiters. A string uses the same marker to open and close (for example \"+++\"). A pair is [open, close]." })),
  subfolders: z.boolean().optional().meta(meta({ help: "List files in nested folders too.", description: "When true, a collection lists files in nested folders. **/*.ext requires this. Entry ids then include the folder path (2026/hello).", default: false })),
  exclude: z.array(nonEmpty.meta(meta({ examples: ["README.md"] }))).optional().meta(meta({ help: "Files to leave out of the list.", description: "File names or paths relative to the collection to leave out of the list (for example README.md)." })),
  filename: filenameSchema.optional().meta(meta({ help: "How new entries are named.", description: "How new collection entries are named. A string is a template and the name is not edited. An object sets the template and when the name field is shown: false hides it, \"create\" shows it only while creating, true shows it while creating and editing." })),
  list: z.boolean().optional().meta(meta({ help: "The file holds a list of items.", description: "When true on a JSON, YAML, or datagrid file, the document is an array of objects using fields as each item. datagrid is always a list.", default: false })),
  operations: z.strictObject({
    create: z.boolean().optional().meta(meta({ default: true })),
    rename: z.boolean().optional().meta(meta({ default: true })),
    delete: z.boolean().optional().meta(meta({ default: true })),
  }).optional().meta(meta({ help: "Actions editors can take.", description: "Which entry actions the editor offers. A collection defaults to all true. A file defaults to create true, rename false, delete true." })),
  preview: nonEmpty.optional().meta(meta({ title: "Preview path", help: "Page to open, like /blog/{slug}/.", description: "Site path template for Open preview. Tokens: {slug}, {primary}, {year}, {month}, {day}, and {fieldName} for a top-level field. Example: /blog/{slug}/.", examples: ["/posts/{slug}/"] })),
  icon: nonEmpty.optional().meta(meta({ help: "A Hugeicons name, like News01.", description: "Hugeicons name in PascalCase, as Pages CMS writes it (for example News01 or Image01), shown next to the entry in the Content sidebar. Works on collections, files and groups. A name Hugeicons does not have shows the default icon.", examples: ["News01"] })),
  create: z.strictObject({
    label: nonEmpty.optional().meta(meta({ help: "Text of the new-entry button.", description: "Text of the new-entry button, for example Add a newsletter. Defaults to New entry.", examples: ["Add a newsletter"] })),
  }).optional().meta(meta({ title: "Create", help: "How the new-entry button reads.", description: "Options for creating entries in a collection. label is the text of the new-entry button (default New entry)." })),
  singleton: z.boolean().optional().meta(meta({ help: "Only one entry.", description: "Treat a collection as a single-entry collection. File nodes are always singletons.", default: false })),
  fields: z.array(fieldSchema).optional().meta(meta({ help: "Fields editors fill in.", description: "Editor field schema for entries in this node. A field named body with type rich-text (or string) is the markdown/mdx body and is kept out of frontmatter." })),
  view: viewSchema.optional().meta(meta({ title: "Entry list", description: "Columns, sorting and search of the entry list." })),
  i18n: contentI18nSchema.optional().meta(meta({ title: "Translations", help: "One file per language.", description: "Translate this collection. true uses the root i18n with translations named like about.fr.md. An object sets how translations are stored; locales and default override the root's." })),
  commit: commitSettingsSchema.optional().meta(meta({ title: "Commit", help: "Override repository commit templates for this collection or file.", description: "Per-node override of settings.commit: templates and allowCustomMessage. identity is accepted and ignored." })),
  items: z.array(contentNodeSchema).optional().meta(meta({ help: "Entries under this group's heading.", description: "Entries nested under a group (type group): collections, files or other groups. Pages CMS calls this list items; orso also reads content." })),
  content: z.array(contentNodeSchema).optional().meta(meta({ title: "Items (as content)", help: "Same as items; use one of the two.", description: "orso's older name for a group's items. A group lists its entries under items or content, not both." })),
}).superRefine((n, ctx) => {
  if (n.type === "group") {
    if ("path" in n) ctx.addIssue({ code: "custom", message: "a group must not have a path", path: ["path"] });
    if ("fields" in n) ctx.addIssue({ code: "custom", message: "a group must not have fields", path: ["fields"] });
    for (const key of COLLECTION_ONLY_KEYS) {
      if (key in n) ctx.addIssue({ code: "custom", message: `a group must not have ${key}: it is only a sidebar heading`, path: [key] });
    }
    if (n.items !== undefined && n.content !== undefined) ctx.addIssue({ code: "custom", message: "list the group's entries under items or content, not both", path: ["content"] });
    return;
  }
  if (n.path === undefined) ctx.addIssue({ code: "custom", message: `a ${n.type ?? "collection"} needs a path`, path: [] });
  if (n.type === "file" && n.i18n !== undefined) ctx.addIssue({ code: "custom", message: "only a collection can be translated", path: ["i18n"] });
  for (const key of ["items", "content"] as const) {
    if (n[key] !== undefined) ctx.addIssue({ code: "custom", message: "only a group can nest entries: set type to group", path: [key] });
  }
}));

export const orsoSchema = z.looseObject({
  $schema: z.string().optional().meta(meta({ description: "JSON Schema reference for editors. Ignored (preserved) by the daemon.", hidden: true })),
  root: z.string().optional().meta(meta({ title: "Site folder", help: "Folder with your site.", description: "Site folder relative to the repo root, the one with your site's package.json. Default \".\" (the repo root itself). An empty string means unset.", default: "." })),
  installDir: z.string().optional().meta(meta({ title: "Install folder", help: "Where the install command runs.", description: "Folder relative to the repo root where the install command runs. Default \".\". An empty string means unset.", default: "." })),
  install: z.string().optional().meta(meta({ title: "Install command", help: "Runs before the dev server starts.", description: "Install command. Default \"npm install --no-audit --no-fund --no-progress\". An empty string means unset.", default: "npm install --no-audit --no-fund --no-progress" })),
  dev: z.string().refine(v => v === "" || v.includes("{port}"), "must contain {port}").optional().meta(meta({ title: "Dev command", help: "Must include {port}.", description: "Dev-server command; must contain {port} (replaced with the preview port; {host} is replaced with 127.0.0.1). Default: picked from the site's package.json: \"npm run dev -- --port {port} --hostname {host}\" for Next.js, \"npm run dev -- --port {port} --host {host}\" for Nuxt, otherwise \"npm run dev -- --port {port} --host {host} --ignore-lock\". An empty string means unset.", default: "npm run dev -- --port {port} --host {host} --ignore-lock" })),
  mergeMethod: z.enum(["squash", "merge", ""], { error: "use \"squash\" or \"merge\"" }).optional().meta(meta({ help: "How Publish merges a pull request.", description: "How Publish merges a change's pull request: squash (default) or merge. An empty string means unset. Read leniently by the daemon; a bad value is flagged by the settings form and refused on save.", default: "squash" })),
  prLabels: z.array(z.string().max(50, "at most 50 characters").meta(meta({ examples: ["orso"] }))).optional().meta(meta({ title: "PR labels", help: "Added to pull requests orso opens.", description: "Labels added to the pull requests orso opens. Default [\"orso\"]; an empty array turns labelling off.", default: ["orso"] })),
  content: z.array(contentNodeSchema).optional().meta(meta({ help: "Collections and single files editors can edit.", description: "CMS content: collections, single files, and groups that nest them under a sidebar heading. When this is a non-empty array the daemon builds its content catalog from the settings file alone and ignores the Astro manifest (.astro/orso-content.json); when omitted or empty, the manifest path is used unchanged." })),
  components: z.record(z.string(), fieldSchema).optional().meta(meta({ help: "Field groups you can reuse by name.", description: "Reusable field definitions, referenced by a field's component property and resolved by the daemon at catalog time. Each value is a field definition (typically type object with nested fields)." })),
  i18n: i18nSchema.optional().meta(meta({ title: "Languages", help: "The languages translated collections use.", description: "The site's languages. Collections with their own i18n are translated: each entry has one file per language, and editors switch language on the entry." })),
  contentMerge: z.boolean().optional().meta(meta({ title: "Keep unknown keys", help: "Keep keys that are not in the schema when saving.", description: "When true (the default when omitted), saving an entry keeps keys that are not in the schema. When false, the save rewrites the document from the schema only.", default: true })),
  media: z.union([
    nonEmpty.meta(meta({ title: "Folder", help: "Short for the same folder as input and output.", examples: ["uploads"] })),
    z.object({
      name: z.string().optional().meta(meta({ help: "Id for options.media (default when omitted)." })),
      label: z.string().optional().meta(meta({ help: "Name shown in the sidebar." })),
      input: nonEmpty.meta(meta({ help: "Folder the files are saved in, from the repo root.", description: "Folder the files are saved in, relative to the repository root, e.g. public/uploads.", examples: ["public/uploads"] })),
      output: z.string().meta(meta({ help: "Path or URL your site serves the folder at.", description: "Public path or URL the site serves the folder at, e.g. /uploads.", examples: ["/uploads"] })),
      categories: z.array(z.enum(["image", "document", "video", "audio", "compressed", "code", "font", "spreadsheet"])).optional().meta(meta({ help: "Allowed file type categories." })),
      extensions: z.array(z.string().min(1)).optional().meta(meta({ help: "Allowed extensions; overrides categories.", examples: [["pdf", "png"]] })),
      rename: z.union([z.boolean(), z.enum(["safe", "random"])]).optional().meta(meta({ help: "false keeps the name; safe slugifies; random hashes.", default: false })),
    }).meta(meta({ title: "One library" })),
    z.array(z.object({
      name: nonEmpty.meta(meta({ help: "Unique id referenced by options.media." })),
      label: z.string().optional().meta(meta({ help: "Name shown in the sidebar." })),
      input: nonEmpty.meta(meta({ help: "Folder the files are saved in, from the repo root." })),
      output: z.string().meta(meta({ help: "Path or URL your site serves the folder at." })),
      categories: z.array(z.enum(["image", "document", "video", "audio", "compressed", "code", "font", "spreadsheet"])).optional(),
      extensions: z.array(z.string().min(1)).optional(),
      rename: z.union([z.boolean(), z.enum(["safe", "random"])]).optional(),
    })).min(1).meta(meta({ title: "Named libraries" })),
  ]).optional().meta(meta({ title: "Media libraries", help: "Where uploaded files are saved.", description: "Where uploaded files go. A string or { input, output } is one library named default. A list of named libraries lets fields pick one with options.media. input is relative to the repository root; entries store output + \"/\" + the file name. When omitted, uploads go to src/assets/<collection>/<entry>/." })),
  settings: z.looseObject({
    content: z.looseObject({
      merge: z.boolean().optional().meta(meta({ help: "Same as contentMerge.", description: "Keep keys the schema does not define when saving (Pages CMS spelling of contentMerge)." })),
    }).optional(),
    commit: commitSettingsSchema.optional(),
  }).optional().meta(meta({ title: "Settings", help: "Pages CMS settings.commit and settings.content.merge.", description: "Pages CMS-compatible repository settings. orso reads settings.commit and settings.content.merge." })),
  commit: commitSettingsSchema.optional().meta(meta({ title: "Commit", help: "Same as settings.commit.", description: "Same as settings.commit." })),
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
  const walkNodes = (nodes: unknown, path: (string | number)[]): void => arr(nodes).forEach((node, i) => {
    if (!isObj(node)) return;
    const at = [...path, i];
    if (typeof node.name === "string" && node.name) {
      if (seen.has(node.name)) issues.push({ path: [...at, "name"], message: `duplicate content name "${node.name}"` });
      seen.add(node.name);
    }
    walkFields(node.fields, [...at, "fields"]);
    walkNodes(node.items, [...at, "items"]);
    walkNodes(node.content, [...at, "content"]);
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

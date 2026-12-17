import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { z } from "zod";
import { contentNodeSchema, fieldSchema, orsoSchema } from "./orsoSchema";
import {
  activeVariant, editSettingsText, emptyValue, formNode, humanize, itemTitle, labelFor, placeholderOf, type FormNode,
} from "./schemaForm";

const shapeOf = (s: z.ZodType) => {
  const n = formNode(s);
  if (n.kind !== "object") throw new Error(`expected an object, got ${n.kind}`);
  return n.shape;
};
const at = (s: z.ZodType, key: string): FormNode => formNode(shapeOf(s)[key]!);

describe("formNode", () => {
  it("reads every kind of input from the schema", () => {
    expect(at(orsoSchema, "dev").kind).toBe("string");
    expect(at(orsoSchema, "contentMerge").kind).toBe("boolean");
    expect(at(orsoSchema, "mergeMethod")).toMatchObject({ kind: "enum", options: ["squash", "merge", ""], required: false });
    expect(at(orsoSchema, "content").kind).toBe("array");
    expect(at(orsoSchema, "components").kind).toBe("record");
    expect(at(contentNodeSchema, "delimiters").kind).toBe("union");
    expect(at(contentNodeSchema, "name").required).toBe(true);
    expect(formNode(z.number()).kind).toBe("number");
    expect(formNode(z.tuple([z.string(), z.string()])).kind).toBe("tuple");
    expect(formNode(z.unknown()).kind).toBe("raw");
  });

  it("turns a union of fixed values into one choice", () => {
    const filename = at(contentNodeSchema, "filename");
    if (filename.kind !== "union") throw new Error("filename is a union");
    expect(at(filename.options[1]!, "field")).toMatchObject({ kind: "enum", options: [true, false, "create"] });
  });

  it("takes labels, help and placeholders from the schema's metadata", () => {
    const dev = at(orsoSchema, "dev");
    expect(labelFor("dev", dev)).toBe("Dev command");
    expect(dev.meta.description).toContain("must contain {port}");
    expect(placeholderOf(dev)).not.toMatch(/--port|--ignore-lock/); // not one framework's command
    expect(placeholderOf(dev)).toBe("Picked from package.json (Astro, Next.js or Nuxt)");
    expect(placeholderOf(at(contentNodeSchema, "path"))).toBe("src/content/posts");
    expect(labelFor("mergeMethod", at(orsoSchema, "mergeMethod"))).toBe("Merge method");
    expect(at(orsoSchema, "$schema").meta.hidden).toBe(true);
    // A free-text setting with known values is picked from a dropdown.
    expect(at(fieldSchema, "type")).toMatchObject({ kind: "string", meta: { options: expect.arrayContaining(["string", "image", "reference"]) } });
  });
});

describe("translation settings in the form", () => {
  it("shows the site languages and a collection's translation settings as inputs", () => {
    const root = at(orsoSchema, "i18n");
    expect(labelFor("i18n", root)).toBe("Languages");
    expect(at(shapeOf(orsoSchema).i18n!, "locales")).toMatchObject({ kind: "array", required: true });
    expect(at(shapeOf(orsoSchema).i18n!, "default").kind).toBe("string");
    const collection = at(contentNodeSchema, "i18n");
    if (collection.kind !== "union") throw new Error("a collection's i18n is true or an object");
    expect(activeVariant(collection.options, true)).toBe(0);
    expect(activeVariant(collection.options, { path: { type: "folder" } })).toBe(1);
    const path = formNode(shapeOf(collection.options[1]!).path!);
    if (path.kind !== "object") throw new Error("path is an object");
    expect(formNode(path.shape.type!)).toMatchObject({ kind: "enum", options: ["filename", "folder"] });
    expect(formNode(path.shape.position!)).toMatchObject({ kind: "enum", options: ["prefix", "suffix", "root", "collection", "parent", "custom"] });
    expect(formNode(path.shape.default!)).toMatchObject({ kind: "enum", options: ["omit", "explicit"] });
  });

  it("writes the edited translation keys where the daemon reads them", () => {
    let text = editSettingsText("content:\n  - name: docs\n    path: content/docs\n", "orso.yml", ["i18n"], { locales: ["en", "fr"] });
    text = editSettingsText(text, "orso.yml", ["content", 0, "i18n", "path", "type"], "folder");
    text = editSettingsText(text, "orso.yml", ["content", 0, "i18n", "path", "position"], "collection");
    expect(text).toContain("i18n:\n  locales:\n    - en\n    - fr");
    expect(text).toContain("    i18n:\n      path:\n        type: folder\n        position: collection");
  });
});

describe("values", () => {
  it("starts new items from the schema, and picks the variant a value matches", () => {
    expect(emptyValue(contentNodeSchema)).toEqual({});
    expect(emptyValue(z.tuple([z.string(), z.string()]))).toEqual(["", ""]);
    const delimiters = at(contentNodeSchema, "delimiters");
    if (delimiters.kind !== "union") throw new Error("delimiters is a union");
    expect(activeVariant(delimiters.options, "+++")).toBe(0);
    expect(activeVariant(delimiters.options, ["---", "---"])).toBe(1);
    expect(itemTitle(contentNodeSchema, { name: "posts", label: "Posts" }, 0)).toBe("posts");
    expect(itemTitle(fieldSchema, {}, 2)).toBe("Item 3");
    expect(humanize("installDir")).toBe("Install dir");
  });
});

describe("editSettingsText", () => {
  it("sets and removes YAML keys, keeping comments", () => {
    const text = "# my site\ndev: astro dev --port {port}\n";
    const set = editSettingsText(text, "orso.yml", ["mergeMethod"], "squash");
    expect(set).toContain("# my site");
    expect(set).toContain("mergeMethod: squash");
    expect(editSettingsText(set, "orso.yml", ["mergeMethod"], undefined)).not.toContain("mergeMethod");
  });

  it("adds list items and nested keys into an empty file", () => {
    const text = editSettingsText("", "orso.yml", ["content", 0], { name: "posts", path: "src/content/posts" });
    expect(text).toContain("content:\n  - name: posts");
    expect(editSettingsText(text, "orso.yml", ["content", 0, "label"], "Posts")).toContain("label: Posts");
    expect(editSettingsText(text, "orso.yml", ["content", 0], undefined)).toContain("content: []");
  });

  it("re-serialises JSON settings", () => {
    expect(JSON.parse(editSettingsText('{"dev":"x {port}"}', "orso.json", ["prLabels"], ["cms"]))).toEqual({ dev: "x {port}", prLabels: ["cms"] });
  });
});

/**
 * The form is generated from the zod schema, and editors read `schemas/orso.schema.json`. Keep
 * them describing the same settings: same keys, and the same help text wherever the JSON Schema
 * has some.
 */
describe("orso.schema.json parity", () => {
  type Json = { properties?: Record<string, { description?: string; $ref?: string }>; $defs?: Record<string, Json> };
  const json = JSON.parse(readFileSync(new URL("../../../../schemas/orso.schema.json", import.meta.url), "utf8")) as Json;
  const defs = json.$defs!;

  const view = at(contentNodeSchema, "view");
  const filename = at(contentNodeSchema, "filename");
  const pairs: [string, Json, z.ZodType][] = [
    ["top level", json, orsoSchema],
    ["contentNode", defs.contentNode!, contentNodeSchema],
    ["field", defs.field!, fieldSchema],
    ["contentView", defs.contentView!, shapeOf(contentNodeSchema).view!],
    ["contentViewDefault", defs.contentViewDefault!, view.kind === "object" ? view.shape.default! : z.never()],
    ["filenameConfig", defs.filenameConfig!, filename.kind === "union" ? filename.options[1]! : z.never()],
    ["contentOperations", defs.contentOperations!, shapeOf(contentNodeSchema).operations!],
  ];
  // Translations: the root languages, a collection's i18n object, and its path.
  const contentI18n = (defs.contentI18n as { oneOf: Json[] }).oneOf[1]!;
  const nodeI18n = at(contentNodeSchema, "i18n");
  const nodeI18nObject = nodeI18n.kind === "union" ? nodeI18n.options[1]! : z.never();
  pairs.push(
    ["i18n", json.properties!.i18n as Json, shapeOf(orsoSchema).i18n!],
    ["contentI18n", contentI18n, nodeI18nObject],
    ["contentI18n.path", contentI18n.properties!.path as Json, shapeOf(nodeI18nObject).path!],
  );

  it.each(pairs)("%s has the same keys and help text", (_name, js, zod) => {
    const shape = shapeOf(zod);
    expect(Object.keys(shape).sort()).toEqual(Object.keys(js.properties ?? {}).sort());
    for (const [key, prop] of Object.entries(js.properties ?? {})) {
      if (prop.description) expect(formNode(shape[key]!).meta.description, key).toBe(prop.description);
    }
  });
});

describe("tree layout and filename templates", () => {
  const node = (extra: object) => contentNodeSchema.safeParse({ name: "docs", path: "docs", ...extra }).success;

  it("accepts a tree view without columns, with node as a file name or { filename, hideDirs }", () => {
    expect(node({ view: { layout: "tree", node: "index.md", foldersFirst: true } })).toBe(true);
    for (const hideDirs of ["nodes", "others", "all"]) {
      expect(node({ view: { layout: "tree", node: { filename: "_index.md", hideDirs } } }), hideDirs).toBe(true);
    }
    expect(node({ view: { layout: "list", fields: ["title"] } })).toBe(true);
  });

  it("refuses an unknown layout, hideDirs, or a node path", () => {
    expect(node({ view: { layout: "grid" } })).toBe(false);
    expect(node({ view: { layout: "tree", node: { filename: "index.md", hideDirs: "some" } } })).toBe(false);
    expect(node({ view: { layout: "tree", node: "a/index.md" } })).toBe(false);
  });

  it("refuses filename templates with a second leading slash, backslashes, or empty, . or .. segments", () => {
    for (const ok of ["{primary}.md", "/{year}/{primary}.md", "{primary}/_index.md"]) {
      expect(node({ filename: ok }), ok).toBe(true);
      expect(node({ filename: { template: ok, field: "create" } }), ok).toBe(true);
    }
    for (const bad of ["//{primary}.md", "a\\{primary}.md", "../{primary}.md", "a/./{primary}.md", "a//{primary}.md", "{primary}/", "/"]) {
      expect(node({ filename: bad }), bad).toBe(false);
      expect(node({ filename: { template: bad, field: "create" } }), bad).toBe(false);
    }
  });
});

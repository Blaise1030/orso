import assert from "node:assert/strict";
import { test } from "node:test";
import { readdirSync, readFileSync } from "node:fs";
import { join, resolve } from "node:path";

// The orso.yml reference category documents the whole format (#211).
const root = resolve(import.meta.dirname, "..");
const schema = JSON.parse(readFileSync(join(root, "../schemas/orso.schema.json"), "utf8"));
const helpDir = join(root, "src/content/helpDocs/en");
const reference = readdirSync(helpDir)
  .filter((f) => f.endsWith(".md"))
  .map((f) => ({ file: f, text: readFileSync(join(helpDir, f), "utf8") }))
  .filter(({ text }) => /^category:\s*orso-yml\s*$/m.test(text));
const all = reference.map(({ text }) => text).join("\n");

test("the orso.yml reference category has a page in the help centre", () => {
  assert.ok(readdirSync(join(root, "src/content/helpCategories/en")).includes("orso-yml.md"));
  assert.ok(reference.length >= 7, `only ${reference.length} reference articles`);
});

test("every top-level orso.yml key is documented in the reference", () => {
  const keys = Object.keys(schema.properties).filter((k) => k !== "$schema");
  for (const key of keys) assert.match(all, new RegExp("`" + key + "`"), `no reference article mentions \`${key}\``);
});

test("every known field type is documented in the Fields article", () => {
  const fields = reference.find(({ file }) => file === "orso-yml-fields.md");
  assert.ok(fields, "orso-yml-fields.md is missing");
  const types = ["string", "text", "rich-text", "number", "boolean", "date", "literal", "enum", "select", "array",
    "object", "union", "reference", "image", "block", "code", "color", "file", "uuid"];
  for (const type of types) assert.match(fields.text, new RegExp("`" + type + "`"), `Fields article skips \`${type}\``);
});

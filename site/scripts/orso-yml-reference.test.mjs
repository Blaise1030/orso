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
  // Each key needs its own section (a heading naming it), not just a row in the overview table.
  const keys = Object.keys(schema.properties).filter((k) => k !== "$schema");
  for (const key of keys) {
    assert.match(all, new RegExp("^#{1,4} .*`" + key + "`", "m"), `no reference heading for \`${key}\``);
  }
});

test("every known field type is documented in the Fields article", () => {
  const fields = reference.find(({ file }) => file === "orso-yml-fields.md");
  assert.ok(fields, "orso-yml-fields.md is missing");
  // The daemon's own list, so a new field type fails this test until it is documented.
  const catalog = readFileSync(join(root, "../wails/content/descriptor.go"), "utf8");
  const list = catalog.match(/var knownFieldTypes = \[\]string\{([\s\S]*?)\}/);
  assert.ok(list, "knownFieldTypes not found in wails/content/descriptor.go");
  const types = [...list[1].matchAll(/"([^"]+)"/g)].map((m) => m[1]);
  assert.ok(types.length >= 19, `only ${types.length} known types parsed`);
  for (const type of types) assert.match(fields.text, new RegExp("`" + type + "`"), `Fields article skips \`${type}\``);
});

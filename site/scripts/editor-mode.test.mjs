// The "Edit this page" switch.
import assert from "node:assert/strict";
import { test } from "node:test";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";

const source = readFileSync(resolve(import.meta.dirname, "..", "src/components/vue/EditorMode.vue"), "utf8");

test("the switch pill flips with the theme: accent background, on-accent text, never the fixed night pair", () => {
  // --color-accent and --color-on-accent swap between light and dark; --color-night and --color-on-night do not.
  assert.match(source, /bg-accent/);
  assert.match(source, /text-on-accent/);
  assert.doesNotMatch(source, /(bg|text)-(on-)?night/);
});

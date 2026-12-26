// Header pills show a hairline border only in floating mode, after the page scrolls.
import assert from "node:assert/strict";
import { test } from "node:test";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";

const css = readFileSync(resolve(import.meta.dirname, "../src/styles/global.css"), "utf8");

test("header pills have a border when floating, and none over the hero", () => {
  assert.match(css, /\.site-header > \.page > :is\(a, div\) \{\s*@apply [^}]*ring-1 ring-line\/70/);
  const bare = css.match(
    /\.site-header:is\(\[data-at-top\], \[data-over-hero\]\) > \.page > :is\(a, div\) \{\s*@apply ([^;]+);/,
  );
  assert.ok(bare, "bare header rule");
  assert.match(bare[1], /\bring-0\b/);
  assert.doesNotMatch(css, /ring-on-night\/40/);
});

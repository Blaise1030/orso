// The /try banner.
import assert from "node:assert/strict";
import { test } from "node:test";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";

const tryDemo = readFileSync(resolve(import.meta.dirname, "..", "src/components/vue/TryDemo.vue"), "utf8");

test("the demo banner sets its own dark background, so its light back arrow shows in dark mode", () => {
  // UBanner's neutral colour is inverted: light in dark mode. The arrow and download button are drawn for night.
  const banner = tryDemo.match(/<UBanner[\s\S]*?class="([^"]*)"/)[1];
  assert.match(banner, /(^|\s)bg-night(\s|$)/);
  assert.match(banner, /(^|\s)text-on-night(\s|$)/);
});

test("the banner title is light too: Nuxt UI's own title colour would be dark on the dark banner", () => {
  const title = tryDemo.match(/<UBanner[\s\S]*?title: '([^']*)'/)[1];
  assert.match(title, /(^|\s)text-on-night(\s|$)/);
});


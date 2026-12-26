// After the page scrolls, a Download Orso button sits at the bottom right.
import assert from "node:assert/strict";
import { test } from "node:test";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";

const root = resolve(import.meta.dirname, "..");
const read = (path) => readFileSync(resolve(root, path), "utf8");

test("the scrolled download button says Download Orso and stays off the demo", () => {
  assert.match(read("src/layouts/Base.astro"), /<ScrollDownload[^>]*client:load/);
  assert.match(read("src/layouts/Base.astro"), /floatLabel=\{t\("download.float"\)\}/);
  assert.match(read("src/components/vue/ScrollDownload.vue"), /DownloadButton compact dropdown/);
  assert.equal(JSON.parse(read("src/i18n/messages/en.json")).download.float, "Download Orso");
  assert.match(read("src/pages/[...locale]/try.astro"), /header=\{false\}/);
  assert.doesNotMatch(read("src/layouts/Base.astro"), /AskAi/);
});

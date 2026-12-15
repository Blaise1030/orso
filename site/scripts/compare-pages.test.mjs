import assert from "node:assert/strict";
import { test } from "node:test";
import { readFileSync } from "node:fs";
import { join, resolve } from "node:path";

// Runs after `npm run build` (see `npm test`).
const dist = join(resolve(import.meta.dirname, ".."), "dist");
const read = (path) => readFileSync(join(dist, path), "utf8");
const ids = ["builder-io", "decap-tina", "astro-cms"];

test("comparison pages show a review date, a table and cited sources", () => {
  for (const id of ids) {
    const page = read(`compare/${id}/index.html`);
    assert.match(page, /Reviewed 15 December 2026/, id);
    assert.match(page, /<table[\s\S]*<th scope="row"/, id);
    assert.match(page, /<a class="link" href="https:\/\/[^"]+" rel="noopener noreferrer"/, id);
  }
  const index = read("compare/index.html");
  for (const id of ids) assert.match(index, new RegExp(`href="/compare/${id}/"`));
});

test("comparison pages are linked from the footer, the sitemap and llms.txt", () => {
  assert.match(read("index.html"), /id="site-footer"[\s\S]*href="\/compare\/"/);
  const sitemap = read("sitemap.xml");
  const llms = read("llms.txt");
  for (const path of ["/compare/", ...ids.map((id) => `/compare/${id}/`)]) {
    assert.match(sitemap, new RegExp(`<loc>[^<]*${path}</loc>`), path);
    assert.match(llms, new RegExp(`\\]\\([^)]*${path}\\)`), path);
  }
});

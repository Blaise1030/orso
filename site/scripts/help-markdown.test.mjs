import assert from "node:assert/strict";
import { test } from "node:test";
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { join, resolve } from "node:path";

const root = resolve(import.meta.dirname, "..");
const dist = (path) => readFileSync(join(root, "dist", path), "utf8");
const ids = readdirSync(join(root, "src/content/helpDocs/en")).filter((f) => f.endsWith(".md")).map((f) => f.slice(0, -3));

test("every help article has a Markdown version its page and llms.txt link to", () => {
  const map = dist("llms.txt");
  for (const id of ids) {
    const text = dist(`help/${id}.md`);
    assert.match(text, /^# \S/, id);
    assert.doesNotMatch(text, /^(category|order): /m, `${id} shows its frontmatter`);
    assert.doesNotMatch(text, /\]\((\/|\.\.)/, `${id} has a link that only works on the site`);
    for (const [, linked] of text.matchAll(/\/help\/([a-z0-9-]+)\.md/g)) assert.ok(existsSync(join(root, "dist/help", `${linked}.md`)), `${id} links to ${linked}`);
    assert.ok(map.includes(`/help/${id}.md)`), `llms.txt lacks ${id}`);
    assert.ok(dist(`help/${id}/index.html`).includes(`href="/help/${id}.md"`), `${id}'s page doesn't link its Markdown`);
  }
});

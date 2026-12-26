// The header GitHub control shows the repo's star count, or 0 when there are none.
import assert from "node:assert/strict";
import { test } from "node:test";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { githubStarCount, repoSlugFromUrl, resetGithubStarCount } from "../src/lib/githubStars.ts";

const root = resolve(import.meta.dirname, "..");
const read = (path) => readFileSync(resolve(root, path), "utf8");
const href = "https://github.com/Blaise1030/orso";

test("repo slug comes from the GitHub URL", () => {
  assert.equal(repoSlugFromUrl(href), "Blaise1030/orso");
  assert.equal(repoSlugFromUrl("https://github.com/Blaise1030/orso.git"), "Blaise1030/orso");
  assert.equal(repoSlugFromUrl("https://example.com/Blaise1030/orso"), undefined);
});

test("a repo with stars reports that count", async () => {
  resetGithubStarCount();
  const count = await githubStarCount(href, async () => ({
    ok: true,
    json: async () => ({ stargazers_count: 12 }),
  }));
  assert.equal(count, 12);
});

test("a repo with no stars shows 0", async () => {
  resetGithubStarCount();
  const count = await githubStarCount(href, async () => ({
    ok: true,
    json: async () => ({ stargazers_count: 0 }),
  }));
  assert.equal(count, 0);
});

test("a failed GitHub request shows 0", async () => {
  resetGithubStarCount();
  const count = await githubStarCount(href, async () => ({
    ok: false,
    json: async () => ({}),
  }));
  assert.equal(count, 0);
});

test("the header GitHub button shows the star count", () => {
  const source = read("src/layouts/Base.astro");
  assert.match(source, /githubStarCount/);
  assert.match(source, /label=\{String\(stars\)\}/);
  assert.match(source, /nav\.githubStars/);
  const messages = JSON.parse(read("src/i18n/messages/en.json"));
  assert.equal(messages.nav.githubStars.one, "GitHub, {count} star");
  assert.equal(messages.nav.githubStars.other, "GitHub, {count} stars");
});

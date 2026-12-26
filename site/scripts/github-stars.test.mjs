// The header GitHub control is a Star on GitHub link with the mark, and no star count.
import assert from "node:assert/strict";
import { test } from "node:test";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";

const root = resolve(import.meta.dirname, "..");
const read = (path) => readFileSync(resolve(root, path), "utf8");

test("the header GitHub button says Star on GitHub and shows no star count", () => {
  const source = read("src/layouts/Base.astro");
  assert.match(source, /nav\.starOnGithub/);
  assert.match(source, /nav\.starOnGithubShort/);
  assert.match(source, /i-simple-icons-github/);
  assert.doesNotMatch(source, /githubStarCount/);
  assert.doesNotMatch(source, /data-github-star-count/);
  assert.doesNotMatch(source, /nav\.githubStars/);
  assert.doesNotMatch(source, /refreshGithubStars/);
  const messages = JSON.parse(read("src/i18n/messages/en.json"));
  assert.equal(messages.nav.starOnGithub, "Star on GitHub");
  assert.equal(messages.nav.starOnGithubShort, "Star");
  assert.equal(messages.nav.githubStars, undefined);
});

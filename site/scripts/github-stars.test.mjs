// The header GitHub control shows the repo's star count, or 0 when there are none.
import assert from "node:assert/strict";
import { test } from "node:test";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { githubStarCount, repoSlugFromUrl, resetGithubStarCount } from "../src/lib/githubStars.ts";
import { refreshGithubStars } from "../src/lib/githubStarsClient.ts";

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

test("a later star count replaces a cached 0 after the cache expires", async () => {
  resetGithubStarCount();
  let stars = 0;
  let now = 0;
  const fetchImpl = async () => ({
    ok: true,
    json: async () => ({ stargazers_count: stars }),
  });
  const opts = { now: () => now, ttlMs: 1000 };
  assert.equal(await githubStarCount(href, fetchImpl, opts), 0);
  stars = 1;
  now = 500;
  assert.equal(await githubStarCount(href, fetchImpl, opts), 0);
  now = 1001;
  assert.equal(await githubStarCount(href, fetchImpl, opts), 1);
});

test("a failed request is retried instead of sticking at 0", async () => {
  resetGithubStarCount();
  let ok = false;
  const fetchImpl = async () => ({
    ok,
    json: async () => ({ stargazers_count: 1 }),
  });
  assert.equal(await githubStarCount(href, fetchImpl), 0);
  ok = true;
  assert.equal(await githubStarCount(href, fetchImpl), 1);
});

test("the browser refresh writes the live count onto the header link", async () => {
  const countEl = { textContent: "0" };
  const attrs = { "aria-label": "Star on GitHub, 0 stars" };
  const link = {
    href,
    dataset: {
      githubHref: href,
      starLabelOne: "Star on GitHub, {count} star",
      starLabelOther: "Star on GitHub, {count} stars",
    },
    querySelector: (sel) => (sel === "[data-github-star-count]" ? countEl : null),
    setAttribute: (name, value) => {
      attrs[name] = value;
    },
  };
  await refreshGithubStars(
    { querySelector: (sel) => (sel === "a[data-github-stars]" ? link : null) },
    async () => ({ ok: true, json: async () => ({ stargazers_count: 1 }) }),
  );
  assert.equal(countEl.textContent, "1");
  assert.equal(attrs["aria-label"], "Star on GitHub, 1 star");
});

test("the header GitHub button shows the star count", () => {
  const source = read("src/layouts/Base.astro");
  assert.match(source, /githubStarCount/);
  assert.match(source, /nav\.starOnGithub/);
  assert.match(source, /data-github-star-count/);
  assert.match(source, /nav\.githubStars/);
  assert.match(source, /data-github-stars/);
  assert.match(source, /refreshGithubStars/);
  const messages = JSON.parse(read("src/i18n/messages/en.json"));
  assert.equal(messages.nav.starOnGithub, "Star on GitHub");
  assert.equal(messages.nav.githubStars.one, "Star on GitHub, {count} star");
  assert.equal(messages.nav.githubStars.other, "Star on GitHub, {count} stars");
});

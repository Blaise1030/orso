// Checks the static build in out/ (`npm test` builds it first): the site has exactly the
// pages /, /posts/ and /posts/<slug>/ for each post, and the posts index lists every post.
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { test } from "node:test";
import { getPosts } from "../src/lib/posts.js";

const out = path.resolve("out");
const posts = getPosts();

test("the build has exactly the home page, the posts index and one page per post", () => {
  const pages = fs
    .readdirSync(out, { recursive: true })
    .filter((file) => path.basename(file) === "index.html")
    .map((file) => `/${path.dirname(file)}/`.replace(/^\/\.\/$/, "/"))
    // Next adds these error pages to every build.
    .filter((route) => route !== "/404/" && route !== "/_not-found/")
    .sort();
  assert.deepEqual(pages, ["/", "/posts/", ...posts.map((post) => `/posts/${post.slug}/`)].sort());
});

test("the posts index links every post by its title", () => {
  const html = fs.readFileSync(path.join(out, "posts/index.html"), "utf8");
  assert.ok(posts.length >= 2, "the starter ships at least two sample posts");
  for (const post of posts) {
    assert.ok(html.includes(`href="/posts/${post.slug}/"`), `no link to ${post.slug}`);
    assert.ok(html.includes(`>${post.title}</a>`), `no title ${post.title}`);
  }
});

test("every page shares the one layout, src/app/layout.js", () => {
  const layouts = fs.readdirSync("src/app", { recursive: true }).filter((file) => /^layout\.[jt]sx?$/.test(path.basename(file)));
  assert.deepEqual(layouts, ["layout.js"]);
});

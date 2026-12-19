// Checks the static build in .output/public (`npm test` builds it first): the site has exactly the
// pages /, /posts/ and /posts/<slug>/ for each post, all in the one layout, and the posts index
// lists every post.
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { test } from "node:test";

const out = path.resolve(".output/public");
// Read from the Markdown files themselves, not through Nuxt Content, which the build uses.
// shortcut: titles are compared as written, so one with JSON escapes or HTML characters fails here.
const posts = fs
  .readdirSync("src/content/posts")
  .filter((file) => file.endsWith(".md"))
  .map((file) => {
    const title = fs.readFileSync(path.join("src/content/posts", file), "utf8").match(/^title:\s*"?(.*?)"?\s*$/m)[1];
    return { slug: file.slice(0, -3), title };
  });
// Nuxt adds these fallback pages to every static build.
const fallbackPages = new Set(["/200.html", "/404.html"]);
const pages = fs
  .readdirSync(out, { recursive: true })
  .filter((file) => file.endsWith(".html") && !file.startsWith("_nuxt"))
  .map((file) => (path.basename(file) === "index.html" ? `/${path.dirname(file)}/`.replace(/^\/\.\/$/, "/") : `/${file}`))
  .filter((route) => !fallbackPages.has(route))
  .sort();

test("the build has exactly the home page, the posts index and one page per post", () => {
  assert.ok(posts.length >= 2, "the starter ships at least two sample posts");
  assert.deepEqual(pages, ["/", "/posts/", ...posts.map((post) => `/posts/${post.slug}/`)].sort());
});

test("the only pages are the home page, the posts index and a post", () => {
  // Nuxt prerenders only the pages a link reaches, so the build alone would miss an unlinked page.
  const files = fs.readdirSync("src/pages", { recursive: true }).filter((file) => file.endsWith(".vue"));
  assert.deepEqual(files.sort(), ["index.vue", "posts/[slug].vue", "posts/index.vue"]);
});

test("the posts index links every post by its title", () => {
  const html = fs.readFileSync(path.join(out, "posts/index.html"), "utf8");
  for (const post of posts) {
    assert.match(html, new RegExp(`<a href="/posts/${post.slug}/"[^>]*>${post.title}</a>`), `no link to ${post.slug}`);
  }
});

test("every page shares the one layout, src/app.vue", () => {
  assert.ok(!fs.existsSync("src/layouts"), "the layout is src/app.vue, not a layouts folder");
  for (const route of pages) {
    const html = fs.readFileSync(path.join(out, route.endsWith("/") ? `${route}index.html` : route), "utf8");
    assert.match(html, /<a [^>]*class="[^"]*\bbrand\b/, `${route} is not in the layout`);
  }
});

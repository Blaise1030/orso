// Checks the static build in build/ (`npm test` builds it first): the site has exactly the
// pages /, /posts/ and /posts/<slug>/ for each post, all in the one layout, and the posts index
// lists every post.
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { test } from "node:test";

const out = path.resolve("build");
// Read from the Markdown files themselves, not through src/lib/posts.js, which the build uses.
// shortcut: titles are compared as written, so one with JSON escapes or HTML characters fails here.
const posts = fs
  .readdirSync("src/content/posts")
  .filter((file) => file.endsWith(".md"))
  .map((file) => {
    const title = fs.readFileSync(path.join("src/content/posts", file), "utf8").match(/^title:\s*"?(.*?)"?\s*$/m)[1];
    return { slug: file.slice(0, -3), title };
  });
const pages = fs
  .readdirSync(out, { recursive: true })
  .filter((file) => file.endsWith(".html") && !file.startsWith("_app"))
  .map((file) => (path.basename(file) === "index.html" ? `/${path.dirname(file)}/`.replace(/^\/\.\/$/, "/") : `/${file}`))
  .sort();

test("the build has exactly the home page, the posts index and one page per post", () => {
  assert.ok(posts.length >= 2, "the starter ships at least two sample posts");
  assert.deepEqual(pages, ["/", "/posts/", ...posts.map((post) => `/posts/${post.slug}/`)].sort());
});

test("src/routes holds only the three routes (an endpoint leaves no HTML page to count)", () => {
  const routes = fs
    .readdirSync("src/routes", { recursive: true })
    .filter((file) => /^\+(page|server)\b/.test(path.basename(file)))
    .map((file) => `/${path.dirname(file)}/`.replace(/^\/\.\/$/, "/"));
  assert.deepEqual([...new Set(routes)].sort(), ["/", "/posts/", "/posts/[slug]/"]);
});

test("the posts index links every post by its title", () => {
  const html = fs.readFileSync(path.join(out, "posts/index.html"), "utf8");
  for (const post of posts) {
    assert.ok(html.includes(`<a href="/posts/${post.slug}/">${post.title}</a>`), `no link to ${post.slug}`);
  }
});

test("every page shares the one layout, src/routes/+layout.svelte", () => {
  const layouts = fs.readdirSync("src/routes", { recursive: true }).filter((file) => path.basename(file).startsWith("+layout"));
  assert.deepEqual(layouts.sort(), ["+layout.js", "+layout.svelte"]);
  for (const route of pages) {
    const html = fs.readFileSync(path.join(out, `${route}index.html`), "utf8");
    assert.ok(html.includes('class="brand"'), `${route} is not in the layout`);
  }
});

test("no post's Markdown ships to the browser: pages are prerendered on the server", () => {
  const assets = fs.readdirSync(path.join(out, "_app"), { recursive: true }).filter((file) => file.endsWith(".js"));
  for (const file of fs.readdirSync("src/content/posts")) {
    const body = fs.readFileSync(path.join("src/content/posts", file), "utf8").split(/^---$/m).pop().trim().slice(0, 40);
    for (const asset of assets) {
      assert.ok(!fs.readFileSync(path.join(out, "_app", asset), "utf8").includes(body), `${file} is in _app/${asset}`);
    }
  }
});

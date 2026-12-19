// Checks the static build in dist/client/ (`npm test` builds it first): the site has exactly the
// pages /, /posts/ and /posts/<slug>/ for each post, all in the one layout, the posts index lists
// every post, and no post's text or the Markdown parser ships in the browser's JavaScript.
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { test } from "node:test";

const out = path.resolve("dist/client");
// Read from the Markdown files themselves, not through src/posts.js, which the build uses.
// shortcut: titles are compared as written, so one with JSON escapes or HTML characters fails here.
const posts = fs
  .readdirSync("src/content/posts")
  .filter((file) => file.endsWith(".md"))
  .map((file) => {
    const source = fs.readFileSync(path.join("src/content/posts", file), "utf8");
    const title = source.match(/^title:\s*"?(.*?)"?\s*$/m)[1];
    return { slug: file.slice(0, -3), title, body: source.split(/^---$/m).pop().trim().slice(0, 40) };
  });
const pages = fs
  .readdirSync(out, { recursive: true })
  .filter((file) => file.endsWith(".html"))
  .map((file) => (path.basename(file) === "index.html" ? `/${path.dirname(file)}/`.replace(/^\/\.\/$/, "/") : `/${file}`))
  .sort();

test("the build has exactly the home page, the posts index and one page per post", () => {
  assert.ok(posts.length >= 2, "the starter ships at least two sample posts");
  assert.deepEqual(pages, ["/", "/posts/", ...posts.map((post) => `/posts/${post.slug}/`)].sort());
});

test("src/routes/ holds only the root layout and the three pages", () => {
  const routes = fs.readdirSync("src/routes", { recursive: true }).filter((file) => file.includes("."));
  assert.deepEqual(routes.map((file) => file.split(path.sep).join("/")).sort(), ["__root.jsx", "index.jsx", "posts/$slug.jsx", "posts/index.jsx"]);
});

test("the posts index links every post by its title", () => {
  const html = fs.readFileSync(path.join(out, "posts/index.html"), "utf8");
  for (const post of posts) {
    assert.ok(html.includes(`<a href="/posts/${post.slug}/">${post.title}</a>`), `no link to ${post.slug}`);
  }
});

test("every page is in the one layout, src/routes/__root.jsx", () => {
  // The header is drawn by __root.jsx alone, not copied into a page.
  for (const file of ["index.jsx", "posts/index.jsx", "posts/$slug.jsx"]) {
    assert.ok(!fs.readFileSync(path.join("src/routes", file), "utf8").includes('className="brand"'), `src/routes/${file} draws its own header`);
  }
  for (const route of pages) {
    const html = fs.readFileSync(path.join(out, `${route}index.html`), "utf8");
    assert.ok(html.includes('class="brand"'), `${route} is not in the layout`);
  }
});

test("no post's text, and not the Markdown parser, ships in the browser's JavaScript", () => {
  const assets = fs.readdirSync(out, { recursive: true }).filter((file) => file.endsWith(".js"));
  assert.ok(assets.length > 0, "no JavaScript in the build");
  for (const asset of assets) {
    const js = fs.readFileSync(path.join(out, asset), "utf8");
    // An error message of marked's own.
    assert.ok(!js.includes("input parameter is undefined or null"), `marked is in ${asset}`);
    for (const post of posts) {
      // The title is plain text, so it also catches a post shipped as rendered HTML.
      assert.ok(!js.includes(post.body) && !js.includes(post.title), `${post.slug} is in ${asset}`);
    }
  }
});

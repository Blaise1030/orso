// Checks the static build in build/client/ (`npm test` builds it first): the site has exactly the
// pages /, /posts/ and /posts/<slug>/ for each post, all in the one layout, the posts index lists
// every post, and no post's text ships in the browser's JavaScript.
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { test } from "node:test";
import routes from "../app/routes.js";
import config from "../react-router.config.js";

const out = path.resolve("build/client");
// Read from the Markdown files themselves, not through app/posts.server.js, which the build uses.
// shortcut: titles are compared as written, so one with JSON escapes or HTML characters fails here.
const posts = fs
  .readdirSync("src/content/posts")
  .filter((file) => file.endsWith(".md"))
  .map((file) => {
    const source = fs.readFileSync(path.join("src/content/posts", file), "utf8");
    const title = source.match(/^title:\s*"?(.*?)"?\s*$/m)[1];
    return { slug: file.slice(0, -3), title, body: source.split(/^---$/m).pop().trim().slice(0, 40) };
  });
// __spa-fallback.html is React Router's shell for addresses that have no page; hosts serve it for a 404.
const pages = fs
  .readdirSync(out, { recursive: true })
  .filter((file) => file.endsWith(".html") && file !== "__spa-fallback.html")
  .map((file) => (path.basename(file) === "index.html" ? `/${path.dirname(file)}/`.replace(/^\/\.\/$/, "/") : `/${file}`))
  .sort();

test("the build has exactly the home page, the posts index and one page per post", () => {
  assert.ok(posts.length >= 2, "the starter ships at least two sample posts");
  assert.deepEqual(pages, ["/", "/posts/", ...posts.map((post) => `/posts/${post.slug}/`)].sort());
});

test("only Markdown files in src/content/posts/ get a page (not .DS_Store or other files)", () => {
  const stray = "src/content/posts/.DS_Store";
  fs.writeFileSync(stray, "");
  try {
    assert.deepEqual(config.prerender().sort(), ["/", "/posts/", ...posts.map((post) => `/posts/${post.slug}/`)].sort());
  } finally {
    fs.rmSync(stray);
  }
});

test("app/routes.js holds only the three routes, none nested in another layout", () => {
  assert.deepEqual(
    routes.map((r) => ({ path: r.path ?? "/", children: r.children })),
    [
      { path: "/", children: undefined },
      { path: "posts", children: undefined },
      { path: "posts/:slug", children: undefined },
    ],
  );
});

test("the posts index links every post by its title", () => {
  const html = fs.readFileSync(path.join(out, "posts/index.html"), "utf8");
  for (const post of posts) {
    assert.ok(html.includes(`<a href="/posts/${post.slug}/">${post.title}</a>`), `no link to ${post.slug}`);
  }
});

test("every page is in the one layout, app/root.jsx", () => {
  // The header is drawn by root.jsx alone, not copied into a route.
  for (const file of fs.readdirSync("app/routes")) {
    assert.ok(!fs.readFileSync(path.join("app/routes", file), "utf8").includes('className="brand"'), `app/routes/${file} draws its own header`);
  }
  for (const route of pages) {
    const html = fs.readFileSync(path.join(out, `${route}index.html`), "utf8");
    assert.ok(html.includes('class="brand"'), `${route} is not in the layout`);
  }
});

test("no post's text ships in the browser's JavaScript: loaders run at build time", () => {
  const assets = fs.readdirSync(out, { recursive: true }).filter((file) => file.endsWith(".js"));
  assert.ok(assets.length > 0, "no JavaScript in the build");
  for (const post of posts) {
    for (const asset of assets) {
      const js = fs.readFileSync(path.join(out, asset), "utf8");
      // The title is plain text, so it also catches a post shipped as rendered HTML.
      assert.ok(!js.includes(post.body) && !js.includes(post.title), `${post.slug} is in ${asset}`);
    }
  }
});

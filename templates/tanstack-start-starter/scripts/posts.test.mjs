// Checks src/posts.js reads front matter the way Orso writes it. The glob itself is Vite's;
// these tests give sortPosts the path → text map the glob returns.
import assert from "node:assert/strict";
import { test } from "node:test";
import { sortPosts } from "../src/posts.js";

// Out of order on purpose: sortPosts puts them newest first.
const posts = sortPosts({
  "/src/content/posts/typed.md": "---\ntitle: true\ndate: 2026\n---\n",
  "/src/content/posts/empty.md": "---\n---\nOnly a body\n",
  "/src/content/posts/orso.md": '---\ntitle: "It\'s here: \\"quoted\\""\ndate: "2026-12-19"\n---\n\nBody **text**.\n',
  "/src/content/posts/plain.md": "---\ntitle: Plain title\ndate: 2026-12-01\nslug: elsewhere\nbody: not the body\n---\nPlain body\n",
});
const post = (slug) => posts.find((p) => p.slug === slug);

test("reads the JSON values Orso writes", () => {
  assert.deepEqual(post("orso"), { slug: "orso", title: 'It\'s here: "quoted"', date: "2026-12-19", body: "\nBody **text**.\n" });
});

test("reads plain values as text, and the file name stays the slug", () => {
  assert.deepEqual(post("plain"), { slug: "plain", title: "Plain title", date: "2026-12-01", body: "Plain body\n" });
});

test("keeps a value that JSON would read as a boolean or number as text", () => {
  assert.equal(post("typed").title, "true");
  assert.equal(post("typed").date, "2026");
});

test("an empty front matter leaves only the body", () => {
  assert.deepEqual(post("empty"), { slug: "empty", title: "", date: "", body: "Only a body\n" });
});

test("lists posts newest first", () => {
  assert.deepEqual(posts.map((p) => p.slug), ["orso", "plain", "typed", "empty"]);
});

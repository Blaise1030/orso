// Checks src/lib/posts.js reads front matter the way Orso writes it, on posts in a temporary folder.
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";

const root = fs.mkdtempSync(path.join(os.tmpdir(), "posts-"));
process.on("exit", () => fs.rmSync(root, { recursive: true, force: true }));
fs.mkdirSync(path.join(root, "src/content/posts"), { recursive: true });
const write = (name, text) => fs.writeFileSync(path.join(root, "src/content/posts", name), text);
write("orso.md", '---\ntitle: "It\'s here: \\"quoted\\""\ndate: "2026-12-19"\n---\n\nBody **text**.\n');
write("plain.md", "---\ntitle: Plain title\ndate: 2026-12-01\nslug: elsewhere\nbody: not the body\n---\nPlain body\n");
write("typed.md", "---\ntitle: true\ndate: 2026\n---\n");
write("empty.md", "---\n---\nOnly a body\n");
process.chdir(root);
const { getPost, getPosts } = await import("../src/lib/posts.js");

test("reads the JSON values Orso writes", () => {
  assert.deepEqual(getPost("orso"), { slug: "orso", title: 'It\'s here: "quoted"', date: "2026-12-19", body: "\nBody **text**.\n" });
});

test("reads plain values as text, and the file name stays the slug", () => {
  assert.deepEqual(getPost("plain"), { slug: "plain", title: "Plain title", date: "2026-12-01", body: "Plain body\n" });
});

test("keeps a value that JSON would read as a boolean or number as text", () => {
  assert.equal(getPost("typed").title, "true");
  assert.equal(getPost("typed").date, "2026");
});

test("an empty front matter leaves only the body", () => {
  assert.deepEqual(getPost("empty"), { slug: "empty", title: "", date: "", body: "Only a body\n" });
});

test("lists posts newest first, and finds no post outside the folder", () => {
  assert.deepEqual(getPosts().map((post) => post.slug), ["orso", "plain", "typed", "empty"]);
  assert.equal(getPost("../../package"), undefined);
});

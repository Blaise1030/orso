import { notFound } from "@tanstack/react-router";
import { createServerFn } from "@tanstack/react-start";
import { marked } from "marked";

// Front matter is one `key: value` per line. Orso writes each value as JSON (`date: "2026-11-20"`);
// any other value (`title: Hello`, `title: true`) is read as the text it is.
// shortcut: no YAML lists, nesting, comments or single quotes; add a YAML parser if posts need them.
function value(text) {
  try {
    const parsed = JSON.parse(text);
    if (typeof parsed === "string") return parsed;
  } catch {
    // Not JSON: plain text.
  }
  return text;
}

/** One post from its slug (the file name without `.md`) and the file's text. */
function parse(slug, source) {
  const [, head = "", body = source] = source.match(/^---\r?\n(?:([\s\S]*?)\r?\n)?---\r?\n?([\s\S]*)$/) ?? [];
  const fields = { title: "", date: "" };
  for (const line of head.split(/\r?\n/)) {
    const [, key, text] = line.match(/^(\w+):\s*(.*)$/) ?? [];
    if (key) fields[key] = value(text.trim());
  }
  // The file name is the slug, whatever the front matter says.
  return { ...fields, slug, body };
}

/** The posts in `files` (path → text), newest first. */
export function sortPosts(files) {
  return Object.entries(files)
    .map(([file, source]) => parse(file.replace(/^.*\/|\.md$/g, ""), source))
    .sort((a, b) => String(b.date).localeCompare(String(a.date)) || String(a.title).localeCompare(String(b.title)));
}

// Every post in src/content/posts/, newest first. Vite adds a new file to the glob in dev.
// shortcut: parses every post on each call; cache it if a site grows to hundreds of posts.
function readPosts() {
  return sortPosts(import.meta.glob("/src/content/posts/*.md", { query: "?raw", import: "default", eager: true }));
}

// Server functions run only on the server (at build time for the static site): the browser gets
// their result, never the Markdown files or marked.

/** Each post's slug, title and date, newest first. */
export const getPosts = createServerFn().handler(() => readPosts().map(({ slug, title, date }) => ({ slug, title, date })));

/** One post, its body as HTML; a 404 when src/content/posts/<slug>.md doesn't exist. */
export const getPost = createServerFn()
  .validator((slug) => String(slug))
  .handler(({ data: slug }) => {
    const post = readPosts().find((p) => p.slug === slug);
    if (!post) throw notFound();
    return { title: post.title, date: post.date, html: marked.parse(post.body) };
  });

import fs from "node:fs";
import path from "node:path";

const dir = path.join(process.cwd(), "src/content/posts");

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

function read(file) {
  const source = fs.readFileSync(path.join(dir, file), "utf8");
  const [, head = "", body = source] = source.match(/^---\r?\n(?:([\s\S]*?)\r?\n)?---\r?\n?([\s\S]*)$/) ?? [];
  const fields = { title: "", date: "" };
  for (const line of head.split(/\r?\n/)) {
    const [, key, text] = line.match(/^(\w+):\s*(.*)$/) ?? [];
    if (key) fields[key] = value(text.trim());
  }
  // The file name is the slug, whatever the front matter says.
  return { ...fields, slug: file.replace(/\.md$/, ""), body };
}

/** Every post in src/content/posts/, newest first. */
export function getPosts() {
  return fs
    .readdirSync(dir)
    .filter((file) => file.endsWith(".md"))
    .map(read)
    .sort((a, b) => String(b.date).localeCompare(String(a.date)) || String(a.title).localeCompare(String(b.title)));
}

/** The post whose file is src/content/posts/<slug>.md, or undefined. */
export function getPost(slug) {
  return getPosts().find((post) => post.slug === slug);
}

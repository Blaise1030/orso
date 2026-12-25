import { parse } from "yaml";
import type { ContentCollection, ContentEntry, ContentEntrySummary, FieldDescriptor } from "@/core/types";

/**
 * The demo's Content tab: the marketing site's own Markdown (`site/src/content`), read at build
 * time, so a visitor sees real files and a real front matter form. Saves change the in-memory
 * copy only, for as long as the page stays open.
 */
const files = {
  blog: import.meta.glob("../../../site/src/content/blog/en/*.md", { query: "?raw", import: "default", eager: true }),
  helpDocs: import.meta.glob("../../../site/src/content/helpDocs/en/*.md", { query: "?raw", import: "default", eager: true }),
} as Record<string, Record<string, string>>;

const str = (label: string, extra: Partial<FieldDescriptor> = {}): FieldDescriptor => ({ type: "string", required: true, label, ...extra });
const list = (label: string): FieldDescriptor => ({ type: "array", required: false, label, items: str(label, { required: false }) });

const COLLECTIONS: ContentCollection[] = [
  {
    name: "blog",
    label: "Blog posts",
    loader: { base: "src/content/blog/en", pattern: "*.md" },
    kind: "markdown",
    editable: true,
    supportedForEditing: true,
    hasPreviewPath: true,
    reason: null,
    operations: { create: true, rename: true, delete: true },
    fields: {
      type: "object",
      required: true,
      properties: {
        title: str("Title"),
        description: str("Description", { multiline: true }),
        pubDate: { type: "date", required: true, label: "Publish date" },
        categories: list("Categories"),
        tags: list("Tags"),
      },
    },
    view: { fields: ["title", "pubDate"], primary: "title", sort: ["pubDate"], search: ["title"], default: { sort: "pubDate", order: "desc" } },
  },
  {
    name: "helpDocs",
    label: "Help articles",
    loader: { base: "src/content/helpDocs/en", pattern: "*.md" },
    kind: "markdown",
    editable: true,
    supportedForEditing: true,
    hasPreviewPath: true,
    reason: null,
    operations: { create: true, rename: true, delete: true },
    fields: {
      type: "object",
      required: true,
      properties: {
        title: str("Title"),
        description: str("Description", { multiline: true }),
        category: str("Category"),
        order: { type: "number", required: true, label: "Order" },
      },
    },
    view: { fields: ["title", "category"], primary: "title", sort: ["order"], search: ["title"], default: { sort: "order", order: "asc" } },
  },
];

const PREVIEW_PATH: Record<string, (id: string) => string> = {
  blog: (id) => `/blog/${id}/`,
  helpDocs: (id) => `/help/${id}/`,
};

function split(source: string): { fields: Record<string, unknown>; body: string } {
  const m = source.match(/^---\r?\n([\s\S]*?)\r?\n---\r?\n?([\s\S]*)$/);
  if (!m) return { fields: {}, body: source };
  const fields = parse(m[1]!);
  return { fields: fields && typeof fields === "object" ? (fields as Record<string, unknown>) : {}, body: m[2]! };
}

const entries = new Map<string, ContentEntry>();
for (const collection of COLLECTIONS) {
  for (const [file, source] of Object.entries(files[collection.name] ?? {})) {
    const id = file.split("/").at(-1)!.replace(/\.md$/, "");
    const { fields, body } = split(source);
    entries.set(`${collection.name}/${id}`, {
      collection: collection.name,
      id,
      path: `${collection.loader.base}/${id}.md`,
      kind: "markdown",
      source,
      fields,
      body,
      branch: "draft/launch-week",
      hash: `demo-${collection.name}-${id}`,
    });
  }
}

const inCollection = (name: string) => [...entries.values()].filter((e) => e.collection === name);

function summary(entry: ContentEntry): ContentEntrySummary {
  const view = COLLECTIONS.find((c) => c.name === entry.collection)?.view;
  const values = Object.fromEntries((view?.fields ?? []).map((key) => [key, entry.fields?.[key]]));
  return { collection: entry.collection, id: entry.id, path: entry.path, kind: entry.kind, values };
}

export const contentCatalog = () => ({
  collections: COLLECTIONS,
  nav: COLLECTIONS.map((c) => ({ name: c.name, label: c.label, type: "collection" as const })),
  media: null,
});
export const contentEntries = (collection: string) => ({ entries: inCollection(collection).map(summary) });
export const contentEntry = (collection: string, id: string) => entries.get(`${collection}/${id}`) ?? null;
export const contentPreviewPath = (collection: string, id: string) => ({ path: PREVIEW_PATH[collection]?.(id) ?? "/" });

/** A save: the edited front matter and body replace the in-memory copy. */
export function saveEntry(update: { collection: string; id: string; fields: Record<string, unknown>; body?: string }) {
  const current = entries.get(`${update.collection}/${update.id}`);
  if (!current) return null;
  const next: ContentEntry = { ...current, fields: update.fields, body: update.body ?? current.body, hash: `${current.hash}+` };
  entries.set(`${update.collection}/${update.id}`, next);
  return next;
}

/** The assistant's new post: a draft in the blog collection, with front matter like the others. */
export function addBlogPost() {
  const id = "launch-week-recap";
  const fields = {
    title: "Launch week: what we shipped",
    description: "Five days, five releases: forms, preview, the agent, reviews and publishing.",
    pubDate: new Date().toISOString().slice(0, 10),
    categories: ["announcements"],
    tags: ["launch week"],
  };
  const body = "## Five days, five releases\n\nThis week we shipped a feature a day. Here is what each one does and why we built it.\n\n- **Monday:** forms for every collection\n- **Tuesday:** a live preview beside the editor\n- **Wednesday:** an agent for your content team\n- **Thursday:** reviews on every change\n- **Friday:** publishing through a pull request\n";
  const path = `src/content/blog/en/${id}.md`;
  const source = `---\ntitle: "${fields.title}"\ndescription: "${fields.description}"\npubDate: "${fields.pubDate}"\ncategories: ["announcements"]\ntags: ["launch week"]\n---\n${body}`;
  entries.set(`blog/${id}`, { collection: "blog", id, path, kind: "markdown", source, fields, body, branch: "draft/launch-week", hash: `demo-blog-${id}` });
  return { id, path, title: fields.title };
}

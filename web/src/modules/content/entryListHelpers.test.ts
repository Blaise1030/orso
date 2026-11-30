import { describe, expect, it } from "vitest";
import type { ContentEntrySummary, ContentView } from "@/core/types";
import { applyFilters, cellTags, withDefaults, tagColor, filterEntries, filterGroups, formatCell, opLabel, primaryField, sortEntries, columnLabel, fieldAt } from "./entryList";
import { humanize } from "./labels";
import type { FieldDescriptor } from "@/core/types";

const view: ContentView = {
  fields: ["title", "date"],
  search: ["title"],
  sort: ["date", "title"],
  default: { sort: "date", order: "desc" },
};

const row = (id: string, values?: Record<string, unknown>): ContentEntrySummary => ({
  collection: "posts",
  id,
  path: `src/content/posts/${id}.md`,
  kind: "markdown",
  values,
});

it("filters by title value when view.search is title", () => {
  const rows = [
    row("a", { title: "Hello World" }),
    row("b", { title: "Other" }),
  ];
  expect(filterEntries(rows, "hello", view).map(r => r.id)).toEqual(["a"]);
});

it("sorts by date desc using view.default", () => {
  const rows = [
    row("old", { date: "2024-01-01", title: "A" }),
    row("new", { date: "2026-01-01", title: "B" }),
  ];
  expect(sortEntries(rows, view).map(r => r.id)).toEqual(["new", "old"]);
});

it("formatCell renders Yes/No and empty", () => {
  expect(formatCell(true)).toBe("Yes");
  expect(formatCell(false)).toBe("No");
  expect(formatCell(null)).toBe("");
  expect(formatCell(undefined)).toBe("");
});

it("primaryField defaults to title when listed, else id", () => {
  expect(primaryField({ fields: ["title", "date"] })).toBe("title");
  expect(primaryField({ fields: ["date"], primary: "date" })).toBe("date");
  expect(primaryField({ fields: ["date"] })).toBe("id");
});

describe("configured columns", () => {
  const schema = {
    type: "object", required: true,
    properties: {
      title: { type: "string", required: true, label: "Headline" },
      draft: { type: "boolean", required: false },
      date: { type: "date", required: true },
      author: { type: "reference", required: false, collection: "people" },
      cover: { type: "image", required: false },
      tags: { type: "array", required: false, items: { type: "string", required: true } },
      seo: { type: "object", required: false, properties: { metaTitle: { type: "string", required: false, label: "SEO title" } } },
    },
  } as FieldDescriptor;

  it("labels columns from the field config, else the readable name", () => {
    expect(columnLabel(schema, "title")).toBe("Headline");
    expect(columnLabel(schema, "seo.metaTitle")).toBe("SEO title");
    expect(columnLabel(schema, "draft")).toBe("Draft");
    expect(columnLabel(schema, "id")).toBe("Name");
    expect(columnLabel(undefined, "publishedAt")).toBe(humanize("publishedAt"));
  });

  it("formats cells by the field's type", () => {
    const f = (path: string) => fieldAt(schema, path);
    expect(formatCell(true, f("draft"))).toBe("Yes");
    expect(formatCell("2026-01-05", f("date"))).toBe(new Date("2026-01-05T00:00:00").toLocaleDateString());
    expect(formatCell("jane-doe", f("author"))).toBe(humanize("jane-doe"));
    expect(formatCell("/src/assets/posts/a/cover.png", f("cover"))).toBe("cover.png");
    expect(formatCell(["a", "b"], f("tags"))).toBe("a, b");
    expect(formatCell("2026-01-05", f("title"))).toBe("2026-01-05");
    expect(formatCell(undefined, f("title"))).toBe("");
  });
});

describe("table filters", () => {
  const fields: FieldDescriptor = {
    type: "object", required: true, properties: {
      title: { type: "string", required: true },
      pubDate: { type: "date", required: true },
      draft: { type: "boolean", required: false },
      categories: { type: "array", required: false, items: { type: "reference", required: true, collection: "cats" } },
      author: { type: "string", required: false },
    },
  };
  const cols = ["title", "pubDate", "draft", "categories", "author"].map(path => ({ path, label: path, field: fieldAt(fields, path) }));
  const now = new Date("2026-11-30T12:00:00");
  const e = (id: string, values: Record<string, unknown>): ContentEntrySummary => ({ collection: "blog", id, path: `${id}.md`, kind: "markdown", values });
  const entries = [
    e("a", { title: "A", pubDate: "2026-11-28", draft: true, categories: ["product-news", "guides"], author: "sam" }),
    e("b", { title: "B", pubDate: "2026-01-02", draft: false, categories: ["guides"], author: "kim" }),
    e("c", { title: "C", pubDate: "2027-02-01", categories: [], author: "sam" }),
  ];

  it("offers each non-primary column with the values the entries hold", () => {
    const groups = filterGroups(entries, cols, "title", now);
    expect(groups.map(g => [g.path, g.kind])).toEqual([["pubDate", "date"], ["draft", "values"], ["categories", "values"], ["author", "values"]]);
    expect(groups.find(g => g.path === "categories")!.options).toEqual([
      { value: "guides", label: "Guides", count: 2 },
      { value: "product-news", label: "Product news", count: 1 },
    ]);
    expect(groups.find(g => g.path === "draft")!.options.map(o => o.label)).toEqual(["No", "Yes"]);
    expect(Object.fromEntries(groups[0].options.map(o => [o.value, o.count]))).toEqual({ "past-7": 1, "past-30": 1, "this-year": 2, upcoming: 1 });
  });

  it("skips free text with many distinct values", () => {
    const many = Array.from({ length: 20 }, (_, i) => e(`x${i}`, { author: `person ${i}` }));
    expect(filterGroups(many, cols, "title", now)).toEqual([]);
  });

  it("matches any chosen value in a column and every column chosen", () => {
    const ids = (f: Record<string, string[]>, op: "is" | "not" = "is") =>
      applyFilters(entries, Object.fromEntries(Object.entries(f).map(([k, values]) => [k, { op, values }])), new Set(["pubDate"]), now).map(x => x.id);
    expect(ids({ categories: ["guides"] })).toEqual(["a", "b"]);
    expect(ids({ categories: ["guides"], author: ["kim"] })).toEqual(["b"]);
    expect(ids({ author: ["kim", "sam"] })).toEqual(["a", "b", "c"]);
    expect(ids({ draft: ["true"] })).toEqual(["a"]);
    expect(ids({ pubDate: ["upcoming"] })).toEqual(["c"]);
    expect(ids({ author: [] })).toEqual(["a", "b", "c"]);
  });

  it("excludes the chosen values with is not", () => {
    const ids = (f: Record<string, string[]>) =>
      applyFilters(entries, Object.fromEntries(Object.entries(f).map(([k, values]) => [k, { op: "not" as const, values }])), new Set(["pubDate"]), now).map(x => x.id);
    expect(ids({ categories: ["guides"] })).toEqual(["c"]);
    expect(ids({ pubDate: ["upcoming"] })).toEqual(["a", "b"]);
  });

  it("reads the condition like Linear", () => {
    expect([opLabel("is", 1), opLabel("is", 2), opLabel("not", 1), opLabel("not", 3)]).toEqual(["is", "is any of", "is not", "is none of"]);
  });
});

describe("cell tags", () => {
  const ref = (collection: string): FieldDescriptor => ({ type: "reference", required: true, collection });
  it("shows choices, references and lists as tags", () => {
    expect(cellTags("draft", { type: "enum", required: false, values: ["draft", "published"] })).toEqual(["draft"]);
    expect(cellTags("getting-started", ref("cats"))).toEqual(["Getting started"]);
    expect(cellTags(["a", "b"], { type: "array", required: false, items: { type: "string", required: true } })).toEqual(["a", "b"]);
    expect(cellTags(["x"], undefined)).toEqual(["x"]);
  });
  it("keeps text, dates, numbers and empty cells as text", () => {
    expect(cellTags("Hello", { type: "string", required: true })).toBeNull();
    expect(cellTags("2026-01-01", { type: "date", required: true })).toBeNull();
    expect(cellTags(3, { type: "number", required: false })).toBeNull();
    expect(cellTags("", { type: "enum", required: false })).toBeNull();
    expect(cellTags([{ a: 1 }], undefined)).toBeNull();
  });
  it("colours status words", () => {
    expect([tagColor("Published"), tagColor("draft"), tagColor("archived"), tagColor("guides")]).toEqual(["success", "warning", "neutral", "neutral"]);
  });
});

describe("column defaults", () => {
  it("fills a configured default where the entry leaves the field out", () => {
    const status: FieldDescriptor = { type: "enum", required: false, values: ["published", "draft"], default: "published" };
    const e = (id: string, values: Record<string, unknown>): ContentEntrySummary => ({ collection: "c", id, path: id, kind: "markdown", values });
    const out = withDefaults([e("a", {}), e("b", { status: "draft" })], [{ path: "status", field: status }, { path: "title" }]);
    expect(out.map(x => x.values?.status)).toEqual(["published", "draft"]);
  });
});

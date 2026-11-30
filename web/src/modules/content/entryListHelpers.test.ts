import { expect, it } from "vitest";
import type { ContentEntrySummary, ContentView } from "@/core/types";
import { applyFacets, entryFacets, filterEntries, formatCell, primaryField, sortEntries } from "./entryList";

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

const desc = (type: string, extra: Record<string, unknown> = {}) =>
  ({ type, required: false, ...extra }) as unknown as import("@/core/types").FieldDescriptor;

it("entryFacets offers enum, boolean and reference columns from the schema", () => {
  const collection = {
    view: { fields: ["title", "status", "featured", "categories", "pubDate", "order"] },
    fields: desc("object", {
      properties: {
        title: desc("string"),
        status: desc("enum", { values: ["published", "draft"] }),
        featured: desc("boolean"),
        categories: desc("array", { items: desc("reference", { collection: "cats" }) }),
        pubDate: desc("date"),
        order: desc("number"),
      },
    }),
  };
  const rows = [
    row("a", { status: "published", categories: ["product-news"] }),
    row("b", { status: "archived", categories: ["guides", "product-news"] }),
  ];
  const facets = entryFacets(collection, rows);
  expect(facets.map(f => f.field)).toEqual(["status", "featured", "categories"]);
  expect(facets[0].options.map(o => o.value)).toEqual(["published", "draft", "archived"]);
  expect(facets[1].options.map(o => o.label)).toEqual(["Yes", "No"]);
  expect(facets[2].options.map(o => o.value)).toEqual(["product-news", "guides"]);
});

it("entryFacets is empty without a view or schema", () => {
  expect(entryFacets({}, [row("a")])).toEqual([]);
  expect(entryFacets({ view: { fields: ["title", "status"] } }, [row("a", { status: "x" })])).toEqual([]);
});

it("applyFacets keeps rows matching every non-empty selection, including array cells", () => {
  const rows = [
    row("a", { status: "published", categories: ["news"] }),
    row("b", { status: "draft", categories: ["guides", "news"] }),
    row("c", { status: "draft" }),
  ];
  expect(applyFacets(rows, {}).map(r => r.id)).toEqual(["a", "b", "c"]);
  expect(applyFacets(rows, { status: [] }).map(r => r.id)).toEqual(["a", "b", "c"]);
  expect(applyFacets(rows, { status: ["draft"] }).map(r => r.id)).toEqual(["b", "c"]);
  expect(applyFacets(rows, { status: ["draft"], categories: ["news"] }).map(r => r.id)).toEqual(["b"]);
  expect(applyFacets(rows, { status: ["draft", "published"] }).map(r => r.id)).toEqual(["a", "b", "c"]);
});

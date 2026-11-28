import { expect, it } from "vitest";
import type { ContentEntrySummary, ContentView } from "@/core/types";
import { filterEntries, formatCell, primaryField, sortEntries } from "./entryList";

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

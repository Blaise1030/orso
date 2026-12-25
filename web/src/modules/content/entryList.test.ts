// @vitest-environment happy-dom
import { expect, it } from "vitest";
import { mount } from "@vue/test-utils";
import type { ContentCollection, ContentEntrySummary } from "@/core/types";
import EntryList from "./EntryList.vue";

const blog: ContentCollection = { name: "blog", kind: "markdown", loader: {}, editable: true, reason: null };
const row = (id: string): ContentEntrySummary => ({ collection: "blog", id, path: `src/content/blog/${id}.md`, kind: "markdown" });
function mountList(over: Partial<{ collection: ContentCollection; entries: ContentEntrySummary[]; loading: boolean; createHint: string | null; query: string; current: string }> = {}) {
  const entries = over.entries ?? [row("spring-launch"), row("welcome")];
  return mount(EntryList, {
    props: { collection: blog, entries, rows: entries, query: "", loading: false, createHint: null, ...over }
  });
}

it("lists every entry with its slug as an addressable row", () => {
  const w = mountList();
  const rows = w.findAll('[data-testid="content-entry"]');
  expect(rows.map(r => r.attributes("data-entry-id"))).toEqual(["spring-launch", "welcome"]);
});

it("says there are no entries yet and offers create", () => {
  const w = mountList({ entries: [] });
  expect(w.text()).toContain("No entries yet");
  expect(w.get('[data-testid="content-new-entry"]').attributes("disabled")).toBeUndefined();
});

it("disables create and carries the reason", () => {
  const w = mountList({ entries: [], createHint: "Add an image field first" });
  const button = w.get('[data-testid="content-new-entry"]');
  expect(button.attributes("disabled")).toBeDefined();
  expect(button.attributes("title")).toContain("Add an image field first");
});

it("opens an entry when its row is clicked", async () => {
  const w = mountList();
  await w.get('[data-entry-id="welcome"]').trigger("click");
  expect(w.emitted("open")).toEqual([["welcome"]]);
});

it("matches the sidebar's filter and says when nothing does", async () => {
  const w = mountList({ query: "spring" });
  expect(w.findAll('[data-testid="content-entry"]').map(r => r.text())).toEqual(["Spring launch"]);
  await w.setProps({ query: "zzz" });
  expect(w.text()).toContain("No matches");
});

it("names entries by the view's primary field, else their own name, and marks the open one", () => {
  const w = mountList({
    collection: { ...blog, view: { fields: ["title", "pubDate"] } },
    entries: [{ ...row("hello"), values: { title: "Hello World", pubDate: "2026-01-02" } }, row("no-title")],
    current: "hello",
  });
  expect(w.findAll('[data-testid="content-entry"]').map(r => r.text())).toEqual(["Hello World", "No title"]);
  expect(w.get('[data-entry-id="hello"]').attributes("aria-current")).toBe("page");
  expect(w.get('[data-entry-id="no-title"]').attributes("aria-current")).toBeUndefined();
});

// F8.5 (#574): a post's own draft status stays a "Draft" badge, whatever orso calls its drafts.
it("marks an entry with a draft status with a Draft badge, and no other", () => {
  const view = { fields: ["title", "status", "draft"] };
  const w = mountList({
    collection: { ...blog, view },
    entries: [
      { ...row("a"), values: { title: "Half written", status: "draft" } },
      { ...row("b"), values: { title: "Out now", status: "published", draft: false } },
      { ...row("c"), values: { title: "Flagged", draft: true } },
      { ...row("d"), values: { title: "Capital", status: "Draft" } },
    ],
  });
  const badges = w.findAll('[data-testid="content-entry"]').map(r => r.find('[data-testid="content-entry-draft"]'));
  expect(badges.map(b => b.exists() && b.text())).toEqual(["Draft", false, "Draft", "Draft"]);
});

it("marks a folder whose own page is a draft (F8.5)", () => {
  const w = mountList({
    collection: { ...blog, view: { layout: "tree", node: "index", fields: ["title", "status"] } },
    entries: [
      { ...row("guide/index"), values: { title: "Guide", status: "draft" } },
      { ...row("help/index"), values: { title: "Help", status: "published" } },
    ],
  });
  const badges = w.findAll('[data-testid="content-tree-node"]').map(r => r.find('[data-testid="content-entry-draft"]').exists());
  expect(badges).toEqual([true, false]);
});

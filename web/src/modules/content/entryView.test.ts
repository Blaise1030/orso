import { expect, it } from "vitest";
import { nextTick, ref } from "vue";
import type { DropdownMenuItem } from "@nuxt/ui";
import type { ContentCollection, ContentEntrySummary } from "@/core/types";
import { useEntryView } from "./entryView";

const e = (id: string, values?: Record<string, unknown>): ContentEntrySummary => ({ collection: "posts", id, path: `${id}.md`, kind: "markdown", values });
const posts: ContentCollection = { name: "posts", kind: "markdown", loader: {}, editable: true, reason: null, view: { fields: ["title", "status", "order"], default: { sort: "order" } } };
const entries = [
  e("a", { title: "Banana", status: "draft", order: 1 }),
  e("b", { title: "Apple", status: "published", order: 2 }),
  e("c", { title: "Cherry", status: "draft", order: 3 }),
];
function setup(collection: ContentCollection = posts) {
  const current = ref<ContentCollection | null>(collection);
  const view = useEntryView(current, () => entries);
  const find = (id: string, items: unknown[] = view.menu.value): DropdownMenuItem | undefined => (items.flat(2) as DropdownMenuItem[])
    .flatMap(i => [i, i.children ? find(id, i.children as unknown[]) : undefined]).find(i => i?.["data-testid"] === id);
  const tick = (id: string) => find(id)!.onUpdateChecked!(true);
  const ids = () => view.rows.value.map(r => r.id);
  return { current, view, find, tick, ids };
}

it("sorts by the view's default until another field or direction is chosen", () => {
  const { ids, tick, find } = setup();
  expect(ids()).toEqual(["a", "b", "c"]);
  tick("content-sort-title");
  expect(ids()).toEqual(["b", "a", "c"]);
  tick("content-sort-desc");
  expect(ids()).toEqual(["c", "a", "b"]);
  expect(find("content-sort-title")!.checked).toBe(true);
});

it("filters by a field's values, can hide them instead, and clears", () => {
  const { ids, tick, find, view } = setup();
  expect(find("content-clear-filters")).toBeUndefined();
  tick("content-filter-option-status-draft");
  expect(ids()).toEqual(["a", "c"]);
  expect(view.filterCount.value).toBe(1);
  tick("content-filter-not-status");
  expect(ids()).toEqual(["b"]);
  find("content-clear-filters")!.onSelect!(new Event("select"));
  expect(ids()).toEqual(["a", "b", "c"]);
});

it("starts fresh in another collection, and sorts by name when no fields are configured", async () => {
  const { current, ids, tick, view } = setup();
  tick("content-filter-option-status-draft");
  current.value = { ...posts, name: "notes", view: undefined };
  await nextTick();
  expect(view.filterCount.value).toBe(0);
  tick("content-sort-desc");
  expect(ids()).toEqual(["c", "b", "a"]);
});

it("offers no menu for a tree or a single file", () => {
  expect(setup({ ...posts, view: { fields: ["title"], layout: "tree" } }).view.menu.value).toEqual([]);
  expect(setup({ ...posts, singleton: "posts" }).view.menu.value).toEqual([]);
});

import { computed, ref, watch, type Ref } from "vue";
import type { DropdownMenuItem } from "@nuxt/ui";
import type { ContentCollection, ContentEntrySummary } from "@/core/types";
import { applyFilters, columnLabel, fieldAt, fillDefaults, filterGroups, primaryField, sortEntries, type EntryFilters, type FilterGroup } from "./entryList";
import { treeOptions } from "./tree";

/** How the open collection's entries are sorted and filtered, and the sidebar menu that changes it. */
export function useEntryView(collection: Ref<ContentCollection | null>, all: () => readonly ContentEntrySummary[]) {
  const filters = ref<EntryFilters>({});
  const sortKey = ref<string>();
  const sortOrder = ref<"asc" | "desc">();
  function clearFilters() { filters.value = {}; }
  // Choices belong to the collection they were made in.
  watch(() => collection.value?.name, () => { clearFilters(); sortKey.value = undefined; sortOrder.value = undefined; });

  const view = computed(() => collection.value?.view);
  /** Entries without configured columns have only their name to sort by. */
  const columns = computed(() => (view.value?.fields?.length ? view.value.fields : ["id"]).map(path => ({
    path,
    label: columnLabel(collection.value?.fields, path),
    field: fieldAt(collection.value?.fields, path),
  })));
  const primary = computed(() => (view.value ? primaryField(view.value) : "id"));
  const filled = computed(() => fillDefaults(all(), columns.value));
  /** A tree keeps its folder order, and a single file has nothing to order. */
  const flat = computed(() => !!collection.value && !collection.value.singleton && !treeOptions(view.value));
  const groups = computed(() => (flat.value ? filterGroups(filled.value, columns.value, primary.value) : []));
  const dateColumns = computed(() => new Set(groups.value.filter(g => g.kind === "date").map(g => g.path)));
  const active = computed(() => ({
    key: sortKey.value ?? view.value?.default?.sort ?? primary.value,
    order: sortOrder.value ?? (view.value?.default?.order === "desc" ? "desc" as const : "asc" as const),
  }));
  const rows = computed(() => sortEntries(applyFilters(filled.value, filters.value, dateColumns.value), view.value, active.value.key, active.value.order));
  const filterCount = computed(() => Object.keys(filters.value).length);

  function setFilter(path: string, values: string[], op = filters.value[path]?.op ?? "is") {
    const { [path]: _old, ...rest } = filters.value;
    filters.value = values.length ? { ...rest, [path]: { op, values } } : rest;
  }
  /** A checkbox that leaves the menu open, so several can be chosen. */
  const check = (label: string, testid: string, checked: boolean, run: () => void, more: Partial<DropdownMenuItem> = {}): DropdownMenuItem => ({
    ...more, type: "checkbox", label, checked, "data-testid": testid, onSelect: (e: Event) => e.preventDefault(), onUpdateChecked: run,
  });
  function filterItems(g: FilterGroup): DropdownMenuItem[][] {
    const { op, values: chosen } = filters.value[g.path] ?? { op: "is", values: [] };
    return [
      g.options.map(o => check(o.label, `content-filter-option-${g.path}-${o.value}`, chosen.includes(o.value),
        () => setFilter(g.path, chosen.includes(o.value) ? chosen.filter(v => v !== o.value) : [...chosen, o.value]),
        { count: o.count, disabled: !o.count && !chosen.includes(o.value) })),
      ...(chosen.length ? [[check("Hide these instead", `content-filter-not-${g.path}`, op === "not", () => setFilter(g.path, chosen, op === "not" ? "is" : "not"))]] : []),
    ];
  }
  const menu = computed<DropdownMenuItem[][]>(() => {
    if (!flat.value) return [];
    const sortable = columns.value.filter(c => (view.value?.sort ?? columns.value.map(x => x.path)).includes(c.path));
    const { key, order } = active.value;
    return [
      [{
        label: "Sort by", icon: "i-hugeicons-sorting-05", children: [
          sortable.map(c => check(c.label, `content-sort-${c.path}`, key === c.path, () => { sortKey.value = c.path; })),
          [
            check("Ascending", "content-sort-asc", order === "asc", () => { sortOrder.value = "asc"; }),
            check("Descending", "content-sort-desc", order === "desc", () => { sortOrder.value = "desc"; }),
          ],
        ],
      }],
      groups.value.map(g => ({
        label: g.label, count: filters.value[g.path]?.values.length, children: filterItems(g),
      })),
      filterCount.value ? [{ label: "Clear filters", icon: "i-hugeicons-cancel-01", "data-testid": "content-clear-filters", onSelect: clearFilters }] : [],
    ].filter(section => section.length) as DropdownMenuItem[][];
  });
  return { rows, menu, filterCount };
}

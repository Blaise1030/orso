<script setup lang="ts">
import { computed, ref, watch } from "vue";
import type { DropdownMenuItem } from "@nuxt/ui";
import UButton from "@nuxt/ui/components/Button.vue";
import UDropdownMenu from "@nuxt/ui/components/DropdownMenu.vue";
import UFieldGroup from "@nuxt/ui/components/FieldGroup.vue";
import UBadge from "@nuxt/ui/components/Badge.vue";
import UIcon from "@nuxt/ui/components/Icon.vue";
import UInput from "@nuxt/ui/components/Input.vue";
import type { ContentCollection, ContentEntrySummary, FieldDescriptor } from "@/core/types";
import {
  applyFilters,
  cellTags,
  fillDefaults,
  tagColor,
  filterEntries,
  filterGroups,
  opLabel,
  type EntryFilters,
  type FilterGroup,
  type FilterOp,
  formatCell,
  columnLabel,
  fieldAt,
  primaryField,
  sortEntries,
  type EntryAction,
} from "./entryList";
import { humanize } from "./labels";
import { buildTree, treeOptions, treeRows } from "./tree";

const props = defineProps<{
  collection: ContentCollection;
  entries: readonly ContentEntrySummary[];
  loading: boolean;
  /** Why create is unavailable, or null when it works. */
  createHint: string | null;
  actions: (id: string) => EntryAction[];
}>();
/** `create` names the folder New entry was used from; none is the collection's root. */
const emit = defineEmits<{ open: [id: string]; create: [folder?: string] }>();

const view = computed(() => props.collection.view);
/** Tree settings when the view's layout is `tree`; the tree replaces the table. */
const tree = computed(() => treeOptions(view.value));
const useTable = computed(() => !tree.value && !!view.value?.fields?.length);

/** The header count follows the rows on screen, so a filter reads as "1 entry". */
const query = ref("");
const sortKey = ref<string | undefined>(undefined);
const sortOrder = ref<"asc" | "desc" | undefined>(undefined);

/** Chosen values per column, from the Filter menu. */
const filters = ref<EntryFilters>({});

const visible = computed(() =>
  sortEntries(
    filterEntries(applyFilters(entries.value, filters.value, dateColumns.value), query.value, view.value),
    view.value,
    sortKey.value,
    sortOrder.value,
  ),
);
const rows = computed(() => visible.value.map(entry => ({ entry, menu: menuItems(props.actions(entry.id)) })));
/** Folders unfolded in the tree, by path. Filtering unfolds every folder so matches show. */
const unfolded = ref<ReadonlySet<string>>(new Set());
const treeLines = computed(() => {
  if (!tree.value) return [];
  return treeRows(buildTree(visible.value, tree.value, props.entries), unfolded.value, filtering.value).map(({ item, depth }) => {
    const id = item.type === "entry" ? item.entry.id : item.node?.id;
    return { item, depth, menu: id ? menuItems(props.actions(id)) : [] };
  });
});
function toggleFolder(path: string) {
  const next = new Set(unfolded.value);
  if (!next.delete(path)) next.add(path);
  unfolded.value = next;
}
const columns = computed(() => (view.value?.fields ?? []).map(path => ({
  path,
  label: columnLabel(props.collection.fields, path),
  field: fieldAt(props.collection.fields, path),
  sortable: (view.value?.sort ?? view.value?.fields ?? []).includes(path),
})));
/** The sort on screen: a clicked column, else the view's default, else the primary column ascending. */
const activeSort = computed(() => {
  const v = view.value;
  if (!v) return null;
  return {
    key: sortKey.value ?? v.default?.sort ?? primaryField(v),
    order: sortOrder.value ?? (v.default?.order === "desc" ? "desc" : "asc"),
  };
});
const primary = computed(() => (view.value ? primaryField(view.value) : "id"));
/** What the table shows and filters: entries with column defaults filled in. */
const entries = computed(() => fillDefaults(props.entries, columns.value));

/** Filters come from the table's columns and the values the entries actually hold. */
const groups = computed(() => (useTable.value ? filterGroups(entries.value, columns.value, primary.value) : []));
const dateColumns = computed(() => new Set(groups.value.filter(g => g.kind === "date").map(g => g.path)));
/** The chips row, in the order the filters were added. */
const activeFilters = computed(() => Object.entries(filters.value).flatMap(([path, f]) => {
  const group = groups.value.find(g => g.path === path);
  if (!group || !f.values.length) return [];
  const labels = f.values.map(v => group.options.find(o => o.value === v)?.label ?? v);
  return [{ group, op: f.op, count: f.values.length, opText: opLabel(f.op, f.values.length), text: labels.length > 2 ? `${labels.length} ${group.kind === "date" ? "ranges" : "values"}` : labels.join(", ") }];
}));
const activeCount = computed(() => activeFilters.value.length);
const filtering = computed(() => !!query.value.trim() || activeCount.value > 0);

function toggleFilter(path: string, value: string) {
  const current = filters.value[path] ?? { op: "is" as FilterOp, values: [] };
  const values = current.values.includes(value) ? current.values.filter(v => v !== value) : [...current.values, value];
  // Spreading keeps a filter's place in the row while it changes; a new one goes at the end.
  if (values.length) filters.value = { ...filters.value, [path]: { ...current, values } };
  else clearFilter(path);
}
function setOp(path: string, op: FilterOp) {
  const current = filters.value[path];
  if (current) filters.value = { ...filters.value, [path]: { ...current, op } };
}
function clearFilter(path: string) {
  const { [path]: _old, ...rest } = filters.value;
  filters.value = rest;
}

/** A column's values as checkboxes; picking one keeps the menu open so several can be chosen. */
function optionItems(g: FilterGroup): DropdownMenuItem[] {
  const chosen = filters.value[g.path]?.values ?? [];
  return g.options.map(o => ({
    type: "checkbox" as const,
    label: o.label,
    count: o.count,
    checked: chosen.includes(o.value),
    disabled: o.count === 0 && !chosen.includes(o.value),
    "data-testid": `content-filter-option-${g.path}-${o.value}`,
    onSelect: (e: Event) => e.preventDefault(),
    onUpdateChecked: () => toggleFilter(g.path, o.value),
  }));
}
/** The Filter button: one submenu per column. */
const filterMenu = computed<DropdownMenuItem[]>(() => groups.value.map(g => ({
  label: g.label,
  "data-testid": `content-filter-group-${g.path}`,
  children: optionItems(g),
})));
function opItems(path: string, count: number): DropdownMenuItem[] {
  return (["is", "not"] as const).map(op => ({
    label: opLabel(op, count),
    "data-testid": `content-filter-op-${path}-${op}`,
    onSelect: () => setOp(path, op),
  }));
}

const KIND_ICON: Partial<Record<ContentEntrySummary["kind"], string>> = {
  markdown: "i-hugeicons-file-01",
  mdx: "i-hugeicons-file-01",
  json: "i-hugeicons-file-script",
  yaml: "i-hugeicons-file-script",
};

/**
 * Menu rows for UDropdownMenu. Action icons are components (owned by `entryList.ts`), so they are
 * drawn in the `item-leading` slot; a disabled action's hint shows as the item description.
 */
function menuItems(actions: EntryAction[]): DropdownMenuItem[] {
  return actions.map((action): DropdownMenuItem => action === "separator"
    ? { type: "separator" }
    : {
        label: action.label,
        actionIcon: action.icon,
        color: action.destructive ? "error" : undefined,
        disabled: action.disabled,
        description: action.disabled && action.hint ? action.hint : undefined,
        "data-testid": `content-entry-${action.id}`,
        onSelect: () => action.run(),
      });
}

function cellValue(entry: ContentEntrySummary, col: { path: string; field?: FieldDescriptor }): string {
  if (col.path === "id") return humanize(entry.id);
  return formatCell(entry.values?.[col.path], col.field);
}

function toggleSort(field: string) {
  const sortable = view.value?.sort ?? view.value?.fields ?? [];
  if (!sortable.includes(field)) return;
  const current = activeSort.value;
  sortKey.value = field;
  sortOrder.value = current?.key === field && current.order === "asc" ? "desc" : "asc";
}

function resetViewState() {
  query.value = view.value?.default?.search ?? "";
  filters.value = {};
  sortKey.value = undefined;
  sortOrder.value = undefined;
  unfolded.value = new Set();
}

// A filter belongs to the collection it was typed in; another collection starts fresh.
watch(() => props.collection.name, resetViewState, { immediate: true });
</script>

<template>
  <section data-testid="content-entry-list" class="flex h-full min-h-0 flex-col">
    <header class="flex h-11 shrink-0 flex-nowrap items-center gap-3 px-4">
      <div class="flex min-w-0 shrink-0 items-center gap-2">
        <slot name="leading" />
        <div class="flex min-w-0 items-center gap-2">
          <h2 class="text-highlighted truncate text-sm font-medium">
            {{ humanize(collection.label || collection.name) }}
          </h2>
          <span class="text-muted shrink-0 text-xs">
            {{ visible.length }} {{ visible.length === 1 ? "entry" : "entries" }}
          </span>
        </div>
      </div>
      <div class="ml-auto flex shrink-0 items-center gap-2">
        <UInput
          v-model="query"
          icon="i-hugeicons-search-01"
          size="sm"
          class="w-64 max-w-full min-w-0"
          data-testid="content-filter"
          placeholder="Filter entries"
          aria-label="Filter entries"
        />
        <UDropdownMenu v-if="groups.length" :items="filterMenu" :content="{ align: 'end' }" :ui="{ content: 'min-w-48' }">
          <UButton
            type="button"
            color="neutral"
            variant="outline"
            size="sm"
            icon="i-hugeicons-filter"
            :label="activeCount ? `Filter · ${activeCount}` : 'Filter'"
            class="shrink-0"
            data-testid="content-filter-menu"
          />
          <template #item-trailing="{ item }">
            <span v-if="typeof item.count === 'number'" class="text-muted text-xs tabular-nums">{{ item.count }}</span>
          </template>
        </UDropdownMenu>
        <UButton
          type="button"
          size="sm"
          class="shrink-0"
          icon="i-hugeicons-plus-sign"
          :label="collection.create?.label || 'New entry'"
          data-testid="content-new-entry"
          :disabled="!!createHint"
          :title="createHint ?? undefined"
          @click="emit('create')"
        />
      </div>
    </header>
    <!-- Linear-style filter chips on their own row: field · condition · values · remove. -->
    <div v-if="activeFilters.length" class="flex flex-wrap items-center gap-1.5 px-4 pb-2" data-testid="content-active-filters">
      <UFieldGroup v-for="f in activeFilters" :key="f.group.path" size="xs" :data-testid="`content-active-filter-${f.group.path}`">
        <UButton color="neutral" variant="outline" :label="f.group.label" class="text-highlighted pointer-events-none font-medium" tabindex="-1" />
        <UDropdownMenu :items="opItems(f.group.path, f.count)" :content="{ align: 'start' }">
          <UButton color="neutral" variant="outline" :label="f.opText" class="text-muted" :data-testid="`content-filter-op-${f.group.path}`" />
        </UDropdownMenu>
        <UDropdownMenu :items="optionItems(f.group)" :content="{ align: 'start' }" :ui="{ content: 'min-w-48' }">
          <UButton color="neutral" variant="outline" :label="f.text" :data-testid="`content-filter-values-${f.group.path}`" />
          <template #item-trailing="{ item }">
            <span v-if="typeof item.count === 'number'" class="text-muted text-xs tabular-nums">{{ item.count }}</span>
          </template>
        </UDropdownMenu>
        <UButton
          color="neutral"
          variant="outline"
          icon="i-hugeicons-cancel-01"
          :aria-label="`Remove filter ${f.group.label}`"
          :data-testid="`content-filter-remove-${f.group.path}`"
          @click="clearFilter(f.group.path)"
        />
      </UFieldGroup>
      <UButton type="button" color="neutral" variant="ghost" size="xs" label="Clear" data-testid="content-clear-filters" @click="filters = {}" />
    </div>
    <p v-if="loading" class="text-muted px-4 text-sm">Loading content…</p>
    <div v-else-if="!visible.length" class="text-muted px-4 py-10 text-center text-sm" data-testid="content-entry-empty">
      {{ filtering ? "No matches" : "No entries yet" }}
    </div>
    <ul v-else-if="tree" role="tree" :aria-label="humanize(collection.label || collection.name)" class="min-h-0 flex-1 overflow-auto px-2 pb-4" data-testid="content-entry-tree">
      <template v-for="line in treeLines" :key="line.item.type === 'entry' ? `e:${line.item.entry.id}` : `f:${line.item.path}`">
        <li
          v-if="line.item.type === 'folder'"
          role="treeitem"
          :aria-level="line.depth + 1"
          :aria-expanded="filtering || unfolded.has(line.item.path)"
          :data-tree-folder="line.item.path"
          class="flex items-center gap-1 pr-1"
          :style="{ paddingLeft: `${line.depth * 1.25}rem` }"
        >
          <UButton
            type="button"
            color="neutral"
            variant="ghost"
            size="sm"
            square
            :icon="filtering || unfolded.has(line.item.path) ? 'i-hugeicons-arrow-down-01' : 'i-hugeicons-arrow-right-01'"
            class="text-muted shrink-0"
            :aria-label="`${filtering || unfolded.has(line.item.path) ? 'Fold' : 'Unfold'} ${line.item.name}`"
            :disabled="filtering"
            data-testid="content-tree-toggle"
            @click="toggleFolder(line.item.path)"
          />
          <!-- A folder's name opens its node entry; a folder without one folds and unfolds. -->
          <UButton
            type="button"
            color="neutral"
            variant="ghost"
            :icon="line.item.node ? 'i-hugeicons-folder-file-storage' : 'i-hugeicons-folder-01'"
            :label="humanize(line.item.name)"
            class="text-default min-w-0 flex-1 justify-start"
            :ui="{ leadingIcon: 'text-muted', label: 'truncate' }"
            data-testid="content-tree-node"
            :data-node-id="line.item.node?.id"
            @click="line.item.node ? emit('open', line.item.node.id) : toggleFolder(line.item.path)"
          />
          <UButton
            type="button"
            color="neutral"
            variant="ghost"
            size="sm"
            square
            icon="i-hugeicons-plus-sign"
            class="text-muted shrink-0"
            :aria-label="`New entry in ${humanize(line.item.name)}`"
            :title="createHint ?? `New entry in ${humanize(line.item.name)}`"
            :disabled="!!createHint"
            data-testid="content-tree-new-entry"
            @click="emit('create', line.item.path)"
          />
          <UDropdownMenu v-if="line.menu.length" :items="line.menu" :content="{ align: 'end' }" :ui="{ content: 'w-48' }">
            <UButton
              type="button"
              color="neutral"
              variant="ghost"
              size="sm"
              square
              icon="i-hugeicons-more-horizontal"
              class="text-muted shrink-0"
              data-testid="content-entry-menu"
              :aria-label="`Actions for ${line.item.node?.id}`"
            />
            <template #item-leading="{ item }">
              <component :is="item.actionIcon" v-if="item.actionIcon" class="size-4 shrink-0" />
            </template>
          </UDropdownMenu>
        </li>
        <li
          v-else
          role="treeitem"
          :aria-level="line.depth + 1"
          :data-entry-id="line.item.entry.id"
          class="flex items-center gap-1 pr-1"
          :style="{ paddingLeft: `${line.depth * 1.25 + 2}rem` }"
        >
          <UButton
            type="button"
            color="neutral"
            variant="ghost"
            :icon="KIND_ICON[line.item.entry.kind]"
            :label="humanize(line.item.entry.id.split('/').at(-1) ?? line.item.entry.id)"
            class="text-default min-w-0 flex-1 justify-start"
            :ui="{ leadingIcon: 'text-muted', label: 'truncate' }"
            data-testid="content-entry"
            @click="emit('open', line.item.entry.id)"
          />
          <UDropdownMenu v-if="line.menu.length" :items="line.menu" :content="{ align: 'end' }" :ui="{ content: 'w-48' }">
            <UButton
              type="button"
              color="neutral"
              variant="ghost"
              size="sm"
              square
              icon="i-hugeicons-more-horizontal"
              class="text-muted shrink-0"
              data-testid="content-entry-menu"
              :aria-label="`Actions for ${line.item.entry.id}`"
            />
            <template #item-leading="{ item }">
              <component :is="item.actionIcon" v-if="item.actionIcon" class="size-4 shrink-0" />
            </template>
          </UDropdownMenu>
        </li>
      </template>
    </ul>
    <div v-else-if="useTable" class="min-h-0 flex-1 overflow-auto px-4 pb-4">
      <div class="border-default overflow-hidden rounded-md border bg-white dark:bg-black">
        <table data-testid="content-entry-table" class="w-full border-collapse text-left text-sm">
          <thead class="sticky top-0 z-10">
            <tr class="text-muted border-default bg-sidebar border-b text-xs">
              <th
                v-for="col in columns"
                :key="col.path"
                class="px-3 py-2 font-medium"
                :class="{ 'hover:text-default cursor-pointer select-none': col.sortable }"
                :aria-sort="activeSort?.key === col.path ? (activeSort.order === 'asc' ? 'ascending' : 'descending') : undefined"
                :data-testid="`content-column-${col.path}`"
                @click="toggleSort(col.path)"
              >
                <span class="inline-flex items-center gap-1">
                  {{ col.label }}
                  <UIcon
                    v-if="activeSort?.key === col.path"
                    :name="activeSort.order === 'asc' ? 'i-hugeicons-arrow-up-01' : 'i-hugeicons-arrow-down-01'"
                    class="size-3.5"
                    aria-hidden="true"
                  />
                </span>
              </th>
              <th class="w-10 px-2 py-2" />
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="r in rows"
              :key="r.entry.id"
              class="hover:bg-elevated/50 border-default cursor-pointer border-b last:border-b-0"
              data-testid="content-entry"
              :data-entry-id="r.entry.id"
              @click="emit('open', r.entry.id)"
            >
              <td
                v-for="col in columns"
                :key="col.path"
                class="px-3 py-2"
                :class="col.path === primary ? 'font-medium' : 'text-muted'"
              >
                <span v-if="col.path !== primary && cellTags(r.entry.values?.[col.path], col.field)" class="flex flex-wrap gap-1" :data-testid="`content-cell-tags-${col.path}`">
                  <UBadge
                    v-for="tag in cellTags(r.entry.values?.[col.path], col.field)"
                    :key="tag"
                    :color="tagColor(tag)"
                    :variant="tagColor(tag) === 'neutral' ? 'outline' : 'soft'"
                    size="sm"
                    :label="tag"
                  />
                </span>
                <template v-else>{{ cellValue(r.entry, col) }}</template>
              </td>
              <td class="px-1 py-1" @click.stop>
              <UDropdownMenu v-if="r.menu.length" :items="r.menu" :content="{ align: 'end' }" :ui="{ content: 'w-48' }">
                <UButton
                  type="button"
                  color="neutral"
                  variant="ghost"
                  size="sm"
                  square
                  icon="i-hugeicons-more-horizontal"
                  class="text-muted shrink-0"
                  data-testid="content-entry-menu"
                  :aria-label="`Actions for ${r.entry.id}`"
                />
                <template #item-leading="{ item }">
                  <component :is="item.actionIcon" v-if="item.actionIcon" class="size-4 shrink-0" />
                </template>
              </UDropdownMenu>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
    <ul v-else class="min-h-0 flex-1 overflow-auto px-2 pb-4">
      <li v-for="r in rows" :key="r.entry.id" class="flex items-center gap-1 pr-1">
        <UButton
          type="button"
          color="neutral"
          variant="ghost"
          :icon="KIND_ICON[r.entry.kind]"
          :label="humanize(r.entry.id)"
          class="text-default min-w-0 flex-1 justify-start"
          :ui="{ leadingIcon: 'text-muted', label: 'truncate' }"
          data-testid="content-entry"
          :data-entry-id="r.entry.id"
          @click="emit('open', r.entry.id)"
        />
        <UDropdownMenu v-if="r.menu.length" :items="r.menu" :content="{ align: 'end' }" :ui="{ content: 'w-48' }">
          <UButton
            type="button"
            color="neutral"
            variant="ghost"
            size="sm"
            square
            icon="i-hugeicons-more-horizontal"
            class="text-muted shrink-0"
            data-testid="content-entry-menu"
            :aria-label="`Actions for ${r.entry.id}`"
          />
          <template #item-leading="{ item }">
            <component :is="item.actionIcon" v-if="item.actionIcon" class="size-4 shrink-0" />
          </template>
        </UDropdownMenu>
      </li>
    </ul>
  </section>
</template>

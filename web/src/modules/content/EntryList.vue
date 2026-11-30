<script setup lang="ts">
import { computed, ref, watch } from "vue";
import type { DropdownMenuItem } from "@nuxt/ui";
import UButton from "@nuxt/ui/components/Button.vue";
import UDropdownMenu from "@nuxt/ui/components/DropdownMenu.vue";
import UInput from "@nuxt/ui/components/Input.vue";
import type { ContentCollection, ContentEntrySummary } from "@/core/types";
import {
  applyFacets,
  entryFacets,
  filterEntries,
  formatCell,
  primaryField,
  sortEntries,
  type EntryAction,
  type EntryFacet,
} from "./entryList";
import { humanize } from "./labels";

const props = defineProps<{
  collection: ContentCollection;
  entries: readonly ContentEntrySummary[];
  loading: boolean;
  /** Why create is unavailable, or null when it works. */
  createHint: string | null;
  actions: (id: string) => EntryAction[];
}>();
const emit = defineEmits<{ open: [id: string]; create: [] }>();

const view = computed(() => props.collection.view);
const useTable = computed(() => !!view.value?.fields?.length);

/** The header count follows the rows on screen, so a filter reads as "1 entry". */
const query = ref("");
const sortKey = ref<string | undefined>(undefined);
const sortOrder = ref<"asc" | "desc" | undefined>(undefined);

/** Checked values per filtered column; an empty or missing list means the column is not filtered. */
const selected = ref<Record<string, unknown[]>>({});
const facets = computed(() => entryFacets(props.collection, props.entries));
const filtering = computed(() => !!query.value.trim() || Object.values(selected.value).some(v => v.length));

const visible = computed(() =>
  sortEntries(
    applyFacets(filterEntries(props.entries, query.value, view.value), selected.value),
    view.value,
    sortKey.value,
    sortOrder.value,
  ),
);
const rows = computed(() => visible.value.map(entry => ({ entry, menu: menuItems(props.actions(entry.id)) })));
const columns = computed(() => view.value?.fields ?? []);
const primary = computed(() => (view.value ? primaryField(view.value) : "id"));

const KIND_ICON = {
  markdown: "i-hugeicons-file-01",
  mdx: "i-hugeicons-file-01",
  json: "i-hugeicons-file-script",
  yaml: "i-hugeicons-file-script",
} as const;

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

function toggleFacet(field: string, value: unknown, checked: boolean) {
  const current = selected.value[field] ?? [];
  const next = checked ? [...current, value] : current.filter(v => v !== value);
  selected.value = { ...selected.value, [field]: next };
}

function facetItems(facet: EntryFacet): DropdownMenuItem[] {
  const current = selected.value[facet.field] ?? [];
  const items: DropdownMenuItem[] = facet.options.map(option => ({
    type: "checkbox",
    label: option.label,
    checked: current.includes(option.value),
    onUpdateChecked: (checked: boolean) => toggleFacet(facet.field, option.value, checked),
    // Keep the menu open so several values can be ticked in a row.
    onSelect: (e: Event) => e.preventDefault(),
  }));
  if (current.length) {
    items.push({ type: "separator" }, {
      label: "Clear",
      onSelect: () => { selected.value = { ...selected.value, [facet.field]: [] }; },
    });
  }
  return items;
}

/** "Status", "Status: Draft", or "Status · 2" for several values. */
function facetLabel(facet: EntryFacet): string {
  const current = selected.value[facet.field] ?? [];
  if (!current.length) return facet.label;
  if (current.length === 1) {
    const option = facet.options.find(o => o.value === current[0]);
    return `${facet.label}: ${option?.label ?? String(current[0])}`;
  }
  return `${facet.label} · ${current.length}`;
}

function cellValue(entry: ContentEntrySummary, field: string): string {
  if (field === "id") return humanize(entry.id);
  return formatCell(entry.values?.[field]);
}

function toggleSort(field: string) {
  const sortable = view.value?.sort ?? view.value?.fields ?? [];
  if (!sortable.includes(field)) return;
  if (sortKey.value !== field) {
    sortKey.value = field;
    sortOrder.value = "asc";
    return;
  }
  sortOrder.value = sortOrder.value === "asc" ? "desc" : "asc";
}

function resetViewState() {
  query.value = view.value?.default?.search ?? "";
  selected.value = {};
  sortKey.value = undefined;
  sortOrder.value = undefined;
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
        <UDropdownMenu
          v-for="facet in facets"
          :key="facet.field"
          :items="facetItems(facet)"
          :content="{ align: 'end' }"
          :ui="{ content: 'w-48' }"
        >
          <UButton
            type="button"
            size="sm"
            color="neutral"
            :variant="selected[facet.field]?.length ? 'soft' : 'outline'"
            trailing-icon="i-hugeicons-arrow-down-01"
            :label="facetLabel(facet)"
            data-testid="content-facet"
            :data-facet="facet.field"
          />
        </UDropdownMenu>
        <UInput
          v-model="query"
          icon="i-hugeicons-search-01"
          size="sm"
          class="w-64 max-w-full min-w-0"
          data-testid="content-filter"
          placeholder="Filter entries"
          aria-label="Filter entries"
        />
        <UButton
          type="button"
          size="sm"
          class="shrink-0"
          icon="i-hugeicons-plus-sign"
          label="New entry"
          data-testid="content-new-entry"
          :disabled="!!createHint"
          :title="createHint ?? undefined"
          @click="emit('create')"
        />
      </div>
    </header>
    <p v-if="loading" class="text-muted px-4 text-sm">Loading content…</p>
    <div v-else-if="!visible.length" class="text-muted px-4 py-10 text-center text-sm" data-testid="content-entry-empty">
      {{ filtering ? "No matches" : "No entries yet" }}
    </div>
    <div v-else-if="useTable" class="min-h-0 flex-1 overflow-auto px-4 pb-4">
      <div class="border-default overflow-hidden rounded-md border">
        <table data-testid="content-entry-table" class="w-full border-collapse text-left text-sm">
          <thead class="sticky top-0 z-10">
            <tr class="text-muted border-default bg-sidebar border-b text-xs">
              <th
                v-for="col in columns"
                :key="col"
                class="px-3 py-2 font-medium"
                :class="{ 'cursor-pointer select-none': (view?.sort ?? view?.fields)?.includes(col) }"
                @click="toggleSort(col)"
              >
                {{ col }}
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
                :key="col"
                class="px-3 py-2"
                :class="{ 'font-medium': col === primary }"
              >
                {{ cellValue(r.entry, col) }}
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

<script setup lang="ts">
import { computed, ref, watch } from "vue";
import UBadge from "@nuxt/ui/components/Badge.vue";
import UButton from "@nuxt/ui/components/Button.vue";
import type { ContentCollection, ContentEntrySummary } from "@/core/types";
import { fieldAt, filterEntries, formatCell, primaryField } from "./entryList";
import { humanize } from "./labels";
import { buildTree, treeOptions, treeRows, type TreeRow } from "./tree";

const props = defineProps<{
  collection: ContentCollection;
  entries: readonly ContentEntrySummary[];
  /** The entries left by the sort and filter menu, in order. */
  rows: readonly ContentEntrySummary[];
  /** That menu is hiding some entries. */
  filtered?: boolean;
  /** What the writer typed in the sidebar's filter. */
  query: string;
  /** The entry open in the editor. */
  current?: string;
  loading: boolean;
  /** Why create is unavailable, or null when it works. */
  createHint: string | null;
}>();
/** `create` names the folder New entry was used from; none is the collection's root. */
const emit = defineEmits<{ open: [id: string]; create: [folder?: string] }>();

const view = computed(() => props.collection.view);
/** Tree settings when the view's layout is `tree`; otherwise the list is flat. */
const tree = computed(() => treeOptions(view.value));
const filtering = computed(() => props.filtered || !!props.query.trim());
const visible = computed(() => filterEntries(props.rows, props.query, view.value));
/** Folders unfolded in the tree, by path. Filtering unfolds every folder so matches show. */
const unfolded = ref<ReadonlySet<string>>(new Set());
// The open entry's folders unfold around it, so it shows whichever way it was opened.
watch(() => [props.collection.name, props.current] as const, ([name, id], old) => {
  const next = new Set(name === old?.[0] ? unfolded.value : []);
  const parts = id?.split("/").slice(0, -1) ?? [];
  parts.forEach((_, i) => next.add(parts.slice(0, i + 1).join("/")));
  unfolded.value = next;
}, { immediate: true });
const lines = computed<TreeRow[]>(() => (tree.value
  ? treeRows(buildTree(visible.value, tree.value, props.entries), unfolded.value, filtering.value)
  : visible.value.map(entry => ({ item: { type: "entry", entry }, depth: 0 }))));
function toggleFolder(path: string) {
  const next = new Set(unfolded.value);
  if (!next.delete(path)) next.add(path);
  unfolded.value = next;
}
/** The primary field's value, else the entry's name; in a tree the folders already say the rest of the path. */
function labelOf(entry: ContentEntrySummary): string {
  if (tree.value) return humanize(entry.id.split("/").at(-1) ?? entry.id);
  const key = view.value ? primaryField(view.value) : "id";
  return (key !== "id" && formatCell(entry.values?.[key], fieldAt(props.collection.fields, key))) || humanize(entry.id);
}

/** The post's own status, not an orso draft. Known only when the collection's view lists the field. */
const isDraft = ({ values }: ContentEntrySummary) => values?.draft === true || String(values?.status).toLowerCase() === "draft";

const KIND_ICON: Partial<Record<ContentEntrySummary["kind"], string>> = {
  markdown: "i-hugeicons-file-01",
  mdx: "i-hugeicons-file-01",
  json: "i-hugeicons-file-script",
  yaml: "i-hugeicons-file-script",
};
</script>

<template>
  <!-- shortcut: every entry is a row, virtualize when a collection reaches thousands. -->
  <section data-testid="content-entry-list" class="border-default ms-4 mt-1 border-s ps-1">
    <UButton
      type="button"
      color="neutral"
      variant="ghost"
      size="sm"
      block
      class="text-muted justify-start"
      icon="i-hugeicons-plus-sign"
      :label="collection.create?.label || 'New entry'"
      data-testid="content-new-entry"
      :disabled="!!createHint"
      :title="createHint ?? undefined"
      @click="emit('create')"
    />
    <p v-if="loading && !entries.length" class="text-dimmed px-2.5 py-1.5 text-xs">Loading content…</p>
    <p v-else-if="!visible.length" class="text-dimmed px-2.5 py-1.5 text-xs" data-testid="content-entry-empty">
      {{ filtering ? "No matches" : "No entries yet" }}
    </p>
    <ul v-else :role="tree ? 'tree' : undefined" :aria-label="humanize(collection.label || collection.name)" class="flex flex-col gap-0.5" :data-testid="tree ? 'content-entry-tree' : undefined">
      <template v-for="line in lines" :key="line.item.type === 'entry' ? `e:${line.item.entry.id}` : `f:${line.item.path}`">
        <li
          v-if="line.item.type === 'folder'"
          role="treeitem"
          :aria-level="line.depth + 1"
          :aria-expanded="filtering || unfolded.has(line.item.path)"
          :data-tree-folder="line.item.path"
          class="flex items-center"
          :style="{ paddingLeft: `${line.depth * 0.75}rem` }"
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
            size="sm"
            active-color="info"
            active-variant="soft"
            :label="humanize(line.item.name)"
            :title="humanize(line.item.name)"
            class="min-w-0 flex-1 justify-start font-normal"
            :active="!!line.item.node && current === line.item.node.id"
            :aria-current="line.item.node && current === line.item.node.id ? 'page' : undefined"
            :ui="{ leadingIcon: 'text-muted', label: 'truncate' }"
            data-testid="content-tree-node"
            :data-node-id="line.item.node?.id"
            @click="line.item.node ? emit('open', line.item.node.id) : toggleFolder(line.item.path)"
          >
            <template v-if="line.item.node && isDraft(line.item.node)" #trailing>
              <UBadge color="warning" variant="soft" size="sm" label="Draft" class="ms-auto shrink-0" data-testid="content-entry-draft" />
            </template>
          </UButton>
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
        </li>
        <li
          v-else
          :role="tree ? 'treeitem' : undefined"
          :aria-level="tree ? line.depth + 1 : undefined"
          :data-entry-id="tree ? line.item.entry.id : undefined"
          class="flex items-center"
          :style="tree ? { paddingLeft: `${line.depth * 0.75 + 1.5}rem` } : undefined"
        >
          <UButton
            type="button"
            color="neutral"
            variant="ghost"
            :icon="KIND_ICON[line.item.entry.kind]"
            size="sm"
            active-color="info"
            active-variant="soft"
            :label="labelOf(line.item.entry)"
            :title="labelOf(line.item.entry)"
            class="min-w-0 flex-1 justify-start font-normal"
            :ui="{ leadingIcon: 'text-muted', label: 'truncate' }"
            :active="current === line.item.entry.id"
            :aria-current="current === line.item.entry.id ? 'page' : undefined"
            data-testid="content-entry"
            :data-entry-id="tree ? undefined : line.item.entry.id"
            @click="emit('open', line.item.entry.id)"
          >
            <template v-if="isDraft(line.item.entry)" #trailing>
              <UBadge color="warning" variant="soft" size="sm" label="Draft" class="ms-auto shrink-0" data-testid="content-entry-draft" />
            </template>
          </UButton>
        </li>
      </template>
    </ul>
  </section>
</template>

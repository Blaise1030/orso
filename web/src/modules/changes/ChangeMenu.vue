<script setup lang="ts">
import type { CommandPaletteGroup, InputProps } from "@nuxt/ui";
import UBadge from "@nuxt/ui/components/Badge.vue";
import UButton from "@nuxt/ui/components/Button.vue";
import UCommandPalette from "@nuxt/ui/components/CommandPalette.vue";
import UIcon from "@nuxt/ui/components/Icon.vue";
import { TASK_STATE_BADGE, type TaskState } from "./prStatus";

defineProps<{ groups: CommandPaletteGroup[] }>();
const emit = defineEmits<{ delete: [branch: string]; rename: [branch: string] }>();

/** One line per task: state tags, title, then branch. Long ones wrap instead of being cut off (#263). */
const ui = {
  viewport: "divide-y-0",
  item: "items-center px-2.5 py-2 gap-2.5 data-highlighted:not-data-disabled:before:bg-default/60 data-highlighted:not-data-disabled:before:shadow-xs dark:data-highlighted:not-data-disabled:before:bg-accented",
  root: "divide-y-0",
  itemLeadingIcon: "text-highlighted",
  input: "[&>input]:h-16 [&>input]:text-lg [&>input]:ps-11 [&_[data-slot=leadingIcon]]:size-6",
  itemLabel: "min-w-0 text-clip whitespace-normal break-words",
};

const searchInput = { "data-testid": "changes-search" } as Omit<InputProps, "modelValue" | "defaultValue">;

/** Every task row says where it stands; one with no PR yet is not shared. */
function state(item: object): TaskState {
  return (item as { prState?: TaskState }).prState ?? "unshared";
}
const badge = (item: object) => TASK_STATE_BADGE[state(item)];
</script>

<template>
  <UCommandPalette
    :groups="groups"
    placeholder="Search drafts…"
    :input="searchInput"
    :ui="ui"
  >
    <!-- The check, the label (tags, title, branch) and the rename and delete buttons are custom. -->
    <template #change-leading="{ item }">
      <!-- An empty circle on every other row, so the current one reads as the picked option. -->
      <UIcon
        :name="item.checked ? 'i-hugeicons-checkmark-circle-02' : 'i-hugeicons-circle'"
        class="size-4 shrink-0"
        :class="item.checked ? 'text-success' : 'text-dimmed'"
      />
      <!-- shortcut: the palette exposes no selected state per row, so the mark is spoken as text; use aria-current/aria-selected if UCommandPalette gains it. -->
      <span v-if="item.checked" class="sr-only">Current</span>
    </template>
    <!-- The tags lead the title, so a task's state reads first. -->
    <template #change-label="{ item }">
      <span class="flex min-w-0 flex-wrap items-center gap-x-1.5 gap-y-0.5 whitespace-normal">
        <UBadge
          v-if="item.branch"
          :color="badge(item).color"
          variant="subtle"
          size="sm"
          class="shrink-0 whitespace-nowrap"
          :data-state="state(item)"
          data-testid="change-pr-state"
          :label="badge(item).label"
        />
        <UBadge
          v-if="item.remote"
          color="neutral"
          variant="outline"
          size="sm"
          class="shrink-0 whitespace-nowrap"
          data-testid="change-remote"
          title="On GitHub only: picking it fetches it"
          label="Remote"
        />
        <span class="text-highlighted min-w-0 break-words">{{ item.label }}</span>
        <span v-if="item.suffix" class="text-muted min-w-0 break-all" data-testid="change-branch">{{ item.suffix }}</span>
      </span>
    </template>
    <template #change-trailing="{ item }">
      <!-- Their own actions: stop the click (and the key/pointer events) from selecting the row. -->
      <UButton
        v-if="item.renamable"
        color="neutral"
        variant="ghost"
        size="xs"
        icon="i-hugeicons-pencil-edit-02"
        class="text-muted hover:text-highlighted -my-1 shrink-0"
        :aria-label="`Rename ${item.label}`"
        title="Rename this draft"
        data-testid="change-rename"
        :disabled="item.disabled"
        @pointerdown.stop
        @pointerup.stop
        @keydown.stop
        @click.stop="emit('rename', String(item.branch))"
      />
      <UButton
        v-if="item.deletable"
        color="neutral"
        variant="ghost"
        size="xs"
        icon="i-hugeicons-delete-02"
        class="text-muted hover:text-error -my-1 shrink-0"
        :aria-label="`Delete ${item.label}`"
        title="Delete this draft"
        data-testid="change-delete"
        :disabled="item.disabled"
        @pointerdown.stop
        @pointerup.stop
        @keydown.stop
        @click.stop="emit('delete', String(item.branch))"
      />
    </template>
    <template #note="{ item }">
      <span class="text-muted text-xs">{{ item.label }}</span>
    </template>
    <template #empty>
      <span class="text-sm">No matching drafts</span>
    </template>
  </UCommandPalette>
</template>

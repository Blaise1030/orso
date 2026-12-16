<script setup lang="ts">
import type { CommandPaletteGroup, InputProps } from "@nuxt/ui";
import UBadge from "@nuxt/ui/components/Badge.vue";
import UButton from "@nuxt/ui/components/Button.vue";
import UCommandPalette from "@nuxt/ui/components/CommandPalette.vue";
import UIcon from "@nuxt/ui/components/Icon.vue";
import { TASK_STATE_BADGE, type TaskState } from "./prStatus";

defineProps<{ groups: CommandPaletteGroup[] }>();
const emit = defineEmits<{ delete: [branch: string] }>();

/** Long titles and branch names wrap instead of being cut off, and the tags sit on their own line below (#263). */
const ui = {
  viewport: "max-h-[min(480px,60vh)] divide-y divide-default",
  input: "[&>input]:h-9",
  itemLabel: "text-clip whitespace-normal break-words",
  itemDescription: "text-clip whitespace-normal break-words",
};

const searchInput = { "data-testid": "changes-search" } as Omit<InputProps, "modelValue" | "defaultValue">;

/** Every task row says where it stands; one with no PR yet is not shared. */
function badge(item: object) {
  return TASK_STATE_BADGE[(item as { prState?: TaskState }).prState ?? "unshared"];
}
</script>

<template>
  <UCommandPalette
    :groups="groups"
    placeholder="Search tasks…"
    :input="searchInput"
    size="sm"
    :ui="ui"
  >
    <!-- The label comes from the palette's own item layout; the check, the description (branch and
         tags) and the delete button are custom. -->
    <template #change-leading="{ item }">
      <UIcon
        name="i-hugeicons-checkmark-circle-02"
        class="text-primary mt-0.5 size-4 shrink-0"
        :class="item.checked ? 'opacity-100' : 'opacity-0'"
      />
    </template>
    <!-- The branch name, then the tags on their own line so long names get the row's full width. -->
    <template #change-description="{ item }">
      <span v-if="item.description" class="block" data-testid="change-branch">{{ item.description }}</span>
      <span v-if="item.remote || item.branch" class="mt-1 flex flex-wrap gap-1">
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
        <UBadge
          v-if="item.branch"
          :color="badge(item).color"
          variant="subtle"
          size="sm"
          class="shrink-0 whitespace-nowrap"
          :data-state="item.prState ?? 'unshared'"
          data-testid="change-pr-state"
          :label="badge(item).label"
        />
      </span>
    </template>
    <template #change-trailing="{ item }">
      <!-- Its own action: stop the click (and the key/pointer events) from selecting the row. -->
      <UButton
        v-if="item.deletable"
        color="neutral"
        variant="ghost"
        size="xs"
        icon="i-hugeicons-delete-02"
        class="text-dimmed hover:text-error -my-1 shrink-0"
        :aria-label="`Delete ${item.label}`"
        title="Delete this task"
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
      <span class="text-sm">No matching tasks</span>
    </template>
  </UCommandPalette>
</template>

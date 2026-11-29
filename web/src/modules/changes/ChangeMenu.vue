<script setup lang="ts">
import type { CommandPaletteGroup, InputProps } from "@nuxt/ui";
import UBadge from "@nuxt/ui/components/Badge.vue";
import UButton from "@nuxt/ui/components/Button.vue";
import UCommandPalette from "@nuxt/ui/components/CommandPalette.vue";
import UIcon from "@nuxt/ui/components/Icon.vue";
import { PR_STATE_LABEL } from "./prStatus";

defineProps<{ groups: CommandPaletteGroup[] }>();
const emit = defineEmits<{ delete: [branch: string] }>();

const searchInput = { "data-testid": "changes-search" } as Omit<InputProps, "modelValue" | "defaultValue">;

function prStateLabel(state: keyof typeof PR_STATE_LABEL): string {
  return PR_STATE_LABEL[state];
}
</script>

<template>
  <UCommandPalette
    :groups="groups"
    placeholder="Search changes…"
    :input="searchInput"
    size="sm"
    :ui="{ viewport: 'max-h-64 divide-y divide-default', input: '[&>input]:h-9' }"
  >
    <!-- Label and description come from the palette's own item layout; only the check and the
         PR badge are custom. -->
    <template #change-leading="{ item }">
      <UIcon
        name="i-hugeicons-checkmark-circle-02"
        class="text-primary mt-0.5 size-4 shrink-0"
        :class="item.checked ? 'opacity-100' : 'opacity-0'"
      />
    </template>
    <template #change-trailing="{ item }">
      <UBadge
        v-if="item.prState"
        color="neutral"
        variant="outline"
        size="sm"
        class="shrink-0"
        :data-state="item.prState"
        data-testid="change-pr-state"
        :label="prStateLabel(item.prState)"
      />
      <!-- Its own action: stop the click (and the key/pointer events) from selecting the row. -->
      <UButton
        v-if="item.branch"
        color="neutral"
        variant="ghost"
        size="xs"
        icon="i-hugeicons-delete-02"
        class="text-dimmed hover:text-error -my-1 shrink-0"
        :aria-label="`Delete ${item.label}`"
        title="Delete this change"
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
      <span class="text-sm">No matching changes</span>
    </template>
  </UCommandPalette>
</template>

<script setup lang="ts">
import UButton from "@nuxt/ui/components/Button.vue";
import UFieldGroup from "@nuxt/ui/components/FieldGroup.vue";
import UIcon from "@nuxt/ui/components/Icon.vue";
import ChangesButton from "./ChangesButton.vue";
import MaybeTooltip from "./MaybeTooltip.vue";

/**
 * A task's actions in the rail: Share preview, then Changes and the task's status as one group.
 * The status control is the `status` slot (the app puts its menu there); without it a plain
 * status button shows `statusLabel`. Tooltips show only when their text is given.
 */
defineProps<{
  share?: { label: string; icon: string; tooltip?: string; loading?: boolean; disabled?: boolean } | null;
  changes: { label: string; added: number; removed: number; tooltip?: string };
  statusLabel?: string;
}>();
const emit = defineEmits<{ share: []; changes: [] }>();
</script>

<template>
  <div class="flex shrink-0 items-center gap-1" data-testid="task-actions">
    <MaybeTooltip v-if="share" :text="share.tooltip">
      <span class="inline-flex">
        <UButton
          color="neutral"
          variant="outline"
          size="sm"
          :icon="share.icon"
          :label="share.label"
          :loading="share.loading"
          :disabled="share.loading || share.disabled"
          data-testid="share-preview"
          @click="emit('share')"
        />
      </span>
    </MaybeTooltip>

    <!-- Changes and status as one segmented control: what this task changes, then where it stands. -->
    <UFieldGroup size="sm" data-testid="task-status-group">
      <MaybeTooltip :text="changes.tooltip">
        <ChangesButton
          :label="changes.label"
          :added="changes.added"
          :removed="changes.removed"
          counts-testid="task-changes"
          data-testid="task-changes"
          @click="emit('changes')"
        />
      </MaybeTooltip>
      <slot name="status">
        <UButton color="neutral" variant="outline" size="sm" trailing-icon="i-hugeicons-arrow-down-01" :ui="{ trailingIcon: 'size-3.5 text-dimmed' }">
          <UIcon name="i-hugeicons-circle" class="size-3.5 shrink-0" aria-hidden="true" />
          <span class="text-xs whitespace-nowrap">{{ statusLabel }}</span>
        </UButton>
      </slot>
    </UFieldGroup>
    <slot name="end" />
  </div>
</template>

<script setup lang="ts">
import { computed } from "vue";
import UButton from "@nuxt/ui/components/Button.vue";
import UDropdownMenu from "@nuxt/ui/components/DropdownMenu.vue";
import UFieldGroup from "@nuxt/ui/components/FieldGroup.vue";
import UIcon from "@nuxt/ui/components/Icon.vue";
import ChangesButton from "./ChangesButton.vue";
import MaybeTooltip from "./MaybeTooltip.vue";

/**
 * A task's actions in the rail: Share preview, then Changes and the task's status as one group.
 * The status control is the `status` slot (the app puts its menu there); without it a plain
 * status button shows `statusLabel`. Tooltips show only when their text is given.
 * `fold` (the rail is short of room): 1 shows Share and Changes as icons, 2 folds them into one
 * menu named `moreLabel`.
 */
const props = defineProps<{
  share?: { label: string; icon: string; tooltip?: string; loading?: boolean; disabled?: boolean } | null;
  changes: { label: string; added: number; removed: number; tooltip?: string };
  statusLabel?: string;
  fold?: number;
  moreLabel?: string;
}>();
const emit = defineEmits<{ share: []; changes: [] }>();

const moreItems = computed(() => [
  ...(props.share
    ? [{
        label: props.share.label,
        icon: props.share.icon,
        disabled: props.share.loading || props.share.disabled,
        onSelect: () => emit("share"),
      }]
    : []),
  { label: props.changes.label, icon: "i-hugeicons-git-compare", slot: "changes" as const, onSelect: () => emit("changes") },
]);
</script>

<template>
  <div class="flex shrink-0 items-center gap-1" data-testid="task-actions">
    <!-- Non-modal like the status menu: a modal menu locks <body> and restyles the page behind it. -->
    <UDropdownMenu v-if="(fold ?? 0) >= 2" :items="moreItems" :modal="false" :content="{ align: 'end' }">
      <UButton
        color="neutral"
        variant="outline"
        size="sm"
        square
        icon="i-hugeicons-more-horizontal"
        :loading="share?.loading"
        :aria-label="moreLabel"
        data-testid="task-more"
      />
      <template #changes-trailing>
        <span class="flex gap-1 text-xs tabular-nums">
          <span class="text-success">+{{ changes.added }}</span>
          <span class="text-error">−{{ changes.removed }}</span>
        </span>
      </template>
    </UDropdownMenu>
    <MaybeTooltip v-if="share && (fold ?? 0) < 2" :text="share.tooltip ?? ((fold ?? 0) >= 1 ? share.label : undefined)">
      <span class="inline-flex">
        <UButton
          color="neutral"
          variant="outline"
          size="sm"
          :icon="share.icon"
          :label="(fold ?? 0) >= 1 ? undefined : share.label"
          :aria-label="share.label"
          :square="(fold ?? 0) >= 1"
          :loading="share.loading"
          :disabled="share.loading || share.disabled"
          data-testid="share-preview"
          @click="emit('share')"
        />
      </span>
    </MaybeTooltip>

    <!-- Changes and status as one segmented control: what this task changes, then where it stands. -->
    <UFieldGroup size="sm" data-testid="task-status-group">
      <MaybeTooltip v-if="(fold ?? 0) < 2" :text="changes.tooltip">
        <ChangesButton
          :icon-only="(fold ?? 0) >= 1"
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

<script setup lang="ts">
import UBadge from "@nuxt/ui/components/Badge.vue";
import UButton from "@nuxt/ui/components/Button.vue";
import UIcon from "@nuxt/ui/components/Icon.vue";

/**
 * A small chip in the chat composer's header: what the next message is about (the picked element,
 * the preview page, the device, an attachment). Removable chips show a close button, on the
 * `removeSide` end; extra attributes (e.g. `data-testid`) land on the badge.
 */
withDefaults(
  defineProps<{
    label: string;
    icon?: string;
    /** Accessible name of the close button; the chip is not removable without it. */
    removeLabel?: string;
    removeSide?: "start" | "end";
    variant?: "soft" | "outline";
    removeTestid?: string;
  }>(),
  { removeSide: "start", variant: "soft" },
);
defineEmits<{ remove: [] }>();
</script>

<template>
  <UBadge color="neutral" :variant="variant" :class="['max-w-full gap-1', removeSide === 'start' ? 'pl-0.5' : 'pr-0.5']">
    <UButton
      v-if="removeLabel && removeSide === 'start'"
      color="neutral"
      variant="ghost"
      size="xs"
      icon="i-hugeicons-cancel-01"
      class="shrink-0 p-0.5"
      :ui="{ leadingIcon: 'size-3' }"
      :aria-label="removeLabel"
      :data-testid="removeTestid"
      @click="$emit('remove')"
    />
    <UIcon v-if="icon" :name="icon" class="size-3 shrink-0" aria-hidden="true" />
    <span class="min-w-0 truncate">{{ label }}</span>
    <UButton
      v-if="removeLabel && removeSide === 'end'"
      color="neutral"
      variant="ghost"
      size="xs"
      icon="i-hugeicons-cancel-01"
      class="shrink-0 p-0.5"
      :ui="{ leadingIcon: 'size-3' }"
      :aria-label="removeLabel"
      :data-testid="removeTestid"
      @click="$emit('remove')"
    />
  </UBadge>
</template>

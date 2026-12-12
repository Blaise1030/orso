<script setup lang="ts">
import UButton from "@nuxt/ui/components/Button.vue";

/**
 * The chat's top bar: a `leading` slot (the history picker), the title, extra `actions`, then the
 * new-chat button. Attributes such as a drag region land on the bar.
 */
defineProps<{ title: string; newChatLabel: string }>();
const emit = defineEmits<{ new: [] }>();
</script>

<template>
  <div class="flex h-10 shrink-0 items-center gap-1 px-1.5">
    <slot name="leading" />
    <slot name="title">
      <span class="min-w-0 flex-1 truncate px-1 text-sm">{{ title }}</span>
    </slot>
    <slot name="actions" />
    <UButton
      color="neutral"
      variant="ghost"
      size="sm"
      icon="i-hugeicons-plus-sign"
      :aria-label="newChatLabel"
      data-testid="chat-new"
      @click="emit('new')"
    />
    <slot name="end" />
  </div>
</template>

<script setup lang="ts">
import UTooltip from "@nuxt/ui/components/Tooltip.vue";

/**
 * A tooltip when there is text for one, the bare child when there is not. UTooltip needs a tooltip
 * provider above it (the app has one); a consumer that gives no text, like the marketing site, needs none.
 */
defineProps<{ text?: string; kbds?: string[]; disabled?: boolean; side?: "top" | "bottom" | "left" | "right" }>();
</script>

<template>
  <UTooltip v-if="text" :text="text" :kbds="kbds" :disabled="disabled" :content="{ side: side ?? 'bottom' }">
    <slot />
  </UTooltip>
  <slot v-else />
</template>

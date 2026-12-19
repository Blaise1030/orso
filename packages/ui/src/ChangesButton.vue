<script setup lang="ts">
import UButton from "@nuxt/ui/components/Button.vue";

/** "Changes +13 −0": what a task changes from the live site, as one outlined button. */
defineProps<{
  label: string;
  added: number;
  removed: number;
  ariaLabel?: string;
  /** Prefix for the `-added` / `-removed` test ids on the counts. */
  countsTestid?: string;
  /** Short of room: the counts without the label (screen readers still hear it). */
  iconOnly?: boolean;
}>();
</script>

<template>
  <UButton
    color="neutral"
    variant="outline"
    size="sm"
    icon="i-hugeicons-git-compare"
    :ui="{ leadingIcon: 'size-3.5 text-muted' }"
    :aria-label="ariaLabel ?? label"
  >
    <span v-if="!iconOnly" class="text-xs">{{ label }}</span>
    <span class="text-success text-xs tabular-nums" :data-testid="countsTestid && `${countsTestid}-added`">+{{ added }}</span>
    <span class="text-error text-xs tabular-nums" :data-testid="countsTestid && `${countsTestid}-removed`">−{{ removed }}</span>
  </UButton>
</template>

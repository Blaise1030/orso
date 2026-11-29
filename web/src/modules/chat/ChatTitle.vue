<script setup lang="ts">
import { computed } from "vue";
import UBadge from "@nuxt/ui/components/Badge.vue";
import { titleParts } from "./references";

/**
 * A chat title as people read it: a picked element or editor selection at its start shows as a
 * small tag (`div.page`, `a.md`), then the words, all on one truncated line. Raw reference
 * markup never shows.
 */
const props = defineProps<{ title: string }>();
const parts = computed(() => titleParts(props.title));
</script>

<template>
  <span class="flex min-w-0 items-center gap-1.5" :title="title">
    <UBadge
      v-if="parts.elements.length"
      color="neutral"
      variant="outline"
      size="sm"
      :icon="parts.icons[0]"
      :label="parts.elements[0]"
      data-testid="chat-title-tag"
      class="max-w-32 shrink-0 font-mono"
      :ui="{ label: 'truncate', leadingIcon: 'size-3' }"
    />
    <span v-if="parts.text || !parts.elements.length" class="min-w-0 truncate">{{ parts.text || title }}</span>
  </span>
</template>

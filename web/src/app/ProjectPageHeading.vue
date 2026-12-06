<script setup lang="ts">
import UIcon from "@nuxt/ui/components/Icon.vue";

defineProps<{ title: string; icon?: string; description?: string | null }>();
</script>

<template>
  <div class="flex min-w-0 flex-col justify-center gap-0 pr-4" data-testid="page-heading">
    <div class="flex min-w-0 items-center gap-2">
      <UIcon v-if="icon" :name="icon" class="text-muted size-5 shrink-0" aria-hidden="true" data-testid="page-heading-icon" />
      <h1 class="text-highlighted min-w-0 truncate text-lg leading-tight font-semibold">{{ title }}</h1>
    </div>
    <p v-if="description" class="text-muted truncate text-xs leading-tight" data-testid="page-heading-description">
      {{ description }}
    </p>
  </div>
</template>
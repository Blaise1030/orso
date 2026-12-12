<script setup lang="ts">
import UButton from "@nuxt/ui/components/Button.vue";
import UEmpty from "@nuxt/ui/components/Empty.vue";

/** The chat's empty state: a prompt to start, with one button per suggested request. */
defineProps<{
  title: string;
  description: string;
  suggestions: readonly string[];
  /** Added to each suggestion button (the app's tests find them by it). */
  suggestionTestid?: string;
}>();
defineEmits<{ pick: [suggestion: string] }>();
</script>

<template>
  <UEmpty
    variant="naked"
    icon="i-hugeicons-message-01"
    :title="title"
    :description="description"
    size="sm"
    class="min-h-0 flex-1 px-3"
    :ui="{ body: 'w-full', actions: 'w-full' }"
  >
    <template #actions>
      <div class="flex w-full flex-col gap-2">
        <UButton
          v-for="suggestion in suggestions"
          :key="suggestion"
          color="neutral"
          variant="outline"
          size="sm"
          block
          class="justify-start py-2 text-left whitespace-normal"
          :data-testid="suggestionTestid"
          :label="suggestion"
          @click="$emit('pick', suggestion)"
        />
      </div>
    </template>
  </UEmpty>
</template>

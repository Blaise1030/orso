<script setup lang="ts">
import { computed, ref } from "vue";
import UAlert from "@nuxt/ui/components/Alert.vue";
import UButton from "@nuxt/ui/components/Button.vue";
import NewChangeDialog from "./NewChangeDialog.vue";
import { useChangesStore } from "./store";

/**
 * On a GitHub project's live site nothing can be saved directly (the daemon's `require_change`),
 * so every editing page says so up front and offers the way out. Local-only projects edit `main`.
 */
const props = defineProps<{ projectId: string; repo: string | null }>();
const store = useChangesStore();
const open = ref(false);

const show = computed(
  () => !!props.repo && store.projectId === props.projectId && !store.loading && !store.active,
);
</script>

<template>
  <div v-if="show" class="px-4 pt-3" data-testid="live-site-callout">
    <UAlert
      role="status"
      color="neutral"
      variant="outline"
      orientation="horizontal"
      icon="i-hugeicons-square-lock-02"
      description="You're on the live site, which can't be edited directly. Create a task to make changes."
    >
      <template #actions>
        <UButton type="button" size="sm" label="Create task" data-testid="live-site-create-task" @click="open = true" />
      </template>
    </UAlert>
    <NewChangeDialog v-model:open="open" :project-id="projectId" />
  </div>
</template>

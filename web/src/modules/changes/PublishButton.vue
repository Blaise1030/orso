<script setup lang="ts">
import UButton from "@nuxt/ui/components/Button.vue";
import { useChangesStore } from "./store";
import { usePublish } from "./usePublish";

const props = defineProps<{ projectId: string; repo: string | null }>();
const store = useChangesStore();
const { visible, canMerge, disabledReason, publish: onPublish } = usePublish(
  () => props.projectId,
  () => props.repo,
);
</script>

<template>
  <UButton
    v-if="visible"
    size="sm"
    block
    icon="i-hugeicons-rocket-01"
    class="justify-center"
    data-testid="publish-change"
    :title="canMerge ? undefined : disabledReason"
    :loading="store.publishing"
    :disabled="store.publishing || !canMerge"
    :label="store.publishing ? 'Publishing…' : 'Publish'"
    @click="onPublish"
  />
</template>

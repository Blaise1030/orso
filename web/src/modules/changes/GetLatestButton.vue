<script setup lang="ts">
import { computed } from "vue";
import UButton from "@nuxt/ui/components/Button.vue";
import UTooltip from "@nuxt/ui/components/Tooltip.vue";
import { GIT_WAITING } from "@/core/api";
import { useAssistantStore } from "@/modules/assistant";
import { getLatest } from "./getLatest";
import { useChangesStore } from "./store";

defineProps<{ projectId: string; buttonClass?: string }>();
const store = useChangesStore();
const assistant = useAssistantStore();

/** Null while the daemon hasn't said — keep it enabled rather than wrongly disabling. */
const nothingToSync = computed(() => store.syncNeeded === false);
const title = computed(() => {
  if (!assistant.gitReady) return GIT_WAITING;
  return nothingToSync.value ? "Already up to date" : "Sync with live site";
});
const disabled = computed(
  () =>
    !assistant.gitReady || store.updating || store.switching || store.creating || nothingToSync.value,
);
</script>

<template>
  <!-- Not offered on a task picked up from another branch: orso never syncs it. -->
  <UTooltip v-if="store.syncsWithLive" :text="title" :delay-duration="300">
    <!-- A disabled button gets no pointer events; the span keeps the tooltip working. -->
    <span class="inline-flex">
      <UButton
        color="neutral"
        variant="outline"
        size="sm"
        square
        icon="i-hugeicons-cloud-download"
        :loading="store.updating"
        :class="buttonClass"
        data-testid="get-latest"
        :aria-label="title"
        :disabled="disabled"
        @click="getLatest(projectId)"
      />
    </span>
  </UTooltip>
</template>

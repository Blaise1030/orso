<script setup lang="ts">
import { computed } from "vue";
import UButton from "@nuxt/ui/components/Button.vue";
import UEmpty from "@nuxt/ui/components/Empty.vue";
import UProgress from "@nuxt/ui/components/Progress.vue";
import { GIT_WAITING } from "@/core/api";
import { useAssistantStore } from "@/modules/assistant";

/**
 * What a project shows while orso's own git downloads: "Downloading Git…" with its progress,
 * or the error with Retry when the download failed. The page swaps it for the project once
 * runtime events say git is ready.
 */
const assistant = useAssistantStore();
const git = computed(() => assistant.snapshot?.git ?? null);
const failed = computed(() => git.value?.phase === "downloadError");
const percent = computed(() => assistant.gitProgress);
</script>

<template>
  <div
    class="flex h-full min-h-0 w-full items-center justify-center p-6"
    data-testid="git-waiting"
    role="status"
  >
    <UEmpty
      v-if="failed"
      variant="naked"
      icon="i-hugeicons-alert-circle"
      title="We couldn't download Git"
      class="max-w-md"
    >
      <template #description>
        Your project opens once orso has its own copy of Git. Check your connection and try again.
        <span v-if="git?.message" class="text-muted mt-1 block text-xs" data-testid="git-waiting-error">{{ git.message }}</span>
      </template>
      <template #actions>
        <UButton
          color="primary"
          label="Retry"
          icon="i-hugeicons-reload"
          data-testid="git-retry"
          @click="assistant.retry('git')"
        />
      </template>
    </UEmpty>
    <UEmpty
      v-else
      variant="naked"
      icon="i-hugeicons-download-04"
      :title="GIT_WAITING"
      description="orso is getting its own copy of Git. Your project opens on its own when it's ready."
      class="max-w-md"
    >
      <template #actions>
        <div class="flex w-64 items-center gap-2">
          <UProgress
            :model-value="percent"
            size="sm"
            :get-value-label="() => `${GIT_WAITING} ${percent ?? 0}%`"
          />
          <span class="text-muted text-xs tabular-nums">{{ percent ?? 0 }}%</span>
        </div>
      </template>
    </UEmpty>
  </div>
</template>

<script setup lang="ts">
// Header "Send feedback": a link (not window.open) so the browser never blocks it as a popup.
import { onMounted, ref } from "vue";
import UButton from "@nuxt/ui/components/Button.vue";
import UTooltip from "@nuxt/ui/components/Tooltip.vue";
import { useDaemon } from "@/core/daemon";
import { feedbackUrl } from "./feedback";

const daemon = useDaemon();
const version = ref<string | null>(null);
const system = navigator.userAgent;
onMounted(() => {
  daemon.api.health().then(h => (version.value = h.version), () => {});
});
</script>

<template>
  <UTooltip text="Send feedback" :content="{ side: 'bottom' }">
    <UButton
      color="neutral"
      variant="ghost"
      square
      icon="i-hugeicons-information-circle"
      aria-label="Send feedback"
      :to="feedbackUrl(version, system)"
      target="_blank"
      data-testid="feedback-button"
      :ui="{ base: 'size-7 justify-center rounded-full', leadingIcon: 'size-4.5' }"
    />
  </UTooltip>
</template>

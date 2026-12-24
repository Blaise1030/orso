<script setup lang="ts">
// "Send feedback", in App settings → About and as an icon in the header: a link (not window.open) so the browser never blocks it as a popup.
import { onMounted, ref } from "vue";
import UButton from "@nuxt/ui/components/Button.vue";
import UTooltip from "@nuxt/ui/components/Tooltip.vue";
import { useDaemon } from "@/core/daemon";
import { feedbackUrl } from "./feedback";

defineProps<{ iconOnly?: boolean }>();
const daemon = useDaemon();
const version = ref<string | null>(null);
const system = navigator.userAgent;
onMounted(() => {
  daemon.api.health().then(h => (version.value = h.version), () => {});
});
</script>

<template>
  <UTooltip v-if="iconOnly" text="Send feedback" :content="{ side: 'bottom' }">
    <UButton
      color="neutral"
      variant="ghost"
      square
      icon="i-hugeicons-message-question"
      aria-label="Send feedback"
      :to="feedbackUrl(version, system)"
      target="_blank"
      data-testid="feedback-button"
      :ui="{ base: 'size-7 justify-center rounded-md', leadingIcon: 'size-4.5' }"
    />
  </UTooltip>
  <UButton
    v-else
    color="neutral"
    variant="outline"
    size="sm"
    label="Send feedback"
    :to="feedbackUrl(version, system)"
    target="_blank"
    data-testid="feedback-button"
  />
</template>

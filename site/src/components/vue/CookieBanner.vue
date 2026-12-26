<script setup lang="ts">
import { onMounted, ref } from "vue";
import UButton from "@nuxt/ui/components/Button.vue";
import { consent, setConsent, type Consent } from "../../lib/analytics";

/** Cookie choice, bottom left (the Edit-this-page switch sits bottom centre). Visits are counted without cookies until "Accept". */
const props = defineProps<{ labels: { text: string; privacy: string; accept: string; decline: string }; privacyHref: string }>();

const show = ref(false); // until mounted: no banner in the static HTML, so returning visitors see no flash
onMounted(() => (show.value = window.self === window.top && consent() === null));

function choose(value: Consent) {
  setConsent(value);
  show.value = false;
}
</script>

<template>
  <div
    v-if="show"
    role="region"
    data-cookie-banner
    :aria-label="props.labels.privacy"
    class="fixed inset-x-gutter bottom-gutter z-50 flex flex-col gap-3 rounded-lg border border-line bg-surface p-4 text-small text-muted shadow-raised sm:right-auto sm:max-w-sm"
  >
    <p>
      {{ props.labels.text }}
      <a :href="props.privacyHref" class="link">{{ props.labels.privacy }}</a>
    </p>
    <div class="flex gap-2">
      <UButton size="sm" :label="props.labels.accept" class="press" @click="choose('accepted')" />
      <UButton size="sm" color="neutral" variant="ghost" :label="props.labels.decline" class="press" @click="choose('declined')" />
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from "vue";
import UBanner from "@nuxt/ui/components/Banner.vue";
import UButton from "@nuxt/ui/components/Button.vue";
import DownloadButton, { type DownloadLabels } from "./DownloadButton.vue";

/**
 * The `/try` page: the real Orso app (`/app-demo/demo.html`, built from `web/` on a fake daemon by
 * `npm run demo`) filling the window. The banner slides in from the top once the page is up; the app
 * scales up to full size and scales up when it has loaded, and brings its own top bar and chat column in (`web/src/demo/enter.css`).
 */
defineProps<{
  labels: { title: string; frameTitle: string; loading: string; demoBadge: string; demoNotice: string; back: string };
  download: DownloadLabels;
  backHref: string;
}>();

const DEMO_URL = "/app-demo/demo.html";
/** Set once mounted: the page the visitor came from (`?path=`) decides which module the demo opens in. */
const src = ref("");
const shown = ref(false);
const ready = ref(false);
const frame = ref<HTMLIFrameElement | null>(null);

onMounted(() => {
  const from = new URLSearchParams(location.search).get("path");
  src.value = from ? `${DEMO_URL}?path=${encodeURIComponent(from)}` : DEMO_URL;
  requestAnimationFrame(() => (shown.value = true));
});
</script>

<template>
  <div class="flex h-dvh flex-col bg-surface">
    <h1 class="sr-only">{{ labels.title }}</h1>
    <!-- Always visible, so nobody mistakes the demo for their own project. -->
    <UBanner
      class="shrink-0 bg-night text-on-night transition-[translate] duration-slow ease-settle"
      :class="shown ? 'translate-y-0' : '-translate-y-full'"
      color="neutral"
      :ui="{ container: 'max-w-none px-2 sm:px-2 lg:px-2', left: 'hidden', right: 'hidden', center: 'w-full justify-start gap-3', title: 'flex-1 text-left' }"
      :title="`${labels.demoBadge}: ${labels.demoNotice}`"
    >
      <template #leading>
        <UButton :to="backHref" color="neutral" variant="outline" class="bg-transparent text-on-night ring-night-line hover:bg-night-raised" icon="i-hugeicons-arrow-left-02" :aria-label="labels.back" :title="labels.back" />
      </template>
      <template #actions><DownloadButton compact on-dark :labels="download" /></template>
    </UBanner>
    <div class="relative min-h-0 flex-1">
      <p v-if="!ready" class="absolute inset-0 m-0 flex items-center justify-center text-small text-muted" role="status">
        {{ labels.loading }}
      </p>
      <iframe
        v-if="src"
        ref="frame"
        :src="src"
        :title="labels.frameTitle"
        class="block size-full origin-top border-0 transition-[scale] duration-slow ease-settle"
        :class="ready ? 'scale-100 opacity-100' : 'scale-95 opacity-0'"
        @load="ready = true"
      />
    </div>
  </div>
</template>

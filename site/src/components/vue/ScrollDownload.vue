<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { consent } from "../../lib/analytics";
import DownloadButton, { type DownloadLabels } from "./DownloadButton.vue";

const props = defineProps<{ labels: DownloadLabels; floatLabel: string }>();

const SCROLL_SHOW = 160;

const ready = ref(false);
const scrolled = ref(false);
const cookieOpen = ref(false);

const visible = computed(() => ready.value && scrolled.value);
const labels = computed(() => ({ ...props.labels, button: props.floatLabel, short: props.floatLabel }));

function syncScroll() {
  scrolled.value = window.scrollY > SCROLL_SHOW;
}

function syncCookie() {
  cookieOpen.value = window.self === window.top && consent() === null;
}

let cookieWatch: MutationObserver | undefined;

onMounted(() => {
  if (window.self !== window.top) return;
  ready.value = true;
  syncScroll();
  syncCookie();
  window.addEventListener("scroll", syncScroll, { passive: true });
  cookieWatch = new MutationObserver(syncCookie);
  cookieWatch.observe(document.body, { childList: true, subtree: true });
});

onBeforeUnmount(() => {
  window.removeEventListener("scroll", syncScroll);
  cookieWatch?.disconnect();
});
</script>

<template>
  <div
    v-if="visible"
    class="fixed right-gutter z-40"
    :class="cookieOpen ? 'bottom-52 sm:bottom-gutter' : 'bottom-gutter'"
  >
    <DownloadButton compact dropdown :labels="labels" />
  </div>
</template>

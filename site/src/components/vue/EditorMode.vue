<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from "vue";
import USwitch from "@nuxt/ui/components/Switch.vue";

/**
 * The landing page's side of the demo. On the page itself it is a switch, centred at the bottom, that
 * opens `/try` (the real Orso app on a fake daemon, see `TryDemo.vue`). Inside the demo's preview
 * frame this same page is shown again: there it renders nothing and instead shows the edits the
 * demo's assistant makes.
 */
const props = defineProps<{ label: string; href: string }>();

/** Where the demo's assistant leaves the headline it wrote (see `web/src/demo/agent.ts`). */
const HEADLINE_KEY = "orso-demo:headline";

/** Replace the hero headline, replaying its word-by-word entrance. */
function applyHeadline(text: string) {
  // The demo can embed a blog post or a help article: only the landing page has the headline the assistant edits.
  if (!/^\/((zh|ms)\/)?$/.test(window.location.pathname)) return;
  const h1 = document.querySelector<HTMLElement>("main h1");
  if (!h1 || h1.textContent?.trim() === text) return;
  h1.replaceChildren(
    ...text.split(" ").flatMap((word, index) => {
      const span = document.createElement("span");
      span.className = "word";
      span.style.setProperty("--word-delay", `${index * 45}ms`);
      span.textContent = word;
      return [span, " "];
    }),
  );
}
function onStorage(event: StorageEvent) {
  if (event.key === HEADLINE_KEY && event.newValue) applyHeadline(event.newValue);
}

const embedded = ref(true); // until mounted: no switch in the static HTML
const going = ref(false);
function go() {
  going.value = true; // the switch shows on while the demo page loads
  window.location.assign(props.href);
}

onMounted(() => {
  embedded.value = window.self !== window.top;
  window.addEventListener("pageshow", onPageShow);
  if (embedded.value) {
    const saved = sessionStorage.getItem(HEADLINE_KEY);
    if (saved) applyHeadline(saved);
    window.addEventListener("storage", onStorage);
  }
});
/** Coming back from the demo (bfcache) restores the page as it was left: the switch is off again. */
function onPageShow(event: PageTransitionEvent) {
  if (event.persisted) going.value = false;
}
onBeforeUnmount(() => {
  window.removeEventListener("storage", onStorage);
  window.removeEventListener("pageshow", onPageShow);
});
</script>

<template>
  <!-- A switch, centred at the bottom: flipping it on opens the demo (`/try`) on this page's module. -->
  <label
    v-if="!embedded"
    class="fixed bottom-gutter left-1/2 z-50 hidden -translate-x-1/2 lg:flex cursor-pointer items-center gap-3 rounded-full bg-accent py-2 pr-3 pl-4 text-small font-medium text-on-accent shadow-raised"
  >
    <span>{{ label }}</span>
    <USwitch
      color="neutral"
      :ui="{
        base: 'data-[state=unchecked]:bg-on-accent/25 data-[state=checked]:bg-on-accent',
        thumb: 'bg-on-accent data-[state=checked]:bg-accent',
      }"
      :model-value="going"
      :aria-label="label"
      @update:model-value="go"
    />
  </label>
</template>

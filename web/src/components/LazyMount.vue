<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from "vue";

/**
 * Renders its slot only once it comes within `margin` of the screen, and keeps it after that.
 * Until then it shows the `placeholder` slot, which should hold the content's rough height so
 * scrolling and jumps land close. Where the browser has no IntersectionObserver it renders at once.
 */
const props = withDefaults(defineProps<{ margin?: string }>(), { margin: "800px 0px" });
defineSlots<{ default(): unknown; placeholder(): unknown }>();

const root = ref<HTMLElement | null>(null);
const shown = ref(typeof IntersectionObserver === "undefined");
let observer: IntersectionObserver | null = null;

onMounted(() => {
  if (shown.value || !root.value) return;
  observer = new IntersectionObserver(
    (entries) => {
      if (!entries.some((e) => e.isIntersecting)) return;
      shown.value = true;
      observer?.disconnect();
      observer = null;
    },
    { rootMargin: props.margin },
  );
  observer.observe(root.value);
});
onBeforeUnmount(() => observer?.disconnect());
</script>

<template>
  <div ref="root">
    <slot v-if="shown" />
    <slot v-else name="placeholder" />
  </div>
</template>

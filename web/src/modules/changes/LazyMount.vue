<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from "vue";

/**
 * Renders its slot only once it comes within `margin` of the visible area, and keeps it after
 * that. Until then it shows the `placeholder` slot, which should hold the content's rough
 * height so scrolling and jumps land close.
 *
 * Inside a scroll pane, pass the pane as `root`: measured against the window, a pane clips its
 * content before the margin applies, so nothing would render ahead of the visible part. A
 * `root` of `null` waits for the pane to mount. Without IntersectionObserver it renders at once.
 */
const props = withDefaults(defineProps<{ root?: HTMLElement | null; margin?: string }>(), {
  root: undefined,
  margin: "800px 0px",
});
defineSlots<{ default(): unknown; placeholder(): unknown }>();

const el = ref<HTMLElement | null>(null);
const shown = ref(typeof IntersectionObserver === "undefined");
let observer: IntersectionObserver | null = null;

function stop() {
  observer?.disconnect();
  observer = null;
}

watch(
  [el, () => props.root],
  ([target, root]) => {
    stop();
    if (shown.value || !target || root === null) return;
    observer = new IntersectionObserver(
      (entries) => {
        if (!entries.some((e) => e.isIntersecting)) return;
        shown.value = true;
        stop();
      },
      { root: root ?? null, rootMargin: props.margin },
    );
    observer.observe(target);
  },
  { flush: "post", immediate: true },
);
onBeforeUnmount(stop);
</script>

<template>
  <div ref="el">
    <slot v-if="shown" />
    <slot v-else name="placeholder" />
  </div>
</template>

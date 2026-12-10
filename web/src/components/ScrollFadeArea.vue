<script setup lang="ts">
import { onMounted, ref } from "vue";
import { useResizeObserver } from "@vueuse/core";

/**
 * A scroll container whose top and bottom edges fade while there is more content that way.
 *
 * The fades are two gradient overlays toggled by opacity, not a mask on the container: in
 * WebKit (the desktop app) a mask on a scroll container repaints all of its content on every
 * scroll frame, which made long chats and review threads lag. Attributes and classes land on
 * the scroll container itself; `fadeClass` gives the gradient's start colour, which must
 * match the background behind the area (for example `from-default`). The fades sit at z-5:
 * above the content, below the z-10 "scroll to bottom" button Nuxt UI's chat list draws.
 */
defineOptions({ inheritAttrs: false });
defineProps<{ fadeClass: string }>();
const emit = defineEmits<{ scroll: [event: Event] }>();

/** Content closer than this (px) to an edge counts as at it, so that edge shows no fade. */
const EDGE = 1;

const viewport = ref<HTMLElement | null>(null);
const content = ref<HTMLElement | null>(null);
const top = ref(false);
const bottom = ref(false);

function measure() {
  const el = viewport.value;
  if (!el) return;
  top.value = el.scrollTop > EDGE;
  bottom.value = el.scrollHeight - el.scrollTop - el.clientHeight > EDGE;
}

function onScroll(event: Event) {
  measure();
  emit("scroll", event);
}

// New messages or a resized panel change what is beyond each edge without a scroll event.
useResizeObserver(viewport, measure);
useResizeObserver(content, measure);
onMounted(measure);

defineExpose({ viewport, measure });
</script>

<template>
  <div class="relative flex min-h-0 flex-1 flex-col">
    <div ref="viewport" v-bind="$attrs" @scroll.passive="onScroll">
      <div ref="content">
        <slot />
      </div>
    </div>
    <div
      class="pointer-events-none absolute inset-x-0 top-0 z-[5] h-8 bg-gradient-to-b to-transparent transition-opacity duration-150"
      :class="[fadeClass, top ? 'opacity-100' : 'opacity-0']"
      :data-visible="top"
      aria-hidden="true"
      data-testid="scroll-fade-top"
    />
    <div
      class="pointer-events-none absolute inset-x-0 bottom-0 z-[5] h-8 bg-gradient-to-t to-transparent transition-opacity duration-150"
      :class="[fadeClass, bottom ? 'opacity-100' : 'opacity-0']"
      :data-visible="bottom"
      aria-hidden="true"
      data-testid="scroll-fade-bottom"
    />
  </div>
</template>

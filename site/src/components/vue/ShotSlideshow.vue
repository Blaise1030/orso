<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import UButton from "@nuxt/ui/components/Button.vue";
import type { AppShotData } from "../../lib/appShotTypes";
import AppShot from "./AppShot.vue";

/**
 * A short sequence of real app captures, one step of a flow per slide, with a caption under each.
 * Slides sit on top of each other and cross-fade with a CSS opacity transition. It advances on its
 * own while it is on screen, pauses while hovered or focused (and with its pause button), and never
 * autoplays under prefers-reduced-motion. Dots and arrows move between slides by hand.
 */
export type ShotSlide = { shot: AppShotData; alt: string; caption: string };

const props = withDefaults(
  defineProps<{
    slides: ShotSlide[];
    /** Accessible name for the whole slideshow, e.g. the step it illustrates. */
    label: string;
    sizes?: string;
    /** Milliseconds each slide stays before the next one fades in. */
    interval?: number;
  }>(),
  { sizes: "100vw", interval: 4500 },
);

const active = ref(0);
const paused = ref(false); // the visitor's pause button
const holding = ref(false); // hover or keyboard focus inside
const inView = ref(false);
const reducedMotion = ref(false);
const root = ref<HTMLElement | null>(null);

const playing = computed(() => !paused.value && !holding.value && inView.value && !reducedMotion.value);

let timer: ReturnType<typeof setInterval> | undefined;
let observer: IntersectionObserver | undefined;
let motionQuery: MediaQueryList | undefined;

function go(index: number) {
  const count = props.slides.length;
  active.value = (index + count) % count;
  restart();
}

function restart() {
  clearInterval(timer);
  timer = setInterval(() => {
    if (playing.value) active.value = (active.value + 1) % props.slides.length;
  }, props.interval);
}

const onMotion = (e: MediaQueryListEvent) => (reducedMotion.value = e.matches);

onMounted(() => {
  motionQuery = matchMedia("(prefers-reduced-motion: reduce)");
  reducedMotion.value = motionQuery.matches;
  motionQuery.addEventListener("change", onMotion);
  observer = new IntersectionObserver(([entry]) => (inView.value = entry?.isIntersecting ?? false), { threshold: 0.4 });
  if (root.value) observer.observe(root.value);
  restart();
});

onBeforeUnmount(() => {
  clearInterval(timer);
  observer?.disconnect();
  motionQuery?.removeEventListener("change", onMotion);
});
</script>

<template>
  <section
    ref="root"
    :aria-label="props.label"
    aria-roledescription="carousel"
    class="w-full"
    @mouseenter="holding = true"
    @mouseleave="holding = false"
    @focusin="holding = true"
    @focusout="holding = false"
  >
    <div class="grid">
      <figure
        v-for="(slide, index) in props.slides"
        :key="index"
        class="col-start-1 row-start-1 m-0 transition-opacity duration-slow ease-gentle"
        :class="index === active ? 'opacity-100' : 'pointer-events-none opacity-0'"
        :aria-hidden="index !== active"
        :inert="index !== active"
        aria-roledescription="slide"
        :aria-label="`${index + 1} of ${props.slides.length}`"
      >
        <AppShot :shot="slide.shot" :alt="slide.alt" :sizes="props.sizes" />
        <figcaption class="mt-2 px-6 text-small text-muted lg:px-0">{{ slide.caption }}</figcaption>
      </figure>
    </div>

    <div class="mt-2 flex items-center justify-between gap-3 px-6 lg:px-0">
      <div class="flex items-center gap-2">
        <UButton
          v-for="(slide, index) in props.slides"
          :key="index"
          variant="link"
          color="neutral"
          :aria-label="`Show slide ${index + 1}: ${slide.caption}`"
          :aria-current="index === active ? 'true' : undefined"
          class="size-2 rounded-full p-0 transition-colors duration-gentle ease-gentle"
          :class="index === active ? 'bg-ink' : 'bg-line hover:bg-muted'"
          @click="go(index)"
        />
      </div>
      <div class="flex gap-2">
        <UButton
          v-if="!reducedMotion"
          size="sm"
          color="neutral"
          variant="outline"
          :icon="paused ? 'i-hugeicons-play' : 'i-hugeicons-pause'"
          :aria-label="paused ? 'Play slideshow' : 'Pause slideshow'"
          @click="paused = !paused"
        />
        <UButton
          size="sm"
          color="neutral"
          variant="outline"
          icon="i-hugeicons-arrow-left-01"
          aria-label="Previous slide"
          @click="go(active - 1)"
        />
        <UButton
          size="sm"
          color="neutral"
          variant="outline"
          icon="i-hugeicons-arrow-right-01"
          aria-label="Next slide"
          @click="go(active + 1)"
        />
      </div>
    </div>
  </section>
</template>

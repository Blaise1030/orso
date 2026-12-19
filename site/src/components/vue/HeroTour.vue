<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import UButton from "@nuxt/ui/components/Button.vue";
import type { AppShotData } from "../../lib/appShotTypes";
import AppShot from "./AppShot.vue";

/**
 * The hero's product tour: one large app window on a painted backdrop (slotted in from Astro), with
 * round arrows on its edges and a Play/Pause pill, a caption under it (bold screen name, then one
 * line), and a strip of thumbnails. The active thumbnail is outlined in the accent and a hairline
 * fills along its foot; when it is full the tour moves on. It plays only while on screen, holds
 * while hovered or focused, and never autoplays under prefers-reduced-motion (the progress line is
 * not drawn, so nothing advances).
 */
export type TourSlide = { shot: AppShotData; alt: string; label: string; caption: string; play?: boolean };
export type TourLabels = { tour: string; pause: string; play: string; previous: string; next: string; show: string };

const props = withDefaults(
  defineProps<{
    slides: TourSlide[];
    labels: TourLabels;
    sizes?: string;
    /** Milliseconds each screen stays before the next one. */
    interval?: number;
    /** Caption colours for a dark hero. */
    onDark?: boolean;
    /** Skip the inner painted stage when the hero already has a landscape. */
    plain?: boolean;
  }>(),
  { sizes: "100vw", interval: 6000, onDark: false, plain: false },
);

const active = ref(0);
const paused = ref(true); // Keep the opening example in view until the visitor starts the tour.
const holding = ref(false); // hover or keyboard focus inside the window
const inView = ref(false);
const reducedMotion = ref(true); // until mounted: no progress line in the static HTML
const root = ref<HTMLElement | null>(null);

const playing = computed(() => !paused.value && !holding.value && inView.value);

function go(index: number) {
  const count = props.slides.length;
  active.value = (index + count) % count;
}

const showLabel = (slide: TourSlide) => props.labels.show.replace("{label}", slide.label);

let observer: IntersectionObserver | undefined;
let motionQuery: MediaQueryList | undefined;
const onMotion = (e: MediaQueryListEvent) => (reducedMotion.value = e.matches);

onMounted(() => {
  motionQuery = matchMedia("(prefers-reduced-motion: reduce)");
  reducedMotion.value = motionQuery.matches;
  motionQuery.addEventListener("change", onMotion);
  observer = new IntersectionObserver(([entry]) => (inView.value = entry?.isIntersecting ?? false), { threshold: 0.35 });
  if (root.value) observer.observe(root.value);
});

onBeforeUnmount(() => {
  observer?.disconnect();
  motionQuery?.removeEventListener("change", onMotion);
});
</script>

<template>
  <section ref="root" :aria-label="props.labels.tour" aria-roledescription="carousel" class="w-full">
    <div
      class="relative isolate rounded-xl p-2 md:p-5"
      @mouseenter="holding = true"
      @mouseleave="holding = false"
      @focusin="holding = true"
      @focusout="holding = false"
    >
      <!-- Clip the painting to the rounded stage; keep overflow visible so edge arrows can hang out. -->
      <div v-if="!props.plain" class="pointer-events-none absolute inset-0 -z-10 overflow-hidden rounded-xl" aria-hidden="true">
        <slot name="backdrop" />
        <div class="absolute inset-0 bg-night/20" />
      </div>
      <!-- The window keeps the first screen's proportions; every screen fills it from the top-left. -->
      <div
        class="relative isolate transform-gpu overflow-hidden rounded-lg shadow-raised ring-1 ring-ink/10"
        :style="{ aspectRatio: `${props.slides[0]?.shot.width} / ${props.slides[0]?.shot.height}` }"
      >
        <figure
          v-for="(slide, index) in props.slides"
          :key="slide.shot.id"
          class="absolute inset-0 m-0 transition-opacity duration-slow ease-gentle"
          :class="index === active ? 'opacity-100' : 'pointer-events-none opacity-0'"
          :aria-hidden="index !== active"
          :inert="index !== active"
          aria-roledescription="slide"
          :aria-label="slide.label"
        >
          <AppShot
            class="size-full"
            :shot="slide.shot"
            :alt="slide.alt"
            :sizes="props.sizes"
            :eager="index === 0"
            :play="slide.play && index === active && !paused && !reducedMotion"
          />
        </figure>
      </div>

      <UButton
        color="neutral"
        variant="outline"
        size="xl"
        icon="i-hugeicons-arrow-left-01"
        :aria-label="props.labels.previous"
        class="press absolute top-1/2 left-0 hidden -translate-x-1/2 -translate-y-1/2 rounded-full bg-surface-raised shadow-soft md:inline-flex"
        @click="go(active - 1)"
      />
      <UButton
        color="neutral"
        variant="outline"
        size="xl"
        icon="i-hugeicons-arrow-right-01"
        :aria-label="props.labels.next"
        class="press absolute top-1/2 right-0 hidden translate-x-1/2 -translate-y-1/2 rounded-full bg-surface-raised shadow-soft md:inline-flex"
        @click="go(active + 1)"
      />
      <UButton
        v-if="!reducedMotion"
        color="neutral"
        variant="outline"
        size="lg"
        :icon="paused ? 'i-hugeicons-play' : 'i-hugeicons-pause'"
        :label="paused ? props.labels.play : props.labels.pause"
        class="press absolute right-4 bottom-4 rounded-full bg-surface-raised shadow-soft"
        @click="paused = !paused; holding = false"
      />
    </div>

    <p class="mx-auto mt-6 max-w-measure text-center text-body" :class="props.onDark ? 'text-on-night-muted' : 'text-muted'" aria-live="polite">
      <span class="font-medium" :class="props.onDark ? 'text-on-night' : 'text-ink'">{{ props.slides[active]?.label }}</span>
      {{ " " }}{{ props.slides[active]?.caption }}
    </p>

    <ul class="m-0 mt-6 flex list-none gap-4 overflow-x-auto px-1 py-3 max-lg:mask-x-from-85% max-lg:px-6 md:justify-center">
      <li v-for="(slide, index) in props.slides" :key="slide.shot.id" class="shrink-0">
        <button
          type="button"
          class="tour-thumb"
          :aria-label="showLabel(slide)"
          :aria-current="index === active ? 'true' : undefined"
          @click="go(index)"
        >
          <picture>
            <source media="(prefers-color-scheme: dark)" :srcset="slide.shot.dark.srcSet" sizes="10rem" />
            <img
              :src="slide.shot.light.src"
              :srcset="slide.shot.light.srcSet"
              sizes="10rem"
              :width="slide.shot.width"
              :height="slide.shot.height"
              alt=""
              loading="lazy"
              decoding="async"
              class="block h-full w-full object-cover object-top-left"
            />
          </picture>
          <span
            v-if="index === active && !reducedMotion"
            :key="`progress-${active}`"
            class="tour-progress"
            :style="{ animationDuration: `${props.interval}ms`, animationPlayState: playing ? 'running' : 'paused' }"
            aria-hidden="true"
            @animationend="go(active + 1)"
          />
        </button>
      </li>
    </ul>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import UButton from "@nuxt/ui/components/Button.vue";
import type { AppShotData } from "../../lib/appShotTypes";
import AppShot from "./AppShot.vue";

// The painted stage stays still as visitors switch between product screens.
export type TourSlide = { shot: AppShotData; alt: string; label: string; caption: string; play?: boolean };
export type TourLabels = { tour: string; pause: string; play: string; previous: string; next: string; show: string };

const props = withDefaults(
  defineProps<{
    slides: TourSlide[];
    labels: TourLabels;
    sizes?: string;
    /** Milliseconds each screen stays before the next one. */
    interval?: number;
    backdrop: string;
  }>(),
  { sizes: "100vw", interval: 6000 },
);

const active = ref(0);
const paused = ref(true); // Keep the opening example in view until the visitor starts the tour.
const holding = ref(false); // hover or keyboard focus inside the window
const inView = ref(false);
const reducedMotion = ref(true); // until mounted: no progress line in the static HTML
const root = ref<HTMLElement | null>(null);

const playing = computed(() => !paused.value && !holding.value && inView.value && !reducedMotion.value);
const strip = ref<HTMLElement | null>(null);
watch(active, () => {
  const row = strip.value;
  const item = row?.querySelector<HTMLElement>('[aria-current="true"]');
  if (!row || !item || row.scrollWidth <= row.clientWidth) return;
  row.scrollLeft = item.offsetLeft - (row.clientWidth - item.offsetWidth) / 2;
}, { flush: "post" });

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
      class="relative isolate overflow-hidden rounded-xl px-4 pt-8 pb-4 ring-1 ring-ink/10 md:px-[12%] md:pt-[7%] md:pb-6"
    >
      <img :src="props.backdrop" alt="" class="pointer-events-none absolute inset-0 -z-20 size-full object-cover" />
      <div class="pointer-events-none absolute inset-0 -z-10 bg-surface/35" />
      <!-- The window keeps the first screen's proportions; every screen fills it from the top-left. -->
      <div
        class="relative isolate transform-gpu overflow-hidden rounded-lg shadow-raised ring-1 ring-ink/10"
        @mouseenter="holding = true"
        @mouseleave="holding = false"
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

      <div class="mx-auto mt-5 flex w-fit max-w-full items-center gap-1 rounded-full bg-surface/90 p-1 shadow-soft backdrop-blur-md md:mt-9">
        <div ref="strip" class="relative flex min-w-0 overflow-x-auto rounded-full">
          <UButton
            v-for="(slide, index) in props.slides"
            :key="slide.shot.id"
            color="neutral"
            :variant="index === active ? 'solid' : 'ghost'"
            :aria-label="showLabel(slide)"
            :aria-current="index === active ? 'true' : undefined"
            class="press relative shrink-0 overflow-hidden rounded-full px-3 py-2 text-small"
            @click="go(index)"
          >
            {{ slide.label }}
            <span
              v-if="index === active && !reducedMotion"
              class="tour-progress"
              :style="{ animationDuration: `${props.interval}ms`, animationPlayState: playing ? 'running' : 'paused' }"
              aria-hidden="true"
              @animationend="go(active + 1)"
            />
          </UButton>
        </div>
        <UButton
          v-if="!reducedMotion"
          color="neutral"
          variant="ghost"
          :icon="paused ? 'i-hugeicons-play' : 'i-hugeicons-pause'"
          :aria-label="paused ? props.labels.play : props.labels.pause"
          class="press shrink-0 rounded-full"
          @click="paused = !paused; holding = false"
        />
      </div>
    </div>

    <p class="sr-only" aria-live="polite">{{ props.slides[active]?.caption }}</p>
  </section>
</template>

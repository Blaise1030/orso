<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import UButton from "@nuxt/ui/components/Button.vue";
import UCard from "@nuxt/ui/components/Card.vue";
import type { AppShotData } from "../../lib/appShotTypes";
import AppShot from "./AppShot.vue";

export type TourSlide = { shot: AppShotData; icon: string; alt: string; label: string; caption: string; play?: boolean };
export type TourLabels = { tour: string; pause: string; play: string; previous: string; next: string; show: string };

const props = withDefaults(
  defineProps<{
    slides: TourSlide[];
    labels: TourLabels;
    sizes?: string;
    /** Milliseconds each screen stays before the next one. */
    interval?: number;
  }>(),
  { sizes: "100vw", interval: 6000 },
);

const active = ref(0);
const seen = ref(new Set([0])); // Only mount screens the visitor has opened, so hidden slides do not download yet.
const paused = ref(true); // Keep the opening example in view until the visitor starts the tour.
const holding = ref(false); // hover or keyboard focus inside the window
const inView = ref(false);
const reducedMotion = ref(true); // until mounted: no progress line in the static HTML
const root = ref<HTMLElement | null>(null);

const playing = computed(() => !paused.value && !holding.value && inView.value && !reducedMotion.value);
const strip = ref<HTMLElement | null>(null);
watch(active, (index) => {
  if (!seen.value.has(index)) seen.value = new Set(seen.value).add(index);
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
    <UCard
      class="w-full divide-y-0 overflow-hidden rounded-md bg-surface/60 shadow-soft ring-line/60 backdrop-blur-xl sm:rounded-xl"
      :ui="{ header: 'flex items-center gap-1 px-1 py-0.5 sm:px-2 sm:py-1 md:gap-2', body: 'p-1 pt-0 sm:p-2 sm:pt-0' }"
    >
      <!-- The window keeps the first screen's proportions; every screen fits its width from the top,
           so a wider screen isn't zoomed in and cropped at the right. -->
      <div
        class="relative isolate transform-gpu overflow-hidden rounded-sm border border-line sm:rounded-md"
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
            v-if="seen.has(index)"
            class="w-full border-0 lg:rounded-none"
            :shot="slide.shot"
            :alt="slide.alt"
            :sizes="props.sizes"
            :eager="index === 0"
            :play="slide.play && index === active && !paused && !reducedMotion"
          />
        </figure>
        <span
          v-if="!reducedMotion"
          :key="active"
          class="tour-progress pointer-events-none z-10"
          :style="{ animationDuration: `${props.interval}ms`, animationPlayState: playing ? 'running' : 'paused' }"
          aria-hidden="true"
          @animationend="go(active + 1)"
        />
      </div>

      <template #header>
        <div ref="strip" class="relative flex min-w-0 gap-0.5 overflow-x-auto rounded-sm sm:rounded-md">
          <UButton
            v-for="(slide, index) in props.slides"
            :key="slide.shot.id"
            :leading-icon="slide.icon"
            :ui="{ leadingIcon: 'size-3.5 max-md:hidden' }"
            color="neutral"
            size="sm"
            :variant="index === active ? 'soft' : 'ghost'"
            :aria-label="showLabel(slide)"
            :aria-current="index === active ? 'true' : undefined"
            class="press relative shrink-0 overflow-hidden rounded-sm px-1 py-1.5 text-label ring-1 ring-inset sm:rounded-md md:px-2 md:py-1"
            :class="index === active ? 'ring-line-strong' : 'ring-line-strong/0'"
            @click="go(index)"
          >
            {{ slide.label }}
          </UButton>
        </div>
        <UButton
          v-if="!reducedMotion"
          color="neutral"
          variant="soft"
          size="sm"
          :icon="paused ? 'i-hugeicons-play' : 'i-hugeicons-pause'"
          :aria-label="paused ? props.labels.play : props.labels.pause"
          class="press ml-auto size-7 shrink-0 justify-center rounded-sm p-1 sm:rounded-md"
          @click="paused = !paused; holding = false"
        />
      </template>
    </UCard>

    <p class="sr-only" aria-live="polite">{{ props.slides[active]?.caption }}</p>
  </section>
</template>

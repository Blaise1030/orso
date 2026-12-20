<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch, watchEffect } from "vue";
import UButton from "@nuxt/ui/components/Button.vue";
import UIcon from "@nuxt/ui/components/Icon.vue";
import UModal from "@nuxt/ui/components/Modal.vue";
import UProgress from "@nuxt/ui/components/Progress.vue";
import type { AppShotData } from "../../lib/appShotTypes";
import AppShot from "./AppShot.vue";

export type WalkStep = {
  key: string;
  title: string;
  body: string;
  shot: AppShotData;
  alt: string;
  play?: boolean;
};
export type TourScreen = WalkStep & { label: string };
export type TourLabels = {
  tour: string;
  close: string;
  pause: string;
  play: string;
  previous: string;
  next: string;
  zoomIn: string;
  zoomOut: string;
};

const props = defineProps<{
  steps: WalkStep[];
  screens: TourScreen[];
  labels: TourLabels;
  watchLabel: string;
  enlargeLabel: string;
  painting: string;
}>();

const active = ref(0);
const stepIcons: Record<string, string> = {
  start: "i-hugeicons-task-add-01",
  edit: "i-hugeicons-edit-02",
  review: "i-hugeicons-file-search",
  publish: "i-hugeicons-rocket-01",
};
const open = ref(false);
const tourIndex = ref(0);
const playing = ref(false);
const zoomed = ref(false);
const reduced = ref(true);
const current = computed(() => props.steps[active.value]!);
const tourShot = computed(() => props.screens[tourIndex.value]!);

let timer: number | undefined;
let motionQuery: MediaQueryList | undefined;

const animateStep = ref(false);
const walkthrough = ref<HTMLElement | null>(null);
const inView = ref(false);
const pageVisible = ref(false);
const paused = ref(false);
let observer: IntersectionObserver | undefined;

function syncVisibility() {
  pageVisible.value = !document.hidden;
  reduced.value = motionQuery?.matches ?? true;
}

watchEffect((onCleanup) => {
  if (!inView.value || !pageVisible.value || paused.value || reduced.value || open.value) return;
  const interval = window.setInterval(() => {
    animateStep.value = true;
    active.value = (active.value + 1) % props.steps.length;
  }, 7200);
  onCleanup(() => window.clearInterval(interval));
});

function select(index: number, event: MouseEvent) {
  paused.value = true;
  animateStep.value = event.detail > 0 && !reduced.value;
  active.value = (index + props.steps.length) % props.steps.length;
}

function showTour(index: number, autoplay = false) {
  tourIndex.value = (index + props.screens.length) % props.screens.length;
  zoomed.value = false;
  open.value = true;
  playing.value = autoplay && !reduced.value;
}

function closeTour() {
  open.value = false;
  playing.value = false;
}

function stepTour(delta: number) {
  tourIndex.value = (tourIndex.value + delta + props.screens.length) % props.screens.length;
}

function tick() {
  window.clearTimeout(timer);
  if (!playing.value || !open.value) return;
  timer = window.setTimeout(() => {
    if (tourIndex.value >= props.screens.length - 1) {
      playing.value = false;
      return;
    }
    tourIndex.value += 1;
  }, 7200);
}

watch([playing, tourIndex, open], tick);

function onKey(event: KeyboardEvent) {
  if (!open.value) return;
  if (event.key === "ArrowLeft") stepTour(-1);
  if (event.key === "ArrowRight") stepTour(1);
}

onMounted(() => {
  motionQuery = matchMedia("(prefers-reduced-motion: reduce)");
  syncVisibility();
  motionQuery.addEventListener("change", syncVisibility);
  document.addEventListener("visibilitychange", syncVisibility);
  observer = new IntersectionObserver(([entry]) => {
    inView.value = (entry?.intersectionRatio ?? 0) >= 0.5;
  }, { threshold: 0.5 });
  if (walkthrough.value) observer.observe(walkthrough.value);
  window.addEventListener("keydown", onKey);
});

onBeforeUnmount(() => {
  observer?.disconnect();
  motionQuery?.removeEventListener("change", syncVisibility);
  document.removeEventListener("visibilitychange", syncVisibility);
  window.clearTimeout(timer);
  window.removeEventListener("keydown", onKey);
});
</script>

<template>
  <div>
    <div class="flex flex-col gap-4 md:flex-row md:items-end md:justify-between">
      <h2 id="taskstory-title" class="text-title tracking-display text-ink">
        <slot name="title" />
      </h2>
      <div class="flex items-center gap-2">
        <UButton
          v-if="!reduced"
          color="neutral"
          variant="outline"
          size="lg"
          :icon="paused ? 'i-hugeicons-play' : 'i-hugeicons-pause'"
          :aria-label="paused ? props.labels.play : props.labels.pause"
          class="press"
          @click="paused = !paused"
        />
        <UButton
          color="neutral"
          variant="outline"
          size="lg"
          icon="i-hugeicons-play"
          :label="props.watchLabel"
          class="press"
          @click="showTour(0, true)"
        />
      </div>
    </div>

    <div ref="walkthrough" class="mt-10 grid items-start gap-10 lg:grid-cols-[minmax(0,1fr)_minmax(0,20rem)] lg:gap-8" @focusin="paused = true">
      <ol class="m-0 list-none p-0">
        <li v-for="(step, index) in props.steps" :key="step.key" class="border-t border-line last:border-b">
          <h3>
            <button
              type="button"
              class="flex w-full items-center gap-3 py-5 text-left text-heading font-medium"
              :class="[index === active ? 'text-ink' : 'text-muted hover:text-ink', animateStep && 'transition-colors duration-quick ease-gentle']"
              :aria-expanded="index === active"
              :aria-controls="`walk-step-${step.key}`"
              @click="select(index, $event)"
            >
              <UIcon v-if="stepIcons[step.key]" :name="stepIcons[step.key]!" class="size-5 shrink-0" aria-hidden="true" />
              <span class="flex-1">{{ step.title }}</span>
              <UIcon
                name="i-hugeicons-arrow-right-01"
                class="size-5 shrink-0"
                :class="{ 'rotate-90': index === active, 'transition-transform duration-quick ease-gentle': animateStep }"
                aria-hidden="true"
              />
            </button>
          </h3>
          <div
            :id="`walk-step-${step.key}`"
            class="grid"
            :class="[
              index === active ? 'grid-rows-[1fr] opacity-100' : 'grid-rows-[0fr] opacity-0',
              animateStep && 'transition-[grid-template-rows,opacity] duration-quick ease-gentle',
            ]"
            :inert="index !== active"
          >
            <div class="overflow-hidden">
              <p class="pb-5 text-body text-muted">{{ step.body }}</p>
            </div>
          </div>
        </li>
      </ol>

      <button
        type="button"
        class="walk-preview relative isolate block w-full cursor-zoom-in overflow-hidden rounded-xl lg:order-first"
        :aria-label="props.enlargeLabel.replace('{title}', current.title)"
        @click="showTour(active + 1)"
      >
        <img :src="props.painting" alt="" class="absolute inset-0 size-full object-cover" width="1440" height="960" loading="lazy" decoding="async" fetchpriority="low" />
        <div class="absolute inset-0 bg-night/25" aria-hidden="true" />
        <div class="relative p-4 md:p-8">
          <AppShot
            :shot="current.shot"
            :alt="current.alt"
            sizes="(min-width: 64rem) 40rem, 100vw"
            :play="Boolean(current.play) && !reduced"
            class="aspect-16/10! w-full overflow-hidden rounded-lg shadow-raised"
          />
          <span class="walk-zoom absolute right-6 bottom-6 grid size-9 place-items-center rounded-full bg-surface text-ink shadow-soft ring-1 ring-line md:right-12 md:bottom-12" aria-hidden="true">
            <UIcon name="i-hugeicons-search-add" class="size-5" />
          </span>
        </div>
      </button>
    </div>

    <UModal
      v-model:open="open"
      fullscreen
      :close="false"
      :title="tourShot.title"
      :description="tourShot.body"
      :ui="{
        overlay: 'z-50 bg-surface/70 backdrop-blur-xl',
        content: 'z-50 bg-transparent text-ink',
        header: 'sr-only',
        body: 'flex min-h-0 flex-1 flex-col p-4 sm:p-6',
      }"
    >
      <template #body>
        <div class="flex items-center justify-end gap-2">
          <UButton
            color="neutral"
            variant="outline"
            icon="i-hugeicons-search-add"
            :aria-label="zoomed ? props.labels.zoomOut : props.labels.zoomIn"
            @click="zoomed = !zoomed; playing = false"
          />
          <UButton
            color="neutral"
            variant="outline"
            icon="i-hugeicons-cancel-01"
            :aria-label="props.labels.close"
            @click="closeTour"
          />
        </div>
        <div
          class="mt-4 min-h-0 flex-1 overflow-auto max-md:flex max-md:flex-col"
          :class="zoomed ? 'cursor-zoom-out' : 'cursor-zoom-in'"
          @click="zoomed = !zoomed; playing = false"
        >
          <AppShot
            :shot="tourShot.shot"
            :alt="tourShot.alt"
            sizes="90vw"
            eager
            :play="Boolean(tourShot.play) && playing && !reduced"
            class="mx-auto overflow-hidden rounded-lg max-md:my-auto max-md:shrink-0"
            :class="zoomed ? 'w-[min(90rem,150%)]' : 'max-h-[70vh] w-full max-w-full md:w-auto'"
          />
        </div>
        <div class="mx-auto mt-6 max-w-measure text-center">
          <p class="text-heading font-medium text-ink">{{ tourShot.title }}</p>
          <p class="mt-2 text-small text-muted">{{ tourShot.body }}</p>
        </div>
        <div class="mt-6 flex items-center justify-center gap-2">
          <UButton color="neutral" variant="outline" icon="i-hugeicons-arrow-left-01" :aria-label="props.labels.previous" @click="stepTour(-1); playing = false" />
          <UButton
            color="neutral"
            variant="outline"
            :icon="playing ? 'i-hugeicons-pause' : 'i-hugeicons-play'"
            :aria-label="playing ? props.labels.pause : props.labels.play"
            @click="playing = !playing"
          />
          <UButton color="neutral" variant="outline" icon="i-hugeicons-arrow-right-01" :aria-label="props.labels.next" @click="stepTour(1); playing = false" />
        </div>
        <div class="relative mx-auto mt-4 flex min-h-7 w-full max-w-md items-center">
          <UProgress
            :model-value="tourIndex + 1"
            :max="props.screens.length"
            :aria-label="props.labels.tour"
            color="neutral"
            size="sm"
            class="w-full"
          />
          <div class="absolute inset-0 flex">
            <button
              v-for="(screen, index) in props.screens"
              :key="screen.key"
              type="button"
              class="flex-1 cursor-pointer rounded-sm focus-visible:ring-2 focus-visible:ring-ink"
              :aria-label="screen.label"
              :aria-current="index === tourIndex ? 'true' : undefined"
              @click="tourIndex = index; playing = false"
            />
          </div>
        </div>
      </template>
    </UModal>
  </div>
</template>

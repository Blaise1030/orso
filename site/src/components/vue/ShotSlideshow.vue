<script setup lang="ts">
import UCarousel from "@nuxt/ui/components/Carousel.vue";
import type { AppShotData } from "../../lib/appShotTypes";
import AppShot from "./AppShot.vue";

/**
 * A short sequence of real app captures, one step of a flow per slide, with a caption under each.
 * It never advances on its own: the visitor moves with the arrows, dots, swipe or keyboard.
 */
export type ShotSlide = { shot: AppShotData; alt: string; caption: string };

const props = withDefaults(
  defineProps<{
    slides: ShotSlide[];
    /** Accessible name for the whole slideshow, e.g. the step it illustrates. */
    label: string;
    sizes?: string;
  }>(),
  { sizes: "100vw" },
);
</script>

<template>
  <UCarousel
    v-slot="{ item }"
    :items="props.slides"
    arrows
    dots
    :aria-label="props.label"
    prev-icon="i-hugeicons-arrow-left-01"
    next-icon="i-hugeicons-arrow-right-01"
    :prev="{ size: 'sm', color: 'neutral', variant: 'outline' }"
    :next="{ size: 'sm', color: 'neutral', variant: 'outline' }"
    class="w-full"
    :ui="{
      container: 'ms-0',
      item: 'ps-0',
      controls: 'mt-3 flex items-center justify-between gap-3',
      arrows: 'order-last flex gap-2',
      prev: 'static translate-none',
      next: 'static translate-none',
      dots: 'static flex gap-2',
      dot: 'size-2 bg-line data-[state=active]:bg-ink',
    }"
  >
    <figure class="m-0">
      <AppShot :shot="item.shot" :alt="item.alt" :sizes="props.sizes" />
      <figcaption class="mt-3 text-small text-muted">{{ item.caption }}</figcaption>
    </figure>
  </UCarousel>
</template>

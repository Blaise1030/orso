<script setup lang="ts">
import type { AppShotData } from "../../lib/appShotTypes";

/**
 * A real Orso app capture in the site's current colour scheme. The light/dark pair switches on
 * prefers-color-scheme, the same signal the design tokens follow. The frame clips its contents, and the
 * image and clip also take its corner radius, so video never shows past the corners (WebKit can ignore
 * a parent's overflow clip for video).
 */
const props = withDefaults(
  defineProps<{
    shot: AppShotData;
    alt: string;
    /** `sizes` for the srcset; defaults to the full viewport width. */
    sizes?: string;
    eager?: boolean;
    /** Play the recorded clip (when the shot has one); reduced motion keeps the still. */
    play?: boolean;
  }>(),
  { sizes: "100vw", eager: false, play: false },
);
</script>

<template>
  <div
    class="relative isolate transform-gpu overflow-hidden rounded-none border border-line bg-surface lg:rounded-md"
    :style="{ aspectRatio: `${props.shot.width} / ${props.shot.height}` }"
  >
    <picture class="block size-full overflow-hidden rounded-[inherit]">
      <source media="(prefers-color-scheme: dark)" :srcset="props.shot.dark.srcSet" :sizes="props.sizes" />
      <img
        :src="props.shot.light.src"
        :srcset="props.shot.light.srcSet"
        :sizes="props.sizes"
        :width="props.shot.width"
        :height="props.shot.height"
        :alt="props.alt"
        :loading="props.eager ? 'eager' : 'lazy'"
        :fetchpriority="props.eager ? 'high' : 'auto'"
        decoding="async"
        class="block size-full rounded-[inherit] object-cover object-top-left"
      />
    </picture>
    <template v-if="props.play && props.shot.video">
      <video
        v-for="scheme in (['light', 'dark'] as const)"
        :key="scheme"
        :src="props.shot.video[scheme]"
        :poster="props.shot[scheme].src"
        class="absolute inset-0 size-full rounded-[inherit] object-cover object-top-left motion-reduce:hidden!"
        :class="scheme === 'light' ? 'scheme-light' : 'scheme-dark'"
        autoplay
        muted
        loop
        playsinline
        preload="metadata"
        aria-hidden="true"
      />
    </template>
  </div>
</template>

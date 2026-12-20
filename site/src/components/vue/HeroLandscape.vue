<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from "vue";

/**
 * Full-bleed Alps behind the hero. The painting slowly approaches and two mist banks drift
 * across the valley. Motion runs only while the landscape is on screen, pauses with the
 * control, and stays still under prefers-reduced-motion.
 */
const props = defineProps<{
  src: string;
  srcset?: string;
  width: number;
  height: number;
  pauseLabel: string;
  playLabel: string;
}>();

const root = ref<HTMLElement | null>(null);
const mistA = ref<HTMLCanvasElement | null>(null);
const mistB = ref<HTMLCanvasElement | null>(null);
const paused = ref(false);
const reduced = ref(true);
const inView = ref(false);
const ready = ref(false);

let observer: IntersectionObserver | undefined;
let motionQuery: MediaQueryList | undefined;

const drifting = () => !reduced.value && inView.value && !paused.value && !document.hidden;

function tokenChannels(name: string): [number, number, number] {
  const raw = getComputedStyle(document.documentElement).getPropertyValue(name).trim();
  const hex = raw.startsWith("#") ? raw.slice(1) : "";
  if (hex.length >= 6) {
    return [parseInt(hex.slice(0, 2), 16), parseInt(hex.slice(2, 4), 16), parseInt(hex.slice(4, 6), 16)];
  }
  return [232, 236, 240];
}

function makeMist(canvas: HTMLCanvasElement) {
  const context = canvas.getContext("2d");
  if (!context) return;
  const width = canvas.width / 2;
  const height = canvas.height;
  let seed = height;
  const sample = () => {
    seed = (Math.imul(seed, 1664525) + 1013904223) >>> 0;
    return seed / 4294967296 - 0.5;
  };
  const field = new Float32Array(width * height);
  let intensity = 1;
  const smooth = (x: number) => x * x * (3 - 2 * x);
  for (let cells = 7; cells <= 224; cells *= 2) {
    const grid = Float32Array.from({ length: cells * (cells + 1) }, sample);
    for (let y = 0; y < height; y++) {
      const gy = (y / height) * cells;
      const row = Math.floor(gy) * cells;
      const dy = smooth(gy % 1);
      for (let x = 0; x < width; x++) {
        const gx = (x / width) * cells;
        const a = row + Math.floor(gx);
        const b = row + ((Math.floor(gx) + 1) % cells);
        const dx = smooth(gx % 1);
        const top = grid[a]! * (1 - dx) + grid[b]! * dx;
        const bottom = grid[a + cells]! * (1 - dx) + grid[b + cells]! * dx;
        field[y * width + x] += intensity * (top * (1 - dy) + bottom * dy);
      }
    }
    intensity *= 0.6;
  }
  const [r, g, b] = tokenChannels("--color-glow");
  const texture = context.createImageData(width, height);
  for (let i = 0; i < field.length; i++) {
    const falloff = Math.sin((Math.PI * Math.floor(i / width)) / height);
    texture.data[i * 4] = r;
    texture.data[i * 4 + 1] = g;
    texture.data[i * 4 + 2] = b;
    texture.data[i * 4 + 3] = Math.max(0, field[i]! + 0.16) * 245 * falloff * falloff;
  }
  context.putImageData(texture, 0, 0);
  context.putImageData(texture, width, 0);
}

function sync() {
  const landscape = root.value;
  if (!landscape) return;
  if (!reduced.value && inView.value && !ready.value && mistA.value && mistB.value) {
    ready.value = true;
    const draw = () => {
      if (mistA.value && mistB.value) {
        makeMist(mistA.value);
        makeMist(mistB.value);
      }
    };
    if ("requestIdleCallback" in window) requestIdleCallback(draw, { timeout: 1200 });
    else window.setTimeout(draw, 1);
  }
  landscape.toggleAttribute("data-drift", drifting());
}

function onMotion(event: MediaQueryListEvent) {
  reduced.value = event.matches;
  sync();
}

onMounted(() => {
  motionQuery = matchMedia("(prefers-reduced-motion: reduce)");
  reduced.value = motionQuery.matches;
  motionQuery.addEventListener("change", onMotion);
  observer = new IntersectionObserver(([entry]) => {
    inView.value = entry?.isIntersecting ?? false;
    sync();
  });
  if (root.value) observer.observe(root.value);
  document.addEventListener("visibilitychange", sync);
  sync();
});

onBeforeUnmount(() => {
  observer?.disconnect();
  motionQuery?.removeEventListener("change", onMotion);
  document.removeEventListener("visibilitychange", sync);
});
</script>

<template>
  <div class="hero-landscape-stage bg-night">
    <div ref="root" class="hero-landscape pointer-events-none absolute inset-0 overflow-hidden" aria-hidden="true">
      <!-- The blurred copy is the largest paint on a phone, so it loads first and at high priority. -->
      <img
        :src="props.src"
        :srcset="props.srcset"
        sizes="100vw"
        :width="props.width"
        :height="props.height"
        alt=""
        class="hero-peaks-soft absolute inset-0 size-full object-cover object-center"
        decoding="sync"
        fetchpriority="high"
        loading="eager"
      />
      <div class="hero-peaks-frame absolute inset-0">
        <img
          :src="props.src"
          :srcset="props.srcset"
          sizes="100vw"
          :width="props.width"
          :height="props.height"
          alt=""
          class="hero-peaks absolute inset-0 size-full object-cover object-center"
          decoding="async"
          fetchpriority="high"
          loading="eager"
        />
      </div>
      <div class="hero-mist absolute inset-0">
        <canvas ref="mistA" width="1600" height="180" class="hero-mist-bank" />
        <canvas ref="mistB" width="1440" height="140" class="hero-mist-bank hero-mist-bank-near" />
      </div>
      <div class="hero-scrim absolute inset-0" />
    </div>
    <button
      v-if="!reduced"
      type="button"
      class="hero-motion pointer-events-auto absolute top-20 right-4 z-10 grid size-8 place-items-center rounded-full border border-on-night/20 bg-night/40 text-on-night md:top-1/3 md:right-8"
      :aria-label="paused ? props.playLabel : props.pauseLabel"
      :aria-pressed="paused"
      @click="paused = !paused; sync()"
    >
      <span v-if="!paused" class="hero-motion-pause" aria-hidden="true" />
      <span v-else class="hero-motion-play" aria-hidden="true" />
    </button>
  </div>
</template>

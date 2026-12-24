<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import UButton from "@nuxt/ui/components/Button.vue";
import { readPref, writePref } from "@orso/utils";
import { useDaemon } from "@/core/daemon";
import { tourPref } from "./tour";

/**
 * A short first-run tour: each step points at a control (the first of its `anchors`
 * on screen) with a card under it, or over it near the bottom of the window. It never blocks the page, shows once per viewer unless asked for again (`start`),
 * and steps whose controls aren't on screen are skipped. "Seen" is kept by the daemon (the
 * desktop UI's localStorage doesn't survive relaunch), with localStorage as the fast copy.
 */
export interface CoachStep { anchors: string[]; title: string; body: string }

const props = defineProps<{ steps: CoachStep[]; tourId: string }>();
const emit = defineEmits<{ open: [open: boolean] }>();
const daemon = useDaemon();
const storageKey = tourPref(props.tourId);

/** Shown only once the daemon has confirmed this tour wasn't seen on another launch. */
const open = ref(false);
const index = ref(0);
const rect = ref<DOMRect | null>(null);

function anchorFor(i: number): HTMLElement | null {
  for (const sel of props.steps[i]?.anchors ?? []) {
    const el = document.querySelector<HTMLElement>(sel);
    if (el && el.getBoundingClientRect().width > 0) return el;
  }
  return null;
}

/** The next step at or after `from` whose control is on screen; -1 when there is none. */
function findStep(from: number, dir: 1 | -1 = 1): number {
  for (let i = from; i >= 0 && i < props.steps.length; i += dir) if (anchorFor(i)) return i;
  return -1;
}

function measure() {
  const el = open.value ? anchorFor(index.value) : null;
  rect.value = el ? el.getBoundingClientRect() : null;
}

function finish() {
  open.value = false;
  writePref(storageKey, "done");
  void daemon.api.markTourSeen(props.tourId).catch(() => { /* kept locally at least */ });
}

function go(dir: 1 | -1) {
  const next = findStep(index.value + dir, dir);
  if (next < 0) { if (dir === 1) finish(); return; }
  index.value = next;
  measure();
}

const visibleSteps = computed(() => props.steps.map((_, i) => i).filter(i => anchorFor(i) !== null || i === index.value));
const position = computed(() => visibleSteps.value.indexOf(index.value));
const step = computed(() => props.steps[index.value]);

const CARD_W = 288;
/** Room a card needs under its control. */
const CARD_H = 200;
const card = computed(() => {
  const r = rect.value;
  if (!r) return null;
  const left = Math.min(Math.max(8, r.left + r.width / 2 - CARD_W / 2), window.innerWidth - CARD_W - 8);
  const above = r.bottom + CARD_H > window.innerHeight;
  return { left, above, y: above ? window.innerHeight - r.top + 10 : r.bottom + 10, arrow: Math.min(Math.max(16, r.left + r.width / 2 - left), CARD_W - 16) };
});

function onKey(e: KeyboardEvent) {
  if (!open.value) return;
  if (e.key === "Escape") finish();
}

let timer: ReturnType<typeof setTimeout> | undefined;
/** Begin at the first step, once the top bar has settled (the task picker loads after the page). */
function start() {
  clearTimeout(timer);
  timer = setTimeout(() => {
    const first = findStep(0);
    if (first < 0) return;
    index.value = first;
    open.value = true;
    void nextTick(measure);
  }, 600);
}
onMounted(async () => {
  window.addEventListener("resize", measure);
  window.addEventListener("keydown", onKey);
  // A control that slides in is measured again where it lands.
  window.addEventListener("transitionend", measure);
  if (readPref(storageKey) === "done") return;
  try {
    if ((await daemon.api.toursSeen()).includes(props.tourId)) { writePref(storageKey, "done"); return; }
  } catch { /* no daemon answer: show it; finishing records it locally */ }
  start();
});
onBeforeUnmount(() => {
  clearTimeout(timer);
  window.removeEventListener("resize", measure);
  window.removeEventListener("keydown", onKey);
  window.removeEventListener("transitionend", measure);
});
watch(index, () => void nextTick(measure));
watch(open, (value) => emit("open", value));

defineExpose({ start, finish });
</script>

<template>
  <Teleport to="body">
    <template v-if="open && rect && card && step">
      <!-- Highlight around the control the step is about; clicks still reach it. -->
      <div
        class="ring-primary pointer-events-none fixed z-[90] rounded-lg ring-2 ring-offset-2 ring-offset-transparent transition-[left,top,width,height] duration-200 ease-in-out"
        :style="{ left: `${rect.left - 3}px`, top: `${rect.top - 3}px`, width: `${rect.width + 6}px`, height: `${rect.height + 6}px` }"
        aria-hidden="true"
      />
      <div
        role="dialog"
        aria-modal="false"
        :aria-label="step.title"
        class="bg-default ring-default fixed z-[91] grid gap-2 rounded-lg p-3 shadow-lg ring transition-[left,top] duration-200 ease-in-out"
        :style="{ left: `${card.left}px`, [card.above ? 'bottom' : 'top']: `${card.y}px`, width: `${CARD_W}px` }"
        data-testid="coach-mark"
        :data-step="index"
      >
        <span
          class="bg-default ring-default absolute size-3 rotate-45 ring-1"
          :class="card.above ? '-bottom-1.5 [clip-path:polygon(100%_0,100%_100%,0_100%)]' : '-top-1.5 [clip-path:polygon(0_0,100%_0,0_100%)]'"
          :style="{ left: `${card.arrow - 6}px` }"
          aria-hidden="true"
        />
        <p class="text-muted text-xs">{{ position + 1 }} of {{ visibleSteps.length }}</p>
        <p class="text-highlighted text-sm font-semibold">{{ step.title }}</p>
        <p class="text-default text-sm text-pretty">{{ step.body }}</p>
        <div class="mt-1 flex items-center gap-2">
          <UButton color="neutral" variant="ghost" size="xs" label="Skip tour" data-testid="coach-skip" @click="finish" />
          <div class="ml-auto flex gap-1.5">
            <UButton v-if="position > 0" color="neutral" variant="outline" size="xs" label="Back" data-testid="coach-back" @click="go(-1)" />
            <UButton size="xs" :label="position === visibleSteps.length - 1 ? 'Got it' : 'Next'" data-testid="coach-next" @click="go(1)" />
          </div>
        </div>
      </div>
    </template>
  </Teleport>
</template>

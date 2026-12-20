<script setup lang="ts" generic="M extends string | number">
import { onBeforeUnmount, onMounted, ref, type Component } from "vue";
import UButton from "@nuxt/ui/components/Button.vue";
import USeparator from "@nuxt/ui/components/Separator.vue";
import MaybeTooltip from "./MaybeTooltip.vue";
import SegmentedControl, { type Segment } from "./SegmentedControl.vue";

/**
 * The project rail: a mode switch (Reviews | My work), what you are working on (`start` slot), the
 * edit tabs (the selected one shows its name), and a `footer` slot for the task's actions. Display
 * only: the app feeds it routes, counts and shortcuts; the site feeds it fixed demo data.
 */
export interface RailTab<To = unknown> {
  id: string;
  label: string;
  icon: string;
  to?: To;
  /** Tooltip text, with the shortcut keys beside it. The consumer provides the tooltip provider. */
  tooltip?: string;
  kbds?: string[];
}

const props = defineProps<{
  modes: Segment<M>[];
  mode: M;
  /** Reviewing hides the task picker and the edit tabs: they belong to your own work. */
  reviewing?: boolean;
  tabs: RailTab[];
  activeTab?: string;
  link?: Component;
  labels: { rail: string; mode: string; tabs: string };
}>();
const emit = defineEmits<{ "update:mode": [value: M] }>();

/**
 * How far the footer's actions fold to fit beside the rest: 0 full, 1 icons only, 2 one menu
 * (`FOLDS`). Measured, not a breakpoint: the room needed depends on the task's name and which tabs
 * are on. It folds one step at a time while it overflows, and unfolds a step only once the width
 * that step had (remembered from when it showed) fits, so it never flickers at an edge.
 */
const FOLDS = 2;
const nav = ref<HTMLElement | null>(null);
const start = ref<HTMLElement | null>(null);
const footer = ref<HTMLElement | null>(null);
const fold = ref(0);
const widths: number[] = [];
function fit() {
  if (!nav.value || !start.value || !footer.value) return;
  widths[fold.value] = footer.value.scrollWidth;
  // 8px: the footer's own start padding and the gap between the groups.
  const room = nav.value.clientWidth - start.value.scrollWidth - 8;
  if (widths[fold.value] > room && fold.value < FOLDS) fold.value++;
  else if (fold.value > 0 && widths[fold.value - 1] !== undefined && widths[fold.value - 1] <= room) fold.value--;
}
let observer: ResizeObserver | null = null;
onMounted(() => {
  if (typeof ResizeObserver === "undefined") return;
  observer = new ResizeObserver(fit);
  for (const el of [nav.value, start.value, footer.value]) if (el) observer.observe(el);
});
onBeforeUnmount(() => observer?.disconnect());

/** The selected tab shows its label; the others are icon-only. */
const tabUi = (active: boolean) => ({
  base: ["h-6 justify-center rounded-md transition-none", active ? "gap-1.5 px-2 py-0" : "size-6 gap-0 p-0"].join(" "),
  leadingIcon: "size-3.5",
});
/** Tabs sit on a segmented track like the mode switch; the selected one is raised. */
const current = "bg-white text-highlighted font-medium shadow-sm hover:bg-white dark:bg-accented dark:hover:bg-accented";
const idle = "text-muted hover:text-highlighted hover:bg-transparent";
/** Each end of the rail is a floating card on the canvas. */
const card = "bg-island/90 backdrop-blur-xl border border-default rounded-full shadow-pill flex items-center p-1";
</script>

<template>
  <!-- A container: the rail and its slots drop labels to icons as it narrows (`@max-*/rail`); when
       even that doesn't fit, the footer wraps onto a second row instead of drawing over the tabs. -->
  <nav ref="nav" class="@container/rail flex w-full min-w-0 shrink-0 flex-wrap items-center justify-between gap-x-0.5 gap-y-1.5" :aria-label="labels.rail" data-testid="project-rail">
    <div ref="start" :class="[card, 'min-w-0 gap-0.5']" data-pill>
      <SegmentedControl
        :items="modes"
        :model-value="mode"
        :label="labels.mode"
        :link="link"
        collapse-inactive
        class="gap-0.5"
        data-testid="mode-switch"
        @update:model-value="emit('update:mode', $event as M)"
      />

      <template v-if="!reviewing">
        <USeparator orientation="vertical" class="mx-1 h-4" decorative />
        <div class="flex min-w-0 items-center gap-1.5" data-testid="project-rail-start">
          <slot name="start" />
        </div>
        <USeparator orientation="vertical" class="mx-1 h-4" decorative data-testid="project-rail-home-divider" />

        <div
          class="bg-elevated border-default inline-flex shrink-0 items-center gap-0.5 rounded-full border p-0.5"
          role="group"
          :aria-label="labels.tabs"
          data-testid="rail-tabs"
        >
          <div v-for="tab in tabs" :key="tab.id" class="flex shrink-0" :data-testid="`rail-tab-item-${tab.id}`">
            <MaybeTooltip :text="tab.tooltip" :kbds="tab.kbds" :disabled="activeTab === tab.id">
              <UButton
                :to="tab.to as never"
                color="neutral"
                variant="ghost"
                active-color="primary"
                active-variant="soft"
                :icon="tab.icon"
                :active="activeTab === tab.id"
                :class="activeTab === tab.id ? current : idle"
                :aria-label="tab.label"
                :aria-current="activeTab === tab.id ? 'page' : undefined"
                :data-testid="`workspace-tab-${tab.id}`"
                :ui="tabUi(activeTab === tab.id)"
              >
                <span
                  v-if="activeTab === tab.id"
                  aria-hidden="true"
                  class="text-xs whitespace-nowrap @max-3xl/rail:hidden"
                  data-testid="rail-tab-label"
                  :data-tab="tab.id"
                >{{ tab.label }}</span>
              </UButton>
            </MaybeTooltip>
          </div>
        </div>
      </template>
    </div>

    <div ref="footer" :class="[card, 'ml-auto shrink-0 gap-1.5']" data-pill data-testid="project-rail-footer">
      <slot name="footer" :reviewing="reviewing" :fold="fold" />
    </div>
  </nav>
</template>

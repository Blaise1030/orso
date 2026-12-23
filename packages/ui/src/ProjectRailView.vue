<script setup lang="ts" generic="M extends string | number">
import { computed, type Component } from "vue";
import UButton from "@nuxt/ui/components/Button.vue";
import UDropdownMenu from "@nuxt/ui/components/DropdownMenu.vue";
import USeparator from "@nuxt/ui/components/Separator.vue";
import SegmentedControl, { type Segment } from "./SegmentedControl.vue";

/**
 * The project rail: a mode switch (Reviews | My work), the
 * edit tabs (one menu, named after the open tab), a `tools` slot for the open page's own bar, and a `footer` slot. Display
 * only: the app feeds it routes, counts and shortcuts; the site feeds it fixed demo data.
 */
export interface RailTab<To = unknown> {
  id: string;
  label: string;
  icon: string;
  to?: To;
  /** The shortcut keys shown beside the name. */
  kbds?: string[];
}

const props = defineProps<{
  modes: Segment<M>[];
  mode: M;
  /** Reviewing hides the edit tabs: they belong to your own work. */
  reviewing?: boolean;
  tabs: RailTab[];
  activeTab?: string;
  link?: Component;
  labels: { rail: string; mode: string; tabs: string };
}>();
const emit = defineEmits<{ "update:mode": [value: M] }>();

const openTab = computed(() => props.tabs.find((tab) => tab.id === props.activeTab));
const tabItems = computed(() =>
  props.tabs.map((tab) => ({
    label: tab.label,
    icon: tab.icon,
    kbds: tab.kbds,
    to: tab.to as never,
    active: tab.id === props.activeTab,
    "aria-current": tab.id === props.activeTab ? ("page" as const) : undefined,
    "data-testid": `workspace-tab-${tab.id}`,
  })),
);
/** Straight on the page; a page whose content slides under the bar brings its own backdrop (the app's `bar-fade`). */
const bar = "flex items-center px-1 py-0.5";
</script>

<template>
  <!-- A container: the rail and its slots drop labels to icons as it narrows (`@max-*/rail`); when
       even that doesn't fit, the footer wraps onto a second row instead of drawing over the tabs. -->
  <nav class="@container/rail flex w-full min-w-0 shrink-0 flex-wrap items-center justify-between gap-x-0.5 gap-y-1.5" :aria-label="labels.rail" data-testid="project-rail">
    <!-- Both ends take an equal share, so the tools between them sit in the middle while there's room. -->
    <div :class="[bar, 'min-w-max flex-1 gap-0.5']" data-pill>
      <SegmentedControl
        :items="modes"
        :model-value="mode"
        :label="labels.mode"
        :link="link"
        icon-only
        bare
        class="gap-0.5"
        data-testid="mode-switch"
        @update:model-value="emit('update:mode', $event as M)"
      />

      <template v-if="!reviewing">
        <USeparator orientation="vertical" class="mx-1 h-4" decorative />

        <!-- Non-modal: a modal menu locks <body> and restyles the page behind it. -->
        <UDropdownMenu :items="tabItems" :modal="false" :content="{ align: 'start' }" :ui="{ content: 'min-w-48' }">
          <UButton
            color="neutral"
            variant="ghost"
            size="xs"
            class="shrink-0"
            :icon="openTab?.icon"
            :label="openTab?.label ?? labels.tabs"
            trailing-icon="i-hugeicons-arrow-down-01"
            :ui="{ trailingIcon: 'size-3.5 opacity-60' }"
            :aria-label="openTab ? `${labels.tabs}: ${openTab.label}` : labels.tabs"
            data-testid="rail-tabs"
          />
        </UDropdownMenu>
      </template>
    </div>

    <!-- The open page's own tools: they take the room between, or a second row when there is too little. -->
    <slot name="tools" />

    <div :class="[bar, 'min-w-max flex-1 justify-end gap-1.5']" data-pill data-testid="project-rail-footer">
      <slot name="footer" :reviewing="reviewing" />
    </div>
  </nav>
</template>

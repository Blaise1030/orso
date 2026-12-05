<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { useRoute } from "vue-router";
import { TooltipProvider } from "reka-ui";
import UButton from "@nuxt/ui/components/Button.vue";
import USeparator from "@nuxt/ui/components/Separator.vue";
import UTooltip from "@nuxt/ui/components/Tooltip.vue";
import { cn } from "@/lib/utils";
import SegmentedControl, { type Segment } from "@/components/ui/SegmentedControl.vue";
import { HIDDEN_TABS, loadTabOrder, saveTabOrder, tabOrderChanged } from "@/lib/tabOrder";
import { useInbox } from "@/modules/review";
import { projectPath, projectTabFromRoute, type ProjectTab } from "@/router";
const props = defineProps<{ projectId: string }>();

const route = useRoute();
// The Review badge counts changes waiting on you; the shared inbox query keeps it fresh.
const review = useInbox(() => props.projectId);
const active = computed(() => projectTabFromRoute(route.name));
/**
 * Reviews is its own place, not one of the editing tabs: reviewing other people's tasks has
 * nothing to do with the task you are working on, so the task picker and edit tabs step aside.
 */
const reviewing = computed(() => active.value === "review");
/** Where My work returns to: the last editing tab, else the first in the viewer's order. */
const lastBuildTab = ref<ProjectTab | null>(null);
watch(active, tab => { if (tab !== "review") lastBuildTab.value = tab; }, { immediate: true });

/** `icon` is an Iconify Lucide name. */
const defaultTabs: { id: ProjectTab; label: string; icon: string }[] = [
  { id: "preview", label: "Preview", icon: "i-hugeicons-computer-video" },
  { id: "content", label: "Content", icon: "i-hugeicons-file-01" },
  { id: "design", label: "Design", icon: "i-hugeicons-paint-board" },
  { id: "code", label: "Code", icon: "i-hugeicons-source-code" },
  { id: "history", label: "History", icon: "i-hugeicons-clock-04" },
  { id: "review", label: "Review", icon: "i-hugeicons-task-done-01" },
  { id: "plugins", label: "Plugins", icon: "i-hugeicons-puzzle" },
  { id: "settings", label: "Settings", icon: "i-hugeicons-settings-01" },
];

// Tabs can be dragged (or moved with Alt+Left/Right) into the viewer's own order; see
// lib/tabOrder.ts, which also makes opening a project land on the first tab.
const order = ref<ProjectTab[]>(loadTabOrder());
// The daemon's saved order arrived after this rail was drawn (a fresh desktop launch).
watch(tabOrderChanged, () => {
  if (dragging.value === null) order.value = loadTabOrder();
});
const byId = new Map(defaultTabs.map((t) => [t.id, t]));
const tabs = computed(() =>
  order.value.filter((id) => !HIDDEN_TABS.has(id)).map((id) => byId.get(id)!),
);
const buildTab = computed(() => lastBuildTab.value ?? tabs.value[0]?.id ?? "preview");
const modes = computed<Segment<"review" | "build">[]>(() => [
  {
    value: "review",
    label: "Reviews",
    icon: "i-hugeicons-task-done-01",
    to: projectPath(props.projectId, "review"),
    badge: review.waitingCount,
    ariaLabel: review.waitingCount > 0 ? `Reviews, ${review.waitingCount} waiting for you` : undefined,
    testid: "place-review",
  },
  { value: "build", label: "My work", icon: "i-hugeicons-wrench-01", to: projectPath(props.projectId, buildTab.value), testid: "place-build" },
]);

function move(id: ProjectTab, to: number) {
  const ids = tabs.value.map((t) => t.id);
  const from = ids.indexOf(id);
  if (from < 0 || to < 0 || to >= ids.length || from === to) return;
  ids.splice(to, 0, ...ids.splice(from, 1));
  order.value = ids;
}

/** The tab being dragged, and the order to restore if the drag is cancelled. */
const dragging = ref<ProjectTab | null>(null);
let before: ProjectTab[] = [];
const DRAG_TYPE = "application/x-orso-rail-tab";

function onDragStart(event: DragEvent, id: ProjectTab) {
  dragging.value = id;
  before = order.value;
  event.dataTransfer?.setData(DRAG_TYPE, id);
  if (event.dataTransfer) event.dataTransfer.effectAllowed = "move";
}

/** Reorder live as the dragged tab passes over another, so the drop spot is always visible. */
function onDragOver(event: DragEvent, index: number) {
  if (!dragging.value) return;
  event.preventDefault();
  if (event.dataTransfer) event.dataTransfer.dropEffect = "move";
  move(dragging.value, index);
}

function onDragEnd(event: DragEvent) {
  if (event.dataTransfer?.dropEffect === "none") order.value = before;
  else saveTabOrder(order.value);
  dragging.value = null;
}

function onKeyMove(event: KeyboardEvent, id: ProjectTab, delta: number) {
  if (!event.altKey) return;
  event.preventDefault();
  const index = tabs.value.findIndex((t) => t.id === id);
  move(id, index + delta);
  saveTabOrder(order.value);
  // The tab moved in the DOM; keep focus on it.
  requestAnimationFrame(() =>
    (document.querySelector(`[data-testid="workspace-tab-${id}"]`) as HTMLElement | null)?.focus(),
  );
}


/** The selected tab grows to show its label; the width animates so neighbouring tabs slide over. */
function tabUi(isActive: boolean) {
  return {
    base: cn(
      "h-7 justify-center rounded-md transition-all duration-200 ease-out motion-reduce:transition-none",
      isActive ? "gap-1.5 px-2 py-0" : "size-7 gap-0 p-0",
    ),
    leadingIcon: "size-4.5",
  };
}
/** Selected tab: a primary tint with primary text. */
const current = "bg-primary/15 text-primary font-medium hover:bg-primary/20";
const tooltipContent = { side: "bottom" } as const;
</script>

<template>
  <TooltipProvider :delay-duration="300">
    <nav
      class="flex w-full min-w-0 shrink-0 items-center justify-between gap-0.5"
      aria-label="Project"
      data-testid="project-rail"
    >
      <div class="flex min-w-0 items-center gap-0.5">
      <!-- Two modes: Reviews (other people's tasks) and My work (your task and the edit tabs). -->
      <SegmentedControl :items="modes" :model-value="reviewing ? 'review' : 'build'" label="Mode" class="gap-1 p-1" data-testid="mode-switch" />

      <template v-if="!reviewing">
      <USeparator orientation="vertical" class="mx-1 h-4" decorative />
      <!-- What you are working on: the task (change) picker. -->
      <div class="flex min-w-0 items-center gap-1.5" data-testid="project-rail-start">
        <slot name="start" />
      </div>

      <USeparator
        orientation="vertical"
        class="mx-1 h-4"
        decorative
        data-testid="project-rail-home-divider"
      />

      <div
        v-for="(tab, index) in tabs"
        :key="tab.id"
        draggable="true"
        :class="cn('shrink-0 cursor-grab active:cursor-grabbing', dragging === tab.id && 'opacity-40')"
        :data-testid="`rail-tab-item-${tab.id}`"
        @dragstart="onDragStart($event, tab.id)"
        @dragover="onDragOver($event, index)"
        @drop.prevent
        @dragend="onDragEnd"
      >
      <UTooltip :text="tab.label" :content="tooltipContent" :disabled="dragging !== null || active === tab.id">
        <UButton
          :to="projectPath(props.projectId, tab.id)"
          color="neutral"
          variant="ghost"
          active-color="primary"
          active-variant="soft"
          :icon="tab.icon"
          :active="active === tab.id"
          :class="cn(active === tab.id && current)"
          :aria-label="tab.label"
          :aria-current="active === tab.id ? 'page' : undefined"
          :data-testid="`workspace-tab-${tab.id}`"
          :ui="tabUi(active === tab.id)"
          aria-keyshortcuts="Alt+ArrowLeft Alt+ArrowRight"
          draggable="false"
          @keydown.left="onKeyMove($event, tab.id, -1)"
          @keydown.right="onKeyMove($event, tab.id, 1)"
          @keydown.up="onKeyMove($event, tab.id, -1)"
          @keydown.down="onKeyMove($event, tab.id, 1)"
        >
          <span
            aria-hidden="true"
            class="overflow-hidden text-sm whitespace-nowrap transition-all duration-200 ease-out motion-reduce:transition-none"
            :class="active === tab.id ? 'max-w-24 opacity-100' : 'max-w-0 opacity-0'"
            data-testid="rail-tab-label"
            :data-tab="tab.id"
          >{{ tab.label }}</span>
        </UButton>
      </UTooltip>
      </div>
      </template>
      </div>

      <div class="ml-1 flex shrink-0 items-center gap-1.5" data-testid="project-rail-footer">
        <slot name="footer" :reviewing="reviewing" />
      </div>
    </nav>
  </TooltipProvider>
</template>

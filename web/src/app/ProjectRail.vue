<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { RouterLink, useRoute, useRouter, type RouteLocationRaw } from "vue-router";
import { TooltipProvider } from "reka-ui";
import { ProjectRailView, type RailTab } from "@orso/ui";
import type { Segment } from "@/components/ui/SegmentedControl.vue";
import { bindingHint, bindingKbds, GO_TABS, type ActionId } from "@/lib/keybindings";
import { useActionHandler } from "@/lib/keybindingDispatch";
import { isTabHidden, loadTabOrder, tabOrderChanged } from "@/lib/tabOrder";
import { useInbox } from "@/modules/review";
import { projectPath, projectTabFromRoute, type ProjectTab } from "@/router";
const props = defineProps<{ projectId: string }>();

const route = useRoute();
const router = useRouter();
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

// Tabs follow the viewer's saved order (lib/tabOrder.ts), which also makes opening a project land
// on the first tab. The order can no longer be changed from the rail.
const order = ref<ProjectTab[]>(loadTabOrder());
// The daemon's saved order arrived after this rail was drawn (a fresh desktop launch).
watch(tabOrderChanged, () => {
  order.value = loadTabOrder();
});
const byId = new Map(defaultTabs.map((t) => [t.id, t]));
const tabs = computed(() =>
  order.value.filter((id) => !isTabHidden(id)).map((id) => byId.get(id)!),
);
const buildTab = computed(() => lastBuildTab.value ?? tabs.value[0]?.id ?? "preview");
/** The key that opens a tab, for its tooltip: tabs without a "Go to" action have none. */
const tabKbds = (tab: ProjectTab) => (GO_TABS.some((t) => t === tab) ? bindingKbds(`go:${tab}` as ActionId) : []);
/** "Reviews (⇧⌘R)": the name, then the key when the switch has one. The key goes to the other mode, so the segment you are on shows no key. */
const withHint = (label: string, id: ActionId, isCurrent: boolean) => {
  const hint = isCurrent ? "" : bindingHint(id);
  return hint ? `${label} (${hint})` : label;
};
const modes = computed<Segment<"review" | "build">[]>(() => [
  {
    value: "review",
    label: "Reviews",
    icon: "i-hugeicons-task-done-01",
    to: projectPath(props.projectId, "review"),
    badge: review.waitingCount,
    ariaLabel: review.waitingCount > 0 ? `Reviews, ${review.waitingCount} waiting for you` : undefined,
    title: withHint("Reviews", "reviewMode", reviewing.value),
    testid: "place-review",
  },
  {
    value: "build",
    label: "My work",
    icon: "i-hugeicons-wrench-01",
    to: projectPath(props.projectId, buildTab.value),
    title: withHint("My work", "reviewMode", !reviewing.value),
    testid: "place-build",
  },
]);

// The keyboard does what the rail's controls do: Mod+1 … Mod+6 open a tab (My work only), and
// Mod+Shift+R flips between My work and Reviews. A "Go to" key stays with its tab, wherever the rail puts it.
for (const tab of GO_TABS) {
  useActionHandler(`go:${tab}`, () => {
    // A tab behind an experimental feature that is off can't be opened from the keyboard either.
    if (isTabHidden(tab)) return;
    if (!reviewing.value) void router.push(projectPath(props.projectId, tab));
  });
}
useActionHandler("reviewMode", () => {
  void router.push(projectPath(props.projectId, reviewing.value ? buildTab.value : "review"));
});

/** The rail's tabs with their route and, when the tab has a "Go to" key, a tooltip showing it. */
const railTabs = computed<RailTab<RouteLocationRaw>[]>(() =>
  tabs.value.map((tab) => ({
    ...tab,
    to: projectPath(props.projectId, tab.id),
    tooltip: tab.label,
    kbds: tabKbds(tab.id),
  })),
);
</script>

<template>
  <TooltipProvider :delay-duration="300">
    <ProjectRailView
      :modes="modes"
      :mode="reviewing ? 'review' : 'build'"
      :reviewing="reviewing"
      :tabs="railTabs"
      :active-tab="active"
      :link="RouterLink"
      :labels="{ rail: 'Project', mode: 'Mode', tabs: 'Edit tabs' }"
    >
      <!-- What you are working on: the task (change) picker. -->
      <template #start><slot name="start" /></template>
      <template #footer="{ reviewing: isReviewing, fold }"><slot name="footer" :reviewing="isReviewing" :fold="fold" /></template>
    </ProjectRailView>
  </TooltipProvider>
</template>

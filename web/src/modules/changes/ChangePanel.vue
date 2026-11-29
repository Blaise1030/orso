<script setup lang="ts">
import { computed, ref, watch } from "vue";
import type { PopoverProps } from "@nuxt/ui";
import UButton from "@nuxt/ui/components/Button.vue";
import UPopover from "@nuxt/ui/components/Popover.vue";
import type { PrStatus } from "@/core/types";
import { cn } from "@/lib/utils";
import { useProjectsStore } from "@/modules/projects/store";
import ChangesBranchPicker from "./ChangesBranchPicker.vue";
import GetLatestButton from "./GetLatestButton.vue";
import SharePreviewButton from "./SharePreviewButton.vue";
import { useChangesStore } from "./store";

const props = defineProps<{ projectId: string; railEnd?: boolean }>();

const store = useChangesStore();
const projects = useProjectsStore();
const open = ref(false);

const repo = computed(() => projects.projects.find((p) => p.id === props.projectId)?.repo ?? null);
const label = computed(() => store.active?.title ?? "main");
const heading = computed(() => (store.active ? "This change" : "Live site"));
const triggerIcon = computed(() =>
  store.prUrl || store.status ? "i-hugeicons-git-pull-request" : "i-hugeicons-git-branch",
);

/** A dot on the rail button, in the same colours as the change's review status. */
function dotClass(s: PrStatus): string {
  if (s.state === "merged") return "bg-success";
  if (s.state === "closed") return "bg-muted";
  if (s.checks === "failing") return "bg-error";
  if (s.checks === "pending") return "bg-warning";
  if (s.checks === "passing") return "bg-success";
  if (s.state === "approved") return "bg-success";
  if (s.state === "changes_requested") return "bg-warning";
  if (s.state === "draft") return "bg-muted";
  return "bg-info";
}
const dot = computed(() => (store.status ? dotClass(store.status) : null));

watch(open, (isOpen) => {
  if (!isOpen) return;
  void store.load(props.projectId).catch(() => undefined);
});

const popoverContent = computed(
  (): PopoverProps["content"] => ({
    side: "bottom",
    align: props.railEnd ? "end" : "start",
    sideOffset: 8,
  }),
);

const ui = { base: "size-7 justify-center rounded-md", leadingIcon: "size-4" };
</script>

<template>
  <UPopover v-model:open="open" :content="popoverContent" :ui="{ content: 'w-80 p-0' }">
    <UButton
      color="neutral"
      variant="outline"
      square
      :icon="triggerIcon"
      :active="open"
      active-color="primary"
      active-variant="soft"
      :ui="{ ...ui, base: cn(ui.base, 'relative') }"
      :class="railEnd ? undefined : 'mr-1 shadow-xs'"
      :variant="railEnd ? 'ghost' : 'outline'"
      :title="label === 'main' ? 'Live site' : label"
      :aria-label="label === 'main' ? 'Live site' : `Change: ${label}`"
      :aria-expanded="open"
      data-testid="change-panel-trigger"
    >
      <span class="sr-only" data-testid="active-change">{{ label }}</span>
      <span
        v-if="dot"
        class="ring-background absolute -top-0.5 -right-0.5 size-2.5 rounded-full ring-2"
        :class="dot"
        data-testid="change-panel-status"
      />
    </UButton>
    <template #content>
      <div class="flex max-h-[min(32rem,70vh)] flex-col overflow-y-auto" data-testid="change-panel">
        <div class="flex flex-col gap-2 border-b border-default p-3">
          <p class="text-muted text-xs font-medium">{{ heading }}</p>
          <ChangesBranchPicker :project-id="projectId" embedded button-class="min-w-0 max-w-none flex-1">
            <template #aside>
              <GetLatestButton :project-id="projectId" />
            </template>
          </ChangesBranchPicker>
        </div>
        <div class="p-3">
          <SharePreviewButton :project-id="projectId" :repo="repo" />
        </div>
      </div>
    </template>
  </UPopover>
</template>

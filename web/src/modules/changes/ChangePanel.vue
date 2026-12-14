<script setup lang="ts">
import { computed, ref, watch } from "vue";
import type { PopoverProps } from "@nuxt/ui";
import UButton from "@nuxt/ui/components/Button.vue";
import UPopover from "@nuxt/ui/components/Popover.vue";
import type { PrStatus } from "@/core/types";
import { useProjectsStore } from "@/modules/projects";
import ChangesBranchPicker from "./ChangesBranchPicker.vue";
import GetLatestButton from "./GetLatestButton.vue";
import SharePreviewButton from "./SharePreviewButton.vue";
import { useChangesStore } from "./store";

const props = defineProps<{ projectId: string; railEnd?: boolean }>();

const store = useChangesStore();
const projects = useProjectsStore();
const open = ref(false);
/** Branch list fills the panel; back returns to change status / share. */
const picking = ref(false);

const repo = computed(() => projects.projects.find((p) => p.id === props.projectId)?.repo ?? null);
const label = computed(() => store.active?.title ?? store.defaultBranch);
const heading = computed(() => (store.active ? "You are currently working on" : "Live site"));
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
  if (!isOpen) {
    picking.value = false;
    return;
  }
  void store.load(props.projectId).catch(() => undefined);
});

const popoverContent = computed(
  (): PopoverProps["content"] => ({
    side: "bottom",
    align: props.railEnd ? "end" : "start",
    sideOffset: 4,
  }),
);

const ui = { base: "size-7 justify-center rounded-md", leadingIcon: "size-4" };
</script>

<template>
  <!-- On the live site there is no change to manage, so the header shows the controls directly. -->
  <div v-if="!store.active" class="flex items-center gap-1.5" data-testid="change-panel-live">
    <ChangesBranchPicker :project-id="projectId" :split="true" />
    <SharePreviewButton :project-id="projectId" :repo="repo" />
  </div>
  <UPopover v-else v-model:open="open" :content="popoverContent" :ui="{ content: 'w-80 p-0' }">
    <UButton
      color="neutral"
      :icon="triggerIcon"
      :active="open"
      active-color="primary"
      active-variant="soft"
      :ui="{
        base: 'relative h-7 items-center justify-center gap-1.5 rounded-md px-2 transition-all duration-200 ease-out motion-reduce:transition-none',
        leadingIcon: 'size-4',
      }"
      :class="railEnd ? undefined : 'mr-1 shadow-xs'"
      :variant="railEnd ? 'ghost' : 'outline'"
      :title="label === store.defaultBranch ? 'Live site' : label"
      :aria-label="label === store.defaultBranch ? 'Live site' : `Task: ${label}`"
      :aria-expanded="open"
      data-testid="change-panel-trigger"
    >
      <span class="max-w-40 truncate text-xs" data-testid="active-change">{{ label }}</span>
      <span
        v-if="dot"
        class="ring-background absolute -top-0.5 -right-0.5 size-2.5 rounded-full ring-2"
        :class="dot"
        data-testid="change-panel-status"
      />
    </UButton>
    <template #content>
      <div class="flex max-h-[min(32rem,70vh)] flex-col overflow-y-auto" data-testid="change-panel">
        <div
          class="flex flex-col"
          :class="picking ? 'gap-0' : 'gap-1.5 border-b border-default px-1.5 py-1.5'"
        >
          <div v-if="picking" class="flex items-center gap-1 px-1.5 pt-1.5">
            <UButton
              type="button"
              color="neutral"
              variant="ghost"
              square
              icon="i-hugeicons-arrow-left-01"
              :ui="ui"
              aria-label="Back"
              title="Back"
              data-testid="changes-back"
              @click="picking = false"
            />
            <p class="text-muted text-xs font-medium">Switch task</p>
          </div>
          <p v-else class="text-muted text-xs font-medium">{{ heading }}</p>
          <ChangesBranchPicker
            v-model:open="picking"
            :project-id="projectId"
            embedded
            :split="!store.active"
            button-class="min-w-0 max-w-none flex-1"
          >
            <template v-if="store.active && !picking" #aside>
              <GetLatestButton :project-id="projectId" />
            </template>
          </ChangesBranchPicker>
        </div>
        <div v-if="!picking" class="px-1.5 py-1.5">
          <SharePreviewButton :project-id="projectId" :repo="repo" />
        </div>
      </div>
    </template>
  </UPopover>
</template>

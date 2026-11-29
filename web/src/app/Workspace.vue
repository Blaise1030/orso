<script setup lang="ts">
import { computed } from "vue";
import { RouterView, useRoute } from "vue-router";
import type { Project } from "@/core/types";
import { projectTabFromRoute } from "@/router";
import PreviewPanel from "@/modules/preview/PreviewPanel.vue";
import ConflictView from "@/modules/changes/ConflictView.vue";
import { useChangesStore } from "@/modules/changes/store";
import { useChatPanelLayout } from "@/lib/chatPanelLayout";
import { insetShellClass } from "@/lib/insetShell";

const props = defineProps<{ project: Project }>();

const route = useRoute();
const tab = computed(() => projectTabFromRoute(route.name));
const changes = useChangesStore();
const panelLayout = useChatPanelLayout();
const lightInset = computed(() => tab.value === "history" || tab.value === "review");
/** No project menubar: every inset card is rounded on top. */
const insetShell = computed(() =>
  insetShellClass(panelLayout.floating.value, {
    flushTop: true,
    light: lightInset.value,
    extra: "min-h-0",
  }),
);
/** Side gutter frames the inset; floating chat reserves space below for the session bar. */
/** pb-9 matches the floating agent session bar (h-9). */
const rootPad = computed(() => (panelLayout.floating.value ? "px-2 pb-9" : "px-2"));
</script>

<template>
  <div
    class="bg-sidebar flex h-full min-h-0 flex-col"
    :class="rootPad"
    data-testid="workspace-root"
  >
    <div class="relative flex min-h-0 flex-1 flex-col">
      <!-- The preview stays mounted and laid out so switching tabs does not reload or re-measure it. -->
      <PreviewPanel
        class="absolute inset-0"
        :class="tab === 'preview' ? undefined : 'invisible'"
        :inert="tab !== 'preview'"
        :project-id="project.id"
        :devserver="project.devserver"
      />
      <div
        v-show="tab !== 'preview'"
        class="flex min-h-0 flex-1 flex-col"
        :class="insetShell"
        data-testid="workspace-surface"
      >
        <RouterView />
      </div>
      <ConflictView v-if="changes.selectedConflictId" :project-id="project.id" />
    </div>
  </div>
</template>
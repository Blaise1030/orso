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
const lightInset = computed(() => tab.value === "history" || tab.value === "review" || tab.value === "changes");
/** With a docked agent the inset runs flush to the panel edges; floating keeps the card gutter. */
const insetShell = computed(() =>
  insetShellClass(panelLayout.floating.value, {
    flushTop: panelLayout.floating.value,
    light: lightInset.value,
    extra: "min-h-0",
  }),
);
</script>

<template>
  <div
    class="bg-shell flex h-full min-h-0 flex-col"
    :class="panelLayout.floating.value ? 'px-2 pb-2' : 'px-0 pb-0'"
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
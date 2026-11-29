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

const props = defineProps<{ project: Project; floatingChat?: boolean }>();

/** Review and History hide the menubar; the inset card meets the shell top instead. */
const TABS_FLUSH_TOP = new Set(["review", "history"]);

const route = useRoute();
const tab = computed(() => projectTabFromRoute(route.name));
const changes = useChangesStore();
const panelLayout = useChatPanelLayout();
/** Leave room for the floating agent session bar only on pages where the chat is shown. */
const floatingChrome = computed(() => props.floatingChat === true);
const flushTop = computed(() => TABS_FLUSH_TOP.has(tab.value));
const insetShell = computed(() =>
  insetShellClass(panelLayout.floating.value, { flushTop: flushTop.value, extra: "min-h-0" }),
);
const rootPad = computed(() => (floatingChrome.value ? "px-2 pt-2 pb-11" : "px-2 pt-2 pb-2"));
</script>

<template>
  <div
    class="bg-muted flex h-full min-h-0 flex-col"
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

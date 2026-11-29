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

const route = useRoute();
const tab = computed(() => projectTabFromRoute(route.name));
const changes = useChangesStore();
const panelLayout = useChatPanelLayout();
/** Leave room for the floating agent session bar only on pages where the chat is shown. */
const floatingChrome = computed(() => props.floatingChat === true);
/** No project menubar: every inset card is rounded on top. */
const insetShell = computed(() =>
  insetShellClass(panelLayout.floating.value, { flushTop: true, extra: "min-h-0" }),
);
const rootPad = computed(() => (floatingChrome.value ? undefined : "px-2 pb-2"));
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
        <div class="flex min-h-0 min-w-0 flex-1 flex-col" :class="floatingChrome ? 'pb-11' : undefined">
          <RouterView />
        </div>
      </div>
      <ConflictView v-if="changes.selectedConflictId" :project-id="project.id" />
    </div>
  </div>
</template>

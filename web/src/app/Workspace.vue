<script setup lang="ts">
import { computed, KeepAlive } from "vue";
import { RouterView, useRoute } from "vue-router";
import type { Project } from "@/core/types";
import { projectTabFromRoute } from "@/router";
import { PreviewPanel } from "@/modules/preview";
import { ConflictView, useChangesStore } from "@/modules/changes";
import { insetShellClass } from "@/lib/insetShell";

const props = defineProps<{ project: Project }>();

/**
 * Route pages kept alive between tab switches, by component name. Rebuilding them is the slow
 * part of switching (CodeMirror, file trees, every diff), and each one keeps itself current
 * from daemon events while hidden. The lighter pages, and those holding drafts, rebuild fresh.
 */
const KEPT_PAGES = ["FilesPanel", "ChangesPage", "CheckpointsPanel"];

const route = useRoute();
const tab = computed(() => projectTabFromRoute(route.name));
const changes = useChangesStore();
const lightInset = computed(() => tab.value === "history" || tab.value === "review" || tab.value === "changes");
/** The inset runs flush to the window edges in both layouts; a floating agent sits over it. */
const insetShell = computed(() =>
  insetShellClass(false, { light: lightInset.value, extra: "min-h-0" }),
);
</script>

<template>
  <div
    class="bg-shell flex h-full min-h-0 flex-col px-0 pb-0"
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
        <!-- The heavy pages (editor, diffs, history) stay loaded so switching back is instant. -->
        <RouterView v-slot="{ Component }">
          <KeepAlive :include="KEPT_PAGES" :max="KEPT_PAGES.length">
            <component :is="Component" />
          </KeepAlive>
        </RouterView>
      </div>
      <ConflictView v-if="changes.selectedConflictId" :project-id="project.id" />
    </div>
  </div>
</template>
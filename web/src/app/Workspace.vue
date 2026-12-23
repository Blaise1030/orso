<script setup lang="ts">
import { computed, KeepAlive, watch } from "vue";
import { RouterView, useRoute, useRouter } from "vue-router";
import type { Project } from "@/core/types";
import { projectPath, projectTabFromRoute } from "@/router";
import { firstTab, isOptionalTab, isTabHidden } from "@/lib/tabOrder";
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
const router = useRouter();
const tab = computed(() => projectTabFromRoute(route.name));
const changes = useChangesStore();
// A tab can be hidden while it is open (Plugins or Code turned off in Settings, or the daemon's
// saved choice arriving at start-up): leave it for the first tab rather than show a hidden page.
watch(
  () => isOptionalTab(tab.value) && isTabHidden(tab.value),
  (hidden) => {
    if (hidden) void router.replace(projectPath(props.project.id, firstTab()));
  },
  { immediate: true },
);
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
        toolbar-to="#rail-tools"
        new-page-to="#rail-end"
      />
      <div
        v-show="tab !== 'preview'"
        class="pt-(--shell-top) pe-(--shell-chat) has-[[data-full-bleed]]:pt-0 has-[[data-full-bleed]]:pe-0 flex min-h-0 flex-1 flex-col"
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
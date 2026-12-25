<script setup lang="ts">
import { defineAsyncComponent, nextTick, ref, watch } from "vue";
import type { SplitterItem } from "@nuxt/ui";
import UButton from "@nuxt/ui/components/Button.vue";
import UEmpty from "@nuxt/ui/components/Empty.vue";
import UIcon from "@nuxt/ui/components/Icon.vue";
import USplitter from "@nuxt/ui/components/Splitter.vue";
import { useChangesStore } from "@/modules/changes/store";
import LazyMount from "./LazyMount.vue";
import type { FileDiff } from "@/modules/checkpoints";
import { useBranchChangesStore } from "./branchChanges";

// The tree and diff renderers come from the History page; they load with this page.
const ChangedFilesTree = defineAsyncComponent(() => import("@/modules/checkpoints").then((m) => m.loadChangedFilesTree()));
const DiffView = defineAsyncComponent(() => import("@/modules/checkpoints").then((m) => m.loadDiffView()));

/** What the open task changes against the live site: its files on the left, their diffs on the right. */
const props = defineProps<{ projectId: string }>();
const diff = useBranchChangesStore();
const tasks = useChangesStore();

const SPLIT: SplitterItem[] = [
  { id: "changes-tree", slot: "tree", defaultSize: 22, minSize: 12, maxSize: 45 },
  { id: "changes-diffs", slot: "diffs", defaultSize: 78, minSize: 40 },
];

watch([() => props.projectId, () => tasks.active?.branch], ([id]) => void diff.load(id), { immediate: true });

/** Rough rendered height of a diff (its header, hunk separators and lines), for its placeholder. */
const LINE_PX = 20;
const estimatedHeight = (file: FileDiff) =>
  40 + file.meta.hunks.length * 32 + file.meta.unifiedLineCount * LINE_PX;

const diffs = ref<HTMLElement | null>(null);
/** The diffs' scroll pane: what "near the screen" is measured against. */
const scroller = ref<HTMLElement | null>(null);
/** Picking a file in the tree scrolls its diff into view. */
async function reveal(path: string) {
  await nextTick();
  diffs.value?.querySelector<HTMLElement>(`[data-path="${CSS.escape(path)}"]`)?.scrollIntoView({ block: "start" });
}
</script>

<template>
  <div class="flex h-full min-h-0 flex-col" data-testid="changes-page">
    <header class="flex h-10 shrink-0 items-center gap-2 px-3 text-xs">
      <span class="text-highlighted font-medium" data-testid="changes-summary">
        {{ diff.files.length }} {{ diff.files.length === 1 ? "file" : "files" }} changed from the live site
      </span>
      <span class="text-success tabular-nums">+{{ diff.added }}</span>
      <span class="text-error tabular-nums">−{{ diff.removed }}</span>
      <UButton
        class="ms-auto"
        color="neutral"
        variant="ghost"
        size="xs"
        icon="i-hugeicons-refresh"
        :loading="diff.loading"
        aria-label="Refresh changes"
        data-testid="changes-refresh"
        @click="diff.load(projectId)"
      />
    </header>

    <p v-if="diff.error" class="text-error p-4 text-sm" role="alert">{{ diff.error }}</p>
    <p v-else-if="diff.loading && diff.files.length === 0" class="text-muted flex items-center gap-2 p-4 text-sm">
      <UIcon name="i-hugeicons-loading-03" class="size-4 animate-spin" /> Comparing with the live site…
    </p>
    <UEmpty
      v-else-if="diff.files.length === 0"
      icon="i-hugeicons-git-compare"
      title="No changes from the live site"
      :description="tasks.active ? 'Edits in this draft show up here.' : 'Make an edit and it shows up here.'"
      class="flex-1"
      data-testid="changes-empty"
    />
    <div v-else class="relative flex min-h-0 flex-1">
    <!-- Content fades in under the header instead of a hard border. -->
    <div class="from-[var(--shell-bg,var(--shell-base))] pointer-events-none absolute inset-x-0 top-0 z-10 h-6 bg-gradient-to-b to-transparent" aria-hidden="true" data-testid="changes-top-fade" />
    <USplitter
      :items="SPLIT"
      auto-save-id="changes-sidebar"
      class="min-h-0 flex-1"
      :ui="{ handle: 'flex items-center justify-center' }"
    >
      <template #resize-handle>
        <div
          class="bg-accented group-hover:bg-inverted/70 group-data-[resize-handle-state=drag]:bg-inverted h-8 w-1 rounded-full transition-colors"
          aria-hidden="true"
        />
      </template>
      <template #tree>
        <aside class="flex h-full w-full flex-col overflow-hidden px-1 pt-1" data-testid="changes-tree">
          <ChangedFilesTree fill :files="diff.files" @select="reveal" />
        </aside>
      </template>
      <template #diffs>
        <div ref="scroller" class="h-full min-h-0 w-full overflow-y-auto" data-testid="changes-diffs-scroll">
          <div ref="diffs" class="flex flex-col gap-3 p-3">
            <section v-for="file in diff.files" :key="file.path" :data-path="file.path" class="flex scroll-mt-3 flex-col gap-1.5" data-testid="changes-file">
              <template v-if="file.binary">
                <div class="text-default truncate font-mono text-xs">{{ file.path }}</div>
                <p class="text-muted text-xs">Binary file changed.</p>
              </template>
              <!-- Only diffs near the screen render: a big task has thousands of lines. -->
              <LazyMount v-else :root="scroller">
                <DiffView :diff="file.meta" />
                <template #placeholder>
                  <div
                    class="text-default truncate font-mono text-xs"
                    :style="{ minHeight: `${estimatedHeight(file)}px` }"
                    data-testid="changes-file-placeholder"
                  >
                    {{ file.path }}
                  </div>
                </template>
              </LazyMount>
            </section>
          </div>
        </div>
      </template>
    </USplitter>
    </div>
  </div>
</template>

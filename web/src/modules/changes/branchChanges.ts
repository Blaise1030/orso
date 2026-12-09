import { defineStore } from "pinia";
import { computed, onScopeDispose, ref } from "vue";
import { useDaemon } from "@/core/daemon";
import { errorMessage } from "@orso/utils";
import { parseUnifiedDiff, type FileDiff } from "@/modules/checkpoints";

/**
 * What the checked-out branch changes against the live site (`origin/main`, else `main`):
 * its commits plus uncommitted and new files, as per-file diffs for the Code tab's Changes view.
 */
export const useBranchChangesStore = defineStore("branchChanges", () => {
  const daemon = useDaemon();
  const projectId = ref<string | null>(null);
  const files = ref<FileDiff[]>([]);
  const base = ref<string | null>(null);
  const loading = ref(false);
  const error = ref<string | null>(null);
  let request = 0;

  const added = computed(() => files.value.reduce((n, f) => n + f.added, 0));
  const removed = computed(() => files.value.reduce((n, f) => n + f.removed, 0));

  async function load(id: string) {
    const mine = ++request;
    if (projectId.value !== id) { files.value = []; base.value = null; }
    projectId.value = id;
    loading.value = true;
    error.value = null;
    try {
      const res = await daemon.api.branchDiff(id);
      if (mine !== request) return;
      base.value = res.base;
      files.value = parseUnifiedDiff(res.diff).files;
    } catch (e) {
      if (mine === request) error.value = errorMessage(e);
    } finally {
      if (mine === request) loading.value = false;
    }
  }

  // Keep counts current while working: edits on disk (debounced) and checkpoints reload the diff.
  let timer: ReturnType<typeof setTimeout> | null = null;
  const refresh = (id?: string) => {
    if (!projectId.value || (id && id !== projectId.value)) return;
    if (timer) clearTimeout(timer);
    timer = setTimeout(() => { timer = null; if (projectId.value) void load(projectId.value); }, 600);
  };
  const offs = [
    daemon.on("fs.change", (e) => refresh(e.projectId)),
    daemon.on("checkpoint.created", (e) => refresh(e.projectId)),
    daemon.onReconnected(() => refresh()),
    // Dropped events may have included an edit; the page can stay alive (hidden) for a while.
    daemon.on("events.lagged", () => refresh()),
  ];
  onScopeDispose(() => { offs.forEach(off => off()); if (timer) clearTimeout(timer); });

  return { projectId, files, base, added, removed, loading, error, load };
});

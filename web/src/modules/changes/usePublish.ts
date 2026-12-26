import { computed, type MaybeRefOrGetter, toValue } from "vue";
import { toast } from "@/lib/toast";
import { errorMessage } from "@orso/utils";
import { GIT_WAITING } from "@/core/api";
import { ApiError } from "@/infrastructure";
import { useAssistantStore } from "@/modules/assistant";
import { useChangesStore } from "./store";
import { explainWorkflowRefusal } from "./workflowRefused";

/**
 * When the active task can be published, why not, and the publish action itself.
 * `onNeedsUpload` takes a `needs_upload` answer (the site was never uploaded to GitHub) instead of a toast.
 */
export function usePublish(
  projectId: MaybeRefOrGetter<string>,
  repo: MaybeRefOrGetter<string | null>,
  onNeedsUpload?: () => void,
) {
  const store = useChangesStore();
  const assistant = useAssistantStore();
  /** orso's own git is still downloading: publishing waits for it. */
  const waitingForGit = computed(() => !assistant.gitReady);

  /** Offered for projects opened from GitHub, until the active task is live. */
  const visible = computed(
    () => toValue(repo) !== null && store.active !== null && store.status?.state !== "merged",
  );

  /** GitHub's answer: conflicts, branch protection, or being behind `main` stop a merge. */
  const canMerge = computed(() => {
    if (waitingForGit.value) return false;
    // GitHub opens no pull request for a task without edits: nothing to publish yet.
    if (!store.prUrl && !store.hasEdits) return false;
    const status = store.status;
    // A protected main takes an approval first (F6.3).
    if (store.mainProtected && status?.state !== "approved") return false;
    if (!status) return true;
    if (status.state === "closed") return false;
    // A reviewer's send-back holds the task until it is updated, whatever GitHub says about merging.
    if (status.state === "changes_requested") return false;
    // Publish marks a draft ready itself; GitHub reports drafts as unmergeable until then.
    if (status.state === "draft") return true;
    if (status.mergeable === false) return false;
    return !["dirty", "blocked", "behind"].includes(status.mergeableState ?? "");
  });

  /** Shown with a disabled Publish, so it still says why. */
  const disabledReason = computed(() => {
    if (waitingForGit.value) return GIT_WAITING;
    if (!store.prUrl && !store.hasEdits) return "Make an edit first: there's nothing in this draft to publish yet.";
    if (store.status?.state === "closed") return "This draft was closed without publishing.";
    if (store.status?.state === "changes_requested") return "A reviewer sent this draft back.";
    if (store.mainProtected && store.status?.state !== "approved") return "Needs approval";
    return "This draft can't be published yet.";
  });

  /** `title` names the pull request when the draft has none yet (F6.1). */
  async function publish(title?: string) {
    const branch = store.active?.branch;
    if (!branch) return;
    try {
      // Publish reports "live" only once the site's deploy has shipped (see the store).
      await store.publish(toValue(projectId), branch, title);
    } catch (e) {
      if (onNeedsUpload && e instanceof ApiError && e.reason === "needs_upload") onNeedsUpload();
      else if (e instanceof ApiError && e.reason === "merge_refused") refused(e);
      else if (!(await explainWorkflowRefusal(e))) toast.error(errorMessage(e));
    }
  }

  /** GitHub refused the merge: say its reason, with the pull request one click away (F6.5). */
  function refused(e: ApiError) {
    const url = e.details?.find((d) => d.path[0] === "prUrl")?.message;
    const actions = url && /^https?:\/\//i.test(url)
      ? [{ label: "View on GitHub", onClick: () => void window.open(url, "_blank", "noopener,noreferrer") }]
      : undefined;
    toast.error(e.message, { duration: 0, actions });
    // Publish may have opened the pull request: show it in the status menu.
    void store.refreshStatus();
  }

  /** The Publish control's label. */
  const label = computed(() => {
    if (store.publishing) return "Publishing…";
    return waitingForGit.value ? GIT_WAITING : "Publish";
  });

  return { visible, canMerge, disabledReason, label, publish };
}

import type { ChecksState, PrState, PrStatus } from "@/core/types";

/** Writer words for a shared change's state; git and GitHub terms stay out of the UI. */
export const PR_STATE_LABEL: Record<PrState, string> = {
  // A draft pull request: the preview is shared, but nobody was asked to review it (F8.4).
  draft: "Preview shared",
  open: "Waiting for review",
  approved: "Greenlit",
  changes_requested: "Sent back",
  merged: "Published",
  closed: "Closed",
};

const CHECKS_LABEL: Record<Exclude<ChecksState, "none">, string> = {
  pending: "Checks pending",
  passing: "Checks passing",
  failing: "Checks failing",
};

/** "Draft · Checks pending"; checks are left out when there are none or the PR is done. */
export function prStatusLabel(s: Pick<PrStatus, "state" | "checks">): string {
  const state = PR_STATE_LABEL[s.state];
  if (s.checks === "none" || s.state === "merged" || s.state === "closed") return state;
  return `${state} · ${CHECKS_LABEL[s.checks]}`;
}

/**
 * Whether GitHub could put the task live as it stands, in writer words. `label` is short, for the
 * header; `description` says it in full. Null while GitHub is still working it out, or when it doesn't apply: not shared, sent back, done, or a draft (GitHub calls every draft unmergeable; only its conflicts are real).
 */
export function mergeState(s: Pick<PrStatus, "state" | "mergeable" | "mergeableState"> | null, needsApproval = false): { label: string; description: string; class: string } | null {
  if (!s || s.state === "merged" || s.state === "closed" || s.state === "changes_requested") return null;
  if (s.mergeableState === "dirty") return { label: "Conflicts", description: "Has conflicts", class: "text-error" };
  if (s.state === "draft") return null;
  if (s.mergeableState === "behind") return { label: "Behind", description: "Behind live site", class: "text-warning" };
  if (s.mergeableState === "blocked") return { label: "Blocked", description: "Can't publish yet", class: "text-warning" };
  if (s.mergeable === false) return { label: "Conflicts", description: "Has conflicts", class: "text-error" };
  // A protected main holds Publish until the approval (F6.3), even when GitHub would merge.
  if (!s.mergeable || needsApproval) return null;
  return { label: "Ready", description: "Ready to publish", class: "text-success" };
}

/** A task's place in the review flow: its PR state, not shared yet (no PR), or what GitHub hasn't told us. */
export type TaskState = PrState | "unshared" | "checking" | "unknown";

/** Badge words and colour for a task row; the words match the header's status button. */
export const TASK_STATE_BADGE: Record<TaskState, { label: string; color: "neutral" | "info" | "success" | "warning" | "primary" }> = {
  unshared: { label: "Not shared", color: "neutral" },
  checking: { label: "Checking…", color: "neutral" },
  unknown: { label: "Unknown", color: "neutral" },
  draft: { label: PR_STATE_LABEL.draft, color: "neutral" },
  open: { label: PR_STATE_LABEL.open, color: "info" },
  approved: { label: PR_STATE_LABEL.approved, color: "success" },
  changes_requested: { label: PR_STATE_LABEL.changes_requested, color: "warning" },
  merged: { label: PR_STATE_LABEL.merged, color: "primary" },
  closed: { label: PR_STATE_LABEL.closed, color: "neutral" },
};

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

/** A task's place in the review flow: its PR state, or not shared yet (no PR). */
export type TaskState = PrState | "unshared";

/** Badge words and colour for a task row; the words match the header's status button. */
export const TASK_STATE_BADGE: Record<TaskState, { label: string; color: "neutral" | "info" | "success" | "warning" | "primary" }> = {
  unshared: { label: "Not shared", color: "neutral" },
  draft: { label: PR_STATE_LABEL.draft, color: "neutral" },
  open: { label: PR_STATE_LABEL.open, color: "info" },
  approved: { label: PR_STATE_LABEL.approved, color: "success" },
  changes_requested: { label: PR_STATE_LABEL.changes_requested, color: "warning" },
  merged: { label: PR_STATE_LABEL.merged, color: "primary" },
  closed: { label: PR_STATE_LABEL.closed, color: "neutral" },
};

import type {
  ChecksState,
  Change,
  PrStatus,
  PublishedPr,
  ReviewConversation,
  ReviewDetail,
  ReviewItem,
  ReviewPreview,
  SharedChange,
  TimelineItem,
} from "@/core/types";

/**
 * The demo's review and publish workflow, held in memory.
 *
 * Review: one teammate's change (#41) waits in the inbox. Open it to see its diff, deploy preview
 * next to the live site and conversation; greenlight, send back or comment, and the inbox follows.
 *
 * Publish: the "Launch week" task goes draft pull request (Share) → open (Ask for review) →
 * merged (Publish). Checks run for a few seconds after each push, the deploy preview appears when
 * they pass, and the deploy of the merge commit goes building → live. Publishing leaves the task,
 * as the real app does.
 */

const now = () => Date.now();
const iso = (msAgo: number) => new Date(now() - msAgo).toISOString();
const MIN = 60_000;
const REPO_URL = "https://github.com/orso/site";

/** How long checks (and then the deploy) take in the demo. */
export const CHECKS_MS = 3_500;
export const DEPLOY_MS = 4_000;

// ---------------------------------------------------------------- review inbox

const REVIEW_NUMBER = 41;
const REVIEW_HEAD = "7e1d9a0c3b5f4a8d2c6e0b1a9f8d7c6b5a493827";
const WHO = "mei";

let reviewState: ReviewItem["myState"] = "new";
let reviewOpen = true;
const sentComments: TimelineItem[] = [];

const reviewItem = (): ReviewItem => ({
  number: REVIEW_NUMBER,
  title: "Tighten the pricing page copy",
  author: WHO,
  url: `${REPO_URL}/pull/${REVIEW_NUMBER}`,
  updatedAt: iso(25 * MIN),
  createdAt: iso(3 * 60 * MIN),
  headSha: REVIEW_HEAD,
  checks: "passing",
  checksPassed: 3,
  checksTotal: 3,
  myState: reviewState,
  mine: false,
  labels: [{ name: "task", color: "7c3aed" }],
  comments: sentComments.filter((c) => c.kind === "comment").length + 1,
  state: reviewOpen ? "open" : "merged",
  draft: false,
});

export const reviewInbox = () => ({ reviews: reviewOpen ? [reviewItem()] : [], more: false, labels: ["task"] });
export const closedInbox = () => ({ reviews: reviewOpen ? [] : [reviewItem()], more: false, labels: ["task"] });

export const reviewDetail = (n: number): ReviewDetail | null =>
  n === REVIEW_NUMBER
    ? {
        ...reviewItem(),
        description: "The pricing page said the same thing three ways. This keeps one sentence per plan and fixes the heading.",
        open: reviewOpen,
        draft: false,
        merged: !reviewOpen,
        canDecide: reviewOpen,
        reason: reviewOpen ? null : "This change is already published.",
      }
    : null;

const PRICING = "site/src/i18n/messages/en.json";
export const reviewDiff = () =>
  [
    `diff --git a/${PRICING} b/${PRICING}`,
    "index 1a2b3c4..5d6e7f8 100644",
    `--- a/${PRICING}`,
    `+++ b/${PRICING}`,
    "@@ -112,9 +112,8 @@",
    '   "pricing": {',
    '-    "title": "Pricing that is simple and also very straightforward",',
    '+    "title": "Simple pricing",',
    '-    "lede": "Orso is free. Free means you do not pay. There is no cost for Orso.",',
    '+    "lede": "Orso is free for everyone.",',
    '     "plans": {',
    '-      "team": "For teams that want to work together with other people",',
    '+      "team": "For teams that work together",',
    "     }",
    "   }",
    "",
  ].join("\n");

export const reviewConversation = (): ReviewConversation => ({
  items: [
    { kind: "push", at: iso(3 * 60 * MIN), commits: [{ sha: "5d6e7f8", message: "Tighten the pricing copy", author: WHO }] },
    {
      kind: "comment",
      id: 1,
      author: WHO,
      at: iso(170 * MIN),
      body: "The page said “free” three times. Now it says it once.",
      url: `${REPO_URL}/pull/${REVIEW_NUMBER}#issuecomment-1`,
    },
    ...sentComments,
    ...(reviewOpen ? [] : [{ kind: "state", at: iso(0), state: "merged" } as TimelineItem]),
  ],
  checks: [
    { name: "build", status: "completed", conclusion: "success", url: null },
    { name: "lint", status: "completed", conclusion: "success", url: null },
    { name: "deploy preview", status: "completed", conclusion: "success", url: null },
  ],
  reviewers: [{ login: "you", state: reviewState === "new" ? "requested" : reviewState }],
});

/** The teammate's deploy preview, next to the live site (the page that hosts this demo). */
export const reviewPreview = (): ReviewPreview => ({
  state: "ready",
  headSha: REVIEW_HEAD,
  url: new URL("/?preview=mei-pricing", location.origin).href,
  liveUrl: new URL("/", location.origin).href,
});

export function decideReview(decision: string, comment?: string): { ok: boolean } {
  reviewState = decision === "greenlight" ? "greenlit" : "sent_back";
  sentComments.push({
    kind: "review",
    author: "you",
    at: iso(0),
    verdict: reviewState === "greenlit" ? "greenlit" : "sent_back",
    body: comment?.trim() || null,
  });
  return { ok: true };
}

export function commentOnReview(body: string): TimelineItem {
  const item: TimelineItem = {
    kind: "comment",
    id: 100 + sentComments.length,
    author: "you",
    at: iso(0),
    body,
    url: `${REPO_URL}/pull/${REVIEW_NUMBER}#issuecomment-${100 + sentComments.length}`,
  };
  sentComments.push(item);
  return item;
}

// ---------------------------------------------------------------- the task's pull request

const PR_NUMBER = 57;
const MERGE_SHA = "b16f00d4e5a69c8d7f1203a4b5c6d7e8f9a0b1c2";

type Stage = "none" | "draft" | "open" | "merged";
let stage: Stage = "none";
/** When the branch last went to GitHub; checks run from then. */
let pushedAt = 0;
let publishedAt = 0;
/** The task has been cleaned up after its publish: the app is back on `main`. */
let cleanedUp = false;

/** The task the visitor is on: "Launch week" to begin with, then whatever they start after publishing. */
let task: Change = { branch: "task/launch-week", title: "Launch week", lastEdited: Math.floor(Date.now() / 1000) - 600 };
export const currentTask = () => task;

/** `POST /api/changes`: a new task, with no pull request yet. */
export function startTask(title: string): Change {
  const slug = title.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "") || "task";
  task = { branch: `task/${slug}`, title, lastEdited: Math.floor(Date.now() / 1000) };
  stage = "none";
  cleanedUp = false;
  return task;
}

export const taskGone = () => cleanedUp;
export const taskIsPublished = () => stage === "merged";

const checks = (): ChecksState => (stage === "none" ? "none" : now() - pushedAt < CHECKS_MS ? "pending" : "passing");

export function taskStatus(): PrStatus | null {
  if (stage === "none" || cleanedUp) return null;
  const state = stage === "merged" ? "merged" : stage;
  const passing = checks() === "passing";
  return {
    number: PR_NUMBER,
    url: `${REPO_URL}/pull/${PR_NUMBER}`,
    state,
    checks: stage === "merged" ? "passing" : checks(),
    // The deploy preview exists once the latest push has deployed successfully.
    previewUrl: passing ? new URL("/?preview=launch-week", location.origin).href : null,
    mergeable: true,
    mergeableState: "clean",
    upToDate: true,
  };
}

/** The task's pull request URL, once it has one. */
export const taskPrUrl = () => (stage === "none" ? null : `${REPO_URL}/pull/${PR_NUMBER}`);

/** Called when the assistant adds a commit: the pull request (if any) is pushed again and checks restart. */
export function taskPushed() {
  if (stage === "draft" || stage === "open") pushedAt = now();
}

function ensurePr(initial: Exclude<Stage, "none" | "merged">) {
  if (stage === "none") {
    stage = initial;
    pushedAt = now();
  }
}

export function shareTask(task: Change): SharedChange {
  ensurePr("draft");
  return { branch: task.branch, title: task.title, prUrl: taskPrUrl(), protectionHint: null };
}

export function readyTask(): PrStatus | null {
  if (stage === "draft") stage = "open";
  return taskStatus();
}

export function draftTask(): PrStatus | null {
  if (stage === "open") stage = "draft";
  return taskStatus();
}

export function publishTask(): PublishedPr {
  ensurePr("open");
  stage = "merged";
  publishedAt = now();
  return { ...taskStatus()!, mergeSha: MERGE_SHA, squashUnavailable: false };
}

export function cleanupTask() {
  cleanedUp = true;
  return { branch: "main", mainUpdated: true };
}

/** `GET /api/projects/{id}/deploy`: the deploy of the merge commit builds for a few seconds, then is live. */
export const deployState = () => ({ state: stage === "merged" && now() - publishedAt >= DEPLOY_MS ? "live" : "building" });

export const deployLink = () => {
  const live = stage === "merged" && now() - publishedAt >= DEPLOY_MS;
  return { url: live ? new URL("/", location.origin).href : null, state: live ? "live" : "building" };
};

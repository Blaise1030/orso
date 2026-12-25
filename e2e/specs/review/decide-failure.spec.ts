import { execFileSync } from "node:child_process";

import type { Page } from "@playwright/test";

import { pushPullHead } from "../../fixtures/daemon";
import type { orsoEnv } from "../../fixtures/daemon";
import type { ReviewPrSeed } from "../../fixtures/githubStub";
import { expect, test } from "../../fixtures/orso";

const PR = 3;

// The Review tab is hidden from the rail (HIDDEN_TABS in web/src/lib/tabOrder.ts), and review-inbox.spec.ts
// is skipped for that reason. The page itself still opens by its URL, so these flows go straight to it.
async function openChange(page: Page, orso: orsoEnv): Promise<ReviewPrSeed> {
  const { origin, token, projectId, github } = orso;
  // A teammate's change; the stub serves the seed object itself, so changing its head later moves the task.
  const seed: ReviewPrSeed = {
    number: PR,
    title: "Fix the hero copy",
    author: "bob",
    headSha: pushPullHead(orso, PR, "serve.mjs", "// Fix the hero copy\n"),
    body: "Tightens the **hero** copy.",
  };
  github.addReviewPr(seed);
  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/p/${projectId}/review/${PR}`);
  await expect(page.getByTestId("review-title")).toHaveText("Fix the hero copy", { timeout: 60_000 });
  return seed;
}

/** The author pushes again: a new commit on top of the head, written straight to the PR's ref in the bare remote. */
function movePullHead(orso: orsoEnv, head: string): string {
  const git = (args: string[]) =>
    execFileSync("git", ["-C", orso.bareRemote, ...args], {
      encoding: "utf8",
      env: {
        ...process.env,
        GIT_AUTHOR_NAME: "Bob",
        GIT_AUTHOR_EMAIL: "bob@example.com",
        GIT_COMMITTER_NAME: "Bob",
        GIT_COMMITTER_EMAIL: "bob@example.com",
      },
    }).trim();
  const next = git(["commit-tree", `${head}^{tree}`, "-p", head, "-m", "A second push"]);
  git(["update-ref", `refs/pull/${PR}/head`, next]);
  return next;
}

// Toasts render in Nuxt UI's (reka-ui) toaster, a region labelled "Notifications (F8)".
const toasts = (page: Page) => page.getByRole("region", { name: /Notifications/ });

test("an approve that fails shows an error toast with the reason, and approving again works", async ({ page, orso }) => {
  const { github } = orso;
  const seed = await openChange(page, orso);

  // Fail the first approve only; the retry goes through.
  let failApprove = true;
  await page.route("**/api/projects/*/reviews/*/decision", (route) =>
    failApprove
      ? route.fulfill({ status: 502, json: { error: { code: "UNKNOWN", message: "GitHub is unreachable" } } })
      : route.continue(),
  );

  await page.getByRole("button", { name: "Approve" }).click();
  await expect(toasts(page)).toContainText("Couldn't approve the draft");
  await expect(toasts(page)).toContainText("GitHub is unreachable");
  // The reason is in the toast, not in a box on the page, and nothing was sent to GitHub.
  await expect(page.getByTestId("review-decide-error")).toHaveCount(0);
  expect(github.reviewPosts()).toEqual([]);

  failApprove = false;
  await page.getByRole("button", { name: "Approve" }).click();
  await expect.poll(() => github.reviewPosts().length).toBe(1);
  expect(github.reviewPosts()[0]!.body).toMatchObject({ event: "APPROVE", commit_id: seed.headSha });
  await expect(toasts(page)).not.toContainText("Couldn't approve the draft");
});

test("an approve on a task that moved on since it was opened says so on the page, not in a toast", async ({ page, orso }) => {
  const { github } = orso;
  const seed = await openChange(page, orso);

  // Bob pushes again after the reviewer opened the task.
  seed.headSha = movePullHead(orso, seed.headSha);

  await page.getByRole("button", { name: "Approve" }).click();
  await expect(page.getByTestId("review-decide-error")).toContainText("This draft was updated since you opened it");
  await expect(toasts(page)).not.toContainText("Couldn't approve the draft");
  expect(github.reviewPosts()).toEqual([]);
});

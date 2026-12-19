import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import { api, startChange, type orsoEnv } from "../../fixtures/daemon";
import { expect, notifications, openChangePanel, test } from "../../fixtures/orso";

/** Never signs or runs hooks, whatever the machine's git config says. */
const SAFE = ["-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"];

function git(cwd: string, ...args: string[]): string {
  return execFileSync("git", [...SAFE, "-c", "user.name=Bob", "-c", "user.email=bob@example.com", ...args], {
    cwd,
    encoding: "utf8",
  }).trim();
}

/** A teammate's branch, pushed to origin only: one commit on `main` that adds `file`. Returns its tip. */
function pushTeammateBranch(env: Pick<orsoEnv, "bareRemote" | "tmp">, branch: string, file: string): string {
  const work = fs.mkdtempSync(path.join(env.tmp, "teammate-"));
  execFileSync("git", [...SAFE, "clone", "-q", "--branch", "main", env.bareRemote, work]);
  fs.writeFileSync(path.join(work, file), `${branch}\n`);
  git(work, "add", "-A");
  git(work, "commit", "-q", "-m", `Edit ${file}`);
  git(work, "push", "-q", "origin", `HEAD:refs/heads/${branch}`);
  return git(work, "rev-parse", "HEAD");
}

function localBranchExists(dir: string, branch: string): boolean {
  return refExists(dir, `refs/heads/${branch}`);
}

function refExists(dir: string, ref: string): boolean {
  try {
    git(dir, "rev-parse", "--verify", "-q", ref);
    return true;
  } catch {
    return false;
  }
}

test("a teammate's task PR is listed as a remote row and picking it up checks it out", async ({ page, orso }) => {
  const { origin, token, projectId, projectDir, github } = orso;

  // Two task PRs whose branches are only on origin: a teammate's, and a draft.
  const fixSha = pushTeammateBranch(orso, "content/fix-typo", "typo.md");
  const draftSha = pushTeammateBranch(orso, "content/draft-notes", "draft.md");
  github.addReviewPr({ number: 101, title: "Fix the typo", author: "bob", headSha: fixSha, head: "content/fix-typo" });
  github.addReviewPr({
    number: 102,
    title: "Draft notes",
    author: "bob",
    headSha: draftSha,
    head: "content/draft-notes",
    draft: true,
  });
  // A fork's PR: orso can't push to it, so it is never offered.
  github.addReviewPr({
    number: 103,
    title: "Fork fix",
    author: "eve",
    headSha: fixSha,
    head: "content/fork-fix",
    headRepo: "eve/site",
  });
  // A task PR whose branch is already local: listed once, as the local row.
  await startChange(orso, "New post: Local one");
  fs.writeFileSync(path.join(projectDir, "local.md"), "local\n");
  git(projectDir, "add", "-A");
  git(projectDir, "commit", "-q", "-m", "Local edit");
  const localSha = git(projectDir, "rev-parse", "HEAD");
  github.addReviewPr({ number: 104, title: "Local one", author: "ada", headSha: localSha, head: "content/local-one" });

  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/p/${projectId}`);
  await expect(page.getByTestId("preview-panel")).toBeVisible({ timeout: 60_000 });
  await expect(page.getByTestId("active-change")).toHaveText("Local one");

  const menu = page.getByTestId("changes-menu-content");
  const row = (branch: string) => menu.locator(`[data-testid="change-item"][data-branch="${branch}"]`);
  const remoteRows = menu.locator('[data-testid="change-item"][data-remote="true"]');

  await openChangePanel(page);
  await page.getByTestId("changes-menu").click();
  await expect(remoteRows).toHaveCount(2);
  await expect(row("content/fix-typo")).toContainText("Fix the typo");
  await expect(row("content/fix-typo")).toContainText("content/fix-typo");
  await expect(row("content/fix-typo").getByTestId("change-remote")).toBeVisible();
  await expect(row("content/draft-notes").getByTestId("change-pr-state")).toHaveAttribute("data-state", "draft");
  await expect(row("content/local-one")).toHaveCount(1);
  await expect(row("content/local-one")).not.toHaveAttribute("data-remote", "true");
  await expect(row("content/local-one").getByTestId("change-pr-state")).toHaveAttribute("data-state", "open");
  await expect(row("content/fork-fix")).toHaveCount(0);

  // Pick up the teammate's task.
  await row("content/fix-typo").click();
  await expect(page.getByTestId("active-change")).toHaveText("Fix the typo", { timeout: 30_000 });
  expect(git(projectDir, "branch", "--show-current")).toBe("content/fix-typo");
  expect(git(projectDir, "rev-parse", "--abbrev-ref", "content/fix-typo@{upstream}")).toBe("origin/content/fix-typo");

  // Reopened: it is a local task now.
  await page.getByTestId("changes-menu").click();
  await expect(row("content/fix-typo")).toHaveCount(1);
  await expect(row("content/fix-typo")).not.toHaveAttribute("data-remote", "true");
  await expect(row("content/fix-typo").getByTestId("change-remote")).toHaveCount(0);
  await page.keyboard.press("Escape");

  // A chat turn is still running: picking a remote row asks first, and cancelling fetches nothing.
  // The default assistant replays the fake agent too, which holds a "[hold]" turn open.
  await page.getByTestId("chat-input").fill("[hold] keep working");
  await page.getByTestId("chat-send").click();
  await expect(page.getByTestId("chat-stop")).toBeVisible({ timeout: 30_000 });
  await page.getByTestId("changes-menu").click();
  await row("content/draft-notes").click();
  await expect(page.getByTestId("confirm-switch")).toBeVisible();
  await page.getByTestId("confirm-switch-cancel").click();
  await expect(page.getByTestId("confirm-switch")).toHaveCount(0);
  expect(localBranchExists(projectDir, "content/draft-notes")).toBe(false);
  expect(refExists(projectDir, "refs/remotes/origin/content/draft-notes")).toBe(false);
  await page.getByTestId("chat-stop").click();
  await expect(page.getByTestId("chat-stop")).toHaveCount(0, { timeout: 30_000 });

  // The draft's branch is gone from origin: the fetch fails, the toast names the branch, nothing moves.
  git(orso.bareRemote, "update-ref", "-d", "refs/heads/content/draft-notes");
  await page.getByTestId("changes-menu").click();
  await row("content/draft-notes").click();
  await expect(notifications(page)).toContainText("content/draft-notes", { timeout: 30_000 });
  await expect(page.getByTestId("active-change")).toHaveText("Fix the typo");
  expect(git(projectDir, "branch", "--show-current")).toBe("content/fix-typo");
  expect(localBranchExists(projectDir, "content/draft-notes")).toBe(false);
  await page.keyboard.press("Escape");

  // Signed out: local tasks only, and no error.
  const out = await api(origin, token, "POST", "/api/github/signout");
  expect(out.ok).toBe(true);
  await page.reload();
  // GitHub can't be asked, so the title falls back to the branch name made readable (F5.4).
  await expect(page.getByTestId("active-change")).toHaveText("Fix typo", { timeout: 60_000 });
  await page.getByTestId("changes-menu").click();
  await expect(row("content/fix-typo")).toHaveCount(1);
  await expect(row("content/local-one")).toHaveCount(1);
  await expect(remoteRows).toHaveCount(0);
  await expect(notifications(page).locator("li")).toHaveCount(0);
});

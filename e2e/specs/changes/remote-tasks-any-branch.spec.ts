import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import { chatCheckpoint, type orsoEnv } from "../../fixtures/daemon";
import { expect, openChangePanel, openTaskMenu, openTasks, sharePreview, test } from "../../fixtures/orso";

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

test("a labelled PR on feature/x is picked up, shared to its own branch, and dropped once closed", async ({
  page,
  orso,
}) => {
  const { origin, token, projectId, projectDir, bareRemote, github } = orso;

  const sha = pushTeammateBranch(orso, "feature/x", "feature.md");
  github.addReviewPr({ number: 201, title: "Feature X copy", author: "bob", headSha: sha, head: "feature/x" });

  // Wide enough that Share stays a button beside this title; header-fits covers the folds.
  await page.setViewportSize({ width: 1600, height: 900 });
  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/p/${projectId}`);
  await expect(page.getByTestId("preview-panel")).toBeVisible({ timeout: 60_000 });

  const menu = page.getByTestId("changes-menu-content");
  const row = menu.locator('[data-testid="change-item"][data-branch="feature/x"]');

  // Its row is offered, and picking it makes it the active task.
  await openChangePanel(page);
  await openTasks(page);
  await expect(row).toContainText("Feature X copy");
  await row.click();
  await expect(page.getByTestId("active-change")).toHaveText("Feature X copy", { timeout: 30_000 });
  expect(git(projectDir, "branch", "--show-current")).toBe("feature/x");

  // A reload still shows it as the active task.
  await page.reload();
  await expect(page.getByTestId("active-change")).toHaveText("Feature X copy", { timeout: 60_000 });

  // An edit, saved and shared, lands on feature/x and its existing PR (no new one is opened).
  await chatCheckpoint(orso, "edit the notes");
  const localTip = git(projectDir, "rev-parse", "feature/x");
  expect(localTip).not.toBe(sha);
  await sharePreview(page);
  await expect.poll(() => git(bareRemote, "rev-parse", "refs/heads/feature/x"), { timeout: 30_000 }).toBe(localTip);
  expect(github.pullsPosts()).toHaveLength(0);

  // Not a content/* task: no Delete in its row, and no Update from main beside the picker.
  await openTaskMenu(page);
  await expect(page.getByTestId("changes-menu")).toBeVisible();
  await expect(page.getByTestId("get-latest")).toHaveCount(0);
  await page.keyboard.press("Escape");
  await openTasks(page);
  await expect(row).toHaveCount(1);
  await expect(row).not.toHaveAttribute("data-remote", "true");
  await expect(row.getByTestId("change-delete")).toHaveCount(0);
  await page.keyboard.press("Escape");

  // Its PR is closed: the list drops it, and it is no longer the active task.
  github.closeReviewPr(201);
  await openTasks(page);
  await expect(row).toHaveCount(0, { timeout: 30_000 });
  await page.keyboard.press("Escape");
  await page.reload();
  await expect(page.getByTestId("active-change")).toHaveText("main", { timeout: 60_000 });
});

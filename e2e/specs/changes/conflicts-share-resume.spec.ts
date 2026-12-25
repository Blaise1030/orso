import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import type { Page } from "@playwright/test";

import { startChange, type orsoEnv } from "../../fixtures/daemon";
import { expect, expectShared, notifications, openChangePanel, openTaskMenu, sharePreview, test } from "../../fixtures/orso";

function git(cwd: string, args: string[]): string {
  return execFileSync("git", ["-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", ...args], { cwd, encoding: "utf8", stdio: "pipe" }).trim();
}

function commit(dir: string, text: string, message: string) {
  fs.writeFileSync(path.join(dir, "index.html"), `<h1>${text}</h1>\n`);
  git(dir, ["add", "index.html"]);
  git(dir, ["-c", "user.name=Ada", "-c", "user.email=ada@example.com", "commit", "-m", message]);
}

test.beforeEach(async ({ page }) => {
  // The assistant can't combine, so the writer finishes the combine by hand.
  await page.addInitScript(() => localStorage.setItem("orso.chat.provider", "fake-garbage"));
});

/** Share a change, then a teammate and the writer both edit index.html on it; its branch. */
async function shareThenCollide(page: Page, orso: orsoEnv): Promise<string> {
  const { token, projectId, projectDir, bareRemote, tmp } = orso;
  await page.goto(`${orso.origin}/?t=${token}`);
  await startChange(orso, "New page: Home");
  await page.goto(`${orso.origin}/p/${projectId}`);
  await expect(page.getByTestId("active-change")).toHaveText("Home");
  commit(projectDir, "First", "first");
  await page.reload();
  await openChangePanel(page);
  await sharePreview(page);
  await expectShared(page);
  const branch = git(projectDir, ["branch", "--show-current"]);

  const mate = path.join(tmp, "teammate");
  git(tmp, ["clone", bareRemote, mate]);
  git(mate, ["checkout", branch]);
  commit(mate, "Teammate", "teammate edit");
  git(mate, ["push", "origin", branch]);
  commit(projectDir, "Yours", "your edit");
  await page.reload();
  await openChangePanel(page);
  return branch;
}

/** The combine the collision opened: reload, keep yours, finish. */
async function finishAfterReload(page: Page) {
  const chat = page.getByTestId("chat-panel");
  await expect(chat.getByTestId("sync-status").last()).toHaveText("1 page still needs a decision.", { timeout: 60_000 });
  await page.getByTestId("sync-end").click();
  await page.reload();
  await expect(page.getByTestId("sync-pick")).toBeVisible({ timeout: 60_000 });
  await page.getByTestId("sync-pick").click();
  await expect(page.getByTestId("conflict-view")).toBeVisible();
  await page.getByTestId("conflict-item").first().click();
  await page.getByTestId("keep-yours").click();
  await expect(page.getByTestId("finish-conflict")).toBeEnabled({ timeout: 60_000 });
  await page.getByTestId("finish-conflict").click();
  await expect(page.getByTestId("conflict-view")).toHaveCount(0);
}

// #497: finishing the combine pushes a change that was shared before, with no second click.
test("a combine started by Share is pushed when it finishes, even after a reload", async ({ page, orso }) => {
  const branch = await shareThenCollide(page, orso);
  await sharePreview(page);
  await finishAfterReload(page);

  await expect(notifications(page)).toContainText("Combined and shared.");
  const tip = git(orso.projectDir, ["rev-parse", branch]);
  expect(git(orso.bareRemote, ["rev-parse", `refs/heads/${branch}`])).toBe(tip);
  expect(git(orso.projectDir, ["show", `${tip}:index.html`])).toBe("<h1>Yours</h1>");
});

// #625 F4.4: a workflow change waits for the writer, who can still click Share.
test("a finished combine with a workflow change isn't pushed until Share is confirmed", async ({ page, orso }) => {
  const branch = await shareThenCollide(page, orso);
  fs.mkdirSync(path.join(orso.projectDir, ".github/workflows"), { recursive: true });
  fs.writeFileSync(path.join(orso.projectDir, ".github/workflows/deploy.yml"), "on: push\n");
  git(orso.projectDir, ["add", "-A"]);
  git(orso.projectDir, ["-c", "user.name=Ada", "-c", "user.email=ada@example.com", "commit", "-m", "deploy on push"]);
  const before = git(orso.bareRemote, ["rev-parse", `refs/heads/${branch}`]);
  await sharePreview(page);
  await finishAfterReload(page);
  expect(git(orso.bareRemote, ["rev-parse", `refs/heads/${branch}`])).toBe(before);

  await sharePreview(page);
  const dialog = page.getByTestId("workflow-changes");
  await expect(dialog).toContainText(".github/workflows/deploy.yml");
  expect(git(orso.bareRemote, ["rev-parse", `refs/heads/${branch}`])).toBe(before);
  await dialog.getByRole("button", { name: "Send to GitHub" }).click();
  await expect.poll(() => git(orso.bareRemote, ["rev-parse", `refs/heads/${branch}`])).toBe(git(orso.projectDir, ["rev-parse", branch]));
});

// #497 F3.2: finishing a combine Publish started pushes the change but never publishes it.
test("a combine started by Publish pushes but publishes nothing, and Publish is offered again", async ({ page, orso }) => {
  // An unprotected main, so Publish needs no approval (drafts instead of tasks, F6.2).
  orso.github.setMainProtected(false);
  const branch = await shareThenCollide(page, orso);
  await openTaskMenu(page);
  await page.getByTestId("publish-change").click();
  // The teammate's push hides the pull request (its head isn't in this copy), so Publish asks for
  // a title; the existing pull request keeps its own.
  await page.getByTestId("pr-title-submit").click();
  const prsOpened = orso.github.pullsPosts().length;
  await finishAfterReload(page);

  await expect(notifications(page)).toContainText("Combined and shared.");
  expect(git(orso.bareRemote, ["rev-parse", `refs/heads/${branch}`])).toBe(git(orso.projectDir, ["rev-parse", branch]));
  // Nothing of publishing ran: no PR opened, readied or merged, and the change is still open.
  expect(orso.github.mergeCalls()).toEqual([]);
  expect(orso.github.readyForReviewCalls()).toEqual([]);
  expect(orso.github.pullsPosts()).toHaveLength(prsOpened);
  await expect(page.getByTestId("active-change")).toHaveText("Home");
  await openTaskMenu(page);
  await expect(page.getByTestId("publish-change")).toBeEnabled();
});

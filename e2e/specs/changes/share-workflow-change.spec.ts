import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import type { Page } from "@playwright/test";

import { refusePushes, remoteHooksConfig, WORKFLOW_REFUSAL } from "../../fixtures/bareRemote";
import { startChange, startorso, type orsoEnv } from "../../fixtures/daemon";
import { clickInTaskMenu, expect, expectShared, notifications, openChangePanel, sharePreview, test } from "../../fixtures/orso";

const git = (cwd: string, ...args: string[]) =>
  execFileSync("git", ["-c", "user.name=Ada", "-c", "user.email=ada@example.com", "-c", "commit.gpgsign=false", ...args], { cwd, encoding: "utf8" }).trim();

const FILE = ".github/workflows/deploy.yml";

/** Open the project on a new draft whose one commit adds a workflow; the draft's branch. */
async function draftWithAWorkflow(orso: orsoEnv, page: Page): Promise<string> {
  await page.goto(`${orso.origin}/?t=${orso.token}`);
  const { branch } = await startChange(orso, "New page: Home");
  fs.mkdirSync(path.join(orso.projectDir, ".github/workflows"), { recursive: true });
  fs.writeFileSync(path.join(orso.projectDir, FILE), "on: push\n");
  git(orso.projectDir, "add", "-A");
  git(orso.projectDir, "commit", "-q", "-m", "deploy on push");
  await page.goto(`${orso.origin}/p/${orso.projectId}`);
  await openChangePanel(page);
  return branch;
}

// Orso creates the GitHub repository, F4.3 (docs/specs/2026-12-25-create-github-repo.md, #625).
test("Share asks before a workflow change reaches GitHub, and pushes only once confirmed", async ({ orso, page }) => {
  const branch = await draftWithAWorkflow(orso, page);
  const onGitHub = () => git(orso.bareRemote, "branch", "--list", branch);

  await sharePreview(page);
  const dialog = page.getByRole("dialog");
  await expect(dialog).toContainText(FILE);
  await expect(dialog).toContainText("the repository's secrets");
  expect(onGitHub()).toBe("");

  await dialog.getByRole("button", { name: "Cancel" }).click();
  await expect(dialog).toBeHidden();
  await expect(notifications(page).locator("li")).toHaveCount(0);
  expect(onGitHub()).toBe("");
  expect(orso.github.pullsPosts()).toHaveLength(0);

  await sharePreview(page);
  await dialog.getByRole("button", { name: "Send to GitHub" }).click();
  await expectShared(page);
  expect(git(orso.bareRemote, "rev-parse", `refs/heads/${branch}`)).toBe(git(orso.projectDir, "rev-parse", branch));
});

test("Publish asks before a workflow change reaches GitHub, and publishes only once confirmed", async ({ orso, page }) => {
  // An unprotected main, so Publish needs no approval.
  orso.github.setMainProtected(false);
  const branch = await draftWithAWorkflow(orso, page);

  await clickInTaskMenu(page, "publish-change");
  await page.getByTestId("pr-title-submit").click();
  const dialog = page.getByTestId("workflow-changes");
  await expect(dialog).toContainText(FILE);
  expect(git(orso.bareRemote, "branch", "--list", branch)).toBe("");
  expect(orso.github.mergeCalls()).toEqual([]);

  await dialog.getByRole("button", { name: "Publish" }).click();
  await expect.poll(() => orso.github.mergeCalls().length).toBe(1);
});

// F4.5 (#622)
test("when GitHub refuses the confirmed workflow, Share says orso needs permission, and works once it's approved", async ({
  page,
}, testInfo) => {
  fs.mkdirSync(testInfo.outputPath(), { recursive: true });
  const orso = await startorso({
    env: { ORSO_GITHUB_APP_SLUG: "projectorso", GIT_CONFIG_GLOBAL: remoteHooksConfig(testInfo.outputPath()) },
  });
  try {
    const branch = await draftWithAWorkflow(orso, page);
    refusePushes(orso.bareRemote, WORKFLOW_REFUSAL);
    const dialog = page.getByTestId("workflow-changes");

    await sharePreview(page);
    await dialog.getByRole("button", { name: "Send to GitHub" }).click();
    const toast = notifications(page).locator("li");
    await expect(toast).toContainText("orso needs your permission to upload this site's deploy workflow.");
    await expect(toast.getByRole("button", { name: "Approve on GitHub" })).toBeVisible();
    expect(git(orso.bareRemote, "branch", "--list", branch)).toBe("");

    refusePushes(orso.bareRemote, null);
    await sharePreview(page);
    await dialog.getByRole("button", { name: "Send to GitHub" }).click();
    await expectShared(page);
    await expect(toast.filter({ hasText: "orso needs your permission" })).toHaveCount(0);
    expect(git(orso.bareRemote, "rev-parse", `refs/heads/${branch}`)).toBe(git(orso.projectDir, "rev-parse", branch));
  } finally {
    await orso.stop();
  }
});

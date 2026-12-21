import { execFileSync } from "node:child_process";

import type { Page } from "@playwright/test";

import { chatCheckpoint, startChange, type orsoEnv } from "../../fixtures/daemon";
import { expect, expectShared, notifications, openChangePanel, openedUrl, test } from "../../fixtures/orso";

// Drafts instead of tasks, F6 and F8.4 (#572): Send for review and Publish.

function git(cwd: string, args: string[]): string {
  return execFileSync("git", args, { cwd, encoding: "utf8" }).trim();
}

/** Open the project on a draft named "Launch week" with one edit and no pull request. */
async function openDraft(page: Page, orso: orsoEnv) {
  await page.goto(`${orso.origin}/?t=${orso.token}`);
  await startChange(orso, "New post: Launch week");
  await chatCheckpoint(orso, "edit the notes");
  await page.goto(`${orso.origin}/p/${orso.projectId}`);
  await expect(page.getByTestId("active-change")).toHaveText("Launch week", { timeout: 60_000 });
  await openChangePanel(page);
}

/** Pick an item in the draft's status menu, reopening the menu if a refresh closed it. */
async function pick(page: Page, testid: string) {
  await expect(async () => {
    if (!(await page.getByTestId(testid).isVisible())) await page.getByTestId("task-status").click();
    await page.getByTestId(testid).click({ timeout: 2_000 });
  }).toPass({ timeout: 30_000 });
}

/** Confirm the pull request title sheet, checking it is prefilled with the draft's name. */
async function confirmTitle(page: Page, title?: string) {
  const sheet = page.getByRole("dialog", { name: "Pull request title" });
  await expect(sheet).toBeVisible();
  await expect(sheet.getByTestId("pr-title-input")).toHaveValue("Launch week");
  if (title) await sheet.getByTestId("pr-title-input").fill(title);
  await sheet.getByTestId("pr-title-submit").click();
}

test("unprotected main: Publish asks for the title, opens the pull request and merges it", async ({ page, orso }) => {
  const { github, projectDir, bareRemote } = orso;
  github.setMainProtected(false);
  await openDraft(page, orso);
  const mainBefore = git(bareRemote, ["rev-parse", "main"]);

  await pick(page, "publish-change");
  await confirmTitle(page);

  // The writer lands on the live site, with local main at GitHub's merge commit.
  await expect(page.getByTestId("task-status")).toHaveCount(0, { timeout: 60_000 });
  await expect(page.getByTestId("active-change")).toHaveText("main");
  expect(github.pullsPosts().map((p) => p.body.title)).toEqual(["Launch week"]);
  expect(github.mergeCalls()).toEqual(["/repos/acme/site/pulls/1/merge"]);
  const merged = git(bareRemote, ["rev-parse", "main"]);
  expect(merged).not.toBe(mainBefore);
  expect(git(projectDir, ["branch", "--show-current"])).toBe("main");
  expect(git(projectDir, ["rev-parse", "main"])).toBe(merged);
  expect(git(projectDir, ["branch", "--list", "content/launch-week"])).toBe("");
  // The draft left the switcher.
  await page.getByTestId("changes-menu").click();
  await expect(page.getByTestId("changes-menu-content")).toBeVisible();
  await expect(page.locator('[data-testid="change-item"][data-branch="content/launch-week"]')).toHaveCount(0);
});

test("protected main: Send for review, then Publish waits for an approval", async ({ page, orso }) => {
  const { github } = orso;
  github.setMainProtected(true);
  await openDraft(page, orso);
  const mainBefore = git(orso.bareRemote, ["rev-parse", "main"]);

  await pick(page, "ready-for-review");
  await confirmTitle(page, "Launch week post");
  const status = page.getByTestId("task-status");
  await expect(status).toHaveText("Waiting for review", { timeout: 30_000 });
  expect(github.pullsPosts().map((p) => p.body.title)).toEqual(["Launch week post"]);
  expect(github.readyForReviewCalls()).toEqual(["PR_kwStub1"]);

  // Waiting for review: Publish is disabled and says why; there is no way back to draft.
  await status.click();
  const publish = page.getByTestId("publish-change");
  await expect(publish).toContainText("Needs approval");
  await expect(publish).toHaveAttribute("data-disabled", "");
  await expect(page.getByTestId("convert-to-draft")).toHaveCount(0);
  await expect(page.getByText("Back to draft")).toHaveCount(0);
  await page.keyboard.press("Escape");

  // Approved on GitHub: Publish merges it.
  github.setPrStatus({ reviews: [{ user: { login: "grace" }, state: "APPROVED" }] });
  await page.reload();
  await expect(status).toHaveText("Greenlit", { timeout: 30_000 });
  await pick(page, "publish-change");
  await expect(status).toHaveCount(0, { timeout: 60_000 });
  expect(github.mergeCalls()).toEqual(["/repos/acme/site/pulls/1/merge"]);
  const merged = git(orso.bareRemote, ["rev-parse", "main"]);
  expect(merged).not.toBe(mainBefore);
  expect(git(orso.projectDir, ["rev-parse", "main"])).toBe(merged);
});

test("GitHub refuses the merge: its reason shows with a link to the pull request, and the draft stays", async ({ page, orso }) => {
  const { github, projectDir } = orso;
  github.setMainProtected(false);
  github.setMergeRefusal('Required status check "build" is failing.');
  await openDraft(page, orso);

  await pick(page, "publish-change");
  await confirmTitle(page);

  const toast = notifications(page);
  await expect(toast).toContainText('Required status check "build" is failing.', { timeout: 30_000 });
  expect(await openedUrl(page, toast.getByRole("button", { name: "View on GitHub" }))).toBe(
    "https://github.com/acme/site/pull/1",
  );
  await expect(page.getByTestId("active-change")).toHaveText("Launch week");
  expect(git(projectDir, ["branch", "--show-current"])).toBe("content/launch-week");
});

test("a shared preview reads Preview shared, and its menu has no Back to draft", async ({ page, orso }) => {
  await openDraft(page, orso);
  await page.getByTestId("share-preview").click();
  await expectShared(page);
  const status = page.getByTestId("task-status");
  await expect(status).toHaveText("Preview shared");
  await status.click();
  await expect(page.getByTestId("ready-for-review")).toContainText("Send for review");
  await expect(page.getByTestId("convert-to-draft")).toHaveCount(0);
  await expect(page.getByText("Back to draft")).toHaveCount(0);
});

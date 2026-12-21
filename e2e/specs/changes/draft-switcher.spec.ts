import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import { api } from "../../fixtures/daemon";
import { expect, openChangePanel, test } from "../../fixtures/orso";

/** Never signs or runs hooks, whatever the machine's git config says. */
const SAFE = ["-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", "-c", "user.name=Ada", "-c", "user.email=ada@example.com"];

function git(cwd: string, args: string[]): string {
  return execFileSync("git", [...SAFE, ...args], { cwd, encoding: "utf8", stdio: "pipe" }).trim();
}

/** A task from an earlier version: a content/* branch off main with its own home page. */
function seedTask(dir: string, branch: string, heading: string): string {
  git(dir, ["switch", "-q", "-c", branch, "main"]);
  fs.writeFileSync(path.join(dir, "index.html"), `<h1>${heading}</h1>\n`);
  git(dir, ["add", "index.html"]);
  git(dir, ["commit", "-q", "-m", heading]);
  return git(dir, ["rev-parse", "HEAD"]);
}

/** Every branch and tag with its commit. */
const refs = (dir: string) => git(dir, ["for-each-ref", "--format=%(refname) %(objectname)", "refs/heads", "refs/tags"]);

// F5.1, F5.2, F7.1–F7.3, F8.3: open tasks from before the upgrade are the drafts in the switcher.
test("old tasks show as drafts in the switcher, and picking one switches to it", async ({ page, orso }) => {
  const { origin, token, projectId, projectDir, bareRemote, github } = orso;
  // The Code tab is off until turned on in Settings.
  await api(origin, token, "PUT", "/api/setup/features", { enabled: ["code"] });

  // One task shared as a PR titled "Spring launch" (its branch alone would read "Spring"); the
  // other never shared, and checked out.
  const springTip = seedTask(projectDir, "content/spring", "Spring launch page");
  git(projectDir, ["push", "-q", "origin", "content/spring"]);
  github.addReviewPr({ number: 12, title: "Spring launch", author: "ada", headSha: springTip, head: "content/spring" });
  const heroTip = seedTask(projectDir, "content/fix-hero", "Fix hero page");
  const localBefore = refs(projectDir);
  const remoteBefore = refs(bareRemote);

  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/p/${projectId}`);
  await expect(page.getByTestId("preview-panel")).toBeVisible({ timeout: 60_000 });

  // F8.3: the mode switch names Drafts, not My work.
  await expect(page.getByTestId("mode-switch")).toHaveText(/Reviews\s*Drafts/);

  // F7.2: the checked-out task is the current draft.
  await openChangePanel(page);
  await expect(page.getByTestId("active-change")).toHaveText("Fix hero");
  const preview = page.frameLocator('[data-testid="preview-frame"]');
  await expect(preview.locator("h1")).toHaveText("Fix hero page", { timeout: 60_000 });

  // F5.1, F7.1: Live site first, then each draft by name (the PR's title, else the branch's), the current one marked.
  await page.getByTestId("changes-menu").click();
  const menu = page.getByTestId("changes-menu-content");
  await expect(menu.getByRole("group", { name: "Drafts" })).toBeVisible();
  const spring = menu.locator('[data-testid="change-item"][data-branch="content/spring"]');
  const hero = menu.locator('[data-testid="change-item"][data-branch="content/fix-hero"]');
  await expect(spring.getByText("Spring launch", { exact: true })).toBeVisible({ timeout: 30_000 });
  await expect(hero.getByText("Fix hero", { exact: true })).toBeVisible();
  // The PR is kept: its row shows it open.
  await expect(spring.getByTestId("change-pr-state")).toHaveAttribute("data-state", "open");
  await expect(hero.getByTestId("change-pr-state")).toHaveAttribute("data-state", "unshared");
  const rows = menu.locator('[data-testid="live-site"], [data-testid="change-item"]');
  await expect(rows.first()).toHaveAttribute("data-testid", "live-site");
  await expect(hero.getByText("Current", { exact: true })).toBeAttached();
  await expect(spring.getByText("Current", { exact: true })).toHaveCount(0);
  await expect(menu.getByTestId("live-site").getByText("Current", { exact: true })).toHaveCount(0);

  // F7.3: opening and listing deleted or rewrote nothing, here or on GitHub.
  expect(refs(projectDir)).toBe(localBefore);
  expect(refs(bareRemote)).toBe(remoteBefore);

  // F5.2: an edit not yet saved on Fix hero is saved to it first, then the switch happens and
  // the editor and the preview follow.
  fs.writeFileSync(path.join(projectDir, "index.html"), "<h1>Fix hero page, edited</h1>\n");
  await spring.click();
  await expect(page.getByTestId("active-change")).toHaveText("Spring launch");
  expect(git(projectDir, ["branch", "--show-current"])).toBe("content/spring");
  expect(git(projectDir, ["show", "content/fix-hero:index.html"])).toContain("Fix hero page, edited");
  expect(git(projectDir, ["rev-parse", "content/fix-hero^"])).toBe(heroTip);
  expect(git(projectDir, ["rev-parse", "content/spring"])).toBe(springTip);
  await expect(preview.locator("h1")).toHaveText("Spring launch page", { timeout: 60_000 });
  await page.getByTestId("workspace-tab-code").click();
  await expect(page.getByTestId("files-panel")).toBeVisible();
  await page.locator('[data-item-path="index.html"]').click();
  await expect(page.getByTestId("file-content")).toContainText("Spring launch page");

  // F7.3: GitHub's copy and the PR are untouched: no new PR, no merge, still open.
  expect(refs(bareRemote)).toBe(remoteBefore);
  expect(github.pullsPosts()).toHaveLength(0);
  expect(github.mergeCalls()).toHaveLength(0);
  await page.getByTestId("changes-menu").click();
  await expect(spring.getByTestId("change-pr-state")).toHaveAttribute("data-state", "open");
});

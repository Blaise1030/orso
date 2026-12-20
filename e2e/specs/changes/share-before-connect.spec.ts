import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import { blockPushes, createEmptyRemote, writeStubSite } from "../../fixtures/bareRemote";
import { api, chatCheckpoint, startChange } from "../../fixtures/daemon";
import { expect, notifications, openChangePanel, test } from "../../fixtures/orso";

/**
 * Share or Publish before the site is on GitHub (docs/specs/2026-12-19-github-connect.md, F4):
 * Share opens Connect to GitHub instead of failing, connecting never shares the change, and a
 * site whose upload failed opens the dialog at Retry.
 */

const git = (cwd: string, ...args: string[]) =>
  execFileSync("git", ["-c", "user.name=E2E", "-c", "user.email=e2e@example.com", ...args], { cwd, encoding: "utf8" }).trim();

/** The draft pull requests Share asked the stub for. (The stub's PR status only knows acme/site,
 *  so the header's status isn't the signal here.) */
const draftsFor = (orso: import("../../fixtures/daemon").orsoEnv, repo: string) =>
  orso.github.pullsPosts().filter((p) => p.path === `/repos/${repo}/pulls` && p.body.draft);

const has = (bare: string, ref: string) => {
  try {
    git(bare, "rev-parse", "--verify", "--quiet", ref);
    return true;
  } catch {
    return false;
  }
};

/** A local site (not from GitHub) with a task holding one edit, open on its project page. */
async function localSiteWithAnEdit(
  orso: import("../../fixtures/daemon").orsoEnv,
  page: import("@playwright/test").Page,
) {
  const dir = path.join(orso.tmp, "local-site");
  fs.mkdirSync(dir);
  writeStubSite(dir);
  git(dir, "init", "-q", "-b", "main");
  // A folder of the writer's own carries their git identity; CI's runner has none to fall back to.
  git(dir, "config", "user.name", "Ada");
  git(dir, "config", "user.email", "ada@example.com");
  git(dir, "add", "-A");
  git(dir, "commit", "-q", "-m", "site");
  const opened = await api(orso.origin, orso.token, "POST", "/api/projects/open", { path: dir });
  expect(opened.status).toBe(201);
  const { id } = (await opened.json()) as { id: string };
  const env = { ...orso, projectId: id };

  await page.goto(`${orso.origin}/p/${id}?t=${orso.token}`);
  await expect(page.getByTestId("preview-panel")).toBeVisible({ timeout: 60_000 });
  const { branch } = await startChange(env, "New post: Launch week");
  await chatCheckpoint(env, "edit the notes");
  await page.reload();
  await expect(page.getByTestId("active-change")).toHaveText("Launch week", { timeout: 60_000 });
  await openChangePanel(page);
  return { id, dir, branch };
}

// F4.1, F4.3
test("Share on a local site opens Connect to GitHub; connecting shares nothing until Share is clicked", async ({ orso, page }) => {
  const { id, branch } = await localSiteWithAnEdit(orso, page);
  const repo = `ada/${id}`;
  const bare = createEmptyRemote(path.join(orso.tmp, "git"), repo);
  orso.github.setRepos([repo]);

  await page.getByTestId("share-preview").click();
  const dialog = page.getByRole("dialog");
  await expect(dialog.getByRole("heading", { name: "Connect to GitHub" })).toBeVisible();
  await expect(notifications(page).locator("li")).toHaveCount(0);

  await dialog.getByRole("button", { name: `Use ${repo}` }).click();
  await dialog.getByRole("button", { name: "Confirm" }).click();
  await expect(dialog.getByTestId("connect-github-done")).toContainText("Your site is on GitHub", { timeout: 60_000 });
  await dialog.getByRole("button", { name: "Done" }).click();
  // Checked again after the dialog's work, so a late toast from the first Share is caught too.
  await expect(notifications(page).locator("li")).toHaveCount(0);

  // F4.3: the live site was uploaded, but the change wasn't pushed and no pull request opened.
  expect(has(bare, "refs/heads/main")).toBe(true);
  expect(has(bare, `refs/heads/${branch}`)).toBe(false);
  expect(orso.github.pullsPosts()).toHaveLength(0);

  await page.getByTestId("share-preview").click();
  await expect.poll(() => draftsFor(orso, repo).map((p) => p.body.head), { timeout: 30_000 }).toEqual([branch]);
  expect(has(bare, `refs/heads/${branch}`)).toBe(true);
});

// F4.2
test("Share on a site whose upload failed opens Connect to GitHub at Retry; after Retry, Share works", async ({ orso, page }) => {
  const { id, branch } = await localSiteWithAnEdit(orso, page);
  const repo = `ada/${id}`;
  const bare = createEmptyRemote(path.join(orso.tmp, "git"), repo);
  orso.github.setRepos([repo]);
  blockPushes(bare, true);
  // The daemon's teardown removes its temp folder, which a read-only objects/ would stop.
  try {
    // Linked, but the upload failed (spec F3.2), and the writer closed the dialog.
    const linked = await api(orso.origin, orso.token, "POST", `/api/projects/${id}/github`, { repo });
    expect(linked.status).toBe(500);
    expect(((await linked.json()) as { error: { reason?: string } }).error.reason).toBe("push_failed");
    await page.reload();
    await openChangePanel(page);

    await page.getByTestId("share-preview").click();
    const dialog = page.getByRole("dialog");
    await expect(dialog.getByTestId("connect-github-confirm")).toContainText(`will be uploaded to GitHub as ${repo}`);
    await expect(notifications(page).locator("li")).toHaveCount(0);
    expect(has(bare, `refs/heads/${branch}`)).toBe(false);

    blockPushes(bare, false);
    await dialog.getByRole("button", { name: "Retry" }).click();
    await expect(dialog.getByTestId("connect-github-done")).toContainText("Your site is on GitHub", { timeout: 60_000 });
    await dialog.getByRole("button", { name: "Done" }).click();
    await expect(notifications(page).locator("li")).toHaveCount(0);
    // F4.3: Retry uploaded the live site only, not the change.
    expect(has(bare, `refs/heads/${branch}`)).toBe(false);
    expect(orso.github.pullsPosts()).toHaveLength(0);

    await page.getByTestId("share-preview").click();
    await expect.poll(() => draftsFor(orso, repo).map((p) => p.body.head), { timeout: 30_000 }).toEqual([branch]);
    expect(has(bare, `refs/heads/${branch}`)).toBe(true);
  } finally {
    blockPushes(bare, false);
  }
});

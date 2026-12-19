import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import { api, startChange } from "../../fixtures/daemon";
import { expect, openChangePanel, test } from "../../fixtures/orso";

function git(cwd: string, args: string[]): string {
  return execFileSync("git", ["-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", ...args], { cwd, encoding: "utf8", stdio: "pipe" }).trim();
}

const files = ["index.html", "about.html"];

test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem("orso.chat.provider", "fake-garbage"));
});

// #493: a combine is a worktree mid-merge, so a daemon restart keeps it and its choices.
test("a combine and its choices survive a daemon restart", async ({ page, orso }) => {
  const { token, projectId, projectDir, bareRemote, tmp } = orso;
  await page.goto(`${orso.origin}/?t=${token}`);
  await startChange(orso, "New page: Home");
  await page.goto(`${orso.origin}/p/${projectId}`);
  await expect(page.getByTestId("active-change")).toHaveText("Home");
  for (const f of files) fs.writeFileSync(path.join(projectDir, f), `<h1>Your ${f}</h1>\n`);
  git(projectDir, ["add", ...files]);
  git(projectDir, ["commit", "-m", "your pages"]);
  const before = git(projectDir, ["rev-parse", "HEAD"]);

  const pusher = path.join(tmp, "conflict-pusher");
  git(tmp, ["clone", bareRemote, pusher]);
  for (const f of files) fs.writeFileSync(path.join(pusher, f), `<h1>Latest ${f}</h1>\n`);
  git(pusher, ["add", ...files]);
  git(pusher, ["-c", "user.name=Grace", "-c", "user.email=g@example.com", "commit", "-m", "latest pages"]);
  git(pusher, ["push", "origin", "main"]);
  const latest = git(pusher, ["rev-parse", "HEAD"]);

  await openChangePanel(page);
  await page.getByTestId("get-latest").click();
  const chat = page.getByTestId("chat-panel");
  await expect(chat.getByTestId("sync-status").last()).toHaveText("2 pages still need a decision.", { timeout: 60_000 });
  await page.getByTestId("sync-end").click();
  await page.getByTestId("sync-pick").click();
  await expect(page.getByTestId("conflict-view")).toBeVisible();
  await page.getByTestId("conflict-item").first().click();
  await page.getByTestId("use-latest").click();
  await expect(page.getByTestId("conflict-progress")).toHaveText("1 of 2 decided");

  await orso.restart();
  await page.reload();
  await expect(page.getByTestId("sync-pick")).toBeVisible({ timeout: 60_000 });
  await page.getByTestId("sync-pick").click();
  await expect(page.getByTestId("conflict-view")).toBeVisible();
  await expect(page.getByTestId("conflict-progress")).toHaveText("1 of 2 decided");
  await expect(page.getByTestId("conflict-item").first()).toContainText("Live site version");
  await expect(page.getByTestId("conflict-item").nth(1)).toContainText("Needs a decision");

  await page.getByTestId("conflict-item").nth(1).click();
  await page.getByTestId("keep-yours").click();
  await expect(page.getByTestId("conflict-progress")).toHaveText("2 of 2 decided");
  await expect(page.getByTestId("finish-conflict")).toBeEnabled({ timeout: 60_000 });
  await page.getByTestId("finish-conflict").click();
  await expect(page.getByTestId("conflict-view")).toHaveCount(0);

  const merged = git(projectDir, ["rev-parse", "HEAD"]);
  expect(git(projectDir, ["rev-list", "--parents", "-n", "1", merged])).toBe(`${merged} ${before} ${latest}`);
  // Items are listed by path: about.html kept the live site's version, index.html yours.
  expect(git(projectDir, ["show", `${merged}:about.html`])).toBe("<h1>Latest about.html</h1>");
  expect(git(projectDir, ["show", `${merged}:index.html`])).toBe("<h1>Your index.html</h1>");
  const listed = await api(orso.origin, token, "GET", `/api/changes/conflicts?project=${projectId}`);
  expect((await listed.json()).sessions).toEqual([]);
});

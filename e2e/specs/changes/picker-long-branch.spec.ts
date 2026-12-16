import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import type { Locator } from "@playwright/test";

import { expect, openChangePanel, test } from "../../fixtures/orso";

/** Never signs or runs hooks, whatever the machine's git config says. */
const SAFE = ["-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", "-c", "user.name=Bob", "-c", "user.email=bob@example.com"];

/** Whether `inner` is drawn wholly inside `outer`, so nothing of it is cut off. */
async function inside(inner: Locator, outer: Locator): Promise<boolean> {
  const [a, b] = [await inner.boundingBox(), await outer.boundingBox()];
  return !!a && !!b && a.x >= b.x && a.y >= b.y && a.x + a.width <= b.x + b.width && a.y + a.height <= b.y + b.height;
}

test("a long branch name and its tags are shown in full on the same row (#263)", async ({ page, orso }) => {
  const { origin, token, projectId, bareRemote, tmp, github } = orso;
  const branch = "feature/pricing-page-copy-with-a-long-name-that-keeps-going-and-going";

  const work = fs.mkdtempSync(path.join(tmp, "teammate-"));
  execFileSync("git", [...SAFE, "clone", "-q", "--branch", "main", bareRemote, work]);
  fs.writeFileSync(path.join(work, "pricing.md"), "pricing\n");
  execFileSync("git", [...SAFE, "add", "-A"], { cwd: work });
  execFileSync("git", [...SAFE, "commit", "-q", "-m", "Pricing copy"], { cwd: work });
  execFileSync("git", [...SAFE, "push", "-q", "origin", `HEAD:refs/heads/${branch}`], { cwd: work });
  const sha = execFileSync("git", ["rev-parse", "HEAD"], { cwd: work, encoding: "utf8" }).trim();
  github.addReviewPr({ number: 301, title: "Pricing page copy", author: "bob", headSha: sha, head: branch });

  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/p/${projectId}`);
  await expect(page.getByTestId("preview-panel")).toBeVisible({ timeout: 60_000 });

  await openChangePanel(page);
  await page.getByTestId("changes-menu").click();
  const row = page.getByTestId("changes-menu-content").locator(`[data-testid="change-item"][data-branch="${branch}"]`);
  const state = row.getByTestId("change-pr-state");
  await expect(state).toHaveText("Waiting for review");
  await expect(row.getByTestId("change-remote")).toBeVisible();

  // The whole branch name is laid out, not clipped behind an ellipsis.
  const branchText = row.locator('[data-slot="itemDescription"]');
  await expect(branchText).toHaveText(branch);
  expect(await branchText.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true);
  expect(await inside(branchText, row)).toBe(true);
  expect(await inside(state, row)).toBe(true);
  expect(await inside(row.getByTestId("change-remote"), row)).toBe(true);
});

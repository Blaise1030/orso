import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import { startChange, type orsoEnv } from "../../fixtures/daemon";
import { expect, test } from "../../fixtures/orso";

function git(cwd: string, ...args: string[]): string {
  const as = ["-c", "user.name=Grace", "-c", "user.email=g@example.com", "-c", "commit.gpgsign=false"];
  return execFileSync("git", [...as, ...args], { cwd, encoding: "utf8", stdio: "pipe" }).trim();
}

function commit(dir: string, file: string, content: string) {
  fs.writeFileSync(path.join(dir, file), content);
  git(dir, "add", file);
  git(dir, "commit", "-m", `edit ${file}`);
}

async function draft(orso: orsoEnv, title: string, file: string, content: string): Promise<string> {
  await startChange(orso, title);
  commit(orso.projectDir, file, content);
  return git(orso.projectDir, "rev-parse", "HEAD");
}

const NOTE = "Updated with the latest site changes";

test("opening a project brings the live site into its drafts, and Undo takes it out for good", async ({ page, orso }) => {
  const { origin, token, projectId, projectDir, bareRemote, tmp } = orso;
  const clash = await draft(orso, "Clash", "index.html", "<h1>My own home page</h1>\n");
  const first = await draft(orso, "First", "first.md", "first\n");
  const open = await draft(orso, "Second", "second.md", "second\n");
  const tips = () => ["clash", "first", "second"].map((b) => git(projectDir, "rev-parse", `content/${b}`));

  // Someone else publishes a home page.
  const pusher = path.join(tmp, "pusher");
  git(tmp, "clone", "-q", bareRemote, pusher);
  commit(pusher, "index.html", "<h1>Fresh from main</h1>\n");
  git(pusher, "push", "-q", "origin", "main");
  const main = git(pusher, "rev-parse", "HEAD");

  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/p/${projectId}`);
  await expect(page.getByText(NOTE, { exact: true })).toBeVisible({ timeout: 60_000 });

  // Both drafts that merge cleanly hold their own work and main's; the clashing one is untouched.
  for (const [branch, tip] of [["content/first", first], ["content/second", open]]) {
    expect(git(projectDir, "rev-list", "--parents", "-n", "1", branch).split(" ").slice(1)).toEqual([tip, main]);
  }
  expect(git(projectDir, "rev-parse", "content/clash")).toBe(clash);
  expect(git(projectDir, "branch", "--show-current")).toBe("content/second");
  const preview = page.frameLocator('[data-testid="preview-frame"]').locator("body");
  await expect(preview).toContainText("Fresh from main", { timeout: 60_000 });

  await page.getByRole("button", { name: "Undo", exact: true }).click();
  await expect.poll(tips).toEqual([clash, first, open]);
  expect(git(projectDir, "status", "--porcelain")).toBe("");
  await expect(preview).toContainText("Not found", { timeout: 30_000 });

  // Opening it again leaves the undone drafts alone.
  const pulled = page.waitForResponse((r) => r.url().endsWith("/api/changes/pull-main"));
  await page.reload();
  expect(await (await pulled).json()).toEqual({ updated: false, reason: "up-to-date" });
  expect(tips()).toEqual([clash, first, open]);
});

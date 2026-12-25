import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import { startChange } from "../../fixtures/daemon";
import { expect, expectShared, notifications, openChangePanel, sharePreview, test } from "../../fixtures/orso";

const git = (cwd: string, ...args: string[]) =>
  execFileSync("git", ["-c", "user.name=Ada", "-c", "user.email=ada@example.com", "-c", "commit.gpgsign=false", ...args], { cwd, encoding: "utf8" }).trim();

// Orso creates the GitHub repository, F4.3 (docs/specs/2026-12-25-create-github-repo.md, #625).
test("Share asks before a workflow change reaches GitHub, and pushes only once confirmed", async ({ orso, page }) => {
  await page.goto(`${orso.origin}/?t=${orso.token}`);
  await startChange(orso, "New page: Home");
  const file = ".github/workflows/deploy.yml";
  fs.mkdirSync(path.join(orso.projectDir, ".github/workflows"), { recursive: true });
  fs.writeFileSync(path.join(orso.projectDir, file), "on: push\n");
  git(orso.projectDir, "add", "-A");
  git(orso.projectDir, "commit", "-q", "-m", "deploy on push");
  const branch = git(orso.projectDir, "branch", "--show-current");
  const onGitHub = () => git(orso.bareRemote, "branch", "--list", branch);

  await page.goto(`${orso.origin}/p/${orso.projectId}`);
  await openChangePanel(page);
  await sharePreview(page);
  const dialog = page.getByRole("dialog");
  await expect(dialog).toContainText(file);
  await expect(dialog).toContainText("the repository's secrets");
  expect(onGitHub()).toBe("");

  await dialog.getByRole("button", { name: "Cancel" }).click();
  await expect(dialog).toBeHidden();
  await expect(notifications(page).locator("li")).toHaveCount(0);
  expect(onGitHub()).toBe("");
  expect(orso.github.pullsPosts()).toHaveLength(0);

  await sharePreview(page);
  await dialog.getByRole("button", { name: "Share" }).click();
  await expectShared(page);
  expect(git(orso.bareRemote, "rev-parse", `refs/heads/${branch}`)).toBe(git(orso.projectDir, "rev-parse", branch));
});

import { execFileSync } from "node:child_process";

import { chatCheckpoint, startChange } from "../../fixtures/daemon";
import { expect, expectShared, openChangePanel, openTasks, sharePreview, test } from "../../fixtures/orso";

// F4: a draft's title is the name it was started with, even once shared; a task from before names
// were stored takes its PR's title.
test("the task picker titles a change by its name, and an older task by its PR", async ({ page, orso }) => {
  const { origin, token, projectId, github } = orso;
  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/p/${projectId}`);
  await expect(page.getByTestId("preview-panel")).toBeVisible({ timeout: 60_000 });

  // Not shared: the title is the name it was started with, punctuation kept (F4.1).
  await startChange(orso, "Fix hero!");
  await chatCheckpoint(orso, "edit the notes");
  await page.reload();
  await openChangePanel(page);
  await openTasks(page);
  const item = page.getByTestId("change-item");
  await expect(item).toContainText("Fix hero!");
  await page.keyboard.press("Escape");

  // Shared, then renamed on GitHub: the stored name still wins.
  await sharePreview(page);
  await expectShared(page);
  expect(github.pullsPosts()).toHaveLength(1);
  github.renamePr(1, "Hero refresh");
  await page.reload();
  await openChangePanel(page);
  await openTasks(page);
  await expect(item).toContainText("Fix hero!");
  await page.keyboard.press("Escape");

  // A task from before names were stored on the branch takes its PR's title.
  execFileSync("git", ["config", "--unset", "branch.content/fix-hero.orsoTitle"], { cwd: orso.projectDir });
  await page.reload();
  await openChangePanel(page);
  await openTasks(page);
  await expect(item).toContainText("Hero refresh", { timeout: 30_000 });
});

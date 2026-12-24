import { chatCheckpoint, startChange } from "../../fixtures/daemon";
import { expect, expectShared, openChangePanel, openTasks, sharePreview, test } from "../../fixtures/orso";

// F5: a change's title is its PR's title once shared, else its branch name made readable.
test("the task picker titles a change by its branch, then by its PR", async ({ page, orso }) => {
  const { origin, token, projectId, github } = orso;
  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/p/${projectId}`);
  await expect(page.getByTestId("preview-panel")).toBeVisible({ timeout: 60_000 });

  // Not shared: the title is what the branch keeps of the typed name.
  await startChange(orso, "Fix hero!");
  await chatCheckpoint(orso, "edit the notes");
  await page.reload();
  await openChangePanel(page);
  await openTasks(page);
  const item = page.getByTestId("change-item");
  await expect(item).toContainText("Fix hero");
  await expect(item).not.toContainText("Fix hero!");
  await page.keyboard.press("Escape");

  // Shared, then renamed on GitHub: the next read shows the PR's title.
  await sharePreview(page);
  await expectShared(page);
  expect(github.pullsPosts()).toHaveLength(1);
  github.renamePr(1, "Hero refresh");
  await page.reload();
  await openChangePanel(page);
  await openTasks(page);
  await expect(item).toContainText("Hero refresh", { timeout: 30_000 });
});

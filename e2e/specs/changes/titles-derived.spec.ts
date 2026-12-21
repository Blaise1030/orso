import { chatCheckpoint, startChange } from "../../fixtures/daemon";
import { expect, expectShared, openChangePanel, test } from "../../fixtures/orso";

// F5: a change's title is its PR's title once shared, else its branch name made readable.
test("the draft switcher names a draft by its branch, then by its PR", async ({ page, orso }) => {
  const { origin, token, projectId, github } = orso;
  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/p/${projectId}`);
  await expect(page.getByTestId("preview-panel")).toBeVisible({ timeout: 60_000 });

  // Not shared: the title is what the branch keeps of the typed name.
  await startChange(orso, "Fix hero!");
  await chatCheckpoint(orso, "edit the notes");
  await page.reload();
  await openChangePanel(page);
  await page.getByTestId("changes-menu").click();
  const item = page.getByTestId("change-item");
  await expect(item).toContainText("Fix hero");
  await expect(item).not.toContainText("Fix hero!");
  await page.keyboard.press("Escape");

  // Shared, then renamed on GitHub: the next read shows the PR's title.
  await page.getByTestId("share-preview").click();
  await expectShared(page);
  expect(github.pullsPosts()).toHaveLength(1);
  github.renamePr(1, "Hero refresh");
  await page.reload();
  await openChangePanel(page);
  await page.getByTestId("changes-menu").click();
  await expect(item).toContainText("Hero refresh", { timeout: 30_000 });
});

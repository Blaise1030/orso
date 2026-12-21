import { startChange, chatCheckpoint } from "../../fixtures/daemon";
import { expect, expectShared, openChangePanel, openPrMenu, openedUrl, test } from "../../fixtures/orso";

test("writer marks a shared draft change ready for review", async ({ page, orso }) => {
  const { origin, token, projectId, github } = orso;
  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/p/${projectId}`);
  await expect(page.getByTestId("preview-panel")).toBeVisible({ timeout: 60_000 });

  await startChange(orso, "New post: Launch week");
  await page.reload();
  await expect(page.getByTestId("active-change")).toHaveText("Launch week");
  await chatCheckpoint(orso, "edit the notes");

  // Share → draft PR.
  await openChangePanel(page);
  await page.getByTestId("share-preview").click();
  await expectShared(page);
  const status = page.getByTestId("task-status");
  await expect(status).toHaveText("Preview shared", { timeout: 30_000 });
  await openPrMenu(page);

  const ready = page.getByTestId("ready-for-review");
  await expect(ready).toBeVisible();
  await ready.click();

  // The daemon marked the PR ready through GitHub's GraphQL API, by node id.
  await expect.poll(() => github.readyForReviewCalls()).toEqual(["PR_kwStub1"]);

  await expect(status).toHaveText("Waiting for review", { timeout: 30_000 });
  await openPrMenu(page);
  await expect(ready).toHaveCount(0);
  // No way back to draft once sent (drafts instead of tasks, F8.4).
  await expect(page.getByTestId("convert-to-draft")).toHaveCount(0);
  const open = page.getByTestId("pr-link");
  await expect(open).toHaveText("View on GitHub");
  expect(await openedUrl(page, open)).toBe("https://github.com/acme/site/pull/1");
});

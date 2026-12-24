import { startChange, chatCheckpoint } from "../../fixtures/daemon";
import { clickInTaskMenu, expect, expectShared, openChangePanel, openedUrl, openPrMenu, sharePreview, test } from "../../fixtures/orso";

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
  await sharePreview(page);
  await expectShared(page);
  const status = page.getByTestId("task-status");
  await expect(page.getByTestId("task-status-label")).toHaveText("Preview shared", { timeout: 30_000 });
  const ready = page.getByTestId("ready-for-review");
  await clickInTaskMenu(page, "ready-for-review");

  // The daemon marked the PR ready through GitHub's GraphQL API, by node id.
  await expect.poll(() => github.readyForReviewCalls()).toEqual(["PR_kwStub1"]);

  await expect(status).toHaveAttribute("data-state", "open", { timeout: 30_000 });
  await openPrMenu(page);
  await expect(ready).toHaveCount(0);
  // No way back to draft once sent (drafts instead of tasks, F8.4).
  await expect(page.getByTestId("convert-to-draft")).toHaveCount(0);
  const open = page.getByTestId("pr-link");
  await expect(open).toHaveText("View on GitHub");
  expect(await openedUrl(page, open)).toBe("https://github.com/acme/site/pull/1");
});

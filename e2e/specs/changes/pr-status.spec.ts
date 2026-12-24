import { startChange, chatCheckpoint } from "../../fixtures/daemon";
import { expect, expectShared, openChangePanel, openedUrl, openPrMenu, sharePreview, test } from "../../fixtures/orso";

test("task status shows the PR state, checks and deployed preview link", async ({
  page,
  orso,
}) => {
  const { origin, token, projectId, github } = orso;
  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/p/${projectId}`);
  await expect(page.getByTestId("preview-panel")).toBeVisible({ timeout: 60_000 });

  await startChange(orso, "New post: Launch week");
  await page.reload();
  await expect(page.getByTestId("active-change")).toHaveText("Launch week");
  await chatCheckpoint(orso, "edit the notes");

  // No PR yet: the status says Draft and nothing is shared.
  const status = page.getByTestId("task-status");
  await expect(status).toHaveAttribute("data-state", "unshared");

  // Draft PR, checks pending, nothing deployed.
  github.setPrStatus({ checkRuns: [{ status: "in_progress", conclusion: null }] });
  await openChangePanel(page);
  await sharePreview(page);
  await expectShared(page);

  await openPrMenu(page);
  await expect(status).toHaveAttribute("data-state", "draft");
  await expect(page.getByTestId("task-status-label")).toHaveText("Preview shared");
  await expect(page.getByTestId("task-checks")).toHaveText("Checks running");
  await expect(page.getByTestId("preview-deploy-link")).toHaveCount(0);
  await expect(page.getByTestId("preview-deploy-pending")).toBeVisible();
  await page.keyboard.press("Escape");

  // PR opened, checks green, preview deployed for the head SHA.
  github.setPrStatus({
    draft: false,
    checkRuns: [{ status: "completed", conclusion: "success" }],
    deployment: { environment_url: "https://content-launch-week.site.pages.dev" },
  });
  await page.reload();
  await expect(status).toHaveAttribute("data-state", "open", { timeout: 30_000 });
  await openPrMenu(page);
  await expect(page.getByTestId("task-checks")).toHaveText("Checks passing");
  expect(await openedUrl(page, page.getByTestId("preview-deploy-link"))).toBe(
    "https://content-launch-week.site.pages.dev",
  );

  // An approving review.
  github.setPrStatus({ reviews: [{ user: { login: "grace" }, state: "APPROVED" }] });
  await page.reload();
  await expect(page.getByTestId("task-status-label")).toHaveText("Greenlit", { timeout: 30_000 });
  await expect(status).toHaveAttribute("data-state", "approved");
});

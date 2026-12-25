import { startorso } from "../../fixtures/daemon";
import { expect, showTask, test as base } from "../../fixtures/orso";

/**
 * F3.1 and F3.4 (docs/specs/2026-12-13-managed-git.md): a project opened while orso's own git
 * downloads waits with "Downloading Git…" and opens on its own; a failed download offers Retry.
 */
const held = base.extend({
  orso: async ({}, use) => {
    const env = await startorso({ gitDownload: "held" });
    await use(env);
    await env.stop();
  },
});

const broken = base.extend({
  orso: async ({}, use) => {
    const env = await startorso({ gitDownload: "broken" });
    await use(env);
    await env.stop();
  },
});

held("a project opened while git downloads waits with progress, then opens on its own", async ({ page, orso }) => {
  const { origin, token, projectId } = orso;
  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/p/${projectId}`);

  const waiting = page.getByTestId("git-waiting");
  await expect(waiting).toContainText("Downloading Git…");
  await expect(waiting.getByRole("progressbar")).toBeVisible();
  // The archive is held halfway, so the progress events have moved the bar off 0%.
  await expect(waiting).toContainText(/[1-9]\d*%/);
  // F3.2: the controls that need git wait too.
  await showTask(page);
  await page.getByTestId("changes-menu").click();
  const newDraft = page.getByTestId("changes-menu-content").getByTestId("new-change");
  await expect(newDraft).toBeDisabled();
  await expect(newDraft).toContainText("Downloading Git…");

  orso.git.release();

  // No click: the project opens once runtime events say git is ready.
  await expect(page.getByTestId("preview-panel")).toBeVisible({ timeout: 60_000 });
  await expect(waiting).toBeHidden();
  await expect(newDraft).toBeEnabled();
  await expect(newDraft).toContainText("New draft");
});

broken("a failed git download shows the error and Retry, and Retry opens the project", async ({ page, orso }) => {
  const { origin, token, projectId } = orso;
  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/p/${projectId}`);

  const waiting = page.getByTestId("git-waiting");
  await expect(waiting).toContainText("We couldn't download Git");
  const retry = waiting.getByRole("button", { name: "Retry" });
  await expect(retry).toBeVisible();
  // The daemon doesn't try again on its own: the archive is asked for once until Retry.
  const downloads = orso.git.downloads();
  await page.waitForTimeout(3_000);
  expect(orso.git.downloads()).toBe(downloads);

  await retry.click();
  await expect.poll(() => orso.git.downloads()).toBe(downloads + 1);

  await expect(page.getByTestId("preview-panel")).toBeVisible({ timeout: 60_000 });
  await expect(waiting).toBeHidden();
});

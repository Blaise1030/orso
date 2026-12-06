import type { Page } from "@playwright/test";
import { expect, test } from "../../fixtures/orso";

async function chooseView(page: Page, name: "Desktop" | "Tablet" | "Mobile" | "Canvas") {
  await page.getByTestId("viewport-size").click();
  await page.getByRole("menuitemcheckbox", { name: new RegExp(`^${name}`) }).click();
}

test("the preview reopens on the view you left", async ({ page, orso }) => {
  const { origin, token, projectId } = orso;
  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/p/${projectId}`);
  await page.getByTestId("workspace-tab-preview").click();
  const viewport = page.getByTestId("viewport-size");
  await expect(viewport).toBeVisible({ timeout: 120_000 });

  await chooseView(page, "Tablet");
  await expect(viewport).toHaveAttribute("aria-label", /^Viewport: Tablet/);
  await page.reload();
  await page.getByTestId("workspace-tab-preview").click();
  await expect(viewport).toHaveAttribute("aria-label", /^Viewport: Tablet/, { timeout: 60_000 });

  await chooseView(page, "Canvas");
  await expect(viewport).toHaveAttribute("aria-label", "Viewport: Canvas");
  await page.reload();
  await page.getByTestId("workspace-tab-preview").click();
  await expect(viewport).toHaveAttribute("aria-label", "Viewport: Canvas", { timeout: 60_000 });

  await chooseView(page, "Mobile");
  await expect(viewport).toHaveAttribute("aria-label", /^Viewport: Mobile/);
  await page.reload();
  await page.getByTestId("workspace-tab-preview").click();
  await expect(viewport).toHaveAttribute("aria-label", /^Viewport: Mobile/, { timeout: 60_000 });
});

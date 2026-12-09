import { api } from "../../fixtures/daemon";
import { expect, test } from "../../fixtures/orso";

test("Plugins stays hidden until turned on in Settings, and stays on after a relaunch", async ({ page, orso }) => {
  const { origin, token, projectId } = orso;
  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/p/${projectId}/preview`);
  await expect(page.getByTestId("project-rail")).toBeVisible({ timeout: 60_000 });

  // Off by default: no tab, and a direct link lands on the first tab instead.
  await expect(page.getByTestId("workspace-tab-content")).toBeVisible();
  await expect(page.getByTestId("workspace-tab-plugins")).toHaveCount(0);
  await page.goto(`${origin}/p/${projectId}/plugins`);
  await expect(page).toHaveURL(new RegExp(`/p/${projectId}/preview$`));

  // Settings → Experimental turns it on.
  await page.goto(`${origin}/settings?tab=experimental`);
  const toggle = page.getByTestId("experimental-plugins");
  await expect(toggle).toHaveAttribute("aria-checked", "false");
  await toggle.click();
  await expect(toggle).toHaveAttribute("aria-checked", "true");
  await expect
    .poll(async () => (await (await api(origin, token, "GET", "/api/setup/features")).json()).enabled)
    .toEqual(["plugins"]);

  await page.goto(`${origin}/p/${projectId}/preview`);
  await page.getByTestId("workspace-tab-plugins").click();
  await expect(page).toHaveURL(new RegExp(`/p/${projectId}/plugins$`));

  // A relaunch is a new origin with empty local storage: the daemon's copy brings it back.
  await page.evaluate(() => localStorage.clear());
  await page.goto(`${origin}/p/${projectId}/preview`);
  await expect(page.getByTestId("workspace-tab-plugins")).toBeVisible({ timeout: 60_000 });
});

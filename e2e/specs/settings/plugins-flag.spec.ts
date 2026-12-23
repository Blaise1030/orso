import { api } from "../../fixtures/daemon";
import { expect, test } from "../../fixtures/orso";

test("Plugins stays hidden until turned on in Settings, and stays on after a relaunch", async ({ page, orso }) => {
  const { origin, token, projectId } = orso;
  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/p/${projectId}/preview`);
  await expect(page.getByTestId("project-rail")).toBeVisible({ timeout: 60_000 });

  // Off by default: no tab, and a direct link lands on the first tab instead.
  await page.getByTestId("rail-tabs").click();
  await expect(page.getByTestId("workspace-tab-content")).toBeVisible();
  await expect(page.getByTestId("workspace-tab-plugins")).toHaveCount(0);
  await page.goto(`${origin}/p/${projectId}/plugins`);
  await expect(page).toHaveURL(new RegExp(`/p/${projectId}/preview$`));

  // Settings → Experimental turns it on, and the tab is there at once: no reload in between
  // (Mod+, opens Settings inside the app, and Back returns to the project).
  await page.evaluate(() => ((window as unknown as { __sameLoad: boolean }).__sameLoad = true));
  await page.keyboard.press("ControlOrMeta+,");
  const toggle = page.getByTestId("experimental-plugins");
  await toggle.scrollIntoViewIfNeeded();
  await expect(toggle).toHaveAttribute("aria-checked", "false");
  await toggle.click();
  await expect(toggle).toHaveAttribute("aria-checked", "true");
  await page.goBack();
  await page.getByTestId("rail-tabs").click();
  await expect(page.getByTestId("workspace-tab-plugins")).toBeVisible();
  expect(await page.evaluate(() => (window as unknown as { __sameLoad?: boolean }).__sameLoad)).toBe(true);
  await expect
    .poll(async () => (await (await api(origin, token, "GET", "/api/setup/features")).json()).enabled)
    .toEqual(["plugins"]);

  await page.getByTestId("workspace-tab-plugins").click();
  await expect(page).toHaveURL(new RegExp(`/p/${projectId}/plugins$`));

  // A relaunch is a new origin with empty local storage: the daemon's copy brings it back.
  await page.evaluate(() => localStorage.clear());
  await page.goto(`${origin}/p/${projectId}/preview`);
  await page.getByTestId("rail-tabs").click({ timeout: 60_000 });
  await expect(page.getByTestId("workspace-tab-plugins")).toBeVisible({ timeout: 60_000 });

  // Turned off elsewhere (the daemon's copy) while this window still has it on: opening the
  // Plugins page lands on the first tab once the app reads the daemon's choice.
  await api(origin, token, "PUT", "/api/setup/features", { enabled: [] });
  await page.goto(`${origin}/p/${projectId}/plugins`);
  await expect(page).toHaveURL(new RegExp(`/p/${projectId}/preview$`), { timeout: 30_000 });
  await page.getByTestId("rail-tabs").click();
  await expect(page.getByTestId("workspace-tab-content")).toBeVisible();
  await expect(page.getByTestId("workspace-tab-plugins")).toHaveCount(0);
});

import { expect, test } from "../../fixtures/orso";

// ControlOrMeta is Playwright's "Mod": ⌘ on a Mac, Ctrl elsewhere, as the app reads it.
test("the existing shortcuts open settings, search settings, the palette and Projects", async ({ page, orso }) => {
  await page.goto(`${orso.origin}/?t=${orso.token}`);
  await expect(page.getByTestId("project-grid")).toBeVisible();

  await page.keyboard.press("ControlOrMeta+,");
  await expect(page).toHaveURL(/\/settings/);

  // Mod+F goes to the settings search box, with the page's focus on it, not to the browser's find.
  const search = page.getByTestId("app-settings-search");
  await expect(search).toBeVisible();
  await page.getByTestId("app-settings-back").focus();
  await page.keyboard.press("ControlOrMeta+f");
  await expect(search).toBeFocused();

  // Mod+K opens the palette even while the search box has focus.
  await page.keyboard.press("ControlOrMeta+k");
  await expect(page.getByTestId("command-palette")).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.getByTestId("command-palette")).toHaveCount(0);

  await page.keyboard.press("ControlOrMeta+Shift+o");
  await expect(page).not.toHaveURL(/\/settings/);
  await expect(page.getByTestId("project-grid")).toBeVisible();
});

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

  // Off the settings page nothing handles Mod+F, so the key is not cancelled and the browser's
  // find keeps working. A listener after the app's (bubble phase) sees whether it was cancelled.
  await page.evaluate(() => {
    const w = window as unknown as { __findCancelled: boolean[] };
    w.__findCancelled = [];
    window.addEventListener("keydown", (e) => {
      // Pressing the modifier is a keydown of its own; only the F key matters.
      if (e.key === "f") w.__findCancelled.push(e.defaultPrevented);
    });
  });
  await page.keyboard.press("ControlOrMeta+f");
  expect(await page.evaluate(() => (window as unknown as { __findCancelled: boolean[] }).__findCancelled)).toEqual([false]);
});

test("Mod+K opens the palette while the code editor has focus", async ({ page, orso }) => {
  await page.goto(`${orso.origin}/?t=${orso.token}`);
  await page.goto(`${orso.origin}/p/${orso.projectId}/settings`);
  // The YAML view is a CodeMirror editor, which handles keys itself and would swallow Mod+K.
  await page.getByTestId("settings-mode-code").click();
  await page.getByTestId("settings-input").click();
  await expect(page.getByTestId("settings-input")).toBeFocused();

  await page.keyboard.press("ControlOrMeta+k");
  await expect(page.getByTestId("command-palette")).toBeVisible();
});

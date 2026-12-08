import { expect, testWithOwnPrefs as test } from "../../fixtures/orso";

// ControlOrMeta is Playwright's "Mod": ⌘ on a Mac, Ctrl elsewhere, as the app reads it.
test("a designer rebinds New task, takes Mod+K for Projects, and resets everything", async ({ page, orso }) => {
  const { origin, token, projectId } = orso;
  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/settings?tab=keybindings`);
  await expect(page.getByTestId("keybindings-settings")).toBeVisible();

  const mac = await page.evaluate(() => /Mac|iPhone|iPad/.test(navigator.platform));
  const keys = mac
    ? { newTask: "⌘N", shiftK: "⇧⌘K", palette: "⌘K", projects: "⇧⌘O" }
    : { newTask: "Ctrl+N", shiftK: "Ctrl+Shift+K", palette: "Ctrl+K", projects: "Ctrl+Shift+O" };

  // F4.1: every action is listed with its binding; nothing to reset yet.
  await expect(page.getByTestId("keybinding-row-newTask")).toContainText("New task");
  await expect(page.getByTestId("keybinding-binding-newTask")).toHaveText(keys.newTask);
  await expect(page.getByTestId("keybinding-reset-newTask")).toBeDisabled();

  // F4.2: Change, press a new key, and it is the binding.
  await page.getByTestId("keybinding-change-newTask").click();
  await page.keyboard.press("ControlOrMeta+Shift+k");
  await expect(page.getByTestId("keybinding-binding-newTask")).toHaveText(keys.shiftK);
  await expect(page.getByTestId("keybinding-reset-newTask")).toBeEnabled();

  // It is saved in this browser, to be read back on the next load.
  expect(await page.evaluate(() => JSON.parse(localStorage.getItem("orso.keybindings") ?? "null"))).toEqual({
    newTask: "Mod+Shift+K",
  });

  // It works at once, and still does after a reload (read back from local storage).
  await page.goto(`${origin}/p/${projectId}/preview`);
  await expect(page.getByTestId("project-rail")).toBeVisible({ timeout: 60_000 });
  // The old key has no handler now, so the app leaves it uncancelled (a listener after the app's
  // sees it reach the page); the new key is taken by the app, which stops it, and opens the dialog.
  await page.evaluate(() => {
    const w = window as unknown as { __seen: Record<string, boolean[]> };
    w.__seen = { n: [], k: [] };
    window.addEventListener("keydown", (e) => {
      if (e.key === "n" || e.key === "k" || e.key === "K") w.__seen[e.key.toLowerCase()]!.push(e.defaultPrevented);
    });
  });
  await page.keyboard.press("ControlOrMeta+n");
  expect(await page.evaluate(() => (window as unknown as { __seen: Record<string, boolean[]> }).__seen.n)).toEqual([false]);
  await expect(page.getByRole("dialog", { name: "New task" })).toHaveCount(0);
  await page.keyboard.press("ControlOrMeta+Shift+k");
  await expect(page.getByRole("dialog", { name: "New task" })).toBeVisible();
  expect(await page.evaluate(() => (window as unknown as { __seen: Record<string, boolean[]> }).__seen.k)).toEqual([]);
  await page.keyboard.press("Escape");
  await expect(page.getByRole("dialog", { name: "New task" })).toHaveCount(0);

  // F4.5: Mod+K is the palette's; Settings names it and asks before taking it.
  await page.goto(`${origin}/settings?tab=keybindings`);
  await page.getByTestId("keybinding-change-projects").click();
  await page.keyboard.press("ControlOrMeta+k");
  await expect(page.getByTestId("keybinding-conflict")).toContainText("Command palette");
  await expect(page.getByTestId("keybinding-binding-projects")).toHaveText(keys.projects);
  await page.getByTestId("keybinding-replace").click();
  await expect(page.getByTestId("keybinding-binding-projects")).toHaveText(keys.palette);
  await expect(page.getByTestId("keybinding-binding-palette")).toHaveText("");

  // Projects now answers to Mod+K and the palette no longer opens.
  await page.keyboard.press("ControlOrMeta+k");
  await expect(page.getByTestId("project-grid")).toBeVisible();
  await expect(page.getByTestId("command-palette")).toHaveCount(0);

  // F4.7: Reset all asks nothing and puts every default back.
  await page.goto(`${origin}/settings?tab=keybindings`);
  await page.getByTestId("keybindings-reset-all").click();
  await expect(page.getByTestId("keybinding-binding-newTask")).toHaveText(keys.newTask);
  await expect(page.getByTestId("keybinding-binding-palette")).toHaveText(keys.palette);
  await expect(page.getByTestId("keybinding-binding-projects")).toHaveText(keys.projects);
  await page.keyboard.press("ControlOrMeta+Shift+o");
  await expect(page.getByTestId("project-grid")).toBeVisible();
  await page.goto(`${origin}/settings?tab=keybindings`);
  await page.keyboard.press("ControlOrMeta+k");
  await expect(page.getByTestId("command-palette")).toBeVisible();
});

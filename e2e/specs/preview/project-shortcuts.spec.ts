import { expect, test } from "../../fixtures/orso";

// ControlOrMeta is Playwright's "Mod": ⌘ on a Mac, Ctrl elsewhere, as the app reads it.
test("a project's tabs, New task, chat and Reviews switch from the keyboard", async ({ page, orso }) => {
  const { origin, token, projectId } = orso;
  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/p/${projectId}/preview`);
  await expect(page.getByTestId("project-rail")).toBeVisible({ timeout: 60_000 });

  // F2.1: Mod+2 is Content, in the rail's default order.
  await page.keyboard.press("ControlOrMeta+2");
  await expect(page).toHaveURL(/\/p\/[^/]+\/content/);

  // F2.2: Mod+N opens the New task dialog.
  await page.keyboard.press("ControlOrMeta+n");
  await expect(page.getByRole("dialog", { name: "New task" })).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.getByRole("dialog", { name: "New task" })).toHaveCount(0);

  // The header's New task button opens the same dialog.
  await page.getByTestId("header-new-task").click();
  await expect(page.getByRole("dialog", { name: "New task" })).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.getByRole("dialog", { name: "New task" })).toHaveCount(0);

  // F2.3: Mod+J hides the chat, then shows it again.
  await expect(page.getByTestId("agent-panel")).toBeVisible();
  await page.keyboard.press("ControlOrMeta+j");
  await expect(page.getByTestId("chat-toggle")).toHaveAttribute("aria-label", "Show chat");
  await expect(page.getByTestId("agent-panel")).not.toBeVisible();
  await page.keyboard.press("ControlOrMeta+j");
  await expect(page.getByTestId("chat-toggle")).toHaveAttribute("aria-label", "Hide chat");
  await expect(page.getByTestId("agent-panel")).toBeVisible();

  // F2.4: Mod+Shift+R switches to Reviews.
  await page.keyboard.press("ControlOrMeta+Shift+r");
  await expect(page).toHaveURL(/\/p\/[^/]+\/review/);

  // F2.6: in Reviews a "Go to" key changes nothing.
  await page.keyboard.press("ControlOrMeta+1");
  await expect(page).toHaveURL(/\/p\/[^/]+\/review/);
  await expect(page.getByTestId("workspace-tab-preview")).toHaveCount(0);

  // F2.2 in Reviews: the same dialog opens there too, though Reviews has no New task button.
  await page.keyboard.press("ControlOrMeta+n");
  await expect(page.getByRole("dialog", { name: "New task" })).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.getByRole("dialog", { name: "New task" })).toHaveCount(0);

  // F2.4 again: back to My work, on the tab it left.
  await page.keyboard.press("ControlOrMeta+Shift+r");
  await expect(page).toHaveURL(/\/p\/[^/]+\/content/);
});

test("project shortcuts do nothing on the Projects page or App settings", async ({ page, orso }) => {
  const { origin, token } = orso;
  await page.goto(`${origin}/?t=${token}`);
  await expect(page.getByTestId("project-grid")).toBeVisible();

  // F2.5: no project is open, so none of the project keys is handled (and none is cancelled, F1.7).
  await page.evaluate(() => {
    const w = window as unknown as { __cancelled: boolean[] };
    w.__cancelled = [];
    window.addEventListener("keydown", (e) => {
      if (["n", "j", "r", "1"].includes(e.key.toLowerCase())) w.__cancelled.push(e.defaultPrevented);
    });
  });
  const keys = ["ControlOrMeta+n", "ControlOrMeta+j", "ControlOrMeta+Shift+r", "ControlOrMeta+1"];
  for (const key of keys) await page.keyboard.press(key);
  await expect(page.getByRole("dialog", { name: "New task" })).toHaveCount(0);
  await expect(page.getByTestId("project-grid")).toBeVisible();
  await expect(page).toHaveURL(/\/(\?|$)/);

  // App settings is not a project either.
  await page.keyboard.press("ControlOrMeta+,");
  await expect(page.getByTestId("app-settings-search")).toBeVisible();
  const settingsUrl = page.url();
  for (const key of keys) await page.keyboard.press(key);
  await expect(page.getByRole("dialog", { name: "New task" })).toHaveCount(0);
  expect(page.url()).toBe(settingsUrl);
  // None of the eight presses was cancelled, so the browser keeps its own meaning for them.
  expect(await page.evaluate(() => (window as unknown as { __cancelled: boolean[] }).__cancelled)).toEqual(
    Array(8).fill(false),
  );
});

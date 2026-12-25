import { expect, test } from "../../fixtures/orso";

test("the tab menu and the palette show the key that runs the same thing", async ({ page, orso }) => {
  const { origin, token, projectId } = orso;
  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/p/${projectId}/preview`);
  await expect(page.getByTestId("project-rail")).toBeVisible({ timeout: 60_000 });

  // Mod is ⌘ on a Mac and Ctrl elsewhere, and the app writes the keys to match.
  const mac = await page.evaluate(() => /Mac|iPhone|iPad/.test(navigator.platform));
  const keys = mac
    ? { content: "⌘2", reviews: "⇧⌘R", chat: "⌘J", newTask: "⌘N" }
    : { content: "Ctrl+2", reviews: "Ctrl+Shift+R", chat: "Ctrl+J", newTask: "Ctrl+N" };

  // F3.1: each tab in the menu names its key; Content's is ⌘2 (Ctrl+2).
  await page.getByTestId("rail-tabs").click();
  await expect(page.getByTestId("workspace-tab-content")).toContainText("Content");
  await expect(page.getByTestId("workspace-tab-content").locator("kbd")).toHaveText(keys.content);

  // F3.1: the My work / Reviews switch and the chat toggle name their keys too.
  await expect(page.getByTestId("place-review")).toHaveAttribute("title", `Reviews (${keys.reviews})`);
  await page.keyboard.press("Escape");
  await expect(page.getByTestId("workspace-tab-content")).toHaveCount(0);
  await page.getByTestId("chat-toggle").hover();
  await expect(page.getByRole("tooltip")).toContainText(keys.chat);

  await page.keyboard.press("Escape");

  // F3.2: the palette's New draft row shows its key.
  await page.keyboard.press("ControlOrMeta+k");
  const row = page.getByTestId("command-action:new-change");
  await expect(row).toBeVisible();
  await expect(row.locator("kbd")).toHaveText(keys.newTask);
  // A row with no shortcut shows no key.
  await expect(page.getByTestId("command-action:get-latest")).toBeVisible();
  await expect(page.getByTestId("command-action:get-latest").locator("kbd")).toHaveCount(0);
});

import { expect, test } from "../../fixtures/orso";

test("a tab's tooltip and the palette show the key that runs the same thing", async ({ page, orso }) => {
  const { origin, token, projectId } = orso;
  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/p/${projectId}/preview`);
  await expect(page.getByTestId("project-rail")).toBeVisible({ timeout: 60_000 });

  // Mod is ⌘ on a Mac and Ctrl elsewhere, and the app writes the keys to match.
  const mac = await page.evaluate(() => /Mac|iPhone|iPad/.test(navigator.platform));
  const keys = mac
    ? { content: "⌘2", reviews: "⇧⌘R", chat: "⌘J", newTask: "⌘N" }
    : { content: "Ctrl+2", reviews: "Ctrl+Shift+R", chat: "Ctrl+J", newTask: "Ctrl+N" };

  // F3.1: Preview is the active tab, so Content is one with a tooltip; it shows ⌘2 (Ctrl+2).
  await page.getByTestId("workspace-tab-content").hover();
  await expect(page.getByRole("tooltip")).toContainText("Content");
  await expect(page.getByRole("tooltip")).toContainText(keys.content);

  // F3.1: the My work / Reviews switch and the chat toggle name their keys too.
  await expect(page.getByTestId("place-review")).toHaveAttribute("title", `Reviews (${keys.reviews})`);
  // Dismiss the tab's tooltip first, so the next one opens on its own.
  await page.keyboard.press("Escape");
  await expect(page.getByRole("tooltip")).toHaveCount(0);
  await page.getByTestId("chat-toggle").hover();
  await expect(page.getByRole("tooltip")).toContainText(keys.chat);

  // F3.1: the New task button, shown here because no task is open, names its key.
  await page.keyboard.press("Escape");
  await expect(page.getByRole("tooltip")).toHaveCount(0);
  await page.getByTestId("header-new-task").hover();
  await expect(page.getByRole("tooltip")).toContainText(keys.newTask);
  await page.keyboard.press("Escape");

  // F3.2: the palette's New task row shows its key.
  await page.keyboard.press("ControlOrMeta+k");
  const row = page.getByTestId("command-action:new-change");
  await expect(row).toBeVisible();
  await expect(row.locator("kbd")).toHaveText(keys.newTask);
  // A row with no shortcut shows no key.
  await expect(page.getByTestId("command-action:get-latest")).toBeVisible();
  await expect(page.getByTestId("command-action:get-latest").locator("kbd")).toHaveCount(0);
});

import { expect, openTab, test } from "../../fixtures/orso";

test("the docked chat keeps resizing when the cursor crosses into the preview", async ({ page, orso, templateProject }) => {
  const { origin, token } = orso;
  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/p/${templateProject.id}`);
  await openTab(page, "preview");
  await expect(page.frameLocator("[data-testid='preview-frame']").locator("h1").first()).toBeVisible({ timeout: 120_000 });
  const chat = page.locator("[data-shell-chat]");
  const left = async () => (await chat.boundingBox())!.x;

  const start = await left();
  await page.mouse.move(start, 400);
  await page.mouse.down();
  // One jump, as a fast drag: the next pointer event lands well inside the frame.
  await page.mouse.move(start - 150, 400);
  await page.mouse.move(start - 200, 400);
  await page.mouse.up();
  await expect.poll(left).toBeLessThan(start - 180);
  // Dragging across the page selects none of its text.
  expect(await page.evaluate(() => getSelection()?.toString() ?? "")).toBe("");
});

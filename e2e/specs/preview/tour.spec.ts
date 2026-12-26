import { startChange } from "../../fixtures/daemon";
import { expect, openTab, test } from "../../fixtures/orso";

test("Show me around walks through the work step by step, from any tab", async ({ page, orso }) => {
  await startChange(orso, "Learn the app");
  await page.goto(`${orso.origin}/?t=${orso.token}`);
  await page.goto(`${orso.origin}/p/${orso.projectId}`);
  await expect(page.getByTestId("active-change")).toHaveText("Learn the app", { timeout: 60_000 });
  await openTab(page, "content");

  await page.keyboard.press("ControlOrMeta+k");
  await page.getByTestId("command-palette-input").fill("show me");
  await page.getByTestId("command-action:tour").click();

  const card = page.getByTestId("coach-mark");
  const titles = [
    "Choose what to work on",
    "Go to a page",
    "Your edits go on a draft",
    "Ask for a change",
    "Point at what you mean",
    "Send it for review, then publish",
    "Review other people's drafts",
    "That's the tour",
  ];
  for (const [i, title] of titles.entries()) {
    await expect(card).toContainText(`${i + 1} of ${titles.length}`);
    await expect(card).toContainText(title);
    await expect(card).toBeInViewport({ ratio: 1 });
    await page.getByTestId("coach-next").click();
  }
  await expect(card).toHaveCount(0);
});

test("App settings can show the tour again the next time a project opens, once", async ({ page, orso }) => {
  await page.goto(`${orso.origin}/?t=${orso.token}`);
  await page.goto(`${orso.origin}/settings?tab=about`);
  const flag = page.getByTestId("about-tour");
  // New here, so it is on already: off and on again saves both ways.
  await expect(flag).toBeChecked();
  await flag.click();
  await expect(flag).not.toBeChecked();
  await flag.click();
  await expect(flag).toBeChecked();

  await page.getByTestId("app-settings-back").click();
  await page.getByRole("link", { name: "Open site" }).click();
  await expect(page.getByTestId("coach-mark")).toContainText("Choose what to work on", { timeout: 60_000 });
  await page.getByTestId("coach-skip").click();

  await page.goto(`${orso.origin}/settings?tab=about`);
  await expect(flag).not.toBeChecked();
});

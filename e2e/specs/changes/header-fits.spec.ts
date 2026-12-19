import { chatCheckpoint, startChange } from "../../fixtures/daemon";
import { expect, test } from "../../fixtures/orso";

// The project header (mode, task picker, tabs, then share / changes / status / chat) never draws
// one control over another, however narrow the window: it drops labels to icons instead.
test("the project header fits without overlap at every width", async ({ page, orso }) => {
  const { origin, token, projectId } = orso;
  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/p/${projectId}`);
  await expect(page.getByTestId("preview-panel")).toBeVisible({ timeout: 60_000 });
  await startChange(orso, "New post: Launch week");
  await page.reload();
  await expect(page.getByTestId("active-change")).toHaveText("Launch week");
  // An edit, so Share preview shows: the widest the header gets. Wide enough to show it as a button.
  await chatCheckpoint(orso, "edit the notes");
  await page.setViewportSize({ width: 1600, height: 800 });
  await expect(page.getByTestId("share-preview")).toBeVisible({ timeout: 30_000 });

  // Which fold each width ended on: full buttons, icon-only buttons, or the menu.
  const folds = new Set<string>();
  for (const width of [1600, 1440, 1280, 1100, 1000, 900, 800, 720, 600]) {
    await page.setViewportSize({ width, height: 800 });
    // Every button in the rail: none may overlap another, or reach past the rail.
    await expect
      .poll(
        () =>
          page.evaluate(() => {
            const rail = document.querySelector('[data-testid="project-rail"]')!.getBoundingClientRect();
            const boxes = [...document.querySelectorAll('[data-testid="project-rail"] button, [data-testid="project-rail"] a')]
              .map((el) => ({ el, r: el.getBoundingClientRect() }))
              .filter(({ r }) => r.width > 0 && r.height > 0);
            const clash: string[] = [];
            if (rail.left < -1 || rail.right > innerWidth + 1) clash.push("the rail leaves the window");
            for (const { el, r } of boxes) {
              if (r.left < rail.left - 1 || r.right > rail.right + 1) clash.push(`${el.textContent?.trim() || el.getAttribute("aria-label")} leaves the rail`);
            }
            for (let i = 0; i < boxes.length; i++) {
              for (let j = i + 1; j < boxes.length; j++) {
                const a = boxes[i], b = boxes[j];
                if (a.el.contains(b.el) || b.el.contains(a.el)) continue;
                // A 1px seam is how grouped buttons share a border.
                const x = Math.min(a.r.right, b.r.right) - Math.max(a.r.left, b.r.left);
                const y = Math.min(a.r.bottom, b.r.bottom) - Math.max(a.r.top, b.r.top);
                if (x > 1.5 && y > 1.5) {
                  const name = (e: Element) => e.getAttribute("aria-label") || e.textContent?.trim() || e.tagName;
                  clash.push(`${name(a.el)} overlaps ${name(b.el)}`);
                }
              }
            }
            return clash;
          }),
        { message: `header at ${width}px` },
      )
      .toEqual([]);
    const share = page.getByTestId("share-preview");
    folds.add(!(await share.isVisible()) ? "menu" : (await share.innerText()).trim() ? "full" : "icons");
  }
  // On the way down it passes through each fold: full buttons, icon-only buttons, then the menu.
  // (Read as each width settles, so not in order: other labels hiding can free room again.)
  expect([...folds].sort()).toEqual(["full", "icons", "menu"]);

  // With room, Share and Changes are buttons; short of room, they fold into one menu.
  await page.setViewportSize({ width: 1600, height: 800 });
  await expect(page.getByTestId("share-preview")).toBeVisible();
  await expect(page.getByTestId("task-more")).toBeHidden();
  await page.setViewportSize({ width: 720, height: 800 });
  await expect(page.getByTestId("task-more")).toBeVisible();
  await expect(page.getByTestId("share-preview")).toBeHidden();
  await page.getByTestId("task-more").click();
  const menu = page.getByRole("menu");
  await expect(menu.getByRole("menuitem", { name: /Share preview/ })).toBeVisible();
  await expect(menu.getByRole("menuitem", { name: /Changes/ })).toBeVisible();
  await menu.getByRole("menuitem", { name: /Changes/ }).click();
  // The same place the Changes button goes: the task's Changes page.
  await expect(page).toHaveURL(/\/changes/);
});

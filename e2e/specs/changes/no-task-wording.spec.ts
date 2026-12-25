import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import type { Page } from "@playwright/test";

import { startChange } from "../../fixtures/daemon";
import { expect, openPrMenu, openTab, openTaskMenu, openTasks, sharePreview, expectShared, test, unfold } from "../../fixtures/orso";

const ORSO_YML = `content:
  - name: posts
    label: Posts
    type: collection
    path: content/posts
    pattern: "*.md"
    kind: markdown
    fields:
      - name: title
        type: string
      - name: status
        type: enum
        values: [published, draft]
    view:
      fields: [title, status]
`;

function git(cwd: string, args: string[]) {
  execFileSync("git", ["-c", "user.name=E2E", "-c", "user.email=e2e@example.com", "-c", "commit.gpgsign=false", ...args], { cwd, stdio: "pipe" });
}

/** Neither the text nor a name read out or shown on hover says "task". */
async function expectNoTask(page: Page) {
  await expect(page.getByText(/\btasks?\b/i)).toHaveCount(0);
  const names = await page.locator("[aria-label], [title], [placeholder]").evaluateAll((els) =>
    els.flatMap((el) => ["aria-label", "title", "placeholder"].map((a) => el.getAttribute(a) ?? "")));
  expect(names.filter((n) => /\btasks?\b/i.test(n))).toEqual([]);
}

// F8.1, F8.5 (#574).
test("nothing a writer opens says task, and a draft post keeps its Draft badge", async ({ page, orso }) => {
  const { origin, token, projectId, projectDir } = orso;
  fs.writeFileSync(path.join(projectDir, "orso.yml"), ORSO_YML);
  fs.mkdirSync(path.join(projectDir, "content/posts"), { recursive: true });
  fs.writeFileSync(path.join(projectDir, "content/posts/half.md"), "---\ntitle: Half written\nstatus: draft\n---\n\nHi.\n");
  fs.writeFileSync(path.join(projectDir, "content/posts/out.md"), "---\ntitle: Out now\nstatus: published\n---\n\nHi.\n");
  git(projectDir, ["add", "-A"]);
  git(projectDir, ["commit", "-q", "-m", "Add posts"]);
  git(projectDir, ["push", "-q", "origin", "main"]);

  // The live site: the project page, then the switcher with no drafts.
  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/p/${projectId}`);
  await expect(page.getByTestId("active-change")).toHaveText("main", { timeout: 60_000 });
  await expectNoTask(page);
  await openTasks(page);
  await expect(page.getByTestId("changes-menu-content")).toContainText("No open drafts");
  await expectNoTask(page);

  // On a draft: the status menu before and after sharing, and the switcher.
  await startChange(orso, "Launch week");
  fs.writeFileSync(path.join(projectDir, "launch.txt"), "soon\n");
  git(projectDir, ["add", "-A"]);
  git(projectDir, ["commit", "-q", "-m", "Launch"]);
  await page.reload();
  await expect(page.getByTestId("active-change")).toHaveText("Launch week", { timeout: 60_000 });
  await openTaskMenu(page);
  await expect(page.getByRole("menu")).toContainText("Switch draft…");
  await expectNoTask(page);
  await page.keyboard.press("Escape");
  await sharePreview(page);
  await expectShared(page);
  await openPrMenu(page);
  await expect(page.getByRole("menu")).toContainText("Switch draft…");
  await expectNoTask(page);
  await page.keyboard.press("Escape");
  await openTasks(page);
  await expect(page.locator('[data-testid="change-item"]')).toContainText("Launch week");
  await expectNoTask(page);
  await page.keyboard.press("Escape");

  // The palette and its list of drafts.
  await page.keyboard.press("ControlOrMeta+k");
  await expect(page.getByTestId("command-action:switch-change")).toBeVisible();
  await expectNoTask(page);
  await page.getByTestId("command-action:switch-change").click();
  await expect(page.getByTestId("command-change:content/launch-week")).toBeVisible();
  await expectNoTask(page);
  await page.keyboard.press("Escape");

  // Every step of the tour.
  await page.keyboard.press("ControlOrMeta+k");
  await page.getByTestId("command-palette-input").fill("show me");
  await page.getByTestId("command-action:tour").click();
  const card = page.getByTestId("coach-mark");
  for (let step = 1; step <= 8; step++) {
    await expect(card).toContainText(`${step} of 8`);
    await expectNoTask(page);
    await page.getByTestId("coach-next").click();
  }
  await expect(card).toHaveCount(0);

  // The posts list: the post's own status is still called Draft.
  await openTab(page, "content");
  await unfold(page.locator('[data-collection-name="posts"]'));
  await expect(page.locator('[data-entry-id="half"]').getByText("Draft", { exact: true })).toBeVisible();
  await expect(page.locator('[data-entry-id="out"]').getByText("Draft", { exact: true })).toHaveCount(0);
  await expectNoTask(page);

  // The keyboard shortcuts list.
  await page.goto(`${origin}/settings?tab=keybindings`);
  await expect(page.getByText("New draft", { exact: true })).toBeVisible();
  await expectNoTask(page);
});

import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import type { Page } from "@playwright/test";

import { clickInTaskMenu, expect, openTab, openTasks, test, unfold } from "../../fixtures/orso";

function git(cwd: string, ...args: string[]): string {
  return execFileSync(
    "git",
    ["-c", "user.name=E2E", "-c", "user.email=e2e@example.com", "-c", "commit.gpgsign=false", ...args],
    { cwd, encoding: "utf8" },
  ).trim();
}

const ORSO_YML = `content:
  - name: notes
    label: Notes
    type: collection
    path: content/notes
    pattern: "*.md"
    kind: markdown
    fields:
      - name: title
        type: string
`;

/** The draft's row in the switcher, which is opened first. */
async function draftRow(page: Page, branch: string) {
  await openTasks(page);
  return page.locator(`[data-testid="change-item"][data-branch="${branch}"]`);
}

// F4.3, F4.4: a new draft takes the name of the entry first saved on it; a rename replaces it everywhere.
test("New draft is named by its first save, and a rename shows in the switcher and the pull request title", async ({ page, orso }) => {
  const { origin, token, projectId, projectDir } = orso;
  fs.writeFileSync(path.join(projectDir, "orso.yml"), ORSO_YML);
  fs.mkdirSync(path.join(projectDir, "content/notes"), { recursive: true });
  fs.writeFileSync(path.join(projectDir, "content/notes/hello.md"), "---\ntitle: Hello\n---\n\nHi.\n");
  git(projectDir, "add", "-A");
  git(projectDir, "commit", "-q", "-m", "Add notes");
  git(projectDir, "push", "-q", "origin", "main");

  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/p/${projectId}`);
  await expect(page.getByTestId("active-change")).toHaveText("main", { timeout: 60_000 });
  await openTab(page, "content");
  await page.keyboard.press("ControlOrMeta+n");
  await expect(page.getByTestId("active-change")).toHaveText("New draft", { timeout: 30_000 });

  // The first save names it; the branch keeps its name.
  await unfold(page.locator('[data-collection-name="notes"]'));
  await page.getByTestId("content-new-entry").click();
  await page.getByTestId("field-title").fill("Introducing orso");
  await page.getByTestId("content-save").click();
  await expect(page.getByTestId("active-change")).toHaveText("Introducing orso", { timeout: 30_000 });
  expect(git(projectDir, "branch", "--show-current")).toBe("content/new-draft");

  // The writer's own name, set from the switcher.
  let row = await draftRow(page, "content/new-draft");
  await expect(row).toContainText("Introducing orso");
  await row.getByTestId("change-rename").click();
  await expect(page.getByTestId("rename-draft-input")).toHaveValue("Introducing orso");
  await page.getByTestId("rename-draft-input").fill("Launch post");
  await page.getByTestId("rename-draft-submit").click();
  await expect(page.getByTestId("active-change")).toHaveText("Launch post");
  row = await draftRow(page, "content/new-draft");
  await expect(row).toContainText("Launch post");
  await page.keyboard.press("Escape");
  await clickInTaskMenu(page, "ready-for-review");
  await expect(page.getByTestId("pr-title-input")).toHaveValue("Launch post");

  await page.reload();
  await expect(page.getByTestId("active-change")).toHaveText("Launch post", { timeout: 60_000 });
  row = await draftRow(page, "content/new-draft");
  await expect(row).toContainText("Launch post");
  await page.keyboard.press("Escape");
  expect(git(projectDir, "branch", "--show-current")).toBe("content/new-draft");

  await clickInTaskMenu(page, "ready-for-review");
  await expect(page.getByTestId("pr-title-input")).toHaveValue("Launch post");
});

// F4.3, F4.2: from the assistant, the save is the end of a turn that edited files.
test("New draft is named after the chat message whose edits are saved first", async ({ page, orso }) => {
  await page.goto(`${orso.origin}/?t=${orso.token}`);
  await page.goto(`${orso.origin}/p/${orso.projectId}`);
  await expect(page.getByTestId("active-change")).toHaveText("main", { timeout: 60_000 });
  await page.keyboard.press("ControlOrMeta+n");
  await expect(page.getByTestId("active-change")).toHaveText("New draft", { timeout: 30_000 });

  await page.getByTestId("chat-agent").click();
  await page.locator("[data-testid='chat-model-item'][data-provider='cursor']").first().click();
  await page.getByTestId("chat-input").fill("Make the homepage hero shorter and punchier please");
  await page.getByTestId("chat-send").click();
  await expect(page.getByTestId("active-change")).toHaveText("Make the homepage hero shorter and…", { timeout: 60_000 });
  expect(git(orso.projectDir, "branch", "--show-current")).toBe("content/new-draft");
});

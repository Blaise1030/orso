import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import type { Page } from "@playwright/test";

import { startChange } from "../../fixtures/daemon";
import { expect, test } from "../../fixtures/orso";

function git(cwd: string, args: string[]): string {
  return execFileSync("git", args, { cwd, encoding: "utf8" }).trim();
}

/** Commit `files` (path → contents) on the project's current branch, as a developer would. */
function commitFiles(dir: string, files: Record<string, string>, message: string) {
  for (const [file, contents] of Object.entries(files)) {
    fs.mkdirSync(path.dirname(path.join(dir, file)), { recursive: true });
    fs.writeFileSync(path.join(dir, file), contents);
  }
  git(dir, ["add", "-A"]);
  git(dir, ["-c", "user.name=Dev", "-c", "user.email=dev@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", message]);
}

const collectionRow = (page: Page, name: string) => page.locator(`[data-collection-name="${name}"]`);
const entryRow = (page: Page, id: string) => page.locator(`[data-entry-id="${id}"]`);

async function openEntry(page: Page, collection: string, id: string) {
  await page.getByTestId("workspace-tab-content").click();
  await expect(page.getByTestId("content-panel")).toBeVisible();
  await expect(collectionRow(page, collection)).toBeVisible({ timeout: 60_000 });
  await collectionRow(page, collection).click();
  await expect(page.getByTestId("content-entry-list")).toBeVisible();
  await entryRow(page, id).click();
}

async function saveAndExpect(page: Page, status: number) {
  const response = page.waitForResponse(
    (r) => r.url().includes("/api/content/entry") && r.request().method() === "PUT",
  );
  await page.getByTestId("content-save").click();
  expect((await response).status()).toBe(status);
}

test.describe("text and code", () => {
  const ORSO_YML = `content:
  - name: notes
    type: collection
    path: src/content/notes
    pattern: "*.md"
    kind: markdown
    fields:
      - { name: title, type: string }
      - { name: summary, type: text }
      - { name: css, type: code, language: css }
      - { name: script, type: code, options: { format: javascript } }
      - { name: body, type: rich-text }
`;
  const ENTRY = `---
title: Hello
summary: First line
css: "a { color: red; }"
script: "const answer = 42;"
---
Body
`;
  const ENTRY_PATH = "src/content/notes/hello.md";

  test("author writes several lines in a text field and edits highlighted code", async ({ page, orso }) => {
    const { origin, token, projectId, projectDir } = orso;
    const { branch } = await startChange(orso, "Notes copy");
    expect(git(projectDir, ["branch", "--show-current"])).toBe(branch);
    commitFiles(projectDir, { "orso.yml": ORSO_YML, [ENTRY_PATH]: ENTRY }, "Add notes collection");

    await page.goto(`${origin}/?t=${token}`);
    await page.goto(`${origin}/p/${projectId}`);
    await expect(page.getByTestId("active-change")).toHaveText("Notes copy", { timeout: 60_000 });
    await openEntry(page, "notes", "hello");

    // A text field is a multi-line box: Enter adds a line instead of submitting.
    const summary = page.getByTestId("field-summary");
    await expect(summary).toHaveValue("First line");
    expect(await summary.evaluate((el) => el.tagName)).toBe("TEXTAREA");
    await summary.click();
    await summary.press("End");
    await summary.press("Enter");
    await summary.pressSequentially("Second line");
    await expect(summary).toHaveValue("First line\nSecond line");

    // A code field is a highlighted code editor in the language it names.
    const css = page.getByTestId("field-css");
    await expect(css.locator(".cm-content")).toContainText("a { color: red; }");
    await expect(css.locator(".tok-propertyName", { hasText: "color" })).toBeVisible();
    // options.format (Pages CMS spelling) picks the language too.
    const script = page.getByTestId("field-script");
    await expect(script.locator(".tok-keyword", { hasText: "const" })).toBeVisible();

    // Code edits go back into the entry.
    await css.locator(".cm-content").click();
    await page.keyboard.press("ControlOrMeta+End");
    await page.keyboard.press("Enter");
    await page.keyboard.type("b { margin: 0; }");
    await expect(css.locator(".tok-propertyName", { hasText: "margin" })).toBeVisible();

    await saveAndExpect(page, 200);
    await expect(page.getByTestId("content-unsaved")).toHaveCount(0);
    await expect(page.getByTestId("content-save-error")).toHaveCount(0);

    // Saved on the change branch: the summary keeps its newline, the code keeps both rules.
    const saved = git(projectDir, ["show", `${branch}:${ENTRY_PATH}`]);
    expect(saved).toContain("Second line");
    expect(saved).toContain("margin: 0;");

    // Reopened from disk, the values read back exactly as typed.
    await page.reload();
    await openEntry(page, "notes", "hello");
    await expect(page.getByTestId("field-summary")).toHaveValue("First line\nSecond line");
    await expect(page.getByTestId("field-css").locator(".cm-line")).toHaveText(["a { color: red; }", "b { margin: 0; }"]);
  });
});

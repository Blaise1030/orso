import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import type { Page } from "@playwright/test";

import { startChange } from "../../fixtures/daemon";
import { expect, test } from "../../fixtures/orso";

function git(cwd: string, args: string[]): string {
  return execFileSync("git", ["-c", "user.name=E2E", "-c", "user.email=e2e@example.com", "-c", "commit.gpgsign=false", ...args], {
    cwd,
    encoding: "utf8",
  }).trim();
}

/** Publish `files` with `orso.yml` on main and start a change, so saves land on its branch. */
async function seed(
  env: { origin: string; token: string; projectId: string; projectDir: string },
  orsoYml: string,
  files: Record<string, string>,
) {
  fs.writeFileSync(path.join(env.projectDir, "orso.yml"), orsoYml);
  for (const [rel, text] of Object.entries(files)) {
    fs.mkdirSync(path.dirname(path.join(env.projectDir, rel)), { recursive: true });
    fs.writeFileSync(path.join(env.projectDir, rel), text);
  }
  git(env.projectDir, ["add", "-A"]);
  git(env.projectDir, ["commit", "-q", "-m", "Add content"]);
  // Changes branch from the live site, so publish the collection there first.
  git(env.projectDir, ["push", "-q", "origin", "main"]);
  await startChange(env, "Field types");
}

async function openEntry(page: Page, env: { origin: string; token: string; projectId: string }, collection: string, entry: string) {
  await page.goto(`${env.origin}/?t=${env.token}`);
  await page.goto(`${env.origin}/p/${env.projectId}`);
  await page.getByTestId("workspace-tab-content").click();
  await expect(page.getByTestId("content-panel")).toBeVisible();
  const node = page.locator(`[data-collection-name="${collection}"]`);
  await expect(node).toBeVisible({ timeout: 60_000 });
  await node.click();
  await page.locator(`[data-entry-id="${entry}"]`).click();
}

test.describe("lists and options", () => {
  const ENTRY = "content/pages/about.md";

  /** Pages CMS spellings: `list: {min, max, collapsible}` and `options: {values, multiple}`. */
  const ORSO_YML = `content:
  - name: pages
    label: Pages
    type: collection
    path: content/pages
    pattern: "*.md"
    kind: markdown
    fields:
      - name: title
        type: string
      - name: faq
        label: FAQ
        type: object
        list:
          min: 1
          max: 3
          collapsible:
            collapsed: true
            summary: "{index}. {fields.question}"
        fields:
          - name: question
            type: string
          - name: answer
            type: string
      - name: tags
        type: select
        required: false
        options:
          values: [news, guide, release]
          multiple: true
`;

  const ABOUT = `---
title: About
faq:
  - question: Question
    answer: Answer
---
About us.
`;

  test("an object list keeps within min and max, shows summaries and reorders; a multiple select saves a list", async ({ page, orso }) => {
    await seed(orso, ORSO_YML, { [ENTRY]: ABOUT });
    await openEntry(page, orso, "pages", "about");
    await expect(page.getByTestId("field-title")).toHaveValue("About");
    const file = path.join(orso.projectDir, ENTRY);

    // Collapsed items show the summary, not their fields.
    await expect(page.getByTestId("field-faq-summary-0")).toHaveText("1. Question");
    await expect(page.getByTestId("field-faq.0.question")).toBeHidden();

    // `min: 1`: the last item can't be removed.
    await expect(page.getByTestId("field-faq-remove-0")).toBeDisabled();

    // New items open for editing; `max: 3`: no fourth.
    await page.getByTestId("field-faq-add").click();
    await page.getByTestId("field-faq.1.question").fill("Second");
    await page.getByTestId("field-faq.1.answer").fill("Two");
    await page.getByTestId("field-faq-add").click();
    await page.getByTestId("field-faq.2.question").fill("Third");
    await page.getByTestId("field-faq.2.answer").fill("Three");
    await expect(page.getByTestId("field-faq-item")).toHaveCount(3);
    await expect(page.getByTestId("field-faq-add")).toBeDisabled();
    await expect(page.getByTestId("field-faq-remove-0")).toBeEnabled();

    // Drag the third item to the top.
    await page.getByTestId("field-faq-handle-2").dragTo(page.getByTestId("field-faq-summary-0"));
    await expect(page.getByTestId("field-faq-summary-0")).toHaveText("1. Third");
    await expect(page.getByTestId("field-faq-summary-1")).toHaveText("2. Question");
    await expect(page.getByTestId("field-faq-summary-2")).toHaveText("3. Second");

    // `options.multiple`: pick two tags.
    await page.getByTestId("field-tags").click();
    await page.getByRole("option", { name: "news" }).click();
    await page.getByRole("option", { name: "guide" }).click();
    await page.keyboard.press("Escape");

    const response = page.waitForResponse((r) => r.url().includes("/api/content/entry") && r.request().method() === "PUT");
    await page.getByTestId("content-save").click();
    const saved = await response;
    expect(saved.status()).toBe(200);
    // The entry as the daemon parsed it back from the file it wrote.
    const { fields } = (await saved.json()) as { fields: Record<string, unknown> };
    expect(fields.faq).toEqual([
      { question: "Third", answer: "Three" },
      { question: "Question", answer: "Answer" },
      { question: "Second", answer: "Two" },
    ]);
    expect(fields.tags).toEqual(["news", "guide"]);
    await expect.poll(() => fs.readFileSync(file, "utf8")).toContain("Third");
  });
});

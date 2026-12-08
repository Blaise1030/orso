import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import type { Page } from "@playwright/test";

import { api, startChange } from "../../fixtures/daemon";
import { expect, notifications, test } from "../../fixtures/orso";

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

async function openInPanel(page: Page, collection: string, id: string) {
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
    // Opening the card shows its fields; closing it again keeps the summary.
    await page.getByTestId("field-faq-summary-0").click();
    await expect(page.getByTestId("field-faq.0.question")).toHaveValue("Question");
    await page.getByTestId("field-faq-summary-0").click();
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
    await expect.poll(() => fs.readFileSync(file, "utf8")).toContain("Third");
    // Read the file back through the daemon's parser, separately from the save's reply.
    const read = await api(orso.origin, orso.token, "GET", `/api/content/entry?project=${orso.projectId}&collection=pages&id=about`);
    const { fields } = (await read.json()) as { fields: Record<string, unknown> };
    expect(fields.faq).toEqual([
      { question: "Third", answer: "Three" },
      { question: "Question", answer: "Answer" },
      { question: "Second", answer: "Two" },
    ]);
    expect(fields.tags).toEqual(["news", "guide"]);
  });
});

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
    await openInPanel(page, "notes", "hello");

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
    await expect(notifications(page)).not.toContainText("Couldn't save the page");

    // Saved on the change branch: the summary keeps its newline, the code keeps both rules.
    const saved = git(projectDir, ["show", `${branch}:${ENTRY_PATH}`]);
    expect(saved).toContain("Second line");
    expect(saved).toContain("margin: 0;");

    // Reopened from disk, the values read back exactly as typed.
    await page.reload();
    await openInPanel(page, "notes", "hello");
    await expect(page.getByTestId("field-summary")).toHaveValue("First line\nSecond line");
    await expect(page.getByTestId("field-css").locator(".cm-line")).toHaveText(["a { color: red; }", "b { margin: 0; }"]);
  });
});

test.describe("union and color", () => {
  const ENTRY = "content/posts/launch.md";

  /** A union with two variants (Pages CMS `blocks` shape) and a colour field. */
  const ORSO_YML = `content:
  - name: posts
    type: collection
    path: content/posts
    pattern: "*.md"
    kind: markdown
    fields:
      - { name: title, type: string }
      - name: hero
        type: union
        blocks:
          - name: image
            fields:
              - { name: src, type: string }
              - { name: alt, type: string }
          - name: video
            fields:
              - { name: url, type: string }
      - { name: accent, type: color }
`;

  const LAUNCH = `---
title: Launch
hero:
  type: image
  src: /cover.png
  alt: Cover
accent: "#000000"
---
Launch day.
`;

  test("author picks a union variant and edits its fields, and picks a colour", async ({ page, orso }) => {
    await seed(orso, ORSO_YML, { [ENTRY]: LAUNCH });
    await openEntry(page, orso, "posts", "launch");
    await expect(page.getByTestId("field-title")).toHaveValue("Launch");

    // The saved variant's fields are shown.
    await expect(page.getByTestId("field-hero.src")).toHaveValue("/cover.png");

    // Switching variant shows only the new variant's fields.
    await page.getByTestId("field-hero").click();
    await page.getByRole("option", { name: "video" }).click();
    await expect(page.getByTestId("field-hero.src")).toHaveCount(0);
    await page.getByTestId("field-hero.url").fill("https://example.com/launch.mp4");

    // The colour picker writes `#rrggbb`.
    await page.getByTestId("field-accent-picker").fill("#ff8800");
    await expect(page.getByTestId("field-accent")).toHaveValue("#ff8800");

    await saveAndExpect(page, 200);
    // On disk: the new variant only, nothing of the old one, and the colour as `#rrggbb`.
    const file = path.join(orso.projectDir, ENTRY);
    // (Nested values may be written in YAML flow style, so match the words, not the layout.)
    await expect.poll(() => fs.readFileSync(file, "utf8")).toContain("https://example.com/launch.mp4");
    const saved = fs.readFileSync(file, "utf8");
    expect(saved).toMatch(/\bvideo\b/);
    expect(saved).not.toMatch(/\bsrc\b|\balt\b|cover\.png|\bimage\b/);
    expect(saved).toMatch(/accent: ['"]?#ff8800['"]?/);
    // And read back through the daemon's parser, the union is exactly the new variant.
    const read = await api(orso.origin, orso.token, "GET", `/api/content/entry?project=${orso.projectId}&collection=posts&id=launch`);
    const { fields } = (await read.json()) as { fields: Record<string, unknown> };
    expect(fields.hero).toEqual({ type: "video", url: "https://example.com/launch.mp4" });
    expect(fields.accent).toBe("#ff8800");
  });
});

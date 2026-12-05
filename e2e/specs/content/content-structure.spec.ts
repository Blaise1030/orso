import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import type { Locator, Page } from "@playwright/test";

import { startChange } from "../../fixtures/daemon";
import { expect, test } from "../../fixtures/orso";

function git(cwd: string, args: string[]): string {
  return execFileSync(
    "git",
    ["-c", "user.name=E2E", "-c", "user.email=e2e@example.com", "-c", "commit.gpgsign=false", ...args],
    { cwd, encoding: "utf8" },
  ).trim();
}

function write(dir: string, file: string, text: string) {
  fs.mkdirSync(path.dirname(path.join(dir, file)), { recursive: true });
  fs.writeFileSync(path.join(dir, file), text);
}

/** A collection row and a group heading in the Content sidebar. */
const collectionRow = (page: Page, name: string) => page.locator(`[data-collection-name="${name}"]`);
const groupHeading = (page: Page, name: string) => page.locator(`[data-group-name="${name}"]`);

/** Fill a text setting by its form path, e.g. `content.1.name`. */
async function fillSetting(page: Page, settingPath: string, value: string) {
  await page.getByTestId(`setting-${settingPath}`).getByRole("textbox").fill(value);
}

/** Pick a choice setting by its form path. */
async function chooseSetting(page: Page, settingPath: string, option: string) {
  await page.getByTestId(`setting-${settingPath}`).getByRole("combobox").click();
  await page.getByRole("option", { name: option, exact: true }).click();
}

/** Open a list item's collapsed card in the settings form. */
async function openCard(card: Locator) {
  await card.locator("summary").first().click();
}

test("groups", async ({ page, orso }) => {
  const { origin, token, projectId, projectDir } = orso;
  // Settings are saved on a task, never on the live site, so the work happens on one.
  await startChange(orso, "Docs structure");

  // A developer groups two collections under "Docs" (Pages CMS spells the nested list `items`).
  write(
    projectDir,
    "orso.yml",
    [
      "content:",
      "  - name: docs",
      "    label: Docs",
      "    type: group",
      "    items:",
      "      - name: guides",
      "        label: Guides",
      "        path: src/content/guides",
      "      - name: reference",
      "        label: Reference",
      "        path: src/content/reference",
      "",
    ].join("\n"),
  );
  write(projectDir, "src/content/guides/getting-started.md", "---\ntitle: Getting started\n---\nHello.\n");
  write(projectDir, "src/content/reference/api.md", "---\ntitle: API\n---\nCalls.\n");
  write(projectDir, "src/content/faq/shipping.md", "---\ntitle: Shipping\n---\nSoon.\n");
  git(projectDir, ["add", "-A"]);
  git(projectDir, ["commit", "-q", "-m", "Group the docs collections"]);

  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/p/${projectId}/content`);
  await expect(page.getByTestId("content-panel")).toBeVisible({ timeout: 60_000 });

  // The sidebar shows the heading with both collections under it.
  const docs = groupHeading(page, "docs");
  await expect(docs).toBeVisible();
  await expect(docs).toHaveText(/Docs/);
  await expect(docs).toHaveAttribute("aria-expanded", "true");
  await expect(collectionRow(page, "guides")).toBeVisible();
  await expect(collectionRow(page, "reference")).toBeVisible();

  // Collapse hides them; expand shows them again.
  await docs.click();
  await expect(docs).toHaveAttribute("aria-expanded", "false");
  await expect(collectionRow(page, "guides")).toBeHidden();
  await expect(collectionRow(page, "reference")).toBeHidden();
  await docs.click();
  await expect(docs).toHaveAttribute("aria-expanded", "true");
  await expect(collectionRow(page, "guides")).toBeVisible();

  // A grouped collection opens like any other.
  await collectionRow(page, "guides").click();
  await expect(page.getByTestId("content-entry-list")).toBeVisible();
  await expect(page.locator('[data-entry-id="getting-started"]')).toBeVisible();

  // Settings: add a "Help" group holding a new FAQ collection, and save.
  await page.goto(`${origin}/p/${projectId}/settings`);
  await expect(page.getByTestId("settings-form")).toBeVisible({ timeout: 60_000 });
  await page.getByTestId("setting-content-add").click();
  await openCard(page.getByTestId("setting-content.1"));
  await fillSetting(page, "content.1.name", "help");
  await fillSetting(page, "content.1.label", "Help");
  await chooseSetting(page, "content.1.type", "group");
  await page.getByTestId("setting-add-content.1.items").click();
  await page.getByTestId("setting-content.1.items-add").click();
  await openCard(page.getByTestId("setting-content.1.items.0"));
  await fillSetting(page, "content.1.items.0.name", "faq");
  await fillSetting(page, "content.1.items.0.label", "FAQ");
  await fillSetting(page, "content.1.items.0.path", "src/content/faq");
  await expect(page.getByTestId("settings-problem-count")).toHaveCount(0);
  const saved = page.waitForResponse(
    (r) => r.url().includes("/api/settings") && r.request().method() === "PUT",
  );
  await page.getByTestId("settings-save").click();
  expect((await saved).status()).toBe(200);
  const yml = fs.readFileSync(path.join(projectDir, "orso.yml"), "utf8");
  expect(yml).toContain("type: group");
  expect(yml).toMatch(/name: help[\s\S]*items:[\s\S]*name: faq/);
  // The group the form didn't touch keeps the key it was written with.
  expect(yml).toMatch(/name: docs[\s\S]*?items:[\s\S]*?name: guides/);
  expect(yml).not.toMatch(/name: docs[\s\S]*?content:[\s\S]*?name: guides/);

  // Back in Content after the save, the new heading and its collection are in the sidebar.
  await page.goto(`${origin}/p/${projectId}/content`);
  await expect(groupHeading(page, "help")).toBeVisible({ timeout: 60_000 });
  await expect(groupHeading(page, "help")).toHaveText(/Help/);
  await expect(collectionRow(page, "faq")).toBeVisible();
  await expect(groupHeading(page, "docs")).toBeVisible();
  await collectionRow(page, "faq").click();
  await expect(page.locator('[data-entry-id="shipping"]')).toBeVisible();

  // A folded group still shows the collection opened from its address (here a history step in
  // the same page, so the fold is kept), selected.
  await groupHeading(page, "docs").click();
  await expect(collectionRow(page, "reference")).toBeHidden();
  await page.evaluate((url) => {
    history.pushState(history.state, "", url);
    dispatchEvent(new PopStateEvent("popstate", { state: history.state }));
  }, `/p/${projectId}/content/reference`);
  await expect(page).toHaveURL(new RegExp(`/p/${projectId}/content/reference$`));
  await expect(groupHeading(page, "docs")).toHaveAttribute("aria-expanded", "true", { timeout: 60_000 });
  await expect(collectionRow(page, "reference")).toBeVisible();
  await expect(collectionRow(page, "reference")).toHaveAttribute("aria-current", "page");
  await expect(page.locator('[data-entry-id="api"]')).toBeVisible();
});

test("icons", async ({ page, orso }) => {
  const { origin, token, projectId, projectDir } = orso;
  await startChange(orso, "Sidebar icons");

  // A developer gives entries Hugeicons names (PascalCase, as Pages CMS does) and the
  // newsletters collection a create-button label. An unknown name falls back to the default.
  write(
    projectDir,
    "orso.yml",
    [
      "content:",
      "  - name: newsletters",
      "    label: Newsletters",
      "    path: src/content/newsletters",
      "    icon: News01",
      "    create:",
      "      label: Add a newsletter",
      "  - name: media",
      "    label: Media",
      "    type: group",
      "    icon: Image01",
      "    items:",
      "      - name: photos",
      "        label: Photos",
      "        path: src/content/photos",
      "        icon: NotAnIconAtAll",
      "",
    ].join("\n"),
  );
  write(projectDir, "src/content/newsletters/june.md", "---\ntitle: June\n---\nNews.\n");
  write(projectDir, "src/content/photos/beach.md", "---\ntitle: Beach\n---\nSand.\n");
  git(projectDir, ["add", "-A"]);
  git(projectDir, ["commit", "-q", "-m", "Give the sidebar icons"]);

  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/p/${projectId}/content`);
  await expect(page.getByTestId("content-panel")).toBeVisible({ timeout: 60_000 });

  // The sidebar draws the configured icons, and the default one for a name Hugeicons lacks.
  const newsletters = collectionRow(page, "newsletters");
  await expect(newsletters).toHaveAttribute("data-icon", "i-hugeicons-news-01");
  await expect(newsletters.locator("svg").first()).toBeVisible();
  const media = groupHeading(page, "media");
  await expect(media).toHaveAttribute("data-icon", "i-hugeicons-image-01");
  await expect(media.locator("svg").first()).toBeVisible();
  const photos = collectionRow(page, "photos");
  await expect(photos).toHaveAttribute("data-icon", "i-hugeicons-folder-01");
  await expect(photos.locator("svg").first()).toBeVisible();

  // The create button uses the collection's label, and the default text elsewhere.
  await newsletters.click();
  await expect(page.locator('[data-entry-id="june"]')).toBeVisible();
  await expect(page.getByTestId("content-new-entry")).toHaveText("Add a newsletter");
  await photos.click();
  await expect(page.locator('[data-entry-id="beach"]')).toBeVisible();
  await expect(page.getByTestId("content-new-entry")).toHaveText("New entry");
});

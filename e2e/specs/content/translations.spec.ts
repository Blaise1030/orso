import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import type { Page } from "@playwright/test";

import { startChange } from "../../fixtures/daemon";
import { expect, test } from "../../fixtures/orso";

type Env = { origin: string; token: string; projectId: string; projectDir: string };

function git(cwd: string, args: string[]): string {
  return execFileSync("git", ["-c", "user.name=E2E", "-c", "user.email=e2e@example.com", "-c", "commit.gpgsign=false", ...args], {
    cwd,
    encoding: "utf8",
  }).trim();
}

/** Publish `files` and `orso.yml` on main and start a change, so writes land on its branch. */
async function seed(env: Env, orsoYml: string, files: Record<string, string>): Promise<string> {
  fs.writeFileSync(path.join(env.projectDir, "orso.yml"), orsoYml);
  for (const [rel, text] of Object.entries(files)) {
    fs.mkdirSync(path.dirname(path.join(env.projectDir, rel)), { recursive: true });
    fs.writeFileSync(path.join(env.projectDir, rel), text);
  }
  git(env.projectDir, ["add", "-A"]);
  git(env.projectDir, ["commit", "-q", "-m", "Add translated content"]);
  // Changes branch from the live site, so publish the content there first.
  git(env.projectDir, ["push", "-q", "origin", "main"]);
  return (await startChange(env, "Translations")).branch;
}

async function openEntry(page: Page, env: Env, collection: string, id: string) {
  await page.goto(`${env.origin}/?t=${env.token}`);
  await page.goto(`${env.origin}/p/${env.projectId}`);
  await page.getByTestId("workspace-tab-content").click();
  await expect(page.getByTestId("content-panel")).toBeVisible();
  const row = page.locator(`[data-collection-name="${collection}"]`);
  await expect(row).toBeVisible({ timeout: 60_000 });
  await row.click();
  await expect(page.getByTestId("content-entry-list")).toBeVisible();
  await page.locator(`[data-entry-id="${id}"]`).click();
}

/** The entry header's tooltip names the open file and the branch it is bound to. */
const entryBinding = (page: Page, file: string, branch: string) =>
  page.getByTestId("content-panel").getByTitle(`${file} · ${branch}`);

/**
 * Open the language menu and return its item for `locale`. Whether the menu is open is read from
 * its button: just after a pick the items are still fading out, so their visibility would say
 * "open" for a menu that is closing.
 */
async function localeItem(page: Page, locale: string) {
  const item = page.getByTestId(`content-locale-${locale}`);
  const menu = page.getByTestId("content-locale-menu");
  if ((await menu.getAttribute("aria-expanded")) !== "true") await menu.click();
  await expect(item).toBeVisible();
  return item;
}

async function closeMenu(page: Page) {
  await page.keyboard.press("Escape");
  await expect(page.getByTestId("content-locale-en")).toHaveCount(0);
}

test.describe("translations stored as separate files", () => {
  test("files: switch to an existing translation, save it, and create a missing one from the default", async ({ page, orso }) => {
    const ABOUT_EN = "---\ntitle: About us\n---\nWe make sites.\n";
    const ABOUT_FR = "---\ntitle: À propos\n---\nNous faisons des sites.\n";
    const branch = await seed(
      orso,
      `i18n:
  default: en
  locales: [en, fr, de]
content:
  - name: pages
    label: Pages
    path: content/pages
    pattern: "*.md"
    kind: markdown
    i18n:
      scheme: files
      path:
        type: filename
        position: suffix
    fields:
      - name: title
        type: string
`,
      { "content/pages/about.md": ABOUT_EN, "content/pages/about.fr.md": ABOUT_FR },
    );
    const dir = orso.projectDir;

    await openEntry(page, orso, "pages", "about");
    // The French file is a translation of `about`, not an entry of its own.
    await expect(page.locator('[data-entry-id="about.fr"]')).toHaveCount(0);
    await expect(entryBinding(page, "content/pages/about.md", branch)).toBeAttached();
    await expect(page.getByTestId("field-title")).toHaveValue("About us");
    await expect(page.getByTestId("content-locale-menu")).toHaveText(/EN/);

    // The menu shows which translations exist.
    await expect(await localeItem(page, "en")).toHaveText(/EN.*✓/);
    await expect(await localeItem(page, "fr")).toHaveText(/FR.*✓/);
    await expect(await localeItem(page, "de")).toHaveText(/DE.*–/);

    // Switch to French: the French file opens, and a save writes only that file.
    await (await localeItem(page, "fr")).click();
    await expect(entryBinding(page, "content/pages/about.fr.md", branch)).toBeAttached();
    await expect(page.getByTestId("field-title")).toHaveValue("À propos");
    await expect(page.getByTestId("content-locale-menu")).toHaveText(/FR/);
    await page.getByTestId("field-title").fill("À propos de nous");
    const response = page.waitForResponse((r) => r.url().includes("/api/content/entry") && r.request().method() === "PUT");
    await page.getByTestId("content-save").click();
    expect((await response).status()).toBe(200);
    await expect(page.getByTestId("content-unsaved")).toHaveCount(0);
    await expect.poll(() => fs.readFileSync(path.join(dir, "content/pages/about.fr.md"), "utf8")).toContain("À propos de nous");
    expect(fs.readFileSync(path.join(dir, "content/pages/about.md"), "utf8")).toBe(ABOUT_EN);

    // Create the missing German translation: a copy of the English file.
    await (await localeItem(page, "de")).click();
    await expect(entryBinding(page, "content/pages/about.de.md", branch)).toBeAttached();
    await expect(page.getByTestId("field-title")).toHaveValue("About us");
    expect(fs.readFileSync(path.join(dir, "content/pages/about.de.md"), "utf8")).toBe(ABOUT_EN);
    // Committed on the change branch with nothing left over.
    expect(git(dir, ["show", `${branch}:content/pages/about.de.md`])).toBe(ABOUT_EN.trimEnd());
    expect(git(dir, ["status", "--porcelain"])).toBe("");
    await expect(await localeItem(page, "de")).toHaveText(/DE.*✓/);
    await closeMenu(page);

    // Back to English.
    await (await localeItem(page, "en")).click();
    await expect(entryBinding(page, "content/pages/about.md", branch)).toBeAttached();
    await expect(page.getByTestId("field-title")).toHaveValue("About us");
  });

  test("folder: translations live in a folder per language inside the collection", async ({ page, orso }) => {
    const INTRO_EN = "---\ntitle: Introduction\n---\nStart here.\n";
    const INTRO_FR = "---\ntitle: Présentation\n---\nCommencez ici.\n";
    const branch = await seed(
      orso,
      `i18n:
  default: en
  locales: [en, fr, de]
content:
  - name: docs
    label: Docs
    path: content/docs
    pattern: "*.md"
    kind: markdown
    i18n:
      scheme: files
      path:
        type: folder
        position: collection
    fields:
      - name: title
        type: string
`,
      { "content/docs/intro.md": INTRO_EN, "content/docs/fr/intro.md": INTRO_FR },
    );
    const dir = orso.projectDir;

    await openEntry(page, orso, "docs", "intro");
    await expect(page.locator('[data-entry-id="fr/intro"]')).toHaveCount(0);
    await expect(entryBinding(page, "content/docs/intro.md", branch)).toBeAttached();
    await expect(await localeItem(page, "fr")).toHaveText(/FR.*✓/);
    await expect(await localeItem(page, "de")).toHaveText(/DE.*–/);

    await (await localeItem(page, "fr")).click();
    await expect(entryBinding(page, "content/docs/fr/intro.md", branch)).toBeAttached();
    await expect(page.getByTestId("field-title")).toHaveValue("Présentation");

    await (await localeItem(page, "de")).click();
    await expect(entryBinding(page, "content/docs/de/intro.md", branch)).toBeAttached();
    await expect(page.getByTestId("field-title")).toHaveValue("Introduction");
    expect(fs.readFileSync(path.join(dir, "content/docs/de/intro.md"), "utf8")).toBe(INTRO_EN);
    expect(git(dir, ["show", `${branch}:content/docs/de/intro.md`])).toBe(INTRO_EN.trimEnd());
    expect(git(dir, ["status", "--porcelain"])).toBe("");
    await expect(await localeItem(page, "de")).toHaveText(/DE.*✓/);
    await closeMenu(page);
    // A translation is not renamed or deleted on its own.
    await expect(page.getByTestId("content-slug")).toHaveCount(0);
    await expect(page.getByTestId("content-delete")).toHaveCount(0);
  });
});

test.describe("translations stored as fields in one file", () => {
  test("fields: switch to FR, edit localized title, shared price stays one value", async ({ page, orso }) => {
    const PRODUCT = "---\ntitle:\n  en: Red mug\nprice: 12\n---\nA sturdy mug.\n";
    const branch = await seed(
      orso,
      `i18n:
  default: en
  locales: [en, fr]
content:
  - name: products
    label: Products
    path: content/products
    pattern: "*.md"
    kind: markdown
    i18n:
      scheme: fields
    fields:
      - name: title
        type: string
        localized: true
      - name: price
        type: number
`,
      { "content/products/mug.md": PRODUCT },
    );
    const dir = orso.projectDir;

    await openEntry(page, orso, "products", "mug");
    await expect(entryBinding(page, "content/products/mug.md", branch)).toBeAttached();
    await expect(page.getByTestId("field-title")).toHaveValue("Red mug");
    await expect(page.getByTestId("field-price")).toHaveValue("12");
    await expect(page.getByTestId("content-locale-menu")).toHaveText(/EN/);

    // Every language lives in this file, so the menu marks them all present.
    await expect(await localeItem(page, "en")).toHaveText(/EN.*✓/);
    await expect(await localeItem(page, "fr")).toHaveText(/FR.*✓/);
    await closeMenu(page);

    // French edits only the localized title; the shared price is left alone.
    await (await localeItem(page, "fr")).click();
    await expect(page.getByTestId("content-locale-menu")).toHaveText(/FR/);
    await expect(entryBinding(page, "content/products/mug.md", branch)).toBeAttached();
    await expect(page.getByTestId("field-title")).toHaveValue("");
    await expect(page.getByTestId("field-price")).toHaveValue("12");
    await page.getByTestId("field-title").fill("Mug rouge");
    const response = page.waitForResponse((r) => r.url().includes("/api/content/entry") && r.request().method() === "PUT");
    await page.getByTestId("content-save").click();
    expect((await response).status()).toBe(200);
    await expect(page.getByTestId("content-unsaved")).toHaveCount(0);

    // Frontmatter writes localized maps in flow form: title: {"en":"…","fr":"…"}.
    await expect.poll(() => {
      const text = fs.readFileSync(path.join(dir, "content/products/mug.md"), "utf8");
      return /title:\s*\{[^}]*"en"\s*:\s*"Red mug"[^}]*"fr"\s*:\s*"Mug rouge"/.test(text)
        && /price:\s*12\b/.test(text);
    }).toBe(true);
    const saved = fs.readFileSync(path.join(dir, "content/products/mug.md"), "utf8");
    expect(saved).not.toMatch(/price:\s*\{/);

    // English still shows its own title; untouched shared price stays 12.
    await (await localeItem(page, "en")).click();
    await expect(page.getByTestId("field-title")).toHaveValue("Red mug");
    await expect(page.getByTestId("field-price")).toHaveValue("12");
  });
});

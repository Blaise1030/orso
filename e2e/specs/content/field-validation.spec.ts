import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import type { Page } from "@playwright/test";

import { api, startChange } from "../../fixtures/daemon";
import { expect, notifications, test } from "../../fixtures/orso";

const ENTRY = "content/products/widget.md";

/** A products collection with a nested required field, a `{regex, message}` pattern and a hidden field. */
const ORSO_YML = `contentMerge: false
content:
  - name: products
    label: Products
    type: collection
    path: content/products
    pattern: "*.md"
    kind: markdown
    fields:
      - name: title
        type: string
        required: true
      - name: sku
        type: string
        required: true
        pattern:
          regex: "^[A-Z]{2}-[0-9]{3}$"
          message: Use two capital letters, a dash and three digits
      - name: legacyId
        type: number
        hidden: true
      - name: seo
        type: object
        required: true
        fields:
          - name: title
            type: string
            required: true
`;

const WIDGET = `---
title: Widget
sku: AB-123
legacyId: 42
stray: not in the schema
seo:
  title: Widget for sale
---
A widget.
`;

function git(cwd: string, args: string[]): string {
  return execFileSync("git", ["-c", "user.name=E2E", "-c", "user.email=e2e@example.com", "-c", "commit.gpgsign=false", ...args], {
    cwd,
    encoding: "utf8",
  }).trim();
}

/** Publish the products collection on main and start a change, so saves land on its branch. */
async function seed(env: { origin: string; token: string; projectId: string; projectDir: string }) {
  fs.writeFileSync(path.join(env.projectDir, "orso.yml"), ORSO_YML);
  fs.mkdirSync(path.join(env.projectDir, "content/products"), { recursive: true });
  fs.writeFileSync(path.join(env.projectDir, ENTRY), WIDGET);
  git(env.projectDir, ["add", "-A"]);
  git(env.projectDir, ["commit", "-q", "-m", "Add products"]);
  // Changes branch from the live site, so publish the collection there first.
  git(env.projectDir, ["push", "-q", "origin", "main"]);
  await startChange(env, "Widget copy");
}

async function openWidget(page: Page, origin: string, token: string, projectId: string) {
  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/p/${projectId}`);
  await page.getByTestId("workspace-tab-content").click();
  await expect(page.getByTestId("content-panel")).toBeVisible();
  const collection = page.locator('[data-collection-name="products"]');
  await expect(collection).toBeVisible({ timeout: 60_000 });
  await collection.click();
  await page.locator('[data-entry-id="widget"]').click();
  await expect(page.getByTestId("field-title")).toHaveValue("Widget");
}

test("required and pattern: a nested empty field and a bad value block the save with their messages", async ({ page, orso }) => {
  await seed(orso);
  await openWidget(page, orso.origin, orso.token, orso.projectId);
  const file = path.join(orso.projectDir, ENTRY);

  const puts: string[] = [];
  page.on("request", (r) => {
    if (r.url().includes("/api/content/entry") && r.method() === "PUT") puts.push(r.url());
  });
  await page.getByTestId("field-seo.title").fill("");
  await page.getByTestId("field-sku").fill("abc");
  await page.getByTestId("content-save").click();

  await expect(page.getByTestId("field-seo.title-error")).toContainText("required");
  await expect(page.getByTestId("field-sku-error")).toContainText("Use two capital letters, a dash and three digits");
  expect(fs.readFileSync(file, "utf8")).toBe(WIDGET);
  // Stopped in the browser: no save request went out, and the problems stay in the form, not a toast.
  expect(puts).toEqual([]);
  await expect(notifications(page)).not.toContainText("Couldn't save the page");

  // Fixing both clears the messages and saves.
  await page.getByTestId("field-seo.title").fill("Widget, now on sale");
  await page.getByTestId("field-sku").fill("WD-042");
  const response = page.waitForResponse((r) => r.url().includes("/api/content/entry") && r.request().method() === "PUT");
  await page.getByTestId("content-save").click();
  expect((await response).status()).toBe(200);
  await expect(page.getByTestId("field-seo.title-error")).toHaveText("");
  await expect(page.getByTestId("field-sku-error")).toHaveText("");
  await expect.poll(() => fs.readFileSync(file, "utf8")).toContain("WD-042");
  // Read back through the daemon's parser: the fix landed in `seo.title`, not a top-level key.
  const read = await api(orso.origin, orso.token, "GET", `/api/content/entry?project=${orso.projectId}&collection=products&id=widget`);
  const { fields } = (await read.json()) as { fields: Record<string, unknown> };
  expect(fields).toMatchObject({ title: "Widget", sku: "WD-042", seo: { title: "Widget, now on sale" } });
});

test("hidden: with contentMerge false a hidden field survives a save", async ({ page, orso }) => {
  await seed(orso);
  await openWidget(page, orso.origin, orso.token, orso.projectId);
  const file = path.join(orso.projectDir, ENTRY);

  await expect(page.getByTestId("field-legacyId")).toHaveCount(0);
  await page.getByTestId("field-title").fill("Widget deluxe");
  const response = page.waitForResponse((r) => r.url().includes("/api/content/entry") && r.request().method() === "PUT");
  await page.getByTestId("content-save").click();
  expect((await response).status()).toBe(200);

  await expect.poll(() => fs.readFileSync(file, "utf8")).toContain("Widget deluxe");
  const saved = fs.readFileSync(file, "utf8");
  expect(saved).toMatch(/^legacyId: 42$/m);
  // contentMerge: false still drops keys the schema doesn't declare.
  expect(saved).not.toContain("stray");
});

const collectionRow = (page: Page, name: string) => page.locator(`[data-collection-name="${name}"]`);
const entryRow = (page: Page, id: string) => page.locator(`[data-entry-id="${id}"]`);

test.describe("readonly", () => {
  const SAMPLE = "hello-orso";
  const SAMPLE_PATH = `src/content/posts/${SAMPLE}.md`;

  /** The starter's posts collection with a read-only date and a read-only field inside `seo`. */
  const SETTINGS = `# yaml-language-server: $schema=./schemas/orso.schema.json
content:
  - name: posts
    label: Posts
    type: collection
    path: src/content/posts
    pattern: "*.md"
    kind: markdown
    preview: /posts/{slug}/
    fields:
      - { name: title, type: string, required: true }
      - { name: date, type: date, required: true, readonly: true }
      - name: seo
        type: object
        required: false
        fields:
          - { name: canonical, type: string, readonly: true }
          - { name: summary, type: string, required: false }
      - { name: body, type: rich-text }
    view:
      fields: [title, date]
      primary: title
`;
  const SOURCE = `---
title: Hello from Orso
date: "2026-11-20"
seo:
  canonical: https://example.com/hello
  summary: First post
---

This is a sample post.
`;

  test("read-only fields are disabled in the form and a save that changes them is refused", async ({
    page,
    orso,
    templateProject,
  }) => {
    const { origin, token } = orso;
    const { id: projectId, dir } = templateProject;
    const settingsFile = fs.existsSync(path.join(dir, "orso.yml")) ? "orso.yml" : "orso.json";
    expect(settingsFile).toBe("orso.yml");
    fs.writeFileSync(path.join(dir, "orso.yml"), SETTINGS);
    fs.writeFileSync(path.join(dir, SAMPLE_PATH), SOURCE);
    git(dir, ["add", "-A"]);
    git(dir, ["commit", "-q", "-m", "Make date and seo.canonical read-only"]);
    const { branch } = await startChange({ origin, token, projectId }, "Edit hello");
    expect(git(dir, ["branch", "--show-current"])).toBe(branch);

    // The form shows both read-only fields disabled; the other fields stay editable.
    await page.goto(`${origin}/?t=${token}`);
    await page.goto(`${origin}/p/${projectId}`);
    await page.getByTestId("workspace-tab-content").click();
    await expect(collectionRow(page, "posts")).toBeVisible({ timeout: 60_000 });
    await collectionRow(page, "posts").click();
    await entryRow(page, SAMPLE).click();
    await expect(page.getByTestId("field-title")).toHaveValue("Hello from Orso");
    await expect(page.getByTestId("field-date")).toBeDisabled();
    await expect(page.getByTestId("field-seo.canonical")).toBeDisabled();
    await expect(page.getByTestId("field-seo.canonical")).toHaveValue("https://example.com/hello");
    await expect(page.getByTestId("field-seo.summary")).toBeEnabled();

    // Saving other edits keeps the read-only values and succeeds.
    await page.getByTestId("field-title").fill("Hello, read-only");
    const saved = page.waitForResponse(
      (r) => r.url().includes("/api/content/entry") && r.request().method() === "PUT",
    );
    await page.getByTestId("content-save").click();
    expect((await saved).status()).toBe(200);
    await expect(page.getByTestId("content-unsaved")).toHaveCount(0);
    const afterUi = fs.readFileSync(path.join(dir, SAMPLE_PATH), "utf8");
    expect(afterUi).toContain("Hello, read-only");
    expect(afterUi).toContain("2026-11-20");
    expect(afterUi).toContain("https://example.com/hello");

    // A save that changes a read-only field anyway (API, stale form) is refused and writes nothing.
    async function saveFields(fields: Record<string, unknown>) {
      const read = await api(
        origin,
        token,
        "GET",
        `/api/content/entry?project=${projectId}&collection=posts&id=${SAMPLE}`,
      );
      expect(read.status).toBe(200);
      const { hash } = (await read.json()) as { hash: string };
      return api(origin, token, "PUT", "/api/content/entry", {
        project: projectId,
        collection: "posts",
        id: SAMPLE,
        branch,
        hash,
        fields,
      });
    }
    const head = git(dir, ["rev-parse", "HEAD"]);

    const dateChange = await saveFields({ date: "2027-01-01" });
    expect(dateChange.status).toBe(400);
    expect(((await dateChange.json()) as { error: { message: string } }).error.message).toBe(
      "date is read-only",
    );
    expect(fs.readFileSync(path.join(dir, SAMPLE_PATH), "utf8")).toBe(afterUi);

    const nestedChange = await saveFields({
      seo: { canonical: "https://example.com/elsewhere", summary: "First post" },
    });
    expect(nestedChange.status).toBe(400);
    expect(((await nestedChange.json()) as { error: { message: string } }).error.message).toBe(
      "seo.canonical is read-only",
    );
    expect(fs.readFileSync(path.join(dir, SAMPLE_PATH), "utf8")).toBe(afterUi);
    expect(git(dir, ["rev-parse", "HEAD"])).toBe(head);
    expect(git(dir, ["status", "--porcelain"])).toBe("");
  });
});

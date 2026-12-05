import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import type { Page } from "@playwright/test";

import { api, startChange } from "../../fixtures/daemon";
import { expect, test } from "../../fixtures/orso";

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
  // Stopped in the browser: no save request went out.
  expect(puts).toEqual([]);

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

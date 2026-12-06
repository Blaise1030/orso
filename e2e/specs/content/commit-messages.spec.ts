import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import type { Page } from "@playwright/test";

import { startChange } from "../../fixtures/daemon";
import { expect, test } from "../../fixtures/orso";

function git(cwd: string, args: string[]): string {
  return execFileSync(
    "git",
    ["-c", "user.name=E2E", "-c", "user.email=e2e@example.com", "-c", "commit.gpgsign=false", ...args],
    { cwd, encoding: "utf8" },
  ).trim();
}

/** Publish `orso.yml` on main and start a change, so writes land on its branch. */
async function seed(
  env: { origin: string; token: string; projectId: string; projectDir: string },
  orsoYml: string,
) {
  fs.writeFileSync(path.join(env.projectDir, "orso.yml"), orsoYml);
  git(env.projectDir, ["add", "-A"]);
  git(env.projectDir, ["commit", "-q", "-m", "Add content settings"]);
  git(env.projectDir, ["push", "-q", "origin", "main"]);
  return startChange(env, "Commit messages");
}

const collectionRow = (page: Page, name: string) => page.locator(`[data-collection-name="${name}"]`);
const entryRow = (page: Page, id: string) => page.locator(`[data-entry-id="${id}"]`);

async function openCollection(page: Page, env: { origin: string; token: string; projectId: string }, name: string) {
  await page.goto(`${env.origin}/?t=${env.token}`);
  await page.goto(`${env.origin}/p/${env.projectId}`);
  await page.getByTestId("workspace-tab-content").click();
  await expect(page.getByTestId("content-panel")).toBeVisible();
  await expect(collectionRow(page, name)).toBeVisible({ timeout: 60_000 });
  await collectionRow(page, name).click();
  await expect(page.getByTestId("content-entry-list")).toBeVisible();
}

const COLLECTION = `content:
  - name: notes
    label: Notes
    type: collection
    path: content/notes
    pattern: "*.md"
    kind: markdown
    fields:
      - name: title
        type: string
      - name: body
        type: rich-text
`;

const TEMPLATES = `settings:
  commit:
    allowCustomMessage: true
    templates:
      create: "content: {action} {filename}"
      update: "content: {action} {filename}"
      rename: "content: {action} {filename}"
      delete: "content: {action} {filename}"
${COLLECTION}`;

test("create, update, rename and delete use commit templates; a typed custom message wins", async ({ page, orso }) => {
  const { projectDir } = orso;
  const { branch } = await seed(orso, TEMPLATES);
  expect(git(projectDir, ["branch", "--show-current"])).toBe(branch);

  await openCollection(page, orso, "notes");
  await page.getByTestId("content-new-entry").click();
  await page.getByTestId("field-title").fill("Hello");
  await page.getByTestId("content-slug").fill("hello");
  await expect(page.getByTestId("content-commit-message")).toBeVisible();

  const create = page.waitForResponse(
    (r) => r.url().includes("/api/content/entry") && r.request().method() === "POST",
  );
  await page.getByTestId("content-save").click();
  expect((await create).status()).toBe(200);

  await expect.poll(() => git(projectDir, ["log", "-1", "--format=%s", branch])).toBe(
    "content: create hello.md",
  );

  // Templated update (no custom message).
  await page.getByTestId("field-title").fill("Hello edited");
  await expect(page.getByTestId("content-commit-message")).toBeVisible();
  await page.getByTestId("content-commit-message").fill("");
  const updateTemplated = page.waitForResponse(
    (r) => r.url().includes("/api/content/entry") && r.request().method() === "PUT",
  );
  await page.getByTestId("content-save").click();
  expect((await updateTemplated).status()).toBe(200);
  await expect.poll(() => git(projectDir, ["log", "-1", "--format=%s", branch])).toBe(
    "content: update hello.md",
  );

  await expect(page.getByTestId("content-slug")).toHaveValue("hello");
  await page.getByTestId("content-slug").fill("hello-renamed");
  const rename = page.waitForResponse(
    (r) => r.url().includes("/api/content/entry/rename") && r.request().method() === "POST",
  );
  await page.getByTestId("content-slug-apply").click();
  expect((await rename).status()).toBe(200);

  await expect.poll(() => git(projectDir, ["log", "--format=%s", `main..${branch}`])).toContain(
    "content: rename hello-renamed.md",
  );
  await expect.poll(() => git(projectDir, ["log", "--format=%s", `main..${branch}`])).toContain(
    "content: create hello.md",
  );

  // Custom message on save when allowCustomMessage is on (editor stays open after rename).
  await expect(page.getByTestId("content-slug")).toHaveValue("hello-renamed");
  await page.getByTestId("field-title").fill("Hello again");
  await expect(page.getByTestId("content-commit-message")).toBeVisible();
  await page.getByTestId("content-commit-message").fill("custom: note tweak");
  const updateCustom = page.waitForResponse(
    (r) => r.url().includes("/api/content/entry") && r.request().method() === "PUT",
  );
  await page.getByTestId("content-save").click();
  expect((await updateCustom).status()).toBe(200);

  await expect.poll(() => git(projectDir, ["log", "-1", "--format=%s", branch])).toBe(
    "custom: note tweak",
  );

  // Delete uses the delete template.
  await page.getByTestId("content-delete").click();
  const confirm = page.getByTestId("content-lifecycle-confirm");
  await expect(confirm).toBeEnabled({ timeout: 60_000 });
  const del = page.waitForResponse(
    (r) => r.url().includes("/api/content/entry") && r.request().method() === "DELETE",
  );
  await confirm.click();
  expect((await del).status()).toBe(200);
  await expect.poll(() => git(projectDir, ["log", "-1", "--format=%s", branch])).toBe(
    "content: delete hello-renamed.md",
  );
});

test("commit message box is hidden when allowCustomMessage is off", async ({ page, orso }) => {
  const yml = `settings:
  commit:
    allowCustomMessage: false
    templates:
      create: "content: {action} {filename}"
      update: "content: {action} {filename}"
${COLLECTION}`;
  await seed(orso, yml);
  await openCollection(page, orso, "notes");
  await page.getByTestId("content-new-entry").click();
  await page.getByTestId("field-title").fill("No box");
  await page.getByTestId("content-slug").fill("no-box");
  await expect(page.getByTestId("content-unsaved")).toBeVisible();
  await expect(page.getByTestId("content-commit-message")).toHaveCount(0);
});

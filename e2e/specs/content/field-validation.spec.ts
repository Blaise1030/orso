import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import type { Page } from "@playwright/test";

import { api, startChange } from "../../fixtures/daemon";
import { expect, test } from "../../fixtures/orso";

// Template scaffolding and the Astro dev server are slow here.
test.describe.configure({ timeout: 900_000 });

function git(cwd: string, args: string[]): string {
  return execFileSync(
    "git",
    ["-c", "user.name=E2E", "-c", "user.email=e2e@example.com", "-c", "commit.gpgsign=false", ...args],
    { cwd, encoding: "utf8" },
  ).trim();
}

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

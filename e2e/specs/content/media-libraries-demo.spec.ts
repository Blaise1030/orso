/**
 * One-shot demokit clip for #141 (named media libraries). Not part of CI.
 *   ORSO_BIN=target/release/orso pnpm -C e2e exec playwright test specs/content/media-libraries-demo.spec.ts
 */
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

import type { Page } from "@playwright/test";

import { Demo, loadTheme } from "../../landing/demokit/demokit";
import { expect, test } from "../../fixtures/orso";

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../../..");
const OUT = path.join(ROOT, "docs/demos/141-media-libraries.mp4");
const TINY_PNG = Buffer.from(
  "iVBORw0KGgoAAAANSUhEUgAAAAgAAAAICAIAAABLbSncAAAAEUlEQVR4nGO4Y6OBFTEMLQkAb5lQAdZVdE8AAAAASUVORK5CYII=",
  "base64",
);
const TINY_PDF = Buffer.from(
  "%PDF-1.1\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF\n",
  "utf8",
);

function git(cwd: string, args: string[]) {
  return execFileSync("git", args, { cwd, encoding: "utf8" }).trim();
}

function seedLibraries(dir: string) {
  const yml = [
    "# yaml-language-server: $schema=./schemas/orso.schema.json",
    "media:",
    "  - name: images",
    "    label: Images",
    "    input: public/images",
    "    output: /images",
    "    categories: [image]",
    "    rename: safe",
    "  - name: docs",
    "    label: Documents",
    "    input: public/docs",
    "    output: /docs",
    "    categories: [document]",
    "    rename: false",
    "content:",
    "  - name: posts",
    "    path: src/content/posts",
    '    pattern: "*.md"',
    "    kind: markdown",
    "    fields:",
    "      - { name: title, type: string, required: true }",
    "      - { name: date, type: date, required: true }",
    "      - name: brochure",
    "        type: file",
    "        options: { media: docs }",
    "      - name: link",
    "        type: file",
    "        options: { media: false }",
    "      - { name: body, type: rich-text }",
    "",
  ].join("\n");
  fs.writeFileSync(path.join(dir, "orso.yml"), yml);
  for (const folder of ["public/images", "public/docs"]) {
    fs.mkdirSync(path.join(dir, folder), { recursive: true });
  }
  git(dir, ["-c", "user.name=E2E", "-c", "user.email=e2e@example.com", "-c", "commit.gpgsign=false", "commit", "-qam", "Configure media libraries"]);
}

test("demo: named media libraries for a file field", async ({ page, orso, templateProject, browser }) => {
  test.skip(!process.env.DEMO, "one-shot demokit recording; run with DEMO=1");
  test.setTimeout(300_000);
  const { id: projectId, dir: projectDir } = templateProject;
  seedLibraries(projectDir);

  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), "orso-141-demo-"));
  const vp = { width: 1280, height: 720 };
  const context = await browser.newContext({
    viewport: vp,
    deviceScaleFactor: 1,
    reducedMotion: "no-preference",
    recordVideo: { dir: tmp, size: vp },
  });
  const started = Date.now();
  const demoPage = await context.newPage();
  demoPage.setDefaultTimeout(60_000);

  await demoPage.goto(`${orso.origin}/?t=${orso.token}`);
  await demoPage.goto(`${orso.origin}/p/${projectId}`);
  await expect(demoPage.getByTestId("preview-panel")).toBeVisible({ timeout: 60_000 });
  await demoPage.getByTestId("workspace-tab-content").click();
  await expect(demoPage.locator('[data-collection-name="posts"]')).toBeVisible({ timeout: 60_000 });
  await demoPage.locator('[data-collection-name="posts"]').click();
  await demoPage.locator('[data-entry-id="hello-orso"]').click();
  await expect(demoPage.getByTestId("body-rich")).toBeVisible();
  await demoPage.getByTestId("field-title").fill("Brochure post");
  await demoPage.getByTestId("content-save").click();
  const dialog = demoPage.getByRole("dialog");
  await dialog.getByLabel("Task title").fill("Add brochure");
  await dialog.getByRole("button", { name: "Create task" }).click();
  await expect(demoPage.getByTestId("active-change")).toHaveText("Add brochure");
  await demoPage.getByTestId("content-discard").click();
  await expect(demoPage.getByTestId("content-unsaved")).toHaveCount(0);

  const from = (Date.now() - started) / 1000;
  const demo = new Demo(demoPage as Page, { theme: loadTheme() });

  await demo.caption("A brochure field uses the docs library");
  await demo.zoomTo(demoPage.getByTestId("field-brochure"));
  await demo.pause(900);

  await demo.caption("PDF uploads keep their original name");
  await demoPage.getByTestId("field-brochure-file").setInputFiles({
    name: "Launch Deck.pdf",
    mimeType: "application/pdf",
    buffer: TINY_PDF,
  });
  await expect(demoPage.getByTestId("field-brochure")).toHaveValue("/docs/Launch%20Deck.pdf");
  await demo.pause(1200);

  await demo.caption("A PNG is refused — only documents here");
  await demoPage.getByTestId("field-brochure-file").setInputFiles({
    name: "photo.png",
    mimeType: "image/png",
    buffer: TINY_PNG,
  });
  await expect(demoPage.getByTestId("field-brochure-error")).toContainText(/only these types are allowed here/i);
  await demo.zoomTo(demoPage.getByTestId("field-brochure-error"));
  await demo.pause(1500);

  await demo.caption("media: false hides browse and upload");
  await demo.zoomOut();
  await demo.moveTo(demoPage.getByTestId("field-link"));
  await expect(demoPage.getByTestId("field-link-file")).toHaveCount(0);
  await demo.pause(1200);
  await demo.caption(null);

  const video = demoPage.video();
  await context.close();
  const raw = await video!.path();
  fs.mkdirSync(path.dirname(OUT), { recursive: true });
  execFileSync("ffmpeg", [
    "-y", "-ss", String(Math.max(0, from - 0.2)), "-i", raw,
    "-c:v", "libx264", "-crf", "18", "-pix_fmt", "yuv420p", "-movflags", "+faststart", OUT,
  ], { stdio: "inherit" });
  console.log(`✓ ${OUT}`);
  fs.rmSync(tmp, { recursive: true, force: true });
  void page;
});

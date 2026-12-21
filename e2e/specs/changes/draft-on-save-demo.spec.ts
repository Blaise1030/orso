/**
 * One-shot demokit clip for #567 (saving on the Live site starts a draft). Not part of CI.
 *   DEMO=1 pnpm -C e2e exec playwright test specs/changes/draft-on-save-demo.spec.ts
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
const OUT = path.join(ROOT, "docs/demos/567-draft-on-save.mp4");

function git(cwd: string, args: string[]) {
  return execFileSync("git", ["-c", "user.name=E2E", "-c", "user.email=e2e@example.com", "-c", "commit.gpgsign=false", ...args], { cwd, encoding: "utf8" }).trim();
}

test("demo: saving on the Live site starts a draft", async ({ page, orso, browser }) => {
  test.skip(!process.env.DEMO, "one-shot demokit recording; run with DEMO=1");
  test.setTimeout(300_000);
  const { projectDir } = orso;
  fs.writeFileSync(path.join(projectDir, "orso.yml"), `content:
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
`);
  fs.mkdirSync(path.join(projectDir, "content/notes"), { recursive: true });
  fs.writeFileSync(path.join(projectDir, "content/notes/introducing-orso.md"), "---\ntitle: Introducing orso\n---\n\nHello.\n");
  git(projectDir, ["add", "-A"]);
  git(projectDir, ["commit", "-q", "-m", "Add notes"]);
  git(projectDir, ["push", "-q", "origin", "main"]);

  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), "orso-567-demo-"));
  const vp = { width: 1280, height: 720 };
  const context = await browser.newContext({ viewport: vp, deviceScaleFactor: 1, reducedMotion: "no-preference", recordVideo: { dir: tmp, size: vp } });
  // As the fixtures' context: past first-run setup, the tour and the floating chat.
  await context.addInitScript(() => {
    localStorage.setItem("cms:setup-dismissed", "1");
    localStorage.setItem("orso.chat.panelLayout", "sidebar");
    localStorage.setItem("orso.tour.modes", "done");
  });
  const started = Date.now();
  const demoPage = await context.newPage();
  demoPage.setDefaultTimeout(60_000);
  await demoPage.goto(`${orso.origin}/?t=${orso.token}`);
  await demoPage.goto(`${orso.origin}/p/${orso.projectId}`);
  await expect(demoPage.getByTestId("active-change")).toHaveText("main", { timeout: 60_000 });
  await demoPage.getByTestId("workspace-tab-content").click();
  await expect(demoPage.locator('[data-collection-name="notes"]')).toBeVisible({ timeout: 60_000 });
  await demoPage.locator('[data-collection-name="notes"]').click();
  await demoPage.locator('[data-entry-id="introducing-orso"]').click();
  await expect(demoPage.getByTestId("field-title")).toHaveValue("Introducing orso");

  const from = (Date.now() - started) / 1000;
  const demo = new Demo(demoPage as Page, { theme: loadTheme() });
  await demo.caption("On the Live site, edit an entry");
  await demo.zoomTo(demoPage.getByTestId("active-change"));
  await demo.pause(900);
  await demo.zoomOut();
  await demo.moveTo(demoPage.getByTestId("field-title"));
  await demoPage.getByTestId("field-title").click();
  await demoPage.keyboard.press("End");
  await demoPage.keyboard.type(", the site builder", { delay: 40 });
  await expect(demoPage.getByTestId("field-title")).toHaveValue("Introducing orso, the site builder");
  await demo.caption("Save: no naming prompt");
  await demo.click(demoPage.getByTestId("content-save"));
  await expect(demoPage.getByTestId("active-change")).toHaveText("Introducing orso", { timeout: 30_000 });
  await demo.caption("The edit is saved on a new draft named after the entry");
  await demo.zoomTo(demoPage.getByTestId("active-change"));
  await demo.pause(1800);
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

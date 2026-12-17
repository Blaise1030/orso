// Scratch (not committed): PR #289 demo of the landing page's "Edit this page" switch and /try, in dark mode.
//   SITE=http://localhost:4321 pnpm -C e2e exec playwright test -c landing/try-demo.config.ts
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import { expect, test } from "@playwright/test";

import { Demo } from "./demokit/demokit";

const SITE = process.env.SITE ?? "http://localhost:4321";
const VP = { width: 1280, height: 720 };
const OUT = path.resolve(import.meta.dirname, "../../docs/demos/289-try-demo.mp4");

test("try demo, dark mode", async ({ browser }) => {
  test.setTimeout(3 * 60_000);
  const tmp = fs.mkdtempSync(path.join(process.env.TMPDIR ?? "/tmp", "try-demo-"));
  const context = await browser.newContext({ viewport: VP, deviceScaleFactor: 1, colorScheme: "dark", reducedMotion: "no-preference", recordVideo: { dir: tmp, size: VP } });
  const started = Date.now();
  // The dev server's toolbar sits over the switch (bottom centre) and would show in the video.
  await context.addInitScript(() => {
    const hide = () => { const s = document.createElement("style"); s.textContent = "astro-dev-toolbar{display:none!important}"; document.documentElement.append(s); };
    document.readyState === "loading" ? document.addEventListener("DOMContentLoaded", hide) : hide();
  });
  const page = await context.newPage();
  await page.goto(`${SITE}/`);
  await expect(page.getByLabel("Edit this page")).toBeVisible({ timeout: 30_000 });
  await page.waitForLoadState("networkidle");
  await page.waitForTimeout(6000); // the switch is a client:idle island: let it hydrate
  const from = (Date.now() - started) / 1000;
  const demo = new Demo(page);

  // The pill is position:fixed, which the zoom transform misplaces: show it at 1x, and keep the caption off it.
  await demo.moveTo(page.getByLabel("Edit this page"));
  await demo.pause(3000);
  await demo.click(page.getByLabel("Edit this page"));
  await demo.caption("Flip the switch to try the real Orso app");

  const frame = page.locator("iframe");
  await expect(frame).toBeVisible({ timeout: 60_000 });
  await expect(page.locator("[data-slot=title]", { hasText: "Demo mode" })).toBeVisible();
  await demo.pause(2500);
  const banner = page.locator("[data-slot=title]", { hasText: "Demo mode" });
  await demo.caption("The back arrow is visible in dark mode");
  await demo.zoomTo(page.getByRole("link", { name: "Back to site" }), { scale: 3.5 });
  await demo.pause(2200);
  await demo.caption("So is the demo notice");
  await demo.zoomTo(banner, { scale: 2.4 });
  await demo.pause(2600);
  await demo.zoomOut();
  await demo.pause(500);
  await demo.caption("The back arrow returns to the site");
  await demo.click(page.getByRole("link", { name: "Back to site" }));
  await expect(page.getByLabel("Edit this page")).toBeVisible({ timeout: 30_000 });
  await demo.pause(1800);

  await context.close();
  const raw = await page.video()!.path();
  fs.mkdirSync(path.dirname(OUT), { recursive: true });
  execFileSync("ffmpeg", ["-nostdin", "-y", "-loglevel", "error", "-ss", from.toFixed(2), "-i", raw, "-c:v", "libx264", "-crf", "20", "-pix_fmt", "yuv420p", "-movflags", "+faststart", "-an", OUT], { stdio: "inherit" });
});

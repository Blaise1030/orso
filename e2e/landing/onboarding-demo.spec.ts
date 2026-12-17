// Scratch (not committed): onboarding video, recorded in segments against the sandboxed daemon
// from .claude/skills/qa-onboarding-sandbox. Headed, so the user can type in the wizard's terminal.
//   SEGMENT=1 pnpm -C e2e exec playwright test -c landing/onboarding-demo.config.ts
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import { expect, test } from "@playwright/test";

import { Demo } from "./demokit/demokit";

const SB = process.env.SB ?? "/tmp/orso-clean";
const PORT = process.env.PORT ?? "7813";
const token = fs.readFileSync(path.join(SB, "token.txt"), "utf8").trim();
const SEGMENT = process.env.SEGMENT ?? "1";
const VP = { width: 1280, height: 720 };

/** Encode `raw`, dropping the `cuts` (seconds on the raw timeline) and the staging before `from`. */
function encode(raw: string, from: number, cuts: [number, number][], out: string) {
  const drop = cuts.map(([a, b]) => `between(t,${a.toFixed(2)},${b.toFixed(2)})`).join("+");
  const vf = cuts.length ? `select='gte(t,${from.toFixed(2)})*not(${drop})',setpts=N/FRAME_RATE/TB` : `select='gte(t,${from.toFixed(2)})',setpts=N/FRAME_RATE/TB`;
  execFileSync("ffmpeg", ["-nostdin", "-y", "-loglevel", "error", "-i", raw, "-vf", vf, "-c:v", "libx264", "-crf", "22", "-pix_fmt", "yuv420p", "-movflags", "+faststart", "-an", out], { stdio: "inherit" });
}

test(`onboarding segment ${SEGMENT}`, async ({ browser }) => {
  test.setTimeout(40 * 60_000);
  fs.mkdirSync(path.join(SB, "rec"), { recursive: true });
  const tmp = fs.mkdtempSync(path.join(SB, "rec", "raw-"));
  const context = await browser.newContext({ viewport: VP, deviceScaleFactor: 1, colorScheme: "light", recordVideo: { dir: tmp, size: VP } });
  const started = Date.now();
  const t = () => (Date.now() - started) / 1000;
  const page = await context.newPage();
  page.setDefaultTimeout(60_000);
  const cuts: [number, number][] = [];
  let from = 0;
  try {
    await page.goto(`http://orso.localhost:${PORT}/?t=${token}`);
    await expect(page.getByText("Set up your assistant.")).toBeVisible();
    await page.waitForTimeout(1500);
    from = t();
    const demo = new Demo(page);
    const runButtons = page.getByRole("button", { name: "Run", exact: true });

    if (SEGMENT === "1") {
      await demo.caption("A Mac with no developer tools yet");
      await demo.pause(2500);
      await demo.caption("Step 1: install an assistant. One click.");
      await demo.click(runButtons.first());
      await expect(page.getByText("OpenCode is installed")).toBeVisible({ timeout: 180_000 });
      await demo.caption("orso ran the installer for you");
      await demo.pause(2500);
      await demo.caption("Now sign in. This part needs you.");
      await demo.click(runButtons.first());
      const clickedAt = t();
      console.log("ACTION NEEDED: type in the terminal in the browser window to sign in to OpenCode");
      await demo.pause(6000);
      const next = page.getByTestId("onboarding-next");
      await expect(next).toBeEnabled({ timeout: 15 * 60_000 });
      const enabledAt = t();
      if (enabledAt - clickedAt > 20) cuts.push([clickedAt + 9, enabledAt - 3]);
      console.log("SIGNED IN: Continue is enabled");
      await demo.caption("Signed in. Continue unlocks.");
      await demo.pause(2500);
      await demo.caption(null);
    }
  } finally {
    await context.close();
  }
  const raw = await page.video()!.path();
  const out = path.join(SB, "rec", `seg${SEGMENT}.mp4`);
  encode(raw, from, cuts, out);
  console.log(`✓ ${out}`);
});

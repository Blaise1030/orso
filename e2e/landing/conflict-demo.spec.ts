/**
 * Product-demo video: a teammate and the writer edit the same paragraph, and the assistant
 * combines both edits. Recorded with demokit from the staged demo (see demo.ts).
 *
 *   pnpm -C e2e exec playwright test -c landing/conflict-demo.config.ts
 *   OUT=~/Desktop/orso-conflict.mp4 SCHEME=dark …
 *
 * The assistant is scripted (conflict_agent.py), like the landing page's other clips: the video
 * shows the flow, not a real model's answer.
 */
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";

import { expect, test, type Page } from "@playwright/test";

import { startChange } from "../fixtures/daemon";
import { showTask } from "../fixtures/orso";
import { Demo } from "./demokit/demokit";
import { openContext, POST, POST_FILE, previewReady, project, settle, startDemo, type Scheme } from "./demo";

const VP = { width: 1440, height: 810 };
const SCHEME = (process.env.SCHEME ?? "light") as Scheme;
const OUT = path.resolve((process.env.OUT ?? "~/Desktop/orso-conflict.mp4").replace(/^~/, os.homedir()));
const OPENING = "Launch week is here. The Orso Mac app is public, and every day this week brings something new for teams who keep their site in Git.";
const MINE = OPENING.replace("something new", "a walkthrough");
const GRACES = `${OPENING} Office hours move to Friday.`;

function git(cwd: string, args: string[]): string {
  return execFileSync("git", ["-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", ...args], { cwd, encoding: "utf8", stdio: "pipe" }).trim();
}

/** Wait until a preview frame at `urlPart` shows `text`. */
async function frameShows(page: Page, urlPart: string, text: string, timeout = 120_000): Promise<void> {
  const deadline = Date.now() + timeout;
  while (Date.now() < deadline) {
    for (const frame of page.frames()) {
      if (!new URL(frame.url(), "http://x").pathname.endsWith(urlPart)) continue;
      if (await frame.getByText(text).first().isVisible().catch(() => false)) return;
    }
    await page.waitForTimeout(400);
  }
  throw new Error(`no preview of ${urlPart} showed "${text}"`);
}

/** The post's opening paragraph in the preview, scrolled to the middle of the frame. */
async function openingParagraph(page: Page) {
  for (const frame of page.frames()) {
    if (!new URL(frame.url(), "http://x").pathname.endsWith("/blog/launch-week/")) continue;
    const paragraph = frame.locator("p", { hasText: "Launch week is here" }).first();
    if (!(await paragraph.isVisible().catch(() => false))) continue;
    await paragraph.evaluate((el) => el.scrollIntoView({ block: "center" }));
    await page.waitForTimeout(300);
    return paragraph;
  }
  throw new Error("the post's opening paragraph is not in a preview frame");
}

test("the assistant combines two edits to the same paragraph", async ({ browser }) => {
  test.setTimeout(20 * 60_000);
  const env = await startDemo("conflict_agent.py");
  const tmp = fs.mkdtempSync(path.join(env.tmp, "clip-"));
  const { context, page, started } = await openContext(browser, env, SCHEME, VP, tmp, async (p) => {
    await p.addInitScript(() => localStorage.setItem("orso.chat.panelLayout", "sidebar"));
  });
  page.setDefaultTimeout(60_000);
  let from = 0;
  try {
    // Staging: the post is live on main, the writer starts a task and edits its opening line.
    const post = path.join(env.projectDir, POST_FILE);
    fs.writeFileSync(post, POST);
    git(env.projectDir, ["add", POST_FILE]);
    git(env.projectDir, ["commit", "-m", "add the launch week post"]);
    git(env.projectDir, ["push", "origin", "main"]);
    await startChange(env, "Edit the launch week post");
    await page.goto(project(env, "preview"));
    await expect(page.getByTestId("active-change")).toHaveText("Edit the launch week post");
    fs.writeFileSync(post, POST.replace(OPENING, MINE));
    git(env.projectDir, ["add", POST_FILE]);
    git(env.projectDir, ["commit", "-m", "mention the walkthrough"]);
    await previewReady(page);
    const address = page.getByTestId("preview-address");
    await address.fill("/blog/launch-week/");
    await address.press("Enter");
    await frameShows(page, "/blog/launch-week/", "a walkthrough");
    await settle(page, 1200);
    await openingParagraph(page);

    // Grace edits the same paragraph on the live site.
    const pusher = path.join(env.tmp, "grace");
    git(env.tmp, ["clone", env.bareRemote, pusher]);
    fs.writeFileSync(path.join(pusher, POST_FILE), POST.replace(OPENING, GRACES));
    git(pusher, ["add", POST_FILE]);
    git(pusher, ["-c", "user.name=Grace", "-c", "user.email=g@example.com", "commit", "-m", "office hours move to Friday"]);
    git(pusher, ["push", "origin", "main"]);

    from = (Date.now() - started) / 1000;
    const demo = new Demo(page);
    await demo.pause(800);
    await demo.caption("You edited the opening line. Grace edited the same line on the live site.");
    await demo.zoomTo(await openingParagraph(page));
    await demo.pause(3500);
    await demo.zoomOut();
    await demo.caption("Sync with the live site");
    await showTask(page);
    await demo.click(page.getByTestId("task-status"));
    await demo.click(page.getByTestId("get-latest"));
    const panel = page.getByTestId("chat-panel");
    await expect(panel).toBeVisible({ timeout: 60_000 });
    await demo.caption("The assistant combines both edits");
    await expect(panel.getByTestId("sync-status").last()).toContainText("Done", { timeout: 60_000 });
    await demo.zoomTo(panel.getByTestId("sync-status").last());
    await demo.pause(2500);
    await demo.zoomOut();
    await demo.caption("Your line and Grace's line, in one paragraph");
    await frameShows(page, "/blog/launch-week/", "Office hours move to Friday", 180_000);
    await demo.zoomTo(await openingParagraph(page));
    await demo.pause(4000);
    await demo.zoomOut();
    await demo.caption(null);
    await demo.pause(800);
  } finally {
    await context.close();
  }
  const raw = await page.video()!.path();
  fs.mkdirSync(path.dirname(OUT), { recursive: true });
  execFileSync(
    "ffmpeg",
    ["-nostdin", "-y", "-loglevel", "error", "-ss", from.toFixed(2), "-i", raw, "-c:v", "libx264", "-crf", "20", "-pix_fmt", "yuv420p", "-movflags", "+faststart", "-an", OUT],
    { stdio: "inherit" },
  );
  console.log(`✓ ${OUT}`);
  await env.stop();
});

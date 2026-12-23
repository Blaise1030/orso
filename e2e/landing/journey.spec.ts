/**
 * Records one product-demo video of the whole orso journey from the staged demo (see demo.ts):
 * start a task → edit the post → ask the assistant → share for review → see what changed →
 * publish. Cursor, click ripples, zoom and captions come from the demokit skill.
 *
 *   pnpm -C e2e exec playwright test -c landing/journey.config.ts
 *   OUT=~/Desktop/orso-journey.mp4 SCHEME=dark …
 *
 * One continuous recording; only the "on camera" segments are kept and joined with short
 * crossfades, so loading and staging never show.
 */
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";

import { test, type Frame, type Page } from "@playwright/test";

import { Demo, loadTheme } from "./demokit/demokit";
import { pushPullHead } from "../fixtures/daemon";
import { showTask } from "../fixtures/orso";
import { openContext, POST, POST_FILE, previewReady, project, settle, startDemo, TASK, type Scheme } from "./demo";

const VP = { width: 1440, height: 810 };
const SCHEME = (process.env.SCHEME ?? "light") as Scheme;
const OUT = path.resolve((process.env.OUT ?? "~/Desktop/orso-journey.mp4").replace(/^~/, os.homedir()));
const THEME = path.join(import.meta.dirname, "demo-theme.json");
const FADE = 0.45;
const REVIEW_PR = 7;
const EDITED = "Five days of releases, walkthroughs and office hours, and where to find each one.";
const REQUEST = "Make this shorter and easier to scan";
const INTRO = "Orso lets your content team edit the site in your repo.";
const SECTION = fs
  .readFileSync(path.join(import.meta.dirname, "demo_agent.py"), "utf8")
  .match(/SECTION = """([\s\S]*?)"""/)![1]!;

/** A preview frame whose path ends with `urlPart` and shows `text`. */
async function frameShows(page: Page, urlPart: string, text: string, timeout = 120_000): Promise<void> {
  const deadline = Date.now() + timeout;
  while (Date.now() < deadline) {
    for (const frame of page.frames()) {
      if (!new URL(frame.url(), "http://x").pathname.endsWith(urlPart)) continue;
      if (await frame.evaluate((t) => (document.body?.innerText ?? "").includes(t), text).catch(() => false)) return;
    }
    await page.waitForTimeout(250);
  }
  throw new Error(`the preview at ${urlPart} never showed "${text}"`);
}

/** The visible preview frame showing the site's home page. */
async function landingFrame(page: Page, timeout = 60_000): Promise<Frame> {
  const deadline = Date.now() + timeout;
  while (Date.now() < deadline) {
    for (const frame of page.frames()) {
      if (frame === page.mainFrame() || new URL(frame.url(), "http://x").pathname !== "/") continue;
      if (await frame.frameElement().then((el) => el.isVisible()).catch(() => false)) return frame;
    }
    await page.waitForTimeout(250);
  }
  throw new Error("no visible preview of the home page");
}

async function landingShows(page: Page, text: string, timeout = 120_000): Promise<Frame> {
  const deadline = Date.now() + timeout;
  while (Date.now() < deadline) {
    const frame = await landingFrame(page, 5_000).catch(() => null);
    if (frame && (await frame.evaluate((t) => (document.body?.innerText ?? "").includes(t), text).catch(() => false))) return frame;
    await page.waitForTimeout(250);
  }
  throw new Error(`the home page never showed "${text}"`);
}

/** Point the Preview tab's address bar at `to` (off camera). */
async function previewAt(page: Page, to: string, text: string): Promise<void> {
  const address = page.getByTestId("preview-address");
  await address.fill(to);
  await address.press("Enter");
  if (to === "/") await landingFrame(page);
  else await frameShows(page, to, text);
  await settle(page, 1200);
}

test("orso journey demo", async ({ browser }) => {
  test.setTimeout(30 * 60_000);
  const env = await startDemo();
  const tmp = fs.mkdtempSync(path.join(env.tmp, "journey-"));
  const raw = path.join(fs.mkdtempSync(path.join(os.tmpdir(), "orso-journey-")), "raw.webm");
  const { context, page, started } = await openContext(browser, env, SCHEME, VP, tmp, (p) =>
    p.addInitScript(() => localStorage.setItem("orso.chat.panelLayout", "sidebar")),
  );
  page.setDefaultTimeout(60_000);
  const now = () => (Date.now() - started) / 1000;
  const segments: [number, number][] = [];
  let demo!: Demo;
  /** Film one beat: everything `act` does is kept; whatever happens between beats is cut. */
  const beat = async (name: string, caption: string, act: () => Promise<void>) => {
    console.log(`· ${Math.round(now())}s ${name}`);
    await demo.caption(caption);
    await demo.pause(500);
    const from = now() - 0.4;
    await act();
    await demo.zoomOut();
    segments.push([from, now()]);
  };

  try {
    // Staging: the project's Preview on the blog.
    await page.goto(project(env, "preview"));
    await previewReady(page);
    await previewAt(page, "/blog/", "Introducing Orso");
    demo = new Demo(page, { theme: loadTheme(THEME) });

    await beat("start a task", "Start a task for each change", async () => {
      await showTask(page);
      await demo.click(page.getByTestId("changes-menu"));
      await demo.click(page.getByTestId("new-change"));
      await demo.zoomTo(page.getByRole("dialog"), { scale: 1.6 });
      await demo.type(page.getByTestId("new-change-title"), TASK.title);
      await demo.click(page.getByTestId("new-change-description"));
      await page.keyboard.type(TASK.description, { delay: 12 });
      await demo.pause(500);
      await demo.click(page.getByRole("button", { name: "Create task", exact: true }));
      await page.getByTestId("task-picker-group").getByText("Launch week").waitFor();
      await demo.pause(900);
    });

    // Off camera: the post on the task, open in Content beside its preview.
    fs.writeFileSync(path.join(env.projectDir, POST_FILE), POST);
    await page.goto(project(env, `content/blog/${TASK.slug}`));
    await page.getByTestId("content-form").waitFor();
    const split = page.getByTestId("content-split-preview");
    if ((await split.getAttribute("aria-pressed")) !== "true") await split.click();
    await frameShows(page, `/blog/${TASK.slug}/`, "What’s shipping");
    await settle(page, 1500);

    await beat("edit", "Edit the real site, with a live preview", async () => {
      const description = page.getByTestId("content-fields").getByRole("textbox", { name: /Description/ }).first();
      await demo.zoomTo(description, { scale: 1.7, padding: 90 });
      await demo.click(description);
      await page.keyboard.press("ControlOrMeta+A");
      await page.keyboard.type(EDITED, { delay: 35 });
      await demo.pause(400);
      await demo.zoomOut();
      await demo.click(page.getByTestId("content-save"));
      await frameShows(page, `/blog/${TASK.slug}/`, EDITED, 30_000).catch(async () => {
        for (const f of page.frames()) if (f.url().includes(`/blog/${TASK.slug}/`)) await f.evaluate(() => location.reload()).catch(() => {});
        await frameShows(page, `/blog/${TASK.slug}/`, EDITED, 60_000);
      });
      await demo.pause(1500);
    });

    // Off camera: the home page in the Preview tab.
    await page.goto(project(env, "preview"));
    await previewReady(page);
    await previewAt(page, "/", "");

    await beat("assistant", "Point at anything and ask the assistant", async () => {
      const chat = await page.getByTestId("chat-panel").innerText();
      const real = chat.match(/\b(Claude|Codex|Cursor|OpenCode|Gemini|Copilot)\b/);
      if (real) throw new Error(`the composer offers a real assistant (${real[1]}); the demo only drives the scripted one`);
      const frame = await landingFrame(page);
      await demo.click(page.getByTestId("element-picker"));
      await demo.moveTo(frame.locator("#product h1").first());
      await demo.pause(500);
      await demo.click(frame.locator("#product h1 + p").first());
      await demo.pause(600);
      await demo.type(page.getByTestId("chat-input"), REQUEST, { delay: 35 });
      await page.keyboard.press("Enter");
      await page.getByTestId("chat-message").filter({ hasText: "Check the preview" }).waitFor({ timeout: 120_000 });
      const updated = await landingShows(page, INTRO, 60_000);
      await demo.caption("The change lands in the preview");
      await demo.zoomTo(updated.locator("#product h1 + p").first(), { scale: 1.7, padding: 120 });
      await demo.pause(2000);
    });

    // Off camera: commit the post the way a checkpoint would, and stage the pull request.
    {
      const post = path.join(env.projectDir, POST_FILE);
      if (!fs.readFileSync(post, "utf8").includes("## Launch timeline")) fs.appendFileSync(post, SECTION);
      const git = (...args: string[]) =>
        execFileSync("git", ["-c", "user.name=Demo", "-c", "user.email=demo@example.com", "-c", "commit.gpgsign=false", ...args], { cwd: env.projectDir });
      git("add", "-A");
      git("commit", "-q", "--allow-empty", "-m", "Add the Launch week post");
    }
    await previewAt(page, "/blog/", "Introducing Orso");
    const previewOrigin = new URL((await page.getByTestId("preview-frame").getAttribute("src"))!).origin;
    env.github.setPrStatus({ draft: false, deployment: { environment_url: `${previewOrigin}/blog/${TASK.slug}/` } });

    await beat("share", "Share it for review in one click", async () => {
      await showTask(page);
      await demo.click(page.getByTestId("task-status"));
      await demo.click(page.getByTestId("share-preview"));
      await page.locator('[data-testid="task-status"]:not([data-state="unshared"])').waitFor({ timeout: 60_000 });
      await demo.zoomTo(page.getByTestId("task-status"), { scale: 1.8, padding: 120 });
      await demo.pause(1500);
    });

    // Off camera: the teammate's view of the same change, in Reviews.
    const sha = pushPullHead(env, REVIEW_PR, POST_FILE, POST + SECTION);
    env.github.addReviewPr({ number: REVIEW_PR, title: TASK.title, author: "maya", labels: ["orso"], headSha: sha, body: TASK.description });
    await page.goto(project(env, `review/${REVIEW_PR}/files`));
    await page.getByText("What changed", { exact: true }).waitFor({ timeout: 180_000 });
    await settle(page, 2500);

    await beat("diff", "Reviewers see exactly what changed", async () => {
      await demo.click(page.getByText("What changed", { exact: true }));
      await page.getByText("launch-week.md").first().waitFor({ timeout: 60_000 });
      await demo.pause(900);
      const added = page.getByText("Launch timeline").first();
      if (await added.isVisible().catch(() => false)) {
        await demo.moveTo(added);
        await demo.zoomTo(added, { scale: 1.6, padding: 200 });
      }
      await demo.pause(2200);
    });

    // Off camera: approved at the task branch's tip.
    const tip = execFileSync("git", ["rev-parse", `refs/heads/content/${TASK.slug}`], { cwd: env.bareRemote, encoding: "utf8" }).trim();
    env.github.setPrStatus({ draft: false, reviews: [{ user: { login: "maya" }, state: "APPROVED", body: "Looks great.", commit_id: tip }] });
    await page.goto(project(env, "preview"));
    await previewReady(page);
    await page.locator('[data-testid="task-status"][data-state="approved"]').waitFor({ timeout: 60_000 });
    await settle(page, 800);

    await beat("approved", "Approved? Publish it", async () => {
      await showTask(page);
      await demo.click(page.getByTestId("task-status"));
      await demo.pause(700);
      // The stub can't merge: press Publish visually, then cut to the merged state.
      const publish = page.getByTestId("publish-change");
      if (await publish.isVisible().catch(() => false)) {
        await demo.moveTo(publish);
        await demo.pause(250);
        await page.evaluate(() => (window as any).__demo.press());
        await demo.pause(600);
      } else {
        await demo.pause(1500);
      }
    });

    await page.keyboard.press("Escape");
    env.github.setPrStatus({ merged: true, state: "closed" });
    await page.reload();
    await previewReady(page);
    await page.locator('[data-testid="task-status"][data-state="merged"]').waitFor({ timeout: 60_000 });
    await settle(page, 800);

    await beat("published", "Live on your site", async () => {
      await showTask(page);
      await demo.click(page.getByTestId("task-status"));
      await demo.pause(2400);
    });
    await demo.caption(null);
  } catch (error) {
    await page.screenshot({ path: path.join(os.tmpdir(), "journey-failure.png") }).catch(() => {});
    console.error(`failure screenshot: ${path.join(os.tmpdir(), "journey-failure.png")}`);
    throw error;
  } finally {
    await context.close();
    // The recording lives under env.tmp, which env.stop() deletes: keep a copy first.
    await page.video()!.saveAs(raw);
    await env.stop();
  }

  // Cut the beats out of the raw recording and join them with crossfades.
  fs.mkdirSync(path.dirname(OUT), { recursive: true });
  const parts = segments.map(([a, b], i) => `[0:v]trim=start=${a.toFixed(2)}:end=${b.toFixed(2)},setpts=PTS-STARTPTS,fps=30[s${i}]`);
  let last = "s0";
  let length = segments[0]![1] - segments[0]![0];
  for (let i = 1; i < segments.length; i++) {
    const out = i === segments.length - 1 ? "v" : `x${i}`;
    parts.push(`[${last}][s${i}]xfade=transition=fade:duration=${FADE}:offset=${(length - FADE).toFixed(2)}[${out}]`);
    length += segments[i]![1] - segments[i]![0] - FADE;
    last = out;
  }
  execFileSync(
    "ffmpeg",
    ["-nostdin", "-y", "-loglevel", "error", "-i", raw, "-filter_complex", parts.join(";"), "-map", segments.length > 1 ? "[v]" : "[s0]",
      "-c:v", "libx264", "-crf", "18", "-preset", "slow", "-pix_fmt", "yuv420p", "-movflags", "+faststart", OUT],
    { stdio: ["ignore", "inherit", "inherit"], timeout: 600_000 },
  );
  console.log(`✓ ${OUT} (${length.toFixed(1)} s, ${(fs.statSync(OUT).size / 1e6).toFixed(1)} MB)`);
});

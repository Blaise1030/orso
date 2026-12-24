/**
 * Captures every landing-page visual from the staged demo, once per colour scheme.
 *
 *   just landing-shots     (or: pnpm -C e2e exec playwright test -c landing/playwright.config.ts)
 *   SCHEMES=dark … / ONLY=task-new,hero-workspace … / ORSO_BIN=<another orso build> …
 *
 * Writes site/src/assets/app/<id>-<scheme>.png (2x stills) and site/public/app/<id>-<scheme>.webm
 * (clips, trimmed to the action). Every step waits for the state it shows, so a capture never
 * lands half-staged: a missing state fails the run instead.
 */
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";

import { test, type Browser, type Frame, type Page } from "@playwright/test";

import { api, pushPullHead, type orsoEnv } from "../fixtures/daemon";
import { openTaskMenu } from "../fixtures/orso";
import {
  IMG_DIR,
  openContext,
  POST,
  POST_FILE,
  previewReady,
  project,
  settle,
  startDemo,
  TASK,
  VIDEO_DIR,
  type Scheme,
} from "./demo";

/**
 * Windows are sized near the width each shot is shown at on the page (~68rem for the hero, the
 * task steps and the diff), so the UI reads at a legible size instead of a desktop shrunk down.
 */
const WIDE = { width: 1280, height: 720 };
/** The hero: a little wider, so the header keeps the task picker whole beside the docked assistant. */
const HERO = { width: 1440, height: 810 };
const CARD = { width: 960, height: 720 };
/** The Projects screen: a narrow centred column, tall enough to show the template card whole. */
const PROJECTS = { width: 800, height: 760 };
const SCHEMES = (process.env.SCHEMES ?? "light,dark").split(",") as Scheme[];
const ONLY = process.env.ONLY?.split(",");
const want = (id: string) => !ONLY || ONLY.includes(id);
const FAILURES = process.env.LANDING_SCRATCH ?? os.tmpdir();
const REVIEW_PR = 7;
const EDITED = "Five days of releases, walkthroughs and office hours, and where to find each one.";

/** The section the demo assistant adds, as it lands in the post (for the reviewer's copy). */
const SECTION = fs
  .readFileSync(path.join(import.meta.dirname, "demo_agent.py"), "utf8")
  .match(/SECTION = """([\s\S]*?)"""/)![1]!;

async function still(page: Page, id: string, scheme: Scheme): Promise<void> {
  if (!want(id)) return;
  fs.mkdirSync(IMG_DIR, { recursive: true });
  const file = path.join(IMG_DIR, `${id}-${scheme}.png`);
  await page.screenshot({ path: file, animations: "disabled", caret: "hide" });
  console.log(`✓ ${path.relative(process.cwd(), file)}`);
}

/**
 * Record `act` in a fresh tab and keep only the part after `prepare`, re-encoded small. The
 * still for the same id is taken separately at 2x.
 */
async function clip(
  browser: Browser,
  env: orsoEnv,
  scheme: Scheme,
  id: string,
  viewport: { width: number; height: number },
  prepare: (page: Page) => Promise<void>,
  act: (page: Page) => Promise<void>,
  setup?: (page: Page) => Promise<void>,
): Promise<boolean> {
  if (!want(id)) return false;
  const tmp = fs.mkdtempSync(path.join(env.tmp, "clip-"));
  const { context, page, started } = await openContext(browser, env, scheme, viewport, tmp, setup);
  page.setDefaultTimeout(60_000);
  let from = 0;
  try {
    await prepare(page);
    from = (Date.now() - started) / 1000;
    await act(page);
    await page.waitForTimeout(1500);
  } catch (error) {
    await page.screenshot({ path: path.join(FAILURES, `failure-${id}-${scheme}.png`) }).catch(() => {});
    throw error;
  } finally {
    await closeWithin(context);
  }
  const raw = await page.video()!.path();
  fs.mkdirSync(VIDEO_DIR, { recursive: true });
  const out = path.join(VIDEO_DIR, `${id}-${scheme}.webm`);
  execFileSync(
    "ffmpeg",
    [
      "-nostdin", "-y", "-loglevel", "error", "-ss", from.toFixed(2), "-i", raw,
      "-c:v", "libvpx-vp9", "-crf", "38", "-b:v", "0", "-row-mt", "1", "-deadline", "realtime", "-cpu-used", "8", "-an", out,
    ],
    { stdio: ["ignore", "inherit", "inherit"], timeout: 300_000 },
  );
  console.log(`✓ ${path.relative(process.cwd(), out)} (${(fs.statSync(out).size / 1e6).toFixed(1)} MB)`);
  return true;
}

/** Wait until the post's page (the preview beside the Content editor) shows `text`. */
const postShows = (page: Page, text: string, timeout = 120_000) => frameShows(page, `/blog/${TASK.slug}/`, text, timeout);

/**
 * Wait until a preview frame at `urlPart` shows `text`. Frames are found by URL rather than by
 * locator: the Preview tab keeps a hidden frame mounted and previews re-key their iframe on save.
 */
async function frameShows(page: Page, urlPart: string, text: string, timeout = 120_000): Promise<void> {
  const deadline = Date.now() + timeout;
  while (Date.now() < deadline) {
    for (const frame of page.frames()) {
      if (!new URL(frame.url(), "http://x").pathname.endsWith(urlPart)) continue;
      const found = await frame
        .evaluate((t) => (document.body?.innerText ?? "").includes(t), text)
        .catch(() => false);
      if (found) return;
    }
    await page.waitForTimeout(250);
  }
  throw new Error(`the preview at ${urlPart} never showed "${text}"`);
}

/** The hero's request about the picked paragraph, and the intro the demo assistant writes for it. */
const REQUEST = "Make this shorter and easier to scan";
const INTRO = "Orso lets your content team edit the site in your repo.";

/** The visible preview frame showing the site's home page (not a hidden or other page's frame). */
async function landingFrame(page: Page, timeout = 60_000): Promise<Frame> {
  const deadline = Date.now() + timeout;
  while (Date.now() < deadline) {
    for (const frame of page.frames()) {
      if (frame === page.mainFrame() || new URL(frame.url(), "http://x").pathname !== "/") continue;
      const visible = await frame.frameElement().then((el) => el.isVisible()).catch(() => false);
      if (visible) return frame;
    }
    await page.waitForTimeout(250);
  }
  throw new Error("no visible preview of the home page");
}

/** Wait until the home page in the preview shows `text`. */
async function landingShows(page: Page, text: string, timeout = 120_000): Promise<void> {
  const deadline = Date.now() + timeout;
  while (Date.now() < deadline) {
    const frame = await landingFrame(page, 5_000).catch(() => null);
    const found = await frame?.evaluate((t) => (document.body?.innerText ?? "").includes(t), text).catch(() => false);
    if (found) return;
    await page.waitForTimeout(250);
  }
  throw new Error(`the home page never showed "${text}"`);
}

/** The Preview tab on the site's home page. */
async function openLanding(env: orsoEnv, page: Page): Promise<void> {
  await page.goto(project(env, "preview"));
  await previewReady(page);
  const address = page.getByTestId("preview-address");
  await address.fill("/");
  await address.press("Enter");
  await landingFrame(page);
  await settle(page, 1500);
}

/**
 * Pick the hero's intro with the element picker the way a writer would: sweep over the hero so
 * the highlight moves from the headline to the whole text block, settle on the intro, click it.
 */
async function pickIntro(page: Page): Promise<void> {
  const frame = await landingFrame(page);
  await page.getByTestId("element-picker").click();
  await page.waitForTimeout(600);
  const block = (await frame.locator("#product h1").first().locator("xpath=..").boundingBox())!;
  const headline = (await frame.locator("#product h1").first().boundingBox())!;
  const intro = (await frame.locator("#product h1 + p").first().boundingBox())!;
  const right = block.x + block.width - 24;
  await page.mouse.move(right, headline.y + headline.height / 2, { steps: 20 });
  await page.waitForTimeout(900);
  await page.mouse.move(right, intro.y + intro.height / 2, { steps: 18 });
  await page.waitForTimeout(900);
  await page.mouse.move(intro.x + intro.width / 2, intro.y + intro.height / 2, { steps: 22 });
  await page.waitForTimeout(1000);
  await page.mouse.click(intro.x + intro.width / 2, intro.y + intro.height / 2);
  await page.getByTestId("chat-panel").getByText(/\bp\b|paragraph/i).first().waitFor({ timeout: 10_000 }).catch(() => {});
  await page.waitForTimeout(800);
}

/** Close a context, but never wait on a wedged one for more than a minute. */
async function closeWithin(context: import("@playwright/test").BrowserContext): Promise<void> {
  await Promise.race([
    context.close(),
    new Promise((_, reject) => setTimeout(() => reject(new Error("closing the browser context took over a minute")), 60_000)),
  ]);
}

/** Docked assistant beside the workspace (the hero), instead of the floating message box. */
async function docked(page: Page): Promise<void> {
  await page.addInitScript(() => localStorage.setItem("orso.chat.panelLayout", "sidebar"));
}

/** Refuse to send unless the composer is on the scripted demo assistant, never a real one. */
async function scriptedAssistantOnly(page: Page): Promise<void> {
  const text = await page.getByTestId("chat-panel").innerText();
  const real = text.match(/\b(Claude|Codex|Cursor|OpenCode|Gemini|Copilot)\b/);
  if (real) throw new Error(`the composer offers a real assistant (${real[1]}); the demo only drives the scripted one`);
}

async function openEntry(env: orsoEnv, page: Page, split: boolean): Promise<void> {
  await page.goto(project(env, `content/blog/${TASK.slug}`));
  await page.getByTestId("content-form").waitFor();
  const toggle = page.getByTestId("content-split-preview");
  if (split && (await toggle.getAttribute("aria-pressed")) !== "true") await toggle.click();
  if (split) {
    await blogShows(env, page, `/blog/${TASK.slug}/`, "What’s shipping");
  }
  await settle(page, 1500);
}

/** Reload the frames showing `urlPart` (by default the post). */
async function reloadPost(page: Page, urlPart = `/blog/${TASK.slug}/`): Promise<void> {
  for (const frame of page.frames()) {
    if (new URL(frame.url(), "http://x").pathname.endsWith(urlPart)) await frame.evaluate(() => location.reload()).catch(() => {});
  }
}

/**
 * Wait until the blog page at `urlPart` shows `text`. Astro's dev server sometimes starts without
 * syncing its content (an empty blog, or a 404 for a new post); restart it once then.
 */
async function blogShows(env: orsoEnv, page: Page, urlPart: string, text: string): Promise<void> {
  await frameShows(page, urlPart, text, 30_000).catch(async () => {
    console.log(`· the preview at ${urlPart} lacks "${text}"; restarting the dev server`);
    const res = await api(env.origin, env.token, "POST", `/api/projects/${env.projectId}/devserver/restart`);
    if (!res.ok) throw new Error(`devserver restart failed: ${res.status} ${await res.text()}`);
    await previewReady(page);
    await reloadPost(page, urlPart);
    await frameShows(page, urlPart, text, 180_000);
  });
}

/** Show the last conversation in the docked chat instead of a fresh one. */
async function reopenLatestChat(page: Page): Promise<void> {
  const history = page.getByTestId("chat-history-toggle");
  await history.click();
  await page.getByTestId("chat-history-item").first().click();
  await page.getByTestId("chat-message").filter({ hasText: "Check the preview" }).waitFor();
  await settle(page, 1000);
}

/** Point the Preview tab at the blog, so panels open over a page of posts, not this landing page. */
async function showBlog(env: orsoEnv, page: Page): Promise<void> {
  const address = page.getByTestId("preview-address");
  await address.fill("/blog/");
  await address.press("Enter");
  await blogShows(env, page, "/blog/", "Introducing Orso");
  await settle(page, 1200);
}

async function openStatus(page: Page, state: string): Promise<void> {
  await page.locator(`[data-testid="task-status"][data-state="${state}"]`).waitFor({ timeout: 60_000 });
  await openTaskMenu(page);
  await settle(page, 800);
}

async function createTask(page: Page): Promise<void> {
  await page.keyboard.press("ControlOrMeta+n");
  await page.getByTestId("new-change-title").fill(TASK.title);
  await page.getByTestId("new-change-description").fill(TASK.description);
  await page.getByRole("button", { name: "Create task", exact: true }).click();
  await page.getByTestId("task-picker-group").getByText("Launch week").waitFor();
}

async function capture(browser: Browser, scheme: Scheme): Promise<void> {
  const env = await startDemo();
  const { context, page } = await openContext(browser, env, scheme, WIDE);
  page.setDefaultTimeout(60_000);
  const began = Date.now();
  const stage = (name: string) => console.log(`· ${scheme} ${Math.round((Date.now() - began) / 1000)}s ${name}`);
  try {
    stage("projects");
    // Setup: the Projects screen, where you open the repo.
    await page.setViewportSize(PROJECTS);
    await page.goto(env.origin + "/");
    await page.getByTestId("home-actions").waitFor();
    await settle(page, 2500);
    await still(page, "setup-projects", scheme);

    await page.setViewportSize(WIDE);
    await page.goto(project(env, "preview"));
    await previewReady(page);
    await showBlog(env, page);
    const previewOrigin = new URL((await page.getByTestId("preview-frame").getAttribute("src"))!).origin;

    stage("start a task");
    // 1. Start a task.
    await page.setViewportSize(CARD);
    await page.keyboard.press("ControlOrMeta+n");
    await page.getByTestId("new-change-title").fill(TASK.title);
    await page.getByTestId("new-change-description").fill(TASK.description);
    await settle(page, 600);
    await still(page, "task-new", scheme);
    await page.getByRole("button", { name: "Cancel", exact: true }).click();
    await page.getByTestId("new-change-title").waitFor({ state: "hidden" });
    const recorded = await clip(browser, env, scheme, "task-new", CARD,
      async (p) => {
        await p.goto(project(env, "preview"));
        await previewReady(p);
        await showBlog(env, p);
      },
      async (p) => {
        await p.keyboard.press("ControlOrMeta+n");
        await p.waitForTimeout(500);
        await p.getByTestId("new-change-title").pressSequentially(TASK.title, { delay: 45 });
        await p.getByTestId("new-change-description").pressSequentially(TASK.description, { delay: 12 });
        await p.waitForTimeout(400);
        await p.getByRole("button", { name: "Create task", exact: true }).click();
        await p.getByTestId("task-picker-group").getByText("Launch week").waitFor();
        // End on the task's own preview of the blog, not its "Starting dev server…" spinner.
        await frameShows(p, "/blog/", "Introducing Orso");
      });
    if (!recorded) await createTask(page);
    await page.reload();
    await page.getByTestId("task-picker-group").getByText("Launch week").waitFor();

    stage("edit");
    // 2. Edit: the post on the task, with the preview beside the form.
    fs.writeFileSync(path.join(env.projectDir, POST_FILE), POST);
    // Wide: the form and the preview share the window, and narrower squeezes the preview.
    await page.setViewportSize(WIDE);
    await openEntry(env, page, true);
    await still(page, "task-edit", scheme);
    await clip(browser, env, scheme, "task-edit", WIDE,
      (p) => openEntry(env, p, true),
      async (p) => {
        const description = p.getByTestId("content-fields").getByRole("textbox", { name: /Description/ }).first();
        await description.click();
        await p.keyboard.press("ControlOrMeta+A");
        await p.keyboard.type(EDITED, { delay: 40 });
        await p.waitForTimeout(600);
        await p.getByTestId("content-save").click();
        // Astro's dev server sometimes misses a content save; reload the post's frame then.
        await postShows(p, EDITED, 20_000).catch(async () => {
          await reloadPost(p);
          await postShows(p, EDITED, 60_000);
        });
        await p.waitForTimeout(1500);
      });

    stage("hero");
    // Hero: pick the landing page's intro in the preview, ask for a change, watch it land.
    const asked = await clip(browser, env, scheme, "hero-workspace", HERO,
      (p) => openLanding(env, p),
      async (p) => {
        await scriptedAssistantOnly(p);
        await pickIntro(p);
        await p.getByTestId("chat-input").click();
        await p.keyboard.type(REQUEST, { delay: 35 });
        await p.keyboard.press("Enter");
        await p.getByTestId("chat-message").filter({ hasText: "Check the preview" }).waitFor();
        await landingShows(p, INTRO, 60_000);
        await p.waitForTimeout(2000);
      },
      docked);
    if (asked) {
      const hero = await openContext(browser, env, scheme, HERO, undefined, docked);
      hero.page.setDefaultTimeout(60_000);
      await openLanding(env, hero.page);
      await landingShows(hero.page, INTRO, 60_000);
      await reopenLatestChat(hero.page);
      await still(hero.page, "hero-workspace", scheme);
      await hero.context.close();
    }
    // The later steps need the post's Launch timeline committed on the task (Share preview needs a
    // commit, and Publish shows its lines): save it the way a checkpoint would.
    {
      const post = path.join(env.projectDir, POST_FILE);
      if (!fs.readFileSync(post, "utf8").includes("## Launch timeline")) fs.appendFileSync(post, SECTION);
      const git = (...args: string[]) =>
        execFileSync("git", ["-c", "user.name=Demo", "-c", "user.email=demo@example.com", "-c", "commit.gpgsign=false", ...args], { cwd: env.projectDir });
      git("add", "-A");
      git("commit", "-q", "--allow-empty", "-m", "Add the Launch week post");
    }

    stage("review");
    env.github.setPrStatus({ draft: false, deployment: { environment_url: `${previewOrigin}/blog/${TASK.slug}/` } });
    // 3. You review it: a teammate's task in the Reviews inbox.
    const sha = pushPullHead(env, REVIEW_PR, POST_FILE, POST + SECTION);
    env.github.addReviewPr({
      number: REVIEW_PR,
      title: TASK.title,
      author: "maya",
      labels: ["orso"],
      headSha: sha,
      body: TASK.description,
      comments: [{ author: "maya", body: "Ready for a look. The timeline section is new, and the preview has it at the top of the post." }],
    });
    // Other teammates' tasks, so the inbox reads like a team's.
    const pricing = pushPullHead(env, REVIEW_PR + 1, "src/content/blog/en/introducing-orso.md", "\n");
    env.github.addReviewPr({ number: REVIEW_PR + 1, title: "Update the pricing FAQ", author: "sam", headSha: pricing, labels: ["orso"] });
    const help = pushPullHead(env, REVIEW_PR + 2, "src/content/blog/en/introducing-orso.md", "\n\n");
    env.github.addReviewPr({ number: REVIEW_PR + 2, title: "New help article: Connect GitHub", author: "ana", headSha: help, labels: ["orso"] });
    const refresh = pushPullHead(env, REVIEW_PR + 3, "src/content/blog/en/introducing-orso.md", "\n\n\n");
    env.github.addReviewPr({ number: REVIEW_PR + 3, title: "Refresh the homepage hero", author: "lee", headSha: refresh, labels: ["orso"] });
    // Every review slide is a desktop window, like the rest of the full-width step shots.
    await page.setViewportSize(WIDE);
    await page.goto(project(env, "preview"));
    await previewReady(page);
    // As the e2e review spec does: wait for the badge to count the task, then open Reviews.
    await page.getByTestId("place-review").click();
    await page.getByTestId("review-item").filter({ hasText: "Launch week" }).waitFor({ timeout: 180_000 });
    await settle(page, 1200);
    await still(page, "review-inbox", scheme);
    await page.getByTestId("review-item").filter({ hasText: "Launch week" }).click();
    await page.getByTestId("review-timeline-comment").first().waitFor();
    await settle(page, 1200);
    await still(page, "review-conversation", scheme);
    await page.goto(project(env, `review/${REVIEW_PR}/files`));
    await page.getByText("What changed", { exact: true }).click();
    await page.getByText("launch-week.md").first().waitFor();
    await settle(page, 1500);
    await still(page, "review-changes", scheme);
    // Every edit is a diff: the same view for "GitHub is the CMS".
    await still(page, "repo-diff", scheme);

    stage("share preview");
    // Share preview: the task becomes a pull request.
    await page.goto(project(env, "preview"));
    await previewReady(page);
    await openTaskMenu(page);
    await page.getByTestId("share-preview").click();
    await page
      .locator('[data-testid="task-status"]:not([data-state="unshared"])')
      .waitFor({ timeout: 60_000 })
      .catch(async (error) => {
        console.log("PULLS", JSON.stringify(env.github.pullsPosts()).slice(0, 300));
        throw error;
      });

    stage("publish");
    // The whole 4:3 window, so the post shows beside the status menu instead of being cut off.
    await page.setViewportSize(CARD);
    // 4. Publish: approved, then merged.
    // Approved at the task branch's tip (an approval of an older commit reads as stale).
    const tip = execFileSync("git", ["rev-parse", `refs/heads/content/${TASK.slug}`], { cwd: env.bareRemote, encoding: "utf8" }).trim();
    env.github.setPrStatus({
      draft: false,
      reviews: [{ user: { login: "maya" }, state: "APPROVED", body: "Looks great.", commit_id: tip }],
    });
    await page.goto(project(env, "preview"));
    await previewReady(page);
    await openStatus(page, "approved");
    await still(page, "task-publish", scheme);
    await page.keyboard.press("Escape");
    env.github.setPrStatus({ merged: true, state: "closed" });
    await page.reload();
    await previewReady(page);
    await openStatus(page, "merged");
    await still(page, "task-merged", scheme);
  } catch (error) {
    const file = path.join(FAILURES, `failure-${scheme}.png`);
    await page.screenshot({ path: file }).catch(() => {});
    console.error(`failure screenshot: ${file}`);
    throw error;
  } finally {
    await context.close();
    await env.stop();
  }
}

for (const scheme of SCHEMES) {
  test(`landing captures (${scheme})`, async ({ browser }) => {
    await capture(browser, scheme);
  });
}

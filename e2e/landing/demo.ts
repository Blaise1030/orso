/**
 * The staged demo behind the landing page's captures: a local orso against the GitHub stub, a
 * copy of this repo's marketing site as the project, and a scripted assistant. Nothing touches
 * real GitHub or runs a model.
 */
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

import type { Browser, BrowserContext, Page } from "@playwright/test";

import { startorso, type orsoEnv } from "../fixtures/daemon";

export const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../..");
export const IMG_DIR = path.join(ROOT, "site/src/assets/app");
export const VIDEO_DIR = path.join(ROOT, "site/public/app");

/** The task every capture follows, from first edit to Publish. */
export const TASK = {
  title: "New post: Launch week",
  description: "A post for launch week, with the timeline for the release, the walkthrough and office hours.",
  slug: "launch-week",
};
/** The scripted assistant's id (e2e/landing/demo_agent.py). */
export const ASSISTANT = "assistant";
export const POST_FILE = "src/content/blog/en/launch-week.md";
export const POST = `---
title: Launch week
description: Everything shipping this week, and where to see it first.
pubDate: "2026-12-08"
categories: [announcements]
tags: [announcement]
---

Launch week is here. The Orso Mac app is public, and every day this week brings something new for teams who keep their site in Git.

## What's shipping

Tasks, reviews and Publish come together in one app. Writers edit the real site, developers review a pull request, and nothing goes live until someone decides it should.
`;

/**
 * The committed marketing site (`HEAD:site`, not the working tree, which may be mid-edit) at
 * the repo root, with the repo's orso.yml re-rooted to match.
 */
function seedSite(dir: string): void {
  const archive = execFileSync("git", ["-C", ROOT, "archive", "--format=tar", "HEAD", "site"], { maxBuffer: 1 << 30 });
  execFileSync("tar", ["-x", "-C", dir, "--strip-components=1"], { input: archive });
  const settings = execFileSync("git", ["-C", ROOT, "show", "HEAD:orso.yml"], { encoding: "utf8" })
    .split("\n")
    // Re-rooted, and with the default `orso` PR label (the Reviews inbox lists labelled PRs).
    .filter((line) => !/^(root|installDir|prLabels):/.test(line))
    .join("\n");
  fs.writeFileSync(path.join(dir, "orso.yml"), settings);
}

/**
 * Boot the demo. Its runtimes and preferences live in a throwaway folder: no assistant
 * installed on this machine (Claude, Codex…) is offered, so a recording can only ever drive the
 * scripted one, and the user's own saved assistant order is never touched.
 */
export async function startDemo(agentFile = "demo_agent.py"): Promise<orsoEnv> {
  const python = "python3";
  const agent = path.join(ROOT, "e2e/landing", agentFile);
  const prefs = fs.mkdtempSync(path.join(os.tmpdir(), "orso-landing-prefs-"));
  fs.writeFileSync(path.join(prefs, "assistant-order.json"), JSON.stringify([ASSISTANT]));
  const env = await startorso({
    seed: seedSite,
    agents: { [ASSISTANT]: { command: [python, agent], acp: [python, agent] } },
    bin: process.env.ORSO_BIN,
    env: { ORSO_RUNTIME_DIR: path.join(prefs, "runtimes") },
  });
  const stop = env.stop;
  return {
    ...env,
    stop: async () => {
      await stop();
      fs.rmSync(prefs, { recursive: true, force: true });
    },
  };
}

export type Scheme = "light" | "dark";

/** A signed-in tab: setup check and tour already dismissed, theme following `scheme`. */
export async function openContext(
  browser: Browser,
  env: orsoEnv,
  scheme: Scheme,
  viewport: { width: number; height: number },
  video?: string,
  setup?: (page: Page) => Promise<void>,
): Promise<{ context: BrowserContext; page: Page; started: number }> {
  const context = await browser.newContext({
    viewport,
    deviceScaleFactor: video ? 1 : 2,
    colorScheme: scheme,
    reducedMotion: video ? "no-preference" : "reduce",
    ...(video ? { recordVideo: { dir: video, size: viewport } } : {}),
  });
  const started = Date.now();
  await context.addInitScript(() => {
    localStorage.setItem("cms:setup-dismissed", "1");
    localStorage.setItem("orso.tour.modes", "done");
    localStorage.removeItem("orso.theme");
  });
  const page = await context.newPage();
  if (setup) await setup(page);
  await page.goto(`${env.origin}/?t=${env.token}`);
  return { context, page, started };
}

export const project = (env: orsoEnv, sub = "") => `${env.origin}/p/${env.projectId}${sub ? `/${sub}` : ""}`;

export async function settle(page: Page, ms = 800): Promise<void> {
  await page.waitForLoadState("networkidle").catch(() => {});
  await page.waitForTimeout(ms);
}

/**
 * Wait until a preview frame shows the site (an `h1`), not the "starting" state. Frames are found
 * by origin rather than by locator: the app keeps hidden preview frames mounted.
 */
export async function previewReady(page: Page, timeout = 10 * 60_000): Promise<void> {
  const app = new URL(page.url()).origin;
  const deadline = Date.now() + timeout;
  while (Date.now() < deadline) {
    for (const frame of page.frames()) {
      if (frame === page.mainFrame() || !frame.url().startsWith("http") || frame.url().startsWith(app)) continue;
      if (await frame.locator("h1").count().catch(() => 0)) {
        await settle(page, 1200);
        return;
      }
    }
    await page.waitForTimeout(500);
  }
  throw new Error("the preview never showed the site");
}

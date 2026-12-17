import fs from "node:fs";
import path from "node:path";

import { api, type orsoEnv } from "../../fixtures/daemon";
import { expect, test, type TemplateProject } from "../../fixtures/orso";

const NOTE = "approximate: backgrounds, fonts and pseudo-elements may be missing";
const NO_WINDOW = "No orso window took the screenshot. Open this project in orso, then try again.";
const PNG_SIGNATURE = Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]);

type Env = Pick<orsoEnv, "origin" | "token" | "tmp">;

/** The size a PNG says it is (its header), after checking it is one. */
function pngSize(file: string): { width: number; height: number } {
  const bytes = fs.readFileSync(file);
  expect(bytes.subarray(0, 8).equals(PNG_SIGNATURE)).toBe(true);
  return { width: bytes.readUInt32BE(16), height: bytes.readUInt32BE(20) };
}

/**
 * What the agent saw: starts a chat with the fake agent that runs `"$ORSO_HOOK_EXE" ctl screenshot`
 * on a prompt, sends one, and returns its reply once the turn ends.
 */
async function askAgentForAScreenshot(env: Env, project: string, args = ""): Promise<string> {
  const p = encodeURIComponent(project);
  const created = await api(env.origin, env.token, "POST", `/api/chat/${p}`, { provider: "fake-screenshot" });
  if (!created.ok) throw new Error(`chat create failed: ${await created.text()}`);
  const { id } = (await created.json()) as { id: string };
  const sent = await api(env.origin, env.token, "POST", `/api/chat/${p}/${id}/message`, { text: `take a screenshot ${args}` });
  if (!sent.ok) throw new Error(`chat message failed: ${await sent.text()}`);
  let reply = "";
  await expect
    .poll(
      async () => {
        const res = await api(env.origin, env.token, "GET", `/api/chat/${p}/${id}`);
        const { chunks } = (await res.json()) as { chunks: { type: string; text?: string }[] };
        reply = chunks.filter((c) => c.type === "text_delta").map((c) => c.text).join("");
        return chunks.some((c) => c.type === "turn_end");
      },
      { timeout: 30_000, intervals: [100] },
    )
    .toBe(true);
  return reply;
}

/** `{path, width, height, note}` out of the command's printed JSON. */
function printed(reply: string): { path: string; width: number; height: number; note: string } {
  expect(reply).toMatch(/^exit 0\n/);
  return JSON.parse(reply.slice(reply.indexOf("{"), reply.lastIndexOf("}") + 1));
}

/** Waits until the project's dev server is in `state`. */
async function devServerIs(env: Env, project: string, state: string) {
  await expect
    .poll(
      async () => {
        const res = await api(env.origin, env.token, "GET", "/api/projects");
        const { projects } = (await res.json()) as { projects: { id: string; devserver: string }[] };
        return projects.find((p) => p.id === project)?.devserver;
      },
      { timeout: 180_000 },
    )
    .toBe(state);
}

/** The app open on the project, its dev server up: the state an agent asks for a screenshot in. */
async function openApp(page: import("@playwright/test").Page, env: Env, project: TemplateProject) {
  await page.goto(`${env.origin}/?t=${env.token}`);
  await devServerIs(env, project.id, "ready");
  await page.goto(`${env.origin}/p/${project.id}`);
  await expect(page.getByTestId("preview-frame")).toBeVisible({ timeout: 60_000 });
  // The home page has been compiled and shown: the dev server answers the hidden frame at once,
  // instead of spending the app's 5 seconds compiling it.
  await expect(page.frameLocator("[data-testid='preview-frame']").locator("h1").first()).toBeVisible({
    timeout: 120_000,
  });
}

function expectDesktopShot(shot: { path: string; width: number; height: number; note: string }) {
  expect(path.isAbsolute(shot.path)).toBe(true);
  expect(shot.note).toBe(NOTE);
  // The header is the truth: what is reported is what the file is.
  expect(pngSize(shot.path)).toEqual({ width: shot.width, height: shot.height });
  expect(Math.max(shot.width, shot.height)).toBeLessThanOrEqual(1600);
}

/** At 1x the shot is the desktop viewport exactly: 1440 × 900, cut there however tall the page is. */
function expectDesktopShotAt1x(shot: { width: number; height: number }) {
  expect({ width: shot.width, height: shot.height }).toEqual({ width: 1440, height: 900 });
}

test("an agent gets a PNG of the home page at desktop size", async ({ page, orso, templateProject }) => {
  await openApp(page, orso, templateProject);
  const shot = printed(await askAgentForAScreenshot(orso, templateProject.id));
  expectDesktopShot(shot);
  expectDesktopShotAt1x(shot);
  // Saved in the daemon's state folder, never in the site.
  expect(shot.path.startsWith(path.join(orso.tmp, "projects", ".orso", templateProject.id, "screenshots"))).toBe(true);
});

test("the person's preview frame keeps its page and nothing from the capture is left", async ({ page, orso, templateProject }) => {
  await openApp(page, orso, templateProject);
  // The person is looking at another page, at tablet size: the capture is none of that.
  const address = page.getByTestId("preview-address");
  await address.fill("/posts");
  await address.press("Enter");
  await expect(address).toHaveValue("/posts", { timeout: 60_000 });
  await page.getByTestId("viewport-size").click();
  await page.getByRole("menuitemcheckbox", { name: /^Tablet/ }).click();
  await expect(page.getByTestId("viewport-size")).toHaveAttribute("aria-label", /^Viewport: Tablet/);
  const frame = page.getByTestId("preview-frame");
  await expect(frame).toHaveAttribute("src", /\/posts\/?(\?|$)/);
  type Seen = { sawCapture: boolean; kept: Element; atRemoval: { connected: boolean; src: string } | null };
  const src = await frame.evaluate((el) => {
    const w = window as unknown as { __seen: Seen };
    w.__seen = { sawCapture: false, kept: el, atRemoval: null };
    // Watch for the hidden frame; when it is removed, note whether the visible frame is still the same.
    new MutationObserver((records) => {
      if (document.querySelector("iframe[data-testid='browser-frame-iframe-capture']")) w.__seen.sawCapture = true;
      for (const r of records)
        for (const n of r.removedNodes)
          if (n instanceof HTMLElement && n.dataset.testid === "screenshot-host")
            w.__seen.atRemoval = { connected: el.isConnected, src: (el as HTMLIFrameElement).src };
    }).observe(document.body, { childList: true, subtree: true });
    return (el as HTMLIFrameElement).src;
  });

  const shot = printed(await askAgentForAScreenshot(orso, templateProject.id));
  expectDesktopShot(shot);
  expectDesktopShotAt1x(shot);

  // The capture did happen in this window, in a frame of its own, and it is gone again...
  const seen = await page.evaluate(() => {
    const s = (window as unknown as { __seen: Seen }).__seen;
    return { sawCapture: s.sawCapture, atRemoval: s.atRemoval };
  });
  expect(seen.sawCapture).toBe(true);
  await expect(page.locator("iframe[data-testid='browser-frame-iframe-capture']")).toHaveCount(0);
  await expect(page.getByTestId("screenshot-host")).toHaveCount(0);
  // ...and when it went, the visible frame was the very same element, still on the same page.
  // (The turn's end remounts the preview afterwards, as it does for every turn: not the capture.)
  expect(seen.atRemoval).toEqual({ connected: true, src });
  await expect(address).toHaveValue("/posts");
  await expect(page.getByTestId("viewport-size")).toHaveAttribute("aria-label", /^Viewport: Tablet/);
});

/** The person opens `path` in the visible preview, so the dev server has compiled it. */
async function showInPreview(page: import("@playwright/test").Page, path: string, heading: string) {
  const address = page.getByTestId("preview-address");
  await address.fill(path);
  await address.press("Enter");
  await expect(page.frameLocator("[data-testid='preview-frame']").locator("h1", { hasText: heading })).toBeVisible({
    timeout: 120_000,
  });
}

/** The page the hidden capture frame opens, once it has opened one. */
async function watchCaptureFrame(page: import("@playwright/test").Page) {
  await page.evaluate(() => {
    const w = window as unknown as { __captureSrc: string | null };
    w.__captureSrc = null;
    new MutationObserver(() => {
      const el = document.querySelector<HTMLIFrameElement>("iframe[data-testid='browser-frame-iframe-capture']");
      if (el?.src) w.__captureSrc ??= el.src;
    }).observe(document.body, { childList: true, subtree: true, attributes: true });
  });
  return () => page.evaluate(() => (window as unknown as { __captureSrc: string | null }).__captureSrc);
}

test("an agent chooses the page and the size: /posts at mobile is 390:844", async ({ page, orso, templateProject }) => {
  await openApp(page, orso, templateProject);
  // The starter has no /about; /posts is its other page.
  await showInPreview(page, "/posts", "Sample posts");
  const opened = await watchCaptureFrame(page);
  const shot = printed(await askAgentForAScreenshot(orso, templateProject.id, "--path /posts --device mobile"));
  expect(pngSize(shot.path)).toEqual({ width: shot.width, height: shot.height });
  expect(Math.max(shot.width, shot.height)).toBeLessThanOrEqual(1600);
  expect(shot.width * 844).toBe(shot.height * 390);
  expect(new URL((await opened())!).pathname).toMatch(/^\/posts\/?$/);
});

test("a page that doesn't exist is still a PNG: what the person would see", async ({ page, orso, templateProject }) => {
  // The site's own 404 page carries the bridge (Astro's built-in one has no scripts: F3.3, slice 3).
  fs.writeFileSync(
    path.join(templateProject.dir, "src", "pages", "404.astro"),
    `---\nimport Base from "../layouts/Base.astro";\n---\n<Base title="Not found"><h1>Not found</h1></Base>\n`,
  );
  await openApp(page, orso, templateProject);
  await showInPreview(page, "/no-such-page", "Not found");
  // It really is a 404, served on the preview origin (the frame's cookie lets the request in).
  const origin = new URL((await page.getByTestId("preview-frame").getAttribute("src"))!).origin;
  expect((await page.context().request.get(`${origin}/no-such-page`)).status()).toBe(404);
  const opened = await watchCaptureFrame(page);
  const shot = printed(await askAgentForAScreenshot(orso, templateProject.id, "--path /no-such-page"));
  expectDesktopShot(shot);
  expectDesktopShotAt1x(shot);
  expect(new URL((await opened())!).pathname).toBe("/no-such-page");
});

test("a size it doesn't know, or a page off the preview, is refused before anything is asked", async ({ orso, templateProject }) => {
  // No window is open: a request would wait for one. A refusal comes at once, in one line.
  for (const [args, message] of [
    ["--device tv", "--device must be desktop, tablet or mobile"],
    ["--path https://example.com/", "--path must be a path on the project's preview"],
  ] as const) {
    const reply = await askAgentForAScreenshot(orso, templateProject.id, args);
    expect(reply).toMatch(/^exit 2\n/);
    expect(reply).toContain(`orso ctl: ${message}`);
    expect(reply).not.toContain(NO_WINDOW);
  }
});

test.describe("on a 2x screen", () => {
  test.use({ deviceScaleFactor: 2 });

  test("the shot is the window's pixel ratio, kept within 1600 px", async ({ page, orso, templateProject }) => {
    await openApp(page, orso, templateProject);
    const shot = printed(await askAgentForAScreenshot(orso, templateProject.id));
    expect(pngSize(shot.path)).toEqual({ width: shot.width, height: shot.height });
    expect(Math.max(shot.width, shot.height)).toBeLessThanOrEqual(1600);
    // 2880 × 1800 scaled down so the longest side is 1600.
    expect(shot.width).toBe(1600);
    expect(shot.height).toBe(1000);
  });
});

test("with no app window open it says so within 10 seconds and saves nothing", async ({ orso, templateProject }) => {
  // The dev server is up (a starting one is refused before any window is asked: F3.2).
  await devServerIs(orso, templateProject.id, "ready");
  const started = Date.now();
  const reply = await askAgentForAScreenshot(orso, templateProject.id);
  expect(Date.now() - started).toBeLessThan(10_000);
  expect(reply).not.toMatch(/^exit 0\n/);
  expect(reply).toContain(NO_WINDOW);
  expect(reply).not.toContain("approximate");
  const dir = path.join(orso.tmp, "projects", ".orso", templateProject.id, "screenshots");
  expect(fs.existsSync(dir) ? fs.readdirSync(dir) : []).toEqual([]);
});

test("with the dev server crashed the agent is told why at once, and no window is asked", async ({ orso, templateProject }) => {
  // A settings file the dev server can't start from: it stops at once, with that reason.
  const file = fs.existsSync(path.join(templateProject.dir, "orso.yml")) ? "orso.yml" : "orso.json";
  fs.writeFileSync(path.join(templateProject.dir, file), file === "orso.yml" ? "dev: astro dev\n" : `{"dev": "astro dev"}\n`);
  const restarted = await api(orso.origin, orso.token, "POST", `/api/projects/${templateProject.id}/devserver/restart`);
  expect(restarted.ok).toBe(true);
  await devServerIs(orso, templateProject.id, "crashed");

  const started = Date.now();
  const reply = await askAgentForAScreenshot(orso, templateProject.id);
  // Well inside the 9 seconds a request waits for a window: none was asked.
  expect(Date.now() - started).toBeLessThan(6_000);
  expect(reply).not.toMatch(/^exit 0\n/);
  expect(reply).toContain(`orso ctl: The dev server crashed: ${file}: dev must contain {port}`);
  expect(reply).not.toContain(NO_WINDOW);
});

test("a second screenshot while one is being taken is refused at once, and the first goes on", async ({ orso, templateProject }) => {
  await devServerIs(orso, templateProject.id, "ready");
  // No window is open, so whichever arrives first waits its 9 seconds for one.
  const timed = (ask: Promise<string>) => ask.then((reply) => ({ reply, at: Date.now() }));
  const replies = await Promise.all([
    timed(askAgentForAScreenshot(orso, templateProject.id)),
    timed(askAgentForAScreenshot(orso, templateProject.id)),
  ]);
  const busy = replies.filter((r) => r.reply.includes("orso ctl: A screenshot is already being taken, try again. (409 Conflict)"));
  expect(busy).toHaveLength(1);
  const first = replies.find((r) => r !== busy[0])!;
  // The first was not disturbed: it ended its own way, for its own reason...
  expect(first.reply).toContain(NO_WINDOW);
  // ...and the second was refused at once, not after waiting its turn.
  expect(first.at - busy[0]!.at).toBeGreaterThan(4_000);
});

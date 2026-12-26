/**
 * The staged site behind the help docs' screenshots: "Northway Walks", a small made-up site on a
 * local orso against the GitHub stub, with a scripted assistant. Nothing touches real GitHub, runs
 * a model, or shows this machine's own assistants and accounts.
 */
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import { createRequire } from "node:module";
import os from "node:os";
import path from "node:path";

import { test as base, type Locator, type Page } from "@playwright/test";

import { writeStubSite } from "../fixtures/bareRemote";
import { repoRoot, startorso, type orsoEnv, type StartOptions } from "../fixtures/daemon";

export const ROOT = repoRoot();
const OUT = path.join(ROOT, "site/src/assets/helpDocs");
// The site already depends on sharp (Astro's image service); e2e needs it only here.
const sharp = createRequire(path.join(ROOT, "site/package.json"))("sharp") as (input: string | Buffer) => {
  resize(size: { width: number; height?: number; fit?: string }): ReturnType<typeof sharp>;
  webp(options: { quality: number }): ReturnType<typeof sharp>;
  png(): ReturnType<typeof sharp>;
  jpeg(options: { quality: number }): ReturnType<typeof sharp>;
  toFile(file: string): Promise<unknown>;
};

export const git = (cwd: string, ...args: string[]) =>
  execFileSync(
    "git",
    ["-c", "user.name=Ada", "-c", "user.email=ada@example.com", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", ...args],
    { cwd, encoding: "utf8", stdio: "pipe" },
  ).trim();

export function write(dir: string, files: Record<string, string>): void {
  for (const [file, text] of Object.entries(files)) {
    fs.mkdirSync(path.dirname(path.join(dir, file)), { recursive: true });
    fs.writeFileSync(path.join(dir, file), text);
  }
}

/** Publish `files` on the live site, as a teammate would, and bring this copy's `main` up to it. */
export function publish(env: orsoEnv, files: Record<string, string>, message = "Update the site"): void {
  write(env.projectDir, files);
  git(env.projectDir, "add", "-A");
  git(env.projectDir, "commit", "-q", "-m", message);
  git(env.projectDir, "push", "-q", "origin", "main");
}

const PAINTINGS = path.join(ROOT, "site/public/paintings");
export const PHOTO = path.join(PAINTINGS, "alpine-daybreak-1280.webp");

async function seedPhotos(dir: string): Promise<void> {
  const uploads = path.join(dir, "public/uploads");
  fs.mkdirSync(path.join(uploads, "team"), { recursive: true });
  for (const [name, from] of Object.entries({
    "ridge-at-dawn": "alpine-daybreak-1280",
    "cedar-pass": "cedar-pass",
    "amber-valley": "amber-valley",
    "moonlit-inlet": "moonlit-inlet",
    "wildflower-meadow": "wildflower-meadow",
  })) {
    await sharp(path.join(PAINTINGS, `${from}.webp`)).resize({ width: 960, height: 600, fit: "cover" }).jpeg({ quality: 80 }).toFile(path.join(uploads, `${name}.jpg`));
  }
}

export type Seed = (dir: string) => void | Promise<void>;

/** Boot orso on the staged site. `extra` changes the site before its first commit. */
export async function startStage(options: StartOptions & { extra?: (dir: string) => void } = {}): Promise<orsoEnv> {
  const { extra, ...opts } = options;
  const home = fs.mkdtempSync(path.join(os.tmpdir(), "orso-help-"));
  // The seed can't wait for the photos, so they are drawn first.
  const photos = path.join(home, "photos");
  await seedPhotos(photos);
  // Only these tools: an assistant installed on this machine is never found, listed or run.
  const bin = path.join(home, "bin");
  fs.mkdirSync(bin);
  for (const tool of ["node", "npm", "npx", "python3"]) {
    fs.symlinkSync(execFileSync("/usr/bin/which", [tool], { encoding: "utf8" }).trim(), path.join(bin, tool));
  }
  const agent = ["python3", path.join(import.meta.dirname, "agent.py")];
  const runtime = path.join(home, "prefs/runtimes");
  fs.mkdirSync(path.join(home, "prefs"));
  fs.writeFileSync(path.join(home, "prefs/assistant-order.json"), '["assistant"]');
  const env = await startorso({
    seed: (dir) => {
      writeStubSite(dir);
      fs.cpSync(path.join(import.meta.dirname, "site"), dir, { recursive: true });
      fs.cpSync(photos, dir, { recursive: true });
      extra?.(dir);
    },
    agents: { assistant: { command: agent, acp: agent } },
    ...opts,
    env: { HOME: home, SHELL: "/bin/sh", PATH: `${bin}:/usr/bin:/bin:/usr/sbin:/sbin`, ORSO_RUNTIME_DIR: runtime, ...opts.env },
  });
  const stop = env.stop;
  return {
    ...env,
    stop: async () => {
      await stop();
      fs.rmSync(home, { recursive: true, force: true });
    },
  };
}

export type Stage = { env: orsoEnv; page: Page; open: (sub?: string) => Promise<void> };

/** A signed-in window on the staged site, light, at twice the size so text stays sharp. */
export const test = base.extend<{ stage: Stage; stageOptions: Parameters<typeof startStage>[0] }>({
  stageOptions: [{}, { option: true }],
  viewport: { width: 1280, height: 800 },
  deviceScaleFactor: 2,
  colorScheme: "light",
  contextOptions: { reducedMotion: "reduce" },
  stage: async ({ page, stageOptions }, use, info) => {
    const env = await startStage(stageOptions);
    await page.addInitScript(() => {
      localStorage.setItem("cms:setup-dismissed", "1");
      localStorage.setItem("orso.tour.modes", "done");
    });
    await page.goto(`${env.origin}/?t=${env.token}`);
    const open = async (sub = "preview") => {
      await page.goto(`${env.origin}/p/${env.projectId}/${sub}`);
      // The Reviews side has no draft button.
      await page.getByTestId(sub.startsWith("review") ? "review-panel" : "active-change").first().waitFor({ timeout: 60_000 });
    };
    await use({ env, page, open });
    if (info.status !== info.expectedStatus) {
      const file = path.join(os.tmpdir(), "help-shots-failed", `${info.title.replace(/\W+/g, "-")}.png`);
      await page.screenshot({ path: file }).catch(() => {});
      console.error(`failure screenshot: ${file}`);
    }
    await env.stop();
  },
});

type Area = { x: number; y: number; width: number; height: number };

/** The smallest area holding all of `parts`, with `pad` around it, kept inside the window. */
async function around(page: Page, parts: Locator[], pad: number): Promise<Area> {
  const boxes = await Promise.all(parts.map(async (part) => {
    await part.first().waitFor();
    return (await part.first().boundingBox())!;
  }));
  const { width, height } = page.viewportSize()!;
  const left = Math.max(0, Math.min(...boxes.map((b) => b.x)) - pad);
  const top = Math.max(0, Math.min(...boxes.map((b) => b.y)) - pad);
  const right = Math.min(width, Math.max(...boxes.map((b) => b.x + b.width)) + pad);
  const bottom = Math.min(height, Math.max(...boxes.map((b) => b.y + b.height)) + pad);
  return { x: left, y: top, width: right - left, height: bottom - top };
}

/**
 * Save the window, or only the area around `of`, as `<article>/<name>.webp`. The article's
 * Markdown holds the description. `mark` outlines the control the text talks about, `height` cuts
 * empty space off the bottom, and `solo` hides the form's other fields.
 */
export async function shot(page: Page, id: string, { of, pad = 24, mark, height, solo }: { of?: Locator | Locator[]; pad?: number; mark?: Locator; height?: number; solo?: boolean } = {}): Promise<void> {
  await page.evaluate(() => document.fonts.ready);
  const parts = [of ?? []].flat();
  if (solo) {
    await parts[0]!.evaluate((el) => el.scrollIntoView({ block: "center" }));
    for (const part of parts) await part.evaluate((el) => el.setAttribute("data-help-shot", ""));
    await page.addStyleTag({ content: '[data-testid="content-form"] *{visibility:hidden} [data-help-shot],[data-help-shot] *{visibility:visible!important}' })
      .then((style) => style.evaluate((el) => ((el as HTMLElement).id = "help-shot-solo")));
  }
  await page.waitForTimeout(500);
  const area = parts.length ? await around(page, parts, pad) : height ? { x: 0, y: 0, width: page.viewportSize()!.width, height } : undefined;
  const clip = area && height ? { ...area, height: Math.min(area.height, height) } : area;
  if (mark) {
    const { x, y, width, height } = await around(page, [mark], 4);
    await page.evaluate(([l, t, w, h]) => {
      const ring = document.createElement("div");
      ring.id = "help-shot-mark";
      ring.style.cssText = `position:fixed;left:${l}px;top:${t}px;width:${w}px;height:${h}px;border:2px solid #e4572e;border-radius:8px;z-index:2147483647;pointer-events:none`;
      document.body.append(ring);
    }, [x, y, width, height]);
  }
  const png = await page.screenshot({ clip, animations: "disabled", caret: "hide" });
  await page.evaluate(() => {
    document.getElementById("help-shot-mark")?.remove();
    document.getElementById("help-shot-solo")?.remove();
    for (const el of document.querySelectorAll("[data-help-shot]")) el.removeAttribute("data-help-shot");
  });
  const file = path.join(OUT, `${id}.webp`);
  fs.mkdirSync(path.dirname(file), { recursive: true });
  await sharp(png).webp({ quality: 86 }).toFile(file);
  console.log(`✓ ${id}`);
}

/** Take several shots in one test: one that fails doesn't stop the rest, and the test still fails. */
export function parts(page: Page) {
  const failed: string[] = [];
  return {
    async part(name: string, take: () => Promise<void>) {
      try {
        await take();
      } catch (error) {
        const file = path.join(os.tmpdir(), "help-shots-failed", `${name.replace(/\W+/g, "-")}.png`);
        await page.screenshot({ path: file }).catch(() => {});
        failed.push(`${name}: ${String(error).split("\n").slice(0, 4).join(" ").slice(0, 300)}\n    ${file}`);
      }
    },
    done() {
      if (failed.length) throw new Error(`${failed.length} not taken:\n  ${failed.join("\n  ")}`);
    },
  };
}

/** Hide the floating assistant and the draft button where they would cover what the text is about. */
export async function clear(page: Page, what: "all" | "assistant" = "all"): Promise<void> {
  await page.evaluate((only) => {
    document.getElementById("help-shot-clear")?.remove();
    const style = document.createElement("style");
    style.id = "help-shot-clear";
    const dock = only === "all" ? ',[data-testid="task-dock"],[data-testid="task-dock"] *' : "";
    style.textContent = `[data-testid="agent-floating-host"],[data-testid="agent-floating-host"] *${dock}{visibility:hidden!important}`;
    document.head.append(style);
  }, what);
}

/** Wait until the preview shows the site. */
export async function previewShows(page: Page, text: string | RegExp = "Northway"): Promise<void> {
  await page.frameLocator('[data-testid="preview-frame"]').getByText(text).first().waitFor({ timeout: 90_000 });
  await page.waitForTimeout(600);
}

/** Open an entry of a collection in the Content tab. */
export async function openEntry({ page, open }: Stage, collection: string, entry: string): Promise<void> {
  await open(`content/${collection}/${entry}`);
  await page.getByTestId("content-form").waitFor();
  await page.waitForTimeout(400);
  await clear(page);
}

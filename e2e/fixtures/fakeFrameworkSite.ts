import fs from "node:fs";
import path from "node:path";

import type { Page } from "@playwright/test";

import { expect } from "@playwright/test";

import { startChange } from "./daemon";

/**
 * Fake framework sites: a `package.json` that lists the framework, a `dev` script, and a
 * `serve.mjs` that stands in for the framework's CLI. Like the real CLI it exits 1 on flags it
 * doesn't know, and it writes the flags it got to `.flags.json`. It serves a page WITHOUT orso's
 * bridge: the daemon's preview proxy has to add it.
 */
export type Framework = "next" | "nuxt" | "astro";

/** The flags each fake CLI refuses, as the real one does. */
const REJECTED: Record<Framework, string[]> = {
  next: ["--host", "--ignore-lock"],
  nuxt: ["--ignore-lock"],
  astro: [],
};

const serveMjs = (rejected: string[]) => `import fs from "node:fs";
import http from "node:http";

const args = process.argv.slice(2);
fs.writeFileSync(".flags.json", JSON.stringify(args));
const bad = ${JSON.stringify(rejected)}.find((f) => args.includes(f));
if (bad) {
  console.error("error: unknown option '" + bad + "'");
  process.exit(1);
}
const at = (...names) => {
  const i = args.findIndex((a) => names.includes(a));
  return i >= 0 ? args[i + 1] : undefined;
};
const port = Number(at("--port"));
const host = at("--hostname", "--host") || "127.0.0.1";
const page = "<!doctype html><html><head><title>fake</title></head><body><h1 id=\\"title\\">Hello</h1></body></html>";
http
  .createServer((req, res) => {
    res.writeHead(200, { "content-type": "text/html; charset=utf-8" });
    res.end(page);
  })
  .listen(port, host, () => {
    console.log("  ➜  Local:   http://127.0.0.1:" + port + "/");
  });
`;

/** Write a fake `framework` site into `dir` (the folder the dev server runs in). */
export function writeFrameworkSite(dir: string, framework: Framework): void {
  fs.mkdirSync(dir, { recursive: true });
  fs.writeFileSync(
    path.join(dir, "package.json"),
    JSON.stringify({ name: "site", private: true, scripts: { dev: "node serve.mjs" }, dependencies: { [framework]: "1.0.0" } }, null, 2) +
      "\n",
  );
  fs.writeFileSync(path.join(dir, "serve.mjs"), serveMjs(REJECTED[framework]));
  fs.writeFileSync(path.join(dir, ".gitignore"), ["node_modules/", ".flags.json", ""].join("\n"));
}

/** The first commit of a fake site: `install: "true"` so no install touches the network, and no `dev`. */
export function seedFrameworkSite(framework: Framework, root = "."): (dir: string) => void {
  return (dir) => {
    const site = path.join(dir, root);
    writeFrameworkSite(site, framework);
    const yml = root === "." ? 'install: "true"\n' : `root: ${root}\ninstallDir: ${root}\ninstall: "true"\n`;
    fs.writeFileSync(path.join(dir, "orso.yml"), yml);
    if (root !== ".") fs.writeFileSync(path.join(dir, ".gitignore"), ".flags.json\n");
  };
}

/** The flags the dev server was started with, once it has written them. */
export async function devFlags(siteDir: string): Promise<string[]> {
  const file = path.join(siteDir, ".flags.json");
  await expect.poll(() => fs.existsSync(file), { timeout: 120_000 }).toBe(true);
  return JSON.parse(fs.readFileSync(file, "utf8"));
}

export const frame = (page: Page) => page.frameLocator("[data-testid='board-iframe-desktop']");

/** Open the project's preview board (canvas), start a change so the picker has a task. */
export async function openCanvas(
  page: Page,
  orso: { origin: string; token: string },
  projectId: string,
) {
  await page.addInitScript(() => localStorage.setItem("orso.preview.canvas", "true"));
  await page.goto(`${orso.origin}/?t=${orso.token}`);
  await startChange({ ...orso, projectId }, "Framework preview");
  await page.goto(`${orso.origin}/p/${projectId}`);
  await page.getByTestId("workspace-tab-preview").click();
  await expect(page.getByTestId("preview-board")).toBeVisible({ timeout: 60_000 });
}

/** Pick the page's heading with the comment tool and say how many bridges the page carries. */
export async function pickHeading(page: Page): Promise<number> {
  await expect(frame(page).locator("h1").first()).toBeVisible({ timeout: 120_000 });
  // A dev server may reload the page once while it warms up (Nuxt does); retry the whole pick.
  await expect(async () => {
    const tool = page.getByTestId("board-comment");
    if ((await tool.getAttribute("aria-pressed")) !== "true") {
      await page.getByTestId("preview-board").focus();
      await page.keyboard.press("c");
    }
    await expect(tool).toHaveAttribute("aria-pressed", "true", { timeout: 5_000 });
    await frame(page).locator("h1").first().click({ timeout: 10_000 });
    await expect(page.getByTestId("comment-element")).toContainText("h1", { timeout: 10_000 });
  }).toPass({ timeout: 60_000 });
  const scripts = await frame(page).locator("script").allTextContents();
  return scripts.filter((s) => s.includes("orso:preview")).length;
}

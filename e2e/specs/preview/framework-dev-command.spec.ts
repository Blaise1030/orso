import fs from "node:fs";
import path from "node:path";

import { writeStubSite } from "../../fixtures/bareRemote";
import { startorso, type orsoEnv } from "../../fixtures/daemon";
import { devFlags, openCanvas, pickHeading, seedFrameworkSite, type Framework } from "../../fixtures/fakeFrameworkSite";
import { expect, test } from "../../fixtures/orso";

// Each test boots its own daemon on a fake framework site, so orso's own dev command is what runs.
async function previewOf(
  page: import("@playwright/test").Page,
  framework: Framework,
  root = ".",
): Promise<{ flags: string[]; bridges: number; env: orsoEnv }> {
  const env = await startorso({ seed: seedFrameworkSite(framework, root) });
  try {
    await page.context().addInitScript(() => localStorage.setItem("orso.chat.provider", "cursor"));
    await openCanvas(page, env, env.projectId);
    const flags = await devFlags(path.join(env.projectDir, root));
    return { flags, bridges: await pickHeading(page), env };
  } catch (e) {
    await env.stop();
    throw e;
  }
}

/** The port orso passed, checked to be a number ({port} substituted). */
const portOf = (flags: string[]) => {
  const port = flags[flags.indexOf("--port") + 1];
  expect(port).toMatch(/^\d+$/);
  return port;
};

test("Next.js without a dev command: --port and --hostname, one bridge, the picker works", async ({ page }) => {
  const { flags, bridges, env } = await previewOf(page, "next");
  try {
    expect(flags.slice(-4)).toEqual(["--port", portOf(flags), "--hostname", "127.0.0.1"]);
    expect(flags).not.toContain("--host");
    expect(flags).not.toContain("--ignore-lock");
    expect(bridges).toBe(1);
  } finally {
    await env.stop();
  }
});

test("Nuxt without a dev command: --port and --host, one bridge, the picker works", async ({ page }) => {
  const { flags, bridges, env } = await previewOf(page, "nuxt");
  try {
    expect(flags.slice(-4)).toEqual(["--port", portOf(flags), "--host", "127.0.0.1"]);
    expect(flags).not.toContain("--ignore-lock");
    expect(bridges).toBe(1);
  } finally {
    await env.stop();
  }
});

test("Astro without a dev command keeps today's default, --ignore-lock included", async ({ page }) => {
  const { flags, bridges, env } = await previewOf(page, "astro");
  try {
    expect(flags.slice(-5)).toEqual(["--port", portOf(flags), "--host", "127.0.0.1", "--ignore-lock"]);
    expect(bridges).toBe(1);
  } finally {
    await env.stop();
  }
});

test("a Next.js site in a root folder with no astro.config.* previews with the Next.js flags", async ({ page }) => {
  const { flags, bridges, env } = await previewOf(page, "next", "apps/web");
  try {
    expect(flags.slice(-4)).toEqual(["--port", portOf(flags), "--hostname", "127.0.0.1"]);
    expect(bridges).toBe(1);
  } finally {
    await env.stop();
  }
});

test("a site that already carries the old orso() bridge still has exactly one", async ({ page }) => {
  // The default stub site serves its own copy of the bridge, as the old orso() integration did.
  const env = await startorso({
    seed: (dir) => {
      writeStubSite(dir);
      fs.writeFileSync(path.join(dir, "index.html"), "<!doctype html><html><head><title>t</title></head><body><h1>Hi</h1></body></html>\n");
    },
  });
  try {
    await openCanvas(page, env, env.projectId);
    expect(await pickHeading(page)).toBe(1);
  } finally {
    await env.stop();
  }
});

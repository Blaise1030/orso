import { execFileSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";

import { expect, test as base, type Locator, type Page } from "@playwright/test";

import type { orsoEnv } from "./daemon";
import { api, startorso } from "./daemon";

/** A local-only project scaffolded from the bundled astro-starter template. */
export type TemplateProject = { id: string; dir: string };

export const test = base.extend<{ orso: orsoEnv; templateProject: TemplateProject }>({
  // Specs start signed out of GitHub (and may lack gh), which would put the first-run setup
  // check in front of the app. Start as a user who already moved past it; the check itself is
  // covered by the web unit tests.
  context: async ({ context }, use) => {
    await context.addInitScript(() => {
      localStorage.setItem("cms:setup-dismissed", "1");
      // The chat specs drive the docked chat; the floating button is covered by the web unit tests.
      localStorage.setItem("orso.chat.panelLayout", "sidebar");
      // The first-run tour points at the top bar; specs start past it.
      localStorage.setItem("orso.tour.modes", "done");
    });
    await use(context);
  },
  orso: async ({}, use) => {
    const env = await startorso();
    await use(env);
    await env.stop();
  },
  // Scaffolding runs `npm install` for the template, which is slow; it gets its own budget.
  templateProject: [
    async ({ orso }, use) => {
      const res = await api(orso.origin, orso.token, "POST", "/api/projects", {
        name: "Marketing site",
      });
      if (!res.ok) throw new Error(`template project create failed: ${await res.text()}`);
      const { id } = (await res.json()) as { id: string };
      // Template ships without orso.json (ask-first). Init writes it and starts preview.
      const init = await api(orso.origin, orso.token, "POST", `/api/projects/${id}/init`);
      if (!init.ok) throw new Error(`template project init failed: ${await init.text()}`);
      const dir = path.join(orso.tmp, "projects", id);
      // Specs expect a clean tree on main; commit what init wrote, as a site owner would.
      const git = (...args: string[]) =>
        execFileSync("git", ["-c", "user.name=E2E", "-c", "user.email=e2e@example.com", "-c", "commit.gpgsign=false", ...args], { cwd: dir, stdio: "pipe" });
      git("add", "-A");
      git("commit", "-q", "-m", "Set up orso");
      await use({ id, dir });
    },
    { timeout: 600_000 },
  ],
});

/**
 * `test`, with a daemon that keeps app-wide preferences (keybindings, rail order) in a throwaway
 * folder. Use it in a spec that saves one, so it never writes the real ones or reads a saved one.
 */
export const testWithOwnPrefs = test.extend({
  orso: async ({}, use) => {
    const prefs = fs.mkdtempSync(path.join(os.tmpdir(), "orso-e2e-prefs-"));
    // The prefs folder is the parent of the runtime folder.
    const env = await startorso({ env: { ORSO_RUNTIME_DIR: path.join(prefs, "runtimes") } });
    await use(env);
    await env.stop();
    fs.rmSync(prefs, { recursive: true, force: true });
  },
});

/** The task controls (picker, share, status) sit in the project header; wait for them. */
export async function openChangePanel(page: Page) {
  await expect(page.getByTestId("changes-menu").first()).toBeVisible({ timeout: 60_000 });
}

/** Toasts render in Nuxt UI's (reka-ui) toaster, a region labelled "Notifications (F8)". */
export function notifications(page: Page): Locator {
  return page.getByRole("region", { name: /Notifications/ });
}

/** Open the header's task status menu, where the pull request status and links are shown. */
export async function openPrMenu(page: Page) {
  const link = page.getByTestId("pr-link");
  if (await link.isVisible()) return;
  await page.getByTestId("task-status").click();
  await expect(link).toBeVisible();
}

/** Sharing finished: the header's task status shows a pull request state. */
export async function expectShared(page: Page) {
  await expect(page.getByTestId("task-status")).not.toHaveAttribute("data-state", "unshared", {
    timeout: 30_000,
  });
}

/**
 * Click a menu item that opens an outside link in a new window and return the address it asked
 * for. `window.open` is recorded instead of followed, so specs never reach the network.
 */
export async function openedUrl(page: Page, item: Locator): Promise<string> {
  await page.evaluate(() => {
    const w = window as unknown as { __opened: string[] };
    w.__opened = [];
    window.open = ((url?: string | URL) => {
      w.__opened.push(String(url));
      return null;
    }) as typeof window.open;
  });
  // A status refresh can re-render the header and close the menu; reopen it and try again.
  await expect(async () => {
    if (!(await item.isVisible())) await page.getByTestId("task-status").click();
    await item.click({ timeout: 2_000 });
  }).toPass({ timeout: 30_000 });
  let url = "";
  await expect
    .poll(async () => {
      url = await page.evaluate(() => (window as unknown as { __opened: string[] }).__opened[0] ?? "");
      return url;
    })
    .not.toBe("");
  return url;
}

export { expect };

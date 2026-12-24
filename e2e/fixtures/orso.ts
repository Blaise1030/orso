import { execFileSync } from "node:child_process";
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
      // The chat specs drive the docked chat; the floating chat is covered by the web unit tests.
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
      // The template ships orso.yml; init refreshes the skills and schema and starts the preview.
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

/** The task controls (picker, share, status) sit at the bottom of the project; wait for them. */
export async function openChangePanel(page: Page) {
  await expect(page.getByTestId("task-picker-group")).toBeVisible({ timeout: 60_000 });
}

/** Bring up the task button, half under the bottom edge until the pointer is there. */
export async function showTask(page: Page) {
  await page.getByTestId("task-dock-edge").hover({ position: { x: 5, y: 6 } });
}

/** Click the task button, which opens its menu. */
export async function openTaskMenu(page: Page) {
  await showTask(page);
  await page.getByTestId("task-status").click({ timeout: 5_000 });
}

/** Open the task's menu if it's closed. A status refresh can close it, so it's checked, not assumed. */
export async function clickInTaskMenu(page: Page, id: string) {
  const item = page.getByTestId(id);
  await expect(async () => {
    if (!(await item.isVisible())) await openTaskMenu(page);
    else if (id === "changes-menu" && !(await page.getByRole("menu").isVisible())) await showTask(page);
    await item.click({ timeout: 5_000 });
  }).toPass({ timeout: 30_000 });
}

/** Share (or update) the task's preview from its menu. */
export async function sharePreview(page: Page) {
  await clickInTaskMenu(page, "share-preview");
}

/** Open the list of tasks: a button on the live site, the last item of the menu on a task. */
export async function openTasks(page: Page) {
  await expect(page.getByTestId("active-change")).toBeVisible({ timeout: 60_000 });
  // On the live site it is a button, visible already; on a task the menu is opened first.
  await clickInTaskMenu(page, "changes-menu");
}

/** Bring the live site into the open task, from its menu. */
export async function syncWithLive(page: Page) {
  await clickInTaskMenu(page, "get-latest");
}

/** Shared and up to date: Share is turned off in the task's menu. */
export async function expectNothingToShare(page: Page) {
  await openPrMenu(page);
  await expect(page.getByTestId("share-preview")).toBeDisabled();
  await page.keyboard.press("Escape");
}

/** Go to one of the project's tabs through the rail's menu. */
export async function openTab(page: Page, id: string) {
  await page.getByTestId("rail-tabs").click();
  await page.getByTestId(`workspace-tab-${id}`).click();
}

/** Toasts render in Nuxt UI's (reka-ui) toaster, a region labelled "Notifications (F8)". */
export function notifications(page: Page): Locator {
  return page.getByRole("region", { name: /Notifications/ });
}

/** Open the header's task status menu, where the pull request status and links are shown. */
export async function openPrMenu(page: Page) {
  const link = page.getByTestId("pr-link");
  if (await link.isVisible()) return;
  await openTaskMenu(page);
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
    if (!(await item.isVisible())) await openTaskMenu(page);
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

/** Switch the open entry between its Form, Content and History tabs. */
export async function openEntryTab(page: Page, name: "Form" | "Content" | "History") {
  await page.getByTestId("content-tabs").getByRole("tab", { name }).click();
}

/** Unfold a collection in the Content sidebar. The first one opens by itself, and a click would fold it. */
export async function unfold(row: Locator) {
  await expect(async () => {
    if ((await row.getAttribute("aria-expanded")) !== "true") await row.click();
    await expect(row).toHaveAttribute("aria-expanded", "true", { timeout: 2_000 });
  }).toPass({ timeout: 60_000 });
}

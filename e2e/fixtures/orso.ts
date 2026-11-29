import path from "node:path";

import { expect, test as base, type Page } from "@playwright/test";

import type { orsoEnv } from "./daemon";
import { api, startorso } from "./daemon";

/** A local-only project scaffolded from the bundled astro-starter template. */
export type TemplateProject = { id: string; dir: string };

export const test = base.extend<{ orso: orsoEnv; templateProject: TemplateProject }>({
  // Specs start signed out of GitHub (and may lack gh), which would put the first-run setup
  // check in front of the app. Start as a user who already moved past it; the check itself is
  // covered by the web unit tests.
  context: async ({ context }, use) => {
    await context.addInitScript(() => localStorage.setItem("cms:setup-dismissed", "1"));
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
      await use({ id, dir: path.join(orso.tmp, "projects", id) });
    },
    { timeout: 600_000 },
  ],
});

/** The change, review, and publish controls open from the navigation rail. */
export async function openChangePanel(page: Page) {
  const panel = page.getByTestId("change-panel");
  if (await panel.isVisible()) return;
  await page.getByTestId("change-panel-trigger").click();
  await expect(panel).toBeVisible();
}

/** Open the rail's change panel, where the pull request status and links are shown. */
export async function openPrMenu(page: Page) {
  await openChangePanel(page);
  await expect(page.getByTestId("pr-link")).toBeVisible();
}

export { expect };

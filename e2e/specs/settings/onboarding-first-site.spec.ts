// Framework templates, slice 9 (issue #453): a new user with no projects ends onboarding on a 4th
// step, "Your first site", and starts from a template or one of their GitHub repositories.
import fs from "node:fs";
import path from "node:path";

import { expect, test, type Locator, type Page } from "@playwright/test";

import { DEFAULT_REPO } from "../../fixtures/bareRemote";
import { signInAndClone, startorso, waitForGit, type orsoEnv } from "../../fixtures/daemon";

let orso: orsoEnv | undefined;
test.afterEach(async () => {
  await orso?.stop();
  orso = undefined;
});

/** A fresh daemon with no projects: signed out of GitHub, site builder missing, the stub assistant chat-ready. */
async function fresh(): Promise<orsoEnv> {
  orso = await startorso({ setup: { gitServeMs: 0, nodeServeMs: 0 } });
  return orso;
}

/** Clicks the option card whose radio is named `name`, and checks that it is picked. */
async function pick(step: Locator, name: string) {
  await step.locator("[data-slot='item']").filter({ has: step.page().getByRole("radio", { name }) }).click();
  await expect(step.getByRole("radio", { name })).toBeChecked();
}

/** Through the first three steps; the assistant step's button now reads Continue (F6.1). */
async function toFirstSite(page: Page, orso: orsoEnv) {
  await page.goto(`${orso.origin}/?t=${orso.token}`);
  await page.getByTestId("onboarding-github-sign-in-button").click();
  await expect(page.getByTestId("onboarding-step-site")).toHaveAttribute("data-active", "true");
  await page.getByTestId("onboarding-site-primary").click();
  // The ready site builder moves the form on to the assistant step by itself.
  await expect(page.getByTestId("onboarding-step-assistant")).toHaveAttribute("data-active", "true", { timeout: 60_000 });
  await expect(page.getByTestId("onboarding-next")).toHaveText("Continue");
  await page.getByTestId("onboarding-next").click();

  const step = page.getByTestId("onboarding-step-first-site");
  await expect(step).toHaveAttribute("data-active", "true");
  await expect(step).toHaveAttribute("data-step", "4");
  await expect(step.getByRole("heading", { name: "Your first site" })).toBeVisible();
  return step;
}

// F6.1, F6.2
test("a new user picks a template in onboarding, names the site, and the project opens", async ({ page }) => {
  // Create runs `npm install` for the template, as in create-from-template.spec.ts.
  test.setTimeout(600_000);
  const env = await fresh();
  const step = await toFirstSite(page, env);

  await pick(step, "Start from a template");
  await step.getByTestId("template-gallery").getByRole("button", { name: /^Astro/ }).click();
  const dialog = page.getByRole("dialog");
  await expect(dialog.getByRole("heading", { name: "New Astro site" })).toBeVisible();
  await dialog.getByPlaceholder("Project name").fill("First Site");
  // Only the starter is under test: no repository on GitHub.
  await dialog.getByRole("checkbox", { name: "Also create a private GitHub repository" }).uncheck();
  await dialog.getByRole("button", { name: "Create project" }).click();

  await expect(page).toHaveURL(/\/p\/first-site\//, { timeout: 300_000 });
  await expect(page.getByTestId("setup-check")).toHaveCount(0);
  expect(fs.existsSync(path.join(env.tmp, "projects", "first-site", "orso.yml"))).toBe(true);
});

// F6.1, F6.3
test("a new user opens one of their GitHub repositories in onboarding, and the cloned project opens", async ({
  page,
}) => {
  const env = await fresh();
  const step = await toFirstSite(page, env);

  await pick(step, "Use a GitHub repository");
  const repos = step.getByTestId("repo-browser");
  await repos.getByRole("button", { name: `Open ${DEFAULT_REPO}` }).click();

  // The clone is named after the repository.
  const id = DEFAULT_REPO.split("/")[1]!;
  await expect(page).toHaveURL(new RegExp(`/p/${id}/`), { timeout: 60_000 });
  await expect(page.getByTestId("setup-check")).toHaveCount(0);
  expect(fs.existsSync(path.join(env.tmp, "projects", id, ".git"))).toBe(true);
});

// F6.5
test("a user who already has a project gets no first-site step, and the assistant step ends with Start building", async ({
  page,
}) => {
  // First-run setup as above, but signed in with one cloned project before onboarding opens. The
  // site builder is still missing, so onboarding opens by itself on step 2.
  const env = await fresh();
  await waitForGit(env.origin, env.token);
  await signInAndClone(env.origin, env.token);
  await page.goto(`${env.origin}/?t=${env.token}`);
  await expect(page.getByTestId("onboarding-step-site")).toHaveAttribute("data-active", "true");
  await page.getByTestId("onboarding-site-primary").click();

  // The ready site builder moves the form on to the assistant step by itself.
  await expect(page.getByTestId("onboarding-step-assistant")).toHaveAttribute("data-active", "true", { timeout: 60_000 });
  await expect(page.getByTestId("onboarding-next")).toHaveText("Start building");
  await expect(page.locator("[data-testid^='onboarding-dot-']")).toHaveCount(3);
  await page.getByTestId("onboarding-next").click();
  await expect(page.getByTestId("setup-check")).toHaveCount(0);
  await expect(page.getByTestId("onboarding-step-first-site")).toHaveCount(0);
});

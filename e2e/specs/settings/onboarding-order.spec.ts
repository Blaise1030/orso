// Issue #388: first-run setup goes GitHub, then the site builder, then the assistant. GitHub is
// required: step 1 has no "Skip for now", and Continue waits for the sign-in.
import { expect, test } from "@playwright/test";

import { startorso, type orsoEnv } from "../../fixtures/daemon";

let orso: orsoEnv;
test.beforeEach(async () => {
  // Signed out of GitHub, site builder missing; the stub assistant is already chat-ready.
  orso = await startorso({ setup: { gitServeMs: 0, nodeServeMs: 0 } });
});
test.afterEach(async () => {
  await orso.stop();
});

test("setup opens on GitHub, needs the sign-in, then the site builder, and ends on the assistant", async ({ page }) => {
  await page.goto(`${orso.origin}/?t=${orso.token}`);

  const github = page.getByTestId("onboarding-step-github");
  await expect(github).toHaveAttribute("data-active", "true");
  await expect(github).toHaveAttribute("data-step", "1");
  // Step 1 of the dots; no Back, no Skip, no Continue until signed in.
  await expect(page.getByTestId("onboarding-dot-1")).toHaveAttribute("aria-current", "step");
  await expect(page.getByTestId("onboarding-back")).toHaveCount(0);
  await expect(page.getByTestId("onboarding-skip")).toHaveCount(0);
  await expect(page.getByTestId("onboarding-next")).toHaveCount(0);
  await expect(page.getByTestId("onboarding-github-continue")).toHaveCount(0);

  // orso's own sign-in; the stub approves on the second poll and the form moves on.
  await page.getByTestId("onboarding-github-sign-in-button").click();
  const site = page.getByTestId("onboarding-step-site");
  await expect(site).toHaveAttribute("data-active", "true");
  await expect(site).toHaveAttribute("data-step", "2");
  await expect(page.getByTestId("onboarding-dot-1")).toHaveAttribute("aria-label", "Go to step 1: GitHub");
  await expect(page.getByTestId("onboarding-dot-2")).toHaveAttribute("aria-label", "Step 2 of 4: Site builder");
  await expect(page.getByTestId("onboarding-dot-3")).toHaveAttribute("aria-label", "Step 3 of 4: Assistant");

  await page.getByTestId("onboarding-site-primary").click();

  // The assistant is ready; with no projects yet, Continue goes on to "Your first site", whose
  // Skip for now opens the shell.
  const assistant = page.getByTestId("onboarding-step-assistant");
  await expect(assistant).toHaveAttribute("data-active", "true", { timeout: 60_000 });
  await expect(assistant).toHaveAttribute("data-step", "3");
  await expect(page.getByTestId("onboarding-next")).toHaveText("Continue");
  await page.getByTestId("onboarding-next").click();
  await expect(page.getByTestId("onboarding-step-first-site")).toHaveAttribute("data-active", "true");
  await page.getByTestId("onboarding-skip").click();
  await expect(page.getByTestId("setup-check")).toHaveCount(0);
});

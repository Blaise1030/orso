// Issue #357: a new user with no GitHub CLI signs in to GitHub from onboarding step 3 through
// orso's own sign-in (the GitHub device flow), with no `brew install gh` or `gh auth login`.
import { expect, test } from "@playwright/test";

import { startorso, type orsoEnv } from "../../fixtures/daemon";
import { STUB_USER } from "../../fixtures/githubStub";

let orso: orsoEnv;
test.beforeEach(async () => {
  // First run, signed out of the GitHub CLI; the daemon has a client ID, as releases do.
  orso = await startorso({ setup: { gitServeMs: 0, nodeServeMs: 0 } });
});
test.afterEach(async () => {
  await orso.stop();
});

test("onboarding step 3 signs in to GitHub without the GitHub CLI", async ({ page }) => {
  await page.goto(`${orso.origin}/?t=${orso.token}`);
  await expect(page.getByTestId("onboarding-step-site")).toHaveAttribute("data-active", "true");
  await page.getByTestId("onboarding-site-primary").click();
  await expect(page.getByTestId("onboarding-site-ready")).toBeVisible({ timeout: 60_000 });

  const github = page.getByTestId("onboarding-step-github");
  await expect(github).toHaveAttribute("data-active", "true");
  // No GitHub CLI to install or run.
  await expect(page.getByTestId("onboarding-github-tools")).toHaveCount(0);
  await expect(github).not.toContainText("brew install gh");
  await expect(github).not.toContainText("gh auth login");

  await page.getByTestId("github-guide-sign-in-button").click();
  await expect(page.getByTestId("github-guide-code")).toHaveText("ABCD-1234");
  await expect(page.getByTestId("github-guide-open")).toHaveAttribute("href", "https://github.com/login/device");

  // The stub approves on the second poll; the guide goes and the account row shows the user.
  await expect(page.getByTestId("github-guide")).toHaveCount(0, { timeout: 15_000 });
  await expect(page.getByTestId("onboarding-github-account")).toContainText(`Signed in as ${STUB_USER.login}`);
});

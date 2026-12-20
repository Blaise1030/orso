// Issue #357: a new user with no GitHub CLI signs in to GitHub from onboarding step 1 through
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

test("onboarding step 1 signs in to GitHub without the GitHub CLI", async ({ page }) => {
  await page.goto(`${orso.origin}/?t=${orso.token}`);

  // Issue #388: GitHub is the first step.
  const github = page.getByTestId("onboarding-step-github");
  await expect(github).toHaveAttribute("data-active", "true");
  // No GitHub CLI to install or run.
  await expect(page.getByTestId("onboarding-github-tools")).toHaveCount(0);
  await expect(github).not.toContainText("brew install gh");
  // The other way in: gh's own sign-in command, to copy.
  await expect(page.getByTestId("onboarding-github-copy")).toBeVisible();
  await expect(github).toContainText("gh auth login --web");
  // Required: no way past it but signing in (no Skip, no Continue yet).
  await expect(page.getByTestId("onboarding-skip")).toHaveCount(0);
  await expect(page.getByTestId("onboarding-next")).toHaveCount(0);
  await expect(page.getByTestId("onboarding-github-continue")).toHaveCount(0);

  await page.getByTestId("onboarding-github-sign-in-button").click();
  await expect(page.getByTestId("onboarding-github-code")).toHaveText("ABCD-1234");
  await expect(page.getByTestId("onboarding-github-open")).toHaveAttribute("href", "https://github.com/login/device");
  // While the code shows, the gh command is not offered as well.
  await expect(github).not.toContainText("gh auth login");

  // The stub approves on the second poll; the sign-in goes and the account line shows the user.
  // Signed in counts as done: the form moves on to the site builder.
  await expect(page.getByTestId("onboarding-step-site")).toHaveAttribute("data-active", "true", { timeout: 15_000 });
  // Back on step 1, the sign-in is gone and the account line shows the user.
  await page.getByTestId("onboarding-dot-1").click();
  await expect(github).toHaveAttribute("data-active", "true");
  await expect(page.getByTestId("onboarding-github-sign-in")).toHaveCount(0);
  await expect(page.getByTestId("onboarding-github-account")).toContainText(`Signed in as ${STUB_USER.login}`);
});

// Issue #357: a new user with no GitHub CLI signs in to GitHub from onboarding step 1 through
// orso's own sign-in (the GitHub device flow), with no `brew install gh` or `gh auth login`.
// Issue #532: the sign-in is orso's GitHub App, so the repositories are the ones it can reach.
import fs from "node:fs";
import path from "node:path";

import { expect, test } from "@playwright/test";

import { startorso, type orsoEnv } from "../../fixtures/daemon";
import { STUB_APP_TOKEN, STUB_USER, startGithubStub, type GithubStub } from "../../fixtures/githubStub";

let orso: orsoEnv;
let stub: GithubStub;
test.beforeEach(async () => {
  // First run, signed out of the GitHub CLI; the daemon has a client ID, as releases do. GitHub
  // signs in as a GitHub App: an expiring user token, and repositories through its installation.
  stub = await startGithubStub("cid", { app: true });
  orso = await startorso({
    setup: { gitServeMs: 0, nodeServeMs: 0 },
    env: { ORSO_GITHUB_API_URL: stub.baseUrl, ORSO_GITHUB_WEB_URL: stub.baseUrl },
  });
});
test.afterEach(async () => {
  await orso.stop();
  await stub.close();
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

  // F1.1: only the repo scope was asked for (no read:user).
  expect(stub.deviceScopes()).toEqual(["repo"]);
  // F1.2: the session keeps what refreshing the token will need.
  const saved = JSON.parse(fs.readFileSync(path.join(orso.tmp, "projects", ".orso", "github.json"), "utf8"));
  expect(saved).toMatchObject({ token: STUB_APP_TOKEN, refreshToken: "ghr_stub", clientId: "cid" });
  // The stub's token lasts 8 hours.
  expect(Date.parse(saved.expiresAt) - Date.now()).toBeGreaterThan(7 * 3600_000);
  expect(Date.parse(saved.expiresAt) - Date.now()).toBeLessThanOrEqual(8 * 3600_000);

  // Back on step 1, the sign-in is gone and the account line shows the user.
  await page.getByTestId("onboarding-dot-1").click();
  await expect(github).toHaveAttribute("data-active", "true");
  await expect(page.getByTestId("onboarding-github-sign-in")).toHaveCount(0);
  await expect(page.getByTestId("onboarding-github-account")).toContainText(`Signed in as ${STUB_USER.login}`);
  await page.getByTestId("onboarding-dot-2").click();
  await expect(page.getByTestId("onboarding-step-site")).toHaveAttribute("data-active", "true");

  // F1.3: "Open a project" lists the installation's two repositories, newest push first, and not
  // the one only /user/repos has. Keep the exact list: the stub answers /user/repos to the app token too.
  await page.getByTestId("onboarding-site-primary").click();
  // The ready site builder moves the form on to the assistant step by itself.
  await expect(page.getByTestId("onboarding-step-assistant")).toHaveAttribute("data-active", "true", { timeout: 60_000 });
  await page.getByTestId("onboarding-next").click();
  const step = page.getByTestId("onboarding-step-first-site");
  // Step 4's choices are radio cards: click the card, as onboarding-first-site.spec does.
  await step.locator("[data-slot='item']").filter({ has: page.getByRole("radio", { name: "Use a GitHub repository" }) }).click();
  const repos = step.getByTestId("repo-browser").getByTestId("repo-item");
  await expect(repos).toHaveText([/acme\/blog/, /acme\/docs/]);
});

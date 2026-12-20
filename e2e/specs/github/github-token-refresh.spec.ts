// Issue #534: a GitHub App's user token lasts 8 hours; orso refreshes it before it runs out, so
// the person isn't asked to sign in again until the refresh token is refused.
import fs from "node:fs";
import os from "node:os";
import path from "node:path";

import { api, startorso, type orsoEnv } from "../../fixtures/daemon";
import { STUB_REFRESHED, startGithubStub, type GithubStub, type GithubStubOptions } from "../../fixtures/githubStub";
import { expect, test } from "../../fixtures/orso";

let orso: orsoEnv;
let stub: GithubStub;
let data: string;

/** Signed in through the stub's device flow with a token that expires in a minute (inside the 5-minute window). */
async function signedIn(opts: GithubStubOptions) {
  stub = await startGithubStub("cid", { app: true, appExpiresIn: 60, ...opts });
  // An empty data folder: no project cloned, so nothing uses the token before the test does.
  data = fs.mkdtempSync(path.join(os.tmpdir(), "orso-e2e-data-"));
  fs.mkdirSync(path.join(data, "projects"));
  fs.mkdirSync(path.join(data, "prefs"));
  orso = await startorso({ data, env: { ORSO_GITHUB_API_URL: stub.baseUrl, ORSO_GITHUB_WEB_URL: stub.baseUrl } });
  expect((await api(orso.origin, orso.token, "POST", "/api/github/device")).ok).toBe(true);
  await expect(async () => {
    const poll = await api(orso.origin, orso.token, "POST", "/api/github/device/poll");
    expect(((await poll.json()) as { status: string }).status).toBe("signedIn");
  }).toPass({ timeout: 15_000 });
  expect(stub.refreshes()).toBe(0);
}

const session = () => JSON.parse(fs.readFileSync(path.join(orso.tmp, "projects", ".orso", "github.json"), "utf8"));

test.afterEach(async () => {
  await orso?.stop();
  await stub?.close();
  if (data) fs.rmSync(data, { recursive: true, force: true });
});

test("a token about to expire is refreshed before the repository list loads", async ({ page }) => {
  await signedIn({});
  await page.goto(`${orso.origin}/?t=${orso.token}`);
  await page.getByRole("button", { name: "Clone…" }).click();
  // The stub accepts only the refreshed token by now, so the list loading proves it was used.
  await expect(page.getByTestId("repo-browser").getByTestId("repo-item")).toHaveText([/acme\/blog/, /acme\/docs/]);

  // F2.1: one refresh, and the session file holds the new pair with its 8-hour expiry.
  expect(stub.refreshes()).toBe(1);
  const saved = session();
  expect(saved).toMatchObject({ token: STUB_REFRESHED.token, refreshToken: STUB_REFRESHED.refreshToken, clientId: "cid" });
  expect(Date.parse(saved.expiresAt) - Date.now()).toBeGreaterThan(7 * 3600_000);
});

test("a refused refresh token asks the person to sign in again", async ({ page }) => {
  await signedIn({ refuseRefresh: true });
  await page.goto(`${orso.origin}/?t=${orso.token}`);
  await page.getByRole("button", { name: "Clone…" }).click();

  // F2.4: the session is cleared and the list's place shows the sign-in prompt and why.
  const browser = page.getByTestId("repo-browser");
  await expect(browser.getByTestId("repo-sign-in")).toBeVisible();
  await expect(browser.getByRole("alert")).toContainText("your GitHub session expired — sign in again");
  expect(stub.refreshes()).toBe(1);
  expect(fs.existsSync(path.join(orso.tmp, "projects", ".orso", "github.json"))).toBe(false);
});

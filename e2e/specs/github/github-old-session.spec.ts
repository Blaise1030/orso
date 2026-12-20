// Issue #535 (F3): orso keeps only a session issued to the app it runs with. e2e runs a custom
// client ID ("cid"), so a file with no client ID is that app's (F3.4) and one for another app is
// dropped with no notice. The notice after dropping orso's old app needs orso's own client ID,
// which e2e can't use: the Go and GhGuide unit tests cover F3.2.
import fs from "node:fs";
import os from "node:os";
import path from "node:path";

import { startorso, type orsoEnv } from "../../fixtures/daemon";
import { STUB_TOKEN, STUB_USER } from "../../fixtures/githubStub";
import { expect, test } from "../../fixtures/orso";

let orso: orsoEnv;
let data: string;

const user = { login: STUB_USER.login, id: 1, name: "Ada Lovelace", avatarUrl: "https://avatars.example/ada.png" };
const sessionPath = () => path.join(orso.tmp, "projects", ".orso", "github.json");

test.afterEach(async () => {
  await orso?.stop();
  if (data) fs.rmSync(data, { recursive: true, force: true });
});

test("a session from before this change is kept for a custom app, and one for another app is dropped", async ({ page }) => {
  // A session file as every orso before this change wrote it: no clientId.
  data = fs.mkdtempSync(path.join(os.tmpdir(), "orso-e2e-data-"));
  fs.mkdirSync(path.join(data, "projects", ".orso"), { recursive: true });
  fs.mkdirSync(path.join(data, "prefs"));
  fs.writeFileSync(path.join(data, "projects", ".orso", "github.json"), JSON.stringify({ token: STUB_TOKEN, user }));
  orso = await startorso({ data });

  // F3.4: still signed in, and the file now names the app the token belongs to.
  await page.goto(`${orso.origin}/?t=${orso.token}`);
  await page.getByRole("button", { name: "Clone…" }).click();
  const browser = page.getByTestId("repo-browser");
  await expect(browser.getByTestId("repo-item").first()).toBeVisible();
  await expect(browser.getByTestId("repo-sign-in")).toHaveCount(0);
  expect(JSON.parse(fs.readFileSync(sessionPath(), "utf8"))).toMatchObject({ token: STUB_TOKEN, clientId: "cid" });

  // F3.1: a session issued to another app is deleted on start; no notice, since orso runs a custom app.
  fs.writeFileSync(sessionPath(), JSON.stringify({ token: STUB_TOKEN, clientId: "other", user }));
  await orso.restart();
  await page.goto(`${orso.origin}/?t=${orso.token}`);
  await page.getByRole("button", { name: "Clone…" }).click();
  await expect(browser.getByTestId("repo-sign-in")).toBeVisible();
  await expect(browser.getByTestId("github-guide-sign-in-button")).toBeVisible();
  await expect(browser.getByTestId("github-reauth-notice")).toHaveCount(0);
  expect(fs.existsSync(sessionPath())).toBe(false);
});

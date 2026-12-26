/** The Projects screen, app settings, GitHub sign-in and first-run setup. */
import fs from "node:fs";
import path from "node:path";

import { api } from "../fixtures/daemon";
import { startGithubStub } from "../fixtures/githubStub";
import { git, parts, shot, startStage, test, write } from "./stage";

test.describe("built-in assistants", () => {
  test.use({ stageOptions: { agents: {} } });
  test("app settings", async ({ stage: { page, env } }) => {
  const { part, done } = parts(page);
  const tab = async (name: string, ready: string) => {
    await page.goto(`${env.origin}/settings?tab=${name}`);
    await page.getByTestId(ready).waitFor();
    await page.getByText("Checking your setup…").first().waitFor({ state: "detached", timeout: 30_000 });
    await page.getByTestId(`app-settings-section-${name}`).evaluate((el) => el.scrollIntoView({ block: "center" }));
    await page.waitForTimeout(600);
  };
  const section = (name: string) => page.getByTestId(`app-settings-section-${name}`);
  await part("providers", async () => {
    await tab("assistant", "assistant-settings-rows");
    await shot(page, "choose-an-assistant/providers", { of: section("assistant"), pad: 20 });
  });
  await part("set up", async () => {
    await page.getByTestId("assistant-action-claude").click();
    await page.waitForTimeout(1200);
    await shot(page, "choose-an-assistant/set-it-up", { of: page.getByTestId("assistant-guide-claude"), pad: 20 });
    await page.keyboard.press("Escape");
  });
  await part("local assistant", async () => {
    await tab("assistant", "assistant-settings-rows");
    await page.getByTestId("assistant-settings-add").click();
    await page.getByTestId("add-assistant-tab-local").click();
    await page.getByTestId("add-assistant-local-id").fill("my-agent");
    await shot(page, "choose-an-assistant/add-assistant", { of: page.getByRole("dialog") });
    await page.keyboard.press("Escape");
  });
  await part("site builder", async () => {
    await tab("builder", "site-builder-settings");
    await shot(page, "assistant-wont-start/site-builder", { of: section("builder"), pad: 20 });
  });
  await part("github", async () => {
    await tab("github", "github-settings");
    await shot(page, "sign-in-with-github/connected", { of: section("github"), pad: 20 });
  });
  await part("about", async () => {
    await tab("about", "about-settings");
    await shot(page, "report-a-problem/version", { of: section("about"), pad: 20 });
  });
  done();
  });
});

test("projects screen", async ({ stage: { page, env } }) => {
  const { part, done } = parts(page);
  const site = path.join(env.tmp, "harbour-cafe");
  write(site, { "index.html": "<h1>Harbour Cafe</h1>\n" });
  git(site, "init", "-q", "-b", "main");
  git(site, "add", "-A");
  git(site, "commit", "-qm", "site");
  await api(env.origin, env.token, "POST", "/api/projects/open", { path: site });
  env.github.setRepos(["ada/harbour-cafe-site", "ada/portfolio", "northway/walks", "northway/shop"]);
  const home = async () => {
    await page.goto(env.origin);
    await page.getByTestId("home-actions").waitFor();
    await page.waitForTimeout(600);
  };
  await home();
  await part("actions", () => shot(page, "install-orso/open-orso", { of: [page.getByTestId("home-brand"), page.getByTestId("home-recent")], pad: 30 }));
  await part("templates", async () => {
    await page.getByRole("button", { name: "New project…" }).click();
    await page.getByTestId("template-gallery").waitFor();
    await shot(page, "create-your-first-site/templates", { of: page.getByTestId("home-new"), pad: 30 });
    await page.getByTestId("template-gallery").getByRole("button").first().click();
    const dialog = page.getByRole("dialog");
    await dialog.getByPlaceholder("Project name").fill("Harbour Cafe");
    await shot(page, "create-your-first-site/name-your-site", { of: dialog });
  });
  await part("clone", async () => {
    await home();
    await page.getByRole("button", { name: "Clone…" }).click();
    await page.getByTestId("repo-item").first().waitFor();
    await shot(page, "open-a-project/clone", { of: page.getByTestId("home-clone"), pad: 30 });
    await shot(page, "github-sign-in-problems/repo-list", { of: page.getByTestId("repo-browser"), pad: 30 });
  });
  await part("open folder", async () => {
    await home();
    await page.getByRole("button", { name: "Open project…" }).click();
    await page.getByLabel("Folder path").fill("/Users/you/sites/harbour-cafe");
    await shot(page, "open-a-project/open-a-folder", { of: page.getByTestId("home-open"), pad: 30 });
  });
  await part("connect", async () => {
    await home();
    const menu = page.getByRole("button", { name: "Actions for harbour-cafe" });
    await menu.click();
    await shot(page, "open-a-project/project-menu", { of: [page.getByTestId("project-harbour-cafe"), page.getByRole("menu")], pad: 40, mark: page.getByRole("menuitem", { name: "Connect to GitHub" }) });
    await page.getByRole("menuitem", { name: "Connect to GitHub" }).click();
    await page.getByRole("dialog").waitFor();
    await page.waitForTimeout(800);
    await shot(page, "create-your-first-site/connect-to-github", { of: page.getByRole("dialog") });
  });
  done();
});

test("signed out", async ({ page }) => {
  const github = await startGithubStub("cid", { app: true });
  const env = await startStage({ setup: { gitServeMs: 0, nodeServeMs: 0 }, env: { ORSO_GITHUB_API_URL: github.baseUrl, ORSO_GITHUB_WEB_URL: github.baseUrl } });
  const { part, done } = parts(page);
  try {
    await page.addInitScript(() => localStorage.setItem("cms:setup-dismissed", "1"));
    await page.goto(`${env.origin}/?t=${env.token}`);
    await part("sign in", async () => {
      await page.goto(`${env.origin}/settings?tab=github`);
      await page.getByTestId("github-settings").waitFor();
      await page.getByText("Checking your setup…").first().waitFor({ state: "detached", timeout: 30_000 });
      await shot(page, "sign-in-with-github/sign-in", { of: page.getByTestId("app-settings-section-github"), pad: 20 });
      await page.getByTestId("app-settings-section-github").getByRole("button", { name: /Sign in/ }).first().click();
      await page.getByText("ABCD-1234").waitFor();
      await shot(page, "sign-in-with-github/one-time-code", { of: page.getByTestId("app-settings-section-github"), pad: 20 });
    });
    done();
  } finally {
    await env.stop();
    await github.close();
  }
});

test("needs permission", async ({ page }) => {
  const env = await startStage({ env: { ORSO_GITHUB_APP_SLUG: "projectorso" } });
  try {
    await page.addInitScript(() => localStorage.setItem("cms:setup-dismissed", "1"));
    await page.goto(`${env.origin}/?t=${env.token}`);
    const site = path.join(env.tmp, "harbour-cafe");
    write(site, { "index.html": "<h1>Harbour Cafe</h1>\n" });
    git(site, "init", "-q", "-b", "main");
    git(site, "add", "-A");
    git(site, "commit", "-qm", "site");
    await api(env.origin, env.token, "POST", "/api/projects/open", { path: site });
    env.github.setCreateRepoRefused(true);
    await page.goto(env.origin);
    await page.getByRole("button", { name: "Actions for harbour-cafe" }).click();
    await page.getByRole("menuitem", { name: "Connect to GitHub" }).click();
    const dialog = page.getByRole("dialog");
    await dialog.getByRole("button", { name: "Create repository" }).click();
    await dialog.getByRole("button", { name: "Confirm" }).click();
    await dialog.getByRole("alert").waitFor();
    await shot(page, "github-sign-in-problems/approve-on-github", { of: dialog });
  } finally {
    await env.stop();
  }
});

test("daemon unreachable", async ({ stage: { page, env } }) => {
  await page.goto(env.origin);
  await page.getByTestId("home-actions").waitFor();
  await page.routeWebSocket(/\/ws/, (socket) => socket.close());
  await page.reload();
  await page.getByText(/Daemon unreachable|Daemon refused/).first().waitFor({ timeout: 40_000 });
  await shot(page, "orso-cant-connect/daemon-unreachable", { of: page.getByRole("button", { name: "Retry" }).locator("xpath=ancestor::*[contains(., 'OFFLINE') or contains(., 'Offline')][1]"), pad: 60 });
});

import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import type { Page } from "@playwright/test";

import { startChange, type orsoEnv } from "../../fixtures/daemon";
import { expect, openChangePanel, test } from "../../fixtures/orso";

function git(cwd: string, args: string[]): string {
  return execFileSync("git", ["-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", ...args], { cwd, encoding: "utf8", stdio: "pipe" }).trim();
}

function pushConflictingMain(tmp: string, bareRemote: string, file = "index.html"): string {
  const pusher = path.join(tmp, "conflict-pusher");
  git(tmp, ["clone", bareRemote, pusher]);
  const latest = file === "index.html" ? "<h1>Latest headline</h1>\n" : '<section id="hero"><h1>Latest headline</h1></section>\n';
  fs.writeFileSync(path.join(pusher, file), latest);
  git(pusher, ["add", file]);
  git(pusher, ["-c", "user.name=Grace", "-c", "user.email=g@example.com", "commit", "-m", "latest headline"]);
  git(pusher, ["push", "origin", "main"]);
  return git(pusher, ["rev-parse", "HEAD"]);
}

/** The agent leaves every collision in place, so the writer ends the combine and picks by hand. */
async function endAndPick(page: Page) {
  const panel = page.getByTestId("chat-panel");
  await expect(panel).toBeVisible({ timeout: 60_000 });
  await expect(panel.getByTestId("sync-status").last()).toHaveText("1 page still needs a decision.", { timeout: 60_000 });
  await page.getByTestId("sync-end").click();
  await expect(page.getByTestId("sync-pick")).toBeVisible();
  await page.getByTestId("sync-pick").click();
  await expect(page.getByTestId("conflict-view")).toBeVisible();
}

/** After a reload the combine is already ended; its chat still offers the manual route. */
async function pickFromEndedChat(page: Page) {
  await expect(page.getByTestId("sync-pick")).toBeVisible({ timeout: 60_000 });
  await page.getByTestId("sync-pick").click();
  await expect(page.getByTestId("conflict-view")).toBeVisible();
}

test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem("orso.chat.provider", "fake-garbage"));
});

test("writer resolves a conflicting page with a visible file choice", async ({ page, orso }) => {
  const { origin, token, projectId, projectDir, bareRemote, tmp } = orso;
  const hero = "src/content/sections/hero.mdx";
  fs.mkdirSync(path.join(projectDir, "src/content/sections"), { recursive: true });
  fs.writeFileSync(path.join(projectDir, hero), '<section id="hero"><h1>Base headline</h1></section>\n');
  const packageJson = JSON.parse(fs.readFileSync(path.join(projectDir, "package.json"), "utf8")) as { scripts: Record<string, string> };
  packageJson.scripts.build = "mkdir -p dist && cp src/content/sections/hero.mdx dist/index.html";
  fs.writeFileSync(path.join(projectDir, "package.json"), JSON.stringify(packageJson));
  git(projectDir, ["add", "package.json", hero]);
  git(projectDir, ["commit", "-m", "add static preview build"]);
  git(projectDir, ["push", "origin", "main"]);
  fs.mkdirSync(path.join(projectDir, "node_modules"), { recursive: true });
  await page.goto(`${origin}/?t=${token}`);
  await startChange(orso, "New page: Home");
  await page.goto(`${origin}/p/${projectId}`);
  await expect(page.getByTestId("active-change")).toHaveText("Home");

  fs.writeFileSync(path.join(projectDir, hero), '<section id="hero"><h1>Your headline</h1></section>\n');
  git(projectDir, ["add", hero]);
  git(projectDir, ["commit", "-m", "your headline"]);
  const before = git(projectDir, ["rev-parse", "HEAD"]);
  const latest = pushConflictingMain(tmp, bareRemote, hero);

  await openChangePanel(page);
  await page.getByTestId("get-latest").click();
  await endAndPick(page);
  await expect(page.getByTestId("conflict-file")).toContainText("hero.mdx");
  await expect(page.frameLocator('iframe[title="yours preview"]').locator("h1")).toHaveText("Your headline");
  await expect(page.frameLocator('iframe[title="latest preview"]').locator("h1")).toHaveText("Latest headline");
  await expect(page.frameLocator('iframe[title="yours preview"]').locator("style[data-conflict-highlight]")).toHaveCount(1);
  await expect(page.getByTestId("finish-conflict")).toBeDisabled();
  await page.reload();
  await pickFromEndedChat(page);
  await page.getByTestId("keep-yours").click();
  await expect(page.frameLocator('iframe[title="result preview"]').locator("h1")).toHaveText("Your headline");
  await expect(page.getByTestId("finish-conflict")).toBeEnabled();
  await page.getByTestId("finish-conflict").click();
  await expect(page.getByTestId("conflict-view")).toHaveCount(0);
  const merged = git(projectDir, ["rev-parse", "HEAD"]);
  expect(git(projectDir, ["rev-list", "--parents", "-n", "1", merged])).toBe(`${merged} ${before} ${latest}`);
  expect(fs.readFileSync(path.join(projectDir, hero), "utf8")).toBe('<section id="hero"><h1>Your headline</h1></section>\n');
});

test("writer can abandon a conflict without moving the branch", async ({ page, orso }) => {
  const { origin, token, projectId, projectDir, bareRemote, tmp } = orso;
  await page.goto(`${origin}/?t=${token}`);
  await startChange(orso, "New page: Home");
  await page.goto(`${origin}/p/${projectId}`);
  await expect(page.getByTestId("active-change")).toHaveText("Home");
  fs.writeFileSync(path.join(projectDir, "index.html"), "<h1>Your headline</h1>\n");
  git(projectDir, ["add", "index.html"]);
  git(projectDir, ["commit", "-m", "your headline"]);
  const before = git(projectDir, ["rev-parse", "HEAD"]);
  pushConflictingMain(tmp, bareRemote);
  await openChangePanel(page);
  await page.getByTestId("get-latest").click();
  await endAndPick(page);
  await page.getByTestId("abandon-conflict").click();
  await page.getByTestId("confirm-abandon").click();
  await expect(page.getByTestId("conflict-view")).toHaveCount(0);
  expect(git(projectDir, ["rev-parse", "HEAD"])).toBe(before);
  expect(git(projectDir, ["status", "--porcelain", "--untracked-files=no"])).toBe("");
});

test("writer resolves a deleted-versus-edited page by choosing a side", async ({ page, orso }) => {
  const { origin, token, projectId, projectDir, bareRemote, tmp } = orso;
  fs.writeFileSync(path.join(projectDir, "index.html"), "<h1>Base headline</h1>\n");
  git(projectDir, ["add", "index.html"]);
  git(projectDir, ["commit", "-m", "add home"]);
  git(projectDir, ["push", "origin", "main"]);
  await page.goto(`${origin}/?t=${token}`);
  await startChange(orso, "Remove home page");
  await page.goto(`${origin}/p/${projectId}`);
  await expect(page.getByTestId("active-change")).toHaveText("Remove home page");
  git(projectDir, ["rm", "index.html"]);
  git(projectDir, ["commit", "-m", "remove home"]);
  pushConflictingMain(tmp, bareRemote);
  await openChangePanel(page);
  await page.getByTestId("get-latest").click();
  await endAndPick(page);
  await expect(page.getByTestId("conflict-file")).toContainText("index.html");
  await expect(page.getByTestId("keep-yours")).toHaveText("Keep your deletion");
  await expect(page.getByTestId("keep-both")).toBeDisabled();
  await page.getByTestId("use-latest").click();
  await expect(page.getByTestId("finish-conflict")).toBeEnabled();
  await page.getByTestId("finish-conflict").click();
  await expect(page.getByTestId("conflict-view")).toHaveCount(0);
  expect(fs.readFileSync(path.join(projectDir, "index.html"), "utf8")).toBe("<h1>Latest headline</h1>\n");
});

/** A task and the live site both changed index.html; the writer has ended the combine and opened the picker. */
async function openConflictView(page: Page, orso: orsoEnv) {
  const { origin, token, projectId, projectDir, bareRemote, tmp } = orso;
  await page.goto(`${origin}/?t=${token}`);
  await startChange(orso, "New page: Home");
  await page.goto(`${origin}/p/${projectId}`);
  await expect(page.getByTestId("active-change")).toHaveText("Home");
  fs.writeFileSync(path.join(projectDir, "index.html"), "<h1>Your headline</h1>\n");
  git(projectDir, ["add", "index.html"]);
  git(projectDir, ["commit", "-m", "your headline"]);
  pushConflictingMain(tmp, bareRemote);
  await openChangePanel(page);
  await page.getByTestId("get-latest").click();
  await endAndPick(page);
}

// Toasts render in Nuxt UI's (reka-ui) toaster, a region labelled "Notifications (F8)".
const toastsOf = (page: Page) => page.getByRole("region", { name: /Notifications/ });

test("a choice the daemon refuses shows an error toast, leaves the page undecided, and the next try closes the toast", async ({ page, orso }) => {
  // Fail the first choice only; the retry goes through.
  let failChoice = true;
  await page.route("**/api/changes/conflicts/*/choice", (route) =>
    failChoice
      ? route.fulfill({ status: 500, json: { error: { code: "EIO", message: "writing the choice failed: disk full" } } })
      : route.continue(),
  );
  await openConflictView(page, orso);

  await page.getByTestId("keep-yours").click();
  await expect(toastsOf(page)).toContainText("Couldn't save your choice");
  await expect(toastsOf(page)).toContainText("writing the choice failed: disk full");
  // The view stays as it was: still open, nothing decided, no inline error line.
  await expect(page.getByTestId("conflict-view")).toBeVisible();
  await expect(page.getByTestId("conflict-progress")).toHaveText("0 of 1 decided");
  await expect(page.getByTestId("conflict-view").getByRole("alert")).toHaveCount(0);
  await expect(page.getByTestId("finish-conflict")).toBeDisabled();

  failChoice = false;
  await page.getByTestId("keep-yours").click();
  await expect(page.getByTestId("conflict-progress")).toHaveText("1 of 1 decided");
  // The success closes the toast at once; a short wait tells that from the toast timing out.
  await expect(toastsOf(page)).not.toContainText("Couldn't save your choice", { timeout: 1_000 });
});

test("a failed abandon shows an error toast and the conflict stays open; the next try closes it", async ({ page, orso }) => {
  const { projectDir } = orso;
  let failAbandon = true;
  await page.route("**/api/changes/conflicts/*/abandon", (route) =>
    failAbandon
      ? route.fulfill({ status: 500, json: { error: { code: "EIO", message: "stopping failed: disk full" } } })
      : route.continue(),
  );
  await openConflictView(page, orso);
  const before = git(projectDir, ["rev-parse", "HEAD"]);

  await page.getByTestId("abandon-conflict").click();
  await page.getByTestId("confirm-abandon").click();
  await expect(toastsOf(page)).toContainText("Couldn't stop resolving");
  await expect(toastsOf(page)).toContainText("stopping failed: disk full");
  await expect(page.getByTestId("conflict-view")).toBeVisible();
  await expect(page.getByTestId("conflict-file")).toBeVisible();
  await expect(page.getByTestId("conflict-view").getByRole("alert")).toHaveCount(0);

  failAbandon = false;
  await page.getByTestId("abandon-conflict").click();
  await page.getByTestId("confirm-abandon").click();
  await expect(page.getByTestId("conflict-view")).toHaveCount(0);
  await expect(toastsOf(page)).not.toContainText("Couldn't stop resolving", { timeout: 1_000 });
  expect(git(projectDir, ["rev-parse", "HEAD"])).toBe(before);
});

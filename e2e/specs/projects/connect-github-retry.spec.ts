import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import {
  blockPushes,
  createEmptyRemote,
  refusePushes,
  remoteHooksConfig,
  WORKFLOW_REFUSAL,
} from "../../fixtures/bareRemote";
import { api, startorso } from "../../fixtures/daemon";
import { expect, test } from "../../fixtures/orso";

/**
 * Connect a local site to GitHub, slice 4 (docs/specs/2026-12-19-github-connect.md, F3.2, F3.3):
 * when the upload fails the link is kept and the dialog offers Retry, which uploads the site.
 */

const git = (cwd: string, ...args: string[]) =>
  execFileSync("git", ["-c", "user.name=E2E", "-c", "user.email=e2e@example.com", ...args], { cwd, encoding: "utf8" }).trim();

// F3.2, F3.3
test("a failed upload keeps the link and says so, and Retry uploads the site", async ({ orso, page }) => {
  const dir = path.join(orso.tmp, "local-site");
  fs.mkdirSync(dir);
  git(dir, "init", "-q", "-b", "main");
  fs.writeFileSync(path.join(dir, "index.html"), "<h1>hello</h1>\n");
  git(dir, "add", "index.html");
  git(dir, "commit", "-q", "-m", "site");
  const opened = await api(orso.origin, orso.token, "POST", "/api/projects/open", { path: dir });
  expect(opened.status).toBe(201);
  const { id, name } = (await opened.json()) as { id: string; name: string };

  const repo = `ada/${id}`;
  const bare = createEmptyRemote(path.join(orso.tmp, "git"), repo);
  blockPushes(bare, true);
  // The daemon's teardown removes its temp folder, which a read-only objects/ would stop.
  try {
    orso.github.setRepos([repo]);

    await page.goto(`${orso.origin}/?t=${orso.token}`);
    const card = page.getByTestId(`project-${id}`);
    await page.getByRole("button", { name: `Actions for ${name}` }).click();
    await page.getByRole("menuitem", { name: "Connect to GitHub" }).click();
    const dialog = page.getByRole("dialog");
    await dialog.getByRole("button", { name: `Use ${repo}` }).click();
    await dialog.getByRole("button", { name: "Confirm" }).click();

    // F3.2: a plain error naming the repo, Retry, and the link kept.
    const alert = dialog.getByRole("alert");
    await expect(alert).toContainText(`linked to ${repo}, but it wasn't uploaded`, { timeout: 60_000 });
    await expect(card).toContainText(repo);
    expect(git(dir, "config", "--get", "remote.origin.url")).toContain(`${repo}.git`);
    expect(git(bare, "for-each-ref")).toBe("");

    // F3.3: Retry connects the same repo again and uploads the site.
    blockPushes(bare, false);
    await dialog.getByRole("button", { name: "Retry" }).click();
    await expect(dialog.getByTestId("connect-github-done")).toContainText("Your site is on GitHub", { timeout: 60_000 });
    await expect(dialog.getByTestId("connect-github-done").getByRole("link")).toHaveText(repo);
    expect(git(bare, "rev-parse", "refs/heads/main")).toBe(git(dir, "rev-parse", "refs/heads/main"));
  } finally {
    blockPushes(bare, false);
  }
});

// Create-repo spec F4.2 (docs/specs/2026-12-25-create-github-repo.md)
test("when GitHub refuses the site's deploy workflow, the dialog asks for permission, and Retry uploads the site", async ({
  page,
}, testInfo) => {
  fs.mkdirSync(testInfo.outputPath(), { recursive: true });
  const orso = await startorso({
    env: {
      // Signed in as orso's app would be, so there is a page to approve it on.
      ORSO_GITHUB_APP_SLUG: "projectorso",
      GIT_CONFIG_GLOBAL: remoteHooksConfig(testInfo.outputPath()),
    },
  });
  try {
    const dir = path.join(orso.tmp, "astro-site");
    fs.mkdirSync(path.join(dir, ".github/workflows"), { recursive: true });
    git(dir, "init", "-q", "-b", "main");
    fs.writeFileSync(path.join(dir, ".github/workflows/deploy.yml"), "on: push\n");
    git(dir, "add", "-A");
    git(dir, "commit", "-q", "-m", "site");
    const opened = await api(orso.origin, orso.token, "POST", "/api/projects/open", { path: dir });
    expect(opened.status).toBe(201);
    const { id, name } = (await opened.json()) as { id: string; name: string };

    const repo = `ada/${id}`;
    const bare = createEmptyRemote(path.join(orso.tmp, "git"), repo);
    refusePushes(bare, WORKFLOW_REFUSAL);
    orso.github.setRepos([repo]);

    await page.goto(`${orso.origin}/?t=${orso.token}`);
    await page.getByRole("button", { name: `Actions for ${name}` }).click();
    await page.getByRole("menuitem", { name: "Connect to GitHub" }).click();
    const dialog = page.getByRole("dialog");
    await dialog.getByRole("button", { name: `Use ${repo}` }).click();
    await dialog.getByRole("button", { name: "Confirm" }).click();

    await expect(dialog.getByRole("alert")).toHaveText(
      "orso needs your permission to upload this site's deploy workflow.",
      { timeout: 60_000 },
    );
    await expect(dialog.getByRole("link", { name: "Approve on GitHub" })).toHaveAttribute(
      "href",
      `${orso.github.baseUrl}/apps/projectorso/installations/new`,
    );
    // The link is kept: on the card, and in the site's git.
    await expect(page.getByTestId(`project-${id}`)).toContainText(repo);
    expect(git(dir, "config", "--get", "remote.origin.url")).toContain(`${repo}.git`);
    expect(git(bare, "for-each-ref")).toBe("");

    // Approved: GitHub takes the push now.
    refusePushes(bare, null);
    await dialog.getByRole("button", { name: "Retry" }).click();
    await expect(dialog.getByTestId("connect-github-done")).toContainText("Your site is on GitHub", { timeout: 60_000 });
    expect(git(bare, "rev-parse", "refs/heads/main")).toBe(git(dir, "rev-parse", "refs/heads/main"));
  } finally {
    await orso.stop();
  }
});

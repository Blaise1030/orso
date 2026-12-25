import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import { api, type orsoEnv, startorso } from "../../fixtures/daemon";
import { STUB_USER } from "../../fixtures/githubStub";
import { expect, test } from "../../fixtures/orso";

/**
 * Put a local site in a new GitHub repository. orso creates it
 * (docs/specs/2026-12-25-create-github-repo.md, F1), or the writer makes it on GitHub's own form,
 * then picks it in the dialog once orso can see it (docs/specs/2026-12-19-github-connect.md, F1).
 */

const rev = (cwd: string, ref: string) =>
  execFileSync("git", ["rev-parse", "--verify", "-q", ref], { cwd, encoding: "utf8" }).trim();

/** A local folder with one commit, opened in orso: a site with no repo, without the template's install. */
async function openLocalSite(orso: orsoEnv): Promise<{ id: string; name: string; dir: string }> {
  const dir = path.join(orso.tmp, "local-site");
  fs.mkdirSync(dir);
  const git = (...args: string[]) =>
    execFileSync("git", ["-c", "user.name=E2E", "-c", "user.email=e2e@example.com", ...args], { cwd: dir });
  git("init", "-q", "-b", "main");
  fs.writeFileSync(path.join(dir, "index.html"), "<h1>hello</h1>\n");
  git("add", "index.html");
  git("commit", "-q", "-m", "site");
  const opened = await api(orso.origin, orso.token, "POST", "/api/projects/open", { path: dir });
  expect(opened.status).toBe(201);
  return { ...((await opened.json()) as { id: string; name: string }), dir };
}

// Create-repo spec F1.1, F1.3, F1.4
test("orso creates a private repository named after the site and uploads main to it", async ({ orso, page }) => {
  const { id, name, dir } = await openLocalSite(orso);
  const repo = `${STUB_USER.login}/${id}`;
  const bare = path.join(orso.tmp, "git", STUB_USER.login, `${id}.git`);

  await page.goto(`${orso.origin}/?t=${orso.token}`);
  await page.getByRole("button", { name: `Actions for ${name}` }).click();
  await page.getByRole("menuitem", { name: "Connect to GitHub" }).click();
  const dialog = page.getByRole("dialog");
  await expect(dialog.getByRole("textbox", { name: "Repository name" })).toHaveValue(id);
  await expect(dialog.getByRole("checkbox", { name: "Private" })).toBeChecked();
  await dialog.getByRole("button", { name: "Create repository" }).click();

  await expect(dialog.getByTestId("connect-github-confirm")).toContainText(`uploaded to ${repo}`);
  expect(fs.existsSync(bare)).toBe(false);
  await dialog.getByRole("button", { name: "Confirm" }).click();

  await expect(dialog.getByTestId("connect-github-done")).toContainText("Your site is on GitHub", { timeout: 60_000 });
  expect(orso.github.createRepoPosts()).toEqual([{ name: id, private: true, auto_init: false }]);
  await expect(dialog.getByRole("link", { name: repo })).toHaveAttribute("href", `https://github.com/${repo}`);
  await dialog.getByRole("button", { name: "Done" }).click();
  await expect(page.getByTestId(`project-${id}`)).toContainText(repo);
  expect(rev(bare, "refs/heads/main")).toBe(rev(dir, "refs/heads/main"));
});

// Create-repo spec F1.6
test("when GitHub refuses, the dialog asks for permission and offers GitHub's own form", async ({ page }) => {
  // Signed in as orso's app would be, so there is a page to approve it on.
  const orso = await startorso({ env: { ORSO_GITHUB_APP_SLUG: "projectorso" } });
  try {
    const { id, name } = await openLocalSite(orso);
    orso.github.setCreateRepoRefused(true);

    await page.goto(`${orso.origin}/?t=${orso.token}`);
    await page.getByRole("button", { name: `Actions for ${name}` }).click();
    await page.getByRole("menuitem", { name: "Connect to GitHub" }).click();
    const dialog = page.getByRole("dialog");
    await dialog.getByRole("button", { name: "Create repository" }).click();
    await dialog.getByRole("button", { name: "Confirm" }).click();

    await expect(dialog.getByRole("alert")).toContainText("orso needs your permission to create repositories");
    await expect(dialog.getByRole("link", { name: "Approve on GitHub" })).toHaveAttribute(
      "href",
      `${orso.github.baseUrl}/apps/projectorso/installations/new`,
    );
    await expect(dialog.getByRole("link", { name: "Create on GitHub" })).toHaveAttribute(
      "href",
      `https://github.com/new?name=${id}&owner=%40me&visibility=private`,
    );
    await expect(page.getByTestId(`project-${id}`)).not.toContainText(`${STUB_USER.login}/`);
  } finally {
    await orso.stop();
  }
});

// F1.1, F1.2, F1.3, F1.4
test("a local site gets a repo made on GitHub: the dialog links to GitHub's form, then lists it and uploads main", async ({
  page,
}) => {
  // Create runs `npm install` for the template.
  test.setTimeout(600_000);
  // Signed in as orso's app would be: the list links to choosing repositories.
  const orso = await startorso({ env: { ORSO_GITHUB_APP_SLUG: "projectorso" } });
  try {
    orso.github.setRepos([]);
    const created = await api(orso.origin, orso.token, "POST", "/api/projects", { name: "Local site" });
    expect(created.status).toBe(201);
    const { id } = (await created.json()) as { id: string };
    const repo = `${STUB_USER.login}/${id}`;
    const bare = path.join(orso.tmp, "git", STUB_USER.login, `${id}.git`);

    await page.goto(`${orso.origin}/?t=${orso.token}`);
    const card = page.getByTestId(`project-${id}`);
    await expect(card).toContainText("Local site");
    await expect(card).not.toContainText(repo);

    await page.getByRole("button", { name: "Actions for Local site" }).click();
    await page.getByRole("menuitem", { name: "Connect to GitHub" }).click();

    const dialog = page.getByRole("dialog");
    await expect(dialog.getByRole("link", { name: "Create on GitHub" })).toHaveAttribute(
      "href",
      `https://github.com/new?name=${id}&owner=%40me&visibility=private`,
    );
    await expect(dialog.getByTestId("connect-github-create")).toContainText("without a README");
    await expect(dialog.getByRole("link", { name: "Choose repositories on GitHub" })).toHaveAttribute(
      "href",
      `${orso.github.baseUrl}/apps/projectorso/installations/new`,
    );

    // The writer makes the repo on GitHub and gives orso access; coming back to the window lists it.
    fs.mkdirSync(bare, { recursive: true });
    execFileSync("git", ["init", "-q", "--bare", "--initial-branch=main"], { cwd: bare });
    orso.github.setRepos([repo]);
    await page.evaluate(() => {
      window.dispatchEvent(new Event("blur"));
      window.dispatchEvent(new Event("focus"));
    });
    await dialog.getByRole("button", { name: `Use ${repo}` }).click();

    const confirm = dialog.getByTestId("connect-github-confirm");
    await expect(confirm).toContainText(`will be uploaded to GitHub as ${repo}`);
    await expect(confirm).toContainText("this also puts your live site online");
    await dialog.getByRole("button", { name: "Confirm" }).click();

    await expect(dialog.getByTestId("connect-github-done")).toContainText("Your site is on GitHub", { timeout: 60_000 });
    await expect(dialog.getByRole("link", { name: repo })).toHaveAttribute("href", `https://github.com/${repo}`);
    await dialog.getByRole("button", { name: "Done" }).click();
    await expect(card).toContainText(repo);

    expect(rev(bare, "refs/heads/main")).toBe(rev(path.join(orso.tmp, "projects", id), "refs/heads/main"));
    // Creating through orso works too since the create-repo spec (it answered 405 before).
    expect((await api(orso.origin, orso.token, "POST", "/api/github/repos", { name: "x", private: true })).status).toBe(201);
  } finally {
    await orso.stop();
  }
});

// F1.6
test("signed out, Connect to GitHub shows the GitHub sign-in step first", async ({ orso, page }) => {
  // A local folder is a site with no repo, without the template's install.
  const dir = path.join(orso.tmp, "local-site");
  fs.mkdirSync(dir);
  execFileSync("git", ["init", "-q", "-b", "main"], { cwd: dir });
  const opened = await api(orso.origin, orso.token, "POST", "/api/projects/open", { path: dir });
  expect(opened.status).toBe(201);
  const { name } = (await opened.json()) as { name: string };
  expect((await api(orso.origin, orso.token, "POST", "/api/github/signout")).ok).toBe(true);

  await page.goto(`${orso.origin}/?t=${orso.token}`);
  await page.getByRole("button", { name: `Actions for ${name}` }).click();
  await page.getByRole("menuitem", { name: "Connect to GitHub" }).click();

  const dialog = page.getByRole("dialog");
  await expect(dialog.getByTestId("github-guide")).toBeVisible();
  await expect(dialog.getByRole("link", { name: "Create on GitHub" })).toHaveCount(0);
});

import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import { api, startorso } from "../../fixtures/daemon";
import { STUB_USER } from "../../fixtures/githubStub";
import { expect, test } from "../../fixtures/orso";

/**
 * Connect a local site to GitHub, Create on GitHub (docs/specs/2026-12-19-github-connect.md, F1):
 * a site made from a template gets a repo the writer makes on GitHub's own form, then picks in the
 * dialog once orso can see it, and its `main` is uploaded.
 */

const rev = (cwd: string, ref: string) =>
  execFileSync("git", ["rev-parse", "--verify", "-q", ref], { cwd, encoding: "utf8" }).trim();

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
    await expect(dialog.getByTestId("connect-github-create")).toContainText("don't add a README");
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
    // F1.2: orso has no way to create a repository itself.
    expect((await api(orso.origin, orso.token, "POST", "/api/github/repos", { name: "x", private: true })).status).toBe(405);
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

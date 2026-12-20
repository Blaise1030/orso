import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import { api } from "../../fixtures/daemon";
import { STUB_USER } from "../../fixtures/githubStub";
import { expect, test } from "../../fixtures/orso";

/**
 * Connect a local site to GitHub, slice 1 (docs/specs/2026-12-19-github-connect.md, F1): a site
 * made from a template gets a new GitHub repo from its card menu, and its `main` is uploaded.
 */

const rev = (cwd: string, ref: string) =>
  execFileSync("git", ["rev-parse", "--verify", "-q", ref], { cwd, encoding: "utf8" }).trim();

// F1.1, F1.2, F1.3, F1.4
test("a local site gets a new GitHub repo from its card menu, and its main is uploaded", async ({ orso, page }) => {
  // Create runs `npm install` for the template.
  test.setTimeout(600_000);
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
  await expect(dialog.getByRole("textbox", { name: "Repository name" })).toHaveValue(id);
  await expect(dialog.getByRole("checkbox", { name: "Private" })).toBeChecked();
  await dialog.getByRole("button", { name: "Continue" }).click();

  const confirm = dialog.getByTestId("connect-github-confirm");
  await expect(confirm).toContainText(`will be uploaded to GitHub as ${repo}`);
  await expect(confirm).toContainText("this also puts your live site online");
  // Nothing is created before Confirm.
  expect(fs.existsSync(bare)).toBe(false);
  await dialog.getByRole("button", { name: "Confirm" }).click();

  await expect(dialog.getByTestId("connect-github-done")).toContainText("Your site is on GitHub", { timeout: 60_000 });
  await expect(dialog.getByRole("link", { name: repo })).toHaveAttribute("href", `https://github.com/${repo}`);
  await dialog.getByRole("button", { name: "Done" }).click();
  await expect(card).toContainText(repo);

  expect(rev(bare, "refs/heads/main")).toBe(rev(path.join(orso.tmp, "projects", id), "refs/heads/main"));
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
  await expect(dialog.getByRole("textbox", { name: "Repository name" })).toHaveCount(0);
});

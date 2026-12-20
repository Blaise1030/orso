import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import { api } from "../../fixtures/daemon";
import { expect, test } from "../../fixtures/orso";

/**
 * Connect a local site to GitHub, slice 2 (docs/specs/2026-12-19-github-connect.md, F1.2, F2.1,
 * F2.2, F2.4): the dialog lists the repos the writer can push to, refuses one that already has
 * other files, and links and uploads an empty one.
 */

const git = (cwd: string, ...args: string[]) =>
  execFileSync("git", ["-c", "user.name=E2E", "-c", "user.email=e2e@example.com", ...args], { cwd, encoding: "utf8" }).trim();

/** An empty bare repo at `{gitRoot}/{repo}.git`, as GitHub makes one (HEAD on main); with `readme`, one commit of its own. */
function githubRepo(gitRoot: string, repo: string, readme = false) {
  const bare = path.join(gitRoot, `${repo}.git`);
  fs.mkdirSync(bare, { recursive: true });
  // GitHub's default branch is main, whatever git's own default is.
  git(bare, "init", "-q", "--bare", "--initial-branch=main");
  if (readme) {
    const seed = fs.mkdtempSync(path.join(gitRoot, "seed-"));
    git(seed, "init", "-q", "-b", "main");
    fs.writeFileSync(path.join(seed, "README.md"), "# readme\n");
    git(seed, "add", "README.md");
    git(seed, "commit", "-q", "-m", "README");
    git(seed, "push", "-q", bare, "main");
  }
  return bare;
}

// F1.2, F2.1, F2.2, F2.4
test("a local site is linked to a repo the writer picks: other files are refused, an empty one is uploaded", async ({
  orso,
  page,
}) => {
  const dir = path.join(orso.tmp, "local-site");
  fs.mkdirSync(dir);
  git(dir, "init", "-q", "-b", "main");
  fs.writeFileSync(path.join(dir, "index.html"), "<h1>hello</h1>\n");
  git(dir, "add", "index.html");
  git(dir, "commit", "-q", "-m", "site");
  const opened = await api(orso.origin, orso.token, "POST", "/api/projects/open", { path: dir });
  expect(opened.status).toBe(201);
  const { id, name } = (await opened.json()) as { id: string; name: string };

  const gitRoot = path.join(orso.tmp, "git");
  const empty = githubRepo(gitRoot, "ada/empty");
  githubRepo(gitRoot, "ada/readme", true);
  orso.github.setRepos(["ada/empty", "ada/readme", "acme/locked"], ["acme/locked"]);

  await page.goto(`${orso.origin}/?t=${orso.token}`);
  const card = page.getByTestId(`project-${id}`);
  await page.getByRole("button", { name: `Actions for ${name}` }).click();
  await page.getByRole("menuitem", { name: "Connect to GitHub" }).click();
  const dialog = page.getByRole("dialog");

  // F1.2: a new repo is made on GitHub's own form, filled in.
  await expect(dialog.getByRole("link", { name: "Create on GitHub" })).toHaveAttribute(
    "href",
    `https://github.com/new?name=${id}&owner=%40me&visibility=private`,
  );
  // F2.1: only the repos the writer can push to, narrowed by the filter.
  const items = dialog.getByTestId("repo-item");
  await expect(items).toHaveText([/ada\/empty/, /ada\/readme/]);
  await dialog.getByRole("textbox", { name: "Search repositories" }).fill("readme");
  await expect(items).toHaveText([/ada\/readme/]);

  // F2.4: a repo with other files is refused, and nothing is linked.
  await dialog.getByRole("button", { name: "Use ada/readme" }).click();
  const confirm = dialog.getByTestId("connect-github-confirm");
  await expect(confirm).toContainText("will be uploaded to GitHub as ada/readme");
  await expect(confirm).toContainText("already holds this site's history");
  await dialog.getByRole("button", { name: "Confirm" }).click();
  await expect(dialog.getByRole("alert")).toContainText("ada/readme already has other files", { timeout: 60_000 });
  expect(() => git(dir, "config", "--get", "remote.origin.url")).toThrow();
  await expect(card).not.toContainText("ada/readme");

  // F2.2: an empty repo is linked and the site uploaded.
  await dialog.getByRole("button", { name: "Back" }).click();
  await dialog.getByRole("textbox", { name: "Search repositories" }).fill("");
  await dialog.getByRole("button", { name: "Use ada/empty" }).click();
  await dialog.getByRole("button", { name: "Confirm" }).click();
  await expect(dialog.getByTestId("connect-github-done")).toContainText("Your site is on GitHub", { timeout: 60_000 });
  await dialog.getByRole("button", { name: "Done" }).click();
  await expect(card).toContainText("ada/empty");
  expect(git(empty, "rev-parse", "refs/heads/main")).toBe(git(dir, "rev-parse", "refs/heads/main"));
});

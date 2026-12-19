import { execFileSync } from "node:child_process";
import path from "node:path";

import { fileGitUrl } from "../../fixtures/bareRemote";
import { api } from "../../fixtures/daemon";
import { expect, test } from "../../fixtures/orso";

/**
 * Git state from the repository, slice 2 (docs/specs/2026-12-19-git-native-state.md, F1): a
 * project's GitHub repo is read from its `origin`, so a remote added outside orso shows up.
 */

// F1.1, F1.3
test("a local site shows the GitHub repo once origin is added outside orso", async ({ orso, page }) => {
  // Create runs `npm install` for the template.
  test.setTimeout(600_000);
  const created = await api(orso.origin, orso.token, "POST", "/api/projects", { name: "Local site" });
  expect(created.status).toBe(201);
  const { id } = (await created.json()) as { id: string };

  await page.goto(`${orso.origin}/?t=${orso.token}`);
  const card = page.getByTestId(`project-${id}`);
  await expect(card).toContainText("Local site");
  await expect(card).not.toContainText("owner/site");
  // The clone the fixture opened still reports its repo.
  await expect(page.getByTestId(`project-${orso.projectId}`)).toContainText("acme/site");

  const origin = `${fileGitUrl(path.join(orso.tmp, "git"))}/owner/site.git`;
  execFileSync("git", ["remote", "add", "origin", origin], { cwd: path.join(orso.tmp, "projects", id) });

  await page.reload();
  await expect(card).toContainText("owner/site");
});

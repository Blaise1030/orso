import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import { api, getLatest, startChange } from "../../fixtures/daemon";
import { expect, test } from "../../fixtures/orso";

function git(cwd: string, args: string[]): string {
  return execFileSync("git", ["-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", ...args], { cwd, encoding: "utf8", stdio: "pipe" }).trim();
}

// #495: a combine whose change was combined another way (outside orso) stops blocking.
test("a combine finished outside orso is no longer listed and Get latest works", async ({ page, orso }) => {
  const { token, projectId, projectDir, bareRemote, tmp } = orso;
  await page.goto(`${orso.origin}/?t=${token}`);
  await startChange(orso, "New page: Home");
  await page.goto(`${orso.origin}/p/${projectId}`);
  await expect(page.getByTestId("active-change")).toHaveText("Home");
  fs.writeFileSync(path.join(projectDir, "index.html"), "<h1>Yours</h1>\n");
  git(projectDir, ["add", "index.html"]);
  git(projectDir, ["commit", "-m", "your page"]);

  const pusher = path.join(tmp, "conflict-pusher");
  git(tmp, ["clone", bareRemote, pusher]);
  fs.writeFileSync(path.join(pusher, "index.html"), "<h1>Latest</h1>\n");
  git(pusher, ["add", "index.html"]);
  git(pusher, ["-c", "user.name=Grace", "-c", "user.email=g@example.com", "commit", "-m", "latest page"]);
  git(pusher, ["push", "origin", "main"]);
  const latest = git(pusher, ["rev-parse", "HEAD"]);

  const opened = await getLatest(orso);
  expect(opened.conflicts.map((c) => c.branch)).toEqual(["content/home"]);
  const list = async () =>
    (await (await api(orso.origin, token, "GET", `/api/changes/conflicts?project=${projectId}`)).json()).sessions;
  expect(await list()).toHaveLength(1);

  // Combined another way: the change's branch now holds the incoming commit.
  git(projectDir, ["merge", "-s", "ours", "-m", "combined by hand", latest]);

  await page.reload();
  await expect(page.getByTestId("active-change")).toHaveText("Home");
  expect(await list()).toEqual([]);
  await expect(page.getByTestId("conflict-view")).toHaveCount(0);
  const update = await getLatest(orso);
  expect(update.conflicts).toEqual([]);
});

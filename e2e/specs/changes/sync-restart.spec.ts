import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import { api, startChange } from "../../fixtures/daemon";
import { expect, openChangePanel, test } from "../../fixtures/orso";

function git(cwd: string, args: string[]): string {
  return execFileSync("git", ["-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", ...args], { cwd, encoding: "utf8", stdio: "pipe" }).trim();
}

/** Every checkout of the project but its own folder. */
function otherCopies(projectDir: string): string[] {
  return git(projectDir, ["worktree", "list", "--porcelain"])
    .split("\n")
    .filter((l) => l.startsWith("worktree "))
    .map((l) => l.slice("worktree ".length))
    .filter((p) => fs.realpathSync(p) !== fs.realpathSync(projectDir));
}

const files = ["index.html", "about.html"];
const LEFT = "2 pages still need a decision.";

test.beforeEach(async ({ page }) => {
  // The assistant leaves every collision in place, so the chat stays open.
  await page.addInitScript(() => localStorage.setItem("orso.chat.provider", "fake-garbage"));
});

// #496: the AI combine chat works in the combine's own worktree, so a restart reopens it there.
test("the combine chat reopens after a restart and ending it keeps the combine", async ({ page, orso }) => {
  const { token, projectId, projectDir, bareRemote, tmp } = orso;
  await page.goto(`${orso.origin}/?t=${token}`);
  await startChange(orso, "New page: Home");
  await page.goto(`${orso.origin}/p/${projectId}`);
  await expect(page.getByTestId("active-change")).toHaveText("Home");
  for (const f of files) fs.writeFileSync(path.join(projectDir, f), `<h1>Your ${f}</h1>\n`);
  git(projectDir, ["add", ...files]);
  git(projectDir, ["commit", "-m", "your pages"]);

  const pusher = path.join(tmp, "conflict-pusher");
  git(tmp, ["clone", bareRemote, pusher]);
  for (const f of files) fs.writeFileSync(path.join(pusher, f), `<h1>Latest ${f}</h1>\n`);
  git(pusher, ["add", ...files]);
  git(pusher, ["-c", "user.name=Grace", "-c", "user.email=g@example.com", "commit", "-m", "latest pages"]);
  git(pusher, ["push", "origin", "main"]);

  await openChangePanel(page);
  await page.getByTestId("get-latest").click();
  const chat = page.getByTestId("chat-panel");
  await expect(chat.getByTestId("sync-status").last()).toHaveText(LEFT, { timeout: 60_000 });
  // One copy of the site: the chat works in the combine's worktree, not one of its own.
  const copies = otherCopies(projectDir);
  expect(copies).toHaveLength(1);
  expect(copies[0]).toContain(`${path.sep}combine${path.sep}`);

  await orso.restart();
  await page.reload();
  await expect(chat.getByTestId("sync-status").last()).toHaveText(LEFT, { timeout: 60_000 });
  await expect(page.getByTestId("sync-end")).toBeVisible();
  expect(otherCopies(projectDir)).toEqual(copies);

  await page.getByTestId("sync-end").click();
  await expect(page.getByTestId("sync-pick")).toBeVisible();
  // The combine is still there, as the writer left it: nothing decided yet.
  const listed = await (await api(orso.origin, token, "GET", `/api/changes/conflicts?project=${projectId}`)).json();
  expect(listed.sessions).toHaveLength(1);
  expect(listed.sessions[0].choices).toEqual({});
  expect(otherCopies(projectDir)).toEqual(copies);
});

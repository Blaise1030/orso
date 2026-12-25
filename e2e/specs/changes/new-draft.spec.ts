import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import { startChange } from "../../fixtures/daemon";
import { expect, openTab, openTasks, test, unfold } from "../../fixtures/orso";

function git(cwd: string, args: string[]): string {
  return execFileSync(
    "git",
    ["-c", "user.name=E2E", "-c", "user.email=e2e@example.com", "-c", "commit.gpgsign=false", ...args],
    { cwd, encoding: "utf8" },
  ).trim();
}

const ORSO_YML = `content:
  - name: notes
    label: Notes
    type: collection
    path: content/notes
    pattern: "*.md"
    kind: markdown
    fields:
      - name: title
        type: string
`;
const ENTRY = "content/notes/hello.md";

// F3.1, F3.2: New draft starts at once from GitHub's main; what was typed on the draft it leaves is saved there first.
test("⌘N saves the draft's edits and starts an empty draft from GitHub's main; the switcher starts another", async ({ page, orso }) => {
  const { origin, token, projectId, projectDir } = orso;
  fs.writeFileSync(path.join(projectDir, "orso.yml"), ORSO_YML);
  fs.mkdirSync(path.join(projectDir, "content/notes"), { recursive: true });
  fs.writeFileSync(path.join(projectDir, ENTRY), "---\ntitle: Hello\n---\n\nHi.\n");
  git(projectDir, ["add", "-A"]);
  git(projectDir, ["commit", "-q", "-m", "Add notes"]);
  git(projectDir, ["push", "-q", "origin", "main"]);
  await startChange(orso, "Draft A");

  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/p/${projectId}`);
  await expect(page.getByTestId("active-change")).toHaveText("Draft A", { timeout: 60_000 });
  await openTab(page, "content");
  await unfold(page.locator('[data-collection-name="notes"]'));
  await page.locator('[data-entry-id="hello"]').click();
  await expect(page.getByTestId("field-title")).toHaveValue("Hello");

  // GitHub's main moves on after the project opened: the draft starts from there, not from local main.
  const teammate = path.join(orso.tmp, "teammate");
  git(orso.tmp, ["clone", "-q", orso.bareRemote, teammate]);
  fs.writeFileSync(path.join(teammate, "from-github.txt"), "only on GitHub\n");
  git(teammate, ["add", "-A"]);
  git(teammate, ["commit", "-q", "-m", "Teammate commit"]);
  git(teammate, ["push", "-q", "origin", "main"]);
  const githubTip = git(teammate, ["rev-parse", "HEAD"]);
  const mainTip = git(projectDir, ["rev-parse", "main"]);

  // Typed, not saved.
  await page.getByTestId("field-title").fill("Hello from draft A");
  await page.keyboard.press("ControlOrMeta+n");

  await expect(page.getByTestId("active-change")).toHaveText("New draft", { timeout: 30_000 });
  await expect(page.getByRole("dialog")).toHaveCount(0);
  expect(git(projectDir, ["branch", "--show-current"])).toBe("content/new-draft");
  expect(git(projectDir, ["show", `content/draft-a:${ENTRY}`])).toContain("Hello from draft A");
  // The new draft is GitHub's main and nothing else: none of A's commits.
  expect(git(projectDir, ["rev-parse", "content/new-draft"])).toBe(githubTip);
  expect(git(projectDir, ["merge-base", "content/new-draft", "origin/main"])).toBe(githubTip);
  expect(git(projectDir, ["log", "--format=%s", "content/new-draft..content/draft-a"])).not.toBe("");
  await expect(page.getByTestId("field-title")).toHaveValue("Hello");
  await expect(page.getByTestId("content-unsaved")).toHaveCount(0);

  // On the Live site, New draft in the switcher starts another one.
  await openTasks(page);
  await page.getByTestId("live-site").click();
  await expect(page.getByTestId("active-change")).toHaveText("main");
  await openTasks(page);
  await page.getByTestId("changes-menu-content").getByTestId("new-change").click();
  await expect(page.getByTestId("active-change")).toHaveText("New draft", { timeout: 30_000 });
  await expect(page.getByRole("dialog")).toHaveCount(0);
  expect(git(projectDir, ["branch", "--show-current"])).toBe("content/new-draft-2");
  expect(git(projectDir, ["rev-parse", "content/new-draft-2"])).toBe(githubTip);
  expect(git(projectDir, ["rev-parse", "main"])).toBe(mainTip);

  // Both drafts are empty and already in main once it catches up; the writer can still get back to them.
  git(projectDir, ["branch", "-f", "main", "origin/main"]);
  await page.reload();
  await openTasks(page);
  for (const branch of ["content/new-draft", "content/new-draft-2", "content/draft-a"]) {
    await expect(page.locator(`[data-testid="change-item"][data-branch="${branch}"]`)).toBeVisible();
  }
  await page.locator('[data-testid="change-item"][data-branch="content/new-draft"]').click();
  await expect.poll(() => git(projectDir, ["branch", "--show-current"])).toBe("content/new-draft");
});

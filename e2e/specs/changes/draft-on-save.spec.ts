import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import type { Page } from "@playwright/test";

import { expect, openChangePanel, test } from "../../fixtures/orso";

// F2.1, F2.3, F2.4, F4.1, F4.5: saving an entry on the Live site of a GitHub project starts a
// draft named after the entry, with no naming prompt.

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
      - name: summary
        type: string
        required: false
      - name: body
        type: rich-text
`;
const ENTRY = "content/notes/introducing-orso.md";

const drafts = (dir: string) => git(dir, ["for-each-ref", "--format=%(refname:short)", "refs/heads/content/"]).split("\n").filter(Boolean);

async function saveTitle(page: Page, title: string) {
  await page.getByTestId("field-title").fill(title);
  await page.getByTestId("content-save").click();
}

test("saving an entry on the Live site starts one draft named after it, without asking", async ({ page, orso }) => {
  const { origin, token, projectId, projectDir } = orso;
  // GitHub's main has the entry; the project is on the Live site.
  fs.writeFileSync(path.join(projectDir, "orso.yml"), ORSO_YML);
  fs.mkdirSync(path.join(projectDir, "content/notes"), { recursive: true });
  fs.writeFileSync(path.join(projectDir, ENTRY), "---\ntitle: Introducing orso\n---\n\nHello.\n");
  git(projectDir, ["add", "-A"]);
  git(projectDir, ["commit", "-q", "-m", "Add notes"]);
  git(projectDir, ["push", "-q", "origin", "main"]);
  // GitHub's main moves on after the project was cloned: a draft starts from it, not from local main.
  const teammate = path.join(orso.tmp, "teammate");
  git(orso.tmp, ["clone", "-q", git(projectDir, ["remote", "get-url", "origin"]), teammate]);
  fs.writeFileSync(path.join(teammate, "from-github.txt"), "only on GitHub\n");
  git(teammate, ["add", "-A"]);
  git(teammate, ["commit", "-q", "-m", "Teammate commit"]);
  git(teammate, ["push", "-q", "origin", "main"]);
  const githubTip = git(teammate, ["rev-parse", "HEAD"]);
  const mainTip = git(projectDir, ["rev-parse", "main"]);

  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/p/${projectId}`);
  await openChangePanel(page);
  await expect(page.getByTestId("active-change")).toHaveText("main");
  await page.getByTestId("workspace-tab-content").click();
  await expect(page.locator('[data-collection-name="notes"]')).toBeVisible({ timeout: 60_000 });
  await page.locator('[data-collection-name="notes"]').click();
  await page.locator('[data-entry-id="introducing-orso"]').click();

  // Save on the Live site: no dialog, a draft named after the entry, main untouched.
  await saveTitle(page, "Introducing orso, the site builder");
  await expect(page.getByTestId("active-change")).toHaveText("Introducing orso", { timeout: 30_000 });
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(page.getByTestId("content-unsaved")).toHaveCount(0);
  expect(git(projectDir, ["branch", "--show-current"])).toBe("content/introducing-orso");
  expect(git(projectDir, ["show", `content/introducing-orso:${ENTRY}`])).toContain("Introducing orso, the site builder");
  expect(git(projectDir, ["rev-parse", "main"])).toBe(mainTip);
  expect(git(projectDir, ["merge-base", "--is-ancestor", githubTip, "content/introducing-orso"]) === "").toBe(true);
  expect(git(teammate, ["ls-remote", "origin", "refs/heads/main"]).split(/\s/)[0]).toBe(githubTip);

  // F2.5: on the draft, a save goes to it.
  await saveTitle(page, "Introducing orso today");
  await expect.poll(() => git(projectDir, ["show", `content/introducing-orso:${ENTRY}`])).toContain("Introducing orso today");
  expect(drafts(projectDir)).toEqual(["content/introducing-orso"]);

  // Back on the Live site, two saves sent together start exactly one draft (F2.4); its branch
  // takes the next free name (F4.5).
  await page.getByTestId("changes-menu").click();
  await page.getByTestId("live-site").click();
  await expect(page.getByTestId("active-change")).toHaveText("main");
  await expect(page.getByTestId("field-title")).toHaveValue("Introducing orso", { timeout: 30_000 });
  await page.getByTestId("field-title").fill("Introducing orso again");
  let refused = 0;
  page.on("response", (r) => {
    if (r.url().includes("/api/content/entry") && r.request().method() === "PUT" && r.status() === 409) refused++;
  });
  // Two different edits, each sent before the first draft exists.
  await page.getByTestId("content-save").evaluate((button) => {
    const form = button.closest("form")!;
    form.requestSubmit();
    const summary = document.querySelector<HTMLInputElement>('[data-testid="field-summary"]')!;
    summary.value = "A second edit";
    summary.dispatchEvent(new Event("input", { bubbles: true }));
    form.requestSubmit();
  });
  await expect(page.getByTestId("active-change")).toHaveText("Introducing orso", { timeout: 30_000 });
  await expect(page.getByTestId("content-unsaved")).toHaveCount(0);
  expect(refused).toBe(2);
  expect(drafts(projectDir).sort()).toEqual(["content/introducing-orso", "content/introducing-orso-2"]);
  expect(git(projectDir, ["branch", "--show-current"])).toBe("content/introducing-orso-2");
  const saved = git(projectDir, ["show", `content/introducing-orso-2:${ENTRY}`]);
  expect(saved).toContain("Introducing orso again");
  expect(saved).toContain("A second edit");
  await expect(page.getByRole("dialog")).toHaveCount(0);
  expect(git(projectDir, ["rev-parse", "main"])).toBe(mainTip);
});

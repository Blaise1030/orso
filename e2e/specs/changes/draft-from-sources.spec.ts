import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import type { Page } from "@playwright/test";

import { api } from "../../fixtures/daemon";
import { expect, openTab, openTasks, test } from "../../fixtures/orso";

/** A real 8x8 RGB PNG (decodable, so the daemon's byte inspection accepts it). */
const TINY_PNG = Buffer.from(
  "iVBORw0KGgoAAAANSUhEUgAAAAgAAAAICAIAAABLbSncAAAAEUlEQVR4nGO4Y6OBFTEMLQkAb5lQAdZVdE8AAAAASUVORK5CYII=",
  "base64",
);
const PROMPT = "Make the homepage hero shorter and punchier please";

function git(cwd: string, ...args: string[]): string {
  return execFileSync(
    "git",
    ["-c", "user.name=E2E", "-c", "user.email=e2e@example.com", "-c", "commit.gpgsign=false", ...args],
    { cwd, encoding: "utf8" },
  ).trim();
}

async function backToLiveSite(page: Page, dir: string) {
  await openTasks(page);
  await page.getByTestId("live-site").click();
  await expect.poll(() => git(dir, "branch", "--show-current")).toBe("main");
  await expect(page.getByTestId("active-change")).toHaveText("main");
}

/** The switcher shows draft `name`, on `branch`, and nothing asked for a name. */
async function expectOnDraft(page: Page, dir: string, name: string, branch: string) {
  await expect(page.getByTestId("active-change")).toHaveText(name, { timeout: 30_000 });
  expect(git(dir, "branch", "--show-current")).toBe(branch);
  await expect(page.getByRole("dialog")).toHaveCount(0);
}

test("settings, design, a chat message and an upload on the Live site each start a draft named after them", async ({
  page,
  orso,
}) => {
  const { origin, token, projectId, projectDir } = orso;
  // A media library on GitHub's main, which every draft is cut from.
  fs.writeFileSync(path.join(projectDir, "orso.yml"), "media:\n  input: public/uploads\n  output: /uploads\n");
  git(projectDir, "commit", "-qam", "Add a media library");
  git(projectDir, "push", "-q", "origin", "main");
  const main = git(projectDir, "rev-parse", "main");

  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/p/${projectId}/settings`);

  // Settings (F2.2, F4.2).
  await page.getByTestId("setting-install").locator("input").fill("npm install --no-audit");
  await page.getByTestId("settings-save").click();
  await expectOnDraft(page, projectDir, "Site settings", "content/site-settings");
  await expect(page.getByTestId("settings-save")).toBeDisabled();
  expect(git(projectDir, "show", "content/site-settings:orso.yml")).toContain("npm install --no-audit");

  // Design.
  await backToLiveSite(page, projectDir);
  await openTab(page, "design");
  await page.getByTestId("design-create").click();
  await page.getByTestId("design-save").click();
  await expectOnDraft(page, projectDir, "Design", "content/design");
  await expect(page.getByTestId("design-save")).toBeDisabled();
  expect(git(projectDir, "ls-tree", "--name-only", "content/design")).toContain("DESIGN.md");

  // A chat message: the draft first, then the message, once.
  await backToLiveSite(page, projectDir);
  await page.getByTestId("chat-agent").click();
  await page.locator("[data-testid='chat-model-item'][data-provider='cursor']").first().click();
  await page.getByTestId("chat-input").fill(PROMPT);
  await page.getByTestId("chat-send").click();
  await expectOnDraft(page, projectDir, "Make the homepage hero shorter and…", "content/make-the-homepage-hero-shorter-and");
  await expect(page.getByTestId("chat-panel").getByText("Saved 1 file")).toBeVisible({ timeout: 60_000 });
  const { chats } = (await (await api(origin, token, "GET", `/api/chat/${projectId}`)).json()) as { chats: { id: string }[] };
  expect(chats).toHaveLength(1);
  const history = (await (await api(origin, token, "GET", `/api/chat/${projectId}/${chats[0]!.id}`)).json()) as {
    chunks: { type: string; text?: string }[];
  };
  expect(history.chunks.filter((c) => c.type === "user_text" && c.text?.includes(PROMPT))).toHaveLength(1);

  // An upload in the media library.
  await backToLiveSite(page, projectDir);
  await openTab(page, "content");
  await page.getByTestId("content-media").click();
  const library = page.getByTestId("media-library");
  await expect(library.getByTestId("media-upload")).toBeEnabled();
  await library
    .getByTestId("media-upload-input")
    .setInputFiles({ name: "hero.png", mimeType: "image/png", buffer: TINY_PNG });
  await expect(library.locator('[data-testid="media-file"][data-media-name="hero.png"]')).toBeVisible({ timeout: 30_000 });
  await expectOnDraft(page, projectDir, "Media", "content/media");
  expect(git(projectDir, "ls-tree", "-r", "--name-only", "content/media")).toContain("public/uploads/hero.png");

  // The Live site is as it was, and each source started one draft.
  expect(git(projectDir, "rev-parse", "main")).toBe(main);
  expect(git(projectDir, "for-each-ref", "--format=%(refname:short)", "refs/heads/content/").split("\n")).toHaveLength(4);
});

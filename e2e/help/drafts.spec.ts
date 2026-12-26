/** Drafts: the button at the bottom, its menus, sharing, syncing, conflicts and publishing. */
import fs from "node:fs";
import path from "node:path";

import type { Page } from "@playwright/test";

import { pushPullHead, startChange, type orsoEnv } from "../fixtures/daemon";
import { clickInTaskMenu, notifications, openTaskMenu, openTasks, sharePreview, showTask, syncWithLive } from "../fixtures/orso";
import { clear, git, parts, previewShows, shot, test, write } from "./stage";

/** Save an edit of the home page on the open draft. */
function edit(env: orsoEnv, headline: string, message = "Shorten the headline") {
  const file = path.join(env.projectDir, "content/home.json");
  const home = JSON.parse(fs.readFileSync(file, "utf8")) as Record<string, string>;
  fs.writeFileSync(file, `${JSON.stringify({ ...home, headline }, null, 2)}\n`);
  git(env.projectDir, "commit", "-qam", message);
}

/** The draft's menu, with the assistant out of its way. */
async function openMenu(page: Page) {
  await clear(page, "assistant");
  await openTaskMenu(page);
}

/** A teammate publishes `files` on the live site. */
function teammatePublishes(env: orsoEnv, files: Record<string, string>) {
  const dir = fs.mkdtempSync(path.join(env.tmp, "teammate-"));
  git(env.tmp, "clone", "-q", env.bareRemote, dir);
  write(dir, files);
  git(dir, "add", "-A");
  git(dir, "-c", "user.name=Sam", "commit", "-qm", "Update the site");
  git(dir, "push", "-q", "origin", "main");
}

const home = (headline: string) => `{
  "headline": "${headline}",
  "intro": "Small groups, patient guides and a hot lunch halfway. Pick a walk, bring your boots, and we will do the rest.",
  "button": "See this month's walks"
}
`;

test("starting, switching and renaming", async ({ stage }) => {
  const { page, env, open } = stage;
  const { part, done } = parts(page);
  const sha = pushPullHead(env, 21, "content/walks/amber-valley.md", "\nNew start point.\n");
  env.github.addReviewPr({ number: 21, title: "New start for Amber Valley", author: "sam", headSha: sha, head: "content/amber-valley", labels: ["orso"] });
  await open();
  await previewShows(page);
  await part("new draft", async () => {
    await openTasks(page);
    await page.getByTestId("changes-menu-content").waitFor();
    await shot(page, "edit-your-first-page/new-draft", { of: page.getByTestId("changes-menu-content"), pad: 30 });
    await page.keyboard.press("Escape");
  });
  await startChange(env, "Winter opening hours");
  await startChange(env, "Shorter headline");
  await open();
  await previewShows(page);
  await part("dock", async () => {
    await showTask(page);
    await shot(page, "tour-of-the-workspace/draft-button", { mark: page.getByTestId("task-picker-group") });
  });
  await part("list", async () => {
    await openTasks(page);
    await page.getByTestId("changes-menu-content").getByText("Amber Valley").waitFor();
    await shot(page, "edit-your-first-page/pick-up-a-draft", { of: page.getByTestId("changes-menu-content"), pad: 40 });
    await page.getByTestId("change-rename").first().click();
    await page.getByTestId("rename-draft-input").waitFor();
    await shot(page, "edit-your-first-page/rename-a-draft", { of: page.getByRole("dialog"), pad: 40 });
  });
  done();
});

test("changes, sharing and publishing", async ({ stage }) => {
  const { page, env, open } = stage;
  const { part, done } = parts(page);
  await startChange(env, "Shorter headline");
  await open();
  await previewShows(page);
  await part("nothing to publish", async () => {
    await openMenu(page);
    await page.waitForTimeout(800);
    await shot(page, "publish-your-changes/publish-not-available", { of: [page.getByRole("menu"), page.getByTestId("task-picker-group")], pad: 40 });
    await page.keyboard.press("Escape");
  });
  edit(env, "Walk further, together");
  await open();
  await previewShows(page, "Walk further");
  await part("preview", () => shot(page, "edit-your-first-page/check-the-preview"));
  await part("share", async () => {
    await openMenu(page);
    await shot(page, "share-a-preview/share-preview", { of: [page.getByRole("menu"), page.getByTestId("task-picker-group")], pad: 60, mark: page.getByTestId("share-preview") });
    await page.keyboard.press("Escape");
  });
  await part("changes page", async () => {
    await open("changes");
    await page.getByTestId("changes-file").first().waitFor();
    await clear(page);
    await page.waitForTimeout(800);
    await shot(page, "history-and-restoring/changes", { height: 340 });
  });
  await open();
  await previewShows(page);
  await part("shared", async () => {
    await sharePreview(page);
    await page.locator('[data-testid="task-status"]:not([data-state="unshared"])').waitFor();
  });
  env.github.setPrStatus({ deployment: { environment_url: `${env.github.baseUrl}/sites/` } });
  edit(env, "Walk further together", "Drop the comma");
  await open();
  await previewShows(page);
  await part("update", async () => {
    await openMenu(page);
    await page.getByTestId("ready-for-review").waitFor();
    await page.waitForTimeout(1200);
    await shot(page, "share-a-preview/update-preview", { of: [page.getByRole("menu"), page.getByTestId("task-picker-group")], pad: 40, mark: page.getByTestId("share-preview") });
    await shot(page, "share-a-preview/send-for-review", { of: [page.getByRole("menu"), page.getByTestId("task-picker-group")], pad: 40, mark: page.getByTestId("ready-for-review") });
    await shot(page, "publish-to-cloudflare/deployed-preview", { of: [page.getByRole("menu"), page.getByTestId("task-picker-group")], pad: 40, mark: page.getByText("Open deployed preview").first() });
    await page.keyboard.press("Escape");
  });
  await part("sent back", async () => {
    const tip = () => git(env.bareRemote, "rev-parse", "refs/heads/content/shorter-headline");
    env.github.setPrStatus({ draft: false, reviews: [{ user: { login: "maya" }, state: "CHANGES_REQUESTED", body: "Lovely. Can we keep the comma?", commit_id: tip() }] });
    await open();
    await previewShows(page);
    await openMenu(page);
    await page.waitForTimeout(1500);
    await shot(page, "review-a-change/sent-back", { of: [page.getByRole("menu"), page.getByTestId("task-picker-group")], pad: 40 });
    await page.keyboard.press("Escape");
    env.github.setPrStatus({ reviews: [{ user: { login: "maya" }, state: "APPROVED", body: "Looks great.", commit_id: tip() }] });
    await open();
    await previewShows(page);
    await openMenu(page);
    await page.waitForTimeout(1500);
    await shot(page, "publish-your-changes/publish", { of: [page.getByRole("menu"), page.getByTestId("task-picker-group")], pad: 40, mark: page.getByTestId("publish-change") });
  });
  done();
});

test("an unprotected live site", async ({ stage: { page, env, open } }) => {
  env.github.setMainProtected(false);
  await startChange(env, "Shorter headline");
  edit(env, "Walk further, together");
  await open();
  await previewShows(page);
  await sharePreview(page);
  await page.locator('[data-testid="task-status"]:not([data-state="unshared"])').waitFor();
  await openMenu(page);
  await shot(page, "protect-your-main-branch/orsos-hint", { of: page.getByTestId("protection-hint"), pad: 30 });
});

test("a draft that changes a workflow", async ({ stage: { page, env, open } }) => {
  await startChange(env, "Deploy on push");
  write(env.projectDir, { ".github/workflows/deploy.yml": "on: push\n" });
  git(env.projectDir, "add", "-A");
  git(env.projectDir, "commit", "-qm", "Deploy on push");
  await open();
  await previewShows(page);
  await sharePreview(page);
  await shot(page, "share-a-preview/workflow-warning", { of: page.getByRole("dialog") });
});

test("syncing", async ({ stage: { page, env, open } }) => {
  const { part, done } = parts(page);
  await startChange(env, "Shorter headline");
  edit(env, "Walk further, together");
  teammatePublishes(env, { "content/legal/terms.md": '---\ntitle: Terms\nupdated: "2026-12-01"\n---\n\nTerms.\n' });
  await open();
  await part("updated on open", async () => {
    await page.getByText("Updated with the latest site changes", { exact: true }).waitFor();
    await previewShows(page);
    await clear(page);
    await shot(page, "get-latest-and-resolve-conflicts/updated-on-open", { of: notifications(page).locator("li").first(), pad: 40 });
  });
  teammatePublishes(env, { "content/legal/cookies.md": '---\ntitle: Cookies\nupdated: "2026-12-02"\n---\n\nCookies.\n' });
  await part("sync", async () => {
    await openMenu(page);
    await shot(page, "get-latest-and-resolve-conflicts/sync-with-live-site", { of: [page.getByRole("menu"), page.getByTestId("task-picker-group")], pad: 40, mark: page.getByTestId("get-latest") });
    await page.keyboard.press("Escape");
  });
  done();
});

test("both changed the same thing", async ({ stage: { page, env, open } }) => {
  const { part, done } = parts(page);
  await page.addInitScript(() => localStorage.setItem("orso.chat.panelLayout", "sidebar"));
  await startChange(env, "Shorter headline");
  edit(env, "Walk further, together");
  teammatePublishes(env, { "content/home.json": home("Winter walks start this week") });
  fs.mkdirSync(path.join(env.projectDir, "node_modules"), { recursive: true });
  await open();
  await previewShows(page);
  await part("combine", async () => {
    await syncWithLive(page);
    const chat = page.getByTestId("chat-panel");
    await chat.getByTestId("sync-status").last().waitFor();
    await page.waitForTimeout(2500);
    await shot(page, "get-latest-and-resolve-conflicts/assistant-combines");
    await page.getByTestId("sync-end").click();
    await page.getByTestId("sync-pick").waitFor();
    await shot(page, "get-latest-and-resolve-conflicts/pick-myself-button", { of: chat, pad: 10, mark: page.getByTestId("sync-pick") });
    await page.getByTestId("sync-pick").click();
    await page.getByTestId("conflict-view").waitFor();
    await page.waitForTimeout(2000);
    await shot(page, "get-latest-and-resolve-conflicts/pick-the-changes", { of: [page.getByText("Resolve changes").first(), page.getByRole("button", { name: "Save and continue" }), page.getByText(/^\d of \d decided/).first(), page.getByText("Show code").first()], pad: 20 });
  });
  done();
});

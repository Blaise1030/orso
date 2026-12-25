import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import type { Page } from "@playwright/test";

import { startChange } from "../../fixtures/daemon";
import { expect, notifications, openEntryTab, openTab, test, unfold } from "../../fixtures/orso";

/** A real 8x8 RGB PNG (decodable, so the daemon's byte inspection accepts it). */
const TINY_PNG = Buffer.from(
  "iVBORw0KGgoAAAANSUhEUgAAAAgAAAAICAIAAABLbSncAAAAEUlEQVR4nGO4Y6OBFTEMLQkAb5lQAdZVdE8AAAAASUVORK5CYII=",
  "base64",
);
/** A 1x1 BMP: the browser shows it, so the editor keeps a preview, but the daemon refuses its bytes. */
const BMP = Buffer.from("Qk06AAAAAAAAADYAAAAoAAAAAQAAAAEAAAABABgAAAAAAAQAAAATCwAAEwsAAAAAAAAAAAAAIEDAAA==", "base64");

const ORSO_YML = `content:
  - name: notes
    label: Notes
    type: collection
    path: content/notes
    pattern: "*.md"
    kind: markdown
    fields:
      - { name: title, type: string }
      - { name: cover, type: image, required: false }
      - { name: body, type: rich-text }
  - name: teams
    label: Teams
    type: collection
    path: content/teams
    kind: json
    list: true
    fields:
      - { name: title, type: string }
      - { name: photo, type: image }
`;

function git(cwd: string, args: string[]): string {
  return execFileSync(
    "git",
    ["-c", "user.name=E2E", "-c", "user.email=e2e@example.com", "-c", "commit.gpgsign=false", ...args],
    { cwd, encoding: "utf8" },
  ).trim();
}

/** Start a new note with `slug` as its address. The panel stays on the tab last used, so go to the form. */
async function newNote(page: Page, slug: string) {
  await unfold(page.locator('[data-collection-name="notes"]'));
  await page.getByTestId("content-new-entry").click();
  await openEntryTab(page, "Form");
  await expect(page.getByTestId("field-title")).toHaveValue("Untitled");
  await page.getByTestId("content-slug").fill(slug);
}

async function describeAndInsert(page: Page, alt: string) {
  await expect(page.getByTestId("image-preview")).toBeVisible();
  await page.getByTestId("image-alt").fill(alt);
  await page.getByTestId("image-insert").click();
  await expect(page.getByTestId("image-dialog")).toHaveCount(0);
}

async function addFieldImage(page: Page, field: string, name: string, buffer = TINY_PNG) {
  await page.getByTestId(`field-${field}-uploader`).locator('input[type="file"]').setInputFiles({ name, mimeType: "image/png", buffer });
  await describeAndInsert(page, "A picture");
}

async function addBodyImage(page: Page, name: string, alt: string) {
  await openEntryTab(page, "Content");
  await page.getByTestId("body-rich").locator(".ProseMirror").click();
  await page.keyboard.type("/");
  await page.getByTestId("slash-menu").getByRole("option", { name: "Image" }).click();
  await page.getByTestId("image-file").setInputFiles({ name, mimeType: "image/png", buffer: TINY_PNG });
  await describeAndInsert(page, alt);
}

async function saveAndExpect(page: Page, status: number) {
  const response = page.waitForResponse(
    (r) => new URL(r.url()).pathname === "/api/content/entry" && r.request().method() === "POST",
  );
  await page.getByTestId("content-save").click();
  expect((await response).status()).toBe(status);
}

// #638: an image added to an entry that was never saved is uploaded with it, by Save and by New draft.
test("a new entry's images are uploaded when it is saved, and kept in the editor when they are refused", async ({ page, orso }) => {
  const { origin, token, projectId, projectDir } = orso;
  fs.writeFileSync(path.join(projectDir, "orso.yml"), ORSO_YML);
  git(projectDir, ["add", "-A"]);
  git(projectDir, ["commit", "-q", "-m", "Add notes"]);
  git(projectDir, ["push", "-q", "origin", "main"]);
  const { branch } = await startChange(orso, "Draft A");
  const saved = (file: string) => git(projectDir, ["show", `${branch}:${file}`]);
  const expectImage = (file: string) =>
    expect(execFileSync("git", ["show", `${branch}:${file}`], { cwd: projectDir }).equals(TINY_PNG)).toBe(true);

  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/p/${projectId}`);
  await expect(page.getByTestId("active-change")).toHaveText("Draft A", { timeout: 60_000 });
  await openTab(page, "content");

  // The daemon refuses the bytes: the entry stays open with its image, and nothing is written.
  await newNote(page, "cats");
  await addFieldImage(page, "cover", "cover.png", BMP);
  const before = git(projectDir, ["rev-parse", branch]);
  await saveAndExpect(page, 400);
  await expect(notifications(page)).toContainText("Couldn't create the page");
  await expect(page.getByTestId("content-slug")).toHaveValue("cats");
  await expect(page.getByTestId("field-cover-uploader").locator("img")).toHaveAttribute("src", /^blob:/);
  expect(git(projectDir, ["rev-parse", branch])).toBe(before);
  expect(git(projectDir, ["status", "--porcelain"])).toBe("");

  // The same entry, with a picture the daemon takes in the field and one in the body: both are saved with it.
  await addFieldImage(page, "cover", "cover.png");
  await addBodyImage(page, "cat.png", "A cat");
  await saveAndExpect(page, 200);
  await expect(page.getByTestId("content-unsaved")).toHaveCount(0);
  const cats = saved("content/notes/cats.md");
  expect(cats).toContain(`cover: "../../src/assets/notes/cats/cover.png"`);
  expect(cats).toContain("![A cat](../../src/assets/notes/cats/cat.png)");
  expect(cats).not.toContain("blob:");
  expectImage("src/assets/notes/cats/cover.png");
  expectImage("src/assets/notes/cats/cat.png");

  // An image in an item of a new list file.
  await unfold(page.locator('[data-collection-name="teams"]'));
  await page.getByTestId("content-new-entry").click();
  await addFieldImage(page, "photo", "ann.png");
  await saveAndExpect(page, 200);
  expect(JSON.parse(saved("content/teams/untitled.json"))).toEqual([{ title: "Untitled", photo: "../../src/assets/teams/untitled/ann.png" }]);
  expectImage("src/assets/teams/untitled/ann.png");

  // New draft saves the open new entry, images included, on the draft it leaves.
  await newNote(page, "dogs");
  await addFieldImage(page, "cover", "cover.png");
  await addBodyImage(page, "dog.png", "A dog");
  await page.keyboard.press("ControlOrMeta+n");
  await expect(page.getByTestId("active-change")).toHaveText("New draft", { timeout: 30_000 });
  const dogs = saved("content/notes/dogs.md");
  expect(dogs).toContain(`cover: "../../src/assets/notes/dogs/cover.png"`);
  expect(dogs).toContain("![A dog](../../src/assets/notes/dogs/dog.png)");
  expectImage("src/assets/notes/dogs/cover.png");
  expectImage("src/assets/notes/dogs/dog.png");
});

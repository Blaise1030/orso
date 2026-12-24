import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import type { Locator, Page } from "@playwright/test";

import { startChange } from "../../fixtures/daemon";
import { expect, notifications, openEntryTab, openTab, test, unfold } from "../../fixtures/orso";

/** A real 8x8 RGB PNG (decodable, so the daemon's byte inspection accepts it). */
const TINY_PNG = Buffer.from(
  "iVBORw0KGgoAAAANSUhEUgAAAAgAAAAICAIAAABLbSncAAAAEUlEQVR4nGO4Y6OBFTEMLQkAb5lQAdZVdE8AAAAASUVORK5CYII=",
  "base64",
);
const SAMPLE = "hello-orso";
const SAMPLE_PATH = `src/content/posts/${SAMPLE}.md`;
const COVER_ALT = "Cover for the launch";
const BODY_ALT = "Team at the spring launch";

function git(cwd: string, args: string[]): string {
  return execFileSync("git", args, { cwd, encoding: "utf8" }).trim();
}

/**
 * The starter's posts collection plus an `image` field, and `media` when given. Committed on
 * main, as a developer would set it up before an author edits.
 */
function seedSettings(dir: string, media: string | null) {
  const yml = [
    "# yaml-language-server: $schema=./schemas/orso.schema.json",
    ...(media ? [media] : []),
    "content:",
    "  - name: posts",
    "    label: Posts",
    "    path: src/content/posts",
    '    pattern: "*.md"',
    "    kind: markdown",
    "    preview: /posts/{slug}/",
    "    fields:",
    "      - { name: title, type: string, required: true }",
    "      - { name: date, type: date, required: true }",
    "      - { name: image, label: Image, type: image }",
    "      - { name: body, type: rich-text }",
    "",
  ].join("\n");
  fs.writeFileSync(path.join(dir, "orso.yml"), yml);
  git(dir, ["-c", "user.name=E2E", "-c", "user.email=e2e@example.com", "-c", "commit.gpgsign=false", "commit", "-qam", "Configure media"]);
}

const collectionRow = (page: Page, name: string) => page.locator(`[data-collection-name="${name}"]`);
const entryRow = (page: Page, id: string) => page.locator(`[data-entry-id="${id}"]`);
const frame = (page: Page) => page.frameLocator('[data-testid="preview-frame"]');

/** The image has loaded real pixels, not a broken link that merely has alt text. */
async function expectLoaded(image: Locator) {
  await expect(image).toBeVisible();
  await expect.poll(() => image.evaluate((img: HTMLImageElement) => img.complete && img.naturalWidth)).toBe(8);
}

async function saveAndExpect(page: Page, status: number) {
  const response = page.waitForResponse(
    (r) => r.url().includes("/api/content/entry") && r.request().method() === "PUT",
  );
  await page.getByTestId("content-save").click();
  expect((await response).status()).toBe(status);
}

/**
 * Start a change, then open the sample post and Save a title edit there, so the uploads below
 * save onto a change branch (a local-only project would save on main, where Media can't
 * upload). Returns the branch.
 */
async function openSampleOnChange(page: Page, origin: string, token: string, projectId: string, projectDir: string) {
  await startChange({ origin, token, projectId }, "Add pictures");
  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/p/${projectId}`);
  await expect(page.getByTestId("preview-panel")).toBeVisible({ timeout: 60_000 });
  await expect(page.getByTestId("active-change")).toHaveText("Add pictures");
  await openTab(page, "content");
  await expect(collectionRow(page, "posts")).toBeVisible({ timeout: 60_000 });
  await unfold(collectionRow(page, "posts"));
  await entryRow(page, SAMPLE).click();
  await expect(page.getByTestId("field-title")).toBeVisible();
  await page.getByTestId("field-title").fill("Hello with pictures");
  // Where the post needs its image first, the title edit stays a draft and is saved with the images below.
  await page.getByTestId("content-save").click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  return git(projectDir, ["branch", "--show-current"]);
}

/** Upload a cover into the image field and a body image through the slash menu, then Save. */
async function addImagesAndSave(page: Page) {
  await page.getByTestId("field-image-uploader").locator('input[type="file"]').setInputFiles({
    name: "Cover Photo.png",
    mimeType: "image/png",
    buffer: TINY_PNG,
  });
  await page.getByTestId("image-alt").fill(COVER_ALT);
  await page.getByTestId("image-insert").click();

  await openEntryTab(page, "Content");
  await page.getByTestId("body-rich").locator(".ProseMirror").click();
  await page.keyboard.press("ControlOrMeta+End");
  await page.keyboard.press("Enter");
  await page.keyboard.type("/");
  await page.getByTestId("slash-menu").getByRole("option", { name: "Image" }).click();
  await page.getByTestId("image-file").setInputFiles({ name: "team.png", mimeType: "image/png", buffer: TINY_PNG });
  await expect(page.getByTestId("image-preview")).toBeVisible();
  await page.getByTestId("image-alt").fill(BODY_ALT);
  await page.getByTestId("image-insert").click();
  await saveAndExpect(page, 200);
  await expect(page.getByTestId("content-unsaved")).toHaveCount(0);
  await expect(notifications(page)).not.toContainText("Couldn't save the page");
}

test("uploads go to the configured media folder and the entry stores its public URL", async ({
  page,
  orso,
  templateProject,
}) => {
  const { id: projectId, dir: projectDir } = templateProject;
  // A file already in the library keeps its name; a new upload with the same name gets `-2`.
  fs.mkdirSync(path.join(projectDir, "public/uploads"), { recursive: true });
  fs.writeFileSync(path.join(projectDir, "public/uploads/team.png"), TINY_PNG);
  git(projectDir, ["add", "public/uploads/team.png"]);
  seedSettings(projectDir, "media:\n  input: /public/uploads/\n  output: /uploads/");

  const branch = await openSampleOnChange(page, orso.origin, orso.token, projectId, projectDir);
  await addImagesAndSave(page);

  // On the change branch: the files sit in the media folder under their own names, and the
  // entry stores public URLs.
  expect(git(projectDir, ["status", "--porcelain"])).toBe("");
  for (const name of ["Cover Photo.png", "team-2.png"]) {
    const committed = execFileSync("git", ["show", `${branch}:public/uploads/${name}`], { cwd: projectDir });
    expect(committed.equals(TINY_PNG)).toBe(true);
  }
  expect(fs.existsSync(path.join(projectDir, "src/assets/posts"))).toBe(false);
  const source = git(projectDir, ["show", `${branch}:${SAMPLE_PATH}`]);
  expect(source).toMatch(/^image: "?\/uploads\/Cover%20Photo\.png"?$/m);
  expect(source).toContain(`![${BODY_ALT}](/uploads/team-2.png)`);

  // The editor shows both saved images from their public URLs.
  await openEntryTab(page, "Form");
  await expectLoaded(page.getByTestId("field-image-uploader").locator("img"));
  await openEntryTab(page, "Content");
  await expectLoaded(page.getByTestId("body-rich").getByAltText(BODY_ALT));

  // The site serves the media folder, so Preview shows the body image.
  await openTab(page, "preview");
  const address = page.getByTestId("preview-address");
  await expect(async () => {
    await address.fill(`/posts/${SAMPLE}/`);
    await address.press("Enter");
    await expect(address).toHaveValue(`/posts/${SAMPLE}/`, { timeout: 10_000 });
  }).toPass({ timeout: 180_000 });
  await expect(frame(page).getByRole("heading", { level: 1 })).toHaveText("Hello with pictures", {
    timeout: 180_000,
  });
  await expectLoaded(frame(page).getByAltText(BODY_ALT));
});

test("without media, uploads keep going to the entry's asset folder with relative links", async ({
  page,
  orso,
  templateProject,
}) => {
  const { id: projectId, dir: projectDir } = templateProject;
  seedSettings(projectDir, null);

  const branch = await openSampleOnChange(page, orso.origin, orso.token, projectId, projectDir);
  await addImagesAndSave(page);

  expect(git(projectDir, ["status", "--porcelain"])).toBe("");
  const assets = git(projectDir, ["ls-tree", "--name-only", `${branch}:src/assets/posts/${SAMPLE}`]).split("\n");
  expect(assets.sort()).toEqual(["cover-photo.png", "team.png"]);
  expect(fs.existsSync(path.join(projectDir, "public/uploads"))).toBe(false);
  const source = git(projectDir, ["show", `${branch}:${SAMPLE_PATH}`]);
  expect(source).toMatch(new RegExp(`^image: "?\\.\\./\\.\\./assets/posts/${SAMPLE}/cover-photo\\.png"?$`, "m"));
  expect(source).toContain(`![${BODY_ALT}](../../assets/posts/${SAMPLE}/team.png)`);
  await openEntryTab(page, "Form");
  await expectLoaded(page.getByTestId("field-image-uploader").locator("img"));
  await openEntryTab(page, "Content");
  await expectLoaded(page.getByTestId("body-rich").getByAltText(BODY_ALT));
});

test("browse: the media library lists, deletes and reuses files", async ({ page, orso, templateProject }) => {
  const { id: projectId, dir: projectDir } = templateProject;
  fs.mkdirSync(path.join(projectDir, "public/uploads"), { recursive: true });
  for (const name of ["a.png", "b.png"]) {
    fs.writeFileSync(path.join(projectDir, "public/uploads", name), TINY_PNG);
    git(projectDir, ["add", `public/uploads/${name}`]);
  }
  seedSettings(projectDir, "media:\n  input: public/uploads\n  output: /uploads");

  const branch = await openSampleOnChange(page, orso.origin, orso.token, projectId, projectDir);
  // Only the change is needed here; the title draft goes.
  await page.getByTestId("content-discard").click();
  await expect(page.getByTestId("content-unsaved")).toHaveCount(0);

  // Media in the sidebar lists both files with thumbnails from the project's files.
  await page.getByTestId("content-media").click();
  const library = page.getByTestId("media-library");
  const tile = (name: string) => library.locator(`[data-testid="media-file"][data-media-name="${name}"]`);
  await expect(tile("a.png")).toBeVisible();
  await expect(tile("b.png")).toBeVisible();
  await expectLoaded(tile("b.png").locator("img"));

  // Upload adds a file to the library on the change, under its own name.
  await library.getByTestId("media-upload-input").setInputFiles({ name: "c.png", mimeType: "image/png", buffer: TINY_PNG });
  await expectLoaded(tile("c.png").locator("img"));
  expect(execFileSync("git", ["show", `${branch}:public/uploads/c.png`], { cwd: projectDir }).equals(TINY_PNG)).toBe(true);

  // Delete asks first, then removes the file on the change.
  await tile("a.png").getByTestId("media-delete").click();
  await expect(page.getByTestId("media-delete-confirm")).toBeVisible();
  expect(fs.existsSync(path.join(projectDir, "public/uploads/a.png"))).toBe(true);
  await page.getByTestId("media-delete-confirm").click();
  await expect(tile("a.png")).toHaveCount(0);
  await expect(tile("b.png")).toBeVisible();
  expect(git(projectDir, ["ls-tree", "--name-only", `${branch}:public/uploads`]).split("\n")).toEqual(["b.png", "c.png"]);
  expect(git(projectDir, ["status", "--porcelain"])).toBe("");

  // An entry's image field reuses an existing file instead of uploading one.
  await unfold(collectionRow(page, "posts"));
  await entryRow(page, SAMPLE).click();
  await page.getByTestId("field-image-choose").click();
  const picker = page.getByTestId("image-dialog").getByTestId("media-library");
  await picker.locator('[data-testid="media-file"][data-media-name="b.png"]').click();
  await page.getByTestId("image-alt").fill(COVER_ALT);
  await page.getByTestId("image-insert").click();
  await saveAndExpect(page, 200);
  await expect(page.getByTestId("content-unsaved")).toHaveCount(0);
  const source = git(projectDir, ["show", `${branch}:${SAMPLE_PATH}`]);
  expect(source).toMatch(/^image: "?\/uploads\/b\.png"?$/m);
  // Reusing uploads nothing: the library is as it was.
  expect(git(projectDir, ["ls-tree", "--name-only", `${branch}:public/uploads`]).split("\n")).toEqual(["b.png", "c.png"]);
  await expectLoaded(page.getByTestId("field-image-uploader").locator("img"));
});

/** Minimal PDF the daemon's byte check accepts. */
const TINY_PDF = Buffer.from(
  "%PDF-1.1\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF\n",
  "utf8",
);

/**
 * Two named libraries: images (PNG) and docs (PDF, original names). A `brochure` file field
 * uses docs; a `link` field with `media: false` is a plain path.
 */
function seedLibraries(dir: string) {
  const yml = [
    "# yaml-language-server: $schema=./schemas/orso.schema.json",
    "media:",
    "  - name: images",
    "    label: Images",
    "    input: public/images",
    "    output: /images",
    "    categories: [image]",
    "    rename: safe",
    "  - name: docs",
    "    label: Documents",
    "    input: public/docs",
    "    output: /docs",
    "    categories: [document]",
    "    rename: false",
    "content:",
    "  - name: posts",
    "    label: Posts",
    "    path: src/content/posts",
    '    pattern: "*.md"',
    "    kind: markdown",
    "    preview: /posts/{slug}/",
    "    fields:",
    "      - { name: title, type: string, required: true }",
    "      - { name: date, type: date, required: true }",
    "      - name: brochure",
    "        label: Brochure",
    "        type: file",
    "        options: { media: docs }",
    "      - name: link",
    "        label: Link",
    "        type: file",
    "        options: { media: false }",
    "      - { name: body, type: rich-text }",
    "",
  ].join("\n");
  fs.writeFileSync(path.join(dir, "orso.yml"), yml);
  git(dir, ["-c", "user.name=E2E", "-c", "user.email=e2e@example.com", "-c", "commit.gpgsign=false", "commit", "-qam", "Configure media libraries"]);
}

test("libraries: a file field uses its library's folder, types and names", async ({
  page,
  orso,
  templateProject,
}) => {
  const { id: projectId, dir: projectDir } = templateProject;
  for (const folder of ["public/images", "public/docs"]) {
    fs.mkdirSync(path.join(projectDir, folder), { recursive: true });
  }
  seedLibraries(projectDir);

  const branch = await openSampleOnChange(page, orso.origin, orso.token, projectId, projectDir);
  await page.getByTestId("content-discard").click();
  await expect(page.getByTestId("content-unsaved")).toHaveCount(0);

  // `media: false` hides browse and upload; the path is typed only.
  await expect(page.getByTestId("field-link")).toBeVisible();
  await expect(page.getByTestId("field-link-file")).toHaveCount(0);
  await expect(page.getByTestId("field-link-choose")).toHaveCount(0);

  // A PDF into the docs library lands under public/docs with its original name.
  await page.getByTestId("field-brochure-file").setInputFiles({
    name: "Launch Deck.pdf",
    mimeType: "application/pdf",
    buffer: TINY_PDF,
  });
  await expect(page.getByTestId("field-brochure")).toHaveValue("/docs/Launch%20Deck.pdf");
  expect(
    execFileSync("git", ["show", `${branch}:public/docs/Launch Deck.pdf`], { cwd: projectDir }).equals(
      TINY_PDF,
    ),
  ).toBe(true);

  // A PNG is refused with a message; the docs folder is unchanged.
  await page.getByTestId("field-brochure-file").setInputFiles({
    name: "photo.png",
    mimeType: "image/png",
    buffer: TINY_PNG,
  });
  await expect(page.getByTestId("field-brochure-error")).toBeVisible();
  await expect(page.getByTestId("field-brochure-error")).toContainText(/only these types are allowed here/i);
  expect(git(projectDir, ["ls-tree", "--name-only", `${branch}:public/docs`]).split("\n")).toEqual([
    "Launch Deck.pdf",
  ]);
  // Nothing was written under images, so that tree path may be absent.
  expect(() => git(projectDir, ["ls-tree", "--name-only", `${branch}:public/images`])).toThrow(/not a valid object name/i);
});

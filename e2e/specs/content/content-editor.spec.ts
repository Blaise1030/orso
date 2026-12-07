import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import type { Page } from "@playwright/test";

import { expect, notifications, openChangePanel, test } from "../../fixtures/orso";

/** A real 8x8 RGB PNG (decodable, so the daemon's byte inspection accepts it). */
const TINY_PNG = Buffer.from(
  "iVBORw0KGgoAAAANSUhEUgAAAAgAAAAICAIAAABLbSncAAAAEUlEQVR4nGO4Y6OBFTEMLQkAb5lQAdZVdE8AAAAASUVORK5CYII=",
  "base64",
);
const SLUG = "untitled";
const TITLE = "Spring launch notes";
const ALT = "Team at the spring launch";
const SAMPLE = "hello-orso";
const SAMPLE_PATH = `src/content/posts/${SAMPLE}.md`;
const SAMPLE_TITLE = "Hello from Orso";

function git(cwd: string, args: string[]): string {
  return execFileSync("git", args, { cwd, encoding: "utf8" }).trim();
}

/** A collection row in the Content sidebar, and an entry row in that collection's list. */
const collectionRow = (page: Page, name: string) => page.locator(`[data-collection-name="${name}"]`);
const entryRow = (page: Page, id: string) => page.locator(`[data-entry-id="${id}"]`);

async function openPosts(page: Page) {
  await page.getByTestId("workspace-tab-content").click();
  await expect(page.getByTestId("content-panel")).toBeVisible();
  await expect(collectionRow(page, "posts")).toBeVisible({ timeout: 60_000 });
  await collectionRow(page, "posts").click();
  await expect(page.getByTestId("content-entry-list")).toBeVisible();
}

/** The entry header's tooltip names the open file and the branch it is bound to. */
const entryBinding = (page: Page, file: string, branch: string) =>
  page.getByTestId("content-panel").getByTitle(`${file} · ${branch}`);

/**
 * Go to `route` in the preview frame through the address bar. A dev-server reload of the page
 * still showing (after a save or checkout) can cancel the navigation, so retry until the address
 * bar, which shows the frame's own path once submitted, reports the route.
 */
async function previewAt(page: Page, route: string) {
  await page.getByTestId("workspace-tab-preview").click();
  const address = page.getByTestId("preview-address");
  await expect(async () => {
    await address.fill(route);
    await address.press("Enter");
    await expect(address).toHaveValue(route, { timeout: 10_000 });
  }).toPass({ timeout: 180_000 });
}

/** Create a change from the open New change dialog. */
async function createChangeInDialog(page: Page, title: string) {
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("Task title").fill(title);
  await dialog.getByRole("button", { name: "Create task" }).click();
}

async function saveAndExpect(page: Page, status: number) {
  const response = page.waitForResponse(
    (r) => r.url().includes("/api/content/entry") && r.request().method() === "PUT",
  );
  await page.getByTestId("content-save").click();
  expect((await response).status()).toBe(status);
}

/** The image has loaded real pixels, not a broken link that merely has alt text. */
async function expectLoaded(image: import("@playwright/test").Locator) {
  await expect(image).toBeVisible();
  await expect.poll(() => image.evaluate((img: HTMLImageElement) => img.complete && img.naturalWidth)).toBe(8);
}

const frame = (page: Page) => page.frameLocator('[data-testid="preview-frame"]');

test("content editor saves a posts article with an image on a change branch and previews it", async ({
  page,
  orso,
  templateProject,
}) => {
  const { origin, token } = orso;
  const { id: projectId, dir: projectDir } = templateProject;

  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/p/${projectId}`);
  await expect(page.getByTestId("preview-panel")).toBeVisible({ timeout: 60_000 });
  await expect(page.getByTestId("active-change")).toHaveText("main");

  // An existing article opens clean in the rich editor.
  await openPosts(page);
  await entryRow(page, SAMPLE).click();
  await expect(page.getByTestId("body-rich")).toBeVisible();
  await expect(page.getByTestId("content-unsaved")).toHaveCount(0);
  await expect(page.getByTestId("content-lifecycle-blocked")).toHaveCount(0);

  // Create the article from the list. On main that asks for a change first and then resumes the
  // create on the new change branch.
  await page.getByTestId("content-back").click();
  // The back step remounts the collections panel after the editor panel; the splitter must still
  // follow the pointer to the right instead of resizing the editor.
  const collectionsWidth = () => page.evaluate(() => {
    const el = document.getElementById("content-collections");
    return el?.getBoundingClientRect().width ?? 0;
  });
  const widthBeforeDrag = await collectionsWidth();
  const collectionsHandle = page.getByTestId("content-panel").locator('[data-slot="handle"]').first();
  const handleBox = await collectionsHandle.boundingBox();
  if (!handleBox) throw new Error("collections resize handle not found");
  await page.mouse.move(handleBox.x + handleBox.width / 2, handleBox.y + handleBox.height / 2);
  await page.mouse.down();
  await page.mouse.move(handleBox.x + handleBox.width / 2 + 60, handleBox.y + handleBox.height / 2, { steps: 10 });
  await page.mouse.up();
  expect(await collectionsWidth()).toBeGreaterThan(widthBeforeDrag);
  await page.getByTestId("content-new-entry").click();
  // The new entry opens as a draft; the writer fills it in and the file is created on Save.
  await expect(page.getByTestId("field-title")).toHaveValue("Untitled");
  await page.getByTestId("field-title").fill(TITLE);
  await page.getByTestId("content-save").click();
  await createChangeInDialog(page, "New post: Spring launch");
  await expect(page.getByTestId("active-change")).toHaveText("Spring launch");
  const branch = git(projectDir, ["branch", "--show-current"]);
  expect(branch).toBe("content/spring-launch");
  await expect(entryBinding(page, `src/content/posts/${SLUG}.md`, branch)).toBeAttached();
  await expect(page.getByTestId("field-title")).toHaveValue(TITLE);
  // The date picker shows the pre-filled publish date, e.g. "Oct 15, 2026".
  await expect(page.getByTestId("field-date")).toHaveText(/^\s*[A-Z][a-z]{2} \d{1,2}, \d{4}\s*$/);
  expect(fs.existsSync(path.join(projectDir, `src/content/posts/${SLUG}.md`))).toBe(true);
  expect(git(projectDir, ["status", "--porcelain", "--untracked-files=no"])).toBe("");

  // Write a line, add an image with the file picker, and Save.
  await page.getByTestId("body-rich").locator(".ProseMirror").click();
  await page.keyboard.type("We shipped the spring launch.");
  await page.keyboard.press("Enter");
  await page.keyboard.type("/");
  await page.getByTestId("slash-menu").getByRole("option", { name: "Image" }).click();
  await page.getByTestId("image-file").setInputFiles({
    name: "team.png",
    mimeType: "image/png",
    buffer: TINY_PNG,
  });
  await expect(page.getByTestId("image-preview")).toBeVisible();
  await expect(page.getByTestId("image-insert")).toBeDisabled();
  await page.getByTestId("image-alt").fill(ALT);
  await page.getByTestId("image-insert").click();
  await saveAndExpect(page, 200);
  await expect(page.getByTestId("content-unsaved")).toHaveCount(0);
  await expect(notifications(page)).not.toContainText("Couldn't save the page");

  // On disk: the asset sits in the entry's asset folder and the article links it relatively.
  const assetDir = path.join(projectDir, "src/assets/posts", SLUG);
  const assets = fs.readdirSync(assetDir);
  expect(assets).toHaveLength(1);
  expect(fs.readFileSync(path.join(assetDir, assets[0]!)).equals(TINY_PNG)).toBe(true);
  const source = fs.readFileSync(path.join(projectDir, `src/content/posts/${SLUG}.md`), "utf8");
  expect(source).toContain("We shipped the spring launch.");
  expect(source).toContain(`![${ALT}](../../assets/posts/${SLUG}/${assets[0]})`);
  expect(git(projectDir, ["status", "--porcelain"])).toBe("");
  // The saved (relative) image still shows in the editor.
  await expectLoaded(page.getByTestId("body-rich").getByAltText(ALT));

  // Preview renders the article route from the change branch, image included.
  await previewAt(page, `/posts/${SLUG}/`);
  await expect(frame(page).getByRole("heading", { level: 1 })).toHaveText(TITLE, {
    timeout: 180_000,
  });
  await expectLoaded(frame(page).getByAltText(ALT));

  // A draft started on the change branch stays bound to it. Switch away (a second change, made
  // from main): the draft is kept and flagged, and Save there is refused without writing.
  const sampleOnMain = git(projectDir, ["show", `main:${SAMPLE_PATH}`]);
  await page.getByTestId("workspace-tab-content").click();
  await entryRow(page, SAMPLE).click();
  const titleInput = page.getByTestId("field-title");
  // Wait for the entry to load before typing, or the edit lands in the previous entry's form.
  await expect(entryBinding(page, SAMPLE_PATH, branch)).toBeAttached();
  await expect(titleInput).toHaveValue(SAMPLE_TITLE);
  await titleInput.fill("Welcome, drafted on the change");
  await expect(page.getByTestId("content-save")).toBeEnabled();

  // The Changes menu hands "New change" to the agent and only lists changes with work of their
  // own, so the second change is branched from main with git (as the agent's guide does), given
  // one commit, and switched to through the menu.
  const otherTip = git(projectDir, [
    "-c",
    "user.name=Agent",
    "-c",
    "user.email=agent@example.com",
    "commit-tree",
    "main^{tree}",
    "-p",
    "main",
    "-m",
    "Start Other idea",
  ]);
  git(projectDir, ["branch", "content/other-idea", otherTip]);
  git(projectDir, ["config", "branch.content/other-idea.description", "Other idea"]);
  await openChangePanel(page);
  await page.getByTestId("changes-menu").click();
  await page.getByTestId("change-item").filter({ hasText: "Other idea" }).click();
  await expect(page.getByTestId("active-change")).toHaveText("Other idea");
  const other = git(projectDir, ["branch", "--show-current"]);
  expect(other).toBe("content/other-idea");
  await expect(titleInput).toHaveValue("Welcome, drafted on the change");
  await expect(entryBinding(page, SAMPLE_PATH, branch)).toBeAttached();
  await expect(page.getByTestId("content-panel")).toContainText("Content changed on disk");
  await saveAndExpect(page, 409);
  await expect(page.getByTestId("content-conflict")).toBeVisible();
  await expect(titleInput).toHaveValue("Welcome, drafted on the change");
  expect(fs.readFileSync(path.join(projectDir, SAMPLE_PATH), "utf8")).toBe(sampleOnMain + "\n");
  expect(git(projectDir, ["show", `${branch}:${SAMPLE_PATH}`])).toBe(sampleOnMain);
  expect(git(projectDir, ["status", "--porcelain", "--untracked-files=no"])).toBe("");

  // Back on its own branch the flag clears and the same draft saves there; main keeps its copy.
  await openChangePanel(page);
  await page.getByTestId("changes-menu").click();
  await page.getByTestId("change-item").filter({ hasText: "Spring launch" }).click();
  await expect(page.getByTestId("active-change")).toHaveText("Spring launch");
  expect(git(projectDir, ["branch", "--show-current"])).toBe(branch);
  await expect(titleInput).toHaveValue("Welcome, drafted on the change");
  await expect(page.getByTestId("content-panel")).not.toContainText("Content changed on disk");
  await saveAndExpect(page, 200);
  await expect(page.getByTestId("content-unsaved")).toHaveCount(0);
  await expect(page.getByTestId("content-conflict")).toHaveCount(0);
  expect(fs.readFileSync(path.join(projectDir, SAMPLE_PATH), "utf8")).toContain(
    'title: "Welcome, drafted on the change"',
  );
  expect(git(projectDir, ["show", `main:${SAMPLE_PATH}`])).toBe(sampleOnMain);
  expect(git(projectDir, ["show", `${other}:${SAMPLE_PATH}`])).toBe(sampleOnMain);

  // On main the article is absent. The Changes picker only lists changes, so the switch to
  // main happens outside the app (as a developer would) and the app is reopened.
  git(projectDir, ["checkout", "main"]);
  await page.reload();
  await expect(page.getByTestId("active-change")).toHaveText("main");
  await openPosts(page);
  await expect(entryRow(page, SAMPLE)).toBeVisible();
  // The home page still renders on main once the dev server has caught up with the checkout.
  await previewAt(page, "/");
  await expect(frame(page).getByRole("link", { name: "View sample posts" }).first()).toBeVisible({
    timeout: 180_000,
  });
  await previewAt(page, "/posts/");
  await expect(frame(page).getByRole("heading", { level: 1, name: "Sample posts" })).toHaveText(
    "Sample posts",
    { timeout: 180_000 },
  );
  await expect(frame(page).getByRole("link", { name: TITLE })).toHaveCount(0);
  await expect(frame(page).getByRole("link", { name: SAMPLE_TITLE })).toBeVisible();

  // Switch back through the picker: Content and Preview follow, and the article is still there.
  await openChangePanel(page);
  await page.getByTestId("changes-menu").click();
  await page.getByTestId("change-item").filter({ hasText: "Spring launch" }).click();
  await expect(page.getByTestId("active-change")).toHaveText("Spring launch");
  await expect(frame(page).getByRole("link", { name: TITLE })).toBeVisible({ timeout: 180_000 });
  await expect(frame(page).getByRole("link", { name: "Welcome, drafted on the change" })).toBeVisible();
  await page.getByTestId("workspace-tab-content").click();
  await entryRow(page, SLUG).click();
  await expect(entryBinding(page, `src/content/posts/${SLUG}.md`, branch)).toBeAttached();
  await expectLoaded(page.getByTestId("body-rich").getByAltText(ALT));
  await expect(page.getByTestId("content-unsaved")).toHaveCount(0);
});

test("hello-orso entry shows /posts/hello-orso/ in the split preview beside the editor", async ({
  page,
  orso,
  templateProject,
}) => {
  const { origin, token } = orso;
  const { id: projectId } = templateProject;

  await page.setViewportSize({ width: 1600, height: 900 });
  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/p/${projectId}`);
  // The Preview tab loads first, which gives the preview origin its cookie for the split frame.
  await expect(page.getByTestId("preview-panel")).toBeVisible({ timeout: 60_000 });

  await openPosts(page);
  await entryRow(page, SAMPLE).click();
  await expect(page.getByTestId("body-rich")).toBeVisible();
  await page.getByTestId("content-split-preview").click();

  // The entry's page, beside the editor, so the writer keeps their place.
  const frame = page.getByTestId("content-split-pane").locator("iframe");
  await expect(frame).toHaveAttribute("src", new RegExp(`/posts/${SAMPLE}/$`), { timeout: 120_000 });
  await expect(page.getByTestId("content-split-pane").frameLocator("iframe").getByRole("heading", { level: 1 }))
    .toHaveText(SAMPLE_TITLE, { timeout: 180_000 });
});

test("a save that fails shows an error toast; one that fails on its fields shows them inline with no toast", async ({
  page,
  orso,
  templateProject,
}) => {
  const { origin, token } = orso;
  const { id: projectId } = templateProject;
  // The first Save on main starts a change for real; after that the daemon's answer is chosen here.
  let answer: { status: number; body: unknown } | null = null;
  await page.route(
    (url) => url.pathname === "/api/content/entry",
    (route) =>
      route.request().method() === "PUT" && answer
        ? route.fulfill({ status: answer.status, json: answer.body })
        : route.continue(),
  );

  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/p/${projectId}`);
  await expect(page.getByTestId("preview-panel")).toBeVisible({ timeout: 60_000 });
  await openPosts(page);
  await entryRow(page, SAMPLE).click();
  await expect(page.getByTestId("body-rich")).toBeVisible();
  await page.getByTestId("field-title").fill("Hello, take one");
  await page.getByTestId("content-save").click();
  await createChangeInDialog(page, "Fix the title");
  await expect(page.getByTestId("active-change")).toHaveText("Fix the title");
  const title = page.getByTestId("field-title");
  await expect(title).toHaveValue("Hello, take one");

  // The daemon refuses the title: the problem shows under the field, in the form, and nothing toasts.
  answer = {
    status: 422,
    body: { error: { code: "BADREQ", message: "invalid", reason: "invalid_schema", details: [{ path: ["title"], message: "Too short" }] } },
  };
  await title.fill("Hi");
  await page.getByTestId("content-save").click();
  await expect(page.getByTestId("field-title-error")).toHaveText("title: Too short");
  await expect(page.getByTestId("content-field-errors")).toContainText("title: Too short");
  await expect(notifications(page)).not.toContainText("Couldn't save the page");

  // It fails for another reason: a toast says why, the fields' messages are gone, the edit stays.
  answer = { status: 500, body: { error: { code: "IO", message: "The disk is full" } } };
  await page.getByTestId("content-save").click();
  await expect(notifications(page)).toContainText("Couldn't save the page");
  await expect(notifications(page)).toContainText("The disk is full");
  await expect(page.getByTestId("content-field-errors")).toHaveCount(0);
  await expect(title).toHaveValue("Hi");
  await expect(page.getByTestId("content-unsaved")).toBeVisible();

  // The next save goes through and the draft is saved. (That a good save closes the toast is
  // covered by the store's unit test: the toast also expires on its own, so e2e can't tell.)
  answer = null;
  await saveAndExpect(page, 200);
  await expect(page.getByTestId("content-unsaved")).toHaveCount(0);
});

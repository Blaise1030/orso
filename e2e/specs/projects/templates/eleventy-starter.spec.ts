import fs from "node:fs";
import path from "node:path";
import { api, type orsoEnv } from "../../../fixtures/daemon";
import { expect, test } from "../../../fixtures/orso";

/**
 * Framework templates, slice 6 (docs/specs/2026-12-19-framework-templates.md): a site made from
 * the 11ty card runs in the preview, and its Markdown posts are edited in Content.
 */

const SAMPLES = { "hello-orso": "Hello from Orso", "second-post": "Add your own content" };

/** GET `route` through the project's preview proxy, as the preview frame loads it. */
async function preview(orso: orsoEnv, id: string, route: string) {
  const access = (await (await api(orso.origin, orso.token, "GET", `/api/projects/${id}/preview`)).json()) as {
    port: number;
  };
  return fetch(`http://127.0.0.1:${access.port}${route}`, { headers: { Authorization: `Bearer ${orso.token}` } });
}

/** The route's HTML once the dev server has caught up: polls until it contains `text`. */
async function expectPreviewToShow(orso: orsoEnv, id: string, route: string, text: string) {
  await expect
    .poll(async () => (await (await preview(orso, id, route)).text()).includes(text), { timeout: 60_000 })
    .toBe(true);
}

// F2.5, F3.1, F3.2, F3.3 (eleventy-starter)
test("an 11ty site runs in the preview, and its posts are listed, edited and added in Content", async ({
  orso,
  page,
}) => {
  // Wide enough for the preview beside the Content editor.
  await page.setViewportSize({ width: 1600, height: 900 });
  await page.goto(`${orso.origin}/?t=${orso.token}`);
  await page.getByRole("button", { name: "New project…" }).click();
  await page.getByTestId("template-gallery").getByRole("button", { name: /^11ty/ }).click();
  const dialog = page.getByRole("dialog", { name: /^New .+ site$/ });
  await expect(dialog.getByRole("heading", { name: "New 11ty site" })).toBeVisible();
  await dialog.getByPlaceholder("Project name").fill("Eleventy Site");
  await dialog.getByRole("button", { name: "Create project" }).click();
  await expect(page).toHaveURL(/\/p\/eleventy-site\//, { timeout: 120_000 });
  const id = "eleventy-site";
  await expect
    .poll(
      async () => {
        const res = await api(orso.origin, orso.token, "GET", "/api/projects");
        const { projects } = (await res.json()) as { projects: { id: string; devserver: string }[] };
        return projects.find((p) => p.id === id)?.devserver;
      },
      { timeout: 60_000 },
    )
    .toBe("ready");

  // F2.5: the home page through the preview proxy, with orso's bridge injected.
  const home = await preview(orso, id, "/");
  expect(home.status).toBe(200);
  expect(home.headers.get("content-type")).toContain("text/html");
  expect(await home.text()).toContain("__orsoAppOrigins");
  const frame = page.frameLocator('[data-testid="preview-frame"]');
  await expect(frame.getByRole("heading", { level: 1, name: "Starter" })).toBeVisible({ timeout: 60_000 });

  // A saved post reloads its open page in full through the proxy, so orso's bridge runs again.
  // 11ty's in-place update (domDiff) would rebuild the page without the bridge's overlays and pins.
  const direct = await page.context().newPage();
  await direct.setExtraHTTPHeaders({ Authorization: `Bearer ${orso.token}` });
  const access = await api(orso.origin, orso.token, "GET", `/api/projects/${id}/preview`);
  const { port } = (await access.json()) as { port: number };
  await direct.goto(`http://127.0.0.1:${port}/posts/second-post/`);
  await direct.evaluate(() => Object.assign(window, { loadedBeforeSave: true }));
  const file = path.join(orso.tmp, "projects", id, "src/content/posts/second-post.md");
  const original = fs.readFileSync(file, "utf8");
  fs.writeFileSync(file, original.replace(SAMPLES["second-post"], "Edited on disk"));
  await expect(direct.getByRole("heading", { level: 1 })).toHaveText("Edited on disk", { timeout: 60_000 });
  expect(await direct.evaluate(() => "loadedBeforeSave" in window)).toBe(false);
  expect(await direct.content()).toContain("__orsoAppOrigins");
  fs.writeFileSync(file, original);
  await expect(direct.getByRole("heading", { level: 1 })).toHaveText(SAMPLES["second-post"], { timeout: 60_000 });
  await direct.close();

  // F3.1: Content lists Posts with both samples.
  await page.getByTestId("workspace-tab-content").click();
  const posts = page.locator('[data-collection-name="posts"]');
  await expect(posts).toContainText("Posts", { timeout: 60_000 });
  await posts.click();
  for (const [slug, title] of Object.entries(SAMPLES)) {
    await expect(page.locator(`[data-entry-id="${slug}"]`)).toContainText(title);
  }

  // F3.2: a saved title shows on the post's preview page.
  await page.locator('[data-entry-id="hello-orso"]').click();
  const title = page.getByTestId("field-title");
  await expect(title).toHaveValue(SAMPLES["hello-orso"]);
  // Watch the post's page beside the editor while editing it.
  await page.getByTestId("content-split-preview").click();
  const side = page.getByTestId("content-split-pane").frameLocator("iframe").getByRole("heading", { level: 1 });
  await expect(side).toHaveText(SAMPLES["hello-orso"], { timeout: 60_000 });
  await title.fill("Renamed in orso");
  await page.getByTestId("content-save").click();
  // On main, Save asks for a change first and then saves on its branch.
  const change = page.getByRole("dialog");
  await change.getByLabel("Task title").fill("Rename the first post");
  await change.getByRole("button", { name: "Create task" }).click();
  await expect(page.getByTestId("content-unsaved")).toHaveCount(0, { timeout: 60_000 });
  await expectPreviewToShow(orso, id, "/posts/hello-orso/", "Renamed in orso");
  // 11ty's dev server reloads the page framed beside the editor, behind the preview proxy.
  await expect(side).toHaveText("Renamed in orso", { timeout: 60_000 });

  // F3.3: a new post appears on the posts index.
  await page.getByTestId("content-back").click();
  await page.getByTestId("content-new-entry").click();
  await page.getByTestId("field-title").fill("A brand new post");
  const saved = page.waitForResponse((r) => r.url().includes("/api/content/entry") && r.request().method() !== "GET");
  await page.getByTestId("content-save").click();
  expect((await saved).ok()).toBe(true);
  await expectPreviewToShow(orso, id, "/posts/", "A brand new post");
});

import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import { api, type orsoEnv, startorso } from "../../fixtures/daemon";
import { STUB_USER } from "../../fixtures/githubStub";
import { expect, test } from "../../fixtures/orso";

/**
 * Framework templates, slice 1 (docs/specs/2026-12-19-framework-templates.md): a new project's
 * template is downloaded from orso's repo (here the bare `Blaise1030/orso` remote `startorso`
 * seeds from this checkout), never taken from the app.
 */

type Project = { id: string; devserver: string };

async function projects(orso: orsoEnv): Promise<Project[]> {
  const res = await api(orso.origin, orso.token, "GET", "/api/projects");
  return ((await res.json()) as { projects: Project[] }).projects;
}

// F2.4, F2.5 (astro-starter)
test("a downloaded Astro project installs, starts and serves its home page with the bridge", async ({ orso }) => {
  // Create runs `npm install` for the template; same budget as the templateProject fixture.
  test.setTimeout(600_000);
  const created = await api(orso.origin, orso.token, "POST", "/api/projects", { name: "Downloaded" });
  expect(created.status).toBe(201);
  const { id } = (await created.json()) as { id: string };
  // Installed by create itself, with orso.yml's install command, before anything starts it.
  expect(fs.existsSync(path.join(orso.tmp, "projects", id, "node_modules", "astro", "package.json"))).toBe(true);
  await expect.poll(async () => (await projects(orso)).find((p) => p.id === id)?.devserver, { timeout: 180_000 }).toBe("ready");
  const access = (await (await api(orso.origin, orso.token, "GET", `/api/projects/${id}/preview`)).json()) as {
    port: number;
  };
  const home = await fetch(`http://127.0.0.1:${access.port}/`, { headers: { Authorization: `Bearer ${orso.token}` } });
  expect(home.status).toBe(200);
  expect(home.headers.get("content-type")).toContain("text/html");
  const html = await home.text();
  // The starter's home page (src/site.ts names it "Starter"), with orso's bridge injected.
  expect(html).toMatch(/<h1[^>]*>Starter<\/h1>/);
  expect(html).toContain("__orsoAppOrigins");
});

// F4.1, F4.2
test("with the template repo empty, create answers GITHUB_ERR naming the template and adds no project", async ({ orso }) => {
  const bare = path.join(orso.tmp, "git", "Blaise1030", "orso.git");
  fs.rmSync(bare, { recursive: true, force: true });
  execFileSync("git", ["init", "-q", "--bare", bare]);
  // Ids only: the fixture project's dev server may still be starting and become ready meanwhile.
  const before = (await projects(orso)).map((p) => p.id);

  const res = await api(orso.origin, orso.token, "POST", "/api/projects", { name: "Offline Site" });
  expect(res.status).toBe(502);
  const { error } = (await res.json()) as { error: { code: string; message: string } };
  expect(error.code).toBe("GITHUB_ERR");
  expect(error.message).toContain("astro-starter");
  expect(error.message).toContain("connection");

  expect((await projects(orso)).map((p) => p.id)).toEqual(before);
  expect(fs.existsSync(path.join(orso.tmp, "projects", "offline-site"))).toBe(false);
});

// Slice 2: F1.1, F1.3 — the gallery lists the daemon's templates, and Enter on a card opens the
// New project dialog for it.
test("the gallery's Astro card opens with Enter, names the template and creates the site", async ({ orso, page }) => {
  // Create runs `npm install` for the template, as above.
  test.setTimeout(600_000);
  await page.goto(`${orso.origin}/?t=${orso.token}`);
  await page.getByRole("button", { name: "New project…" }).click();
  const gallery = page.getByTestId("template-gallery");
  const astro = gallery.getByRole("button", { name: /^Astro/ });
  await expect(astro).toBeVisible();
  await expect(gallery.getByRole("button")).toHaveCount((await templates(orso)).length);

  await astro.focus();
  await page.keyboard.press("Enter");
  const dialog = page.getByRole("dialog", { name: /^New .+ site$/ });
  await expect(dialog.getByRole("heading", { name: "New Astro site" })).toBeVisible();

  await dialog.getByPlaceholder("Project name").fill("Gallery Site");
  // Only the starter is under test: no repository on GitHub.
  await dialog.getByRole("checkbox", { name: "Also create a private GitHub repository" }).uncheck();
  await dialog.getByRole("button", { name: "Create project" }).click();
  await expect(page).toHaveURL(/\/p\/gallery-site\//, { timeout: 300_000 });
  expect(fs.existsSync(path.join(orso.tmp, "projects", "gallery-site", "orso.yml"))).toBe(true);
  // Create-repo spec F2.4: unticked, the site stays on this machine.
  expect(orso.github.createRepoPosts()).toEqual([]);
});

// Slice 3: F4.3 — with the template repo empty, the dialog keeps the name and shows the
// daemon's error; once the repo is back, submitting again creates the site.
test("a failed download keeps the New project dialog open with the error, and a retry creates the site", async ({
  orso,
  page,
}) => {
  // The retry runs `npm install` for the template, as above; its 300 s wait outlasts the default.
  test.setTimeout(600_000);
  const bare = path.join(orso.tmp, "git", "Blaise1030", "orso.git");
  const aside = `${bare}.aside`;
  fs.renameSync(bare, aside);
  execFileSync("git", ["init", "-q", "--bare", bare]);
  await page.goto(`${orso.origin}/?t=${orso.token}`);
  await page.getByRole("button", { name: "New project…" }).click();
  await page.getByTestId("template-gallery").getByRole("button", { name: /^Astro/ }).click();
  const dialog = page.getByRole("dialog", { name: /^New .+ site$/ });
  const name = dialog.getByPlaceholder("Project name");
  await name.fill("Offline Site");
  await dialog.getByRole("checkbox", { name: "Also create a private GitHub repository" }).uncheck();
  const failed = page.waitForResponse((r) => r.url().endsWith("/api/projects") && r.request().method() === "POST");
  await dialog.getByRole("button", { name: "Create project" }).click();
  expect((await failed).status()).toBe(502);

  const alert = dialog.getByRole("alert");
  await expect(alert).toContainText("astro-starter");
  await expect(alert).toContainText("connection");
  // A dialog that is closing still shows its text for the length of its animation.
  await expect(dialog).toHaveAttribute("data-state", "open");
  await expect(dialog.getByRole("heading", { name: "New Astro site" })).toBeVisible();
  await expect(name).toHaveValue("Offline Site");
  await expect(page).not.toHaveURL(/\/p\//);

  fs.rmSync(bare, { recursive: true, force: true });
  fs.renameSync(aside, bare);
  await dialog.getByRole("button", { name: "Create project" }).click();
  await expect(page).toHaveURL(/\/p\/offline-site\//, { timeout: 300_000 });
  await expect(dialog).toBeHidden();
});

const rev = (cwd: string, ref: string) =>
  execFileSync("git", ["rev-parse", "--verify", "-q", ref], { cwd, encoding: "utf8" }).trim();

// Create-repo spec F2.1, F2.3 (docs/specs/2026-12-25-create-github-repo.md)
test("signed in, a new site is created, put in a private GitHub repository and opened", async ({ orso, page }) => {
  // Create runs `npm install` for the template, as above.
  test.setTimeout(600_000);
  const repo = `${STUB_USER.login}/shared-site`;
  const bare = path.join(orso.tmp, "git", STUB_USER.login, "shared-site.git");
  await page.goto(`${orso.origin}/?t=${orso.token}`);
  await page.getByRole("button", { name: "New project…" }).click();
  await page.getByTestId("template-gallery").getByRole("button", { name: /^Astro/ }).click();
  const dialog = page.getByRole("dialog", { name: "New Astro site" });
  await dialog.getByPlaceholder("Project name").fill("Shared Site");
  await expect(dialog.getByRole("checkbox", { name: "Also create a private GitHub repository" })).toBeChecked();
  expect(orso.github.createRepoPosts()).toEqual([]);
  await dialog.getByRole("button", { name: "Create project" }).click();

  await expect(page).toHaveURL(/\/p\/shared-site\//, { timeout: 300_000 });
  await expect(dialog).toBeHidden();
  expect(orso.github.createRepoPosts()).toEqual([{ name: "shared-site", private: true, auto_init: false }]);
  expect(rev(bare, "refs/heads/main")).toBe(rev(path.join(orso.tmp, "projects", "shared-site"), "refs/heads/main"));
  await page.goto(orso.origin);
  await expect(page.getByTestId("project-shared-site")).toContainText(repo);
});

// Create-repo spec F2.5, F2.8
test("when GitHub refuses the repository, the new site is kept: Retry asks again, and Open site opens it", async ({ page }) => {
  // Create runs `npm install` for the template, as above.
  test.setTimeout(600_000);
  // Signed in as orso's app would be, so there is a page to approve it on.
  const orso = await startorso({ env: { ORSO_GITHUB_APP_SLUG: "projectorso" } });
  try {
    orso.github.setCreateRepoRefused(true);
    await page.goto(`${orso.origin}/?t=${orso.token}`);
    await page.getByRole("button", { name: "New project…" }).click();
    await page.getByTestId("template-gallery").getByRole("button", { name: /^11ty/ }).click();
    const dialog = page.getByRole("dialog", { name: "New 11ty site" });
    await dialog.getByPlaceholder("Project name").fill("Refused Site");
    await dialog.getByRole("button", { name: "Create project" }).click();

    const alert = dialog.getByRole("alert");
    await expect(alert).toContainText("orso needs your permission to create repositories", { timeout: 300_000 });
    await expect(dialog).toContainText("Refused Site was created, but it isn't on GitHub.");
    await expect(dialog.getByRole("link", { name: "Approve on GitHub" })).toHaveAttribute(
      "href",
      `${orso.github.baseUrl}/apps/projectorso/installations/new`,
    );
    const again = page.waitForResponse((r) => r.url().endsWith("/api/github/repos") && r.request().method() === "POST");
    await dialog.getByRole("button", { name: "Retry" }).click();
    expect((await again).status()).toBe(403);
    await expect(alert).toContainText("orso needs your permission to create repositories");
    await expect(dialog).toHaveAttribute("data-state", "open");

    await dialog.getByRole("button", { name: "Open site" }).click();
    await expect(page).toHaveURL(/\/p\/refused-site\//);
    expect((await projects(orso)).filter((p) => p.id.startsWith("refused-site"))).toHaveLength(1);

    await page.goto(orso.origin);
    await page.getByRole("button", { name: "Actions for Refused Site" }).click();
    await page.getByRole("menuitem", { name: "Connect to GitHub" }).click();
    await expect(page.getByRole("dialog").getByRole("textbox", { name: "Repository name" })).toHaveValue("refused-site");
  } finally {
    await orso.stop();
  }
});

async function templates(orso: orsoEnv): Promise<unknown[]> {
  const res = await api(orso.origin, orso.token, "GET", "/api/templates");
  expect(res.status).toBe(200);
  return ((await res.json()) as { templates: unknown[] }).templates;
}

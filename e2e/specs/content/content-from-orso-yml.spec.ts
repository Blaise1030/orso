import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

import type { Page } from "@playwright/test";

import { api, startChange } from "../../fixtures/daemon";
import { expect, test } from "../../fixtures/orso";

function git(cwd: string, args: string[]): string {
  return execFileSync(
    "git",
    ["-c", "user.name=E2E", "-c", "user.email=e2e@example.com", "-c", "commit.gpgsign=false", ...args],
    { cwd, encoding: "utf8" },
  ).trim();
}

const collectionRow = (page: Page, name: string) => page.locator(`[data-collection-name="${name}"]`);
const entryRow = (page: Page, id: string) => page.locator(`[data-entry-id="${id}"]`);

type Env = { origin: string; token: string; projectId: string };

async function openContent(page: Page, env: Env) {
  await page.goto(`${env.origin}/?t=${env.token}`);
  await page.goto(`${env.origin}/p/${env.projectId}`);
  await page.getByTestId("workspace-tab-content").click();
  await expect(page.getByTestId("content-panel")).toBeVisible();
}

async function openCollection(page: Page, env: Env, name: string) {
  await openContent(page, env);
  await expect(collectionRow(page, name)).toBeVisible({ timeout: 60_000 });
  await collectionRow(page, name).click();
  await expect(page.getByTestId("content-entry-list")).toBeVisible();
}

function respond(page: Page, method: string, urlPart: string) {
  return page.waitForResponse((r) => r.url().includes(urlPart) && r.request().method() === method);
}

const ORSO_YML = `content:
  - name: posts
    label: Posts
    type: collection
    path: content/posts
    pattern: "*.md"
    kind: markdown
    preview: /posts/{slug}/
    fields:
      - name: title
        type: string
      - name: body
        type: rich-text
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

/**
 * The stub site's static server, made to log every request it gets to `<tmp>/requests.log`
 * (two folders above the project), so a spec can show that nothing asked it for content.
 */
function logRequests(projectDir: string) {
  const file = path.join(projectDir, "serve.mjs");
  const source = fs.readFileSync(file, "utf8");
  const logged = source.replace(
    ".createServer((req, res) => {",
    '.createServer((req, res) => {\n    fs.appendFileSync(path.join(process.cwd(), "../../requests.log"), req.method + " " + req.url + "\\n");',
  );
  if (logged === source) throw new Error("the stub server changed; update logRequests");
  fs.writeFileSync(file, logged);
}

for (const framework of [
  { name: "Next.js", config: "next.config.mjs" },
  { name: "Nuxt", config: "nuxt.config.ts" },
]) {
  test(`${framework.name} site: collections come from orso.yml and saves touch only files`, async ({ page, orso }) => {
    const { projectDir, tmp } = orso;
    // Only the framework's config file marks the site (installing the real framework is not the point).
    fs.writeFileSync(path.join(projectDir, framework.config), "export default {};\n");
    logRequests(projectDir);
    fs.writeFileSync(path.join(projectDir, "orso.yml"), ORSO_YML);
    fs.mkdirSync(path.join(projectDir, "content/posts"), { recursive: true });
    fs.writeFileSync(path.join(projectDir, "content/posts/hello.md"), '---\ntitle: "Hello"\n---\nBody\n');
    fs.mkdirSync(path.join(projectDir, "content/notes"), { recursive: true });
    fs.writeFileSync(path.join(projectDir, "content/notes/a.md"), '---\ntitle: "A"\n---\nBody\n');
    git(projectDir, ["add", "-A"]);
    git(projectDir, ["commit", "-q", "-m", `A ${framework.name} site`]);
    git(projectDir, ["push", "-q", "origin", "main"]);
    const { branch } = await startChange(orso, "Edit content");

    // The dev server is up and answering before any save, so a save that asked it would show in the log.
    await page.goto(`${orso.origin}/?t=${orso.token}`);
    await page.goto(`${orso.origin}/p/${orso.projectId}`);
    await page.getByTestId("workspace-tab-preview").click();
    const log = path.join(tmp, "requests.log");
    await expect.poll(() => (fs.existsSync(log) ? fs.readFileSync(log, "utf8") : ""), { timeout: 60_000 }).toContain("GET /");

    // F2.1: the Content tab lists both collections from orso.yml.
    await openContent(page, orso);
    await expect(collectionRow(page, "posts")).toBeVisible({ timeout: 60_000 });
    await expect(collectionRow(page, "notes")).toBeVisible();
    await collectionRow(page, "posts").click();
    await expect(entryRow(page, "hello")).toBeVisible();

    // F2.2: edit, create, rename and delete change the files on the change branch.
    const posts = path.join(projectDir, "content/posts");
    await entryRow(page, "hello").click();
    await page.getByTestId("field-title").fill("Hello edited");
    const update = respond(page, "PUT", "/api/content/entry");
    await page.getByTestId("content-save").click();
    expect((await update).status()).toBe(200);
    expect(fs.readFileSync(path.join(posts, "hello.md"), "utf8")).toContain("Hello edited");

    await page.getByTestId("content-back").click();
    await page.getByTestId("content-new-entry").click();
    await page.getByTestId("field-title").fill("Second");
    await page.getByTestId("content-slug").fill("second");
    const create = respond(page, "POST", "/api/content/entry");
    await page.getByTestId("content-save").click();
    expect((await create).status()).toBe(200);
    expect(fs.readFileSync(path.join(posts, "second.md"), "utf8")).toContain("Second");

    await page.getByTestId("content-slug").fill("second-renamed");
    const rename = respond(page, "POST", "/api/content/entry/rename");
    await page.getByTestId("content-slug-apply").click();
    expect((await rename).status()).toBe(200);
    expect(fs.existsSync(path.join(posts, "second.md"))).toBe(false);
    expect(fs.existsSync(path.join(posts, "second-renamed.md"))).toBe(true);

    await page.getByTestId("content-delete").click();
    const confirm = page.getByTestId("content-lifecycle-confirm");
    await expect(confirm).toBeEnabled({ timeout: 60_000 });
    const del = respond(page, "DELETE", "/api/content/entry");
    await confirm.click();
    expect((await del).status()).toBe(200);
    expect(fs.existsSync(path.join(posts, "second-renamed.md"))).toBe(false);
    expect(git(projectDir, ["branch", "--show-current"])).toBe(branch);

    // F2.3: a collection with `preview` opens that path; one without has none, and no error.
    const previewPath = async (collection: string, id: string) => {
      const res = await api(orso.origin, orso.token, "POST", "/api/content/preview-path", {
        project: orso.projectId,
        collection,
        id,
      });
      return { status: res.status, body: (await res.json()) as { path?: string } };
    };
    expect(await previewPath("posts", "hello")).toEqual({ status: 200, body: { path: "/posts/hello/" } });
    expect(await previewPath("notes", "a")).toEqual({ status: 200, body: { path: "" } });

    // The running dev server never got a content request.
    expect(fs.readFileSync(log, "utf8")).not.toContain("__orso");
  });
}

test("a site with only .astro/orso-content.json gets an empty state that points at orso.yml", async ({ page, orso }) => {
  const { projectDir } = orso;
  // The stub site's orso.yml has no `content`; the Astro integration's manifest no longer counts.
  fs.mkdirSync(path.join(projectDir, ".astro"), { recursive: true });
  fs.writeFileSync(
    path.join(projectDir, ".astro/orso-content.json"),
    JSON.stringify({
      version: 1,
      collections: [
        {
          name: "posts",
          loader: { base: "content/posts", pattern: "*.md" },
          kind: "markdown",
          supportedForEditing: true,
          fields: { type: "object", properties: {} },
        },
      ],
    }),
  );

  await openContent(page, orso);
  const empty = page.getByTestId("content-empty-catalog");
  await expect(empty).toBeVisible({ timeout: 60_000 });
  await expect(collectionRow(page, "posts")).toHaveCount(0);
  await expect(empty).toContainText("orso.yml");
  await expect(empty.getByRole("link")).toHaveAttribute("href", /\/help\/orso-yml-content\/$/);

  // F2.5: the agent is asked to write `content` in orso.yml, with no word of orso() or orsoGlob.
  const asked = page.waitForRequest(
    (r) => r.method() === "POST" && /\/api\/chat\/[^/]+\/[^/]+\/message$/.test(new URL(r.url()).pathname),
  );
  await expect(page.getByTestId("content-setup-toolkit")).toHaveText("Ask the agent to set it up");
  await page.getByTestId("content-setup-toolkit").click();
  const text = (JSON.parse((await asked).postData() ?? "{}") as { text?: string }).text ?? "";
  expect(text).toContain("orso.yml");
  expect(text).toContain("`content`");
  expect(text).not.toMatch(/orso\(\)|orsoGlob/);
});

test("a new project from the starter lists its collections from orso.yml and saves to them", async ({
  page,
  orso,
  templateProject,
}) => {
  const { id: projectId, dir } = templateProject;
  expect(fs.existsSync(path.join(dir, "integrations"))).toBe(false);
  expect(fs.readFileSync(path.join(dir, "astro.config.mjs"), "utf8")).not.toContain("orso");
  await startChange({ ...orso, projectId }, "Retitle the sample post");

  await openCollection(page, { ...orso, projectId }, "posts");
  await entryRow(page, "hello-orso").click();
  await page.getByTestId("field-title").fill("Hello from orso.yml");
  const update = respond(page, "PUT", "/api/content/entry");
  await page.getByTestId("content-save").click();
  expect((await update).status()).toBe(200);
  expect(fs.readFileSync(path.join(dir, "src/content/posts/hello-orso.md"), "utf8")).toContain("Hello from orso.yml");
});

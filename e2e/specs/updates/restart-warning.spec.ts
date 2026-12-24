import fs from "node:fs";
import path from "node:path";

import { expect, test } from "../../fixtures/orso";

const AGENT = "An agent is still working. Restarting stops it.";
const ORSO_YML = `content:
  - name: posts
    label: Posts
    type: collection
    path: content/posts
    pattern: "*.md"
    kind: markdown
    fields:
      - name: title
        type: string
`;
const UNSAVED = "You have unsaved changes. Restarting discards them.";

test("Restart to update asks before it stops an agent or discards unsaved changes", async ({ page, orso }) => {
  fs.writeFileSync(path.join(orso.projectDir, "orso.yml"), ORSO_YML);
  fs.mkdirSync(path.join(orso.projectDir, "content/posts"), { recursive: true });
  fs.writeFileSync(path.join(orso.projectDir, "content/posts/hello.md"), "---\ntitle: Hello\n---\nBody\n");
  // The Mac app marks its page in the HTML (wails/daemon.go), so before the app's scripts run.
  await page.addInitScript(() =>
    document.addEventListener("readystatechange", () => {
      document.documentElement.dataset.desktop = "macos";
    }),
  );
  let agentRunning = true;
  await page.route("**/api/updates", (route) => route.fulfill({ json: { state: "ready", version: "99.0.0", agentRunning } }));
  const restarts: unknown[] = [];
  await page.route("**/api/updates/restart", async (route) => {
    const body = route.request().postDataJSON();
    restarts.push(body);
    if (agentRunning && !body.force) {
      await route.fulfill({
        status: 409,
        json: { error: { code: "CONFLICT", message: "an agent is still working", reason: "agent_running" } },
      });
    } else {
      await route.fulfill({ status: 202, json: {} });
    }
  });
  const restart = page.getByRole("button", { name: "Restart to update" });
  const dialog = page.getByRole("dialog");
  const notNow = dialog.getByRole("button", { name: "Not now" });

  // An agent works: asked first, and Not now sends nothing more.
  await page.goto(`${orso.origin}/?t=${orso.token}`);
  await restart.click();
  await expect(dialog).toContainText(AGENT);
  await expect(dialog).not.toContainText(UNSAVED);
  await notNow.click();
  await expect(dialog).toHaveCount(0);
  await expect(restart).toBeEnabled();
  expect(restarts).toEqual([{ force: false }]);

  await restart.click();
  await dialog.getByRole("button", { name: "Restart anyway" }).click();
  await expect(dialog).toHaveCount(0);
  await expect(restart).toBeDisabled(); // the app is about to quit
  expect(restarts).toEqual([{ force: false }, { force: false }, { force: true }]);

  // Unsaved changes in each editor: asked before any restart is sent.
  restarts.length = 0;
  const project = `${orso.origin}/p/${orso.projectId}`;
  await page.goto(`${project}/content/posts/hello`);
  await page.getByTestId("field-title").fill("An unsaved title");
  await expect(page.getByTestId("content-unsaved")).toBeVisible();
  await restart.click();
  // One dialog names both.
  await expect(dialog).toHaveCount(1);
  await expect(dialog).toContainText(AGENT);
  await expect(dialog).toContainText(UNSAVED);
  await notNow.click();
  // The edit is still there, and still not saved.
  await expect(page.getByTestId("field-title")).toHaveValue("An unsaved title");
  await expect(page.getByTestId("content-unsaved")).toBeVisible();
  expect(fs.readFileSync(path.join(orso.projectDir, "content/posts/hello.md"), "utf8")).toContain("title: Hello\n");

  agentRunning = false;
  await page.goto(`${project}/settings`);
  await page.getByTestId("setting-install").locator("input").fill("npm install --no-audit");
  await restart.click();
  await expect(dialog).toContainText(UNSAVED);
  await expect(dialog).not.toContainText(AGENT);
  await notNow.click();

  await page.goto(`${project}/design`);
  await page.getByTestId("design-create").click();
  await restart.click();
  await expect(dialog).toContainText(UNSAVED);
  await notNow.click();
  expect(restarts).toEqual([]);

  await restart.click();
  await dialog.getByRole("button", { name: "Restart anyway" }).click();
  await expect(restart).toBeDisabled();
  expect(restarts).toEqual([{ force: false }]);
});

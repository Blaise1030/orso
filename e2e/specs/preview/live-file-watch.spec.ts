import { writeFileSync } from "node:fs";
import path from "node:path";

import { api } from "../../fixtures/daemon";
import { expect, test } from "../../fixtures/orso";

// The daemon watches only the project a page has open; that page's watch is what makes a file
// written outside orso (an agent, an editor, git) show up without a reload.
test("a file written outside orso appears in the open project's file tree", async ({ page, orso }) => {
  const { origin, token, projectId, projectDir } = orso;
  await api(origin, token, "PUT", "/api/setup/features", { enabled: ["code"] });
  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/p/${projectId}`);
  await page.getByTestId("workspace-tab-code").click();
  const tree = page.getByTestId("project-files-tree");
  await expect(tree.locator('[data-item-path="package.json"]')).toBeVisible({ timeout: 60_000 });

  writeFileSync(path.join(projectDir, "made-outside-orso.md"), "# hello\n");

  await expect(tree.locator('[data-item-path="made-outside-orso.md"]')).toBeVisible({ timeout: 10_000 });
});

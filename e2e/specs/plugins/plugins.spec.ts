import fs from "node:fs";
import path from "node:path";

import { startorso } from "../../fixtures/daemon";
import { expect, test as base } from "../../fixtures/orso";
import { startPluginsCatalogStub } from "../../fixtures/pluginsCatalogStub";

// The daemon reads the catalog from a local signed stub instead of the live service.
const test = base.extend({
  orso: async ({}, use) => {
    const stub = await startPluginsCatalogStub();
    const env = await startorso({ env: stub.env });
    await use(env);
    await env.stop();
    await stub.close();
  },
});

test("connect a partner plugin from the Plugins tab", async ({ page, orso }) => {
  const { origin, token, projectId, projectDir } = orso;

  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/p/${projectId}`);
  await page.getByTestId("workspace-tab-plugins").click();

  const card = page.getByTestId("plugin-card-resend");
  await expect(card).toBeVisible();
  await expect(card).toContainText("Partner");

  await card.getByRole("button", { name: "Connect" }).click();
  const dialog = page.getByRole("dialog");
  await expect(dialog.getByRole("button", { name: "Sign up with Resend" })).toBeVisible();
  await dialog.getByRole("button", { name: "I already have an account" }).click();
  await dialog.getByRole("button", { name: "Connect", exact: true }).click();

  await expect(page.getByText("Connected — applies to new chats")).toBeVisible();
  const skill = path.join(projectDir, ".agents/skills/resend/SKILL.md");
  await expect.poll(() => fs.existsSync(skill)).toBe(true);
});

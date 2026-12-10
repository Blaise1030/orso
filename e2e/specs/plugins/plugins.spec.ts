import fs from "node:fs";
import os from "node:os";
import path from "node:path";

import { api, startorso } from "../../fixtures/daemon";
import { expect, test as base } from "../../fixtures/orso";
import { startPluginsCatalogStub } from "../../fixtures/pluginsCatalogStub";

// The daemon reads the catalog from a local signed stub instead of the live service.
const test = base.extend({
  orso: async ({}, use) => {
    const stub = await startPluginsCatalogStub();
    // Install records live in the runtime dir; keep them out of the user's real one. Its parent
    // holds the app-wide prefs (the Plugins switch among them), so it gets a folder of its own too.
    const root = fs.mkdtempSync(path.join(os.tmpdir(), "orso-e2e-runtime-"));
    const runtime = path.join(root, "runtimes");
    const env = await startorso({ env: { ...stub.env, ORSO_RUNTIME_DIR: runtime } });
    await use(env);
    await env.stop();
    await stub.close();
    fs.rmSync(root, { recursive: true, force: true });
  },
});

test("connect a partner plugin from the Plugins tab", async ({ page, orso }) => {
  const { origin, token, projectId, projectDir } = orso;

  // Plugins is an experimental feature, off by default (see settings/plugins-flag.spec.ts).
  await api(origin, token, "PUT", "/api/setup/features", { enabled: ["plugins"] });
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
  await expect(dialog.getByRole("button", { name: "Sign up with Resend" })).toHaveCount(0);
  await dialog.getByRole("button", { name: "Connect", exact: true }).click();

  // Toasts render in Nuxt UI's (reka-ui) toaster, a region labelled "Notifications (F8)".
  await expect(page.getByRole("region", { name: /Notifications/ })).toContainText("Connected — applies to new chats");
  const skill = path.join(projectDir, ".agents/skills/resend/SKILL.md");
  await expect.poll(() => fs.existsSync(skill)).toBe(true);
});

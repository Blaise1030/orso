/** The project window: tabs, preview, design, settings, plugins and the assistant. */
import fs from "node:fs";
import path from "node:path";

import { api, startChange } from "../fixtures/daemon";
import { startPluginsCatalogStub } from "../fixtures/pluginsCatalogStub";
import { clear, git, parts, previewShows, publish, shot, startStage, test, write } from "./stage";

test("tabs and preview", async ({ stage: { page, open, env } }) => {
  const { part, done } = parts(page);
  await startChange(env, "Shorter headline");
  await open();
  await previewShows(page);
  await part("preview", () => shot(page, "tour-of-the-workspace/preview-tab"));
  await part("tabs", async () => {
    await page.getByTestId("rail-tabs").click();
    await page.getByRole("menu").waitFor();
    await shot(page, "tour-of-the-workspace/tabs-menu", { of: [page.getByTestId("rail-tabs"), page.getByRole("menu")], pad: 30 });
    await page.keyboard.press("Escape");
  });
  await part("feedback", () => shot(page, "report-a-problem/send-feedback", { of: page.getByTestId("feedback-button"), pad: 120, mark: page.getByTestId("feedback-button") }));
  await part("picker", async () => {
    await page.getByTestId("element-picker").click();
    const title = page.frameLocator('[data-testid="preview-frame"]').locator("h1").first();
    await title.hover();
    await page.waitForTimeout(500);
    await shot(page, "preview-not-loading/pick-an-element");
    await title.click();
    await page.getByTestId("chat-input").click();
    await page.keyboard.press("End");
    await page.keyboard.type(" make this headline shorter");
    await shot(page, "write-good-requests/pick-an-element");
  });
  await part("design", async () => {
    await open("design");
    await page.getByTestId("design-fields").waitFor();
    await clear(page);
    await shot(page, "change-colours-and-fonts/design-tab");
  });
  done();
});

test("assistant", async ({ stage: { page, env, open } }) => {
  const { part, done } = parts(page);
  await page.addInitScript(() => localStorage.setItem("orso.chat.panelLayout", "sidebar"));
  await startChange(env, "Shorter headline");
  await open();
  await previewShows(page);
  const chat = page.getByTestId("chat-panel");
  const ask = async (text: string) => {
    await page.getByTestId("chat-input").click();
    await page.keyboard.type(text);
    await page.keyboard.press("Enter");
  };
  await part("docked", () => shot(page, "tour-of-the-workspace/assistant-docked"));
  await part("edit", async () => {
    await ask("Make the home page headline shorter and friendlier");
    await chat.getByText("Check it in the preview").waitFor();
    await page.getByTestId("checkpoint").first().waitFor();
    await page.waitForTimeout(1500);
    // The staged site has no hot reload.
    await page.getByTestId("preview-frame").evaluate((frame: HTMLIFrameElement) => (frame.src = frame.src));
    await previewShows(page, "Walk further");
    await shot(page, "review-agent-changes/check-the-preview");
    await shot(page, "review-agent-changes/checkpoint", { of: chat, pad: 0, mark: page.getByTestId("checkpoint").first().getByRole("button", { name: "Restore" }) });
    await shot(page, "history-and-restoring/restore-a-checkpoint", { of: page.getByTestId("checkpoint").first(), pad: 60, mark: page.getByTestId("checkpoint").first().getByRole("button", { name: "Restore" }) });
  });
  await part("model picker", async () => {
    await page.getByTestId("chat-agent").click();
    await page.waitForTimeout(800);
    await shot(page, "choose-an-assistant/switch-providers", { of: [page.getByTestId("chat-composer"), page.getByTestId("chat-model-picker-panel").or(page.getByRole("menu")).first()], pad: 20 });
    await page.keyboard.press("Escape");
  });
  await part("question", async () => {
    await ask("Add a testimonials section with three quotes");
    await page.getByTestId("chat-question").waitFor();
    await shot(page, "write-good-requests/a-question", { of: page.getByTestId("chat-question"), pad: 30 });
  });
  done();
});

test("floating assistant", async ({ stage: { page, open } }) => {
  await open();
  await previewShows(page);
  await shot(page, "choose-an-assistant/message-box", { of: page.getByTestId("agent-floating-panel").or(page.getByTestId("agent-panel")).first(), pad: 40 });
});

test("project settings", async ({ stage: { page, env, open } }) => {
  const { part, done } = parts(page);
  await startChange(env, "Settings");
  await open("settings");
  await page.getByTestId("settings-form").waitFor();
  await clear(page);
  await part("form", () => shot(page, "configure-orso-yml/settings-tab"));
  await part("overview", async () => {
    await page.getByText("YAML", { exact: true }).click();
    await page.waitForTimeout(1200);
    await shot(page, "orso-yml-overview/edit-the-file");
  });
  await part("structure", async () => {
    await open("settings");
    await page.getByTestId("settings-form").waitFor();
    await clear(page);
    const row = page.getByTestId("settings-form").getByText("journal", { exact: true });
    await row.click();
    await row.evaluate((el) => el.scrollIntoView({ block: "start" }));
    await page.mouse.move(640, 400);
    await page.waitForTimeout(600);
    await shot(page, "define-content-structures/edit-in-settings");
  });
  done();
});

test("a site without settings, a broken page and a crash", async ({ stage: { page, env, open } }) => {
  const { part, done } = parts(page);
  await part("problem", async () => {
    const yml = fs.readFileSync(path.join(env.projectDir, "orso.yml"), "utf8");
    publish(env, { "orso.yml": `dev: npm start\n${yml}` });
    await open("settings");
    await page.getByTestId("settings-panel").waitFor();
    await clear(page);
    await page.waitForTimeout(1500);
    await shot(page, "orso-yml-project/when-something-is-wrong");
    publish(env, { "orso.yml": yml });
  });
  await part("crash", async () => {
    publish(env, { "serve.mjs": 'console.error("Error: Cannot find package \\"astro\\"");\nprocess.exit(1);\n' });
    await api(env.origin, env.token, "POST", `/api/projects/${env.projectId}/devserver/restart`);
    await open();
    await page.getByTestId("fix-crash").waitFor({ timeout: 60_000 });
    await shot(page, "preview-not-loading/preview-stopped");
  });
  await part("setup", async () => {
    const site = path.join(env.tmp, "harbour-cafe");
    write(site, { "package.json": "{}\n" });
    git(site, "init", "-q", "-b", "main");
    git(site, "add", "-A");
    git(site, "commit", "-qm", "site");
    await api(env.origin, env.token, "POST", "/api/projects/open", { path: site });
    await page.goto(`${env.origin}/p/harbour-cafe/preview`);
    await page.getByTestId("project-setup-prompt").waitFor();
    await shot(page, "open-a-project/set-up-this-project", { of: page.getByTestId("project-setup-prompt").locator("> *").first(), pad: 60 });
  });
  done();
});

test("plugins", async ({ page }) => {
  const catalog = await startPluginsCatalogStub();
  const env = await startStage({ env: catalog.env });
  const { part, done } = parts(page);
  try {
    await page.addInitScript(() => {
      localStorage.setItem("cms:setup-dismissed", "1");
      localStorage.setItem("orso.tour.modes", "done");
    });
    await page.goto(`${env.origin}/?t=${env.token}`);
    await part("turn on", async () => {
      await page.goto(`${env.origin}/settings?tab=experimental`);
      await page.getByTestId("experimental-plugins").click();
      await page.waitForTimeout(600);
      await shot(page, "plugins/turn-on-plugins", { of: page.getByTestId("experimental-settings"), pad: 40 });
    });
    await part("connect", async () => {
      await api(env.origin, env.token, "PUT", "/api/setup/features", { enabled: ["plugins"] });
      await page.goto(`${env.origin}/p/${env.projectId}/plugins`);
      const card = page.getByTestId("plugin-card-resend");
      await card.waitFor();
      await clear(page);
      await shot(page, "plugins/connect-a-plugin", { of: card, pad: 40 });
      await card.getByRole("button", { name: "Connect" }).click();
      const dialog = page.getByRole("dialog");
      await dialog.getByRole("button", { name: "I already have an account" }).click();
      await dialog.getByRole("button", { name: "Connect", exact: true }).click();
      await card.getByRole("button", { name: "Disconnect" }).click();
      await shot(page, "plugins/disconnect-a-plugin", { of: page.getByRole("dialog") });
    });
    done();
  } finally {
    await env.stop();
    await catalog.close();
  }
});

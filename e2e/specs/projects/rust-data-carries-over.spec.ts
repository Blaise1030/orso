// Issue #366 (F2.3 in docs/specs/2026-12-15-remove-rust.md): someone updating from the Rust daemon keeps their data. The Go daemon starts
// on files the Rust daemon wrote (e2e/fixtures/rust-written, captured once from a real Rust run:
// two cloned projects, a GitHub sign-in against the stub with its fake token, one chat turn,
// and app prefs saved through the API) and shows the same things, with no setup wizard. The
// project folders are kept without their `.git` (git can't commit a nested repo).
import path from "node:path";

import { expect, test } from "@playwright/test";

import { api, repoRoot, startorso, type orsoEnv } from "../../fixtures/daemon";

let orso: orsoEnv;
test.beforeEach(async () => {
  orso = await startorso({ data: path.join(repoRoot(), "e2e/fixtures/rust-written") });
});
test.afterEach(async ({ page }) => {
  // Close the page's open streams first, or the daemon waits on them when it stops.
  await page.close();
  await orso.stop();
});

test("projects, GitHub account, chat history and rail order carry over from the Rust daemon", async ({ page }) => {
  // Nothing in localStorage but the chat layout: the dismissal must come from setup-dismissed.
  await page.addInitScript(() => localStorage.setItem("orso.chat.panelLayout", "sidebar"));
  // The Code tab is off until turned on in Settings, and the saved order puts it first.
  await api(orso.origin, orso.token, "PUT", "/api/setup/features", { enabled: ["code"] });
  await page.goto(`${orso.origin}/?t=${orso.token}`);
  await expect(page.getByTestId("project-grid")).toBeVisible({ timeout: 60_000 });
  await expect(page.getByTestId("setup-check")).toHaveCount(0);
  // The app copies the daemon's dismissal into localStorage when it reads it.
  await expect.poll(() => page.evaluate(() => localStorage.getItem("cms:setup-dismissed"))).toBe("1");
  await expect(page.getByRole("link", { name: "Open site", exact: true })).toBeVisible();
  await expect(page.getByRole("link", { name: "Open Second site", exact: true })).toBeVisible();
  // Signed in from github.json's token (the stub answers as Ada too; the Go test checks the record).
  await expect(page.getByTestId("github-account")).toHaveAttribute("title", "Ada Lovelace");

  // rail-order.json puts Code first (the default is Preview), so opening a project lands there.
  await page.getByRole("link", { name: "Open site", exact: true }).click();
  await expect(page).toHaveURL(/\/p\/site\/code/, { timeout: 60_000 });

  // The chat from sessions.json, with the turn from its transcript.
  const toggle = page.getByTestId("chat-toggle");
  await expect(toggle).toBeVisible({ timeout: 60_000 });
  if ((await toggle.getAttribute("aria-label")) === "Show chat") await toggle.click();
  await page.getByTestId("chat-history-toggle").click();
  await expect(page.getByTestId("chat-history-item")).toHaveCount(1);
  await page.getByTestId("chat-history-item").filter({ hasText: "edit the notes" }).click();
  await expect(page.getByTestId("chat-panel")).toContainText("Updated the notes.");
});

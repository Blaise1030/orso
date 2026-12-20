import type { Page } from "@playwright/test";

import { startorso } from "../../fixtures/daemon";
import { expect, test } from "../../fixtures/orso";

/**
 * GitHub App sign-in, slice 2 (docs/specs/2026-12-20-github-app-signin.md, F1.4 to F1.7): the
 * repository list links to GitHub to choose which repositories orso's app can use, and reloads
 * when the window gets focus back.
 */

async function openRepoList(page: Page, origin: string, token: string) {
  await page.goto(`${origin}/?t=${token}`);
  await page.getByRole("button", { name: "Clone…" }).click();
  return page.getByTestId("repo-browser");
}

// F1.4, F1.5, F1.7
test("with an app slug, an empty list links to choosing repositories, and focus reloads it", async ({ page }) => {
  // startorso signs in through the stub's device flow, so the session is orso's own.
  const orso = await startorso({ env: { ORSO_GITHUB_APP_SLUG: "projectorso" } });
  try {
    const url = `${orso.github.baseUrl}/apps/projectorso/installations/new`;
    orso.github.setRepos([]);

    const browser = await openRepoList(page, orso.origin, orso.token);
    await expect(browser).toContainText("orso can't see any repositories yet");
    await expect(browser.getByRole("link", { name: "Choose repositories on GitHub" })).toHaveAttribute("href", url);

    // Access granted on GitHub; coming back to the window shows it.
    orso.github.setRepos(["acme/blog"]);
    await page.evaluate(() => {
      window.dispatchEvent(new Event("blur"));
      window.dispatchEvent(new Event("focus"));
    });
    await expect(browser.getByTestId("repo-item")).toContainText("acme/blog");
    await expect(browser.getByRole("link", { name: "Manage repository access" })).toHaveAttribute("href", url);
    await expect(browser.getByRole("link", { name: "Choose repositories on GitHub" })).toHaveCount(0);
  } finally {
    await orso.stop();
  }
});

// F1.6
test("without an app slug, an empty list asks whoever set up GitHub access, with no link", async ({ orso, page }) => {
  orso.github.setRepos([]);

  const browser = await openRepoList(page, orso.origin, orso.token);
  await expect(browser).toContainText("No repositories yet. Ask whoever set up orso's GitHub access to add some.");
  await expect(browser.getByRole("link")).toHaveCount(0);
});

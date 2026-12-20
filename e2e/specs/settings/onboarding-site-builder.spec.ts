// Onboarding step 2 on a Mac with no developer tools (issue #296, spec F1.2–F1.6): the Site
// builder card covers Node and orso's own git, with one size and one progress bar, and the
// GitHub step (step 1 since #388) no longer asks for Apple's developer tools.
import { expect, test } from "@playwright/test";

import { api, startorso, type orsoEnv } from "../../fixtures/daemon";

// git starts downloading when the daemon starts and is served slowly, so it is still running
// when the user clicks Download; Node is quicker, so it is ready well before git.
const GIT_SERVE_MS = 20_000;
const NODE_SERVE_MS = 3_000;

type Phase = { phase: string; progress?: number | null } | null;

async function runtimes(orso: orsoEnv): Promise<{ node: Phase; git: Phase }> {
  const res = await api(orso.origin, orso.token, "GET", "/api/setup/runtimes");
  return (await res.json()) as { node: Phase; git: Phase };
}

let orso: orsoEnv;
test.beforeEach(async () => {
  orso = await startorso({ setup: { gitServeMs: GIT_SERVE_MS, nodeServeMs: NODE_SERVE_MS } });
});
test.afterEach(async () => {
  await orso.stop();
});

test("the Site builder card downloads Node and git as one, and the GitHub step has no Git step", async ({ page }) => {
  const posts: string[] = [];
  page.on("request", (req) => {
    if (req.method() === "POST" && req.url().includes("/api/setup/runtimes/")) {
      posts.push(new URL(req.url()).pathname);
    }
  });

  await page.goto(`${orso.origin}/?t=${orso.token}`);

  // F1.6: step 1, GitHub, has no Git row and no xcode-select command, with the GitHub sign-in showing.
  const github = page.getByTestId("onboarding-step-github");
  await expect(github).toHaveAttribute("data-active", "true");
  await expect(page.getByTestId("onboarding-github-sign-in")).toBeVisible();
  // orso signs in to GitHub itself (it has a client ID), so there is no GitHub tools row either.
  await expect(page.getByTestId("onboarding-github-tools")).toHaveCount(0);
  await expect(page.getByTestId("onboarding-git")).toHaveCount(0);
  await expect(page.getByTestId("github-guide-git")).toHaveCount(0);
  await expect(github).not.toContainText("xcode-select");
  await expect(github).not.toContainText("Install Git");
  await page.getByTestId("onboarding-github-sign-in-button").click();

  const step = page.getByTestId("onboarding-step-site");
  await expect(step).toHaveAttribute("data-active", "true");

  // Precondition: both are missing, and git's startup download is running.
  await expect.poll(async () => (await runtimes(orso)).git?.phase).toBe("downloading");
  expect((await runtimes(orso)).node?.phase).toBe("notDownloaded");

  // F1.2: one size, Node's and git's added up (the fake archives are a few hundred KB).
  const sizes = orso.git.sizes;
  const kb = Math.round((sizes.git + (sizes.node ?? 0)) / 1024);
  await expect(page.getByTestId("onboarding-site-size")).toHaveText(`About ${kb} KB`);

  // F1.3: Download starts Node and joins git's running download; one bar, no error.
  const primary = page.getByTestId("onboarding-site-primary");
  await expect(primary).toHaveText("Download");
  await primary.click();
  await expect(page.getByTestId("onboarding-site-progress")).toHaveCount(1);
  await expect(primary).toHaveText("Cancel");
  expect(posts).toContain("/api/setup/runtimes/node/download");
  await expect(page.getByTestId("onboarding-site-error")).toHaveCount(0);
  // The bar moves part of the way, not straight from 0 to done.
  await expect(page.getByTestId("onboarding-site-progress")).toHaveText(/^\s*([1-9]|[1-9]\d)%\s*$/, {
    timeout: 30_000,
  });

  // Node is in while git still downloads: the card isn't Ready yet, and the bar is still there.
  await expect.poll(async () => (await runtimes(orso)).node?.phase, { timeout: 30_000 }).toBe("ready");
  expect((await runtimes(orso)).git?.phase).toBe("downloading");
  await expect(page.getByTestId("onboarding-site-progress")).toHaveCount(1);
  // The bar covers both: with Node done it is at least Node's share, and below 100%.
  const nodeShare = Math.floor(((sizes.node ?? 0) / (sizes.git + (sizes.node ?? 0))) * 100);
  const shown = Number((await page.getByTestId("onboarding-site-progress").innerText()).replace(/\D/g, ""));
  expect(shown).toBeGreaterThanOrEqual(nodeShare);
  expect(shown).toBeLessThan(100);
  await expect(page.getByTestId("onboarding-site-ready")).toHaveCount(0);
  await expect(page.getByTestId("onboarding-next")).toBeDisabled();

  // Ready only once git is in too; then the form moves on to the assistant, step 3, by itself.
  await expect(page.getByTestId("onboarding-step-assistant")).toHaveAttribute("data-active", "true", { timeout: 60_000 });
  expect((await runtimes(orso)).git?.phase).toBe("ready");
  // Back on step 2, the card says Ready, with no bar and no error.
  await page.getByTestId("onboarding-dot-2").click();
  await expect(page.getByTestId("onboarding-site-ready")).toBeVisible();
  await expect(page.getByTestId("onboarding-site-progress")).toHaveCount(0);
  await expect(page.getByTestId("onboarding-site-error")).toHaveCount(0);
});

import { expect, test } from "../../fixtures/orso";

test("the notice restarts into a ready update, and offers the download when it can't be installed", async ({ page, orso }) => {
  // The Mac app marks its page in the HTML (wails/daemon.go), so before the app's scripts run.
  await page.addInitScript(() =>
    document.addEventListener("readystatechange", () => {
      document.documentElement.dataset.desktop = "macos";
    }),
  );
  let state = "ready";
  await page.route("**/api/updates", (route) =>
    route.fulfill({
      json: { state, version: "99.0.0", notesUrl: "https://github.com/Blaise1030/orso/releases/tag/v99.0.0" },
    }),
  );
  const restarts: unknown[] = [];
  let answer!: () => void;
  const answered = new Promise<void>((resolve) => (answer = resolve));
  await page.route("**/api/updates/restart", async (route) => {
    restarts.push(route.request().postDataJSON());
    await answered;
    state = "manual";
    await route.fulfill({
      status: 409,
      json: { error: { code: "CONFLICT", message: "no update is ready to install", reason: "not_ready" } },
    });
  });

  await page.goto(`${orso.origin}/?t=${orso.token}`);
  const notice = page.getByRole("status").filter({ hasText: "Orso v99.0.0 is ready" });
  await expect(notice).toBeVisible();
  await expect(notice.getByRole("link", { name: "What's new" })).toHaveAttribute(
    "href",
    "https://github.com/Blaise1030/orso/releases/tag/v99.0.0",
  );

  const restart = page.getByRole("button", { name: "Restart to update" });
  await restart.click();
  await expect(restart).toBeDisabled();
  // Disabled: a second press does nothing, even a forced one.
  await restart.click({ force: true });
  await expect.poll(() => restarts).toEqual([{ force: false }]);

  // The daemon checked the copy again and refused it.
  answer();
  await expect(page.getByRole("button", { name: "Download update" })).toBeVisible();
  await expect(restart).toHaveCount(0);
  expect(restarts).toHaveLength(1);
});

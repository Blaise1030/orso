import { expect, test } from "../../fixtures/orso";

test("after a failed update, the notice says so and links the download", async ({ page, orso }) => {
  // The Mac app marks its page in the HTML (wails/daemon.go), so before the app's scripts run.
  await page.addInitScript(() =>
    document.addEventListener("readystatechange", () => {
      document.documentElement.dataset.desktop = "macos";
      document.documentElement.dataset.desktopArch = "aarch64";
    }),
  );
  await page.route("**/api/updates", (route) => route.fulfill({ json: { state: "swap_failed", version: "99.0.0" } }));
  await page.context().route("https://github.com/**", (route) => route.fulfill({ body: "dmg" }));

  await page.goto(`${orso.origin}/?t=${orso.token}`);
  const notice = page.getByTestId("update-notice");
  await expect(notice).toContainText("Orso couldn't update itself to v99.0.0");
  await expect(notice.getByRole("button", { name: "Restart to update" })).toHaveCount(0);
  const popup = page.waitForEvent("popup");
  await notice.getByRole("button", { name: "Download update" }).click();
  expect((await popup).url()).toBe(
    "https://github.com/Blaise1030/orso/releases/latest/download/orso-aarch64-apple-darwin.dmg",
  );
});

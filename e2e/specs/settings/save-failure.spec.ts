import { startChange } from "../../fixtures/daemon";
import { expect, test } from "../../fixtures/orso";

test("a settings save that fails shows an error toast, keeps the edit, and the next save closes the toast", async ({
  page,
  orso,
}) => {
  const { origin, token, projectId } = orso;

  // Fail the first save only; the retry goes through.
  let failSave = true;
  await page.route("**/api/settings", (route) =>
    route.request().method() === "PUT" && failSave
      ? route.fulfill({ status: 500, json: { error: { code: "EIO", message: "writing orso.yml failed: disk full" } } })
      : route.continue(),
  );

  // Settings can't be saved on main: work on a task, as a designer would.
  await page.goto(`${origin}/?t=${token}`);
  await startChange(orso, "Tune the install command");
  await page.goto(`${origin}/p/${projectId}/settings`);

  const install = page.getByTestId("setting-install").locator("input");
  await install.fill("npm install --no-audit");
  await page.getByTestId("settings-save").click();

  // Toasts render in Nuxt UI's (reka-ui) toaster, a region labelled "Notifications (F8)".
  const toasts = page.getByRole("region", { name: /Notifications/ });
  await expect(toasts).toContainText("Couldn't save settings");
  await expect(toasts).toContainText("writing orso.yml failed: disk full");
  // No inline error line, and the form still holds the unsaved edit.
  await expect(page.getByTestId("settings-error")).toHaveCount(0);
  await expect(install).toHaveValue("npm install --no-audit");

  failSave = false;
  await page.getByTestId("settings-save").click();
  await expect(toasts).not.toContainText("Couldn't save settings");
  await expect(page.getByTestId("settings-save")).toBeDisabled();
  await expect(install).toHaveValue("npm install --no-audit");
});

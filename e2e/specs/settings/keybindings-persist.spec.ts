import { api } from "../../fixtures/daemon";
import { expect, notifications, test } from "../../fixtures/orso";

// ControlOrMeta is Playwright's "Mod": ⌘ on a Mac, Ctrl elsewhere, as the app reads it.
const KEY = "orso.keybindings";

test("a rebound key is still there after a relaunch, when local storage starts empty", async ({ page, orso }) => {
  const { origin, token, projectId } = orso;
  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/settings?tab=keybindings`);
  await page.getByTestId("keybinding-change-newTask").click();
  await page.keyboard.press("ControlOrMeta+Shift+k");
  await expect(page.getByTestId("keybinding-binding-newTask")).toHaveText(/K$/);

  // The daemon keeps it, which is what a relaunch (a new port, so a new origin) reads back.
  await expect
    .poll(async () => (await (await api(origin, token, "GET", "/api/setup/keybindings")).json()).overrides)
    .toEqual({ newTask: "Mod+Shift+K" });

  // A new origin: no local storage. Reload and wait until the app has taken the daemon's copy.
  await page.evaluate(() => localStorage.clear());
  await page.goto(`${origin}/p/${projectId}/preview`);
  await expect(page.getByTestId("project-rail")).toBeVisible({ timeout: 60_000 });
  await expect
    .poll(() => page.evaluate((key) => JSON.parse(localStorage.getItem(key) ?? "null"), KEY))
    .toEqual({ newTask: "Mod+Shift+K" });

  // The rebound key works and the old one doesn't: the app leaves the old key uncancelled, as a
  // listener after its own sees, and takes the new one.
  await page.evaluate(() => {
    const w = window as unknown as { __seen: boolean[] };
    w.__seen = [];
    window.addEventListener("keydown", (e) => {
      if (e.key === "n") w.__seen.push(e.defaultPrevented);
    });
  });
  await page.keyboard.press("ControlOrMeta+n");
  expect(await page.evaluate(() => (window as unknown as { __seen: boolean[] }).__seen)).toEqual([false]);
  await expect(page.getByTestId("active-change")).toHaveText("main");
  await page.keyboard.press("ControlOrMeta+Shift+k");
  await expect(page.getByTestId("active-change")).toHaveText("New draft", { timeout: 30_000 });
});

test("a save the daemon refuses shows an error toast, and the next save that goes through closes it", async ({
  page,
  orso,
}) => {
  const { origin, token, projectId } = orso;
  let failSave = true;
  await page.route("**/api/setup/keybindings", (route) =>
    route.request().method() === "PUT" && failSave
      ? route.fulfill({ status: 500, json: { error: { code: "IO", message: "disk full" } } })
      : route.continue(),
  );

  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/settings?tab=keybindings`);
  await page.getByTestId("keybinding-change-newTask").click();
  await page.keyboard.press("ControlOrMeta+Shift+k");

  await expect(notifications(page)).toContainText("Couldn't save keybindings");
  // Nothing reached the daemon, but the binding is kept here.
  await expect(page.getByTestId("keybinding-binding-newTask")).toHaveText(/K$/);
  expect((await (await api(origin, token, "GET", "/api/setup/keybindings")).json()).overrides).toBeNull();

  failSave = false;
  await page.getByTestId("keybinding-change-chat").click();
  await page.keyboard.press("ControlOrMeta+Shift+j");
  await expect(notifications(page)).not.toContainText("Couldn't save keybindings");
  await expect
    .poll(async () => (await (await api(origin, token, "GET", "/api/setup/keybindings")).json()).overrides)
    .toEqual({ newTask: "Mod+Shift+K", chat: "Mod+Shift+J" });

  // The key from the failed save works.
  await page.goto(`${origin}/p/${projectId}/preview`);
  await expect(page.getByTestId("project-rail")).toBeVisible({ timeout: 60_000 });
  await page.keyboard.press("ControlOrMeta+Shift+k");
  await expect(page.getByTestId("active-change")).toHaveText("New draft", { timeout: 30_000 });
});

test("a daemon that answers an error leaves this browser's own bindings alone, with no toast", async ({ page, orso }) => {
  const { origin, token, projectId } = orso;
  await page.route("**/api/setup/keybindings", (route) =>
    route.fulfill({ status: 500, json: { error: { code: "IO", message: "disk error" } } }),
  );
  await page.addInitScript((key) => {
    // A designer who rebound New draft here before the daemon went wrong.
    if (!localStorage.getItem(key)) localStorage.setItem(key, JSON.stringify({ newTask: "Mod+Shift+K" }));
  }, KEY);

  const refused = page.waitForResponse((r) => r.url().includes("/api/setup/keybindings") && r.status() === 500);
  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/p/${projectId}/preview`);
  await expect(page.getByTestId("project-rail")).toBeVisible({ timeout: 60_000 });
  await refused;

  await page.keyboard.press("ControlOrMeta+Shift+k");
  await expect(page.getByTestId("active-change")).toHaveText("New draft", { timeout: 30_000 });
  // Failing to load is not failing to save: nothing to report.
  await expect(page.getByText("Couldn't save keybindings")).toHaveCount(0);
});

import { api, startChange } from "../../fixtures/daemon";
import { expect, test } from "../../fixtures/orso";

// The workspace stays cheap to use: menus don't restyle the whole page, modules survive a
// tab switch, and the chat's edge fade doesn't repaint the transcript on every scroll frame.
test("menus, module switches and chat scrolling avoid whole-page work", async ({ page, orso }) => {
  const { origin, token, projectId } = orso;
  // The Code tab is off until turned on in Settings.
  await api(origin, token, "PUT", "/api/setup/features", { enabled: ["code"] });
  await page.goto(`${origin}/?t=${token}`);
  await page.goto(`${origin}/p/${projectId}`);
  await expect(page.getByTestId("preview-panel")).toBeVisible({ timeout: 60_000 });

  await startChange(orso, "New post: Launch week");
  await page.reload();
  await expect(page.getByTestId("active-change")).toHaveText("Launch week");

  // One chat turn with the fixture agent: it fills the transcript and edits a file.
  const chat = page.getByTestId("chat-panel");
  await page.getByTestId("chat-agent").click();
  await page.locator("[data-testid='chat-model-item'][data-provider='cursor']").first().click();
  await page.getByTestId("chat-input").fill("hello");
  await page.getByTestId("chat-send").click();
  await expect(chat.getByText("Saved 1 file")).toBeVisible({ timeout: 60_000 });

  // The task status menu opens without locking the page underneath it.
  await page.getByTestId("task-status").click();
  await expect(page.getByRole("menu")).toBeVisible();
  const body = await page.evaluate(() => ({
    pointerEvents: document.body.style.pointerEvents,
    overflow: getComputedStyle(document.body).overflow,
  }));
  expect(body.pointerEvents).not.toBe("none");
  expect(body.overflow).not.toBe("hidden");
  await page.keyboard.press("Escape");

  // The chat's edge fade is not a scroll-driven mask.
  const viewport = page.getByTestId("chat-viewport");
  await expect(viewport).toBeVisible();
  const fade = await viewport.evaluate((el) => {
    const s = getComputedStyle(el);
    return { mask: s.maskImage || s.webkitMaskImage, animation: s.animationName };
  });
  expect(fade.mask).toBe("none");
  expect(fade.animation).toBe("none");

  // Leaving the Changes page and coming back keeps it mounted and does not refetch the diff.
  let diffRequests = 0;
  page.on("request", (r) => {
    if (r.url().includes("/api/branch-diff")) diffRequests++;
  });
  await page.goto(`${origin}/p/${projectId}/changes`);
  const changes = page.getByTestId("changes-page");
  await expect(changes).toBeVisible({ timeout: 30_000 });
  await expect(page.getByTestId("changes-file").first()).toBeVisible();
  await changes.evaluate((el) => el.setAttribute("data-e2e-marker", "kept"));
  const before = diffRequests;

  await page.getByTestId("workspace-tab-code").click();
  await expect(changes).toBeHidden();
  await page.goBack();
  await expect(changes).toBeVisible();
  await expect(changes).toHaveAttribute("data-e2e-marker", "kept");
  // A refetch would start on activation; give one the time to show up before checking for it.
  await page.waitForTimeout(1_000);
  expect(diffRequests).toBe(before);
});

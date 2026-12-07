import fs from "node:fs";
import path from "node:path";

import type { Page } from "@playwright/test";

import { api, startChange } from "../../fixtures/daemon";
import { expect, test } from "../../fixtures/orso";

/** Open the project's preview on the canvas, with the chat on the fake `cursor` assistant. */
async function openCanvas(page: Page, orso: { origin: string; token: string }, projectId: string) {
  await page.addInitScript(() => {
    localStorage.setItem("orso.preview.canvas", "true");
    localStorage.setItem("orso.chat.provider", "cursor");
  });
  await page.goto(`${orso.origin}/?t=${orso.token}`);
  await startChange({ ...orso, projectId }, "Canvas comments");
  await page.goto(`${orso.origin}/p/${projectId}`);
  await page.getByTestId("workspace-tab-preview").click();
  await expect(page.getByTestId("preview-board")).toBeVisible({ timeout: 60_000 });
}

const frame = (page: Page, device: string) => page.frameLocator(`[data-testid='board-iframe-${device}']`);
/** The pins the bridge drew inside a frame. */
const pinsIn = (page: Page, device: string) => frame(page, device).locator("#__orso-pins button");

/** Keys go to the app, not to a frame or the chat box: press them with the board focused. */
async function pressOnBoard(page: Page, key: string) {
  await page.getByTestId("preview-board").focus();
  await page.keyboard.press(key);
}

test("leave a comment on the canvas: pin, new chat session, tool off", async ({ page, orso, templateProject }) => {
  // A designer's monitor. The composer stays one size on screen whatever the zoom, so in a small window
  // (the board fits at ~25%) it is wider than half the Desktop frame, opens flipped up over the heading
  // and takes the heading click below; at ~70% it opens below the link and the heading stays clickable.
  await page.setViewportSize({ width: 2560, height: 1440 });
  await openCanvas(page, orso, templateProject.id);
  await expect(frame(page, "desktop").locator("#main h1")).toBeVisible({ timeout: 120_000 });

  await pressOnBoard(page, "c");
  await expect(page.getByTestId("board-comment")).toHaveAttribute("aria-pressed", "true");

  // A link on the Desktop frame, which was never clicked into: the click opens a composer, and
  // the page neither follows the link nor navigates.
  await frame(page, "desktop").locator("#main a.button").click();
  const composer = page.getByTestId("comment-composer");
  await expect(composer).toBeVisible({ timeout: 30_000 });
  await expect(page.getByTestId("comment-element")).toContainText("a");
  await expect(page.getByTestId("preview-address")).toHaveValue("/");
  await expect(frame(page, "desktop").locator("#main h1")).toBeVisible();
  // The heading: the (empty) composer moves there.
  await frame(page, "desktop").locator("#main h1").click();
  await expect(page.getByTestId("comment-element")).toContainText("h1");
  await page.getByTestId("comment-text").fill("make this bigger");
  await page.getByTestId("comment-submit").click();

  // Pin 1 sits on the frame, the chat shows a new session whose first message has the note and
  // the selector, and the tool is off.
  await expect(pinsIn(page, "desktop")).toHaveText(["1"], { timeout: 60_000 });
  const chat = page.getByTestId("chat-panel");
  await expect(chat).toContainText("make this bigger", { timeout: 60_000 });
  await expect(chat).toContainText("Selector: #main > section > h1");
  await expect(composer).toBeHidden();
  await expect(page.getByTestId("board-comment")).toHaveAttribute("aria-pressed", "false");

  // Again: a frame that was never clicked takes the click, and Esc leaves no second pin.
  await pressOnBoard(page, "c");
  await expect(page.getByTestId("board-comment")).toHaveAttribute("aria-pressed", "true");
  await frame(page, "tablet").locator("#main h1").click();
  await expect(composer).toBeVisible({ timeout: 30_000 });
  await page.keyboard.press("Escape");
  await expect(composer).toBeHidden();
  await expect(pinsIn(page, "tablet")).toHaveCount(0);

  const res = await api(orso.origin, orso.token, "GET", `/api/projects/${templateProject.id}/pins`);
  const { pins } = (await res.json()) as { pins: { number: number; note: string; sessionId: string }[] };
  expect(pins.map((p) => [p.number, p.note])).toEqual([[1, "make this bigger"]]);
});

test("the composer opened near a frame's right edge stays inside the board and off the next frame", async ({
  page,
  orso,
  templateProject,
}) => {
  await openCanvas(page, orso, templateProject.id);
  await expect(frame(page, "tablet").locator("#main h1")).toBeVisible({ timeout: 120_000 });

  await pressOnBoard(page, "c");
  const tablet = page.getByTestId("board-iframe-tablet");
  const tabletBox = (await tablet.boundingBox())!;
  // 12 screen px from the tablet frame's right edge, where a 288px composer opening at the click would spill onto Mobile.
  await tablet.click({ position: { x: tabletBox.width - 12, y: 60 } });
  const composer = page.getByTestId("comment-composer");
  await expect(composer).toBeVisible({ timeout: 30_000 });

  const box = (await composer.boundingBox())!;
  const board = (await page.getByTestId("preview-board").boundingBox())!;
  const mobile = (await page.getByTestId("board-frame-mobile").boundingBox())!;
  const slack = 1;
  // Fully inside the board's visible area...
  expect(box.x).toBeGreaterThanOrEqual(board.x - slack);
  expect(box.y).toBeGreaterThanOrEqual(board.y - slack);
  expect(box.x + box.width).toBeLessThanOrEqual(board.x + board.width + slack);
  expect(box.y + box.height).toBeLessThanOrEqual(board.y + board.height + slack);
  // ...inside the frame it was opened on, so it doesn't cover the next one.
  expect(box.x).toBeGreaterThanOrEqual(tabletBox.x - slack);
  expect(box.x + box.width).toBeLessThanOrEqual(tabletBox.x + tabletBox.width + slack);
  expect(box.x + box.width).toBeLessThanOrEqual(mobile.x + slack);
  // Nothing from another frame is drawn over its buttons.
  const submit = page.getByTestId("comment-submit");
  const point = await submit.boundingBox();
  const topmost = await page.evaluate(
    ([x, y]) => document.elementFromPoint(x, y)?.closest("[data-testid='comment-composer']") !== null,
    [point!.x + point!.width / 2, point!.y + point!.height / 2],
  );
  expect(topmost).toBe(true);
});

test("a pin that can't be saved keeps the composer open with its text and the error; a retry resumes at the pin", async ({
  page,
  orso,
  templateProject,
}) => {
  // Fail the first pin POST only; the retry goes through.
  let failPin = true;
  await page.route("**/api/projects/*/pins", (route) =>
    route.request().method() === "POST" && failPin
      ? route.fulfill({ status: 500, json: { error: { code: "EIO", message: "saving the pin failed: disk full" } } })
      : route.continue(),
  );
  await openCanvas(page, orso, templateProject.id);
  await expect(frame(page, "desktop").locator("#main h1")).toBeVisible({ timeout: 120_000 });

  // Count what the submit sends to the chat: new sessions and first messages.
  const chatPosts = { created: 0, messages: 0 };
  page.on("request", (req) => {
    if (req.method() !== "POST") return;
    const path = new URL(req.url()).pathname;
    if (/^\/api\/chat\/[^/]+$/.test(path)) chatPosts.created++;
    else if (/^\/api\/chat\/[^/]+\/[^/]+\/message$/.test(path)) chatPosts.messages++;
  });

  await pressOnBoard(page, "c");
  await frame(page, "desktop").locator("#main h1").click();
  await page.getByTestId("comment-text").fill("make this bigger");
  await page.getByTestId("comment-submit").click();

  await expect(page.getByTestId("comment-error")).toContainText("saving the pin failed: disk full", { timeout: 60_000 });
  await expect(page.getByTestId("comment-text")).toHaveValue("make this bigger");
  await expect(pinsIn(page, "desktop")).toHaveCount(0);

  const res = await api(orso.origin, orso.token, "GET", `/api/projects/${templateProject.id}/pins`);
  expect(((await res.json()) as { pins: unknown[] }).pins).toEqual([]);
  expect(chatPosts).toEqual({ created: 1, messages: 1 });

  // The note was delivered, so its text is read-only; Comment retries just the pin save (F1.9).
  await expect(page.getByTestId("comment-text")).toHaveJSProperty("readOnly", true);
  failPin = false;
  await page.getByTestId("comment-submit").click();

  await expect(pinsIn(page, "desktop")).toHaveText(["1"], { timeout: 60_000 });
  await expect(page.getByTestId("chat-panel")).toContainText("make this bigger", { timeout: 60_000 });
  // Still one new session and one first message: the retry reused the session and didn't resend.
  expect(chatPosts).toEqual({ created: 1, messages: 1 });
});

/** Press C, click `target` on the Desktop frame (the heading by default), type `note` and submit; waits for the pin. */
async function leaveComment(page: Page, note: string, pinText: string | string[], target = "#main h1") {
  await pressOnBoard(page, "c");
  await frame(page, "desktop").locator(target).click();
  await page.getByTestId("comment-text").fill(note);
  await page.getByTestId("comment-submit").click();
  await expect(pinsIn(page, "desktop")).toHaveText([pinText].flat(), { timeout: 60_000 });
}

test("click a pin to reopen its chat; it follows its page, and Delete pin keeps the chat", async ({
  page,
  orso,
  templateProject,
}) => {
  const id = templateProject.id;
  await openCanvas(page, orso, id);
  await expect(frame(page, "desktop").locator("#main h1")).toBeVisible({ timeout: 120_000 });
  // On a link, so a click that reached the page would follow it.
  await leaveComment(page, "make this bigger", "1", "#main a.button");
  const listed = async () => {
    const res = await api(orso.origin, orso.token, "GET", `/api/projects/${id}/pins`);
    return ((await res.json()) as { pins: { number: number; note: string; sessionId: string }[] }).pins;
  };
  const [saved] = await listed();

  // F2.2: after a reload the pin is back with its number, on Desktop only.
  await page.goto(`${orso.origin}/p/${id}`);
  await page.getByTestId("workspace-tab-preview").click();
  await expect(page.getByTestId("preview-board")).toBeVisible({ timeout: 60_000 });
  await expect(frame(page, "tablet").locator("#main h1")).toBeVisible({ timeout: 120_000 });
  await expect(pinsIn(page, "desktop")).toHaveText(["1"], { timeout: 60_000 });
  await expect(pinsIn(page, "tablet")).toHaveCount(0);
  await expect(pinsIn(page, "mobile")).toHaveCount(0);

  // F2.1: with another (empty) chat showing, clicking the pin on its idle frame opens the menu and
  // brings back the chat it started, with the transcript.
  await page.getByTestId("chat-new").click();
  await expect(page.getByTestId("chat-panel")).not.toContainText("make this bigger");
  await pinsIn(page, "desktop").first().click();
  await expect(page.getByTestId("pin-menu")).toBeVisible({ timeout: 30_000 });
  await expect(page.getByTestId("pin-menu")).toContainText("Delete pin");
  await expect(page.getByTestId("pin-orphan")).toHaveCount(0);
  await expect(page.getByTestId("chat-panel")).toContainText("make this bigger", { timeout: 30_000 });
  await expect(pinsIn(page, "desktop").first()).toHaveAttribute("data-selected", "true");
  // The frame did not navigate: the pin sits on a link, and the page is still the same one.
  await expect(page.getByTestId("preview-address")).toHaveValue("/");
  await expect(frame(page, "desktop").locator("#main h1")).toBeVisible();
  await expect(pinsIn(page, "desktop")).toHaveText(["1"]);

  // F3.3: another page on the Desktop frame hides the pin; coming back shows it.
  await page.keyboard.press("Escape");
  await expect(page.getByTestId("pin-menu")).toBeHidden();
  const address = page.getByTestId("preview-address");
  await address.fill("/posts/");
  await address.press("Enter");
  await expect(page.getByTestId("preview-address")).toHaveValue("/posts/");
  await expect(frame(page, "desktop").locator("body")).toBeVisible();
  await expect(pinsIn(page, "desktop")).toHaveCount(0, { timeout: 30_000 });
  await address.fill("/");
  await address.press("Enter");
  await expect(pinsIn(page, "desktop")).toHaveText(["1"], { timeout: 60_000 });

  // F4.4: Delete pin removes the pin and leaves its chat in history.
  await pinsIn(page, "desktop").first().click();
  await page.getByTestId("pin-delete").click();
  await expect(pinsIn(page, "desktop")).toHaveCount(0, { timeout: 30_000 });
  await expect(page.getByTestId("pin-menu")).toBeHidden();
  expect(await listed()).toEqual([]);
  const chats = await api(orso.origin, orso.token, "GET", `/api/chat/${id}`);
  const { chats: history } = (await chats.json()) as { chats: { id: string }[] };
  expect(history.map((c) => c.id)).toContain(saved!.sessionId);

  // F1.6: the next comment is numbered 2, not 1 again.
  await leaveComment(page, "and bolder", "2");
  expect((await listed()).map((p) => p.number)).toEqual([2]);
});

/** The centre of an element's box on screen, and the frame's top-left corner, as plain numbers. */
async function centre(locator: ReturnType<Page["locator"]>) {
  const box = (await locator.boundingBox())!;
  return { x: box.x + box.width / 2, y: box.y + box.height / 2, box };
}

test("a pin follows its element after the page is edited, and shows Detached when the element is gone", async ({
  page,
  orso,
  templateProject,
}) => {
  const id = templateProject.id;
  const pagePath = path.join(templateProject.dir, "src/pages/index.astro");
  const original = fs.readFileSync(pagePath, "utf8");
  const headingTag = /<h1 [^>]*>[^]*?<\/h1>/;
  expect(original).toMatch(headingTag);

  await openCanvas(page, orso, id);
  await expect(frame(page, "desktop").locator("#main h1")).toBeVisible({ timeout: 120_000 });
  await leaveComment(page, "make this bigger", "1");

  const heading = frame(page, "desktop").locator("#main h1");
  const pin = pinsIn(page, "desktop").first();
  const reload = page.getByRole("button", { name: "Reload preview" });
  const frameBox = async () => (await page.getByTestId("board-iframe-desktop").boundingBox())!;
  /** The pin's centre, from the frame's top-left corner: it doesn't change when the board moves. */
  const pinInFrame = async () => {
    const f = await frameBox();
    const c = await centre(pin);
    return { x: Math.round(c.x - f.x), y: Math.round(c.y - f.y) };
  };
  const storedPins = async () => {
    const res = await api(orso.origin, orso.token, "GET", `/api/projects/${id}/pins`);
    return ((await res.json()) as { pins: { number: number; x: number; y: number; fx: number; fy: number }[] }).pins;
  };
  const stored = await storedPins();
  expect(stored.map((p) => p.number)).toEqual([1]);
  /** The heading's top edge from the frame's top-left corner: the frame itself can grow or move with the page. */
  const headingTop = async () => (await centre(heading)).box.y - (await frameBox()).y;
  const headingBefore = await headingTop();
  const leftAt = await pinInFrame();

  // F3.1: Given a pin, when the page reloads and its selector finds an element, then the pin sits
  // on that element's new position. An edit pushes the heading down; after the reload the pin is
  // on the heading, which is somewhere else now.
  fs.writeFileSync(pagePath, original.replace(headingTag, (h) => `<div style="height:420px"></div>\n    ${h}`));
  await expect
    .poll(
      async () => {
        await reload.click();
        await expect(heading).toBeVisible({ timeout: 60_000 });
        await expect(pin).toBeVisible({ timeout: 60_000 });
        return (await headingTop()) - headingBefore;
      },
      { timeout: 120_000, intervals: [3_000] },
    )
    .toBeGreaterThan(50);
  // The bridge places the pin when the page loads; give it a moment rather than reading it at once.
  await expect(async () => {
    const headingAfter = (await centre(heading)).box;
    const moved = await centre(pin);
    expect(moved.x).toBeGreaterThanOrEqual(headingAfter.x - 1);
    expect(moved.x).toBeLessThanOrEqual(headingAfter.x + headingAfter.width + 1);
    expect(moved.y).toBeGreaterThanOrEqual(headingAfter.y - 1);
    expect(moved.y).toBeLessThanOrEqual(headingAfter.y + headingAfter.height + 1);
  }).toPass({ timeout: 15_000 });
  await expect(pin).not.toHaveAttribute("data-detached", "true");

  // F3.2: Given the selector finds nothing, then the pin stays at its last point as Detached. It
  // is not removed.
  fs.writeFileSync(pagePath, original.replace(headingTag, ""));
  await expect
    .poll(
      async () => {
        await reload.click();
        await expect(frame(page, "desktop").locator("#main")).toBeVisible({ timeout: 60_000 });
        return await frame(page, "desktop").locator("#main h1").count();
      },
      { timeout: 120_000, intervals: [3_000] },
    )
    .toBe(0);
  await expect(pinsIn(page, "desktop")).toHaveText(["1"], { timeout: 60_000 });
  await expect(pin).toHaveAttribute("data-detached", "true");
  await expect(pin).toHaveAttribute("title", "Element not found");
  expect(await pinInFrame()).toEqual(leftAt);

  // Still a pin: it opens its chat and menu, and the menu stays inside the board and its frame.
  await pin.click();
  const menu = page.getByTestId("pin-menu");
  await expect(menu).toBeVisible({ timeout: 30_000 });
  await expect(menu).toContainText("Delete pin");
  await expect(page.getByTestId("chat-panel")).toContainText("make this bigger", { timeout: 30_000 });
  const menuBox = (await menu.boundingBox())!;
  const board = (await page.getByTestId("preview-board").boundingBox())!;
  const frameNow = await frameBox();
  const slack = 1;
  expect(menuBox.x).toBeGreaterThanOrEqual(board.x - slack);
  expect(menuBox.y).toBeGreaterThanOrEqual(board.y - slack);
  expect(menuBox.x + menuBox.width).toBeLessThanOrEqual(board.x + board.width + slack);
  expect(menuBox.y + menuBox.height).toBeLessThanOrEqual(board.y + board.height + slack);
  expect(menuBox.x).toBeGreaterThanOrEqual(frameNow.x - slack);
  expect(menuBox.x + menuBox.width).toBeLessThanOrEqual(frameNow.x + frameNow.width + slack);

  // The stored point is the one it was left at: nothing updated it, so there is no update route.
  expect(await storedPins()).toEqual(stored);
});

test("resolve a pin: it leaves the canvas but its chat stays; Show resolved dims it, Reopen restores it, and the toggle is not remembered", async ({
  page,
  orso,
  templateProject,
}) => {
  // A designer's monitor, as in the first test: the board fits at ~70% and the heading stays clickable.
  await page.setViewportSize({ width: 2560, height: 1440 });
  const id = templateProject.id;
  await openCanvas(page, orso, id);
  await expect(frame(page, "desktop").locator("#main h1")).toBeVisible({ timeout: 120_000 });
  await leaveComment(page, "make this bigger", "1", "#main a.button");
  await leaveComment(page, "and bolder", ["1", "2"]);
  const listed = async () => {
    const res = await api(orso.origin, orso.token, "GET", `/api/projects/${id}/pins`);
    return ((await res.json()) as { pins: { number: number; sessionId: string; resolved: boolean }[] }).pins;
  };
  const [first] = await listed();
  const pin1 = pinsIn(page, "desktop").nth(0);
  const pin2 = pinsIn(page, "desktop").nth(1);
  const menu = page.getByTestId("pin-menu");
  const showResolved = page.getByTestId("board-show-resolved");
  const historyItems = async () => {
    await page.getByTestId("chat-history-toggle").click();
    const count = await page.getByTestId("chat-history-item").count();
    await page.keyboard.press("Escape");
    return count;
  };
  expect(await historyItems()).toBe(2);

  // F4.1: Resolve hides pin 1 from the canvas, and its chat stays in history.
  await expect(showResolved).toHaveAttribute("aria-pressed", "false");
  await pin1.click();
  await expect(menu).toBeVisible({ timeout: 30_000 });
  await expect(menu).toContainText("Resolve");
  await expect(menu).not.toContainText("Reopen");
  await page.getByTestId("pin-resolve").click();
  await expect(menu).toBeHidden({ timeout: 30_000 });
  await expect(pinsIn(page, "desktop")).toHaveText(["2"], { timeout: 30_000 });
  expect((await listed()).map((p) => [p.number, p.resolved])).toEqual([[1, true], [2, false]]);
  expect(await historyItems()).toBe(2);
  const chats = await api(orso.origin, orso.token, "GET", `/api/chat/${id}`);
  const { chats: history } = (await chats.json()) as { chats: { id: string }[] };
  expect(history.map((c) => c.id)).toContain(first!.sessionId);

  // F4.2: with Show resolved on, pin 1 is back, dimmed; pin 2 is not.
  await showResolved.click();
  await expect(showResolved).toHaveAttribute("aria-pressed", "true");
  await expect(pinsIn(page, "desktop")).toHaveText(["1", "2"], { timeout: 30_000 });
  await expect(pin1).toHaveAttribute("data-resolved", "true");
  const opacity = async (pin: typeof pin1) => Number(await pin.evaluate((el) => getComputedStyle(el).opacity));
  expect(await opacity(pin1)).toBeGreaterThan(0);
  expect(await opacity(pin1)).toBeLessThan(1);
  await expect(pin2).not.toHaveAttribute("data-resolved", "true");
  expect(await opacity(pin2)).toBe(1);

  // A dimmed pin still opens its chat; its menu offers Reopen and stays inside its frame.
  await pin1.click();
  await expect(menu).toBeVisible({ timeout: 30_000 });
  await expect(menu).toContainText("Reopen");
  await expect(menu).not.toContainText("Resolve");
  const menuBox = (await menu.boundingBox())!;
  const frameBox = (await page.getByTestId("board-iframe-desktop").boundingBox())!;
  expect(menuBox.x).toBeGreaterThanOrEqual(frameBox.x - 1);
  expect(menuBox.y).toBeGreaterThanOrEqual(frameBox.y - 1);
  expect(menuBox.x + menuBox.width).toBeLessThanOrEqual(frameBox.x + frameBox.width + 1);
  expect(menuBox.y + menuBox.height).toBeLessThanOrEqual(frameBox.y + frameBox.height + 1);
  await expect(page.getByTestId("chat-panel")).toContainText("make this bigger", { timeout: 30_000 });

  // F4.3: the agent finishes a turn in pin 1's session (now the open chat): the pin is still resolved.
  await page.keyboard.press("Escape");
  await expect(menu).toBeHidden();
  await page.getByTestId("chat-input").fill("one more thing");
  await page.getByTestId("chat-send").click();
  await expect(page.getByTestId("chat-panel")).toContainText("one more thing", { timeout: 30_000 });
  await expect(page.getByTestId("chat-stop")).toBeHidden({ timeout: 90_000 });
  await expect(page.getByTestId("chat-send")).toBeVisible();
  expect((await listed()).map((p) => [p.number, p.resolved])).toEqual([[1, true], [2, false]]);
  await expect(pinsIn(page, "desktop")).toHaveText(["1", "2"], { timeout: 60_000 });
  await expect(pin1).toHaveAttribute("data-resolved", "true");

  // Reopen makes pin 1 Open again: normal, and it stays when the toggle goes off.
  await pin1.click();
  await expect(menu).toBeVisible({ timeout: 30_000 });
  await page.getByTestId("pin-reopen").click();
  await expect(menu).toBeHidden({ timeout: 30_000 });
  await expect(pin1).not.toHaveAttribute("data-resolved", "true");
  expect(await opacity(pin1)).toBe(1);
  expect((await listed()).map((p) => p.resolved)).toEqual([false, false]);
  await showResolved.click();
  await expect(pinsIn(page, "desktop")).toHaveText(["1", "2"], { timeout: 30_000 });

  // The toggle is not remembered: resolve pin 1 again, turn the toggle on, reload the app. Pin 1
  // is still resolved (stored) but the toggle is off, so it is hidden.
  await pin1.click();
  await page.getByTestId("pin-resolve").click();
  await expect(pinsIn(page, "desktop")).toHaveText(["2"], { timeout: 30_000 });
  await showResolved.click();
  await expect(pinsIn(page, "desktop")).toHaveText(["1", "2"], { timeout: 30_000 });
  await page.goto(`${orso.origin}/p/${id}`);
  await page.getByTestId("workspace-tab-preview").click();
  await expect(page.getByTestId("preview-board")).toBeVisible({ timeout: 60_000 });
  await expect(frame(page, "desktop").locator("#main h1")).toBeVisible({ timeout: 120_000 });
  await expect(page.getByTestId("board-show-resolved")).toHaveAttribute("aria-pressed", "false");
  await expect(pinsIn(page, "desktop")).toHaveText(["2"], { timeout: 60_000 });
  expect((await listed()).map((p) => [p.number, p.resolved])).toEqual([[1, true], [2, false]]);
});

/**
 * F1.8: Given a frame's page is not running (build error or no dev server), then the tool is disabled for that frame with a reason. Given the page's bridge is too old to support comments, then the tool is disabled with "Update the Orso Astro integration". Neither is silent.
 * (The "too old" half is in `PreviewCanvas.test.ts`: a bridge reporting version 3.)
 */
test("F1.8: a page that fails to build disables the comment tool with a reason, and fixing it enables the tool again", async ({
  page,
  orso,
  templateProject,
}) => {
  // A designer's monitor, as in the first test: all three frames are on screen at about 70%.
  await page.setViewportSize({ width: 2560, height: 1440 });
  const pagePath = path.join(templateProject.dir, "src/pages/index.astro");
  const original = fs.readFileSync(pagePath, "utf8");
  expect(original.startsWith("---\n")).toBe(true);

  await openCanvas(page, orso, templateProject.id);
  await expect(frame(page, "desktop").locator("#main h1")).toBeVisible({ timeout: 120_000 });
  const comment = page.getByTestId("board-comment");
  await expect(comment).toBeEnabled();
  await expect(page.getByTestId("board-comment-reason")).toHaveCount(0);

  // Break the page in the file the agent would be editing. The dev server reports the error, and
  // every frame's page is down: the tool is disabled, and says why, on the toolbar and on each frame.
  const reason = /This page failed to build|This page isn't running/;
  fs.writeFileSync(pagePath, original.replace("---\n", "---\nconst broken = ;\n"));
  await expect(comment).toBeDisabled({ timeout: 120_000 });
  await expect(page.getByTestId("board-comment-reason")).toContainText(reason);
  for (const device of ["desktop", "tablet", "mobile"]) {
    await expect(page.getByTestId(`board-frame-reason-${device}`)).toContainText(reason);
  }
  // The shortcut respects it too: nothing turns on.
  await pressOnBoard(page, "c");
  await expect(comment).toHaveAttribute("aria-pressed", "false");

  // Fix it: with no reload of the app, the tool is enabled again and the shortcut works.
  fs.writeFileSync(pagePath, original);
  await expect(comment).toBeEnabled({ timeout: 120_000 });
  await expect(page.getByTestId("board-comment-reason")).toHaveCount(0);
  for (const device of ["desktop", "tablet", "mobile"]) {
    await expect(page.getByTestId(`board-frame-reason-${device}`)).toHaveCount(0);
  }
  await expect(frame(page, "desktop").locator("#main h1")).toBeVisible({ timeout: 120_000 });
  await pressOnBoard(page, "c");
  await expect(comment).toHaveAttribute("aria-pressed", "true");
});

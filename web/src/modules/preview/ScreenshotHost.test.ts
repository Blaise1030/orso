// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises, mount } from "@vue/test-utils";
import { defineComponent, h } from "vue";
import { TooltipProvider } from "reka-ui";
import { BrowserFrame, type Device } from "@/components/ui/browser-frame";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";

const hDaemon = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => hDaemon.daemon }));

// happy-dom lays nothing out: the capture frame's pane measures as the desktop viewport.
vi.mock("@vueuse/core", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@vueuse/core")>();
  const { ref } = await import("vue");
  return { ...actual, useElementSize: () => ({ width: ref(1440), height: ref(900), stop: () => {} }) };
});

// The visible frame's toolbar icons would be fetched, and iconify's retry timers would leak
// into the tests that count timers.
vi.mock("@iconify/vue", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@iconify/vue")>()),
  Icon: { name: "Icon", render: () => null },
}));

import ScreenshotHost from "./ScreenshotHost.vue";

const PORT = 56066;
/** The project's preview origin: the daemon's host, its own port. */
const ORIGIN = `http://127.0.0.1:${PORT}`;
const REQUEST = { type: "preview.capture", projectId: "site-1", requestId: "r1", path: "/", device: "desktop" } as const;
const PNG = "data:image/png;base64,iVBORw0KGgo=";
const CAPTURE_FRAME = "iframe[data-testid='browser-frame-iframe-capture']";

let answer: ReturnType<typeof vi.fn>;
let mounted: ReturnType<typeof mount> | null = null;

beforeEach(() => {
  // The app on the daemon's own origin (its default address): same-site with the preview.
  (window as unknown as { happyDOM: { setURL(url: string): void } }).happyDOM.setURL("http://127.0.0.1:7800/");
  answer = vi.fn(async () => undefined);
  hDaemon.daemon = createFakeDaemon({ previewAccess: async () => ({ port: PORT, token: "pt" }), answerScreenshot: answer });
});
afterEach(() => {
  mounted?.unmount();
  mounted = null;
  vi.useRealTimers();
  vi.restoreAllMocks();
  document.body.innerHTML = "";
});

function mountHost() {
  mounted = mount(ScreenshotHost, { attachTo: document.body });
  return mounted;
}
const captureFrame = () => document.body.querySelector<HTMLIFrameElement>(CAPTURE_FRAME);

/** happy-dom frames have no window; give one a stand-in that records what it is sent. */
function fakeWindow(el: HTMLIFrameElement) {
  const win = { postMessage: vi.fn() };
  Object.defineProperty(el, "contentWindow", { configurable: true, value: win });
  return win;
}
const reply = (source: unknown, data: Record<string, unknown>) =>
  window.dispatchEvent(new MessageEvent("message", { data: { type: "orso:preview", ...data }, source: source as Window, origin: ORIGIN }));

/** An agent asks; the capture frame loads and its bridge says it can capture. */
async function askAndLoad(ask: { path?: string; device?: Device } = {}, size = { width: 1440, height: 900 }) {
  hDaemon.daemon.emit({ ...REQUEST, ...ask });
  await flushPromises();
  const el = captureFrame()!;
  const win = fakeWindow(el);
  // Where the frame sits: the whole page at its own size, as the pane lays it out.
  el.getBoundingClientRect = () => DOMRect.fromRect({ x: 0, y: 0, ...size });
  Object.defineProperty(el, "offsetWidth", { configurable: true, value: size.width });
  el.dispatchEvent(new Event("load"));
  reply(win, { op: "ready", capture: true });
  await flushPromises();
  return { el, win };
}
/** Every `message` listener added while the host ran has been removed again (and there was one). */
function expectNoLeftoverListeners(
  added: { mock: { calls: unknown[][] } },
  removed: { mock: { calls: unknown[][] } },
) {
  const messageListeners = added.mock.calls.filter(([type]) => type === "message");
  expect(messageListeners.length).toBeGreaterThan(0);
  for (const [type, fn] of messageListeners) {
    expect(removed.mock.calls.some(([t, f]) => t === type && f === fn)).toBe(true);
  }
}
const lastCapture = (win: { postMessage: ReturnType<typeof vi.fn> }) =>
  win.postMessage.mock.calls.map((c) => c[0] as { op: string; id: number; rect: unknown }).filter((m) => m.op === "capture").at(-1)!;

describe("ScreenshotHost", () => {
  it("lays the page out at desktop size (1440 × 900) and answers with the PNG the bridge made", async () => {
    mountHost();
    const { win } = await askAndLoad();

    // The home page on the project's preview origin, greeted and then asked for the first screen only.
    expect(captureFrame()!.getAttribute("src")).toBe(`${ORIGIN}/`);
    expect(win.postMessage).toHaveBeenCalledWith({ type: "orso:preview", op: "hello" }, ORIGIN);
    const box = document.body.querySelector<HTMLElement>("[data-testid='screenshot-host']")!;
    expect(box.style.width).toBe("1440px");
    expect(box.style.height).toBe("900px");
    const sent = lastCapture(win);
    expect(sent.rect).toEqual({ x: 0, y: 0, width: 1440, height: 900 });

    reply(win, { op: "capture", id: sent.id, ok: true, dataUrl: PNG });
    await flushPromises();

    expect(answer).toHaveBeenCalledTimes(1);
    const [project, requestId, body] = answer.mock.calls[0]! as [string, string, Blob];
    expect([project, requestId]).toEqual(["site-1", "r1"]);
    expect(body.type).toBe("image/png");
    expect(Array.from(new Uint8Array(await body.arrayBuffer()))).toEqual([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]);
  });

  // F2.1: the preview's own widths (desktop is DESKTOP_MIN_WIDTH), and the host's own heights.
  it.each([
    ["desktop", 1440, 900],
    ["tablet", 768, 1024],
    ["mobile", 390, 844],
  ] as const)("lays %s out at %i × %i and asks for exactly that", async (device, width, height) => {
    mountHost();
    // A frame laid out taller and wider than the device still gives only the device's first screen.
    const { win } = await askAndLoad({ device }, { width: 1440, height: 3000 });
    const box = document.body.querySelector<HTMLElement>("[data-testid='screenshot-host']")!;
    expect([box.style.width, box.style.height]).toEqual([`${width}px`, `${height}px`]);
    expect(lastCapture(win).rect).toEqual({ x: 0, y: 0, width, height });
  });

  // F2.2: the agent's page, with its query, on the project's preview origin and nowhere else.
  it("opens the path the agent asked for on the preview origin", async () => {
    mountHost();
    await askAndLoad({ path: "/about?tab=2" });
    expect(captureFrame()!.getAttribute("src")).toBe(`${ORIGIN}/about?tab=2`);
  });

  // F2.4: a page that doesn't exist still has the bridge: the agent gets what the person would see.
  it("answers with the PNG of a 404 page whose bridge answers", async () => {
    mountHost();
    const { win } = await askAndLoad({ path: "/no-such-page", device: "mobile" }, { width: 390, height: 844 });
    expect(captureFrame()!.getAttribute("src")).toBe(`${ORIGIN}/no-such-page`);
    reply(win, { op: "capture", id: lastCapture(win).id, ok: true, dataUrl: PNG });
    await flushPromises();
    expect(answer).toHaveBeenCalledTimes(1);
    expect((answer.mock.calls[0]![2] as Blob).type).toBe("image/png");
  });

  // A newer daemon, or a bad one: the type says three, the wire can say anything.
  it.each(["tv", "constructor"])("refuses a size it doesn't know (%s), without loading anything", async (device) => {
    mountHost();
    hDaemon.daemon.emit({ ...REQUEST, device: device as Device });
    await flushPromises();
    expect(captureFrame()).toBeNull();
    expect(answer).toHaveBeenCalledWith("site-1", "r1", { error: `Unknown device "${device}".` });
  });

  it("asks for the first screen only: a frame laid out taller than the viewport is cut at 900", async () => {
    mountHost();
    hDaemon.daemon.emit({ ...REQUEST });
    await flushPromises();
    const el = captureFrame()!;
    const win = fakeWindow(el);
    // However tall the frame turns out (a page that grows it, a pane that didn't fit), only the
    // desktop viewport is asked for: no scrolling, no full page.
    el.getBoundingClientRect = () => DOMRect.fromRect({ x: 0, y: 0, width: 1440, height: 3000 });
    Object.defineProperty(el, "offsetWidth", { configurable: true, value: 1440 });
    reply(win, { op: "ready", capture: true });
    await flushPromises();
    expect(lastCapture(win).rect).toEqual({ x: 0, y: 0, width: 1440, height: 900 });
  });

  it("keeps the preview frame the person sees as it was, and shows nothing itself", async () => {
    // The visible frame: its own key, its own page.
    const visible = mount(
      defineComponent({
        setup: () => () =>
          h(TooltipProvider, null, {
            default: () => h(BrowserFrame, { frames: [{ key: "change", label: "Preview", url: `${ORIGIN}/about` }] }),
          }),
      }),
      { attachTo: document.body },
    );
    const before = document.body.querySelector<HTMLIFrameElement>("iframe[data-testid='browser-frame-iframe-change']")!;
    const srcBefore = before.getAttribute("src");

    mountHost();
    const { win } = await askAndLoad();
    const box = document.body.querySelector<HTMLElement>("[data-testid='screenshot-host']")!;
    // Never seen, never clicked, nothing for a screen reader.
    expect(box.getAttribute("aria-hidden")).toBe("true");
    expect(box.style.opacity).toBe("0");
    expect(box.style.pointerEvents).toBe("none");
    expect(box.style.position).toBe("fixed");
    reply(win, { op: "capture", id: lastCapture(win).id, ok: true, dataUrl: PNG });
    await flushPromises();

    // The same iframe element, on the same page: not remounted, not navigated.
    const after = document.body.querySelector<HTMLIFrameElement>("iframe[data-testid='browser-frame-iframe-change']")!;
    expect(after).toBe(before);
    expect(after.getAttribute("src")).toBe(srcBefore);
    visible.unmount();
  });

  it("removes its frame, timers and listeners once the shot is taken", async () => {
    vi.useFakeTimers();
    const added = vi.spyOn(window, "addEventListener");
    const removed = vi.spyOn(window, "removeEventListener");
    mountHost();
    const { win } = await askAndLoad();
    reply(win, { op: "capture", id: lastCapture(win).id, ok: true, dataUrl: PNG });
    await flushPromises();

    expect(captureFrame()).toBeNull();
    expect(document.body.querySelector("[data-testid='screenshot-host']")).toBeNull();
    expect(vi.getTimerCount()).toBe(0);
    expectNoLeftoverListeners(added, removed);
  });

  it("removes its frame, timers and listeners when it fails too, and says why", async () => {
    vi.useFakeTimers();
    const added = vi.spyOn(window, "addEventListener");
    const removed = vi.spyOn(window, "removeEventListener");
    mountHost();
    hDaemon.daemon.emit({ ...REQUEST });
    await flushPromises();
    expect(captureFrame()).not.toBeNull();
    // The bridge never says ready: the page gets 5 seconds, then the window gives up.
    await vi.advanceTimersByTimeAsync(4_999);
    await flushPromises();
    expect(captureFrame()).not.toBeNull();
    expect(answer).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(1);
    await flushPromises();

    expect(captureFrame()).toBeNull();
    expect(vi.getTimerCount()).toBe(0);
    expect(answer).toHaveBeenCalledWith("site-1", "r1", { error: "The page didn't load in time, try again." });
    expectNoLeftoverListeners(added, removed);
  });

  it("leaves nothing behind when the app goes away in the middle of a capture", async () => {
    vi.useFakeTimers();
    const added = vi.spyOn(window, "addEventListener");
    const removed = vi.spyOn(window, "removeEventListener");
    const w = mountHost();
    await askAndLoad();
    expect(captureFrame()).not.toBeNull();
    w.unmount();
    mounted = null;
    expect(captureFrame()).toBeNull();
    expect(vi.getTimerCount()).toBe(0);
    expectNoLeftoverListeners(added, removed);
  });

  // F3.4: a capture that throws, or comes out blank, says so in the bridge's own words.
  it.each(["The capture came out blank.", "cross-origin"])("answers with the bridge's own message when its capture fails (%s)", async (error) => {
    mountHost();
    const { win } = await askAndLoad();
    reply(win, { op: "capture", id: lastCapture(win).id, ok: false, error });
    await flushPromises();
    expect(answer).toHaveBeenCalledWith("site-1", "r1", { error });
    expect(captureFrame()).toBeNull();
  });

  // F3.4: the bridge gets 3 seconds to capture (not BrowserFrame's default 10).
  it("says the page took too long when the capture takes more than 3 seconds", async () => {
    vi.useFakeTimers();
    mountHost();
    await askAndLoad();
    await vi.advanceTimersByTimeAsync(2_999);
    expect(answer).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(1);
    await flushPromises();
    expect(answer).toHaveBeenCalledWith("site-1", "r1", { error: "The page took too long to capture." });
    expect(captureFrame()).toBeNull();
    expect(vi.getTimerCount()).toBe(0);
  });

  // F3.3: the page loaded, but nothing on it answered the hello, or its bridge can't capture.
  it.each([
    ["never answers", null],
    ["says capture: false", { op: "ready", capture: false }],
  ])("says the page can't screenshot itself when its bridge %s", async (_, ready) => {
    vi.useFakeTimers();
    mountHost();
    hDaemon.daemon.emit({ ...REQUEST });
    await flushPromises();
    const el = captureFrame()!;
    const win = fakeWindow(el);
    el.dispatchEvent(new Event("load"));
    if (ready) reply(win, ready);
    // The page gets its 5 seconds, from the request, like any other.
    await vi.advanceTimersByTimeAsync(4_999);
    expect(answer).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(1);
    await flushPromises();
    expect(answer).toHaveBeenCalledWith("site-1", "r1", { error: "This page can't screenshot itself (no orso bridge)." });
    expect(captureFrame()).toBeNull();
    expect(vi.getTimerCount()).toBe(0);
  });

  // F3.3: a window on another site than the daemon can't frame the preview (its cookie isn't sent).
  // It answers only after the 5 seconds a page gets, so a window that can take the shot wins (F3.5).
  it("says why, without loading anything, when this window is on another site than the preview", async () => {
    vi.useFakeTimers();
    // The app at 127.0.0.1, the daemon (and so the preview) reached as localhost.
    hDaemon.daemon.config.value = { origin: "http://localhost:7800" };
    mountHost();
    hDaemon.daemon.emit({ ...REQUEST });
    await flushPromises();
    expect(captureFrame()).toBeNull();
    await vi.advanceTimersByTimeAsync(4_999);
    expect(answer).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(1);
    await flushPromises();
    expect(captureFrame()).toBeNull();
    expect(vi.getTimerCount()).toBe(0);
    expect(answer).toHaveBeenCalledWith("site-1", "r1", {
      error: "This orso window is on another site than the preview, so it can't load the page.",
    });
  });

  it("does not start a second capture while one is running, and ignores a 404 for an answer that lost", async () => {
    answer.mockRejectedValueOnce(Object.assign(new Error("No screenshot is waiting for that request"), { status: 404 }));
    mountHost();
    const { win } = await askAndLoad();
    hDaemon.daemon.emit({ ...REQUEST, requestId: "r2" });
    await flushPromises();
    expect(document.body.querySelectorAll(CAPTURE_FRAME)).toHaveLength(1);

    reply(win, { op: "capture", id: lastCapture(win).id, ok: true, dataUrl: PNG });
    await flushPromises();
    expect(answer).toHaveBeenCalledTimes(1);
    expect(captureFrame()).toBeNull();
  });

  it("answers with a plain sentence when the page sends something that is not a PNG", async () => {
    mountHost();
    const { win } = await askAndLoad();
    reply(win, { op: "capture", id: lastCapture(win).id, ok: true, dataUrl: "data:image/png;base64,***not base64***" });
    await flushPromises();
    expect(answer).toHaveBeenCalledWith("site-1", "r1", { error: "The page didn't give a PNG." });
    expect(captureFrame()).toBeNull();
  });

  it("starts nothing when the app goes away while it is still looking up the preview", async () => {
    vi.useFakeTimers();
    let release!: (access: { port: number; token: string }) => void;
    hDaemon.daemon = createFakeDaemon({
      previewAccess: () => new Promise((resolve) => (release = resolve)),
      answerScreenshot: answer,
    });
    const w = mountHost();
    hDaemon.daemon.emit({ ...REQUEST });
    await flushPromises();
    w.unmount();
    mounted = null;
    release({ port: PORT, token: "pt" });
    await flushPromises();
    // No frame, no timer that would later answer "didn't load" for a window that is gone.
    expect(captureFrame()).toBeNull();
    expect(vi.getTimerCount()).toBe(0);
    await vi.advanceTimersByTimeAsync(6_000);
    expect(answer).not.toHaveBeenCalled();
  });

  it("stops listening for requests when the app goes away", () => {
    const w = mountHost();
    expect(hDaemon.daemon.subscriberCount()).toBe(1);
    w.unmount();
    mounted = null;
    expect(hDaemon.daemon.subscriberCount()).toBe(0);
  });
});

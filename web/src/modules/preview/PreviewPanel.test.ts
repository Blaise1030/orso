// @vitest-environment happy-dom
import { describe, expect, it, vi } from "vitest";
import { flushPromises, mount } from "@vue/test-utils";
import { defineComponent, h } from "vue";
import { TooltipProvider } from "reka-ui";
import UButton from "@nuxt/ui/components/Button.vue";
import { createPinia, setActivePinia } from "pinia";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";

const hDaemon = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => hDaemon.daemon }));

import PreviewPanel from "./PreviewPanel.vue";
import { usePreviewStore } from "./store";
import { useChangesStore } from "@/modules/changes";
import { useAgentOutboxStore, useChatStore } from "@/modules/chat";
import { useCommentsStore } from "./comments";
import { usePinMenuStore } from "./pinMenu";
import PreviewCanvas from "./PreviewCanvas.vue";
import { useChatPanelLayout } from "@/lib/chatPanelLayout";
import { isMacPlatform } from "@/lib/desktop";

/** The project's preview origin: the daemon's host (the test page's), its own port. */
const PORT = 56066;
const TOKEN = "pt";
const ORIGIN = () => `http://${window.location.hostname}:${PORT}`;

/** Tooltips need the provider `UApp` gives the real app. */
function mountPreview(options: { props: InstanceType<typeof PreviewPanel>["$props"]; attachTo?: Element }) {
  const Host = defineComponent({
    setup: () => () => h(TooltipProvider, null, { default: () => h(PreviewPanel, options.props) }),
  });
  return mount(Host, { attachTo: options.attachTo });
}

/**
 * Not attached to the document unless `attach` (happy-dom logs an error for every attached
 * iframe); attached frames get a `srcdoc` window the tests can post from and spy on.
 */
async function mountPanel(
  devserver: "starting" | "ready" | "crashed" | "needsSetup" = "ready",
  api: Record<string, unknown> = {},
  opts: { attach?: boolean; path?: string } = {},
) {
  localStorage.clear();
  if (opts.path) localStorage.setItem("orso.preview.path.site-1", opts.path);
  hDaemon.daemon = createFakeDaemon({ previewAccess: async () => ({ port: PORT, token: TOKEN }), ...api });
  // Default to the embedded topology (page and daemon share an origin).
  hDaemon.daemon.config.value = { origin: window.location.origin };
  setActivePinia(createPinia());
  const w = mountPreview({ props: { projectId: "site-1", devserver }, attachTo: opts.attach ? document.body : undefined });
  await flushPromises();
  return w;
}

type Wrapper = Awaited<ReturnType<typeof mountPanel>>;
const frameEl = (w: Wrapper) => w.find("iframe").element as HTMLIFrameElement;

/** Give an attached frame a window, and record what the panel posts to it. */
async function bridgeWindow(w: Wrapper) {
  frameEl(w).srcdoc = "<!doctype html><html><body></body></html>";
  const sent: { message: Record<string, unknown>; origin: string }[] = [];
  const win = frameEl(w).contentWindow!;
  win.postMessage = ((message: Record<string, unknown>, origin: string) => {
    sent.push({ message, origin });
  }) as typeof win.postMessage;
  await flushPromises();
  return { win, sent };
}

/** A bridge message from the frame (from the preview origin unless `origin` says otherwise). */
function fromFrame(w: Wrapper, data: Record<string, unknown>, origin = ORIGIN()) {
  window.dispatchEvent(
    new MessageEvent("message", { data: { type: "orso:preview", ...data }, source: frameEl(w).contentWindow, origin }),
  );
}

const address = (w: Wrapper) => (w.find("[data-testid='preview-address']").element as HTMLInputElement).value;

describe("PreviewPanel", () => {
  it("leaves the PR status out of the browser bar (it lives behind the share button)", async () => {
    const w = await mountPanel();
    useChangesStore().status = {
      number: 3,
      url: "https://github.com/acme/site/pull/3",
      state: "draft",
      checks: "passing",
      previewUrl: "https://lw.pages.dev",
      mergeable: null,
      mergeableState: "draft",
      upToDate: false,
    };
    await flushPromises();
    expect(w.find("[data-testid='pr-status']").exists()).toBe(false);
    expect(w.find("[data-testid='ready-for-review']").exists()).toBe(false);
    w.unmount();
  });

  it("frames the site at the root of its own origin, the first load carrying the token", async () => {
    const w = await mountPanel("ready", {}, { path: "/blog/" });
    expect(w.find("iframe").attributes("src")).toBe(`${ORIGIN()}/blog/?t=${TOKEN}`);
    expect(address(w)).toBe("/blog/");
    w.unmount();
  });

  it("frames without a token when the daemon runs without auth", async () => {
    const w = await mountPanel("ready", { previewAccess: async () => ({ port: PORT, token: null }) });
    expect(w.find("iframe").attributes("src")).toBe(`${ORIGIN()}/`);
    w.unmount();
  });

  it("says so when the preview origin can't be opened, and retries", async () => {
    const previewAccess = vi.fn().mockRejectedValueOnce(new Error("no port")).mockResolvedValue({ port: PORT, token: TOKEN });
    const w = await mountPanel("ready", { previewAccess });
    expect(w.find("iframe").exists()).toBe(false);
    expect(w.get("[data-testid='preview-opening']").text()).toContain("no port");
    await w.get("[data-testid='preview-opening'] button").trigger("click");
    await flushPromises();
    expect(w.find("iframe").exists()).toBe(true);
    w.unmount();
  });

  it("opens Page details as a resizable sidebar from the toolbar", async () => {
    const w = await mountPanel();
    expect(w.get("[data-testid='page-details-toggle']").attributes("aria-pressed")).toBe("false");
    expect(w.find("[data-testid='page-details-sidebar']").exists()).toBe(false);
    await w.get("[data-testid='page-details-toggle']").trigger("click");
    expect(w.get("[data-testid='page-details-toggle']").attributes("aria-pressed")).toBe("true");
    const sidebar = w.get("[data-testid='page-details-sidebar']");
    expect(sidebar.text()).toContain("Page details");
    expect(w.find("[data-slot='handle']").exists()).toBe(true);
    await w.get("[data-testid='page-details-close']").trigger("click");
    expect(w.find("[data-testid='page-details-sidebar']").exists()).toBe(false);
    w.unmount();
  });

  it("shows SEO fields in Page details from a bridge snapshot", async () => {
    const w = await mountPanel("ready", {}, { attach: true });
    const { sent } = await bridgeWindow(w);
    await w.get("[data-testid='page-details-toggle']").trigger("click");
    // The panel asks the page for its HTML, addressed to the preview origin only.
    expect(sent.some((s) => s.message.op === "snapshot" && s.origin === ORIGIN())).toBe(true);
    expect(sent.every((s) => s.origin === ORIGIN())).toBe(true);
    fromFrame(w, {
      op: "snapshot",
      url: `${ORIGIN()}/`,
      html: `<!doctype html><html lang="en"><head>
        <title>Welcome</title>
        <meta name="description" content="Hello world" />
        <link rel="icon" href="/favicon.svg" />
        <meta property="og:image" content="https://cdn.example/og.png" />
      </head><body><h1>Welcome</h1></body></html>`,
    });
    await flushPromises();
    await w.get("[data-testid='page-details-tab-meta']").trigger("click");
    await flushPromises();
    const meta = w.get("[data-testid='page-details-meta']");
    expect(meta.text()).toContain("Welcome");
    expect(meta.text()).toContain("Hello world");
    expect(meta.text()).toContain("/favicon.svg");
    expect(meta.text()).toContain("/og.png");
    // Images load from the preview origin (the frame's cookie authenticates them), no token.
    expect(w.get("[data-testid='page-details-favicon']").attributes("src")).toBe(`${ORIGIN()}/favicon.svg`);
    expect(w.get("[data-testid='page-details-og-image']").attributes("src")).toBe(`${ORIGIN()}/og.png`);
    w.unmount();
  });

  it("ignores bridge messages from any other origin", async () => {
    const w = await mountPanel("ready", {}, { attach: true });
    await bridgeWindow(w);
    fromFrame(w, { op: "path", url: "http://localhost:3999/evil/" }, "http://localhost:3999");
    fromFrame(w, { op: "error", error: { kind: "runtime", message: "spoofed" } }, "http://localhost:3999");
    await flushPromises();
    expect(address(w)).toBe("/");
    expect(w.find("[data-testid='page-error']").exists()).toBe(false);
    fromFrame(w, { op: "path", url: `${ORIGIN()}/about/` });
    await flushPromises();
    expect(address(w)).toBe("/about/");
    w.unmount();
  });

  it("introduces itself to the page on load and sends the appearance", async () => {
    const w = await mountPanel("ready", {}, { attach: true });
    const { sent } = await bridgeWindow(w);
    sent.length = 0;
    frameEl(w).dispatchEvent(new Event("load"));
    await flushPromises();
    expect(sent.map((s) => s.message.op)).toEqual(expect.arrayContaining(["hello", "appearance", "snapshot"]));
    expect(sent.every((s) => s.origin === ORIGIN())).toBe(true);
    w.unmount();
  });

  it("shows a page error the bridge reports and offers the agent a fix", async () => {
    const w = await mountPanel("ready", {}, { attach: true });
    await bridgeWindow(w);
    fromFrame(w, { op: "error", error: { kind: "build", message: "Unexpected token", file: "src/x.astro:1:2" } });
    await flushPromises();
    expect(w.get("[data-testid='page-error']").text()).toContain("Unexpected token");
    await w.get("[data-testid='fix-page-error']").trigger("click");
    const [message] = useAgentOutboxStore().messages;
    expect(message && "text" in message && message.text).toContain("src/x.astro:1:2");
    fromFrame(w, { op: "error", error: { kind: "build", message: "Again" } });
    await flushPromises();
    fromFrame(w, { op: "error-cleared" });
    await flushPromises();
    expect(w.find("[data-testid='page-error']").exists()).toBe(false);
    w.unmount();
  });

  it("uses a full radius only when the agent sits in the bottom chrome", async () => {
    useChatPanelLayout().set("sidebar");
    const docked = await mountPanel();
    expect(docked.get("[data-testid='preview-shell']").classes()).toContain("rounded-t-xl");
    expect(docked.get("[data-testid='preview-shell']").classes()).toContain("rounded-b-none");
    expect(docked.get("[data-testid='preview-shell']").classes()).not.toContain("rounded-xl");
    docked.unmount();

    const floating = await mountPanel();
    useChatPanelLayout().set("floating");
    await flushPromises();
    expect(floating.get("[data-testid='preview-shell']").classes()).toContain("rounded-xl");
    useChatPanelLayout().set("sidebar");
    floating.unmount();
  });

  it("shows a loading state until the frame loads, and again on reload", async () => {
    const w = await mountPanel("ready", {}, { attach: true });
    const loading = () => w.find('[data-testid="preview-frame-loading"]').exists();
    expect(loading()).toBe(true);
    expect(w.get('[data-testid="preview-frame-loading"]').text()).toContain("Loading page…");
    frameEl(w).dispatchEvent(new Event("load"));
    await flushPromises();
    expect(loading()).toBe(false);
    usePreviewStore().reload();
    await flushPromises();
    expect(loading()).toBe(true);
    w.unmount();
  });

  it("reopens the page the frame was on when the view reloads", async () => {
    const w = await mountPanel();
    // The frame reports where the reader went (the injected bridge forwards it); the agent's
    // checkpoint then reloads the preview, which must come back to that page.
    usePreviewStore().setFramePath("site-1", "/blog/");
    await flushPromises();
    usePreviewStore().reload();
    await flushPromises();
    expect(w.find("iframe").attributes("src")).toBe(`${ORIGIN()}/blog/?t=${TOKEN}`);
    w.unmount();
  });

  it("remounts onto openPath even when frame history already has a page", async () => {
    const w = await mountPanel("ready", {}, { attach: true });
    await bridgeWindow(w);
    fromFrame(w, { op: "path", url: `${ORIGIN()}/about/` });
    try {
      await flushPromises();
      expect(address(w)).toBe("/about/");
      const before = w.find("iframe").element;
      usePreviewStore().openPath("site-1", "/blog/welcome/");
      await flushPromises();
      const after = w.find("iframe").element as HTMLIFrameElement;
      expect(after).not.toBe(before);
      expect(after.getAttribute("src")).toBe(`${ORIGIN()}/blog/welcome/?t=${TOKEN}`);
      expect(address(w)).toBe("/blog/welcome/");
      usePreviewStore().reload();
      await flushPromises();
      expect(w.find("iframe").attributes("src")).toBe(`${ORIGIN()}/blog/welcome/?t=${TOKEN}`);
    } finally {
      w.unmount();
    }
  });

  it("toggles picking with the select-element shortcut, from the app or from inside the page", async () => {
    const w = await mountPanel("ready", {}, { attach: true });
    await bridgeWindow(w);
    const store = usePreviewStore();
    const mac = isMacPlatform();
    window.dispatchEvent(new KeyboardEvent("keydown", { key: "C", code: "KeyC", shiftKey: true, metaKey: mac, ctrlKey: !mac }));
    await flushPromises();
    expect(store.picking).toBe(true);
    // The page has focus: the bridge forwards the key.
    fromFrame(w, { op: "shortcut", key: "C", code: "KeyC", metaKey: mac, ctrlKey: !mac, altKey: false, shiftKey: true });
    await flushPromises();
    expect(store.picking).toBe(false);
    // Another shortcut from the page does nothing here.
    fromFrame(w, { op: "shortcut", key: "k", code: "KeyK", metaKey: mac, ctrlKey: !mac, altKey: false, shiftKey: false });
    await flushPromises();
    expect(store.picking).toBe(false);
    w.unmount();
  });

  it("drives picking over the bridge and mentions the pick with its screenshot", async () => {
    const attachChatFile = vi.fn(async () => "/state/shot.png");
    const w = await mountPanel("ready", { attachChatFile }, { attach: true });
    const { sent } = await bridgeWindow(w);
    const store = usePreviewStore();
    expect(w.find("[data-testid='element-picker']").attributes("disabled")).toBeUndefined();
    await w.find("[data-testid='element-picker']").trigger("click");
    await flushPromises();
    expect(store.picking).toBe(true);
    expect(sent.at(-1)).toEqual({ message: { type: "orso:preview", op: "pick:start" }, origin: ORIGIN() });

    fromFrame(w, {
      op: "pick",
      element: {
        label: "h1",
        tag: "<h1>",
        selector: "h1",
        text: "Hi",
        file: "/home/me/orso-projects/site-1/src/pages/index.astro",
        screenshot: "data:image/png;base64,iVBORw0KGgo=",
      },
    });
    // The mention lands at once, before the screenshot is saved…
    const [message] = useAgentOutboxStore().messages;
    expect(message).toMatchObject({ kind: "element", element: { label: "h1", file: "src/pages/index.astro" } });
    expect((message as { element: { screenshot?: string } }).element.screenshot).toBeUndefined();
    expect(store.picking).toBe(false);
    // …and its badge then names the saved file.
    await flushPromises();
    expect(attachChatFile).toHaveBeenCalledWith("site-1", expect.any(Blob));
    expect(useAgentOutboxStore().messages[1]).toEqual({
      kind: "reference-update",
      from: '[element <h1> "Hi" in src/pages/index.astro]',
      to: '[element <h1> "Hi" in src/pages/index.astro] /state/shot.png',
    });
    w.unmount();
  });

  it("mentions a pick at once and attaches the screenshot that follows it", async () => {
    const attachChatFile = vi.fn(async () => "/state/shot.png");
    const w = await mountPanel("ready", { attachChatFile }, { attach: true });
    await bridgeWindow(w);
    fromFrame(w, { op: "pick", shot: 3, element: { label: "p", tag: "<p>", selector: "main > p", text: "" } });
    const outbox = useAgentOutboxStore();
    expect(outbox.messages).toEqual([
      { kind: "element", element: { label: "p", tag: "<p>", selector: "main > p", text: "" } },
    ]);
    expect(attachChatFile).not.toHaveBeenCalled();
    fromFrame(w, { op: "pick-shot", id: 3, screenshot: "data:image/png;base64,iVBORw0KGgo=" });
    await flushPromises();
    expect(outbox.messages[1]).toEqual({
      kind: "reference-update",
      from: "[element <p> at `main > p`]",
      to: "[element <p> at `main > p`] /state/shot.png",
    });
    // A picture nobody is waiting for is ignored.
    fromFrame(w, { op: "pick-shot", id: 3, screenshot: "data:image/png;base64,iVBORw0KGgo=" });
    await flushPromises();
    expect(outbox.messages).toHaveLength(2);
    w.unmount();
  });

  it("cancels a selection when Escape is pressed in the app", async () => {
    const w = await mountPanel();
    const store = usePreviewStore();
    await w.find("[data-testid='element-picker']").trigger("click");
    await flushPromises();
    expect(store.picking).toBe(true);
    window.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }));
    await flushPromises();
    expect(store.picking).toBe(false);
    w.unmount();
  });

  it("navigates the frame from the address field", async () => {
    const w = await mountPanel();
    expect(w.find("[aria-label='Back']").attributes("disabled")).toBeDefined();
    expect(w.find("[aria-label='Forward']").attributes("disabled")).toBeDefined();
    expect(address(w)).toBe("/");
    await w.find("[data-testid='preview-address']").setValue("about/");
    await w.find("form").trigger("submit");
    expect(w.find("iframe").attributes("src")).toBe(`${ORIGIN()}/about/?t=${TOKEN}`);
    expect(address(w)).toBe("/about/");
    // What was typed is on the back stack even before the page reports in.
    await w.find("[data-testid='preview-address']").setValue("/help/");
    await w.find("form").trigger("submit");
    expect(w.find("[aria-label='Back']").attributes("disabled")).toBeUndefined();
    await w.find("[aria-label='Back']").trigger("click");
    expect(w.find("iframe").attributes("src")).toBe(`${ORIGIN()}/about/?t=${TOKEN}`);
    w.unmount();
  });

  it("loads the requested page again when the page being left reloads and cancels it", async () => {
    const w = await mountPanel("ready", {}, { attach: true });
    await bridgeWindow(w);
    fromFrame(w, { op: "path", url: `${ORIGIN()}/` });
    await flushPromises();
    await w.find("[data-testid='preview-address']").setValue("/blog/spring/");
    await w.find("form").trigger("submit");
    const sent = frameEl(w);
    // The dev server told the old page to reload after a save: it reloads "/" and reports it.
    fromFrame(w, { op: "path", url: `${ORIGIN()}/` });
    await flushPromises();
    expect(frameEl(w), "the frame is loaded again").not.toBe(sent);
    expect(w.find("iframe").attributes("src")).toBe(`${ORIGIN()}/blog/spring/?t=${TOKEN}`);
    expect(address(w)).toBe("/blog/spring/");
    // A page that keeps sending the frame back is retried a few times, then left alone.
    for (let i = 0; i < 5; i++) {
      await flushPromises();
      fromFrame(w, { op: "path", url: `${ORIGIN()}/` });
      await flushPromises();
    }
    const settled = frameEl(w);
    fromFrame(w, { op: "path", url: `${ORIGIN()}/` });
    await flushPromises();
    expect(frameEl(w)).toBe(settled);
    w.unmount();
  });

  it("keeps addresses typed while the preview origin is still being looked up", async () => {
    let release: (a: { port: number; token: string }) => void = () => {};
    const previewAccess = () => new Promise<{ port: number; token: string }>((r) => (release = r));
    const w = await mountPanel("ready", { previewAccess });
    expect(w.find("iframe").exists()).toBe(false);
    await w.find("[data-testid='preview-address']").setValue("/blog");
    await w.find("form").trigger("submit");
    await w.find("[data-testid='preview-address']").setValue("/help");
    await w.find("form").trigger("submit");
    release({ port: PORT, token: TOKEN });
    await flushPromises();
    expect(w.find("iframe").attributes("src")).toBe(`${ORIGIN()}/help?t=${TOKEN}`);
    await w.find("[aria-label='Back']").trigger("click");
    expect(w.find("iframe").attributes("src")).toBe(`${ORIGIN()}/blog?t=${TOKEN}`);
    // A reload before the step lands (the dev server coming up) keeps its destination.
    usePreviewStore().reload();
    await flushPromises();
    expect(w.find("iframe").attributes("src")).toBe(`${ORIGIN()}/blog?t=${TOKEN}`);
    w.unmount();
  });

  it("opens the page on its preview origin in a new tab, with the token for a fresh browser", async () => {
    const w = await mountPanel("ready", {}, { path: "/blog/?x=1" });
    const open = vi.spyOn(window, "open").mockImplementation(() => null);
    await w.find("button[aria-label='Open in new tab']").trigger("click");
    expect(open).toHaveBeenCalledWith(`${ORIGIN()}/blog/?x=1&t=${TOKEN}`, "_blank", "noopener");
    open.mockRestore();
    w.unmount();
  });

  it("explains instead of framing a cross-site daemon, with a manual override", async () => {
    const w = await mountPanel();
    hDaemon.daemon.config.value = { origin: "https://daemon.invalid:7800" };
    await flushPromises();
    expect(w.find("iframe").exists()).toBe(false);
    expect(w.find("[data-testid='preview-cross-site']").text()).toContain("daemon.invalid");
    await w.find("[data-testid='preview-cross-site'] button").trigger("click");
    expect(w.find("iframe").exists()).toBe(true);
    // The preview origin follows the host the app reaches the daemon by.
    expect(w.find("iframe").attributes("src")).toBe(`http://daemon.invalid:${PORT}/?t=${TOKEN}`);
    w.unmount();
  });

  it("sizes the iframe per device toggle", async () => {
    const w = await mountPanel();
    const store = usePreviewStore();
    const width = () => frameEl(w).style.width;
    expect(width()).toBe("100%");
    store.setDevice("tablet");
    await flushPromises();
    expect(width()).toBe("768px");
    store.setDevice("mobile");
    await flushPromises();
    expect(width()).toBe("390px");
    w.unmount();
  });

  it("swaps the single frame for the device canvas, and back when a device is picked", async () => {
    const w = await mountPanel();
    const store = usePreviewStore();
    store.setPicking(true);
    store.setCanvas(true);
    await flushPromises();
    expect(w.find("[data-testid='preview-board']").exists()).toBe(true);
    expect(w.find("[data-testid='preview-frame']").exists()).toBe(false);
    // Switching modes stops picking; the picker stays available and drives the board's frame.
    expect(store.picking).toBe(false);
    expect(w.get("[data-testid='element-picker']").attributes("disabled")).toBeUndefined();
    expect(w.get("[data-testid='viewport-size']").attributes("aria-label")).toBe("Viewport: Canvas");
    // The choice survives a reload of the app.
    expect(localStorage.getItem("orso.preview.canvas")).toBe("true");

    store.setDevice("mobile");
    await flushPromises();
    expect(w.find("[data-testid='preview-board']").exists()).toBe(false);
    expect(frameEl(w).style.width).toBe("390px");
    w.unmount();
  });

  describe("canvas comments", () => {
    const press = (key: string, init: KeyboardEventInit = {}, target: EventTarget = window) =>
      target.dispatchEvent(new KeyboardEvent("keydown", { key, bubbles: true, ...init }));

    async function canvasPanel() {
      const w = await mountPanel("ready", {}, { attach: false });
      usePreviewStore().setCanvas(true);
      await flushPromises();
      return { w, comments: useCommentsStore() };
    }

    it("F1.1: C and V and Esc drive the tool on the canvas, and the element picker is turned off by it", async () => {
      const { w, comments } = await canvasPanel();
      const store = usePreviewStore();
      store.setPicking(true);
      await flushPromises();

      press("c");
      await flushPromises();
      expect(comments.commenting).toBe(true);
      expect(store.picking).toBe(false);
      expect(w.get("[data-testid='board-comment']").attributes("aria-pressed")).toBe("true");

      press("v");
      await flushPromises();
      expect(comments.commenting).toBe(false);
      press("c");
      press("Escape");
      expect(comments.commenting).toBe(false);
      w.unmount();
    });

    it("F1.1: C does nothing while typing in an input, in the chat or in the app's own fields", async () => {
      const { w, comments } = await canvasPanel();
      const input = document.createElement("textarea");
      document.body.append(input);

      press("c", {}, input);
      expect(comments.commenting).toBe(false);
      input.focus();
      press("c");
      expect(comments.commenting).toBe(false);
      press("c", { metaKey: true });
      expect(comments.commenting).toBe(false);
      input.remove();
      w.unmount();
    });

    it("F1.1: the toolbar's Comment button turns the tool on and off", async () => {
      const { w, comments } = await canvasPanel();
      await w.get("[data-testid='board-comment']").trigger("click");
      expect(comments.commenting).toBe(true);
      await w.get("[data-testid='board-comment']").trigger("click");
      expect(comments.commenting).toBe(false);
      w.unmount();
    });

    it("F1.1: C does nothing outside the canvas, and leaving the canvas turns the tool off", async () => {
      const w = await mountPanel();
      const comments = useCommentsStore();
      press("c");
      expect(comments.commenting).toBe(false);

      usePreviewStore().setCanvas(true);
      await flushPromises();
      press("c");
      expect(comments.commenting).toBe(true);
      usePreviewStore().setDevice("desktop");
      await flushPromises();
      expect(comments.commenting).toBe(false);
      w.unmount();
    });

    it("F1.8: when no frame's page can take comments, the Comment button and the C shortcut stay off and the reason shows; they work again once the pages recover", async () => {
      const { w, comments } = await canvasPanel();
      const canvas = w.findComponent(PreviewCanvas);
      const UPDATE = "Remove the old Orso integration from this site";
      const off = { desktop: UPDATE, tablet: UPDATE, mobile: UPDATE };

      canvas.vm.$emit("reasons", off);
      await flushPromises();
      const button = w.get("[data-testid='board-comment']");
      expect(button.attributes("disabled")).toBeDefined();
      expect(w.get("[data-testid='board-comment-reason']").text()).toBe(UPDATE);
      press("c");
      await button.trigger("click");
      canvas.vm.$emit("key", { key: "c", editable: false, ctrlKey: false, metaKey: false, altKey: false });
      await flushPromises();
      expect(comments.commenting).toBe(false);

      canvas.vm.$emit("reasons", { desktop: null, tablet: null, mobile: null });
      await flushPromises();
      expect(w.get("[data-testid='board-comment']").attributes("disabled")).toBeUndefined();
      expect(w.find("[data-testid='board-comment-reason']").exists()).toBe(false);
      press("c");
      expect(comments.commenting).toBe(true);
      w.unmount();
    });

    it("F1.8: while one frame can still take a comment, the button and C work", async () => {
      const { w, comments } = await canvasPanel();
      const UPDATE = "Remove the old Orso integration from this site";
      w.findComponent(PreviewCanvas).vm.$emit("reasons", { desktop: UPDATE, tablet: null, mobile: UPDATE });
      await flushPromises();
      expect(w.get("[data-testid='board-comment']").attributes("disabled")).toBeUndefined();
      expect(w.find("[data-testid='board-comment-reason']").exists()).toBe(false);
      press("c");
      expect(comments.commenting).toBe(true);
      w.unmount();
    });

    it("F1.8: the tool is turned off when the pages go down while it is on", async () => {
      const { w, comments } = await canvasPanel();
      press("c");
      expect(comments.commenting).toBe(true);
      const down = "This page failed to build. Fix the error to comment.";
      w.findComponent(PreviewCanvas).vm.$emit("reasons", { desktop: down, tablet: down, mobile: down });
      await flushPromises();
      expect(comments.commenting).toBe(false);
      w.unmount();
    });

    it("F1.8: leaving the canvas clears the reasons, so the next canvas starts enabled", async () => {
      const { w, comments } = await canvasPanel();
      const down = "This page failed to build. Fix the error to comment.";
      w.findComponent(PreviewCanvas).vm.$emit("reasons", { desktop: down, tablet: down, mobile: down });
      await flushPromises();
      expect(comments.disabledReason).toBe(down);
      usePreviewStore().setDevice("desktop");
      await flushPromises();
      expect(comments.disabledReason).toBeNull();
      w.unmount();
    });

    it("turning the element picker on turns the comment tool off", async () => {
      const { w, comments } = await canvasPanel();
      press("c");
      await flushPromises();
      expect(comments.commenting).toBe(true);
      usePreviewStore().setPicking(true);
      await flushPromises();
      expect(comments.commenting).toBe(false);
      w.unmount();
    });

    it("F1.1: a key forwarded from inside a frame drives the tool, unless it was typed in a field of the page", async () => {
      const { w, comments } = await canvasPanel();
      const fromPage = (key: string, editable: boolean) =>
        w.findComponent(PreviewCanvas).vm.$emit("key", { key, editable, ctrlKey: false, metaKey: false, altKey: false });

      fromPage("c", true);
      expect(comments.commenting).toBe(false);
      fromPage("c", false);
      expect(comments.commenting).toBe(true);
      fromPage("v", true);
      expect(comments.commenting).toBe(true);
      fromPage("v", false);
      expect(comments.commenting).toBe(false);

      // And when the app's own focus is in a field (the chat box), the page's key is ignored too.
      const input = document.createElement("textarea");
      document.body.append(input);
      input.focus();
      fromPage("c", false);
      expect(comments.commenting).toBe(false);
      input.remove();
      w.unmount();
    });

    it("F1.3: a press inside the composer doesn't close it", async () => {
      const { w, comments } = await canvasPanel();
      press("c");
      comments.open({
        device: "desktop",
        path: "/",
        element: { label: "h1", tag: "<h1>", selector: "h1", text: "" },
        point: { x: 1, y: 2, cx: 1, cy: 2, fx: 0, fy: 0 },
      });
      await flushPromises();

      w.get("[data-testid='comment-text']").element.dispatchEvent(new Event("pointerdown", { bubbles: true }));

      expect(comments.composer).not.toBeNull();
      w.unmount();
    });

    it("F1.1: C and Esc do nothing while the preview is behind another tab (hidden and inert)", async () => {
      const { w, comments } = await canvasPanel();
      const root = w.get("[data-testid='preview-panel']").element as HTMLElement;
      root.parentElement!.setAttribute("inert", "");

      press("c");
      expect(comments.commenting).toBe(false);
      root.parentElement!.removeAttribute("inert");
      press("c");
      expect(comments.commenting).toBe(true);
      root.parentElement!.setAttribute("inert", "");
      press("Escape");
      expect(comments.commenting).toBe(true);
      w.unmount();
    });

    it("F1.3: a press anywhere outside the composer closes an empty one, and keeps one with text", async () => {
      const { w, comments } = await canvasPanel();
      const spot = {
        device: "desktop" as const,
        path: "/",
        element: { label: "h1", tag: "<h1>", selector: "h1", text: "" },
        point: { x: 1, y: 2, cx: 1, cy: 2, fx: 0, fy: 0 },
      };
      press("c");
      comments.open(spot);
      document.body.dispatchEvent(new Event("pointerdown", { bubbles: true }));
      expect(comments.composer).toBeNull();

      comments.open(spot);
      comments.setText("bigger");
      document.body.dispatchEvent(new Event("pointerdown", { bubbles: true }));
      expect(comments.composer?.text).toBe("bigger");
      w.unmount();
    });
  });

  describe("canvas pins", () => {
    const stored = (number: number, over: Record<string, unknown> = {}) => ({
      number, path: "/pricing", device: "desktop", selector: "h1", fx: 0, fy: 0, x: 10, y: 20, sessionId: `chat-${number}`, note: `note ${number}`, createdAt: 1, resolved: false, ...over,
    });
    const summary = (id: string) => ({ id, provider: "claude", kind: "chat", updatedAt: 1, live: false, running: false });

    /** A canvas on a project whose daemon has these pins and these chats. */
    async function pinPanel(pins: unknown[], chats: string[]) {
      const requests: string[] = [];
      vi.stubGlobal(
        "fetch",
        vi.fn(async (url: string, init?: RequestInit) => {
          requests.push(`${init?.method} ${new URL(url).pathname}`);
          if (init?.method === "PATCH") {
            const number = Number(new URL(url).pathname.split("/").pop());
            return new Response(JSON.stringify({ ...(pins as { number: number }[]).find((p) => p.number === number), resolved: JSON.parse(init.body as string).resolved }), { status: 200 });
          }
          return new Response(JSON.stringify(init?.method === "DELETE" ? { deleted: 1 } : { pins }), { status: 200 });
        }),
      );
      const w = await mountPanel("ready", { listChats: async () => ({ chats: chats.map(summary), running: null }) }, { attach: false });
      usePreviewStore().setCanvas(true);
      await flushPromises();
      return { w, requests, canvas: () => w.findComponent(PreviewCanvas), menu: usePinMenuStore(), chat: useChatStore() };
    }

    it("F2.2: the project's saved pins are fetched when the panel opens and handed to the canvas", async () => {
      const { w, requests, canvas } = await pinPanel([stored(1), stored(2)], ["chat-1", "chat-2"]);
      expect(requests).toContain("GET /api/projects/site-1/pins");
      expect((canvas().props("pins") as { number: number }[]).map((p) => p.number)).toEqual([1, 2]);
      w.unmount();
    });

    it("F2.1: clicking a pin opens its chat, selects it and shows its menu in the canvas", async () => {
      const { w, canvas, chat } = await pinPanel([stored(1), stored(2)], ["chat-1", "chat-2"]);

      canvas().vm.$emit("pin", "desktop", 2, { cx: 30, cy: 40 });
      await flushPromises();

      expect(chat.activeChatId("site-1")).toBe("chat-2");
      expect(canvas().props("menu")).toMatchObject({ number: 2, device: "desktop", cx: 30, cy: 40, note: "note 2", orphaned: false });
      w.unmount();
    });

    it("F2.3: a pin whose chat is gone shows the orphan state and leaves the chat panel alone", async () => {
      const { w, canvas, chat } = await pinPanel([stored(1)], ["chat-9"]);
      chat.setActive("site-1", "chat-9");

      canvas().vm.$emit("pin", "desktop", 1, { cx: 30, cy: 40 });
      await flushPromises();

      expect(canvas().props("menu")).toMatchObject({ orphaned: true, note: "note 1" });
      expect(chat.activeChatId("site-1")).toBe("chat-9");
      w.unmount();
    });

    it("F4.4: Delete pin removes the pin and closes the menu", async () => {
      const { w, canvas, requests } = await pinPanel([stored(1), stored(2)], ["chat-1", "chat-2"]);
      canvas().vm.$emit("pin", "desktop", 1, { cx: 30, cy: 40 });
      await flushPromises();

      canvas().vm.$emit("deletePin");
      await flushPromises();

      expect(requests).toContain("DELETE /api/projects/site-1/pins/1");
      expect((canvas().props("pins") as { number: number }[]).map((p) => p.number)).toEqual([2]);
      expect(canvas().props("menu")).toBeNull();
      w.unmount();
    });

    it("F4.1: Resolve hides the pin from the canvas's frames, closes the menu and leaves its chat listed", async () => {
      const { w, canvas, requests, chat } = await pinPanel([stored(1), stored(2)], ["chat-1", "chat-2"]);
      canvas().vm.$emit("pin", "desktop", 1, { cx: 30, cy: 40 });
      await flushPromises();
      expect(canvas().props("menu")).toMatchObject({ resolved: false });

      canvas().vm.$emit("resolvePin");
      await flushPromises();

      expect(requests).toContain("PATCH /api/projects/site-1/pins/1");
      expect(canvas().props("menu")).toBeNull();
      expect((canvas().props("pins") as { number: number; resolved: boolean }[]).map((p) => [p.number, p.resolved])).toEqual([[1, true], [2, false]]);
      expect(canvas().props("showResolved")).toBe(false);
      expect(chat.chats["site-1"]!.map((c) => c.id)).toEqual(["chat-1", "chat-2"]);
      expect(requests.filter((r) => r.includes("/chat"))).toEqual([]);
      w.unmount();
    });

    it("F4.2: the toolbar's Show resolved turns resolved pins on for the canvas, a resolved pin's menu offers Reopen, and Reopen makes it open", async () => {
      const { w, canvas, menu } = await pinPanel([stored(1, { resolved: true })], ["chat-1"]);
      expect(canvas().props("showResolved")).toBe(false);

      await w.get("[data-testid='board-show-resolved']").trigger("click");
      expect(canvas().props("showResolved")).toBe(true);
      expect(menu.showResolved).toBe(true);

      canvas().vm.$emit("pin", "desktop", 1, { cx: 30, cy: 40 });
      await flushPromises();
      expect(canvas().props("menu")).toMatchObject({ resolved: true });
      canvas().vm.$emit("reopenPin");
      await flushPromises();

      expect((canvas().props("pins") as { resolved: boolean }[])[0]!.resolved).toBe(false);
      expect(canvas().props("menu")).toBeNull();
      w.unmount();
    });

    it("F4.2: Show resolved is not remembered: nothing is saved, and the panel opened again has it off", async () => {
      const first = await pinPanel([stored(1, { resolved: true })], ["chat-1"]);
      const storageBefore = JSON.stringify({ ...localStorage });
      await first.w.get("[data-testid='board-show-resolved']").trigger("click");
      expect(first.menu.showResolved).toBe(true);
      expect(JSON.stringify({ ...localStorage })).toBe(storageBefore);
      expect(sessionStorage.length).toBe(0);
      first.w.unmount();

      // The app starts again: a new store, a new panel.
      const second = await pinPanel([stored(1, { resolved: true })], ["chat-1"]);
      expect(second.canvas().props("showResolved")).toBe(false);
      expect(second.w.get("[data-testid='board-show-resolved']").attributes("aria-pressed")).toBe("false");
      second.w.unmount();
    });

    it("F4.3: a finished turn in a pin's session leaves a resolved pin resolved and an open pin open, in the panel the designer sees", async () => {
      const { w, canvas, requests } = await pinPanel([stored(1, { resolved: true }), stored(2)], ["chat-1", "chat-2"]);
      await w.get("[data-testid='board-show-resolved']").trigger("click");
      const before = JSON.parse(JSON.stringify(canvas().props("pins")));
      requests.length = 0;

      hDaemon.daemon.emit({ type: "chat.turn", projectId: "site-1", chatId: "chat-1" } as never);
      await flushPromises();

      expect(canvas().props("pins")).toEqual(before);
      expect((canvas().props("pins") as { number: number; resolved: boolean }[]).map((p) => [p.number, p.resolved])).toEqual([[1, true], [2, false]]);
      expect(canvas().props("showResolved")).toBe(true);
      expect(requests.filter((r) => /^(PATCH|DELETE|POST|PUT)/.test(r))).toEqual([]);
      w.unmount();
    });

    it("the menu closes on Esc, on a press outside it, and when the canvas is left; a press inside it keeps it", async () => {
      const { w, canvas, menu } = await pinPanel([stored(1)], ["chat-1"]);
      const open = async () => {
        canvas().vm.$emit("pin", "desktop", 1, { cx: 30, cy: 40 });
        await flushPromises();
      };

      await open();
      w.get("[data-testid='pin-menu']").element.dispatchEvent(new Event("pointerdown", { bubbles: true }));
      expect(menu.selected).not.toBeNull();

      document.body.dispatchEvent(new Event("pointerdown", { bubbles: true }));
      expect(menu.selected).toBeNull();

      await open();
      window.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
      expect(menu.selected).toBeNull();

      await open();
      canvas().vm.$emit("key", { key: "Escape", editable: false, ctrlKey: false, metaKey: false, altKey: false });
      expect(menu.selected).toBeNull();

      await open();
      usePreviewStore().setDevice("desktop");
      await flushPromises();
      expect(menu.selected).toBeNull();
      w.unmount();
    });
  });

  it("outlines a device-sized preview so its edge is visible", async () => {
    const w = await mountPanel();
    const store = usePreviewStore();
    const boundary = () => w.find("[data-testid='preview-boundary']");
    expect(boundary().exists()).toBe(false);
    store.setDevice("tablet");
    await flushPromises();
    expect(boundary().exists()).toBe(true);
    store.setDevice("desktop");
    await flushPromises();
    expect(boundary().exists()).toBe(false);
    w.unmount();
  });

  it("toggles RTL and dark mode for the frame", async () => {
    const w = await mountPanel("ready", {}, { attach: true });
    const { sent } = await bridgeWindow(w);
    const store = usePreviewStore();
    const trigger = () =>
      w.findAllComponents(UButton).find((b) => b.attributes("data-testid") === "preview-appearance")!;
    expect(frameEl(w).style.colorScheme).toBe("light");
    expect(trigger().props("variant")).toBe("ghost");
    store.toggleDark();
    await flushPromises();
    expect(frameEl(w).style.colorScheme).toBe("dark");
    expect(trigger().props("variant")).toBe("soft");
    expect(localStorage.getItem("orso.preview.dark")).toBe("true");
    expect(sent.at(-1)).toEqual({
      message: { type: "orso:preview", op: "appearance", rtl: false, dark: true },
      origin: ORIGIN(),
    });
    w.unmount();
  });

  it("remounts the iframe on manual reload", async () => {
    const w = await mountPanel();
    const before = w.find("iframe").element;
    await w.find("[aria-label='Reload preview']").trigger("click");
    await flushPromises();
    expect(w.find("iframe").element).not.toBe(before);
    w.unmount();
  });

  it("reflects devserver.status on the status dot and shows the frame when ready", async () => {
    const w = await mountPanel("starting");
    expect(w.find("[data-testid='status-dot']").attributes("data-state")).toBe("starting");
    expect(w.find("iframe").exists()).toBe(false);
    expect(w.find("[data-testid='preview-starting'] [aria-label='Loading']").exists()).toBe(true);
    hDaemon.daemon.emit({ type: "devserver.status", projectId: "site-1", state: "ready", port: 4000 });
    await flushPromises();
    expect(w.find("[data-testid='status-dot']").attributes("data-state")).toBe("ready");
    expect(w.find("iframe").exists()).toBe(true);
    w.unmount();
  });

  it("offers a restart when the dev server crashed", async () => {
    const restartDevserver = vi.fn(async () => ({}));
    const w = await mountPanel("crashed", { restartDevserver });
    expect(w.find("[data-testid='status-dot']").attributes("data-state")).toBe("crashed");
    expect(w.find("iframe").exists()).toBe(false);
    await w.find("[role='alert'] button").trigger("click");
    await flushPromises();
    expect(restartDevserver).toHaveBeenCalledWith("site-1");
    w.unmount();
  });

  it("drops event-derived status and reloads the frame on events.lagged", async () => {
    const w = await mountPanel("ready");
    hDaemon.daemon.emit({ type: "devserver.status", projectId: "site-1", state: "crashed" });
    await flushPromises();
    expect(w.find("[data-testid='status-dot']").attributes("data-state")).toBe("crashed");
    hDaemon.daemon.emit({ type: "events.lagged", missed: 4 });
    await flushPromises();
    expect(w.find("[data-testid='status-dot']").attributes("data-state")).toBe("ready");
    expect(w.find("iframe").exists()).toBe(true);
    w.unmount();
  });

  it("remounts the iframe on preview.reload for this project", async () => {
    const w = await mountPanel("ready");
    const before = usePreviewStore().reloadNonce;
    hDaemon.daemon.emit({ type: "preview.reload", projectId: "other" });
    await flushPromises();
    expect(usePreviewStore().reloadNonce).toBe(before);
    hDaemon.daemon.emit({ type: "preview.reload", projectId: "site-1" });
    await flushPromises();
    expect(usePreviewStore().reloadNonce).toBe(before + 1);
    expect(w.find("iframe").exists()).toBe(true);
    w.unmount();
  });

  it("offers to have the agent fix a crashed dev server", async () => {
    const w = await mountPanel("ready");
    hDaemon.daemon.emit({
      type: "devserver.status",
      projectId: "site-1",
      state: "crashed",
      message: "Cannot find module 'astro'",
    });
    await flushPromises();
    await w.find("[data-testid='fix-crash']").trigger("click");
    const [message] = useAgentOutboxStore().messages;
    expect(message).toMatchObject({ kind: "text" });
    expect(message && "text" in message && message.text).toContain("Cannot find module 'astro'");
    expect(message && "submit" in message).toBe(false);
    w.unmount();
  });

  it("ignores status events for other projects", async () => {
    const w = await mountPanel("ready");
    hDaemon.daemon.emit({ type: "devserver.status", projectId: "other", state: "crashed" });
    await flushPromises();
    expect(w.find("[data-testid='status-dot']").attributes("data-state")).toBe("ready");
    w.unmount();
  });

  describe("the agent using the preview", () => {
    /** Reduced motion: no glide, so the steps happen without long waits. */
    const still = () =>
      vi.spyOn(window, "matchMedia").mockImplementation(
        (q: string) => ({ matches: q.includes("reduce"), media: q, addEventListener() {}, removeEventListener() {} }) as unknown as MediaQueryList,
      );
    const ops = (sent: { message: Record<string, unknown> }[]) => sent.map((s) => s.message.op);

    it("finds the element, shows the pointer and glow, clicks, and answers the daemon", async () => {
      still();
      const answerAction = vi.fn(async () => ({ ok: true }));
      const claimAction = vi.fn(async () => ({ ok: true }));
      const w = await mountPanel("ready", { answerAction, claimAction }, { attach: true });
      const { sent } = await bridgeWindow(w);
      hDaemon.daemon.emit({ type: "preview.act", projectId: "site-1", requestId: "r1", action: "click", selector: "#buy", text: "" });
      await flushPromises();
      expect(ops(sent)).toContain("act:find");
      const find = sent.find((s) => s.message.op === "act:find")!.message;
      expect(find).toMatchObject({ action: "click", selector: "#buy" });
      expect(w.find("[data-testid='preview-agent-glow']").exists()).toBe(true);
      expect(w.text()).toContain("The assistant is using the preview");

      fromFrame(w, { op: "act:at", id: find.id, x: 140, y: 50, element: "<button> Buy", name: "Buy" });
      await vi.waitFor(() => expect(ops(sent)).toContain("act:do"));
      const act = sent.find((s) => s.message.op === "act:do")!.message;
      expect(act).toMatchObject({ action: "click", x: 140, y: 50 });
      expect(w.find("[data-testid='preview-agent-pointer']").exists()).toBe(true);
      expect(w.text()).toContain("Clicking Buy");

      fromFrame(w, { op: "act:done", id: act.id });
      await vi.waitFor(() => expect(answerAction).toHaveBeenCalledWith("site-1", "r1", { action: "click", element: "<button> Buy" }));
      await vi.waitFor(() => expect(w.find("[data-testid='preview-agent-glow']").exists()).toBe(false));
      w.unmount();
    });

    it("passes the page's reason back when it can't act, and ignores another project's request", async () => {
      still();
      const answerAction = vi.fn(async () => ({ ok: true }));
      const claimAction = vi.fn(async () => ({ ok: true }));
      const w = await mountPanel("ready", { answerAction, claimAction }, { attach: true });
      const { sent } = await bridgeWindow(w);
      hDaemon.daemon.emit({ type: "preview.act", projectId: "other", requestId: "r0", action: "click", selector: "#a", text: "" });
      await flushPromises();
      expect(ops(sent)).not.toContain("act:find");

      hDaemon.daemon.emit({ type: "preview.act", projectId: "site-1", requestId: "r2", action: "type", selector: "#q", text: "hi" });
      await flushPromises();
      expect(ops(sent)).toContain("act:find");
      const find = sent.find((s) => s.message.op === "act:find")!.message;
      fromFrame(w, { op: "act:at", id: find.id, error: 'Nothing on the page matches "#q".' });
      await vi.waitFor(() => expect(answerAction).toHaveBeenCalledWith("site-1", "r2", { error: 'Nothing on the page matches "#q".' }));
      expect(ops(sent)).not.toContain("act:do");
      w.unmount();
    });

    it("acts only once it has claimed the request, so two open windows don't both click", async () => {
      still();
      const answerAction = vi.fn(async () => ({ ok: true }));
      const claimAction = vi.fn(async () => {
        throw new Error("another window is taking this action");
      });
      const w = await mountPanel("ready", { answerAction, claimAction }, { attach: true });
      const { sent } = await bridgeWindow(w);
      hDaemon.daemon.emit({ type: "preview.act", projectId: "site-1", requestId: "r3", action: "click", selector: "#buy", text: "" });
      await flushPromises();
      expect(claimAction).toHaveBeenCalledWith("site-1", "r3");
      expect(ops(sent)).not.toContain("act:find");
      expect(answerAction).not.toHaveBeenCalled();
      expect(w.find("[data-testid='preview-agent-glow']").exists()).toBe(false);
      w.unmount();
    });

    it("types the agent's text into the field it found", async () => {
      still();
      const answerAction = vi.fn(async () => ({ ok: true }));
      const claimAction = vi.fn(async () => ({ ok: true }));
      const w = await mountPanel("ready", { answerAction, claimAction }, { attach: true });
      const { sent } = await bridgeWindow(w);
      hDaemon.daemon.emit({ type: "preview.act", projectId: "site-1", requestId: "r4", action: "type", selector: "#q", text: "hi there" });
      await flushPromises();
      expect(ops(sent)).toContain("act:find");
      const find = sent.find((s) => s.message.op === "act:find")!.message;
      fromFrame(w, { op: "act:at", id: find.id, x: 10, y: 20, element: "<input> Search", name: "Search" });
      await vi.waitFor(() => expect(ops(sent)).toContain("act:do"));
      const act = sent.find((s) => s.message.op === "act:do")!.message;
      expect(act).toMatchObject({ action: "type", text: "hi there", find: find.id });
      expect(w.text()).toContain("Typing into Search");
      fromFrame(w, { op: "act:done", id: act.id });
      await vi.waitFor(() => expect(answerAction).toHaveBeenCalledWith("site-1", "r4", { action: "type", element: "<input> Search" }));
      w.unmount();
    });

    it("gives up within its time limit and never clicks after the daemon stopped waiting", async () => {
      still();
      const answerAction = vi.fn(async () => ({ ok: true }));
      const claimAction = vi.fn(async () => ({ ok: true }));
      const w = await mountPanel("ready", { answerAction, claimAction }, { attach: true });
      const { sent } = await bridgeWindow(w);
      vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "Date"] });
      try {
        hDaemon.daemon.emit({ type: "preview.act", projectId: "site-1", requestId: "r5", action: "click", selector: "#slow", text: "" });
        await flushPromises();
        expect(ops(sent)).toContain("act:find");
        const find = sent.find((s) => s.message.op === "act:find")!.message;
        // The daemon waits 9 s; the window must have answered before then.
        await vi.advanceTimersByTimeAsync(7500);
        expect(answerAction).toHaveBeenCalledWith("site-1", "r5", { error: expect.stringMatching(/didn't answer/) });
        // The page answers late: nothing is clicked.
        fromFrame(w, { op: "act:at", id: find.id, x: 1, y: 1, element: "<a>", name: "a" });
        await vi.advanceTimersByTimeAsync(2000);
        expect(ops(sent)).not.toContain("act:do");
      } finally {
        vi.useRealTimers();
      }
      w.unmount();
    });

    it("opens the page the agent asks for", async () => {
      const w = await mountPanel("ready");
      hDaemon.daemon.emit({ type: "preview.navigate", projectId: "other", path: "/nope" });
      hDaemon.daemon.emit({ type: "preview.navigate", projectId: "site-1", path: "/blog?page=2" });
      await flushPromises();
      expect(address(w)).toBe("/blog?page=2");
      expect(frameEl(w).src).toContain("/blog?page=2");
      w.unmount();
    });
  });
});

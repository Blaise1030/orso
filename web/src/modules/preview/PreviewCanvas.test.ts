// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises, mount } from "@vue/test-utils";
import { defineComponent, h } from "vue";
import { TooltipProvider } from "reka-ui";
import PreviewCanvas from "./PreviewCanvas.vue";

/** happy-dom has no layout, so frames never intersect on their own; tests decide what is seen. */
class FakeObserver {
  static all: FakeObserver[] = [];
  targets = new Set<Element>();
  cb: IntersectionObserverCallback;
  constructor(cb: IntersectionObserverCallback) {
    this.cb = cb;
    FakeObserver.all.push(this);
  }
  observe(el: Element) {
    this.targets.add(el);
  }
  unobserve(el: Element) {
    this.targets.delete(el);
  }
  disconnect() {
    this.targets.clear();
  }
  /** Bring the frames for these devices into view. */
  static show(...devices: string[]) {
    for (const o of FakeObserver.all) {
      const entries = [...o.targets]
        .filter((t) => devices.includes((t as HTMLElement).dataset.device!))
        .map((target) => ({ target, isIntersecting: true }) as unknown as IntersectionObserverEntry);
      if (entries.length) o.cb(entries, o as unknown as IntersectionObserver);
    }
  }
}

beforeEach(() => {
  FakeObserver.all = [];
  vi.stubGlobal("IntersectionObserver", FakeObserver);
});
afterEach(() => vi.unstubAllGlobals());

const HREF = "http://localhost:56066/about?t=pt";

function mountBoard(props: Partial<{ href: string; dark: boolean; reloadKey: string }> = {}) {
  const emitted: string[] = [];
  const Host = defineComponent({
    setup: () => () =>
      h(TooltipProvider, null, {
        default: () =>
          h(PreviewCanvas, {
            href: HREF,
            dark: false,
            reloadKey: "k1",
            ...props,
            onOpen: (d: string) => emitted.push(d),
          }),
      }),
  });
  return { w: mount(Host, { attachTo: document.body }), emitted };
}

describe("PreviewCanvas", () => {
  it("lays out a labelled frame per device and loads none until it comes into view", async () => {
    const { w } = mountBoard();
    await flushPromises();
    for (const [device, size] of [["desktop", "1440 × 900"], ["tablet", "768 × 1024"], ["mobile", "390 × 844"]]) {
      expect(w.get(`[data-testid='board-label-${device}']`).text()).toContain(size);
    }
    expect(w.findAll("iframe")).toHaveLength(0);

    FakeObserver.show("desktop", "mobile");
    await flushPromises();
    expect(w.find("[data-testid='board-iframe-desktop']").attributes("src")).toBe(HREF);
    expect(w.find("[data-testid='board-iframe-mobile']").exists()).toBe(true);
    expect(w.find("[data-testid='board-iframe-tablet']").exists()).toBe(false);
    w.unmount();
  });

  it("keeps idle frames covered so the board gets the wheel; a click makes one interactive", async () => {
    const { w } = mountBoard();
    FakeObserver.show("desktop", "tablet", "mobile");
    await flushPromises();
    for (const d of ["desktop", "tablet", "mobile"]) {
      expect(w.find(`[data-testid='board-activate-${d}']`).exists()).toBe(true);
    }
    await w.get("[data-testid='board-activate-tablet']").trigger("click");
    expect(w.find("[data-testid='board-activate-tablet']").exists()).toBe(false);
    expect(w.get("[data-testid='board-frame-tablet']").attributes("data-active")).toBe("");
    expect(w.find("[data-testid='board-activate-desktop']").exists()).toBe(true);

    await w.get("[data-testid='preview-board']").trigger("keydown", { key: "Escape" });
    expect(w.find("[data-testid='board-activate-tablet']").exists()).toBe(true);
    w.unmount();
  });

  it("hands the bridge the active frame, and activates Desktop when picking starts", async () => {
    const targets: (string | null)[] = [];
    const Host = defineComponent({
      props: { picking: Boolean },
      setup: (p) => () =>
        h(TooltipProvider, null, {
          default: () =>
            h(PreviewCanvas, {
              href: HREF,
              dark: false,
              reloadKey: "k",
              picking: p.picking,
              onTarget: (el: HTMLIFrameElement | null) => targets.push(el?.dataset.testid ?? null),
            }),
        }),
    });
    const w = mount(Host, { props: { picking: false }, attachTo: document.body });
    await flushPromises();
    expect(targets.at(-1)).toBeNull();

    await w.setProps({ picking: true });
    await flushPromises();
    // Desktop is loaded and active, so it takes the picker's click.
    expect(w.find("[data-testid='board-activate-desktop']").exists()).toBe(false);
    expect(targets.at(-1)).toBe("board-iframe-desktop");

    FakeObserver.show("mobile");
    await flushPromises();
    await w.get("[data-testid='board-activate-mobile']").trigger("click");
    await flushPromises();
    expect(targets.at(-1)).toBe("board-iframe-mobile");
    w.unmount();
  });

  it("opens a device on its own when its label is double-clicked", async () => {
    const { w, emitted } = mountBoard();
    await w.get("[data-testid='board-label-mobile']").trigger("dblclick");
    expect(emitted).toEqual(["mobile"]);
    w.unmount();
  });

  it("pans on scroll and zooms on a pinch without re-rendering the frames", async () => {
    const { w } = mountBoard();
    FakeObserver.show("desktop");
    await flushPromises();
    const iframe = w.get("[data-testid='board-iframe-desktop']").element;
    const board = w.get("[data-testid='preview-board']").element as HTMLElement;
    const worldEl = board.firstElementChild as HTMLElement;
    const raf = () => new Promise((r) => requestAnimationFrame(() => r(null)));

    await raf();
    const start = worldEl.style.transform;
    board.dispatchEvent(new WheelEvent("wheel", { deltaX: 0, deltaY: 40, cancelable: true }));
    await raf();
    expect(worldEl.style.transform).not.toBe(start);
    // Moving the board shields the frames from input until it settles.
    expect(board.dataset.moving).toBe("");

    const fit = w.get("[data-testid='board-fit']");
    const before = fit.text();
    // A trackpad pinch is a ctrl+wheel. happy-dom drops `ctrlKey` from WheelEvent's init, so set it.
    const pinch = new WheelEvent("wheel", { deltaY: -40, cancelable: true });
    Object.defineProperty(pinch, "ctrlKey", { value: true });
    board.dispatchEvent(pinch);
    await raf();
    await flushPromises();
    expect(fit.text()).not.toBe(before);
    // Same element: pan and zoom never remount (and so never reload) a frame.
    expect(w.get("[data-testid='board-iframe-desktop']").element).toBe(iframe);
    w.unmount();
  });

  it("grows a frame to the full page height its page reports, from that frame only", async () => {
    const ORIGIN = "http://localhost:56066";
    const Host = defineComponent({
      setup: () => () =>
        h(TooltipProvider, null, {
          default: () => h(PreviewCanvas, { href: HREF, dark: false, reloadKey: "k", origin: ORIGIN }),
        }),
    });
    const w = mount(Host, { attachTo: document.body });
    FakeObserver.show("desktop", "mobile");
    await flushPromises();
    const frame = (d: string) => w.get(`[data-testid='board-frame-${d}']`).element as HTMLElement;
    // happy-dom loads no frame pages, so give each frame a window of its own to report from.
    const windows: Record<string, object> = {};
    for (const d of ["desktop", "mobile"]) {
      windows[d] = {};
      Object.defineProperty(w.get(`[data-testid='board-iframe-${d}']`).element, "contentWindow", { value: windows[d] });
    }
    const win = (d: string) => windows[d] as Window;
    const report = (d: string, height: number, origin = ORIGIN) =>
      window.dispatchEvent(
        new MessageEvent("message", { origin, source: win(d), data: { type: "orso:preview", op: "size", height } }),
      );
    expect(frame("desktop").style.height).toBe("900px");

    report("desktop", 4321);
    await flushPromises();
    expect(frame("desktop").style.height).toBe("4321px");
    expect(frame("mobile").style.height).toBe("844px");

    // Another origin is ignored; a runaway page is capped; a short page keeps the device height.
    report("mobile", 5000, "http://evil.test");
    report("desktop", 99999);
    await flushPromises();
    expect(frame("mobile").style.height).toBe("844px");
    expect(frame("desktop").style.height).toBe("20000px");
    report("mobile", 300);
    await flushPromises();
    expect(frame("mobile").style.height).toBe("844px");
    w.unmount();
  });

  it("switches between full page height and the device's own screen height, and remembers it", async () => {
    const ORIGIN = "http://localhost:56066";
    const Host = defineComponent({
      setup: () => () =>
        h(TooltipProvider, null, {
          default: () => h(PreviewCanvas, { href: HREF, dark: false, reloadKey: "k", origin: ORIGIN }),
        }),
    });
    const w = mount(Host, { attachTo: document.body });
    FakeObserver.show("desktop");
    await flushPromises();
    const frame = () => w.get("[data-testid='board-frame-desktop']").element as HTMLElement;
    const iframe = () => w.get("[data-testid='board-iframe-desktop']").element as HTMLIFrameElement;
    const posted: unknown[] = [];
    const give = (el: HTMLIFrameElement) => {
      const win = { postMessage: (m: unknown) => posted.push(m) };
      Object.defineProperty(el, "contentWindow", { value: win, configurable: true });
      return win as unknown as Window;
    };
    let win = give(iframe());
    const report = (height: number) =>
      window.dispatchEvent(
        new MessageEvent("message", { origin: ORIGIN, source: win, data: { type: "orso:preview", op: "size", height } }),
      );
    const toggle = w.get("[data-testid='board-height']");
    expect(toggle.attributes("aria-pressed")).toBe("true");
    report(4321);
    await flushPromises();
    expect(frame().style.height).toBe("4321px");

    // Screen height: the frame is the device's height and its page scrolls inside it, so the
    // page is loaded afresh (its viewport units unpinned) and never asked for its full height.
    const before = iframe();
    await toggle.trigger("click");
    await flushPromises();
    expect(toggle.attributes("aria-pressed")).toBe("false");
    expect(frame().style.height).toBe("900px");
    expect(iframe()).not.toBe(before);
    win = give(iframe());
    posted.length = 0;
    await w.get("[data-testid='board-iframe-desktop']").trigger("load");
    expect(posted).not.toContainEqual(expect.objectContaining({ op: "fullpage" }));
    report(4321);
    await flushPromises();
    expect(frame().style.height).toBe("900px");
    expect(localStorage.getItem("orso.preview.canvas.fullHeight")).toBe("false");
    w.unmount();
    localStorage.removeItem("orso.preview.canvas.fullHeight");
  });

  it("reloads loaded frames when the reload key changes", async () => {
    const Host = defineComponent({
      props: { k: String },
      setup: (p) => () =>
        h(TooltipProvider, null, { default: () => h(PreviewCanvas, { href: HREF, dark: false, reloadKey: p.k! }) }),
    });
    const w = mount(Host, { props: { k: "a" }, attachTo: document.body });
    FakeObserver.show("desktop");
    await flushPromises();
    const first = w.get("[data-testid='board-iframe-desktop']").element;
    await w.setProps({ k: "b" });
    expect(w.get("[data-testid='board-iframe-desktop']").element).not.toBe(first);
    w.unmount();
  });

  describe("comments", () => {
    const ORIGIN = "http://localhost:56066";
    const element = { label: "h1.title", tag: '<h1 class="title">', selector: "body > main > h1", text: "Pricing" };
    const point = { x: 120, y: 1080, cx: 100, cy: 80, fx: 0.1, fy: 0.5 };

    /** A board whose frames are loaded and whose windows record what the board posts to them. */
    async function commentBoard(props: Record<string, unknown> = {}) {
      const emitted: Record<string, unknown[][]> = {};
      const record = (name: string) => (...args: unknown[]) => (emitted[name] ??= []).push(args);
      const Host = defineComponent({
        props: { extra: { type: Object, default: () => ({}) } },
        setup: (p) => () =>
          h(TooltipProvider, null, {
            default: () =>
              h(PreviewCanvas, {
                href: HREF,
                dark: false,
                reloadKey: "k",
                origin: ORIGIN,
                ...props,
                ...p.extra,
                onSpot: record("spot"),
                onKey: record("key"),
                onToggleComment: record("toggleComment"),
                onText: record("text"),
                onSubmit: record("submit"),
                onDismiss: record("dismiss"),
                onDiscard: record("discard"),
                onPin: record("pin"),
                onDeletePin: record("deletePin"),
                onClosePin: record("closePin"),
                onResolvePin: record("resolvePin"),
                onReopenPin: record("reopenPin"),
                onToggleResolved: record("toggleResolved"),
                onReasons: record("reasons"),
              }),
          }),
      });
      const w = mount(Host, { attachTo: document.body });
      FakeObserver.show("desktop", "tablet", "mobile");
      await flushPromises();
      const posted: Record<string, Record<string, unknown>[]> = { desktop: [], tablet: [], mobile: [] };
      const windows: Record<string, object> = {};
      for (const d of ["desktop", "tablet", "mobile"]) {
        windows[d] = { postMessage: (m: Record<string, unknown>, origin: string) => posted[d]!.push({ ...m, origin }) };
        Object.defineProperty(w.get(`[data-testid='board-iframe-${d}']`).element, "contentWindow", { value: windows[d] });
      }
      const send = (d: string, data: Record<string, unknown>, origin = ORIGIN) =>
        window.dispatchEvent(
          new MessageEvent("message", { origin, source: windows[d] as Window, data: { type: "orso:preview", ...data } }),
        );
      const ops = (d: string) => posted[d]!.map((m) => m.op);
      return { w, emitted, posted, send, ops };
    }

    it("F1.1: the toolbar's Comment button shows whether the tool is on and asks to toggle it", async () => {
      const { w, emitted } = await commentBoard();
      const button = w.get("[data-testid='board-comment']");
      expect(button.attributes("aria-pressed")).toBe("false");
      await button.trigger("click");
      expect(emitted.toggleComment).toHaveLength(1);
      await w.setProps({ extra: { commenting: true } });
      expect(w.get("[data-testid='board-comment']").attributes("aria-pressed")).toBe("true");
      w.unmount();
    });

    it("F1.2: with the tool on no frame is covered, so the first click on any frame lands, and every frame is armed", async () => {
      const { w, ops } = await commentBoard();
      expect(w.find("[data-testid='board-activate-tablet']").exists()).toBe(true);

      await w.setProps({ extra: { commenting: true } });

      for (const d of ["desktop", "tablet", "mobile"]) {
        expect(w.find(`[data-testid='board-activate-${d}']`).exists(), d).toBe(false);
        expect(ops(d), d).toEqual(["pick:start"]);
      }
      await w.setProps({ extra: { commenting: false } });
      for (const d of ["desktop", "tablet", "mobile"]) expect(ops(d), d).toEqual(["pick:start", "pick:stop"]);
      expect(w.find("[data-testid='board-activate-tablet']").exists()).toBe(true);
      w.unmount();
    });

    it("F1.2: the armed frames are told it is comment mode, and only the page's origin is addressed", async () => {
      const { w, posted } = await commentBoard();
      await w.setProps({ extra: { commenting: true } });
      expect(posted.tablet![0]).toMatchObject({ type: "orso:preview", op: "pick:start", comment: true, origin: ORIGIN });
      w.unmount();
    });

    it("F1.2: a click in a frame opens a composer for that frame, with its page, element and picture", async () => {
      const { w, emitted, send } = await commentBoard({ commenting: true });

      send("tablet", {
        op: "pick",
        element: { ...element, screenshot: "data:image/png;base64,AAAA" },
        point,
        path: "/pricing",
      });

      expect(emitted.spot).toEqual([
        [{ device: "tablet", path: "/pricing", element, point }, "data:image/png;base64,AAAA"],
      ]);
      w.unmount();
    });

    it("F1.2: only comment-mode picks from the page's origin, while the tool is on, open a composer", async () => {
      const { w, emitted, send } = await commentBoard({ commenting: true });
      send("tablet", { op: "pick", element, point, path: "/" }, "http://evil.test");
      send("tablet", { op: "pick", element });
      expect(emitted.spot).toBeUndefined();

      await w.setProps({ extra: { commenting: false } });
      send("tablet", { op: "pick", element, point, path: "/" });
      expect(emitted.spot).toBeUndefined();
      w.unmount();
    });

    it("F1.1: a shortcut key pressed inside a frame is passed up with whether it was typing", async () => {
      const { w, emitted, send } = await commentBoard();
      send("mobile", { op: "key", key: "c", editable: false });
      send("mobile", { op: "key", key: "v", editable: true });
      send("mobile", { op: "key", key: "c", editable: false }, "http://evil.test");
      expect(emitted.key).toEqual([
        [{ key: "c", editable: false, ctrlKey: false, metaKey: false, altKey: false }],
        [{ key: "v", editable: true, ctrlKey: false, metaKey: false, altKey: false }],
      ]);
      w.unmount();
    });

    it("a frame that loads while the tool is on is armed, and gets its pins", async () => {
      const pins = [
        { number: 1, path: "/pricing", device: "desktop", selector: "body > h1", fx: 0.25, fy: 0.5, x: 10, y: 20, sessionId: "c", note: "bigger", createdAt: 1, resolved: false },
      ];
      const { w, ops, posted } = await commentBoard({ commenting: true, pins });
      await w.get("[data-testid='board-iframe-desktop']").trigger("load");
      expect(ops("desktop")).toContain("pick:start");
      expect(posted.desktop!.find((m) => m.op === "pins")).toMatchObject({
        pins: [{ id: "1", n: 1, path: "/pricing", x: 10, y: 20, kind: "comment", title: "bigger", selector: "body > h1", fx: 0.25, fy: 0.5 }],
      });
      w.unmount();
    });

    it("each frame is sent only its own pins, and not resolved ones, whenever they change", async () => {
      const pin = (number: number, device: string, resolved = false) => ({
        number, path: "/", device, selector: "h1", fx: 0, fy: 0, x: 1, y: 2, sessionId: "c", note: `n${number}`, createdAt: 1, resolved,
      });
      const { w, posted } = await commentBoard();
      await w.setProps({ extra: { pins: [pin(1, "desktop"), pin(2, "tablet"), pin(3, "tablet", true)] } });

      const last = (d: string) => (posted[d]!.filter((m) => m.op === "pins").at(-1) as { pins: { n: number }[] }).pins.map((p) => p.n);
      expect(last("desktop")).toEqual([1]);
      expect(last("tablet")).toEqual([2]);
      expect(last("mobile")).toEqual([]);
      w.unmount();
    });

    it("tells the frames the board's zoom with the pins, and again after the board is zoomed", async () => {
      vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "requestAnimationFrame", "cancelAnimationFrame"] });
      try {
        const pin = { number: 1, path: "/", device: "desktop", selector: "h1", fx: 0, fy: 0, x: 1, y: 2, sessionId: "c", note: "n", createdAt: 1, resolved: false };
        const { w, posted } = await commentBoard({ pins: [pin] });
        const scales = () => posted.desktop!.filter((m) => m.op === "pins").map((m) => m.scale as number);
        await w.get("[data-testid='board-iframe-desktop']").trigger("load");
        const first = scales().at(-1)!;
        expect(first).toBeGreaterThan(0);

        await w.get("button[aria-label='Zoom in']").trigger("click");
        await vi.advanceTimersByTimeAsync(300);

        expect(scales().at(-1)).toBeCloseTo(first * 1.25, 5);
        w.unmount();
      } finally {
        vi.useRealTimers();
      }
    });

    it("draws the open composer inside the frame that was clicked, at the click, and reports what is typed, Enter-submit and Esc", async () => {
      const composer = { device: "tablet", path: "/", element, point, text: "make it bigger" };
      const { w, emitted } = await commentBoard({ commenting: true, composer });

      expect(w.find("[data-testid='board-frame-desktop'] [data-testid='comment-composer']").exists()).toBe(false);
      const box = w.get("[data-testid='board-frame-tablet'] [data-testid='comment-composer']");
      // The board's zoom here is whatever it fitted to, so check the placement rather than the click's pixels:
      // inside the tablet frame (768 wide), and that frame raised above its neighbours.
      const style = box.attributes("style") ?? "";
      const left = Number(/left: (-?[\d.]+)px/.exec(style)?.[1]);
      const scale = Number(/scale\(([\d.]+)\)/.exec(style)?.[1]);
      expect(left).toBeGreaterThanOrEqual(0);
      expect(left + 288 * scale).toBeLessThanOrEqual(768 + 0.001);
      expect(style).toContain("top: 80px");
      expect(w.get("[data-testid='board-frame-tablet']").classes()).toContain("z-10");
      expect(w.get("[data-testid='board-frame-desktop']").classes()).not.toContain("z-10");
      expect(w.get("[data-testid='comment-element']").text()).toContain("h1.title");

      const text = w.get("[data-testid='comment-text']");
      await text.setValue("bigger please");
      expect(emitted.text).toEqual([["bigger please"]]);
      await text.trigger("keydown", { key: "Escape" });
      expect(emitted.dismiss).toHaveLength(1);
      await w.get("[data-testid='comment-submit']").trigger("click");
      expect(emitted.submit).toHaveLength(1);
      await w.get("[data-testid='comment-cancel']").trigger("click");
      expect(emitted.discard).toHaveLength(1);
      w.unmount();
    });

    it("F1.7: shows the error beside the text it kept, and won't submit an empty note", async () => {
      const composer = { device: "desktop", path: "/", element, point, text: "" };
      const { w } = await commentBoard({ commenting: true, composer, commentError: "Set up your assistant to start chatting" });
      expect(w.get("[data-testid='comment-error']").text()).toBe("Set up your assistant to start chatting");
      expect(w.get("[data-testid='comment-submit']").attributes("disabled")).toBeDefined();
      await w.setProps({ extra: { composer: { ...composer, text: "hi" }, commenting: true } });
      expect(w.get("[data-testid='comment-submit']").attributes("disabled")).toBeUndefined();
      w.unmount();
    });

    describe("F1.8: a frame whose page can't take comments says why", () => {
      const UPDATE = "Remove the old Orso integration from this site";
      const BUILD = "This page failed to build. Fix the error to comment.";
      const NOT_RUNNING = "This page isn't running: it failed to build, or the dev server is stopped.";
      const ready = (version: number) => ({ op: "ready", version, capture: true });
      const reason = (w: { find: (s: string) => { exists(): boolean; text(): string } }, d: string) => {
        const el = w.find(`[data-testid='board-frame-reason-${d}']`);
        return el.exists() ? el.text() : null;
      };
      const lastReasons = (emitted: Record<string, unknown[][]>) => emitted.reasons!.at(-1)![0];

      it("a bridge reporting version 3 disables comments on that frame with exactly the update message; the others stay on", async () => {
        const { w, send, emitted } = await commentBoard();
        send("desktop", ready(3));
        send("tablet", ready(4));
        await flushPromises();

        expect(reason(w, "desktop")).toBe(UPDATE);
        expect(reason(w, "tablet")).toBeNull();
        expect(reason(w, "mobile")).toBeNull();
        expect(lastReasons(emitted)).toEqual({ desktop: UPDATE, tablet: null, mobile: null });
        // One frame can still take a comment, so the toolbar button is on.
        expect(w.get("[data-testid='board-comment']").attributes("disabled")).toBeUndefined();
        w.unmount();
      });

      it("when every frame has a reason the Comment button is disabled and the reason is shown beside it", async () => {
        const { w, send } = await commentBoard({ commentReason: UPDATE });
        for (const d of ["desktop", "tablet", "mobile"]) send(d, ready(3));
        await flushPromises();

        const button = w.get("[data-testid='board-comment']");
        expect(button.attributes("disabled")).toBeDefined();
        expect(w.get("[data-testid='board-comment-reason']").text()).toBe(UPDATE);
        w.unmount();
      });

      it("shows no reason, and an enabled button, when nothing is wrong", async () => {
        const { w, send } = await commentBoard();
        for (const d of ["desktop", "tablet", "mobile"]) send(d, ready(4));
        await flushPromises();
        expect(w.find("[data-testid='board-comment-reason']").exists()).toBe(false);
        expect(w.get("[data-testid='board-comment']").attributes("disabled")).toBeUndefined();
        for (const d of ["desktop", "tablet", "mobile"]) expect(reason(w, d)).toBeNull();
        w.unmount();
      });

      it("a build error in a page disables its frame until the error clears", async () => {
        const { w, send, emitted } = await commentBoard();
        send("tablet", ready(4));
        send("tablet", { op: "error", error: { kind: "build", message: "Unexpected token" } });
        await flushPromises();
        expect(reason(w, "tablet")).toBe(BUILD);

        // Only the frame whose page failed is disabled.
        expect(reason(w, "desktop")).toBeNull();
        expect(reason(w, "mobile")).toBeNull();
        expect(lastReasons(emitted)).toEqual({ desktop: null, tablet: BUILD, mobile: null });

        send("tablet", { op: "error-cleared" });
        await flushPromises();
        expect(reason(w, "tablet")).toBeNull();
        expect(lastReasons(emitted)).toEqual({ desktop: null, tablet: null, mobile: null });
        w.unmount();
      });

      it("an uncaught runtime error doesn't disable the tool: the page is running", async () => {
        const { w, send } = await commentBoard();
        send("tablet", ready(4));
        send("tablet", { op: "error", error: { kind: "runtime", message: "boom" } });
        await flushPromises();
        expect(reason(w, "tablet")).toBeNull();
        w.unmount();
      });

      it("a page that loads again starts clean: its old build error is gone, and so is a bridge's old version", async () => {
        const { w, send } = await commentBoard();
        send("desktop", ready(3));
        send("tablet", ready(4));
        send("tablet", { op: "error", error: { kind: "build", message: "x" } });
        await flushPromises();
        await w.get("[data-testid='board-iframe-desktop']").trigger("load");
        await w.get("[data-testid='board-iframe-tablet']").trigger("load");
        expect(reason(w, "desktop")).toBeNull();
        expect(reason(w, "tablet")).toBeNull();

        // The reloaded page now has the current bridge.
        send("desktop", ready(4));
        await flushPromises();
        expect(reason(w, "desktop")).toBeNull();
        w.unmount();
      });

      it("a page that loaded but whose bridge never answers is disabled as not running, and enabled again when it answers", async () => {
        vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "requestAnimationFrame", "cancelAnimationFrame"] });
        try {
          const { w, send } = await commentBoard();
          await w.get("[data-testid='board-iframe-mobile']").trigger("load");
          await vi.advanceTimersByTimeAsync(1_000);
          expect(reason(w, "mobile")).toBeNull();

          await vi.advanceTimersByTimeAsync(3_000);
          expect(reason(w, "mobile")).toBe(NOT_RUNNING);
          expect(reason(w, "desktop")).toBeNull();

          send("mobile", ready(4));
          await flushPromises();
          expect(reason(w, "mobile")).toBeNull();
          w.unmount();
        } finally {
          vi.useRealTimers();
        }
      });

      it("a page that reloads while the bridge is still being waited on gets a full new wait", async () => {
        vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "requestAnimationFrame", "cancelAnimationFrame"] });
        try {
          const { w } = await commentBoard();
          const iframe = w.get("[data-testid='board-iframe-mobile']");
          await iframe.trigger("load");
          await vi.advanceTimersByTimeAsync(2_000);
          await iframe.trigger("load");
          await vi.advanceTimersByTimeAsync(2_000);
          expect(reason(w, "mobile")).toBeNull();
          await vi.advanceTimersByTimeAsync(1_500);
          expect(reason(w, "mobile")).toBe(NOT_RUNNING);
          // A silent page that loads again starts clean until the new wait is up.
          await iframe.trigger("load");
          expect(reason(w, "mobile")).toBeNull();
          w.unmount();
        } finally {
          vi.useRealTimers();
        }
      });

      it("a message from another origin can't clear a real reason", async () => {
        const { w, send } = await commentBoard();
        send("desktop", ready(3));
        send("tablet", { op: "error", error: { kind: "build", message: "x" } });
        send("desktop", ready(4), "http://evil.test");
        send("tablet", { op: "error-cleared" }, "http://evil.test");
        await flushPromises();
        expect(reason(w, "desktop")).toBe(UPDATE);
        expect(reason(w, "tablet")).toBe(BUILD);
        w.unmount();
      });

      it("a bridge that answers in time is never marked as not running", async () => {
        vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "requestAnimationFrame", "cancelAnimationFrame"] });
        try {
          const { w, send } = await commentBoard();
          await w.get("[data-testid='board-iframe-mobile']").trigger("load");
          send("mobile", ready(4));
          await vi.advanceTimersByTimeAsync(10_000);
          expect(reason(w, "mobile")).toBeNull();
          w.unmount();
        } finally {
          vi.useRealTimers();
        }
      });

      it("only the page's own origin can say a bridge is old or a build failed", async () => {
        const { w, send } = await commentBoard();
        send("desktop", ready(1), "http://evil.test");
        send("desktop", { op: "error", error: { kind: "build", message: "x" } }, "http://evil.test");
        await flushPromises();
        expect(reason(w, "desktop")).toBeNull();
        w.unmount();
      });

      it("with the tool on, a frame with a reason is not armed and stays covered; the others take clicks", async () => {
        const { w, send, ops } = await commentBoard();
        await w.setProps({ extra: { commenting: true } });
        // Every frame was armed before it had spoken; the old one is told to stop.
        send("desktop", ready(3));
        await flushPromises();

        expect(ops("desktop")).toEqual(["pick:start", "pick:stop"]);
        expect(w.find("[data-testid='board-activate-desktop']").exists()).toBe(true);
        expect(ops("tablet")).toEqual(["pick:start"]);
        expect(w.find("[data-testid='board-activate-tablet']").exists()).toBe(false);
        w.unmount();
      });

      it("a frame that recovers while the tool is on is armed again", async () => {
        const { w, send, ops } = await commentBoard();
        await w.setProps({ extra: { commenting: true } });
        send("tablet", { op: "error", error: { kind: "build", message: "x" } });
        await flushPromises();
        expect(ops("tablet")).toEqual(["pick:start", "pick:stop"]);

        send("tablet", { op: "error-cleared" });
        await flushPromises();
        expect(ops("tablet")).toEqual(["pick:start", "pick:stop", "pick:start"]);
        w.unmount();
      });

      it("a frame that loads with a reason already is not armed", async () => {
        const { w, send, ops } = await commentBoard();
        send("desktop", ready(3));
        await flushPromises();
        await w.setProps({ extra: { commenting: true } });
        expect(ops("desktop")).not.toContain("pick:start");
        expect(ops("tablet")).toContain("pick:start");
        w.unmount();
      });

      it("tells the panel there is nothing to report when the board goes away", async () => {
        const { w, send, emitted } = await commentBoard();
        for (const d of ["desktop", "tablet", "mobile"]) send(d, ready(3));
        await flushPromises();
        w.unmount();
        expect(lastReasons(emitted)).toEqual({});
      });
    });

    describe("pins on frames", () => {
      const savedPin = (number: number, over: Record<string, unknown> = {}) => ({
        number, path: "/pricing", device: "desktop", selector: "h1", fx: 0, fy: 0, x: 10, y: 20, sessionId: `c${number}`, note: `note ${number}`, createdAt: 1, resolved: false, ...over,
      });
      const lastPins = (posted: Record<string, Record<string, unknown>[]>, d: string) =>
        (posted[d]!.filter((m) => m.op === "pins").at(-1) as { pins: { n: number; selected?: boolean; resolved?: boolean }[] }).pins;

      it("F2.1: a click on a pin in a frame says which pin, on which frame, and where its marker is", async () => {
        const { w, emitted, send } = await commentBoard({ pins: [savedPin(1), savedPin(2, { device: "tablet" })] });

        send("tablet", { op: "pin", id: "2", cx: 120, cy: 340 });

        expect(emitted.pin).toEqual([["tablet", 2, { cx: 120, cy: 340 }]]);
        w.unmount();
      });

      it("F2.1: a click on an idle frame also tells its page where it landed, so a pin under it opens on the first click", async () => {
        const { w, posted, ops } = await commentBoard({ pins: [savedPin(1)] });
        const cover = w.get("[data-testid='board-activate-desktop']").element;
        const click = new MouseEvent("click", { bubbles: true, detail: 1 });
        Object.defineProperty(click, "offsetX", { value: 120 });
        Object.defineProperty(click, "offsetY", { value: 340 });

        cover.dispatchEvent(click);
        await flushPromises();

        expect(posted.desktop!.filter((m) => m.op === "pin:at")).toEqual([{ type: "orso:preview", op: "pin:at", x: 120, y: 340, origin: ORIGIN }]);
        expect(ops("tablet")).not.toContain("pin:at");
        expect(w.get("[data-testid='board-frame-desktop']").attributes("data-active")).toBeDefined();
        expect(w.find("[data-testid='board-activate-desktop']").exists()).toBe(false);
        w.unmount();
      });

      it("a keyboard activation of an idle frame doesn't look like a click on whatever is at its top-left corner", async () => {
        const { w, posted } = await commentBoard({ pins: [savedPin(1)] });
        const press = new MouseEvent("click", { bubbles: true, detail: 0 });
        Object.defineProperty(press, "offsetX", { value: 0 });
        Object.defineProperty(press, "offsetY", { value: 0 });

        w.get("[data-testid='board-activate-desktop']").element.dispatchEvent(press);
        await flushPromises();

        expect(posted.desktop!.some((m) => m.op === "pin:at")).toBe(false);
        expect(w.get("[data-testid='board-frame-desktop']").attributes("data-active")).toBeDefined();
        w.unmount();
      });

      it("F2.1: ignores a pin click from another origin, for a pin it doesn't have, or with no position", async () => {
        const { w, emitted, send } = await commentBoard({ pins: [savedPin(1)] });
        send("desktop", { op: "pin", id: "1", cx: 1, cy: 1 }, "http://evil.test");
        send("desktop", { op: "pin", id: "9", cx: 1, cy: 1 });
        send("desktop", { op: "pin", id: "1" });
        expect(emitted.pin).toBeUndefined();
        w.unmount();
      });

      it("F2.1: the pin whose menu is open is sent to its frame as selected, and no other is", async () => {
        const { w, posted } = await commentBoard({ pins: [savedPin(1), savedPin(2)] });
        await w.get("[data-testid='board-iframe-desktop']").trigger("load");
        expect(lastPins(posted, "desktop").map((p) => !!p.selected)).toEqual([false, false]);

        await w.setProps({ extra: { pins: [savedPin(1), savedPin(2)], menu: { number: 2, device: "desktop", cx: 5, cy: 5, note: "n", orphaned: false, error: null, deleting: false } } });

        expect(lastPins(posted, "desktop").map((p) => [p.n, !!p.selected])).toEqual([[1, false], [2, true]]);
        w.unmount();
      });

      it("a path message with a URL that doesn't parse is ignored and keeps the frame on its page", async () => {
        const { w, posted, send } = await commentBoard({ pins: [savedPin(1)] });
        send("desktop", { op: "path", url: "http://localhost:56066/pricing" });
        const before = posted.desktop!.length;

        expect(() => send("desktop", { op: "path", url: "http://" })).not.toThrow();
        expect(posted.desktop!.length).toBe(before);
        expect(lastPins(posted, "desktop").map((p) => p.n)).toEqual([1]);
        w.unmount();
      });

      it("F3.3: a frame is sent only the pins of the page it is showing; navigating away hides them and back shows them", async () => {
        const pins = [savedPin(1), savedPin(2, { path: "/about" }), savedPin(3, { device: "tablet" })];
        const { w, posted, send } = await commentBoard({ pins });

        send("tablet", { op: "path", url: "http://localhost:56066/pricing" });
        send("desktop", { op: "path", url: "http://localhost:56066/pricing" });
        expect(lastPins(posted, "desktop").map((p) => p.n)).toEqual([1]);

        send("desktop", { op: "path", url: "http://localhost:56066/about?x=1" });
        expect(lastPins(posted, "desktop").map((p) => p.n)).toEqual([2]);

        send("desktop", { op: "path", url: "http://localhost:56066/contact" });
        expect(lastPins(posted, "desktop")).toEqual([]);

        send("desktop", { op: "path", url: "http://localhost:56066/pricing" });
        expect(lastPins(posted, "desktop").map((p) => p.n)).toEqual([1]);
        // The tablet frame keeps its own page and pins.
        expect(lastPins(posted, "tablet").map((p) => p.n)).toEqual([3]);
        w.unmount();
      });

      it("closes the pin menu when its frame goes to another page, but not when it just reports the page it is on", async () => {
        const open = { number: 1, device: "desktop", cx: 5, cy: 5, note: "n", orphaned: false, error: null, deleting: false };
        const { w, emitted, send } = await commentBoard({ pins: [savedPin(1)], menu: open });

        send("desktop", { op: "path", url: "http://localhost:56066/pricing" });
        send("desktop", { op: "path", url: "http://localhost:56066/pricing" });
        send("tablet", { op: "path", url: "http://localhost:56066/about" });
        expect(emitted.closePin).toBeUndefined();

        send("desktop", { op: "path", url: "http://localhost:56066/about" });
        expect(emitted.closePin).toHaveLength(1);
        w.unmount();
      });

      it("F3.3: a path reported by another origin changes nothing", async () => {
        const { w, posted, send } = await commentBoard({ pins: [savedPin(1)] });
        send("desktop", { op: "path", url: "http://localhost:56066/pricing" });
        send("desktop", { op: "path", url: "http://evil.test/about" }, "http://evil.test");
        expect(lastPins(posted, "desktop").map((p) => p.n)).toEqual([1]);
        w.unmount();
      });

      const menu = (over: Record<string, unknown> = {}) => ({ number: 1, device: "tablet", cx: 100, cy: 60, note: "make this bigger", orphaned: false, error: null, deleting: false, resolved: false, resolving: false, ...over });

      it("F4.1: an open pin's menu offers Resolve, which asks to resolve it; it does not offer Reopen", async () => {
        const { w, emitted } = await commentBoard({ pins: [savedPin(1, { device: "tablet" })], menu: menu() });
        const box = w.get("[data-testid='board-frame-tablet'] [data-testid='pin-menu']");
        expect(box.text()).toContain("Resolve");
        expect(box.text()).not.toContain("Reopen");
        await w.get("[data-testid='pin-resolve']").trigger("click");
        expect(emitted.resolvePin).toHaveLength(1);
        expect(emitted.reopenPin).toBeUndefined();
        w.unmount();
      });

      it("F4.2: a resolved pin's menu offers Reopen instead of Resolve, and still Delete pin", async () => {
        const { w, emitted } = await commentBoard({ pins: [savedPin(1, { device: "tablet", resolved: true })], showResolved: true, menu: menu({ resolved: true }) });
        const box = w.get("[data-testid='pin-menu']");
        expect(box.text()).toContain("Reopen");
        expect(box.text()).not.toContain("Resolve");
        expect(box.text()).toContain("Delete pin");
        await w.get("[data-testid='pin-reopen']").trigger("click");
        expect(emitted.reopenPin).toHaveLength(1);
        expect(emitted.resolvePin).toBeUndefined();
        w.unmount();
      });

      it("a resolve in flight can't be pressed twice", async () => {
        const { w } = await commentBoard({ pins: [savedPin(1, { device: "tablet" })], menu: menu({ resolving: true }) });
        expect(w.get("[data-testid='pin-resolve']").attributes("disabled")).toBeDefined();
        w.unmount();
      });

      it("F4.1: a resolved pin is not sent to its frame, so it is gone from the canvas", async () => {
        const { w, posted } = await commentBoard({ pins: [savedPin(1, { resolved: true }), savedPin(2)] });
        await w.get("[data-testid='board-iframe-desktop']").trigger("load");
        expect(lastPins(posted, "desktop").map((p) => p.n)).toEqual([2]);
        w.unmount();
      });

      it("F4.2: with Show resolved on, resolved pins are sent too, marked resolved; turning it off sends them away again", async () => {
        const { w, posted } = await commentBoard({ pins: [savedPin(1, { resolved: true }), savedPin(2)] });
        await w.get("[data-testid='board-iframe-desktop']").trigger("load");

        await w.setProps({ extra: { showResolved: true } });
        expect(lastPins(posted, "desktop").map((p) => [p.n, !!p.resolved])).toEqual([[1, true], [2, false]]);

        await w.setProps({ extra: { showResolved: false } });
        expect(lastPins(posted, "desktop").map((p) => p.n)).toEqual([2]);
        w.unmount();
      });

      it("F4.2: the toolbar's Show resolved button shows whether it is on and asks to toggle it", async () => {
        const { w, emitted } = await commentBoard({ pins: [savedPin(1, { resolved: true })] });
        const button = () => w.get("[data-testid='board-show-resolved']");
        expect(button().attributes("aria-pressed")).toBe("false");
        await button().trigger("click");
        expect(emitted.toggleResolved).toHaveLength(1);
        await w.setProps({ extra: { showResolved: true } });
        expect(button().attributes("aria-pressed")).toBe("true");
        w.unmount();
      });

      it("F4.4: the menu is drawn inside the pin's own frame with Delete pin, which asks to delete; Esc asks to close", async () => {
        const { w, emitted } = await commentBoard({ pins: [savedPin(1, { device: "tablet" })], menu: menu() });

        expect(w.find("[data-testid='board-frame-desktop'] [data-testid='pin-menu']").exists()).toBe(false);
        const box = w.get("[data-testid='board-frame-tablet'] [data-testid='pin-menu']");
        expect(box.text()).toContain("Delete pin");
        expect(box.text()).not.toContain("This chat is no longer available");
        await w.get("[data-testid='pin-delete']").trigger("click");
        expect(emitted.deletePin).toHaveLength(1);
        await box.trigger("keydown", { key: "Escape" });
        expect(emitted.closePin).toHaveLength(1);
        w.unmount();
      });

      it("F2.3: for a pin whose chat is gone the menu says so, shows the original note and still offers Delete pin", async () => {
        const { w } = await commentBoard({ pins: [savedPin(1, { device: "tablet" })], menu: menu({ orphaned: true }) });
        const box = w.get("[data-testid='pin-menu']");
        expect(box.text()).toContain("This chat is no longer available");
        expect(box.get("[data-testid='pin-note']").text()).toBe("make this bigger");
        expect(box.text()).toContain("Delete pin");
        w.unmount();
      });

      it("shows why a delete failed and doesn't let it be pressed twice", async () => {
        const { w } = await commentBoard({ pins: [savedPin(1, { device: "tablet" })], menu: menu({ error: "deleting the pin failed: disk full", deleting: true }) });
        expect(w.get("[data-testid='pin-error']").text()).toBe("deleting the pin failed: disk full");
        expect(w.get("[data-testid='pin-delete']").attributes("disabled")).toBeDefined();
        w.unmount();
      });

      it("keeps the menu inside the frame when its pin is at the frame's right and bottom edge", async () => {
        const { w } = await commentBoard({ pins: [savedPin(1, { device: "mobile" })], menu: menu({ device: "mobile", cx: 385, cy: 840 }) });
        const style = w.get("[data-testid='board-frame-mobile'] [data-testid='pin-menu']").attributes("style") ?? "";
        const left = Number(/left: (-?[\d.]+)px/.exec(style)?.[1]);
        const top = Number(/top: (-?[\d.]+)px/.exec(style)?.[1]);
        const scale = Number(/scale\(([\d.]+)\)/.exec(style)?.[1]);
        expect(left).toBeGreaterThanOrEqual(0);
        expect(left + 224 * scale).toBeLessThanOrEqual(390 + 0.001);
        expect(top).toBeGreaterThanOrEqual(0);
        expect(top + 80 * scale).toBeLessThanOrEqual(844 + 0.001);
        w.unmount();
      });
    });
  });
});

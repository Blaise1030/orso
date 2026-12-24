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
});

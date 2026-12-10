// @vitest-environment happy-dom
import { afterEach, describe, expect, it } from "vitest";
import { mount, type VueWrapper } from "@vue/test-utils";
import ScrollFadeArea from "./ScrollFadeArea.vue";

let w: VueWrapper | null = null;
afterEach(() => {
  w?.unmount();
  w = null;
});

/** Give the scroll container a size (happy-dom does no layout) and scroll it. */
async function scrollTo(el: HTMLElement, top: number, { content = 1000, height = 200 } = {}) {
  Object.defineProperty(el, "scrollHeight", { configurable: true, value: content });
  Object.defineProperty(el, "clientHeight", { configurable: true, value: height });
  el.scrollTop = top;
  el.dispatchEvent(new Event("scroll"));
  await w!.vm.$nextTick();
}

function mountArea() {
  w = mount(ScrollFadeArea, {
    props: { fadeClass: "from-default" },
    attrs: { "data-testid": "area", class: "overflow-y-auto" },
    slots: { default: "<p>content</p>" },
    attachTo: document.body,
  });
  return w.get("[data-testid='area']").element as HTMLElement;
}

const visible = (edge: "top" | "bottom") => w!.get(`[data-testid='scroll-fade-${edge}']`).attributes("data-visible");

describe("ScrollFadeArea", () => {
  it("scrolls its own content and does not mask it", () => {
    const el = mountArea();
    expect(el.textContent).toContain("content");
    expect(el.classList).toContain("overflow-y-auto");
    // A mask on a scroll container makes WebKit repaint all of its content on every frame.
    expect(el.getAttribute("class")).not.toContain("scroll-fade-y");
    expect(el.style.maskImage ?? "").toBe("");
  });

  it("fades only the edge that has more content beyond it", async () => {
    const el = mountArea();
    await scrollTo(el, 0);
    expect(visible("top")).toBe("false");
    expect(visible("bottom")).toBe("true");

    await scrollTo(el, 400);
    expect(visible("top")).toBe("true");
    expect(visible("bottom")).toBe("true");

    await scrollTo(el, 800);
    expect(visible("top")).toBe("true");
    expect(visible("bottom")).toBe("false");
  });

  it("shows no fade when the content fits", async () => {
    const el = mountArea();
    await scrollTo(el, 0, { content: 150, height: 200 });
    expect(visible("top")).toBe("false");
    expect(visible("bottom")).toBe("false");
  });

  it("paints its fades in the colour it is given, above the content", () => {
    mountArea();
    const top = w!.get("[data-testid='scroll-fade-top']");
    expect(top.classes()).toContain("from-default");
    expect(top.classes()).toContain("pointer-events-none");
    expect(top.attributes("aria-hidden")).toBe("true");
  });

  it("exposes its scroll container to the parent", () => {
    const el = mountArea();
    expect((w!.vm as unknown as { viewport: HTMLElement | null }).viewport).toBe(el);
  });
});

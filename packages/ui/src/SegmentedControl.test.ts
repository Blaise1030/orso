// @vitest-environment happy-dom
import { describe, expect, it } from "vitest";
import { defineComponent, h } from "vue";
import { mount } from "@vue/test-utils";
import SegmentedControl from "./SegmentedControl.vue";

const items = [
  { value: "review", label: "Reviews", to: "/review" },
  { value: "build", label: "My work", to: "/build" },
];

describe("SegmentedControl", () => {
  it("renders buttons and emits the chosen value when no link component is given", async () => {
    const w = mount(SegmentedControl, { props: { items, modelValue: "build", label: "Mode" } });
    const buttons = w.findAll("button");
    expect(buttons.map((b) => b.text())).toEqual(["Reviews", "My work"]);
    expect(buttons[1]!.attributes("aria-pressed")).toBe("true");
    await buttons[0]!.trigger("click");
    expect(w.emitted("update:modelValue")).toEqual([["review"]]);
  });

  it("renders a segment with `to` through the supplied link component", () => {
    const Link = defineComponent({ props: { to: String }, setup: (p, { slots }) => () => h("a", { href: p.to }, slots.default?.()) });
    const w = mount(SegmentedControl, { props: { items, modelValue: "build", label: "Mode", link: Link } });
    expect(w.findAll("a").map((a) => a.attributes("href"))).toEqual(["/review", "/build"]);
    expect(w.get("a[aria-current='page']").text()).toBe("My work");
  });

  it("collapses the label of unselected segments with an icon when collapseInactive is set", () => {
    const withIcons = items.map((i) => ({ ...i, icon: "i-x" }));
    const w = mount(SegmentedControl, { props: { items: withIcons, modelValue: "build", label: "Mode", collapseInactive: true } });
    const [review, build] = w.findAll("button");
    // Still in the DOM for screen readers; a zero-width grid column hides it, so it can animate open.
    expect(review!.get("span.grid").classes()).toContain("grid-cols-[0fr]");
    expect(review!.get("span.grid").text()).toBe("Reviews");
    expect(build!.get("span.grid").classes()).toContain("grid-cols-[1fr]");
  });
});

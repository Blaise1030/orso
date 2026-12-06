// @vitest-environment happy-dom
import { beforeEach, describe, expect, it } from "vitest";
import { mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import type { DesignTokens } from "@/core/types";
import DesignTokensForm from "./DesignTokensForm.vue";
import { formErrors, fromForm, toForm } from "./tokenFields";

beforeEach(() => {
  setActivePinia(createPinia());
});

const TOKENS: DesignTokens = {
  version: "alpha",
  name: "Acme",
  colors: { primary: "#171717", secondary: "#525252" },
  typography: { h1: { fontFamily: "Inter", fontSize: "3rem", fontWeight: 700, lineHeight: 1, custom: "kept" } },
  rounded: { sm: "4px" },
};

describe("tokenFields", () => {
  it("round-trips tokens through the form value, keeping unknown keys and order", () => {
    const back = fromForm(toForm(TOKENS), TOKENS);
    expect(back).toEqual(TOKENS);
    expect(Object.keys(back)).toEqual(Object.keys(TOKENS));
  });

  it("shows token maps as named lists", () => {
    const form = toForm(TOKENS);
    expect(form.colors).toEqual([{ name: "primary", value: "#171717" }, { name: "secondary", value: "#525252" }]);
    expect(form.brand).toEqual({ name: "Acme", description: undefined });
    expect((form.typography as { lineHeight: string }[])[0].lineHeight).toBe("1");
  });

  it("renames and reorders tokens from the list", () => {
    const form = toForm(TOKENS);
    form.colors = [{ name: "accent", value: "#525252" }, { name: "primary", value: "#000" }];
    expect(fromForm(form, TOKENS).colors).toEqual({ accent: "#525252", primary: "#000" });
  });

  it("drops an empty brand name and leaves groups the file never had", () => {
    const out = fromForm({ ...toForm({ name: "Acme" }), brand: {} }, { name: "Acme" });
    expect(out).toEqual({});
  });

  it("reports empty and duplicate names by path", () => {
    expect(formErrors({ colors: [{ name: "a" }, { name: "a" }], spacing: [{ name: " " }] })).toEqual({
      "colors.1.name": "name already used",
      "spacing.0.name": "enter a name",
    });
  });
});

function render(modelValue: DesignTokens) {
  const w = mount(DesignTokensForm, { props: { modelValue, "onUpdate:modelValue": (v: DesignTokens) => w.setProps({ modelValue: v }) } });
  const last = () => {
    const events = w.emitted<[DesignTokens]>("update:modelValue") ?? [];
    return events[events.length - 1]?.[0];
  };
  return { w, last };
}
const id = (testid: string) => `[data-testid="${testid}"]`;

describe("DesignTokensForm", () => {
  it("uses the content field form", () => {
    const { w } = render(TOKENS);
    expect(w.find(id("design-fields")).exists()).toBe(true);
    expect((w.get(id("field-colors.0.value")).element as HTMLInputElement).value).toBe("#171717");
    expect((w.get(id("field-colors.0.value-picker")).element as HTMLInputElement).value).toBe("#171717");
  });

  it("edits a colour value", async () => {
    const { w, last } = render(TOKENS);
    await w.get(id("field-colors.1.value")).setValue("#ff0000");
    expect(last()?.colors).toEqual({ primary: "#171717", secondary: "#ff0000" });
  });

  it("holds back a duplicate name and shows why", async () => {
    const { w, last } = render(TOKENS);
    await w.get(id("field-colors.1.name")).setValue("primary");
    expect(last()).toBeUndefined();
    expect(w.get(id("field-colors.1.name-error")).text()).toContain("name already used");
    await w.get(id("field-colors.1.name")).setValue("muted");
    expect(last()?.colors).toEqual({ primary: "#171717", muted: "#525252" });
  });

  it("adds a colour with a starting value and removes one", async () => {
    const { w, last } = render({ colors: { primary: "#111" } });
    expect(w.get(id("field-colors-add")).text()).toBe("Add colour");
    await w.get(id("field-colors-add")).trigger("click");
    expect(last()?.colors).toEqual({ primary: "#111", color: "#000000" });
    await w.get(id("field-colors-remove-0")).trigger("click");
    expect(last()?.colors).toEqual({ color: "#000000" });
  });

  it("stores a numeric line height as a number", async () => {
    const { w, last } = render(TOKENS);
    await w.get(id("field-typography.0.lineHeight")).setValue("1.5");
    expect((last()?.typography as Record<string, Record<string, unknown>>).h1.lineHeight).toBe(1.5);
  });

  it("resets when the value changes from outside", async () => {
    const { w } = render(TOKENS);
    await w.setProps({ modelValue: { colors: { brand: "#00f" } } });
    expect((w.get(id("field-colors.0.name")).element as HTMLInputElement).value).toBe("brand");
  });
});

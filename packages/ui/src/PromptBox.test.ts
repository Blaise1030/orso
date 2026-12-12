// @vitest-environment happy-dom
import { describe, expect, it } from "vitest";
import { mount } from "@vue/test-utils";
import PromptBox from "./PromptBox.vue";

describe("PromptBox", () => {
  it("reports typing, keydown and fills the chip and footer slots", async () => {
    const w = mount(PromptBox, {
      props: { placeholder: "Ask", modelValue: "" },
      slots: { chips: "<i>chip</i>", "footer-start": "<b>start</b>", "footer-end": "<u>end</u>" },
    });
    const input = w.get("[data-testid='chat-input']");
    expect(input.attributes("placeholder")).toBe("Ask");
    await input.setValue("hello");
    expect(w.emitted("update:modelValue")?.at(-1)).toEqual(["hello"]);
    await input.trigger("keydown", { key: "Enter" });
    expect(w.emitted("keydown")).toHaveLength(1);
    expect(w.text()).toContain("chip");
    expect(w.text()).toContain("start");
    expect(w.text()).toContain("end");
  });

  it("shows the reason instead of the box when locked", () => {
    const w = mount(PromptBox, { props: { placeholder: "Ask", locked: "Setting up" } });
    expect(w.get("[data-testid='chat-locked']").text()).toBe("Setting up");
    expect(w.find("[data-testid='chat-input']").exists()).toBe(false);
  });
});

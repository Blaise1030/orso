// @vitest-environment happy-dom
import { describe, expect, it } from "vitest";
import { mount } from "@vue/test-utils";
import ContextChip from "./ContextChip.vue";

describe("ContextChip", () => {
  it("shows the label and no close button without a remove label", () => {
    const w = mount(ContextChip, { props: { label: "Preview · /" } });
    expect(w.text()).toBe("Preview · /");
    expect(w.find("button").exists()).toBe(false);
  });

  it("emits remove from the close button, on the chosen side", async () => {
    const w = mount(ContextChip, { props: { label: "h1", removeLabel: "Remove h1", removeSide: "end" } });
    const button = w.get("button");
    expect(button.attributes("aria-label")).toBe("Remove h1");
    expect(w.get("span.truncate").element.compareDocumentPosition(button.element) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    await button.trigger("click");
    expect(w.emitted("remove")).toHaveLength(1);
  });
});

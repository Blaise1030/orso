// @vitest-environment happy-dom
import { describe, expect, it } from "vitest";
import { mount } from "@vue/test-utils";
import ChatHeader from "./ChatHeader.vue";

describe("ChatHeader", () => {
  it("shows the title and emits new from the new-chat button", async () => {
    const w = mount(ChatHeader, { props: { title: "Launch copy", newChatLabel: "New chat" }, slots: { leading: "<i>history</i>" } });
    expect(w.text()).toContain("Launch copy");
    expect(w.text()).toContain("history");
    await w.get("button[aria-label='New chat']").trigger("click");
    expect(w.emitted("new")).toHaveLength(1);
  });
});

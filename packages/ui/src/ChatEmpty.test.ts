// @vitest-environment happy-dom
import { describe, expect, it } from "vitest";
import { mount } from "@vue/test-utils";
import ChatEmpty from "./ChatEmpty.vue";

describe("ChatEmpty", () => {
  it("emits the suggestion that was picked", async () => {
    const w = mount(ChatEmpty, {
      props: { title: "What should we change?", description: "d", suggestions: ["Fix typos", "Write a post"], suggestionTestid: "s" },
    });
    expect(w.text()).toContain("What should we change?");
    await w.findAll("[data-testid='s']")[1]!.trigger("click");
    expect(w.emitted("pick")).toEqual([["Write a post"]]);
  });
});

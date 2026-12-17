// @vitest-environment happy-dom
import { describe, expect, it } from "vitest";
import { mount } from "@vue/test-utils";
import ChatQuestion from "./ChatQuestion.vue";

const multi = {
  type: "object",
  properties: {
    question_0: { type: "array", title: "Pages", items: { anyOf: [{ const: "Home", title: "Home" }, { const: "Blog", title: "Blog" }] } },
    question_0_custom: { type: "string", title: "Other" },
  },
};

describe("ChatQuestion", () => {
  it("collects several picks and sends them with Send", async () => {
    const w = mount(ChatQuestion, { props: { message: "Which pages?", schema: multi } });
    const send = w.get("[data-testid='chat-question-send']");
    expect(send.attributes("disabled")).toBeDefined();
    await w.get("[data-testid='chat-question-option-question_0-0']").trigger("click");
    await w.get("[data-testid='chat-question-option-question_0-1']").trigger("click");
    expect(w.emitted("answer")).toBeUndefined();
    await send.trigger("click");
    expect(w.emitted("answer")).toEqual([[{ question_0: ["Home", "Blog"] }]]);
  });

  it("sends a typed answer instead of a pick", async () => {
    const w = mount(ChatQuestion, { props: { message: "Which pages?", schema: multi } });
    await w.get("input[data-testid='chat-question-other-question_0']").setValue("About");
    await w.get("[data-testid='chat-question-send']").trigger("click");
    expect(w.emitted("answer")).toEqual([[{ question_0_custom: "About" }]]);
  });

  it("skips without an answer", async () => {
    const w = mount(ChatQuestion, { props: { message: "Which pages?", schema: multi } });
    await w.get("[data-testid='chat-question-skip']").trigger("click");
    expect(w.emitted("skip")).toHaveLength(1);
  });

  it("asks one question at a time and sends every answer at the end", async () => {
    const schema = {
      type: "object",
      properties: {
        goal: { type: "string", title: "Goal", oneOf: [{ const: "Copy", title: "Copy" }, { const: "Layout", title: "Layout" }] },
        translate: { type: "boolean", title: "Translations" },
      },
    };
    const w = mount(ChatQuestion, { props: { message: "Please answer", schema } });
    expect(w.get("[data-testid='chat-question-step']").text()).toBe("1 of 2");
    expect(w.find("[data-testid='chat-question-field-translate']").exists()).toBe(false);
    await w.get("[data-testid='chat-question-option-goal-1']").trigger("click");
    expect(w.emitted("answer")).toBeUndefined();
    expect(w.get("[data-testid='chat-question-step']").text()).toBe("2 of 2");
    expect(w.find("[data-testid='chat-question-field-goal']").exists()).toBe(false);
    await w.get("[data-testid='chat-question-back']").trigger("click");
    expect(w.get("[data-testid='chat-question-option-goal-1']").attributes("aria-checked")).toBe("true");
    await w.get("[data-testid='chat-question-option-goal-1']").trigger("click");
    await w.findAll("[data-testid='chat-question-field-translate'] button")[0]!.trigger("click");
    await w.get("[data-testid='chat-question-send']").trigger("click");
    expect(w.emitted("answer")).toEqual([[{ goal: "Layout", translate: true }]]);
  });

  it("marks multi-select options as checkboxes and single choice as radios", async () => {
    const w = mount(ChatQuestion, { props: { message: "Which pages?", schema: multi } });
    expect(w.get("[data-testid='chat-question-option-question_0-0']").attributes("role")).toBe("checkbox");
    expect(w.get("[data-testid='chat-question-mark-question_0-0']").classes()).toContain("rounded-[4px]");
    const single = mount(ChatQuestion, {
      props: { message: "Colour?", schema: { properties: { c: { type: "string", oneOf: [{ const: "Red" }] } } } },
    });
    expect(single.get("[data-testid='chat-question-option-c-0']").attributes("role")).toBe("radio");
    expect(single.get("[data-testid='chat-question-mark-c-0']").classes()).toContain("rounded-full");
  });
});

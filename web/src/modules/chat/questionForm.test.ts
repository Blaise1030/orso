import { describe, expect, it } from "vitest";
import { answerContent, isComplete, questionFields } from "./questionForm";

// The shape opencode 2.4.2 sent for "Red or Blue" (captured over ACP).
const opencode = {
  type: "object",
  properties: {
    q0: {
      type: "string",
      title: "Color",
      description: "Which do you prefer?",
      oneOf: [
        { const: "Red", title: "Red", description: "The color red" },
        { const: "Blue", title: "Blue", description: "The color blue" },
      ],
    },
    q0_custom: { type: "string", title: "Color (other)", description: "Type your own answer" },
  },
  required: [],
};

// claude-agent-acp's multi-select AskUserQuestion shape.
const claudeMulti = {
  type: "object",
  properties: {
    question_0: { type: "array", title: "Pages", items: { anyOf: [{ const: "Home", title: "Home" }, { const: "Blog", title: "Blog" }] } },
    question_0_custom: { type: "string", title: "Other" },
  },
};

describe("questionFields", () => {
  it("folds the _custom field into its choice field", () => {
    expect(questionFields(opencode)).toEqual([
      {
        kind: "choice",
        key: "q0",
        title: "Color",
        description: "Which do you prefer?",
        multiple: false,
        options: [
          { value: "Red", label: "Red", description: "The color red" },
          { value: "Blue", label: "Blue", description: "The color blue" },
        ],
        otherKey: "q0_custom",
      },
    ]);
  });

  it("reads multi-select arrays and plain fields", () => {
    const fields = questionFields({
      ...claudeMulti,
      properties: { ...claudeMulti.properties, ok: { type: "boolean", title: "OK?" }, n: { type: "integer" }, name: { type: "string" } },
    });
    expect(fields.map((f) => [f.kind, f.key])).toEqual([
      ["choice", "question_0"],
      ["boolean", "ok"],
      ["number", "n"],
      ["text", "name"],
    ]);
    expect(fields[0]).toMatchObject({ multiple: true, otherKey: "question_0_custom" });
  });

  it("shows nothing for a schema without properties", () => {
    expect(questionFields({ type: "object" })).toEqual([]);
    expect(questionFields(null)).toEqual([]);
  });
});

describe("answerContent", () => {
  const fields = questionFields(opencode);

  it("sends the picked value and leaves out an empty other", () => {
    expect(answerContent(fields, { q0: "Blue", q0_custom: "  " })).toEqual({ q0: "Blue" });
  });

  it("counts a typed other as the answer", () => {
    expect(answerContent(fields, { q0_custom: " Green " })).toEqual({ q0_custom: "Green" });
    expect(isComplete(fields, { q0_custom: "Green" })).toBe(true);
    expect(isComplete(fields, {})).toBe(false);
  });

  it("parses numbers and keeps booleans and multi picks", () => {
    const f = questionFields({
      properties: { ...claudeMulti.properties, n: { type: "integer" }, ok: { type: "boolean" } },
    });
    expect(answerContent(f, { question_0: ["Home"], n: "3.7", ok: false })).toEqual({ question_0: ["Home"], n: 3, ok: false });
    expect(answerContent(f, { question_0: [], n: "x" })).toEqual({});
  });
});

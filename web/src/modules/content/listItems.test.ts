import { describe, expect, it } from "vitest";
import type { FieldDescriptor } from "@/core/types";
import { canAdd, canRemove, itemSummary, moveItem } from "./listItems";

describe("itemSummary", () => {
  it("fills {index} (from 1) and {fields.name} from the item", () => {
    expect(itemSummary("{index}. {fields.question}", { question: "Question" }, 0)).toBe("1. Question");
  });
  it("reads nested fields and bare names, and leaves unknown names empty", () => {
    expect(itemSummary("{fields.seo.title} / {title} / {fields.missing}", { title: "T", seo: { title: "S" } }, 2)).toBe("S / T / ");
  });
  it("uses a plain item value for {value} and falls back to Item N without a template", () => {
    expect(itemSummary("{index}: {value}", "news", 1)).toBe("2: news");
    expect(itemSummary(undefined, { question: "Q" }, 0)).toBe("Item 1");
  });
});

describe("list limits", () => {
  const faq: FieldDescriptor = { type: "array", required: true, minItems: 1, maxItems: 3 };
  it("can't remove below min or add above max", () => {
    expect(canRemove(faq, 1)).toBe(false);
    expect(canRemove(faq, 2)).toBe(true);
    expect(canAdd(faq, 3)).toBe(false);
    expect(canAdd(faq, 2)).toBe(true);
  });
  it("has no limits without min and max", () => {
    const open: FieldDescriptor = { type: "array", required: true };
    expect(canRemove(open, 1)).toBe(true);
    expect(canAdd(open, 100)).toBe(true);
  });
});

describe("moveItem", () => {
  it("moves an item to a new index without changing the original", () => {
    const list = ["a", "b", "c"];
    expect(moveItem(list, 2, 0)).toEqual(["c", "a", "b"]);
    expect(moveItem(list, 0, 2)).toEqual(["b", "c", "a"]);
    expect(list).toEqual(["a", "b", "c"]);
  });
  it("ignores moves out of range", () => {
    expect(moveItem(["a", "b"], 0, 5)).toEqual(["a", "b"]);
    expect(moveItem(["a", "b"], -1, 0)).toEqual(["a", "b"]);
  });
});

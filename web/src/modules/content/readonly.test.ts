import { describe, expect, it } from "vitest";
import type { FieldDescriptor } from "@/core/types";
import { canRemoveItem, holdsReadonly } from "./readonly";

const str: FieldDescriptor = { type: "string", required: true };
const locked = (d: FieldDescriptor): FieldDescriptor => ({ ...d, readonly: true });
const link: FieldDescriptor = { type: "object", required: true, properties: { url: locked(str), label: str } };

describe("holdsReadonly", () => {
  it("counts a set read-only value and not an empty one", () => {
    expect(holdsReadonly(link, { url: "u" })).toBe(true);
    for (const url of ["", null, undefined]) expect(holdsReadonly(link, { url, label: "x" }), String(url)).toBe(false);
    expect(holdsReadonly(locked({ type: "array", required: true, items: str }), [])).toBe(false);
    expect(holdsReadonly(locked({ type: "number", required: true }), 0)).toBe(true);
  });

  it("looks inside lists and the item's own block type", () => {
    const blocks: FieldDescriptor = { type: "union", required: true, discriminator: "type", variants: [
      { type: "object", required: true, properties: { type: { type: "literal", required: true, values: ["hero"] }, title: locked(str) } },
      { type: "object", required: true, properties: { type: { type: "literal", required: true, values: ["copy"] }, title: str } },
    ] };
    expect(holdsReadonly(blocks, { type: "hero", title: "a" })).toBe(true);
    expect(holdsReadonly(blocks, { type: "copy", title: "a" })).toBe(false);
    expect(holdsReadonly({ type: "array", required: true, items: link }, [{ url: "" }, { url: "u" }])).toBe(true);
  });
});

describe("canRemoveItem", () => {
  it("refuses an item that holds a read-only value or sits before one", () => {
    const list = [{ url: "" }, { url: "u" }, { url: "" }];
    expect(canRemoveItem(link, list, 0)).toBe(false);
    expect(canRemoveItem(link, list, 1)).toBe(false);
    expect(canRemoveItem(link, list, 2)).toBe(true);
    expect(canRemoveItem(str, ["a", "b"], 0)).toBe(true);
  });
});

import { describe, expect, it } from "vitest";
import type { ContentNode } from "@/core/types";
import {
  addChild,
  emptyCollection,
  emptyField,
  emptyFile,
  emptyGroup,
  moveNode,
  patternParts,
  patternValue,
  removeNode,
  updateField,
  updateNode,
  validateClient,
} from "./model";

describe("content-schema model", () => {
  it("empty helpers return shaped nodes", () => {
    expect(emptyCollection()).toMatchObject({ type: "collection", name: "", path: "" });
    expect(emptyFile()).toMatchObject({ type: "file", name: "", path: "" });
    expect(emptyGroup()).toMatchObject({ type: "group", name: "", content: [] });
    expect(emptyField()).toMatchObject({ name: "", type: "string" });
  });

  it("addChild appends under a group", () => {
    const group = emptyGroup();
    group.name = "blog";
    const next = addChild(group, { ...emptyCollection(), name: "posts", path: "a" });
    expect(next.content).toHaveLength(1);
    expect(next.content![0]!.name).toBe("posts");
  });

  it("a group that uses items keeps its children there", () => {
    const group: ContentNode = { name: "docs", type: "group", items: [{ ...emptyCollection(), name: "guides", path: "a" }] };
    const next = addChild(group, { ...emptyCollection(), name: "api", path: "b" });
    expect(next.items!.map(n => n.name)).toEqual(["guides", "api"]);
    expect(next.content).toBeUndefined();
    const tree = updateNode([group], [0, 0], { path: "c" });
    expect(tree[0]!.items![0]!.path).toBe("c");
    expect(tree[0]!.content).toBeUndefined();
    expect(removeNode([group], [0, 0])[0]!.items).toEqual([]);
    expect(validateClient([{ ...group, items: [{ name: "guides" }] }], {})).toEqual([
      { path: ["docs", "guides"], message: "needs a path" },
    ]);
  });

  it("updateNode patches by path", () => {
    const tree = [{ ...emptyGroup(), name: "blog", content: [{ ...emptyCollection(), name: "posts", path: "a" }] }];
    const next = updateNode(tree, [0, 0], { path: "b" });
    expect(next[0]!.content![0]!.path).toBe("b");
    expect(tree[0]!.content![0]!.path).toBe("a");
  });

  it("removeNode drops by path", () => {
    const tree = [
      { ...emptyGroup(), name: "blog", content: [
        { ...emptyCollection(), name: "posts", path: "a" },
        { ...emptyCollection(), name: "notes", path: "b" },
      ] },
    ];
    const next = removeNode(tree, [0, 0]);
    expect(next[0]!.content!.map(c => c.name)).toEqual(["notes"]);
  });

  it("moveNode reorders siblings", () => {
    const tree = [
      { ...emptyCollection(), name: "a", path: "a" },
      { ...emptyCollection(), name: "b", path: "b" },
    ];
    const next = moveNode(tree, [0], [1]);
    expect(next.map(n => n.name)).toEqual(["b", "a"]);
  });

  it("updateField patches a field row", () => {
    const fields = [emptyField(), { ...emptyField(), name: "date", type: "date" }];
    expect(updateField(fields, 1, { required: false })[1]).toMatchObject({ name: "date", required: false });
  });

  it("validateClient reports duplicate names", () => {
    const errors = validateClient([
      { ...emptyGroup(), name: "blog", content: [
        { ...emptyCollection(), name: "posts", path: "a" },
        { ...emptyCollection(), name: "posts", path: "b" },
      ] },
    ], {});
    expect(errors.some(e => e.message.includes("duplicate"))).toBe(true);
  });

  it("validateClient reports missing path and type+component", () => {
    const errors = validateClient([
      { ...emptyCollection(), name: "posts", path: "", fields: [{ name: "x", type: "string", component: "seo" }] },
    ], { seo: { type: "object", fields: [] } });
    expect(errors.some(e => e.message.includes("path"))).toBe(true);
    expect(errors.some(e => e.message.includes("type and component"))).toBe(true);
  });
});

it("reads and writes a pattern as a string or { regex, message }", () => {
  expect(patternParts({ name: "a", pattern: "^x" })).toEqual({ regex: "^x", message: "" });
  expect(patternParts({ name: "a", pattern: { regex: "^x", message: "Start with x" } })).toEqual({ regex: "^x", message: "Start with x" });
  expect(patternParts({ name: "a" })).toEqual({ regex: "", message: "" });
  expect(patternValue("^x", "")).toBe("^x");
  expect(patternValue("^x", "Start with x")).toEqual({ regex: "^x", message: "Start with x" });
  expect(patternValue("", "")).toBeUndefined();
});

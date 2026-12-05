import { describe, expect, it } from "vitest";
import type { ContentNode } from "@/core/types";
import {
  addChild,
  arrayToList,
  listOf,
  listToArray,
  optionsOf,
  setRepeatable,
  withList,
  withOptions,
  type FieldAuthoring,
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

describe("lists: `list` and `type: array` + `items`", () => {
  const faqList: FieldAuthoring = { name: "faq", label: "FAQ", type: "object", required: false, fields: [{ name: "q", type: "string" }],
    list: { min: 1, max: 3, collapsible: { collapsed: true, summary: "{index}. {fields.q}" } } };
  const faqArray: FieldAuthoring = { name: "faq", label: "FAQ", required: false, type: "array", min: 1, max: 3,
    collapsible: { collapsed: true, summary: "{index}. {fields.q}" }, items: { type: "object", fields: [{ name: "q", type: "string" }] } };

  it("converts each spelling into the other", () => {
    expect(listToArray(faqList)).toEqual(faqArray);
    expect(arrayToList(faqArray)).toEqual(faqList);
    expect(listToArray({ name: "tags", type: "string", list: true })).toEqual({ name: "tags", type: "array", items: { type: "string" } });
    // The daemon makes a required `list:` field's items required too; the array spelling must say so.
    expect(listToArray({ name: "tags", type: "string", required: true, list: true })).toEqual({ name: "tags", type: "array", required: true, items: { type: "string", required: true } });
    expect(setRepeatable(setRepeatable({ name: "tags", type: "string", required: true }, true), false)).toEqual({ name: "tags", type: "string", required: true });
    expect(arrayToList({ name: "tags", type: "array", items: { type: "string" } })).toEqual({ name: "tags", type: "string", list: true });
  });

  it("reads the limits from either spelling", () => {
    const expected = { min: 1, max: 3, collapsed: true, summary: "{index}. {fields.q}" };
    expect(listOf(faqList)).toEqual(expected);
    expect(listOf(faqArray)).toEqual(expected);
    expect(listOf({ name: "tags", type: "string", list: true })).toEqual({});
    expect(listOf({ name: "title", type: "string" })).toBeNull();
  });

  it("writes limits back in the field's own spelling", () => {
    expect(withList(faqList, { max: 5 })).toMatchObject({ list: { max: 5 } });
    expect(withList(faqArray, { max: 5 })).toMatchObject({ type: "array", max: 5 });
    expect(withList(faqArray, { max: 5 }).min).toBeUndefined();
    expect(withList({ name: "tags", type: "string", list: true }, {})).toMatchObject({ list: true });
  });

  it("makes a field repeatable in orso's spelling and back", () => {
    const repeatable = setRepeatable({ name: "tags", type: "string", label: "Tags" }, true);
    expect(repeatable).toEqual({ name: "tags", label: "Tags", type: "array", items: { type: "string" } });
    expect(setRepeatable(repeatable, false)).toEqual({ name: "tags", label: "Tags", type: "string" });
    expect(setRepeatable({ name: "tags", type: "string", list: { min: 1 } }, false)).toEqual({ name: "tags", type: "string" });
  });
});

describe("options: `options.*` and the flat keys", () => {
  it("reads values, multiple and collection from either spelling", () => {
    expect(optionsOf({ name: "k", type: "select", options: { values: ["a"], multiple: true } })).toEqual({ values: ["a"], multiple: true });
    expect(optionsOf({ name: "k", type: "select", values: ["a"], multiple: true })).toEqual({ values: ["a"], multiple: true });
    expect(optionsOf({ name: "r", type: "reference", options: { collection: "people" } })).toEqual({ collection: "people" });
  });

  it("writes into `options` when the field uses it, else the flat keys", () => {
    expect(withOptions({ name: "k", type: "select", options: { values: ["a"] } }, { multiple: true }))
      .toEqual({ name: "k", type: "select", options: { values: ["a"], multiple: true } });
    expect(withOptions({ name: "k", type: "select", values: ["a"] }, { multiple: true }))
      .toEqual({ name: "k", type: "select", values: ["a"], multiple: true });
    expect(withOptions({ name: "k", type: "select", values: ["a"], multiple: true }, { multiple: undefined }))
      .toEqual({ name: "k", type: "select", values: ["a"] });
  });
});

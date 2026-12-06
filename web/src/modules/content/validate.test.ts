import { expect, it } from "vitest";
import type { FieldDescriptor } from "@/core/types";
import { fieldErrors } from "./validate";

const product: FieldDescriptor = {
  type: "object", required: true, properties: {
    sku: { type: "string", required: true, notEmpty: true, pattern: "^[A-Z]{2}-[0-9]{3}$", patternMessage: "Use two capitals, a dash and three digits" },
    note: { type: "string", required: false, pattern: "^x" },
    seo: { type: "object", required: true, properties: { title: { type: "string", required: true, notEmpty: true } } },
    faq: { type: "array", required: false, items: { type: "object", required: true, properties: { question: { type: "string", required: true, notEmpty: true } } } },
    blocks: { type: "array", required: false, items: { type: "union", required: true, discriminator: "type", variants: [
      { type: "object", required: true, properties: { type: { type: "literal", required: true, values: ["hero"] }, heading: { type: "string", required: true, notEmpty: true } } },
    ] } },
  },
};

it("passes valid nested content, optional empty values, and empty values a field allows", () => {
  expect(fieldErrors(product, { sku: "AB-123", note: "", seo: { title: "Hi" }, faq: [{ question: "Why?" }], blocks: [{ type: "hero", heading: "Hello" }] })).toEqual({});
});

it("reports a nested empty required field and a pattern's own message at their paths", () => {
  expect(fieldErrors(product, { sku: "abc", seo: { title: "" } })).toEqual({
    "seo.title": "required",
    sku: "Use two capitals, a dash and three digits",
  });
  expect(fieldErrors(product, { sku: "AB-123", seo: {} })).toEqual({ "seo.title": "required" });
});

it("checks list and block items with indexed paths", () => {
  expect(fieldErrors(product, { sku: "AB-123", seo: { title: "Hi" }, faq: [{ question: "a" }, { question: "" }], blocks: [{ type: "hero", heading: "" }] })).toEqual({
    "faq.1.question": "required",
    "blocks.0.heading": "required",
  });
});

it("lets a field required by default be empty, but not missing", () => {
  const d: FieldDescriptor = { type: "object", required: true, properties: { summary: { type: "string", required: true } } };
  expect(fieldErrors(d, { summary: "" })).toEqual({});
  expect(fieldErrors(d, {})).toEqual({ summary: "required" });
});

it("checks a list's length against minItems and maxItems", () => {
  const faq: FieldDescriptor = { type: "object", required: true, properties: {
    faq: { type: "array", required: true, minItems: 1, maxItems: 2, items: { type: "string", required: true } },
  } };
  expect(fieldErrors(faq, { faq: [] })).toEqual({ faq: "add at least 1 item" });
  expect(fieldErrors(faq, { faq: ["a", "b", "c"] })).toEqual({ faq: "use at most 2 items" });
  expect(fieldErrors(faq, { faq: ["a"] })).toEqual({});
  const optional: FieldDescriptor = { type: "object", required: true, properties: {
    faq: { type: "array", required: false, minItems: 1, items: { type: "string", required: true } },
  } };
  expect(fieldErrors(optional, {})).toEqual({});
});

it("uses the default message when a pattern without its own message fails", () => {
  expect(fieldErrors(product, { sku: "AB-123", note: "y", seo: { title: "Hi" } })).toEqual({ note: "does not match the pattern" });
});

it("leaves a pattern JavaScript can't read the daemon's way to the daemon", () => {
  const d: FieldDescriptor = { type: "object", required: true, properties: {
    code: { type: "string", required: true, pattern: "(?i)^ab$" },
    num: { type: "string", required: true, pattern: "^\\d+\\z" },
    word: { type: "string", required: true, pattern: "^\\w+$" },
    digits: { type: "string", required: true, pattern: "^\\d+$" },
  } };
  expect(fieldErrors(d, { code: "AB", num: "12", word: "café", digits: "١٢" })).toEqual({});
});

// @vitest-environment happy-dom
import { expect, it } from "vitest";
import { mount } from "@vue/test-utils";
import FieldSchemaEditor from "./FieldSchemaEditor.vue";

const stubs = {
  UButton: { props: ["label"], template: `<button type="button" @click="$attrs.onClick?.($event)">{{ label }}</button>` },
  UInput: { props: ["modelValue"], emits: ["update:modelValue"], template: `<input :value="modelValue" @input="$emit('update:modelValue', ($event.target).value)" />` },
  USelect: { props: ["modelValue", "items"], emits: ["update:modelValue"], template: `<select :value="modelValue"></select>` },
  UTextarea: { props: ["modelValue"], emits: ["update:modelValue"], template: `<textarea :value="modelValue" @input="$emit('update:modelValue', ($event.target).value)" />` },
  UFormField: { props: ["label"], template: `<label>{{ label }}<slot /></label>` },
};

function mountEditor(fields: unknown[]) {
  return mount(FieldSchemaEditor, { props: { fields }, global: { stubs } });
}

it("Repeatable turns a field into a list in orso's spelling", async () => {
  const w = mountEditor([{ name: "tags", type: "string" }]);
  await w.get('[data-testid="schema-field-repeatable"]').setValue(true);
  expect(w.emitted("update:fields")!.at(-1)![0]).toEqual([{ name: "tags", type: "array", items: { type: "string" } }]);
});

it("list limits are written where the field keeps them", async () => {
  const w = mountEditor([{ name: "faq", type: "object", fields: [], list: true }]);
  const [min] = w.get('[data-testid="schema-field-list"]').findAll("input");
  await min!.setValue("1");
  expect(w.emitted("update:fields")!.at(-1)![0]).toEqual([{ name: "faq", type: "object", fields: [], list: { min: 1 } }]);
});

it("several values is written into `options` when the field uses it", async () => {
  const w = mountEditor([{ name: "tags", type: "select", options: { values: ["a"] } }]);
  await w.get('[data-testid="schema-field-multiple"]').setValue(true);
  expect(w.emitted("update:fields")!.at(-1)![0]).toEqual([{ name: "tags", type: "select", options: { values: ["a"], multiple: true } }]);
});

it("doesn't offer Repeatable on a field that already holds several values", () => {
  const w = mountEditor([
    { name: "tags", type: "array" },
    { name: "topics", type: "select", options: { values: ["a"], multiple: true } },
    { name: "title", type: "string" },
  ]);
  expect(w.findAll('[data-testid="schema-field-repeatable"]')).toHaveLength(1);
});

// @vitest-environment happy-dom
import { expect, it } from "vitest";
import { mount } from "@vue/test-utils";
import type { ContentNode } from "@/core/types";
import ContentSchemaBuilder from "./ContentSchemaBuilder.vue";

const posts: ContentNode = {
  name: "posts",
  label: "Posts",
  type: "collection",
  path: "src/content/posts",
  pattern: "*.md",
  kind: "markdown",
  fields: [{ name: "title", type: "string" }],
  view: { fields: ["title"] },
};

function mountBuilder(over: { content?: ContentNode[]; components?: Record<string, unknown> } = {}) {
  return mount(ContentSchemaBuilder, {
    props: {
      content: over.content ?? [posts],
      components: over.components ?? {},
    },
    global: {
      stubs: {
        UButton: { props: ["label", "icon"], template: `<button type="button" @click="$attrs.onClick?.($event)"><slot />{{ label }}</button>` },
        UInput: { props: ["modelValue"], emits: ["update:modelValue"], template: `<input :value="modelValue" @input="$emit('update:modelValue', ($event.target).value)" />` },
        USelect: { props: ["modelValue", "items"], emits: ["update:modelValue"], template: `<select :value="modelValue" @change="$emit('update:modelValue', ($event.target).value)"><option v-for="i in items" :key="i.value ?? i" :value="i.value ?? i">{{ i.label ?? i }}</option></select>` },
        UTabs: { props: ["items", "modelValue"], emits: ["update:modelValue"], template: `<div><button v-for="i in items" :key="i.value" type="button" @click="$emit('update:modelValue', i.value)">{{ i.label }}</button><slot /></div>` },
        UFormField: { props: ["label"], template: `<label>{{ label }}<slot /></label>` },
        UCheckbox: { props: ["modelValue", "label"], template: `<label><input type="checkbox" :checked="modelValue" @change="$emit('update:modelValue', $event.target.checked)" />{{ label }}</label>` },
        UTextarea: { props: ["modelValue"], template: `<textarea :value="modelValue" @input="$emit('update:modelValue', $event.target.value)" />` },
      },
    },
  });
}

it("renders tree labels", () => {
  const w = mountBuilder();
  expect(w.get('[data-testid="schema-tree"]').text()).toContain("Posts");
});

it("add collection emits updated tree", async () => {
  const w = mountBuilder({ content: [] });
  await w.get('[data-testid="schema-add-collection"]').trigger("click");
  const emitted = w.emitted("update:content");
  expect(emitted?.length).toBeGreaterThan(0);
  const tree = emitted![emitted!.length - 1]![0] as ContentNode[];
  expect(tree.some(n => n.type === "collection" || !n.type)).toBe(true);
});

it("selecting collection shows path input", async () => {
  const w = mountBuilder();
  await w.get('[data-testid="schema-tree-node"]').trigger("click");
  expect(w.find('[data-testid="schema-node-path"]').exists()).toBe(true);
});

it("components tab add emits components update", async () => {
  const w = mountBuilder();
  await w.get('[data-testid="schema-tab-components"]').trigger("click");
  await w.get('[data-testid="schema-add-component"]').trigger("click");
  const emitted = w.emitted("update:components");
  expect(emitted?.length).toBeGreaterThan(0);
  expect(Object.keys(emitted![emitted!.length - 1]![0] as object).length).toBeGreaterThan(0);
});

it("a group that uses items lists its children and adds new ones there", async () => {
  const docs: ContentNode = { name: "docs", label: "Docs", type: "group", items: [{ ...posts, name: "guides", label: "Guides" }] };
  const w = mountBuilder({ content: [docs] });
  const nodes = () => w.findAll('[data-testid="schema-tree-node"]');
  expect(nodes().map(n => n.text().replace(/\s+/g, " "))).toEqual(["Docs · group", "Guides · collection"]);
  await nodes()[0]!.trigger("click");
  await w.get('[data-testid="schema-add-child-collection"]').trigger("click");
  const emitted = w.emitted("update:content")!;
  const tree = emitted[emitted.length - 1]![0] as ContentNode[];
  expect(tree[0]!.items!.map(n => n.name)).toEqual(["guides", "collection"]);
  expect(tree[0]!.content).toBeUndefined();
});

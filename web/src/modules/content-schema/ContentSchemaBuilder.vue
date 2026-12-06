<script setup lang="ts">
import { computed, ref } from "vue";
import type { ContentNode } from "@/core/types";
import {
  addChild,
  childKey,
  childrenOf,
  emptyCollection,
  emptyComponentDef,
  emptyFile,
  emptyGroup,
  removeNode,
  updateNode,
  type FieldAuthoring,
} from "./model";
import FieldSchemaEditor from "./FieldSchemaEditor.vue";
import PreviewLinkBuilder from "./PreviewLinkBuilder.vue";
import ViewSchemaEditor from "./ViewSchemaEditor.vue";

const KINDS = ["markdown", "mdx", "json", "yaml", "toml", "datagrid", "code", "raw"];
const FORMATS = ["", "yaml-frontmatter", "json-frontmatter", "toml-frontmatter", "yaml", "json", "toml", "datagrid", "code", "raw"];

const props = defineProps<{
  content: ContentNode[];
  components: Record<string, unknown>;
  errors?: Record<string, string>;
}>();

const emit = defineEmits<{
  "update:content": [ContentNode[]];
  "update:components": [Record<string, unknown>];
}>();

const tab = ref<"content" | "components">("content");
const selected = ref<number[]>([]);

const tabs = [
  { label: "Content", value: "content" },
  { label: "Components", value: "components" },
];

const selectedNode = computed(() => {
  let nodes = props.content;
  let node: ContentNode | undefined;
  for (const i of selected.value) {
    node = nodes[i];
    if (!node) return undefined;
    nodes = childrenOf(node);
  }
  return node;
});

function labelOf(n: ContentNode) {
  return n.label || n.name || "(unnamed)";
}

function selectPath(path: number[]) {
  selected.value = path;
}

function emitTree(next: ContentNode[]) {
  emit("update:content", next);
}

function addRoot(kind: "collection" | "file" | "group") {
  const node = kind === "group" ? emptyGroup() : kind === "file" ? emptyFile() : emptyCollection();
  node.name = kind === "group" ? "group" : kind === "file" ? "file" : "collection";
  if (kind !== "group") node.path = kind === "file" ? "src/data/file.json" : "src/content/collection";
  const next = [...props.content, node];
  emitTree(next);
  selected.value = [next.length - 1];
}

function patchSelected(patch: Partial<ContentNode>) {
  if (!selected.value.length) return;
  emitTree(updateNode(props.content, selected.value, patch));
}

function removeSelected() {
  if (!selected.value.length) return;
  emitTree(removeNode(props.content, selected.value));
  selected.value = [];
}

function addChildToSelected(kind: "collection" | "file" | "group") {
  const parent = selectedNode.value;
  if (!parent || (parent.type ?? "collection") !== "group") return;
  const child = kind === "group" ? emptyGroup() : kind === "file" ? emptyFile() : emptyCollection();
  child.name = kind;
  const path = selected.value;
  const key = childKey(parent);
  const nextParent = addChild(parent, child);
  emitTree(updateNode(props.content, path, { [key]: nextParent[key] }));
  selected.value = [...path, childrenOf(nextParent).length - 1];
}

function fieldNames(node: ContentNode): string[] {
  const fields = Array.isArray(node.fields) ? node.fields : [];
  return fields.map(f => (f && typeof f === "object" && "name" in f ? String((f as FieldAuthoring).name) : "")).filter(Boolean);
}

function setFields(fields: unknown[]) {
  patchSelected({ fields });
}

const componentNames = computed(() => Object.keys(props.components));
const selectedComponent = ref<string | null>(null);

function addComponent() {
  let name = "component";
  let i = 1;
  while (name in props.components) name = `component${i++}`;
  const next = { ...props.components, [name]: emptyComponentDef() };
  emit("update:components", next);
  selectedComponent.value = name;
}

function renameComponent(from: string, to: string) {
  if (!to || to === from || to in props.components) return;
  const next: Record<string, unknown> = {};
  for (const [k, v] of Object.entries(props.components)) next[k === from ? to : k] = v;
  emit("update:components", next);
  selectedComponent.value = to;
}

function patchComponentFields(name: string, fields: unknown[]) {
  const cur = props.components[name];
  const base = cur && typeof cur === "object" ? { ...(cur as object) } : emptyComponentDef();
  emit("update:components", { ...props.components, [name]: { ...base, type: "object", fields } });
}

function removeComponent(name: string) {
  const next = { ...props.components };
  delete next[name];
  emit("update:components", next);
  if (selectedComponent.value === name) selectedComponent.value = null;
}

function nodeType(n: ContentNode) {
  return n.type ?? "collection";
}

function filenameTemplate(node: ContentNode): string {
  if (typeof node.filename === "string") return node.filename;
  return node.filename?.template ?? "";
}

function filenameField(node: ContentNode): string {
  if (typeof node.filename === "string" || !node.filename) return "hidden";
  const field = node.filename.field;
  return field === true ? "always" : field === "create" ? "create" : "hidden";
}

function setFilename(template: string, field: string) {
  const trimmed = template.trim();
  if (!trimmed) {
    patchSelected({ filename: undefined });
    return;
  }
  const visibility = field === "always" ? true : field === "create" ? "create" : false;
  patchSelected({ filename: visibility === false ? trimmed : { template: trimmed, field: visibility } });
}

function opsOf(node: ContentNode) {
  const file = nodeType(node) === "file";
  return {
    create: node.operations?.create ?? true,
    rename: node.operations?.rename ?? !file,
    delete: node.operations?.delete ?? true,
  };
}

function setOp(node: ContentNode, key: "create" | "rename" | "delete", value: boolean) {
  patchSelected({ operations: { ...opsOf(node), [key]: value } });
}

function delimiterOpen(node: ContentNode): string {
  if (typeof node.delimiters === "string") return node.delimiters;
  return node.delimiters?.[0] ?? "";
}

function delimiterClose(node: ContentNode): string {
  if (typeof node.delimiters === "string") return node.delimiters;
  return node.delimiters?.[1] ?? "";
}

function setDelimiters(open: string, close: string) {
  if (!open && !close) patchSelected({ delimiters: undefined });
  else if (open === close) patchSelected({ delimiters: open });
  else patchSelected({ delimiters: [open, close] });
}
</script>

<template>
  <div class="grid gap-4" data-testid="content-schema-builder">
    <div class="flex gap-2">
      <UButton
        v-for="t in tabs"
        :key="t.value"
        type="button"
        size="sm"
        :color="tab === t.value ? 'primary' : 'neutral'"
        :variant="tab === t.value ? 'soft' : 'ghost'"
        :label="t.label"
        :data-testid="`schema-tab-${t.value}`"
        @click="tab = t.value as 'content' | 'components'"
      />
    </div>

    <template v-if="tab === 'content'">
      <div class="grid gap-4 md:grid-cols-[minmax(12rem,16rem)_1fr]">
        <div class="grid gap-2">
          <div class="flex flex-wrap gap-1">
            <UButton type="button" size="xs" color="neutral" variant="outline" label="Add collection" data-testid="schema-add-collection" @click="addRoot('collection')" />
            <UButton type="button" size="xs" color="neutral" variant="outline" label="Add file" data-testid="schema-add-file" @click="addRoot('file')" />
            <UButton type="button" size="xs" color="neutral" variant="outline" label="Add group" data-testid="schema-add-group" @click="addRoot('group')" />
          </div>
          <ul class="flex flex-col gap-1" data-testid="schema-tree" aria-label="Content tree">
            <template v-for="(node, i) in content" :key="i">
              <li>
                <button
                  type="button"
                  class="hover:bg-elevated w-full rounded px-2 py-1 text-left text-sm"
                  :class="selected.length === 1 && selected[0] === i ? 'bg-elevated font-medium' : ''"
                  data-testid="schema-tree-node"
                  @click="selectPath([i])"
                >
                  {{ labelOf(node) }}
                  <span class="text-muted text-xs"> · {{ nodeType(node) }}</span>
                </button>
                <ul v-if="nodeType(node) === 'group' && childrenOf(node).length" class="ml-3 border-l border-default pl-2">
                  <li v-for="(child, j) in childrenOf(node)" :key="j">
                    <button
                      type="button"
                      class="hover:bg-elevated w-full rounded px-2 py-1 text-left text-sm"
                      :class="selected[0] === i && selected[1] === j ? 'bg-elevated font-medium' : ''"
                      data-testid="schema-tree-node"
                      @click="selectPath([i, j])"
                    >
                      {{ labelOf(child) }}
                      <span class="text-muted text-xs"> · {{ nodeType(child) }}</span>
                    </button>
                  </li>
                </ul>
              </li>
            </template>
          </ul>
        </div>

        <div v-if="selectedNode" class="grid gap-3">
          <div class="flex flex-wrap gap-2">
            <template v-if="nodeType(selectedNode) === 'group'">
              <UButton type="button" size="xs" color="neutral" variant="outline" label="Add child collection" data-testid="schema-add-child-collection" @click="addChildToSelected('collection')" />
              <UButton type="button" size="xs" color="neutral" variant="outline" label="Add child file" data-testid="schema-add-child-file" @click="addChildToSelected('file')" />
              <UButton type="button" size="xs" color="neutral" variant="outline" label="Add child group" data-testid="schema-add-child-group" @click="addChildToSelected('group')" />
            </template>
            <UButton type="button" size="xs" color="error" variant="ghost" label="Remove" @click="removeSelected" />
          </div>
          <UFormField label="Name" size="sm">
            <UInput :model-value="selectedNode.name" data-testid="schema-node-name" @update:model-value="patchSelected({ name: String($event) })" />
          </UFormField>
          <UFormField label="Label" size="sm">
            <UInput :model-value="selectedNode.label ?? ''" @update:model-value="patchSelected({ label: String($event) || undefined })" />
          </UFormField>
          <template v-if="nodeType(selectedNode) !== 'group'">
            <UFormField label="Path" size="sm">
              <UInput :model-value="selectedNode.path ?? ''" data-testid="schema-node-path" @update:model-value="patchSelected({ path: String($event) })" />
            </UFormField>
            <UFormField v-if="nodeType(selectedNode) === 'collection'" label="Pattern" size="sm">
              <UInput :model-value="selectedNode.pattern ?? ''" @update:model-value="patchSelected({ pattern: String($event) || undefined })" />
            </UFormField>
            <UFormField v-if="nodeType(selectedNode) === 'collection'" label="Subfolders" size="sm">
              <UCheckbox
                :model-value="!!selectedNode.subfolders"
                label="Allow nested folders"
                data-testid="schema-subfolders"
                @update:model-value="patchSelected({ subfolders: $event ? true : undefined })"
              />
            </UFormField>
            <UFormField label="Exclude (one path per line)" size="sm">
              <UTextarea
                :model-value="(selectedNode.exclude ?? []).join('\n')"
                :rows="2"
                data-testid="schema-exclude"
                @update:model-value="patchSelected({ exclude: String($event).split('\n').map(s => s.trim()).filter(Boolean) })"
              />
            </UFormField>
            <UFormField label="Kind" size="sm">
              <USelect
                :model-value="selectedNode.kind ?? 'markdown'"
                :items="KINDS.map(v => ({ label: v, value: v }))"
                class="w-full"
                data-testid="schema-kind"
                @update:model-value="patchSelected({ kind: String($event) })"
              />
            </UFormField>
            <UFormField label="Format" size="sm">
              <USelect
                :model-value="selectedNode.format ?? ''"
                :items="FORMATS.map(v => ({ label: v || '(from kind)', value: v }))"
                class="w-full"
                data-testid="schema-format"
                @update:model-value="patchSelected({ format: String($event) || undefined })"
              />
            </UFormField>
            <div class="grid grid-cols-2 gap-2">
              <UFormField label="Opening delimiter" size="sm">
                <UInput :model-value="delimiterOpen(selectedNode)" placeholder="---" @update:model-value="setDelimiters(String($event), delimiterClose(selectedNode))" />
              </UFormField>
              <UFormField label="Closing delimiter" size="sm">
                <UInput :model-value="delimiterClose(selectedNode)" placeholder="---" @update:model-value="setDelimiters(delimiterOpen(selectedNode), String($event))" />
              </UFormField>
            </div>
            <UFormField v-if="nodeType(selectedNode) === 'file'" label="List" size="sm">
              <UCheckbox
                :model-value="!!selectedNode.list || selectedNode.format === 'datagrid'"
                label="This file is a list of entries"
                data-testid="schema-list"
                :disabled="selectedNode.format === 'datagrid'"
                @update:model-value="patchSelected({ list: $event ? true : undefined })"
              />
            </UFormField>
            <UFormField label="Filename template" size="sm">
              <UInput
                :model-value="filenameTemplate(selectedNode)"
                placeholder="{year}-{primary}.md"
                data-testid="schema-filename"
                @update:model-value="setFilename(String($event), filenameField(selectedNode))"
              />
            </UFormField>
            <UFormField label="Show the file name" size="sm">
              <USelect
                :model-value="filenameField(selectedNode)"
                :items="[{ label: 'Hidden', value: 'hidden' }, { label: 'While creating', value: 'create' }, { label: 'Always', value: 'always' }]"
                class="w-full"
                data-testid="schema-filename-field"
                @update:model-value="setFilename(filenameTemplate(selectedNode), String($event))"
              />
            </UFormField>
            <div class="flex flex-wrap gap-3 text-sm">
              <UCheckbox :model-value="opsOf(selectedNode).create" label="Create" @update:model-value="setOp(selectedNode, 'create', !!$event)" />
              <UCheckbox :model-value="opsOf(selectedNode).rename" label="Rename" @update:model-value="setOp(selectedNode, 'rename', !!$event)" />
              <UCheckbox :model-value="opsOf(selectedNode).delete" label="Delete" @update:model-value="setOp(selectedNode, 'delete', !!$event)" />
            </div>
            <UFormField label="Preview link" size="sm" description="Open preview in the content editor. Use {slug} for the entry id.">
              <PreviewLinkBuilder
                :model-value="selectedNode.preview"
                :fields="fieldNames(selectedNode)"
                @update:model-value="patchSelected({ preview: $event })"
              />
            </UFormField>
            <p class="text-sm font-medium">Fields</p>
            <FieldSchemaEditor :fields="Array.isArray(selectedNode.fields) ? selectedNode.fields : []" @update:fields="setFields" />
            <template v-if="nodeType(selectedNode) === 'collection'">
              <p class="text-sm font-medium">List view</p>
              <ViewSchemaEditor
                :model-value="selectedNode.view"
                :field-names="fieldNames(selectedNode)"
                @update:model-value="patchSelected({ view: $event })"
              />
            </template>
          </template>
        </div>
        <div v-else class="grid gap-2">
          <p class="text-muted text-sm">No collections in <code>orso.json</code> yet. Add one to replace the Astro manifest catalog after Save.</p>
          <UButton type="button" size="sm" color="primary" variant="soft" label="Add first collection" data-testid="schema-empty-cta" @click="addRoot('collection')" />
        </div>
      </div>
    </template>

    <template v-else>
      <div class="grid gap-3">
        <UButton type="button" size="sm" color="neutral" variant="outline" label="Add component" data-testid="schema-add-component" @click="addComponent" />
        <ul class="flex flex-col gap-1">
          <li v-for="name in componentNames" :key="name">
            <button type="button" class="hover:bg-elevated w-full rounded px-2 py-1 text-left text-sm" @click="selectedComponent = name">{{ name }}</button>
          </li>
        </ul>
        <div v-if="selectedComponent" class="grid gap-3">
          <UFormField label="Component name" size="sm">
            <UInput :model-value="selectedComponent" @update:model-value="renameComponent(selectedComponent!, String($event))" />
          </UFormField>
          <FieldSchemaEditor
            :fields="Array.isArray((components[selectedComponent] as FieldAuthoring | undefined)?.fields) ? (components[selectedComponent] as FieldAuthoring).fields! : []"
            @update:fields="patchComponentFields(selectedComponent!, $event)"
          />
          <UButton type="button" size="xs" color="error" variant="ghost" label="Remove component" @click="removeComponent(selectedComponent!)" />
        </div>
      </div>
    </template>

    <p v-if="errors?.content" role="alert" class="text-error text-xs" data-testid="schema-error-content">{{ errors.content }}</p>
    <p v-if="errors?.components" role="alert" class="text-error text-xs">{{ errors.components }}</p>
  </div>
</template>

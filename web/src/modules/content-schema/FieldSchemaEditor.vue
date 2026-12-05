<script setup lang="ts">
import { emptyField, patternParts, patternValue, updateField, type FieldAuthoring } from "./model";

const props = defineProps<{ fields: unknown[] }>();
const emit = defineEmits<{ "update:fields": [unknown[]] }>();

const FIELD_TYPES = [
  { label: "string", value: "string" },
  { label: "text", value: "text" },
  { label: "number", value: "number" },
  { label: "boolean", value: "boolean" },
  { label: "date", value: "date" },
  { label: "select", value: "select" },
  { label: "image", value: "image" },
  { label: "file", value: "file" },
  { label: "reference", value: "reference" },
  { label: "object", value: "object" },
  { label: "array", value: "array" },
  { label: "block", value: "block" },
  { label: "code", value: "code" },
  { label: "uuid", value: "uuid" },
  { label: "rich-text", value: "rich-text" },
];

function asField(f: unknown): FieldAuthoring {
  return f && typeof f === "object" ? (f as FieldAuthoring) : emptyField();
}

function patch(index: number, next: Partial<FieldAuthoring>) {
  emit("update:fields", updateField(props.fields, index, next));
}

function add() {
  emit("update:fields", [...props.fields, emptyField()]);
}

function remove(index: number) {
  emit("update:fields", props.fields.filter((_, i) => i !== index));
}

function valuesOf(field: FieldAuthoring): string {
  return Array.isArray(field.values) ? field.values.map(String).join("\n") : "";
}

function setValues(index: number, raw: string) {
  const values = raw.split("\n").map(s => s.trim()).filter(Boolean);
  patch(index, { values: values.length ? values : undefined });
}

function blocksOf(field: FieldAuthoring): FieldAuthoring[] {
  return Array.isArray(field.blocks) ? field.blocks as FieldAuthoring[] : [];
}

function setBlocks(index: number, blocks: FieldAuthoring[]) {
  patch(index, { blocks });
}
</script>

<template>
  <div class="grid gap-3" data-testid="schema-fields">
    <div
      v-for="(raw, index) in fields"
      :key="index"
      class="grid gap-2 rounded-md border border-default p-3"
      data-testid="schema-field-row"
    >
      <div class="grid grid-cols-2 gap-2">
        <UFormField label="Name" size="sm">
          <UInput :model-value="asField(raw).name" data-testid="schema-field-name" @update:model-value="patch(index, { name: String($event) })" />
        </UFormField>
        <UFormField label="Type" size="sm">
          <USelect
            :model-value="asField(raw).component ? 'component' : (asField(raw).type ?? 'string')"
            :items="[...FIELD_TYPES, { label: 'component', value: 'component' }]"
            class="w-full"
            @update:model-value="(v: string) => patch(index, v === 'component' ? { type: undefined, component: asField(raw).component || '' } : { type: v, component: undefined })"
          />
        </UFormField>
      </div>
      <UFormField v-if="asField(raw).component" label="Component" size="sm">
        <UInput :model-value="asField(raw).component" @update:model-value="patch(index, { component: String($event), type: undefined })" />
      </UFormField>
      <div class="grid grid-cols-2 gap-2">
        <UFormField label="Label" size="sm">
          <UInput :model-value="asField(raw).label ?? ''" @update:model-value="patch(index, { label: String($event) || undefined })" />
        </UFormField>
        <UFormField label="Description" size="sm">
          <UInput :model-value="asField(raw).description ?? ''" @update:model-value="patch(index, { description: String($event) || undefined })" />
        </UFormField>
      </div>
      <div v-if="asField(raw).type === 'string' || asField(raw).type === 'text' || asField(raw).type === 'code'" class="grid gap-2 sm:grid-cols-2">
        <UFormField label="Pattern" size="sm">
          <UInput :model-value="patternParts(asField(raw)).regex" placeholder="^[a-z0-9-]+$" @update:model-value="patch(index, { pattern: patternValue(String($event), patternParts(asField(raw)).message) })" />
        </UFormField>
        <UFormField label="Pattern message" size="sm">
          <UInput :model-value="patternParts(asField(raw)).message" placeholder="Use lowercase letters, digits and dashes" @update:model-value="patch(index, { pattern: patternValue(patternParts(asField(raw)).regex, String($event)) })" />
        </UFormField>
      </div>
      <UFormField v-if="asField(raw).type === 'select'" label="Values (one per line)" size="sm">
        <UTextarea :model-value="valuesOf(asField(raw))" :rows="3" @update:model-value="setValues(index, String($event))" />
      </UFormField>
      <UFormField v-if="asField(raw).type === 'reference'" label="Collection" size="sm">
        <UInput :model-value="String(asField(raw).collection ?? '')" @update:model-value="patch(index, { collection: String($event) || undefined })" />
      </UFormField>
      <UFormField v-if="asField(raw).type === 'code'" label="Language" size="sm">
        <UInput :model-value="String(asField(raw).language ?? '')" placeholder="ts" @update:model-value="patch(index, { language: String($event) || undefined })" />
      </UFormField>
      <div class="flex flex-wrap gap-3 text-sm">
        <label class="flex items-center gap-1"><input type="checkbox" :checked="asField(raw).required !== false" @change="patch(index, { required: ($event.target as HTMLInputElement).checked })" /> Required</label>
        <label class="flex items-center gap-1"><input type="checkbox" :checked="!!asField(raw).hidden" @change="patch(index, { hidden: ($event.target as HTMLInputElement).checked })" /> Hidden</label>
        <label class="flex items-center gap-1"><input type="checkbox" :checked="!!asField(raw).readonly" @change="patch(index, { readonly: ($event.target as HTMLInputElement).checked })" /> Readonly</label>
      </div>
      <UButton type="button" color="neutral" variant="ghost" size="xs" label="Remove field" @click="remove(index)" />
      <FieldSchemaEditor
        v-if="asField(raw).type === 'object'"
        class="ml-2 border-l border-default pl-3"
        :fields="Array.isArray(asField(raw).fields) ? asField(raw).fields! : []"
        @update:fields="patch(index, { fields: $event as FieldAuthoring[] })"
      />
      <div v-else-if="asField(raw).type === 'block'" class="ml-2 grid gap-2 border-l border-default pl-3">
        <p class="text-xs font-medium">Blocks</p>
        <div v-for="(block, blockIndex) in blocksOf(asField(raw))" :key="blockIndex" class="grid gap-2">
          <UInput :model-value="block.name" placeholder="Block name" @update:model-value="setBlocks(index, blocksOf(asField(raw)).map((b, i) => i === blockIndex ? { ...b, name: String($event) } : b))" />
          <FieldSchemaEditor
            :fields="Array.isArray(block.fields) ? block.fields : []"
            @update:fields="setBlocks(index, blocksOf(asField(raw)).map((b, i) => i === blockIndex ? { ...b, fields: $event as FieldAuthoring[] } : b))"
          />
        </div>
        <UButton type="button" size="xs" color="neutral" variant="outline" label="Add block" @click="setBlocks(index, [...blocksOf(asField(raw)), { name: 'block', type: 'object', fields: [] }])" />
      </div>
    </div>
    <UButton type="button" color="neutral" variant="outline" size="sm" icon="i-hugeicons-plus-sign" label="Add field" data-testid="schema-add-field" @click="add" />
  </div>
</template>

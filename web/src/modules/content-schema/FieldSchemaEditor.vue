<script setup lang="ts">
import { emptyField, listOf, optionsOf, patternParts, patternValue, setRepeatable, updateField, withList, withOptions, type FieldAuthoring, type ListSettings } from "./model";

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

function replace(index: number, next: FieldAuthoring) {
  emit("update:fields", props.fields.map((f, i) => (i === index ? next : f)));
}

function valuesOf(field: FieldAuthoring): string {
  return (optionsOf(field).values ?? []).map(String).join("\n");
}

function setValues(index: number, raw: string) {
  const values = raw.split("\n").map(s => s.trim()).filter(Boolean);
  replace(index, withOptions(asField(props.fields[index]), { values: values.length ? values : undefined }));
}

/** A field can repeat unless it already holds several values (an array, a multiple select, blocks) or is the body. */
function canRepeat(field: FieldAuthoring): boolean {
  return field.type !== "block" && field.type !== "rich-text" && field.type !== "array" && !field.component && !optionsOf(field).multiple;
}

function setListSetting(index: number, next: Partial<ListSettings>) {
  const field = asField(props.fields[index]);
  replace(index, withList(field, { ...(listOf(field) ?? {}), ...next }));
}

function count(raw: unknown): number | undefined {
  const n = Number.parseInt(String(raw), 10);
  return Number.isFinite(n) && n >= 0 ? n : undefined;
}

/** `type: array` fields edit their item field in place. */
function itemOf(field: FieldAuthoring): FieldAuthoring {
  return (field.items && typeof field.items === "object" ? field.items : { type: "string" }) as FieldAuthoring;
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
        <UInput :model-value="optionsOf(asField(raw)).collection ?? ''" @update:model-value="replace(index, withOptions(asField(raw), { collection: String($event) || undefined }))" />
      </UFormField>
      <UFormField v-if="asField(raw).type === 'file' || asField(raw).type === 'image'" label="Media library" size="sm" description="Library name, or false to hide browse/upload. Empty uses the first library.">
        <UInput
          :model-value="optionsOf(asField(raw)).media === false ? 'false' : String(optionsOf(asField(raw)).media ?? '')"
          placeholder="docs"
          data-testid="schema-field-media"
          @update:model-value="replace(index, withOptions(asField(raw), { media: String($event) === 'false' ? false : (String($event) || undefined) }))"
        />
      </UFormField>
      <label v-if="asField(raw).type === 'select' || asField(raw).type === 'reference'" class="flex items-center gap-1 text-sm">
        <input type="checkbox" :checked="!!optionsOf(asField(raw)).multiple" data-testid="schema-field-multiple" @change="replace(index, withOptions(asField(raw), { multiple: ($event.target as HTMLInputElement).checked || undefined }))" /> Allow several values
      </label>
      <UFormField v-if="asField(raw).type === 'array'" label="Item type" size="sm">
        <USelect
          :model-value="itemOf(asField(raw)).type ?? 'string'"
          :items="FIELD_TYPES.filter(t => t.value !== 'array' && t.value !== 'rich-text' && t.value !== 'block')"
          class="w-full"
          @update:model-value="(v: string) => patch(index, { items: { ...itemOf(asField(raw)), type: v } })"
        />
      </UFormField>
      <div v-if="listOf(asField(raw))" class="grid gap-2 sm:grid-cols-2" data-testid="schema-field-list">
        <UFormField label="Fewest items" size="sm">
          <UInput type="number" min="0" :model-value="listOf(asField(raw))!.min ?? ''" @update:model-value="setListSetting(index, { min: count($event) })" />
        </UFormField>
        <UFormField label="Most items" size="sm">
          <UInput type="number" min="0" :model-value="listOf(asField(raw))!.max ?? ''" @update:model-value="setListSetting(index, { max: count($event) })" />
        </UFormField>
        <UFormField label="Item summary" size="sm" description="Shown on each item card, e.g. {index}. {fields.title}">
          <UInput :model-value="listOf(asField(raw))!.summary ?? ''" @update:model-value="setListSetting(index, { summary: String($event) || undefined })" />
        </UFormField>
        <label class="flex items-center gap-1 self-end text-sm">
          <input type="checkbox" :checked="!!listOf(asField(raw))!.collapsed" @change="setListSetting(index, { collapsed: ($event.target as HTMLInputElement).checked || undefined })" /> Start items collapsed
        </label>
      </div>
      <UFormField v-if="asField(raw).type === 'code'" label="Language" size="sm">
        <UInput :model-value="String(asField(raw).language ?? '')" placeholder="ts" @update:model-value="patch(index, { language: String($event) || undefined })" />
      </UFormField>
      <div class="flex flex-wrap gap-3 text-sm">
        <label class="flex items-center gap-1"><input type="checkbox" :checked="asField(raw).required !== false" @change="patch(index, { required: ($event.target as HTMLInputElement).checked })" /> Required</label>
        <label class="flex items-center gap-1"><input type="checkbox" :checked="!!asField(raw).hidden" @change="patch(index, { hidden: ($event.target as HTMLInputElement).checked })" /> Hidden</label>
        <label class="flex items-center gap-1"><input type="checkbox" :checked="!!asField(raw).readonly" @change="patch(index, { readonly: ($event.target as HTMLInputElement).checked })" /> Readonly</label>
        <label v-if="canRepeat(asField(raw)) || listOf(asField(raw))" class="flex items-center gap-1"><input type="checkbox" :checked="!!listOf(asField(raw))" data-testid="schema-field-repeatable" @change="replace(index, setRepeatable(asField(raw), ($event.target as HTMLInputElement).checked))" /> Repeatable</label>
      </div>
      <UButton type="button" color="neutral" variant="ghost" size="xs" label="Remove field" @click="remove(index)" />
      <FieldSchemaEditor
        v-if="asField(raw).type === 'array' && itemOf(asField(raw)).type === 'object'"
        class="ml-2 border-l border-default pl-3"
        :fields="Array.isArray(itemOf(asField(raw)).fields) ? itemOf(asField(raw)).fields! : []"
        @update:fields="patch(index, { items: { ...itemOf(asField(raw)), fields: $event as FieldAuthoring[] } })"
      />
      <FieldSchemaEditor
        v-else-if="asField(raw).type === 'object'"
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

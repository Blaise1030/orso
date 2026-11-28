<script setup lang="ts">
import { emptyField, updateField, type FieldAuthoring } from "./model";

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
  { label: "reference", value: "reference" },
  { label: "object", value: "object" },
  { label: "array", value: "array" },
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
            @update:model-value="(v: string) => patch(index, v === 'component' ? { type: undefined, component: asField(raw).component || 'seo' } : { type: v, component: undefined })"
          />
        </UFormField>
      </div>
      <UFormField v-if="asField(raw).component" label="Component" size="sm">
        <UInput :model-value="asField(raw).component" @update:model-value="patch(index, { component: String($event), type: undefined })" />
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
    </div>
    <UButton type="button" color="neutral" variant="outline" size="sm" icon="i-hugeicons-plus-sign" label="Add field" data-testid="schema-add-field" @click="add" />
  </div>
</template>

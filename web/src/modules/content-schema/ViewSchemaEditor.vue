<script setup lang="ts">
import type { ContentView } from "@/core/types";

const props = defineProps<{ modelValue?: ContentView; fieldNames: string[] }>();
const emit = defineEmits<{ "update:modelValue": [ContentView | undefined] }>();

function ensure(): ContentView {
  return props.modelValue ?? { fields: [] };
}

function setFields(raw: string) {
  const fields = raw.split(",").map(s => s.trim()).filter(Boolean);
  emit("update:modelValue", { ...ensure(), fields });
}

function setPrimary(v: string) {
  emit("update:modelValue", { ...ensure(), primary: v || undefined });
}

function setDefaultSort(v: string) {
  const cur = ensure();
  emit("update:modelValue", { ...cur, default: { ...cur.default, sort: v || undefined } });
}

function setDefaultOrder(v: string) {
  const cur = ensure();
  emit("update:modelValue", { ...cur, default: { ...cur.default, order: v || undefined } });
}
</script>

<template>
  <div class="grid gap-3" data-testid="schema-view">
    <UFormField label="Columns (comma-separated paths)" size="sm">
      <UInput
        :model-value="(modelValue?.fields ?? []).join(', ')"
        :placeholder="fieldNames.join(', ') || 'title, date'"
        data-testid="schema-view-fields"
        @update:model-value="setFields(String($event))"
      />
    </UFormField>
    <UFormField label="Primary" size="sm">
      <UInput :model-value="modelValue?.primary ?? ''" data-testid="schema-view-primary" @update:model-value="setPrimary(String($event))" />
    </UFormField>
    <div class="grid grid-cols-2 gap-2">
      <UFormField label="Default sort" size="sm">
        <UInput :model-value="modelValue?.default?.sort ?? ''" @update:model-value="setDefaultSort(String($event))" />
      </UFormField>
      <UFormField label="Order" size="sm">
        <USelect
          :model-value="modelValue?.default?.order ?? 'asc'"
          :items="[{ label: 'asc', value: 'asc' }, { label: 'desc', value: 'desc' }]"
          class="w-full"
          @update:model-value="setDefaultOrder(String($event))"
        />
      </UFormField>
    </div>
  </div>
</template>

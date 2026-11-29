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

function setList(key: "sort" | "search", raw: string) {
  const items = raw.split(",").map(s => s.trim()).filter(Boolean);
  emit("update:modelValue", { ...ensure(), [key]: items.length ? items : undefined });
}

function setDefaultSearch(v: string) {
  const cur = ensure();
  emit("update:modelValue", { ...cur, default: { ...cur.default, search: v || undefined } });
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
    <UFormField label="Sort fields (comma-separated)" size="sm">
      <UInput
        :model-value="(modelValue?.sort ?? []).join(', ')"
        placeholder="date, title"
        data-testid="schema-view-sort"
        @update:model-value="setList('sort', String($event))"
      />
    </UFormField>
    <UFormField label="Search fields (comma-separated)" size="sm">
      <UInput
        :model-value="(modelValue?.search ?? []).join(', ')"
        placeholder="title, id"
        data-testid="schema-view-search"
        @update:model-value="setList('search', String($event))"
      />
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
    <UFormField label="Default search" size="sm">
      <UInput
        :model-value="modelValue?.default?.search ?? ''"
        data-testid="schema-view-default-search"
        @update:model-value="setDefaultSearch(String($event))"
      />
    </UFormField>
  </div>
</template>

<script setup lang="ts">
import { computed } from "vue";
import UButton from "@nuxt/ui/components/Button.vue";
import UFormField from "@nuxt/ui/components/FormField.vue";
import UInput from "@nuxt/ui/components/Input.vue";
import USelect from "@nuxt/ui/components/Select.vue";

/**
 * Settings editor for root `media`: one folder, or several named libraries with categories,
 * extensions and rename. Emits the orso.yml shape (string shorthand is not written from here).
 */
export type MediaLibraryDraft = {
  name?: string;
  label?: string;
  input: string;
  output: string;
  categories?: string[];
  extensions?: string[];
  rename?: boolean | "safe" | "random";
};

const CATEGORIES = ["image", "document", "video", "audio", "compressed", "code", "font", "spreadsheet"] as const;
const RENAME = [
  { label: "Keep original name", value: "false" },
  { label: "URL-safe", value: "safe" },
  { label: "Random", value: "random" },
];

const props = defineProps<{ modelValue: unknown }>();
const emit = defineEmits<{ "update:modelValue": [value: MediaLibraryDraft | MediaLibraryDraft[] | undefined] }>();

function asList(value: unknown): MediaLibraryDraft[] {
  if (!value) return [];
  if (typeof value === "string") return [{ input: value, output: `/${value.replace(/^\/+|\/+$/g, "")}` }];
  if (Array.isArray(value)) {
    return value.filter(v => v && typeof v === "object").map(v => ({ ...(v as MediaLibraryDraft) }));
  }
  if (typeof value === "object") return [{ ...(value as MediaLibraryDraft) }];
  return [];
}

const libraries = computed({
  get: () => {
    const list = asList(props.modelValue);
    return list.length ? list : [{ name: "default", input: "public/uploads", output: "/uploads" }];
  },
  set: (next: MediaLibraryDraft[]) => {
    if (!next.length) { emit("update:modelValue", undefined); return; }
    if (next.length === 1 && (!next[0]!.name || next[0]!.name === "default")) {
      const { name: _n, ...rest } = next[0]!;
      emit("update:modelValue", rest);
      return;
    }
    emit("update:modelValue", next.map(lib => ({
      ...lib,
      name: lib.name || "library",
      categories: lib.categories?.length ? lib.categories : undefined,
      extensions: lib.extensions?.length ? lib.extensions : undefined,
      rename: lib.rename === false || lib.rename === undefined ? undefined : lib.rename,
    })));
  },
});

function patch(index: number, next: Partial<MediaLibraryDraft>) {
  libraries.value = libraries.value.map((lib, i) => (i === index ? { ...lib, ...next } : lib));
}

function renameValue(lib: MediaLibraryDraft): string {
  if (lib.rename === true || lib.rename === "safe") return "safe";
  if (lib.rename === "random") return "random";
  return "false";
}

function setRename(index: number, raw: string) {
  patch(index, { rename: raw === "false" ? false : raw === "random" ? "random" : "safe" });
}

function toggleCategory(index: number, category: string, on: boolean) {
  const current = new Set(libraries.value[index]?.categories ?? []);
  if (on) current.add(category); else current.delete(category);
  patch(index, { categories: [...current] });
}

function setExtensions(index: number, raw: string) {
  const extensions = raw.split(/[\s,]+/).map(s => s.trim().replace(/^\./, "")).filter(Boolean);
  patch(index, { extensions: extensions.length ? extensions : undefined });
}

function add() {
  libraries.value = [...libraries.value, { name: `library${libraries.value.length + 1}`, input: "public/files", output: "/files" }];
}

function remove(index: number) {
  libraries.value = libraries.value.filter((_, i) => i !== index);
}
</script>

<template>
  <div class="grid gap-3" data-testid="media-libraries-editor">
    <div
      v-for="(lib, index) in libraries"
      :key="index"
      class="grid gap-2 rounded-md border border-default p-3"
      :data-testid="`media-library-${index}`"
    >
      <div class="grid gap-2 sm:grid-cols-2">
        <UFormField label="Name" size="sm">
          <UInput :model-value="lib.name ?? ''" placeholder="docs" data-testid="media-lib-name" @update:model-value="patch(index, { name: String($event) || undefined })" />
        </UFormField>
        <UFormField label="Label" size="sm">
          <UInput :model-value="lib.label ?? ''" placeholder="Documents" @update:model-value="patch(index, { label: String($event) || undefined })" />
        </UFormField>
        <UFormField label="Input folder" size="sm">
          <UInput :model-value="lib.input" placeholder="public/docs" data-testid="media-lib-input" @update:model-value="patch(index, { input: String($event) })" />
        </UFormField>
        <UFormField label="Output path" size="sm">
          <UInput :model-value="lib.output" placeholder="/docs" data-testid="media-lib-output" @update:model-value="patch(index, { output: String($event) })" />
        </UFormField>
      </div>
      <UFormField label="Categories" size="sm">
        <div class="flex flex-wrap gap-2 text-sm">
          <label v-for="category in CATEGORIES" :key="category" class="flex items-center gap-1">
            <input type="checkbox" :checked="(lib.categories ?? []).includes(category)" @change="toggleCategory(index, category, ($event.target as HTMLInputElement).checked)" />
            {{ category }}
          </label>
        </div>
      </UFormField>
      <UFormField label="Extensions (override categories)" size="sm">
        <UInput :model-value="(lib.extensions ?? []).join(', ')" placeholder="pdf, png" data-testid="media-lib-extensions" @update:model-value="setExtensions(index, String($event))" />
      </UFormField>
      <UFormField label="Rename uploads" size="sm">
        <USelect :model-value="renameValue(lib)" :items="RENAME" class="w-full" data-testid="media-lib-rename" @update:model-value="setRename(index, String($event))" />
      </UFormField>
      <UButton v-if="libraries.length > 1" type="button" color="neutral" variant="ghost" size="xs" label="Remove library" @click="remove(index)" />
    </div>
    <UButton type="button" color="neutral" variant="outline" size="sm" icon="i-hugeicons-plus-sign" label="Add media library" data-testid="media-add-library" @click="add" />
  </div>
</template>

<script setup lang="ts">
import { computed } from "vue";
import UButton from "@nuxt/ui/components/Button.vue";
import UInput from "@nuxt/ui/components/Input.vue";
import { previewLink } from "@/modules/content/previewLink";

const props = defineProps<{ modelValue?: string; fields: string[] }>();
const emit = defineEmits<{ "update:modelValue": [string | undefined] }>();

const tokens = computed(() => {
  const names = ["slug", "primary", ...props.fields.filter(name => name && name !== "slug")];
  return [...new Set(names)];
});

const example = computed(() => {
  const template = props.modelValue?.trim();
  if (!template) return "";
  const sample: Record<string, unknown> = {};
  for (const name of props.fields) sample[name] = name;
  return previewLink(template, "welcome", "title", sample);
});

function insert(token: string) {
  const current = props.modelValue ?? "";
  const glue = current && !current.endsWith("/") ? "/" : "";
  emit("update:modelValue", `${current}${glue}{${token}}`);
}
</script>

<template>
  <div class="grid gap-2" data-testid="schema-preview">
    <UInput
      :model-value="modelValue ?? ''"
      placeholder="/blog/{slug}/"
      data-testid="schema-preview-template"
      @update:model-value="emit('update:modelValue', String($event) || undefined)"
    />
    <div class="flex flex-wrap gap-1">
      <UButton
        v-for="token in tokens"
        :key="token"
        type="button"
        size="xs"
        color="neutral"
        variant="outline"
        :label="`{${token}}`"
        @click="insert(token)"
      />
    </div>
    <p v-if="example" class="text-muted text-xs" data-testid="schema-preview-example">Example: {{ example }}</p>
  </div>
</template>
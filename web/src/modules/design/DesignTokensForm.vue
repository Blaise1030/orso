<script setup lang="ts">
import { computed, ref, toRaw, watch } from "vue";
import type { DesignTokens } from "@/core/types";
import FrontmatterForm from "@/modules/content/FrontmatterForm.vue";
import { DESIGN_FIELDS, formErrors, fromForm, toForm } from "./tokenFields";

/**
 * DESIGN.md tokens in the same field form as content entries. The form keeps its own value so a
 * half-typed or duplicate token name stays on screen (with its error) instead of reaching the draft.
 */
defineOptions({ name: "DesignTokensForm" });
const props = defineProps<{ modelValue: DesignTokens }>();
const emit = defineEmits<{ "update:modelValue": [value: DesignTokens] }>();

const form = ref<Record<string, unknown>>(toForm(props.modelValue));
const errors = computed(() => formErrors(form.value));
let lastEmitted: DesignTokens | null = null;

// A value set from outside (reload, discard, branch switch) replaces the form.
watch(() => props.modelValue, value => {
  if (lastEmitted && toRaw(value) === toRaw(lastEmitted)) return;
  form.value = toForm(value);
});

function update(value: unknown) {
  form.value = value as Record<string, unknown>;
  if (Object.keys(errors.value).length) return;
  lastEmitted = fromForm(form.value, props.modelValue);
  emit("update:modelValue", lastEmitted);
}
</script>

<template>
  <FrontmatterForm class="design-fields" data-testid="design-fields" :descriptor="DESIGN_FIELDS" :model-value="form" :errors="errors" @update:model-value="update" />
</template>

<style scoped>
/* Space between the top-level sections (Brand, Colours, Typography, …); fields inside a card keep the form's spacing. */
.design-fields :deep([data-testid^="field-wrap-"]:not([data-testid*="."]) + [data-testid^="field-wrap-"]:not([data-testid*="."])) {
  margin-top: 1.25rem;
}
</style>

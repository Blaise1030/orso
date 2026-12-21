<script setup lang="ts">
import { ref, watch } from "vue";
import UButton from "@nuxt/ui/components/Button.vue";
import UFormField from "@nuxt/ui/components/FormField.vue";
import UInput from "@nuxt/ui/components/Input.vue";
import USlideover from "@nuxt/ui/components/Slideover.vue";

/**
 * Asks for a pull request's title before Send for review or Publish opens one (F6.1), prefilled
 * with the draft's name. Confirming emits the trimmed title; the caller does the rest.
 */
const open = defineModel<boolean>("open", { default: false });
const props = defineProps<{ name: string; action: string }>();
const emit = defineEmits<{ confirm: [title: string] }>();

const title = ref("");
watch(open, (isOpen) => {
  if (isOpen) title.value = props.name;
}, { immediate: true });

function submit() {
  const t = title.value.trim();
  if (!t) return;
  // Confirm before closing: closing reads as cancel to the parent.
  emit("confirm", t);
  open.value = false;
}
</script>

<template>
  <USlideover
    v-model:open="open"
    side="right"
    title="Pull request title"
    description="Reviewers see this title on GitHub."
  >
    <template #body>
      <form id="pr-title-form" @submit.prevent="submit">
        <UFormField label="Title" name="title" required>
          <UInput v-model="title" class="w-full" :maxlength="256" aria-label="Pull request title" data-testid="pr-title-input" autofocus />
        </UFormField>
      </form>
    </template>
    <template #footer>
      <div class="flex w-full justify-end gap-2">
        <UButton type="button" color="neutral" variant="outline" label="Cancel" @click="open = false" />
        <UButton type="button" :disabled="!title.trim()" :label="action" data-testid="pr-title-submit" @click="submit" />
      </div>
    </template>
  </USlideover>
</template>

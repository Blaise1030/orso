<script setup lang="ts">
import { ref, watch } from "vue";
import { toast } from "@/lib/toast";
import type { ModalProps } from "@nuxt/ui";
import UButton from "@nuxt/ui/components/Button.vue";
import UFormField from "@nuxt/ui/components/FormField.vue";
import UInput from "@nuxt/ui/components/Input.vue";
import UModal from "@nuxt/ui/components/Modal.vue";
import type { Change } from "@/core/types";
import { errorMessage } from "@orso/utils";
import { useChangesStore } from "./store";

/** The draft to rename; the dialog is open while it is set. */
const change = defineModel<Change | null>("change", { required: true });

const store = useChangesStore();
const content = { "data-testid": "rename-draft" } as ModalProps["content"];

const name = ref("");
const busy = ref(false);
watch(change, (c) => { if (c) name.value = c.title; }, { immediate: true });

async function submit() {
  const target = change.value;
  const typed = name.value.trim();
  if (!target || !typed || busy.value) return;
  busy.value = true;
  try {
    await store.renameDraft(target.branch, typed);
    change.value = null;
  } catch (e) {
    toast.error(errorMessage(e));
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <UModal
    :ui="{ content: 'max-w-md' }"
    :open="change !== null"
    :content="content"
    title="Rename draft"
    @update:open="(open) => !open && !busy && (change = null)"
  >
    <template #body>
      <form id="rename-draft-form" @submit.prevent="submit">
        <UFormField label="Name" name="name" required>
          <UInput v-model="name" class="w-full" :maxlength="256" aria-label="Draft name" data-testid="rename-draft-input" autofocus />
        </UFormField>
      </form>
    </template>
    <template #footer>
      <div class="flex w-full justify-end gap-2">
        <UButton type="button" color="neutral" variant="outline" label="Cancel" data-testid="rename-draft-cancel" :disabled="busy" @click="change = null" />
        <UButton type="submit" form="rename-draft-form" :disabled="busy || !name.trim()" label="Rename" data-testid="rename-draft-submit" />
      </div>
    </template>
  </UModal>
</template>

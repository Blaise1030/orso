<script setup lang="ts">
import { ref, watch } from "vue";
import { toast } from "@/lib/toast";
import UAlert from "@nuxt/ui/components/Alert.vue";
import UButton from "@nuxt/ui/components/Button.vue";
import UFormField from "@nuxt/ui/components/FormField.vue";
import UInput from "@nuxt/ui/components/Input.vue";
import USlideover from "@nuxt/ui/components/Slideover.vue";
import UTextarea from "@nuxt/ui/components/Textarea.vue";
import { errorMessage } from "@orso/utils";
import type { Change } from "@/core/types";
import { GIT_WAITING } from "@/core/api";
import { useAssistantStore } from "@/modules/assistant";
import { useChangesStore } from "./store";

const open = defineModel<boolean>("open", { default: false });
const props = withDefaults(
  defineProps<{
    projectId: string;
    heading?: string;
    description?: string;
    /** Why a task is needed (e.g. a save on the live site), shown as a callout above the form. */
    notice?: string;
  }>(),
  {
    heading: "New task",
    description: "Starts from the latest version of the site. Your assistant's saves go on this task.",
  },
);
const emit = defineEmits<{ created: [change: Change] }>();
const store = useChangesStore();
const assistant = useAssistantStore();

const title = ref("");
const details = ref("");

watch(open, (isOpen) => {
  if (isOpen) {
    title.value = "";
    details.value = "";
  }
});

async function submit() {
  if (!title.value.trim() || store.creating || !assistant.gitReady) return;
  try {
    const change = await store.create(props.projectId, title.value, details.value);
    // Emit before closing so parents can clear pending work without treating this as cancel.
    emit("created", change);
    open.value = false;
  } catch (e) {
    toast.error(errorMessage(e));
  }
}
</script>

<template>
  <USlideover v-model:open="open" side="right" inset :title="heading" :description="description" data-testid="new-change-sheet">
    <template #body>
      <!-- The footer's submit button targets this form by id, so Enter in the field and the button both create. -->
      <form id="new-change-form" class="grid gap-4" @submit.prevent="submit">
        <UAlert
          v-if="notice"
          role="status"
          color="neutral"
          variant="outline"
          icon="i-hugeicons-square-lock-02"
          :description="notice"
          data-testid="new-change-notice"
        />
        <UFormField label="Title" name="title" required>
          <UInput
            v-model="title"
            class="w-full"
            placeholder="New post: Launch week"
            aria-label="Task title"
            data-testid="new-change-title"
            autofocus
          />
        </UFormField>
        <UFormField
          label="Description"
          name="description"
          hint="Optional"
          help="Whoever greenlights this task sees it."
        >
          <UTextarea
            v-model="details"
            class="w-full"
            :rows="3"
            autoresize
            :maxrows="8"
            placeholder="What's changing and why"
            aria-label="Task description"
            data-testid="new-change-description"
            @keydown.meta.enter.prevent="submit"
            @keydown.ctrl.enter.prevent="submit"
          />
        </UFormField>
      </form>
    </template>
    <template #footer>
      <div class="flex w-full justify-end gap-2">
        <UButton type="button" color="neutral" variant="outline" label="Cancel" @click="open = false" />
        <UButton
          type="submit"
          form="new-change-form"
          :disabled="!title.trim() || store.creating || !assistant.gitReady"
          :label="store.creating ? 'Creating…' : assistant.gitReady ? 'Create task' : GIT_WAITING"
          data-testid="new-change-submit"
        />
      </div>
    </template>
  </USlideover>
</template>

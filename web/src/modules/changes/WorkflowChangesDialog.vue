<script setup lang="ts">
import { computed, onBeforeUnmount, watch } from "vue";
import type { ModalProps } from "@nuxt/ui";
import UButton from "@nuxt/ui/components/Button.vue";
import UModal from "@nuxt/ui/components/Modal.vue";
import { useChangesStore } from "./store";

/** Asks before Share or Publish sends workflow changes to GitHub, where they can use secrets (F4.3). */
const props = defineProps<{ projectId: string }>();
const store = useChangesStore();
const content = { "data-testid": "workflow-changes" } as ModalProps["content"];

const cancel = () => store.pendingWorkflows?.answer(false);
const draft = computed(() => (store.active ? `${props.projectId}/${store.active.branch}` : null));
// Leaving the draft is a Cancel: the dialog must never ask about one that isn't on screen.
watch(draft, (now) => {
  cancel();
  store.workflowDialogOn = now;
}, { immediate: true });
onBeforeUnmount(() => {
  cancel();
  if (store.workflowDialogOn === draft.value) store.workflowDialogOn = null;
});

/** Control and text-direction characters can make one file name look like another. */
const visible = (file: string) => file.replace(/[\p{Cc}\p{Cf}]/gu, (c) => `\\u{${c.codePointAt(0)!.toString(16)}}`);
</script>

<template>
  <UModal
    :ui="{ content: 'max-w-md' }"
    :open="store.pendingWorkflows !== null"
    :content="content"
    title="This draft changes what GitHub runs"
    description="GitHub runs these files automatically, and they can use the repository's secrets, such as the keys that deploy your site. Continue only if you expected them to change."
    @update:open="(open) => !open && cancel()"
  >
    <template v-if="store.pendingWorkflows" #body>
      <ul class="list-disc space-y-1 pl-5 font-mono text-sm break-all">
        <li v-for="file in store.pendingWorkflows.files" :key="file">{{ visible(file) }}</li>
      </ul>
    </template>
    <template v-if="store.pendingWorkflows" #footer>
      <div class="flex w-full justify-end gap-2">
        <UButton color="neutral" variant="outline" label="Cancel" data-testid="workflow-changes-cancel" @click="cancel" />
        <UButton
          :label="store.pendingWorkflows.action"
          data-testid="workflow-changes-confirm"
          @click="store.pendingWorkflows.answer(true)"
        />
      </div>
    </template>
  </UModal>
</template>

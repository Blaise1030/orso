<script setup lang="ts">
import { ref } from "vue";
import UChatPrompt from "@nuxt/ui/components/ChatPrompt.vue";
import UTextarea from "@nuxt/ui/components/Textarea.vue";

/**
 * The chat composer's frame: chips in the header, the text box, and a footer with a start side
 * (attach, pickers) and an end side (send). It owns no sending: the consumer reacts to `keydown`
 * and `paste` and fills the slots. When `locked` carries a reason, it replaces the text box. The
 * `input` slot replaces the plain textarea (the app's editor with inline badges).
 */
defineProps<{ placeholder: string; locked?: string | null }>();
const text = defineModel<string>({ default: "" });
const emit = defineEmits<{ keydown: [event: KeyboardEvent]; paste: [event: ClipboardEvent] }>();

const textarea = ref<{ textareaRef: HTMLTextAreaElement | null } | null>(null);
defineExpose({ focus: () => textarea.value?.textareaRef?.focus() });
</script>

<template>
  <!-- `as="div"`: sending is driven by the consumer's own keydown and buttons. -->
  <UChatPrompt as="div" variant="outline" :ui="{ header: 'flex-wrap' }">
    <template v-if="$slots.chips" #header><slot name="chips" /></template>
    <template #body>
      <p v-if="locked" data-testid="chat-locked" class="text-muted min-h-10 py-1 text-sm">{{ locked }}</p>
      <slot v-else-if="$slots.input" name="input" />
      <UTextarea
        v-else
        ref="textarea"
        v-model="text"
        variant="none"
        :rows="1"
        autoresize
        :maxrows="8"
        data-testid="chat-input"
        :placeholder="placeholder"
        class="w-full"
        :ui="{ base: 'max-h-48 min-h-10 px-0 py-1' }"
        @keydown="emit('keydown', $event)"
        @paste="emit('paste', $event)"
      />
    </template>
    <template #footer>
      <div class="flex min-w-0 items-center gap-2"><slot name="footer-start" /></div>
      <div class="flex shrink-0 items-center gap-1"><slot name="footer-end" /></div>
    </template>
  </UChatPrompt>
</template>

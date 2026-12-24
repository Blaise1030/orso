<script setup lang="ts">
import { defineAsyncComponent, ref, watch } from "vue";
import { agentPrompt, isReference, isRequest, useAgentOutboxStore } from "./outbox";
import type ChatPanelComponent from "./ChatPanel.vue";

/** Its AI SDK, markdown and highlighter would push the app shell past the PWA precache limit. */
const ChatPanel = defineAsyncComponent(() => import("./ChatPanel.vue"));

const props = withDefaults(
  defineProps<{
    projectId: string;
    /** The floating host puts its own bar over the chat. */
    layout?: "sidebar" | "floating";
    /** Just the message box, without the header and transcript. */
    collapsed?: boolean;
  }>(),
  { layout: "sidebar" },
);

const emit = defineEmits<{ expand: [] }>();

const outbox = useAgentOutboxStore();
/** Null until the lazy panel has loaded; the outbox waits for it. */
const chat = ref<InstanceType<typeof ChatPanelComponent> | null>(null);

/** Picks land in the input; requests go through the chat's visible per-chat queue. */
function deliverToChat() {
  const panel = chat.value;
  if (!panel || outbox.messages.length === 0) return;
  for (const message of outbox.drain()) {
    if (message.kind === "reference-update") panel.replaceReference(message.from, message.to);
    else if (isReference(message)) panel.insertReference(agentPrompt(message));
    else if (!isRequest(message)) panel.insert(agentPrompt(message));
    else {
      if (message.kind === "text" && message.newChat) panel.startNew();
      void panel.send(agentPrompt(message));
    }
  }
}

watch([() => outbox.messages.length, chat], deliverToChat, {
  flush: "post",
});
</script>

<template>
  <div
    class="bg-transparent h-full min-h-0"
    data-testid="agent-panel"
  >
    <ChatPanel
      ref="chat"
      :project-id="props.projectId"
      :active="true"
      :layout="props.layout"
      :collapsed="props.collapsed"
      @expand="emit('expand')"
    />
  </div>
</template>

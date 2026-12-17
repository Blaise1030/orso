<script setup lang="ts">
// A badge inside the composer's text: a picked element or an editor selection. Backspace
// deletes it like a character; its close button removes it too.
import { computed } from "vue";
import { NodeViewWrapper, nodeViewProps } from "@tiptap/vue-3";
import { ContextChip } from "@orso/ui";
import { referenceBadge } from "./promptTokens";

const props = defineProps(nodeViewProps);
const badge = computed(() => referenceBadge(String(props.node.attrs.full ?? "")));
</script>

<template>
  <NodeViewWrapper as="span" class="mx-0.5 inline-flex max-w-60 align-middle select-none" contenteditable="false">
    <ContextChip
      :icon="badge.icon"
      :label="badge.label"
      :remove-label="`Remove ${badge.label}`"
      remove-side="end"
      remove-testid="chat-reference-remove"
      data-testid="chat-reference"
      :class="selected && 'ring-primary ring-1'"
      @remove="deleteNode()"
    />
  </NodeViewWrapper>
</template>

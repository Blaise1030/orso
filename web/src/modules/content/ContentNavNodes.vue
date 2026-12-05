<script setup lang="ts">
import { reactive, watch } from "vue";
import UButton from "@nuxt/ui/components/Button.vue";
import type { ContentNavNode } from "@/core/types";
import { humanize } from "./labels";

defineOptions({ name: "ContentNavNodes" });
const props = defineProps<{
  nodes: ContentNavNode[];
  selected: string | null;
  /** The writer is filtering: every group left in the list shows its matches. */
  filtering?: boolean;
}>();
const emit = defineEmits<{ open: [ContentNavNode] }>();

/** Groups the writer has folded away; every group starts open. */
const collapsed = reactive(new Set<string>());
function toggle(name: string) {
  if (collapsed.has(name)) collapsed.delete(name);
  else collapsed.add(name);
}
function holds(node: ContentNavNode, name: string | null): boolean {
  return !!name && (node.children ?? []).some(c => c.name === name || holds(c, name));
}
/** Opening a collection (from the list or its address) unfolds the groups around it. */
watch(() => [props.selected, props.nodes] as const, ([selected]) => {
  for (const node of props.nodes) if (holds(node, selected)) collapsed.delete(node.name);
}, { immediate: true });
/** Folded by the writer's own click; a filter shows every group's matches. */
function open(node: ContentNavNode) {
  return !collapsed.has(node.name) || !!props.filtering;
}
</script>

<template>
  <!-- In the order the settings file gives; a group is a heading over its own entries. -->
  <ul class="flex flex-col gap-1">
    <li v-for="node in nodes" :key="node.name">
      <template v-if="node.type === 'group'">
        <UButton
          type="button"
          color="neutral"
          variant="link"
          size="xs"
          block
          :trailing-icon="open(node) ? 'i-hugeicons-arrow-down-01' : 'i-hugeicons-arrow-right-01'"
          :label="node.label || humanize(node.name)"
          class="text-muted justify-between px-2.5 pt-2 font-medium"
          :aria-expanded="open(node) ? 'true' : 'false'"
          data-testid="content-nav-group"
          :data-group-name="node.name"
          @click="toggle(node.name)"
        />
        <ContentNavNodes
          v-if="open(node)"
          class="mt-1"
          :nodes="node.children ?? []"
          :selected="selected"
          :filtering="filtering"
          @open="emit('open', $event)"
        />
      </template>
      <UButton
        v-else
        type="button"
        color="neutral"
        variant="ghost"
        active-color="primary"
        active-variant="soft"
        size="sm"
        block
        :icon="node.type === 'file' ? 'i-hugeicons-file-01' : 'i-hugeicons-folder-01'"
        :label="node.label || humanize(node.name)"
        class="justify-start"
        :active="selected === node.name"
        :aria-current="selected === node.name ? 'page' : undefined"
        data-testid="content-collection"
        :data-collection-name="node.name"
        @click="emit('open', node)"
      />
    </li>
  </ul>
</template>

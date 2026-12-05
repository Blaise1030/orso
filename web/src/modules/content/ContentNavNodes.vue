<script setup lang="ts">
import { reactive } from "vue";
import UButton from "@nuxt/ui/components/Button.vue";
import type { ContentNavNode } from "@/core/types";
import { humanize } from "./labels";

defineOptions({ name: "ContentNavNodes" });
defineProps<{
  nodes: ContentNavNode[];
  selected: string | null;
}>();
const emit = defineEmits<{ open: [ContentNavNode] }>();

/** Groups the writer has folded away; every group starts open. */
const collapsed = reactive(new Set<string>());
function toggle(name: string) {
  if (collapsed.has(name)) collapsed.delete(name);
  else collapsed.add(name);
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
          :trailing-icon="collapsed.has(node.name) ? 'i-hugeicons-arrow-right-01' : 'i-hugeicons-arrow-down-01'"
          :label="node.label || humanize(node.name)"
          class="text-muted justify-between px-2.5 pt-2 font-medium"
          :aria-expanded="collapsed.has(node.name) ? 'false' : 'true'"
          data-testid="content-nav-group"
          :data-group-name="node.name"
          @click="toggle(node.name)"
        />
        <ContentNavNodes
          v-if="!collapsed.has(node.name)"
          class="mt-1"
          :nodes="node.children ?? []"
          :selected="selected"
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

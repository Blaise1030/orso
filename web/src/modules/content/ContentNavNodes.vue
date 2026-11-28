<script setup lang="ts">
import UButton from "@nuxt/ui/components/Button.vue";
import type { ContentNavNode } from "@/core/types";
import { humanize } from "./labels";

defineOptions({ name: "ContentNavNodes" });

defineProps<{
  nodes: ContentNavNode[];
  selected: string | null;
}>();
const emit = defineEmits<{ open: [ContentNavNode] }>();
</script>

<template>
  <ul class="flex flex-col gap-1">
    <li v-for="node in nodes" :key="node.name">
      <template v-if="node.type === 'group'">
        <p class="text-dimmed px-2 py-1 text-xs font-medium" data-testid="content-nav-group">
          {{ node.label || humanize(node.name) }}
        </p>
        <ContentNavNodes
          class="ml-1 border-l border-default pl-1"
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

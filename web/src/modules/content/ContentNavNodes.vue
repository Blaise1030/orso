<script setup lang="ts">
import { reactive, watch } from "vue";
import UButton from "@nuxt/ui/components/Button.vue";
import UCollapsible from "@nuxt/ui/components/Collapsible.vue";
import type { ContentNavNode } from "@/core/types";
import { humanize } from "./labels";
import { iconNames, loadHugeicons, navIcon, wantsIcons } from "./hugeicons";

defineOptions({ name: "ContentNavNodes" });
const props = defineProps<{
  nodes: ContentNavNode[];
  selected: string | null;
  /** The writer is filtering: every group left in the list shows its matches. */
  filtering?: boolean;
  /** The writer folded the selected collection's entries away. */
  folded?: boolean;
}>();
const emit = defineEmits<{ open: [ContentNavNode] }>();
/** `entries`: the selected collection's entries, shown under it. */
defineSlots<{ entries(): unknown }>();

// The Hugeicons set loads only once an entry names an icon; until then entries show the default.
watch(() => props.nodes, nodes => { if (wantsIcons(nodes)) void loadHugeicons(); }, { immediate: true });
const iconOf = (node: ContentNavNode) => navIcon(node, iconNames.value);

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
/** The chevron at the row's end turns over while its section is open. */
const CHEVRON = { trailingIcon: "ms-auto size-3.5 text-dimmed transition-transform group-data-[state=open]:rotate-180" };
/** One collection is open at a time: the selected one, until the writer folds it. */
function showsEntries(node: ContentNavNode) {
  return props.selected === node.name && (!props.folded || !!props.filtering);
}
</script>

<template>
  <!-- In the order the settings file gives; groups and collections fold like an accordion. -->
  <ul class="flex flex-col gap-1">
    <li v-for="node in nodes" :key="node.name">
      <UCollapsible v-if="node.type === 'group'" :open="open(node)" @update:open="toggle(node.name)">
        <UButton
          type="button"
          color="neutral"
          variant="link"
          size="xs"
          block
          :icon="iconOf(node)"
          trailing-icon="i-hugeicons-arrow-down-01"
          :label="node.label || humanize(node.name)"
          class="group text-muted px-2.5 pt-2 font-medium"
          :ui="CHEVRON"
          data-testid="content-nav-group"
          :data-group-name="node.name"
          :data-icon="iconOf(node)"
        />
        <template #content>
          <ContentNavNodes
            class="mt-1"
            :nodes="node.children ?? []"
            :selected="selected"
            :filtering="filtering"
            :folded="folded"
            @open="emit('open', $event)"
          >
            <template #entries><slot name="entries" /></template>
          </ContentNavNodes>
        </template>
      </UCollapsible>
      <UButton
        v-else-if="node.type === 'file'"
        type="button"
        color="neutral"
        variant="ghost"
        active-color="info"
        active-variant="soft"
        size="sm"
        block
        :icon="iconOf(node)"
        :label="node.label || humanize(node.name)"
        class="justify-start"
        :active="selected === node.name"
        :aria-current="selected === node.name ? 'page' : undefined"
        data-testid="content-collection"
        :data-collection-name="node.name"
        :data-icon="iconOf(node)"
        @click="emit('open', node)"
      />
      <UCollapsible v-else :open="showsEntries(node)" @update:open="emit('open', node)">
        <UButton
          type="button"
          color="neutral"
          variant="ghost"
          size="sm"
          block
          :icon="iconOf(node)"
          trailing-icon="i-hugeicons-arrow-down-01"
          :label="node.label || humanize(node.name)"
          class="group"
          :ui="CHEVRON"
          data-testid="content-collection"
          :data-collection-name="node.name"
          :data-icon="iconOf(node)"
        />
        <template #content>
          <!-- The slot is the selected collection's list; one folding away must not draw it twice. -->
          <slot v-if="selected === node.name" name="entries" />
        </template>
      </UCollapsible>
    </li>
  </ul>
</template>

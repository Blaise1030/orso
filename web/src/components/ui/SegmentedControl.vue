<script setup lang="ts" generic="T extends string | number">
import { RouterLink, type RouteLocationRaw } from "vue-router";
import { SegmentedControl, type Segment as SharedSegment } from "@orso/ui";

/**
 * The app's segmented control: the shared `@orso/ui` one with vue-router's `RouterLink` supplied,
 * so a segment with `to` is a route link. Everything else (look, props) is the shared component's.
 */
export type Segment<V> = SharedSegment<V, RouteLocationRaw>;

const props = defineProps<{ items: Segment<T>[]; modelValue: T; label: string; disabled?: boolean; size?: "xs" | "sm" }>();
const emit = defineEmits<{ "update:modelValue": [value: T] }>();
</script>

<template>
  <SegmentedControl v-bind="props" :link="RouterLink" @update:model-value="emit('update:modelValue', $event as T)" />
</template>

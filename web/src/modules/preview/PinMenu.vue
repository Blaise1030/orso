<script setup lang="ts">
import UButton from "@nuxt/ui/components/Button.vue";
import { useElementSize } from "@vueuse/core";
import { computed, onMounted, ref } from "vue";
import { placeComposer } from "./composerPlacement";

/**
 * The small menu beside a canvas pin that was clicked. It holds Delete pin and, when the pin's
 * chat has dropped out of history, says so and keeps the original note (there is no chat to show
 * and an empty one would be wrong). Drawn inside the pin's frame like the comment composer, at
 * the readable size the canvas gives (`scale`), and kept inside the frame.
 */
const props = defineProps<{
  /** Where the pin's marker is, in frame px. */
  point: { x: number; y: number };
  note: string;
  orphaned: boolean;
  error: string | null;
  deleting: boolean;
  /** The frame's box, in frame px. */
  frame: { width: number; height: number };
  /** 1 / the board's zoom. */
  scale: number;
}>();
const emit = defineEmits<{ delete: []; close: [] }>();

/** Beside the marker, not on top of it. */
const GAP = 18;
const root = ref<HTMLElement | null>(null);
const measured = useElementSize(root, { width: 224, height: 80 }, { box: "border-box" });
const placed = computed(() =>
  placeComposer({
    point: { x: props.point.x + GAP, y: props.point.y - 13 },
    frame: props.frame,
    size: { width: measured.width.value || 224, height: measured.height.value || 80 },
    scale: props.scale,
  }),
);

onMounted(() => root.value?.focus());
</script>

<template>
  <div
    ref="root"
    data-pin-menu
    role="menu"
    tabindex="-1"
    class="bg-default border-default absolute z-30 flex w-56 origin-top-left flex-col gap-2 rounded-lg border p-2 text-sm shadow-lg outline-none"
    :style="{ left: `${placed.left}px`, top: `${placed.top}px`, transform: `scale(${placed.scale})` }"
    data-testid="pin-menu"
    @pointerdown.stop
    @wheel.stop
    @keydown.esc.prevent="emit('close')"
  >
    <template v-if="orphaned">
      <p class="text-highlighted text-xs font-medium" data-testid="pin-orphan">This chat is no longer available</p>
      <p class="text-muted max-h-24 overflow-auto text-xs break-words whitespace-pre-wrap" data-testid="pin-note">{{ note }}</p>
    </template>
    <p v-if="error" class="text-error text-xs break-words" role="alert" data-testid="pin-error">{{ error }}</p>
    <UButton
      color="error"
      variant="ghost"
      size="sm"
      icon="i-hugeicons-delete-02"
      label="Delete pin"
      class="justify-start"
      role="menuitem"
      :loading="deleting"
      :disabled="deleting"
      data-testid="pin-delete"
      @click="emit('delete')"
    />
  </div>
</template>

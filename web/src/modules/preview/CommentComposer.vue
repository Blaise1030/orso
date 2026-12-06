<script setup lang="ts">
import UButton from "@nuxt/ui/components/Button.vue";
import UTextarea from "@nuxt/ui/components/Textarea.vue";
import { useElementSize } from "@vueuse/core";
import { computed, ref } from "vue";
import type { Composer } from "./comments";
import { placeComposer } from "./composerPlacement";

/**
 * Where the designer types what to change, opened at the spot they clicked on a frame. It is
 * drawn inside the frame's box, so it scales with the board; the canvas passes the inverse
 * scale (`scale`) so it stays a readable size at any zoom. It opens at the click, but flips to
 * the left of it (and above it) near the frame's right (bottom) edge, so it stays inside the
 * frame instead of being cut off or covering the next one.
 */
const props = defineProps<{
  composer: Composer;
  submitting: boolean;
  error: string | null;
  /** The frame's box, in frame pixels. */
  frame: { width: number; height: number };
  /** 1 / the board's zoom. */
  scale: number;
}>();
const emit = defineEmits<{ "update:text": [text: string]; submit: []; dismiss: []; discard: [] }>();

/** The form's layout size at scale 1 (a CSS transform doesn't change it); a guess until measured. */
const form = ref<HTMLElement | null>(null);
const measured = useElementSize(form, { width: 288, height: 170 }, { box: "border-box" });
const placed = computed(() =>
  placeComposer({
    point: { x: props.composer.point.cx, y: props.composer.point.cy },
    frame: props.frame,
    size: { width: measured.width.value || 288, height: measured.height.value || 170 },
    scale: props.scale,
  }),
);

function onKeydown(e: KeyboardEvent) {
  if (e.key === "Escape") {
    e.preventDefault();
    emit("dismiss");
  } else if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) {
    e.preventDefault();
    emit("submit");
  }
}
</script>

<template>
  <form
    ref="form"
    data-comment-composer
    class="bg-default border-default absolute z-30 flex w-72 origin-top-left flex-col gap-2 rounded-lg border p-3 text-sm shadow-lg"
    :style="{
      left: `${placed.left}px`,
      top: `${placed.top}px`,
      transform: `scale(${placed.scale})`,
    }"
    data-testid="comment-composer"
    @pointerdown.stop
    @wheel.stop
    @submit.prevent="emit('submit')"
  >
    <div class="text-muted flex items-center gap-1.5 text-xs" data-testid="comment-element">
      <span class="shrink-0">On</span>
      <code class="text-highlighted truncate font-mono">{{ composer.element.label }}</code>
    </div>
    <UTextarea
      :model-value="composer.text"
      class="w-full"
      :rows="3"
      autoresize
      :maxrows="8"
      autofocus
      placeholder="What should change here?"
      aria-label="Comment"
      :disabled="submitting"
      :readonly="composer.sentNote !== undefined"
      data-testid="comment-text"
      @update:model-value="emit('update:text', $event as string)"
      @keydown="onKeydown"
    />
    <p v-if="error" class="text-error text-xs break-words" role="alert" data-testid="comment-error">{{ error }}</p>
    <div class="flex justify-end gap-2">
      <UButton
        type="button"
        color="neutral"
        variant="ghost"
        size="sm"
        label="Cancel"
        :disabled="submitting"
        data-testid="comment-cancel"
        @click="emit('discard')"
      />
      <UButton
        type="submit"
        size="sm"
        label="Comment"
        :loading="submitting"
        :disabled="!composer.text.trim()"
        data-testid="comment-submit"
      />
    </div>
  </form>
</template>

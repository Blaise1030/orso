<script setup lang="ts">
import UIcon from "@nuxt/ui/components/Icon.vue";
import ProviderIcon from "./ProviderIcon.vue";

defineProps<{
  provider: string;
  label: string;
  value: string;
  selected: boolean;
  favorited: boolean;
  nested: boolean;
  /** Favorites tab rows: strikethrough star on hover (unpin). */
  favoritesTab?: boolean;
}>();

const emit = defineEmits<{ pick: []; toggleFavorite: [] }>();

const starVisible = (favorited: boolean, favoritesTab: boolean | undefined) =>
  favoritesTab || !favorited
    ? "opacity-0 group-hover:opacity-100 focus-visible:opacity-100"
    : "text-default opacity-100";
</script>

<template>
  <div
    class="group flex min-w-0 items-center gap-0.5 rounded-md"
    :class="selected ? 'bg-elevated' : 'hover:bg-elevated'"
  >
    <button
      type="button"
      role="option"
      :aria-selected="selected"
      class="text-default flex min-w-0 flex-1 items-center gap-2 rounded-md px-2 py-1.5 text-left text-sm"
      :data-testid="nested ? 'chat-model-sub-item' : 'chat-model-item'"
      :data-provider="provider"
      :data-value="value"
      @click="emit('pick')"
    >
      <ProviderIcon :provider="provider" class="size-3.5 shrink-0 text-current" />
      <span class="min-w-0 flex-1 truncate" data-testid="chat-model-label">{{ label }}</span>
      <UIcon v-if="selected" name="i-hugeicons-tick-02" class="size-4 shrink-0" aria-hidden="true" />
    </button>
    <button
      type="button"
      class="text-muted hover:text-default mr-1 shrink-0 rounded p-1 transition-opacity"
      :class="[favorited && !favoritesTab ? 'text-default' : '', starVisible(favorited, favoritesTab)]"
      :aria-label="favorited ? 'Remove from favorites' : 'Add to favorites'"
      :aria-pressed="favorited"
      data-testid="chat-model-favorite"
      :data-value="value"
      :data-favorited="favorited ? 'true' : 'false'"
      @click.stop="emit('toggleFavorite')"
    >
      <UIcon
        :name="favoritesTab ? 'i-hugeicons-star-off' : 'i-hugeicons-star'"
        class="size-4"
        :class="favorited ? 'fill-current' : ''"
        aria-hidden="true"
      />
    </button>
  </div>
</template>
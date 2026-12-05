<script setup lang="ts">
import { computed } from "vue";
import UBadge from "@nuxt/ui/components/Badge.vue";
import UButton from "@nuxt/ui/components/Button.vue";
import type { PluginCatalogEntry } from "@/core/types";

const props = defineProps<{
  entry: PluginCatalogEntry;
  state: "available" | "installed" | "folder-only";
}>();
defineEmits<{ connect: []; disconnect: [] }>();

// Partner status comes from catalog data only: no referral link means featured only.
const partner = computed(() => (props.entry.partner?.referral_url ? props.entry.partner : null));
const label = computed(() =>
  props.state === "installed" ? "Disconnect" : props.state === "folder-only" ? "Connect to enable tools" : "Connect",
);
</script>

<template>
  <article class="border-default bg-default flex flex-col gap-3 rounded-lg border p-4" :data-testid="`plugin-card-${entry.id}`">
    <div class="flex items-center gap-3">
      <img :src="entry.logo" alt="" class="size-8 shrink-0 rounded" />
      <h3 class="text-highlighted min-w-0 flex-1 truncate font-medium">{{ entry.name }}</h3>
      <UBadge color="neutral" variant="subtle" size="sm">{{ entry.category }}</UBadge>
      <UBadge v-if="partner" color="primary" variant="subtle" size="sm">Partner</UBadge>
    </div>
    <p class="text-muted text-sm">{{ entry.summary }}</p>
    <p v-if="partner" class="text-dimmed text-xs">{{ partner.disclosure }}</p>
    <div class="mt-auto">
      <UButton
        size="sm"
        :color="state === 'installed' ? 'neutral' : 'primary'"
        :variant="state === 'installed' ? 'outline' : 'solid'"
        @click="state === 'installed' ? $emit('disconnect') : $emit('connect')"
      >
        {{ label }}
      </UButton>
    </div>
  </article>
</template>

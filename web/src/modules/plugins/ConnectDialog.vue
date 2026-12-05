<script setup lang="ts">
import { computed, ref, watch } from "vue";
import UAlert from "@nuxt/ui/components/Alert.vue";
import UButton from "@nuxt/ui/components/Button.vue";
import UModal from "@nuxt/ui/components/Modal.vue";
import { errorMessage } from "@orso/utils";
import type { PluginCatalogEntry } from "@/core/types";

const open = defineModel<boolean>("open", { default: false });
const props = withDefaults(
  defineProps<{
    entry: PluginCatalogEntry;
    busy?: boolean;
    /** The failure from the last install attempt, if any. */
    error?: Error | null;
    openUrl?: (url: string) => void;
  }>(),
  {
    busy: false,
    error: null,
    openUrl: (url: string) => {
      window.open(url, "_blank", "noopener,noreferrer");
    },
  },
);
defineEmits<{ confirm: [] }>();

const REASONS: Record<string, string> = {
  skill_hash_mismatch: "The plugin download didn't match the catalog.",
  unsafe_skill: "The plugin package contains files orso won't install.",
};

const errorText = computed(() => {
  if (!props.error) return null;
  const reason = (props.error as { reason?: unknown }).reason;
  return (typeof reason === "string" && REASONS[reason]) || errorMessage(props.error);
});

// Disclosure is drawn from catalog data only, and only for entries with a referral link.
const partner = computed(() => (props.entry.partner?.referral_url ? props.entry.partner : null));

// "I already have an account" only dismisses the signup prompt; Connect is the one install action.
const hasAccount = ref(false);
watch([() => props.entry.id, open], () => {
  hasAccount.value = false;
});
</script>

<template>
  <UModal v-model:open="open" :title="`Connect ${entry.name}`" description="Review what this plugin adds to your project.">
    <template #body>
      <div class="grid gap-3 text-sm" data-testid="connect-dialog">
        <p>{{ entry.summary }}</p>
        <p class="text-muted">Adds files to `.agents/skills/{{ entry.id }}/`</p>
        <p v-if="entry.mcp" class="text-muted">Agent tools for this plugin arrive in a later update.</p>
        <p v-if="partner" class="text-dimmed text-xs">{{ partner.disclosure }}</p>
        <UAlert v-if="errorText" color="error" variant="subtle" :description="errorText" data-testid="connect-error" />
      </div>
    </template>
    <template #footer>
      <div class="flex flex-wrap justify-end gap-2">
        <template v-if="partner && !hasAccount">
          <UButton color="neutral" variant="outline" @click="props.openUrl(partner.referral_url!)">
            Sign up with {{ entry.name }}
          </UButton>
          <UButton color="neutral" variant="ghost" @click="hasAccount = true">I already have an account</UButton>
        </template>
        <UButton :loading="busy" data-testid="connect-confirm" @click="$emit('confirm')">Connect</UButton>
      </div>
    </template>
  </UModal>
</template>

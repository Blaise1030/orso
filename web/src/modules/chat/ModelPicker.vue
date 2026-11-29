<script setup lang="ts">
import { computed, ref, watch } from "vue";
import UButton from "@nuxt/ui/components/Button.vue";
import UIcon from "@nuxt/ui/components/Icon.vue";
import UInput from "@nuxt/ui/components/Input.vue";
import UPopover from "@nuxt/ui/components/Popover.vue";
import ProviderIcon from "./ProviderIcon.vue";
import { groupModels } from "./modelGroups";

const props = defineProps<{
  providers: string[];
  models: Record<string, { id: string; name: string }[]>;
  providerLocked: boolean;
}>();

const emit = defineEmits<{ setup: [] }>();

const provider = defineModel<string | null>("provider", { required: true });
/** `null` keeps the assistant's own default. */
const model = defineModel<string | null>("model", { required: true });
const open = defineModel<boolean>("open", { default: false });

const DEFAULT_MODEL = "default";
const labels: Record<string, string> = { cursor: "Cursor", claude: "Claude", codex: "Codex", opencode: "OpenCode" };
const labelOf = (p: string) => labels[p] ?? p;

const query = ref("");
const tab = ref<string | null>(null);

const shownProviders = computed(() =>
  props.providerLocked && provider.value ? [provider.value] : props.providers,
);
const choices = (p: string) => [{ id: DEFAULT_MODEL, name: "Default" }, ...(props.models[p] ?? [])];
const selectedValue = computed(() => (provider.value ? `${provider.value}:${model.value ?? DEFAULT_MODEL}` : ""));

type ListRow =
  | { kind: "heading"; provider: string; label: string }
  | {
      kind: "model";
      provider: string;
      id: string;
      label: string;
      value: string;
      selected: boolean;
      nested: boolean;
    };

const rows = computed((): ListRow[] => {
  const p = tab.value;
  if (!p) return [];
  const q = query.value.trim().toLowerCase();
  const out: ListRow[] = [];
  for (const g of groupModels(choices(p))) {
    if (g.heading === null) {
      for (const m of g.items) {
        const hay = `${m.id} ${m.label}`.toLowerCase();
        if (q && !hay.includes(q)) continue;
        out.push({
          kind: "model",
          provider: p,
          id: m.id,
          label: m.label,
          value: `${p}:${m.id}`,
          selected: selectedValue.value === `${p}:${m.id}`,
          nested: false,
        });
      }
    } else {
      const heading = g.heading;
      const items = g.items.filter((m) => {
        const hay = `${m.id} ${heading} ${m.label}`.toLowerCase();
        return !q || hay.includes(q);
      });
      if (!items.length) continue;
      if (!q) out.push({ kind: "heading", provider: p, label: heading });
      for (const m of items) {
        out.push({
          kind: "model",
          provider: p,
          id: m.id,
          label: m.label,
          value: `${p}:${m.id}`,
          selected: selectedValue.value === `${p}:${m.id}`,
          nested: true,
        });
      }
    }
  }
  return out;
});

const pickerLabel = computed(() => {
  if (!provider.value) return "Assistant";
  return props.models[provider.value]?.find((m) => m.id === model.value)?.name ?? labelOf(provider.value);
});

const searchPlaceholder = computed(() => {
  const p = tab.value;
  return p ? `Search ${labelOf(p)} models…` : "Search models…";
});

watch(open, (isOpen) => {
  if (!isOpen) {
    query.value = "";
    return;
  }
  tab.value = provider.value ?? shownProviders.value[0] ?? null;
});

watch(
  () => provider.value,
  (p) => {
    if (open.value && p) tab.value = p;
  },
);

function selectTab(p: string) {
  tab.value = p;
  query.value = "";
}

function pickModel(p: string, id: string) {
  provider.value = p;
  model.value = id === DEFAULT_MODEL ? null : id;
  open.value = false;
}

function setupAnother() {
  open.value = false;
  emit("setup");
}
</script>

<template>
  <UPopover v-model:open="open" :content="{ align: 'start' }" :ui="{ content: 'w-72 p-0' }">
    <UButton
      color="neutral"
      variant="outline"
      size="xs"
      trailing-icon="i-hugeicons-arrow-down-01"
      data-testid="chat-agent"
      :data-provider="provider ?? undefined"
      aria-label="Assistant and model"
      class="h-7 max-w-56 min-w-0 whitespace-nowrap"
      :ui="{ trailingIcon: 'text-dimmed' }"
    >
      <ProviderIcon v-if="provider" :provider="provider" class="size-3.5 text-current" />
      <span class="min-w-0 truncate">{{ pickerLabel }}</span>
    </UButton>

    <template #content>
      <div
        v-if="shownProviders.length"
        class="border-default flex items-stretch justify-around gap-1 border-b px-1 pt-1"
        role="tablist"
        aria-label="Assistant"
        data-testid="chat-model-tabs"
      >
        <UButton
          v-for="p in shownProviders"
          :key="p"
          color="neutral"
          variant="ghost"
          size="sm"
          role="tab"
          :aria-selected="tab === p"
          :aria-label="labelOf(p)"
          class="relative min-w-0 flex-1 rounded-b-none px-2 py-2"
          :class="tab === p ? 'text-default' : 'text-muted'"
          data-testid="chat-agent-sub"
          :data-provider="p"
          @click="selectTab(p)"
        >
          <ProviderIcon :provider="p" class="mx-auto size-4 text-current" />
          <span
            v-if="tab === p"
            class="bg-primary absolute right-1 bottom-0 left-1 h-0.5 rounded-full"
            aria-hidden="true"
          />
        </UButton>
      </div>

      <div class="border-default border-b p-2">
        <UInput
          v-model="query"
          icon="i-hugeicons-search-01"
          size="sm"
          :placeholder="searchPlaceholder"
          aria-label="Search models"
          class="w-full"
          data-testid="chat-model-search"
          @keydown.stop
        />
      </div>

      <div
        class="flex max-h-72 flex-col gap-0.5 overflow-y-auto p-1"
        role="listbox"
        aria-label="Models"
        data-testid="chat-model-list"
      >
        <p v-if="!rows.length" class="text-muted px-2 py-3 text-sm">No matching models</p>
        <template v-for="row in rows" :key="row.kind === 'heading' ? `h-${row.label}` : row.value">
          <p
            v-if="row.kind === 'heading'"
            class="text-muted px-2 pt-2 pb-0.5 text-xs font-medium"
            data-testid="chat-model-sub"
            :data-provider="row.provider"
            :data-model-provider="row.label"
          >
            {{ row.label }}
          </p>
          <UButton
            v-else
            color="neutral"
            variant="ghost"
            size="sm"
            role="option"
            :aria-selected="row.selected"
            class="text-default hover:bg-elevated w-full justify-start gap-2 px-2 py-1.5 font-normal"
            :class="row.selected ? 'bg-elevated' : ''"
            :data-testid="row.nested ? 'chat-model-sub-item' : 'chat-model-item'"
            :data-provider="row.provider"
            :data-value="row.value"
            @click="pickModel(row.provider, row.id)"
          >
            <ProviderIcon :provider="row.provider" class="size-3.5 shrink-0 text-current" />
            <span class="min-w-0 flex-1 truncate text-left text-sm" data-testid="chat-model-label">{{ row.label }}</span>
            <UIcon
              v-if="row.selected"
              name="i-hugeicons-tick-02"
              class="size-4 shrink-0"
              aria-hidden="true"
            />
          </UButton>
        </template>
      </div>

      <div class="border-default border-t p-1">
        <UButton
          color="neutral"
          variant="ghost"
          size="sm"
          icon="i-hugeicons-settings-04"
          label="Set up another assistant…"
          class="text-default w-full justify-start font-normal"
          data-testid="chat-agent-setup"
          @click="setupAnother"
        />
      </div>
    </template>
  </UPopover>
</template>
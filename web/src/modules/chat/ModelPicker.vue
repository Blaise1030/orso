<script setup lang="ts">
import { computed, ref, shallowRef, watch } from "vue";
import { useRouter } from "vue-router";
import { refDebounced } from "@vueuse/core";
import UButton from "@nuxt/ui/components/Button.vue";
import UIcon from "@nuxt/ui/components/Icon.vue";
import UInput from "@nuxt/ui/components/Input.vue";
import UPopover from "@nuxt/ui/components/Popover.vue";
import { settingsPath } from "@/router";
import { loadModelFavorites, toggleModelFavorite } from "./modelFavorites";
import ProviderIcon from "./ProviderIcon.vue";
import { groupModels } from "./modelGroups";
import { buildModelCatalog } from "./modelPickerCatalog";
import ModelPickerRow from "./ModelPickerRow.vue";

const FAVORITES_TAB = "__favorites__";

const props = defineProps<{
  providers: string[];
  models: Record<string, { id: string; name: string }[]>;
  providerLocked: boolean;
}>();

const provider = defineModel<string | null>("provider", { required: true });
/** `null` keeps the assistant's own default. */
const model = defineModel<string | null>("model", { required: true });
const open = defineModel<boolean>("open", { default: false });

const router = useRouter();
const DEFAULT_MODEL = "default";
const labels: Record<string, string> = { cursor: "Cursor", claude: "Claude", codex: "Codex", opencode: "OpenCode" };
const labelOf = (p: string) => labels[p] ?? p;

const query = ref("");
const queryDebounced = import.meta.env.MODE === "test" ? query : refDebounced(query, 120);
const tab = ref<string | null>(null);
const favorites = shallowRef(loadModelFavorites());

const shownProviders = computed(() =>
  props.providerLocked && provider.value ? [provider.value] : props.providers,
);
const choices = (p: string) => [{ id: DEFAULT_MODEL, name: "Default" }, ...(props.models[p] ?? [])];
const selectedValue = computed(() => (provider.value ? `${provider.value}:${model.value ?? DEFAULT_MODEL}` : ""));

const groupedByProvider = computed(() => {
  const map = new Map<string, ReturnType<typeof groupModels>>();
  for (const p of props.providers) {
    map.set(p, groupModels(choices(p)));
  }
  return map;
});

const catalogById = computed(() =>
  buildModelCatalog(props.providers, (p) => choices(p)),
);

type ListRow =
  | { kind: "heading"; provider: string; label: string }
  | {
      kind: "model";
      provider: string;
      id: string;
      label: string;
      value: string;
      selected: boolean;
      favorited: boolean;
      nested: boolean;
    };

function modelRow(
  p: string,
  id: string,
  label: string,
  nested: boolean,
  favs: Set<string>,
  selected: string,
): ListRow {
  const value = `${p}:${id}`;
  return {
    kind: "model",
    provider: p,
    id,
    label,
    value,
    selected: selected === value,
    favorited: favs.has(value),
    nested,
  };
}

function providerRows(p: string, q: string, favs: Set<string>, selected: string): ListRow[] {
  const groups = groupedByProvider.value.get(p);
  if (!groups) return [];
  const out: ListRow[] = [];
  for (const g of groups) {
    if (g.heading === null) {
      for (const m of g.items) {
        if (q && !m.label.toLowerCase().includes(q) && !m.id.toLowerCase().includes(q)) continue;
        out.push(modelRow(p, m.id, m.label, false, favs, selected));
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
        out.push(modelRow(p, m.id, m.label, true, favs, selected));
      }
    }
  }
  return out;
}

function favoriteRows(q: string, favs: Set<string>, selected: string): ListRow[] {
  const allowed = new Set(shownProviders.value);
  const out: ListRow[] = [];
  for (const value of favs) {
    const split = value.indexOf(":");
    if (split <= 0) continue;
    const p = value.slice(0, split);
    const id = value.slice(split + 1);
    if (!allowed.has(p)) continue;
    const entry = catalogById.value.get(p)?.get(id);
    if (!entry) continue;
    if (q && !entry.search.toLowerCase().includes(q) && !labelOf(p).toLowerCase().includes(q)) continue;
    out.push(modelRow(p, id, entry.label, entry.nested, favs, selected));
  }
  out.sort((a, b) => (a.kind === "heading" || b.kind === "heading" ? 0 : a.label.localeCompare(b.label, undefined, { sensitivity: "base" })));
  return out;
}

const rows = computed((): ListRow[] => {
  if (!open.value) return [];
  const q = queryDebounced.value.trim().toLowerCase();
  const favs = favorites.value;
  const selected = selectedValue.value;
  if (tab.value === FAVORITES_TAB) return favoriteRows(q, favs, selected);
  if (!tab.value) return [];
  return providerRows(tab.value, q, favs, selected);
});

const pickerLabel = computed(() => {
  if (!provider.value) return "Assistant";
  return props.models[provider.value]?.find((m) => m.id === model.value)?.name ?? labelOf(provider.value);
});

const searchPlaceholder = computed(() => {
  if (tab.value === FAVORITES_TAB) return "Search favorites…";
  const p = tab.value;
  return p ? `Search ${labelOf(p)} models…` : "Search models…";
});

const onFavoritesTab = computed(() => tab.value === FAVORITES_TAB);

watch(open, (isOpen) => {
  if (!isOpen) {
    query.value = "";
    return;
  }
  favorites.value = loadModelFavorites();
  tab.value = provider.value ?? shownProviders.value[0] ?? null;
});

watch(
  () => provider.value,
  (p) => {
    if (open.value && p && tab.value !== FAVORITES_TAB) tab.value = p;
  },
);

function selectTab(next: string) {
  tab.value = next;
  query.value = "";
}

function pickModel(p: string, id: string) {
  provider.value = p;
  model.value = id === DEFAULT_MODEL ? null : id;
  open.value = false;
}

function toggleFavorite(value: string) {
  favorites.value = toggleModelFavorite(favorites.value, value);
}

/** Setup and adding assistants live in Settings → Assistant. */
function openAssistantSettings() {
  open.value = false;
  void router.push(settingsPath("assistant"));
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
      <div v-if="open" data-testid="chat-model-picker-panel">
        <div
          v-if="shownProviders.length"
          class="border-default flex items-stretch justify-around gap-1 border-b px-1 pt-1"
          role="tablist"
          aria-label="Assistant"
          data-testid="chat-model-tabs"
        >
          <UButton
            color="neutral"
            variant="ghost"
            size="sm"
            role="tab"
            :aria-selected="onFavoritesTab"
            aria-label="Favorites"
            class="relative min-w-0 flex-1 rounded-b-none px-2 py-2"
            :class="onFavoritesTab ? 'text-default' : 'text-muted'"
            data-testid="chat-model-tab-favorites"
            @click="selectTab(FAVORITES_TAB)"
          >
            <UIcon
              name="i-hugeicons-star"
              class="mx-auto size-4"
              :class="onFavoritesTab ? 'fill-current' : ''"
              aria-hidden="true"
            />
            <span
              v-if="onFavoritesTab"
              class="bg-primary absolute right-1 bottom-0 left-1 h-0.5 rounded-full"
              aria-hidden="true"
            />
          </UButton>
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
          <p v-if="!rows.length" class="text-muted px-2 py-3 text-sm">
            {{ onFavoritesTab ? "No favorites yet" : "No matching models" }}
          </p>
          <template v-for="row in rows" :key="row.kind === 'heading' ? `h-${row.provider}-${row.label}` : row.value">
            <p
              v-if="row.kind === 'heading'"
              class="text-muted px-2 pt-2 pb-0.5 text-xs font-medium"
              data-testid="chat-model-sub"
              :data-provider="row.provider"
              :data-model-provider="row.label"
            >
              {{ row.label }}
            </p>
            <ModelPickerRow
              v-else
              v-memo="[row.value, row.selected, row.favorited, row.label, onFavoritesTab]"
              :provider="row.provider"
              :label="row.label"
              :value="row.value"
              :selected="row.selected"
              :favorited="row.favorited"
              :nested="row.nested"
              :favorites-tab="onFavoritesTab"
              @pick="pickModel(row.provider, row.id)"
              @toggle-favorite="toggleFavorite(row.value)"
            />
          </template>
        </div>

        <div class="border-default border-t p-1">
          <UButton
            color="neutral"
            variant="ghost"
            size="sm"
            icon="i-hugeicons-settings-04"
            label="Manage assistants…"
            class="text-default w-full justify-start font-normal"
            data-testid="chat-agent-setup"
            @click="openAssistantSettings"
          />
        </div>
      </div>
    </template>
  </UPopover>
</template>
<script setup lang="ts">
import { computed, ref, watch } from "vue";
import UAlert from "@nuxt/ui/components/Alert.vue";
import UButton from "@nuxt/ui/components/Button.vue";
import UEmpty from "@nuxt/ui/components/Empty.vue";
import UModal from "@nuxt/ui/components/Modal.vue";
import { errorMessage } from "@orso/utils";
import type { PluginCatalogEntry } from "@/core/types";
import ConnectDialog from "./ConnectDialog.vue";
import PluginCard from "./PluginCard.vue";
import { useInstallPlugin, usePluginCatalog, useProjectPlugins, useUninstallPlugin } from "./queries";

const props = defineProps<{ projectId: string }>();

const CATEGORY_ORDER = ["email", "hosting", "analytics", "design"] as const;

const catalog = usePluginCatalog();
const project = useProjectPlugins(() => props.projectId);
const install = useInstallPlugin(() => props.projectId);
const uninstall = useUninstallPlugin(() => props.projectId);

const entries = computed(() => catalog.data.value?.entries ?? []);
const installedIds = computed(() => new Set(project.data.value?.installed.map((r) => r.id)));
const folderIds = computed(() => new Set(project.data.value?.skillFolders));

const groups = computed(() =>
  CATEGORY_ORDER.map((category) => ({ category, items: entries.value.filter((e) => e.category === category) })).filter(
    (g) => g.items.length > 0,
  ),
);
const orphans = computed(() => {
  const known = new Set(entries.value.map((e) => e.id));
  return (project.data.value?.installed ?? []).filter((r) => !known.has(r.id));
});

function stateOf(e: PluginCatalogEntry) {
  if (installedIds.value.has(e.id)) return "installed" as const;
  return folderIds.value.has(e.id) ? ("folder-only" as const) : ("available" as const);
}

const connecting = ref<PluginCatalogEntry | null>(null);
const connectOpen = ref(false);
const connected = ref(false);

watch(
  () => props.projectId,
  () => {
    connected.value = false;
  },
);

function startConnect(e: PluginCatalogEntry) {
  install.reset();
  connected.value = false;
  connecting.value = e;
  connectOpen.value = true;
}

async function confirmConnect() {
  const e = connecting.value;
  if (!e) return;
  connected.value = false;
  try {
    await install.mutateAsync(e.id);
  } catch {
    return; // Shown inline in the dialog.
  }
  connectOpen.value = false;
  connected.value = true;
}

const disconnecting = ref<string | null>(null);
const disconnectOpen = ref(false);
const disconnectError = ref<string | null>(null);

function startDisconnect(id: string) {
  disconnectError.value = null;
  disconnecting.value = id;
  disconnectOpen.value = true;
}

async function confirmDisconnect(removeSkill: boolean) {
  const id = disconnecting.value;
  if (!id) return;
  try {
    await uninstall.mutateAsync({ pluginId: id, removeSkill });
  } catch (e) {
    disconnectError.value = errorMessage(e);
    return;
  }
  disconnectOpen.value = false;
  connected.value = false;
}
</script>

<template>
  <section class="flex h-full flex-col gap-6 overflow-y-auto p-6" data-testid="plugins-panel">
    <p v-if="catalog.data.value?.stale" class="text-muted text-sm" data-testid="plugins-stale">
      Catalog may be out of date
    </p>
    <UAlert v-if="catalog.error.value" color="error" variant="subtle" :description="errorMessage(catalog.error.value)" />
    <UAlert v-if="project.error.value" color="error" variant="subtle" :description="errorMessage(project.error.value)" />
    <UAlert
      v-if="connected"
      color="success"
      variant="subtle"
      title="Connected — applies to new chats"
      data-testid="plugins-connected"
    />

    <UEmpty
      v-if="catalog.data.value && entries.length === 0"
      variant="naked"
      icon="i-hugeicons-puzzle"
      title="No plugins yet"
      description="Plugins teach your assistant new skills, like adding a contact form or connecting analytics. New ones show up here as soon as they're available."
      :actions="[{ label: 'Check again', icon: 'i-hugeicons-refresh', color: 'neutral', variant: 'outline', loading: catalog.isFetching.value, onClick: () => void catalog.refetch() }]"
      class="m-auto max-w-md"
      data-testid="plugins-empty"
    />

    <div v-for="g in groups" :key="g.category" class="grid gap-3" :data-testid="`plugin-group-${g.category}`">
      <h2 class="text-muted text-xs font-medium tracking-wide uppercase">{{ g.category }}</h2>
      <div class="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
        <PluginCard
          v-for="e in g.items"
          :key="e.id"
          :entry="e"
          :state="stateOf(e)"
          @connect="startConnect(e)"
          @disconnect="startDisconnect(e.id)"
        />
      </div>
    </div>

    <div v-if="orphans.length" class="grid gap-2">
      <div
        v-for="r in orphans"
        :key="r.id"
        class="border-default flex items-center gap-3 rounded-lg border p-3 text-sm"
        :data-testid="`plugin-orphan-${r.id}`"
      >
        <span class="text-highlighted flex-1 font-medium">{{ r.id }}</span>
        <span class="text-muted">No longer offered</span>
        <UButton size="sm" color="neutral" variant="outline" @click="startDisconnect(r.id)">Disconnect</UButton>
      </div>
    </div>

    <ConnectDialog
      v-if="connecting"
      v-model:open="connectOpen"
      :entry="connecting"
      :busy="install.isPending.value"
      :error="install.error.value"
      @confirm="confirmConnect"
    />

    <UModal
      v-model:open="disconnectOpen"
      title="Disconnect"
      :description="`Also remove \`.agents/skills/${disconnecting}/\`? It's committed, so teammates may use it.`"
    >
      <template #footer>
        <div class="flex flex-col gap-2">
          <UAlert v-if="disconnectError" color="error" variant="subtle" :description="disconnectError" />
          <div class="flex justify-end gap-2">
            <UButton color="neutral" variant="outline" :loading="uninstall.isPending.value" @click="confirmDisconnect(false)">
              Keep files
            </UButton>
            <UButton color="error" :loading="uninstall.isPending.value" @click="confirmDisconnect(true)">Remove files</UButton>
          </div>
        </div>
      </template>
    </UModal>
  </section>
</template>

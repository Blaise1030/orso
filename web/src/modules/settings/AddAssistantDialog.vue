<script setup lang="ts">
import { computed, ref, watch } from "vue";
import UModal from "@nuxt/ui/components/Modal.vue";
import UButton from "@nuxt/ui/components/Button.vue";
import { useDaemon } from "@/core/daemon";
import type { AcpRegistryAgent } from "@/core/types";
import { useAssistantStore } from "@/modules/assistant/store";

const open = defineModel<boolean>("open", { default: false });
const store = useAssistantStore();
const daemon = useDaemon();

const tab = ref<"local" | "registry">("local");
const localId = ref("");
const localName = ref("");
const localArgs = ref("");
const busy = ref(false);
const error = ref<string | null>(null);

const agents = ref<AcpRegistryAgent[]>([]);
const query = ref("");
const selected = ref<AcpRegistryAgent | null>(null);
const accepted = ref(false);
const loadingRegistry = ref(false);

const filtered = computed(() => {
  const q = query.value.trim().toLowerCase();
  if (!q) return agents.value;
  return agents.value.filter(
    (a) =>
      a.name.toLowerCase().includes(q) ||
      a.id.toLowerCase().includes(q) ||
      a.description.toLowerCase().includes(q),
  );
});

const localAcp = computed(() =>
  localArgs.value
    .split("\n")
    .map((s) => s.trim())
    .filter(Boolean),
);

const canAddLocal = computed(
  () => localId.value.trim().length > 0 && localAcp.value.length > 0 && !busy.value,
);

const needsLicense = computed(() => Boolean(selected.value?.licenseUrl));
const canAddRegistry = computed(
  () =>
    Boolean(selected.value) &&
    !busy.value &&
    (!needsLicense.value || accepted.value),
);

watch(open, async (isOpen) => {
  if (!isOpen) return;
  error.value = null;
  accepted.value = false;
  selected.value = null;
  if (tab.value === "registry" && agents.value.length === 0) await loadRegistry();
});

watch(tab, async (next) => {
  error.value = null;
  if (next === "registry" && agents.value.length === 0) await loadRegistry();
});

async function loadRegistry() {
  loadingRegistry.value = true;
  error.value = null;
  try {
    agents.value = await daemon.api.acpRegistry();
  } catch (e) {
    error.value = e instanceof Error ? e.message : "Could not load the registry.";
  } finally {
    loadingRegistry.value = false;
  }
}

async function submitLocal() {
  if (!canAddLocal.value) return;
  busy.value = true;
  error.value = null;
  try {
    await store.addLocalAgent({
      id: localId.value.trim(),
      displayName: localName.value.trim() || localId.value.trim(),
      acp: localAcp.value,
    });
    open.value = false;
  } catch (e) {
    error.value = e instanceof Error ? e.message : "Could not add the assistant.";
  } finally {
    busy.value = false;
  }
}

async function submitRegistry() {
  if (!selected.value || !canAddRegistry.value) return;
  busy.value = true;
  error.value = null;
  try {
    await store.addRegistryAgent(selected.value.id, needsLicense.value ? accepted.value : true);
    open.value = false;
  } catch (e) {
    error.value = e instanceof Error ? e.message : "Could not add the assistant.";
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <UModal
    v-model:open="open"
    title="Add assistant"
    description="Add a local ACP command or an agent from the ACP Registry."
    data-testid="add-assistant-dialog"
  >
    <template #body>
      <div class="flex flex-col gap-4">
        <div class="flex gap-2">
          <UButton
            size="sm"
            :variant="tab === 'local' ? 'solid' : 'outline'"
            color="neutral"
            label="Local command"
            data-testid="add-assistant-tab-local"
            @click="tab = 'local'"
          />
          <UButton
            size="sm"
            :variant="tab === 'registry' ? 'solid' : 'outline'"
            color="neutral"
            label="ACP Registry"
            data-testid="add-assistant-tab-registry"
            @click="tab = 'registry'"
          />
        </div>

        <p class="text-muted text-xs">
          Registry assistants are third-party software. Review each agent’s license before adding it.
        </p>

        <div v-if="tab === 'local'" class="flex flex-col gap-3" data-testid="add-assistant-local">
          <input
            v-model="localId"
            class="border-default bg-default w-full rounded-md border px-3 py-2 text-sm"
            placeholder="id (e.g. dsh)"
            data-testid="add-assistant-local-id"
          />
          <input
            v-model="localName"
            class="border-default bg-default w-full rounded-md border px-3 py-2 text-sm"
            placeholder="Display name"
            data-testid="add-assistant-local-name"
          />
          <textarea
            v-model="localArgs"
            class="border-default bg-default min-h-24 w-full rounded-md border px-3 py-2 font-mono text-sm"
            placeholder="One argv word per line&#10;dsh&#10;--profile&#10;acp"
            data-testid="add-assistant-local-args"
          />
          <UButton
            label="Add"
            :loading="busy"
            :disabled="!canAddLocal"
            data-testid="add-assistant-local-submit"
            @click="submitLocal"
          />
        </div>

        <div v-else class="flex flex-col gap-3" data-testid="add-assistant-registry">
          <UInput v-model="query" placeholder="Search" data-testid="add-assistant-registry-search" />
          <p v-if="loadingRegistry" class="text-muted text-sm">Loading registry…</p>
          <ul
            v-else
            class="border-default max-h-48 divide-y overflow-auto rounded-md border"
            data-testid="add-assistant-registry-list"
          >
            <li
              v-for="agent in filtered"
              :key="agent.id"
              class="hover:bg-elevated cursor-pointer px-3 py-2 text-sm"
              :class="selected?.id === agent.id && 'bg-elevated'"
              :data-testid="`add-assistant-registry-item-${agent.id}`"
              @click="selected = agent; accepted = false"
            >
              <div class="font-medium">{{ agent.name }}</div>
              <div class="text-muted text-xs">{{ agent.description }}</div>
            </li>
          </ul>
          <div v-if="selected" class="flex flex-col gap-2" data-testid="add-assistant-registry-detail">
            <p class="text-sm">
              {{ selected.name }} · {{ selected.version }}
              <a
                v-if="selected.licenseUrl"
                class="text-primary ml-2 underline"
                :href="selected.licenseUrl"
                target="_blank"
                rel="noreferrer"
                data-testid="add-assistant-license-link"
              >License</a>
            </p>
            <label
              v-if="needsLicense"
              class="flex items-center gap-2 text-sm"
              data-testid="add-assistant-license-ack"
            >
              <input v-model="accepted" type="checkbox" />
              I have reviewed this agent’s license/terms
            </label>
            <UButton
              label="Add"
              :loading="busy"
              :disabled="!canAddRegistry"
              data-testid="add-assistant-registry-submit"
              @click="submitRegistry"
            />
          </div>
        </div>

        <p v-if="error" class="text-error text-sm" data-testid="add-assistant-error">{{ error }}</p>
      </div>
    </template>
  </UModal>
</template>

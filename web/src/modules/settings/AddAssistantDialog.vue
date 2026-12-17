<script setup lang="ts">
import { computed, ref, watch } from "vue";
import type { SlideoverProps, TabsItem } from "@nuxt/ui";
import UAlert from "@nuxt/ui/components/Alert.vue";
import UButton from "@nuxt/ui/components/Button.vue";
import UCheckbox from "@nuxt/ui/components/Checkbox.vue";
import UFormField from "@nuxt/ui/components/FormField.vue";
import UInput from "@nuxt/ui/components/Input.vue";
import ULink from "@nuxt/ui/components/Link.vue";
import USkeleton from "@nuxt/ui/components/Skeleton.vue";
import USlideover from "@nuxt/ui/components/Slideover.vue";
import UTabs from "@nuxt/ui/components/Tabs.vue";
import UTextarea from "@nuxt/ui/components/Textarea.vue";
import { useDaemon } from "@/core/daemon";
import type { AcpRegistryAgent } from "@/core/types";
import { useAssistantStore } from "@/modules/assistant";

/** The testid sits on the sheet panel itself. */
const sheetContent = { "data-testid": "add-assistant-sheet" } as SlideoverProps["content"];

const open = defineModel<boolean>("open", { default: false });
const store = useAssistantStore();
const daemon = useDaemon();

const tab = ref<"local" | "registry">("local");
const tabs: TabsItem[] = [
  { label: "Local command", value: "local" },
  { label: "ACP Registry", value: "registry" },
];

function onTab(value: string | number) {
  tab.value = value === "registry" ? "registry" : "local";
}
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

function pickAgent(agent: AcpRegistryAgent) {
  selected.value = agent;
  accepted.value = false;
}
</script>

<template>
  <USlideover
    v-model:open="open"
    side="right"
    inset
    title="Add assistant"
    description="Add a local ACP command or an agent from the ACP Registry."
    :content="sheetContent"
  >
    <template #body>
      <div class="flex min-h-0 flex-1 flex-col gap-4">
        <UTabs
          :model-value="tab"
          :items="tabs"
          :content="false"
          size="sm"
          color="neutral"
          variant="pill"
          class="w-full"
          :ui="{
            root: 'items-stretch',
            list: 'w-full',
            trigger: 'flex-1 justify-center data-[state=active]:text-highlighted',
          }"
          data-testid="add-assistant-tabs"
          @update:model-value="onTab"
        >
          <template #default="{ item }">
            <span
              :data-testid="`add-assistant-tab-${item.value}`"
              @click="onTab(item.value ?? 'local')"
            >{{ item.label }}</span>
          </template>
        </UTabs>

        <UAlert
          color="neutral"
          variant="subtle"
          icon="i-hugeicons-information-circle"
          description="Registry assistants are third-party software. Review each agent’s license before adding it."
        />

        <div v-if="tab === 'local'" class="flex flex-col gap-3" data-testid="add-assistant-local">
          <UFormField label="Id" name="id" required>
            <UInput
              v-model="localId"
              class="w-full"
              placeholder="e.g. dsh"
              data-testid="add-assistant-local-id"
            />
          </UFormField>
          <UFormField label="Display name" name="displayName" hint="Optional">
            <UInput
              v-model="localName"
              class="w-full"
              placeholder="Display name"
              data-testid="add-assistant-local-name"
            />
          </UFormField>
          <UFormField
            label="Command"
            name="acp"
            required
            help="One argv word per line."
          >
            <UTextarea
              v-model="localArgs"
              class="w-full font-mono"
              :rows="4"
              autoresize
              :maxrows="12"
              placeholder="dsh&#10;--profile&#10;acp"
              data-testid="add-assistant-local-args"
            />
          </UFormField>
        </div>

        <div v-else class="flex min-h-0 flex-1 flex-col gap-3" data-testid="add-assistant-registry">
          <UInput
            v-model="query"
            icon="i-hugeicons-search-01"
            placeholder="Search"
            data-testid="add-assistant-registry-search"
          />
          <div v-if="loadingRegistry" class="flex flex-col gap-2" data-testid="add-assistant-registry-loading">
            <USkeleton class="h-12 w-full" />
            <USkeleton class="h-12 w-full" />
            <USkeleton class="h-12 w-full" />
          </div>
          <div
            v-else
            class="border-default flex max-h-[min(24rem,50vh)] flex-col gap-1 overflow-auto rounded-md border p-1"
            data-testid="add-assistant-registry-list"
          >
            <UButton
              v-for="agent in filtered"
              :key="agent.id"
              color="neutral"
              :variant="selected?.id === agent.id ? 'soft' : 'ghost'"
              class="h-auto w-full justify-start px-3 py-2 text-left"
              :data-testid="`add-assistant-registry-item-${agent.id}`"
              @click="pickAgent(agent)"
            >
              <span class="flex min-w-0 flex-col gap-0.5">
                <span class="text-default font-medium">{{ agent.name }}</span>
                <span class="text-muted text-xs font-normal">{{ agent.description }}</span>
              </span>
            </UButton>
          </div>
          <div v-if="selected" class="flex flex-col gap-2" data-testid="add-assistant-registry-detail">
            <p class="text-sm">
              {{ selected.name }} · {{ selected.version }}
              <ULink
                v-if="selected.licenseUrl"
                :to="selected.licenseUrl"
                target="_blank"
                class="text-primary ml-2"
                data-testid="add-assistant-license-link"
              >
                License
              </ULink>
            </p>
            <UCheckbox
              v-if="needsLicense"
              v-model="accepted"
              label="I have reviewed this agent’s license/terms"
              data-testid="add-assistant-license-ack"
            />
          </div>
        </div>

        <UAlert
          v-if="error"
          color="error"
          variant="subtle"
          icon="i-hugeicons-alert-circle"
          :description="error"
          data-testid="add-assistant-error"
        />
      </div>
    </template>

    <template #footer>
      <div class="flex w-full justify-end gap-2" data-testid="add-assistant-sheet-footer">
        <UButton
          type="button"
          color="neutral"
          variant="outline"
          label="Cancel"
          @click="open = false"
        />
        <UButton
          v-if="tab === 'local'"
          label="Add"
          :loading="busy"
          :disabled="!canAddLocal"
          data-testid="add-assistant-local-submit"
          @click="submitLocal"
        />
        <UButton
          v-else
          label="Add"
          :loading="busy"
          :disabled="!canAddRegistry"
          data-testid="add-assistant-registry-submit"
          @click="submitRegistry"
        />
      </div>
    </template>
  </USlideover>
</template>

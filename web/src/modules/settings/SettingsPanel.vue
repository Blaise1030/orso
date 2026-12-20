<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { onBeforeRouteLeave, onBeforeRouteUpdate } from "vue-router";
import UAlert from "@nuxt/ui/components/Alert.vue";
import UBadge from "@nuxt/ui/components/Badge.vue";
import UButton from "@nuxt/ui/components/Button.vue";
import UIcon from "@nuxt/ui/components/Icon.vue";
import { useDaemon } from "@/core/daemon";
import { NewChangeDialog } from "@/modules/changes";
import { useProjectsStore } from "@/modules/projects";
import type { Change } from "@/core/types";
import SegmentedControl from "@/components/ui/SegmentedControl.vue";
import SettingsEditor from "./SettingsEditor.vue";
import SchemaField from "./SchemaField.vue";
import { orsoSchema } from "./orsoSchema";
import { editSettingsText } from "./schemaForm";
import type { JsonPath } from "./settingsLint";
import { PUBLISH_FIELDS, useSettingsStore } from "./store";

const props = defineProps<{ projectId: string }>();
const store = useSettingsStore();

/** The form is generated from `orsoSchema`; YAML stays one click away for anything it can't show. */
const mode = ref<"form" | "code">("form");
const formValue = computed(() => (store.parsed.ok ? store.parsed.value : null));
function setSetting(path: JsonPath, value: unknown) {
  store.setText(editSettingsText(store.text, store.file, path, value));
}
const projects = useProjectsStore();
const showNewChange = ref(false);
// Saving on the live site asks for a task through the New task dialog (no inline alert); closing it
// without creating one leaves the draft as it is.
watch(() => store.needsChange, needs => { if (needs) showNewChange.value = true; });
watch(showNewChange, open => { if (!open && store.needsChange) store.needsChange = false; });


/** Problems the editor marks inline: its own checks, then what the daemon reported. */
const problems = computed(() => [...store.localProblems, ...store.daemonProblems]);
const problemCount = computed(() => problems.value.length);


/** Set once a save lands: the dev server restarts with the new settings, and its status is shown from then on. */
const saved = ref(false);
/** A save just landed: the restart it causes has not reported yet, so the last known state is stale. */
const restarting = ref(false);
const message = ref<string | null>(null);
const devserver = computed(() => restarting.value ? "starting" : projects.projects.find(p => p.id === props.projectId)?.devserver);
const off = useDaemon().on("devserver.status", (e) => {
  if (e.projectId !== props.projectId) return;
  restarting.value = false;
  message.value = e.state === "crashed" ? e.message ?? null : null;
});
function landed() { saved.value = true; restarting.value = true; message.value = null; }

watch(() => props.projectId, id => { saved.value = false; restarting.value = false; message.value = null; void store.open(id); }, { immediate: true });
onBeforeRouteLeave(() => store.canLeave());
onBeforeRouteUpdate(() => store.canLeave());

/** Errors that stop the dev server; the publishing fields fall back to their defaults instead. */
const fileErrors = computed(() => store.doc ? Object.keys(store.doc.errors).some(key => !PUBLISH_FIELDS.includes(key)) : false);
async function save() {
  try { await store.save(); landed(); } catch { /* recorded on the store; the draft stays */ }
}
async function resume(change: Change) {
  try { await store.resumeSave(change.branch); landed(); } catch { /* recorded on the store */ }
}

function beforeUnload(event: BeforeUnloadEvent) { if (store.dirty) { event.preventDefault(); event.returnValue = ""; } }
onMounted(() => window.addEventListener("beforeunload", beforeUnload));
onBeforeUnmount(() => { window.removeEventListener("beforeunload", beforeUnload); off(); });
</script>

<template>
  <div class="relative flex h-full min-h-0 flex-col" data-testid="settings-panel">
    <template v-if="store.doc">
      <header class="pointer-events-none absolute start-2 end-[max(0.45rem,var(--shell-chat,0px))] top-(--shell-top) z-10 flex items-center justify-between gap-2" data-full-bleed>
        <div class="bg-island/90 backdrop-blur-xl border border-default rounded-full shadow-pill flex items-center px-1 py-0.5 pointer-events-auto min-w-0 gap-1 ps-2 pe-2" data-pill>
        <h2 class="text-highlighted truncate px-1 text-sm font-medium" data-testid="settings-file">{{ store.file }}</h2>
        <UBadge color="neutral" variant="subtle" size="sm" icon="i-hugeicons-git-branch" :label="store.doc.branch" class="min-w-0 truncate" />
        </div>
        <div class="bg-island/90 backdrop-blur-xl border border-default rounded-full shadow-pill flex items-center px-1 py-0.5 pointer-events-auto ml-auto shrink-0 gap-2" data-pill>
          <SegmentedControl
            v-model="mode"
            bare
            label="Editor"
            :items="[
              { value: 'form', label: 'Form', icon: 'i-hugeicons-left-to-right-list-bullet', testid: 'settings-mode-form' },
              { value: 'code', label: store.file.endsWith('.json') ? 'JSON' : 'YAML', icon: 'i-hugeicons-source-code', testid: 'settings-mode-code' },
            ]"
          />
          <span
            v-if="problemCount"
            class="text-error flex items-center gap-1 text-xs"
            data-testid="settings-problem-count"
          >
            <UIcon name="i-hugeicons-alert-circle" class="size-3.5" aria-hidden="true" />
            {{ problemCount === 1 ? "1 problem" : `${problemCount} problems` }}
          </span>
          <UButton
            v-if="store.canConvert"
            color="neutral"
            variant="ghost"
            size="sm"
            icon="i-hugeicons-file-sync"
            label="Convert to orso.yml"
            data-testid="settings-convert"
            :disabled="store.saving || store.localProblems.length > 0"
            @click="store.convertToYaml()"
          />
          <UButton
            color="neutral"
            variant="ghost"
            size="sm"
            label="Discard"
            data-testid="settings-discard"
            :disabled="!store.dirty || store.saving"
            @click="store.discard()"
          />
          <UButton
            color="neutral"
            variant="outline"
            size="sm"
            :label="store.saving ? 'Saving…' : 'Save'"
            data-testid="settings-save"
            :disabled="!store.canSave || store.saving"
            @click="save"
          />
        </div>
      </header>
      <!-- The whole area scrolls (wheel anywhere, scrollbar at the edge); only the centred column holds content. -->
      <div class="relative min-h-0 flex-1">
      <div class="h-full overflow-y-auto pt-[calc(var(--shell-top,0px)+2.7rem)] pe-(--shell-chat)" data-testid="settings-scroll">
      <div class="mx-auto flex w-full max-w-2xl flex-col gap-2 px-4 pt-4 empty:hidden">
          <p v-if="store.error" role="alert" class="text-error text-sm" data-testid="settings-error">{{ store.error }}</p>
          <UAlert
            v-if="fileErrors"
            role="alert"
            color="error"
            variant="subtle"
            icon="i-hugeicons-alert-circle"
            :title="`${store.file} has errors — the dev server won't start until they're fixed.`"
            :description="store.doc.errors._file"
            data-testid="settings-file-errors"
          />
          <UAlert
            v-if="store.changedOnDisk"
            role="status"
            color="neutral"
            variant="outline"
            icon="i-hugeicons-git-compare"
            :description="`${store.file} changed on disk. Your unsaved draft is preserved.`"
            data-testid="settings-changed-on-disk"
          >
            <template #actions>
              <UButton color="neutral" variant="outline" size="sm" label="Reload" data-testid="settings-reload" @click="store.reloadFromDisk()" />
            </template>
          </UAlert>
          <UAlert
            v-if="store.conflict"
            role="alert"
            color="error"
            variant="subtle"
            icon="i-hugeicons-alert-circle"
            :description="`${store.conflict.message}. Your edits are kept.`"
            data-testid="settings-conflict"
          >
            <template #actions>
              <UButton color="neutral" variant="outline" size="sm" label="Reload" data-testid="settings-reload" @click="store.reloadFromDisk()" />
            </template>
          </UAlert>

          <p v-if="saved && devserver" role="status" class="text-muted text-sm" data-testid="settings-devserver">
            Dev server: {{ devserver }}<template v-if="devserver === 'crashed' && message"> — {{ message }}</template>
          </p>
      </div>
      <div class="mx-auto w-full max-w-2xl px-4 pt-2 pb-8">
        <template v-if="mode === 'form'">
          <SchemaField
            v-if="formValue && typeof formValue === 'object' && !Array.isArray(formValue)"
            :schema="orsoSchema"
            :value="formValue"
            :path="[]"
            :problems="problems"
            :disabled="store.saving"
            data-testid="settings-form"
            @set="setSetting"
          />
          <UAlert
            v-else
            role="alert"
            color="error"
            variant="subtle"
            icon="i-hugeicons-alert-circle"
            :description="`${store.file} can't be read as settings. Fix it in the ${store.file.endsWith('.json') ? 'JSON' : 'YAML'} view first.`"
            data-testid="settings-form-unreadable"
          />
        </template>
        <div v-else data-testid="settings-frame">
          <SettingsEditor
            :model-value="store.text"
            :file="store.file"
            :problems="store.daemonProblems"
            :readonly="store.saving"
            @update:model-value="store.setText"
          />
        </div>
      </div>
      </div>
      </div>
      <NewChangeDialog v-model:open="showNewChange" :project-id="props.projectId" :heading="store.needsChange ? 'Create a task to save' : undefined" :notice="store.needsChange ? 'You\'re on the live site, which can\'t be edited directly. Your settings edits are kept and saved on the new task.' : undefined" @created="resume" />
    </template>
    <p v-else-if="store.loading" class="text-muted p-4 text-sm">Loading settings…</p>
    <p v-else-if="store.error" role="alert" class="text-error p-4 text-sm" data-testid="settings-error">{{ store.error }}</p>
  </div>
</template>

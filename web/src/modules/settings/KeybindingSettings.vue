<script setup lang="ts">
// App settings → Keybindings. Every action with its key, and Change, Clear and Reset on each row.
// Change listens for the next key press (the dispatcher is paused meanwhile, so the key is read,
// never run); a key another action holds asks Replace or Cancel first. The registry keeps the
// bindings and `lib/keybindingOverrides` saves them; this page only edits.
import { computed, onScopeDispose, ref, watch } from "vue";
import { useEventListener } from "@vueuse/core";
import UButton from "@nuxt/ui/components/Button.vue";
import UKbd from "@nuxt/ui/components/Kbd.vue";
import { setDispatchSuspended } from "@/lib/keybindingDispatch";
import { isMacPlatform } from "@/lib/desktop";
import { isTabHidden } from "@/lib/tabOrder";
import type { ProjectTab } from "@/router";
import {
  ACTIONS,
  bindingFor,
  bindingHint,
  clearBinding,
  formatBinding,
  resetOverrides,
  type ActionId,
} from "@/lib/keybindings";
import { confirmBinding, recordKey, requestBinding, requestReset, type Conflict } from "./keybindingEditor";
import SettingsRow from "./SettingsRow.vue";
import SettingsSection from "./SettingsSection.vue";

/** The action waiting for a key press. */
const recording = ref<ActionId | null>(null);
/** Why the last key press was refused; recording goes on. */
const refusal = ref<{ id: ActionId; reason: string } | null>(null);
/** A key another action holds, waiting for Replace or Cancel. */
const conflict = ref<({ id: ActionId } & Conflict) | null>(null);

/** Every action, less the Go to keys of tabs hidden behind an experimental feature that is off. */
const shownActions = computed(() =>
  ACTIONS.filter((a) => !(a.id.startsWith("go:") && isTabHidden(a.id.slice(3) as ProjectTab))),
);
const labelOf = (id: ActionId) => ACTIONS.find((a) => a.id === id)!.label;
const defaultOf = (id: ActionId) => ACTIONS.find((a) => a.id === id)!.defaultKey;

// Paused for as long as a key is being recorded, so the press that is read is never also run.
watch(recording, (id) => setDispatchSuspended(id !== null), { flush: "sync" });
onScopeDispose(() => setDispatchSuspended(false));

function stopRecording() {
  recording.value = null;
  refusal.value = null;
}

function toggleRecording(id: ActionId) {
  conflict.value = null;
  refusal.value = null;
  recording.value = recording.value === id ? null : id;
}

useEventListener(
  window,
  "keydown",
  (e: KeyboardEvent) => {
    const id = recording.value;
    if (!id) return;
    // Tab moves focus on; it is no answer and must not trap a keyboard user in the recorder.
    if (e.key === "Tab") return stopRecording();
    // Whatever this key would do, it is the designer's answer: nothing else sees it.
    e.preventDefault();
    e.stopPropagation();
    const result = recordKey(e);
    if (result.kind === "ignore") return;
    if (result.kind === "cancel") return stopRecording();
    if (result.kind === "refused") {
      refusal.value = { id, reason: result.reason };
      return;
    }
    stopRecording();
    const held = requestBinding(id, result.key);
    if (held) conflict.value = { id, ...held };
  },
  { capture: true },
);

// Recording ends when the designer goes elsewhere, so it never swallows keys typed in another field.
useEventListener(
  document,
  "pointerdown",
  (e: Event) => {
    // A Change button handles its own press (start, cancel, or move to that row).
    if (recording.value && !(e.target as Element | null)?.closest?.("[data-testid^='keybinding-change-']")) {
      stopRecording();
    }
  },
  { capture: true },
);
useEventListener(window, "blur", stopRecording);

function reset(id: ActionId) {
  conflict.value = null;
  stopRecording();
  const held = requestReset(id);
  if (held) conflict.value = { id, ...held };
}

function clear(id: ActionId) {
  conflict.value = null;
  stopRecording();
  clearBinding(id);
}

function replace() {
  const c = conflict.value;
  if (!c) return;
  confirmBinding(c.id, c.key, c.other);
  conflict.value = null;
}

function resetAll() {
  conflict.value = null;
  stopRecording();
  resetOverrides();
}
</script>

<template>
  <div class="flex flex-col gap-5" data-testid="keybindings-settings">
    <SettingsSection label="Keyboard shortcuts" icon="i-hugeicons-keyboard">
      <template #actions>
        <UButton
          color="neutral"
          variant="ghost"
          size="xs"
          label="Reset all"
          data-testid="keybindings-reset-all"
          @click="resetAll"
        />
      </template>
      <SettingsRow
        v-for="action in shownActions"
        :key="action.id"
        :title="action.label"
        align="start"
        :data-testid="`keybinding-row-${action.id}`"
      >
        <p
          v-if="recording === action.id"
          class="text-primary text-sm"
          :data-testid="`keybinding-recording-${action.id}`"
        >
          Press the new key. Esc to cancel.
        </p>
        <p
          v-if="refusal?.id === action.id"
          role="alert"
          class="text-error text-sm"
          :data-testid="`keybinding-refused-${action.id}`"
        >
          {{ refusal.reason }}
        </p>
        <div
          v-if="conflict?.id === action.id"
          class="flex flex-wrap items-center gap-2"
          role="alert"
          data-testid="keybinding-conflict"
        >
          <p class="text-sm">
            {{ formatBinding(conflict.key, isMacPlatform()) }} is already used by
            {{ labelOf(conflict.other) }}. Replace it?
          </p>
          <UButton size="xs" color="primary" label="Replace" data-testid="keybinding-replace" @click="replace" />
          <UButton
            size="xs"
            color="neutral"
            variant="outline"
            label="Cancel"
            data-testid="keybinding-cancel"
            @click="conflict = null"
          />
        </div>
        <template #actions>
          <span :data-testid="`keybinding-binding-${action.id}`">
            <UKbd v-if="bindingHint(action.id)" :value="bindingHint(action.id)" />
          </span>
          <UButton
            color="neutral"
            variant="outline"
            size="xs"
            :label="recording === action.id ? 'Cancel' : 'Change'"
            :data-testid="`keybinding-change-${action.id}`"
            @click="toggleRecording(action.id)"
          />
          <UButton
            color="neutral"
            variant="ghost"
            size="xs"
            label="Clear"
            :disabled="bindingFor(action.id) === null"
            :data-testid="`keybinding-clear-${action.id}`"
            @click="clear(action.id)"
          />
          <UButton
            color="neutral"
            variant="ghost"
            size="xs"
            label="Reset"
            :disabled="bindingFor(action.id) === defaultOf(action.id)"
            :data-testid="`keybinding-reset-${action.id}`"
            @click="reset(action.id)"
          />
        </template>
      </SettingsRow>
    </SettingsSection>
  </div>
</template>

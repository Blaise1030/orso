<script setup lang="ts">
import { computed, reactive, ref, watch } from "vue";
import type { z } from "zod";
import { parse as parseYaml, stringify } from "yaml";
import UButton from "@nuxt/ui/components/Button.vue";
import UIcon from "@nuxt/ui/components/Icon.vue";
import UInput from "@nuxt/ui/components/Input.vue";
import USelect from "@nuxt/ui/components/Select.vue";
import USelectMenu from "@nuxt/ui/components/SelectMenu.vue";
import USwitch from "@nuxt/ui/components/Switch.vue";
import UTextarea from "@nuxt/ui/components/Textarea.vue";
import SegmentedControl from "@/components/ui/SegmentedControl.vue";
import { MediaLibrariesEditor } from "@/modules/content-schema";
import type { JsonPath, SettingsProblem } from "./settingsLint";
import {
  activeVariant, emptyValue, formNode, isScalar, itemTitle, labelFor, placeholderOf,
  problemsAt, problemsUnder, valueLabel, variantLabel,
} from "./schemaForm";

defineOptions({ name: "SchemaField" });

/**
 * One setting rendered from its zod schema and the schema's `.meta()`: nothing here knows about
 * particular settings. Objects list their one-line keys as rows and their lists, maps and
 * variants as sections; lists and maps nest this component for each item.
 */
const props = defineProps<{
  schema: z.ZodType;
  value: unknown;
  path: JsonPath;
  label?: string;
  problems: SettingsProblem[];
  disabled?: boolean;
}>();
const emit = defineEmits<{ set: [path: JsonPath, value: unknown] }>();

const node = computed(() => formNode(props.schema));
const description = computed(() => node.value.meta.description);
const help = computed(() => node.value.meta.help);
const placeholder = computed(() => placeholderOf(node.value));
const errors = computed(() => problemsAt(props.problems, props.path));
const testid = computed(() => `setting-${props.path.join(".") || "root"}`);
const set = (v: unknown) => emit("set", props.path, v);
const forward = (p: JsonPath, v: unknown) => emit("set", p, v);

const isObj = (v: unknown): v is Record<string, unknown> => !!v && typeof v === "object" && !Array.isArray(v);
const obj = computed(() => (isObj(props.value) ? props.value : {}));
const list = computed(() => (Array.isArray(props.value) ? props.value : []));

/** Object keys split into one-line rows and nested sections; keys the schema hides are skipped. */
const keys = computed(() => {
  const n = node.value;
  if (n.kind !== "object") return { rows: [], sections: [], absent: [] };
  const entries = Object.entries(n.shape)
    .map(([k, s]) => ({ k, s, n: formNode(s) }))
    .filter(e => !e.n.meta.hidden);
  const nested = entries.filter(e => !isScalar(e.n));
  return {
    rows: entries.filter(e => isScalar(e.n)),
    sections: nested.filter(e => obj.value[e.k] !== undefined),
    absent: nested.filter(e => obj.value[e.k] === undefined),
  };
});

// Choices are indexed, since a choice can be true, false or "".
const UNSET = "unset";
const enumItems = computed(() => {
  const n = node.value;
  if (n.kind !== "enum") return [];
  const unset = n.required ? [] : [{ label: placeholder.value ? `Default (${placeholder.value})` : "Not set", value: UNSET }];
  // "" means unset wherever a choice allows it, so it is the Default entry rather than its own.
  const options = n.options
    .map((o, i) => ({ o, i }))
    .filter(({ o }) => !(o === "" && !n.required))
    .map(({ o, i }) => ({ label: valueLabel(o), value: String(i) }));
  return [...unset, ...options];
});
const enumValue = computed(() => {
  const n = node.value;
  if (n.kind !== "enum") return UNSET;
  const i = n.options.findIndex(o => o === props.value);
  return i >= 0 && props.value !== "" ? String(i) : UNSET;
});
function setEnum(v: string) {
  const n = node.value;
  if (n.kind === "enum") set(v === UNSET ? undefined : n.options[Number(v)]);
}

const switchValue = computed(() => (typeof props.value === "boolean" ? props.value : node.value.meta.default === true));
function setNumber(v: unknown) {
  const n = v === "" || v === null || v === undefined ? NaN : Number(v);
  set(Number.isNaN(n) ? undefined : n);
}

// A value of any shape (`z.unknown()`) is edited as a YAML snippet.
const raw = ref("");
const rawError = ref<string | null>(null);
watch(() => props.value, v => { raw.value = v === undefined ? "" : stringify(v).trimEnd(); rawError.value = null; }, { immediate: true });
function commitRaw() {
  if (!raw.value.trim()) return set(undefined);
  try { set(parseYaml(raw.value)); rawError.value = null; } catch (e) { rawError.value = e instanceof Error ? e.message.split("\n")[0]! : "invalid YAML"; }
}

const variant = computed(() => (node.value.kind === "union" ? activeVariant(node.value.options, props.value) : 0));
function pickVariant(i: number) {
  const n = node.value;
  if (n.kind === "union" && i !== variant.value) set(emptyValue(n.options[i]!));
}

// A closed card mounts only its summary; its fields mount the first time it opens and stay.
const opened = reactive(new Set<string | number>());

const newKey = ref("");
function addKey() {
  const k = newKey.value.trim();
  const n = node.value;
  if (!k || n.kind !== "record" || obj.value[k] !== undefined) return;
  emit("set", [...props.path, k], emptyValue(n.value));
  newKey.value = "";
}
</script>

<template>
  <!-- One-line settings: a line item, the label and help on the left, the control on the right. -->
  <div
    v-if="isScalar(node) || node.kind === 'raw'"
    :class="label ? 'flex flex-col gap-1.5 py-2.5 sm:flex-row sm:items-start sm:gap-4' : 'grid gap-1'"
    :data-testid="testid"
  >
    <div v-if="label" class="flex shrink-0 items-center gap-1 sm:w-40 sm:pt-1.5">
      <label class="text-default text-sm font-medium">
        {{ label }}<span v-if="node.required" class="text-error"> *</span>
      </label>
      <!-- The full text from the JSON Schema, on hover; the short help line sits under the input. -->
      <UIcon v-if="description" name="i-hugeicons-information-circle" class="text-dimmed hover:text-muted size-3.5 shrink-0 cursor-help" :title="description" :aria-label="description" data-testid="setting-info" />
    </div>
    <div class="grid min-w-0 flex-1 gap-1">
      <USwitch
        v-if="node.kind === 'boolean'"
        class="sm:pt-1"
        :model-value="switchValue"
        :disabled="disabled"
        :aria-label="label"
        @update:model-value="set($event)"
      />
      <!-- Known values from the schema: a dropdown, and a value outside the list can still be typed. -->
      <USelectMenu
        v-else-if="node.kind === 'string' && node.meta.options?.length"
        :model-value="typeof value === 'string' ? value : undefined"
        :items="typeof value === 'string' && value && !node.meta.options.includes(value) ? [value, ...node.meta.options] : node.meta.options"
        :placeholder="placeholder"
        :disabled="disabled"
        :aria-label="label"
        :color="errors.length ? 'error' : undefined"
        :highlight="!!errors.length"
        create-item
        class="w-full"
        size="sm"
        data-testid="setting-options"
        @update:model-value="v => set(v ? String(v) : undefined)"
        @create="v => set(v.trim() || undefined)"
      />
      <UInput
        v-else-if="node.kind === 'string' || node.kind === 'number'"
        :type="node.kind === 'number' ? 'number' : 'text'"
        :model-value="typeof value === 'string' || typeof value === 'number' ? String(value) : ''"
        :placeholder="placeholder"
        :disabled="disabled"
        :aria-label="label"
        :color="errors.length ? 'error' : undefined"
        :highlight="!!errors.length"
        class="w-full"
        size="sm"
        @update:model-value="v => node.kind === 'number' ? setNumber(v) : set(v === '' ? undefined : String(v))"
      />
      <USelect
        v-else-if="node.kind === 'enum'"
        :model-value="enumValue"
        :items="enumItems"
        :disabled="disabled"
        :aria-label="label"
        class="w-full"
        size="sm"
        @update:model-value="v => setEnum(String(v))"
      />
      <div v-else-if="node.kind === 'tuple'" class="flex gap-2">
        <SchemaField
          v-for="(item, i) in node.items"
          :key="i"
          class="min-w-0 flex-1"
          :schema="item"
          :value="Array.isArray(value) ? value[i] : undefined"
          :path="[...path, i]"
          :problems="problems"
          :disabled="disabled"
          @set="forward"
        />
      </div>
      <template v-else-if="node.kind === 'raw'">
        <UTextarea v-model="raw" :placeholder="placeholder" :disabled="disabled" :aria-label="label" class="w-full font-mono" size="sm" autoresize :rows="1" @blur="commitRaw" />
        <p v-if="rawError" class="text-error text-xs">{{ rawError }}</p>
      </template>
      <p v-if="label && help" class="text-muted text-xs" data-testid="setting-help">{{ help }}</p>
      <p v-for="e in errors" :key="e" class="text-error text-xs">{{ e }}</p>
    </div>
  </div>

  <!-- Media libraries: dedicated editor instead of the generic union control. -->
  <div v-else-if="node.kind === 'union' && path.length === 1 && path[0] === 'media'" class="grid gap-2" :data-testid="testid">
    <p v-if="label && help" class="text-muted text-xs">{{ help }}</p>
    <MediaLibrariesEditor :model-value="value" @update:model-value="set" />
    <p v-for="e in errors" :key="e" class="text-error text-xs">{{ e }}</p>
  </div>

  <!-- A choice of shapes: pick the variant, then edit it. -->
  <div v-else-if="node.kind === 'union'" class="grid gap-2" :data-testid="testid">
    <SegmentedControl
      class="w-fit"
      :items="node.options.map((opt, i) => ({ value: i, label: variantLabel(opt), testid: `${testid}-variant-${i}` }))"
      :model-value="variant"
      :label="label ?? 'Variant'"
      :disabled="disabled"
      @update:model-value="pickVariant"
    />
    <SchemaField :schema="node.options[variant]!" :value="value" :path="path" :problems="problems" :disabled="disabled" @set="forward" />
    <p v-for="e in errors" :key="e" class="text-error text-xs">{{ e }}</p>
  </div>

  <!-- Objects: rows, then nested sections, then buttons for the sections not set yet. -->
  <div v-else-if="node.kind === 'object'" class="grid gap-5" :data-testid="testid">
    <p v-for="e in errors" :key="e" class="text-error text-xs">{{ e }}</p>
    <div v-if="keys.rows.length" class="divide-default flex flex-col divide-y">
      <SchemaField
        v-for="e in keys.rows"
        :key="e.k"
        :schema="e.s"
        :value="obj[e.k]"
        :path="[...path, e.k]"
        :label="labelFor(e.k, e.n)"
        :problems="problems"
        :disabled="disabled"
        @set="forward"
      />
    </div>
    <section v-for="e in keys.sections" :key="e.k" class="grid gap-2">
      <div class="flex items-start gap-2">
        <div class="grid min-w-0 flex-1 gap-0.5">
          <h3 class="text-highlighted flex items-center gap-2 text-sm font-semibold">
            {{ labelFor(e.k, e.n) }}
            <span v-if="problemsUnder(problems, [...path, e.k])" class="text-error text-xs font-normal">{{ problemsUnder(problems, [...path, e.k]) }} problem(s)</span>
          </h3>
          <p v-if="e.n.meta.help" class="text-muted text-xs" :title="e.n.meta.description">{{ e.n.meta.help }}</p>
        </div>
        <UButton color="neutral" variant="ghost" size="xs" icon="i-hugeicons-delete-02" :aria-label="`Remove ${labelFor(e.k, e.n)}`" :disabled="disabled" @click="forward([...path, e.k], undefined)" />
      </div>
      <SchemaField :schema="e.s" :value="obj[e.k]" :path="[...path, e.k]" :problems="problems" :disabled="disabled" @set="forward" />
    </section>
    <div v-if="keys.absent.length" class="flex flex-wrap gap-2">
      <UButton
        v-for="e in keys.absent"
        :key="e.k"
        color="neutral"
        variant="outline"
        size="xs"
        icon="i-hugeicons-add-01"
        :label="labelFor(e.k, e.n)"
        :title="e.n.meta.help ?? e.n.meta.description"
        :disabled="disabled"
        :data-testid="`setting-add-${[...path, e.k].join('.')}`"
        @click="forward([...path, e.k], emptyValue(e.s))"
      />
    </div>
  </div>

  <!-- Lists: one-line items inline; others as collapsible cards titled from their own text. -->
  <div v-else-if="node.kind === 'array'" class="grid gap-2" :data-testid="testid">
    <p v-for="e in errors" :key="e" class="text-error text-xs">{{ e }}</p>
    <template v-if="isScalar(formNode(node.element))">
      <div v-for="(item, i) in list" :key="i" class="flex items-start gap-2">
        <SchemaField class="flex-1" :schema="node.element" :value="item" :path="[...path, i]" :problems="problems" :disabled="disabled" @set="forward" />
        <UButton color="neutral" variant="ghost" size="sm" icon="i-hugeicons-cancel-01" aria-label="Remove" :disabled="disabled" @click="forward([...path, i], undefined)" />
      </div>
    </template>
    <details v-for="(item, i) in list" v-else :key="i" class="border-default bg-default group rounded-md border" :data-testid="`${testid}.${i}`" @toggle="opened.add(i)">
      <summary class="flex cursor-pointer list-none items-center gap-2 px-3 py-2 text-sm">
        <UIcon name="i-hugeicons-arrow-right-01" class="size-3.5 shrink-0 transition-transform group-open:rotate-90" aria-hidden="true" />
        <span class="text-highlighted truncate font-medium">{{ itemTitle(node.element, item, i) }}</span>
        <span v-if="problemsUnder(problems, [...path, i])" class="text-error text-xs">{{ problemsUnder(problems, [...path, i]) }} problem(s)</span>
        <UButton class="ml-auto" color="neutral" variant="ghost" size="xs" icon="i-hugeicons-delete-02" aria-label="Remove" :disabled="disabled" @click.prevent="forward([...path, i], undefined)" />
      </summary>
      <div v-if="opened.has(i)" class="px-3 pt-1 pb-3">
        <SchemaField :schema="node.element" :value="item" :path="[...path, i]" :problems="problems" :disabled="disabled" @set="forward" />
      </div>
    </details>
    <div>
      <UButton color="neutral" variant="outline" size="xs" icon="i-hugeicons-add-01" label="Add" :disabled="disabled" :data-testid="`${testid}-add`" @click="forward([...path, list.length], emptyValue(node.element))" />
    </div>
  </div>

  <!-- Maps: one card per key, and a field to add a key. -->
  <div v-else-if="node.kind === 'record'" class="grid gap-2" :data-testid="testid">
    <p v-for="e in errors" :key="e" class="text-error text-xs">{{ e }}</p>
    <details v-for="(item, k) in obj" :key="k" class="border-default bg-default group rounded-md border" @toggle="opened.add(k)">
      <summary class="flex cursor-pointer list-none items-center gap-2 px-3 py-2 text-sm">
        <UIcon name="i-hugeicons-arrow-right-01" class="size-3.5 shrink-0 transition-transform group-open:rotate-90" aria-hidden="true" />
        <span class="text-highlighted truncate font-medium">{{ k }}</span>
        <span v-if="problemsUnder(problems, [...path, k])" class="text-error text-xs">{{ problemsUnder(problems, [...path, k]) }} problem(s)</span>
        <UButton class="ml-auto" color="neutral" variant="ghost" size="xs" icon="i-hugeicons-delete-02" :aria-label="`Remove ${k}`" :disabled="disabled" @click.prevent="forward([...path, k], undefined)" />
      </summary>
      <div v-if="opened.has(k)" class="px-3 pt-1 pb-3">
        <SchemaField :schema="node.value" :value="item" :path="[...path, k]" :problems="problems" :disabled="disabled" @set="forward" />
      </div>
    </details>
    <form class="flex gap-2" @submit.prevent="addKey">
      <UInput v-model="newKey" size="xs" placeholder="New name" aria-label="New name" :disabled="disabled" />
      <UButton type="submit" color="neutral" variant="outline" size="xs" icon="i-hugeicons-add-01" label="Add" :disabled="disabled || !newKey.trim()" />
    </form>
  </div>
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent, defineComponent, inject, nextTick, ref, watchEffect } from "vue";
import UButton from "@nuxt/ui/components/Button.vue";
import UCheckbox from "@nuxt/ui/components/Checkbox.vue";
import UFormField from "@nuxt/ui/components/FormField.vue";
import UInput from "@nuxt/ui/components/Input.vue";
import UInputTags from "@nuxt/ui/components/InputTags.vue";
import USelect from "@nuxt/ui/components/Select.vue";
import UTextarea from "@nuxt/ui/components/Textarea.vue";
import UFileUpload from "@nuxt/ui/components/FileUpload.vue";
import { useFormField } from "@nuxt/ui/composables/useFormField";
import type { FieldDescriptor } from "@/core/types";
import { humanize, humanizeLower } from "@orso/utils";
// The calendar is only needed for date fields, so it stays out of the startup bundle.
const DatePicker = defineAsyncComponent(() => import("./DatePicker.vue"));
// CodeMirror and its languages load only when an entry has a code field.
const CodeField = defineAsyncComponent(() => import("./CodeField.vue"));
import ImageDialog, { ACCEPTED_IMAGES, IMAGE_REGISTRY, type ExistingImage, type PendingImage } from "./ImageDialog.vue";
import MediaLibrary from "./MediaLibrary.vue";
import { useDaemon } from "@/infrastructure";
import { libraryForField } from "./media";
import { uploadMediaToLibrary } from "./mediaStore";
import { REFERENCE_ENTRIES } from "./references";
import { canAdd, canRemove, itemSummary, moveItem } from "./listItems";
import { canRemoveItem, holdsReadonly } from "./readonly";
import { DEFAULT_LOCALE, EDITING_LOCALE } from "./editingLocale";
import { useChangesStore } from "@/modules/changes";
import { useContentStore } from "./store";
import UModal from "@nuxt/ui/components/Modal.vue";
import type { MediaFile } from "@/core/types";

defineOptions({ name: "FrontmatterForm" });

/** Points the surrounding UFormField's label at a control that is not a Nuxt UI input. */
const LabelTarget = defineComponent({
  props: { id: { type: String, required: true } },
  setup(p, { slots }) { useFormField(p); return () => slots.default?.(); },
});
const props = withDefaults(defineProps<{
  descriptor: FieldDescriptor;
  modelValue: unknown;
  /** Field path from the entry root; also keys validation messages and test ids. */
  path?: (string | number)[];
  label?: string;
  errors?: Record<string, string>;
  /** A read-only parent (object, list or union) makes every field inside it read-only too. */
  readonly?: boolean;
}>(), { path: () => [], errors: () => ({}) });
const emit = defineEmits<{
  "update:modelValue": [value: unknown];
  /** An image field got a new image; its parent object also fills the alt-text companion. */
  image: [value: { value: string; alt: string }];
}>();

const key = computed(() => props.path.join("."));
const id = computed(() => `field-${key.value}`);
const optional = computed(() => props.descriptor.required === false);
/** Language being edited for `localized: true` fields (`scheme: fields`). */
const editingLocale = inject(EDITING_LOCALE, ref("en"));
const defaultLocale = inject(DEFAULT_LOCALE, ref("en"));
const localized = computed(() => props.descriptor.localized === true);
/** Errors may be keyed as `title` (required across locales) or `title.fr` (per-locale type). */
const message = computed(() => props.errors[key.value]
  ?? (localized.value ? props.errors[`${key.value}.${editingLocale.value}`] : undefined));
/** Stored map of locale → value when this field is localized. */
const localeMap = computed(() => {
  if (!localized.value) return null;
  return props.modelValue && typeof props.modelValue === "object" && !Array.isArray(props.modelValue)
    ? props.modelValue as Record<string, unknown>
    : null;
});
/** Value shown in the control: one language's slot, or a legacy scalar before maps existed. */
const viewValue = computed(() => {
  if (!localized.value) return props.modelValue;
  if (localeMap.value && editingLocale.value in localeMap.value) return localeMap.value[editingLocale.value];
  if (props.modelValue != null && typeof props.modelValue !== "object") return props.modelValue;
  return localeMap.value?.[editingLocale.value];
});
const objectValue = computed(() => (viewValue.value && typeof viewValue.value === "object" && !Array.isArray(viewValue.value) ? viewValue.value as Record<string, unknown> : {}));
const listValue = computed(() => (Array.isArray(viewValue.value) ? viewValue.value : []));
const variant = computed(() => {
  const d = props.descriptor;
  if (d.type !== "union" || !d.discriminator) return null;
  const chosen = objectValue.value[d.discriminator];
  return (d.variants ?? []).find(v => v.properties?.[d.discriminator!]?.values?.[0] === chosen) ?? null;
});
const variantNames = computed(() => (props.descriptor.variants ?? []).map(v => String(v.properties?.[props.descriptor.discriminator!]?.values?.[0])));
const variantItems = computed<Item[]>(() => variantNames.value.map((name, i) => ({ label: props.descriptor.variants?.[i]?.label ?? name, value: name })));

function set(value: unknown) {
  if (!localized.value) {
    emit("update:modelValue", value);
    return;
  }
  const next: Record<string, unknown> = localeMap.value ? { ...localeMap.value } : {};
  // Promote a pre-migration scalar into the default language, then apply this edit.
  if (!localeMap.value && props.modelValue != null && typeof props.modelValue !== "object") {
    next[defaultLocale.value] = props.modelValue;
  }
  if (value === undefined) delete next[editingLocale.value];
  else next[editingLocale.value] = value;
  emit("update:modelValue", next);
}
function setText(value: unknown) {
  const text = String(value ?? "");
  set(text === "" && optional.value ? undefined : text);
}
function setNumber(value: unknown) {
  set(value === "" || value === undefined ? undefined : Number(value));
}
/** Select items cannot hold an empty value, so "Not set" uses this one. */
const UNSET = "__unset__";
function setChoice(value: unknown) { setText(value === UNSET ? "" : value); }
const choice = (value: unknown) => (value === undefined || value === null || value === "" ? undefined : String(value));
type Item = { label: string; value: string };
const notSet = computed<Item[]>(() => (optional.value ? [{ label: "Not set", value: UNSET }] : []));
const enumItems = computed<Item[]>(() => [...notSet.value, ...(props.descriptor.values ?? []).map(v => ({ label: String(v), value: String(v) }))]);
/** Tags typed as "a, b" become two tags, without duplicates. */
function setTags(tags: unknown[]) {
  set([...new Set(tags.flatMap(t => String(t).split(",")).map(t => t.trim()).filter(Boolean))]);
}
const stringList = computed(() => props.descriptor.type === "array" && props.descriptor.items?.type === "string");
/** `multiple: true` on a select: a list of its values, chosen in one select. */
const choiceList = computed(() => props.descriptor.type === "array" && props.descriptor.items?.type === "enum");
const choiceItems = computed<Item[]>(() => (props.descriptor.items?.values ?? []).map(v => ({ label: String(v), value: String(v) })));
function setChoices(value: unknown) {
  const chosen = Array.isArray(value) ? value.map(String) : [];
  set(chosen.length === 0 && optional.value ? undefined : chosen);
}
function setChild(name: string, value: unknown) {
  const { [name]: _old, ...rest } = objectValue.value;
  set(value === undefined ? rest : { ...rest, [name]: value });
}
/** `coverImage` → `coverAlt`, or `<name>Alt`, when the object declares it. */
function companion(name: string, properties: Record<string, FieldDescriptor> | undefined): string | null {
  for (const key of [name.replace(/Image$/, "Alt"), `${name}Alt`]) if (key !== name && properties?.[key]) return key;
  return null;
}
/** One update for an image field and its alt companion, so neither overwrites the other. */
function setImage(name: string, image: { value: string; alt: string }, properties: Record<string, FieldDescriptor> | undefined) {
  const alt = companion(name, properties);
  set({ ...objectValue.value, [name]: image.value, ...(alt ? { [alt]: image.alt } : {}) });
}

// Image fields: the dialog's image stays pending in the draft (shown by its preview) until Save.
const registry = inject(IMAGE_REGISTRY, null);
const imageOpen = ref(false);
/** A dropped or picked file, handed to the dialog for its alt text. */
const imageFile = ref<File | null>(null);
/** Whether the dialog opens on uploading a file or choosing one from the media library. */
const imageSource = ref<"upload" | "library">("upload");
function chooseExisting() { if (locked.value) return; imageFile.value = null; imageSource.value = "library"; imageOpen.value = true; }
const pendingPreview = computed(() => typeof viewValue.value === "string" && viewValue.value.startsWith("blob:"));
const imageSrc = computed(() => {
  const v = viewValue.value;
  if (typeof v !== "string" || !v) return null;
  return pendingPreview.value || !registry?.resolve ? v : registry.resolve(v);
});
/** The saved image as a UFileUpload item: its name plus a preview, not a File. */
const imageItem = computed(() => imageSrc.value
  ? { name: String(viewValue.value).split("/").pop() || "Image", avatar: { src: imageSrc.value, alt: "" } }
  : null);
/** A new file goes to the dialog for its alt text; clearing the upload clears the field. */
function onImageChange(value: unknown) {
  if (locked.value || unknownFieldMedia.value) return;
  if (value instanceof File) { imageFile.value = value; imageSource.value = "upload"; imageOpen.value = true; }
  else if (!value) setText("");
}
/** A library file is stored by its URL as written; nothing is uploaded. */
function pickImage(image: ExistingImage) {
  set(image.url);
  emit("image", { value: image.url, alt: image.alt });
}
function chooseImage(image: PendingImage) {
  registry?.add(image);
  set(image.previewUrl);
  emit("image", { value: image.previewUrl, alt: image.alt });
}
const content = useContentStore();
const changes = useChangesStore();
const daemon = useDaemon();
/** Library this file/image field uses; `false` hides browse/upload. */
const fieldLibrary = computed(() => {
  if (props.descriptor.media === false) return null;
  return libraryForField(content.media, props.descriptor.media);
});
/** `options.media` names a library that is not in `orso.yml`. */
const unknownFieldMedia = computed(() => typeof props.descriptor.media === "string"
  && !!props.descriptor.media
  && fieldLibrary.value === null);
const fieldMediaAvailable = computed(() => fieldLibrary.value !== null && !unknownFieldMedia.value);
const fileMediaEnabled = computed(() => props.descriptor.type === "file" && fieldMediaAvailable.value);
const imageFieldLibrary = computed(() => (props.descriptor.type === "image" && fieldMediaAvailable.value
  ? { projectId: content.projectId, name: fieldLibrary.value!.name }
  : null));
const fieldMediaError = computed(() => (unknownFieldMedia.value
  ? `Unknown media library "${props.descriptor.media}".`
  : null));
const fileError = ref<string | null>(null);
const filePickerOpen = ref(false);
async function onFile(event: Event) {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = "";
  if (!file || locked.value) return;
  fileError.value = null;
  if (unknownFieldMedia.value) {
    fileError.value = fieldMediaError.value;
    return;
  }
  const lib = fieldLibrary.value;
  if (props.descriptor.type === "file" && typeof props.descriptor.media === "string" && !lib) {
    fileError.value = fieldMediaError.value;
    return;
  }
  if (lib && props.descriptor.type === "file") {
    const branch = changes.active?.branch ?? null;
    if (!branch) { fileError.value = "Start a change to upload files."; return; }
    const { files: uploaded, error } = await uploadMediaToLibrary(daemon, content.projectId, lib.name, "", [file], branch);
    if (error) {
      fileError.value = error;
      return;
    }
    const chosen = uploaded[0];
    if (chosen) set(chosen.url);
    else fileError.value = "Upload failed.";
    return;
  }
  const clientId = crypto.randomUUID();
  const previewUrl = URL.createObjectURL(file);
  registry?.add({ clientId, file, alt: file.name, filename: file.name, previewUrl });
  set(`orso-file:${clientId}`);
}
function pickFile(file: MediaFile) {
  set(file.url);
  filePickerOpen.value = false;
}
const fileAccept = computed(() => {
  const exts = fieldLibrary.value?.extensions;
  if (!exts?.length) return undefined;
  return exts.map(e => `.${e}`).join(",");
});

// Reference fields choose among the target collection's entries; without them, free text.
const references = inject(REFERENCE_ENTRIES, null);
const referenceIds = computed(() => props.descriptor.type === "reference" && props.descriptor.collection ? references?.entries(props.descriptor.collection) : undefined);
watchEffect(() => { if (props.descriptor.type === "reference" && props.descriptor.collection && references && referenceIds.value === undefined) references.load(props.descriptor.collection); });
/** A saved value that names no current entry stays selectable so it is visible, not silently changed. */
const missingReference = computed(() => typeof viewValue.value === "string" && viewValue.value !== "" && !!referenceIds.value && !referenceIds.value.includes(viewValue.value) ? viewValue.value : null);
const referenceItems = computed<Item[]>(() => [
  ...notSet.value,
  ...(referenceIds.value ?? []).map(entryId => ({ label: entryId, value: entryId })),
  ...(missingReference.value ? [{ label: `${missingReference.value} (missing)`, value: missingReference.value }] : []),
]);

function setItem(index: number, value: unknown) {
  set(listValue.value.map((item, i) => (i === index ? value : item)));
}

// Lists: `list: {min, max}` limits, collapsible cards with a summary, and reordering by drag
// (or Alt+Up/Down on the handle).
const collapsible = computed(() => props.descriptor.collapsed !== undefined || props.descriptor.summary !== undefined);
const mayAdd = computed(() => !locked.value && canAdd(props.descriptor, listValue.value.length));
const mayRemove = computed(() => canRemove(props.descriptor, listValue.value.length));
/** A read-only list, or an item that (or a later one that) holds a read-only value, offers no remove button. */
const mayRemoveAt = (index: number) => !locked.value && canRemoveItem(props.descriptor.items, listValue.value, index);
/** The daemon matches items by position, so no item moves while one holds a read-only value. */
const mayMove = computed(() => !locked.value && !listValue.value.some(item => holdsReadonly(props.descriptor.items, item)));
/** Per-item open state, by position; unset items follow `collapsed`. */
const openItems = ref<(boolean | undefined)[]>([]);
const isOpen = (index: number) => openItems.value[index] ?? !props.descriptor.collapsed;
function toggleItem(index: number) {
  const next = [...openItems.value];
  next[index] = !isOpen(index);
  openItems.value = next;
}
function addItem() {
  if (!mayAdd.value) return;
  const next = [...openItems.value];
  next[listValue.value.length] = true; // a new item opens for editing
  openItems.value = next;
  set([...listValue.value, empty(props.descriptor.items)]);
}
function removeItem(index: number) {
  if (!mayRemove.value || !mayRemoveAt(index)) return;
  openItems.value = openItems.value.filter((_, i) => i !== index);
  set(listValue.value.filter((_, i) => i !== index));
}
function move(from: number, to: number) {
  if (!mayMove.value || from === to || to < 0 || to >= listValue.value.length) return;
  const open = listValue.value.map((_, i) => openItems.value[i]);
  openItems.value = moveItem(open, from, to);
  set(moveItem(listValue.value, from, to));
}
const dragFrom = ref<number | null>(null);
function onDragStart(event: DragEvent, index: number) {
  dragFrom.value = index;
  event.dataTransfer?.setData("text/plain", String(index));
  if (event.dataTransfer) event.dataTransfer.effectAllowed = "move";
}
function onDrop(index: number) {
  if (dragFrom.value !== null) move(dragFrom.value, index);
  dragFrom.value = null;
}
function onHandleKey(event: KeyboardEvent, index: number) {
  if (!event.altKey) return;
  const to = event.key === "ArrowUp" ? index - 1 : event.key === "ArrowDown" ? index + 1 : null;
  if (to === null) return;
  event.preventDefault();
  if (to < 0 || to >= listValue.value.length) return;
  move(index, to);
  // Items are keyed by position, so keep focus on the moved item's handle at its new place.
  // Look only in this list: forms side by side (items of a list file) share test ids.
  const list = (event.currentTarget as HTMLElement | null)?.closest(`[data-testid="${id.value}-item"]`)?.parentElement;
  void nextTick(() => list?.querySelectorAll(`:scope > [data-testid="${id.value}-item"]`)[to]?.querySelector<HTMLElement>(`[data-testid="${id.value}-handle-${to}"]`)?.focus());
}
function empty(d: FieldDescriptor | undefined): unknown {
  if (!d) return "";
  if (d.default !== undefined) return structuredClone(d.default);
  switch (d.type) {
    case "boolean": return false;
    case "number": return 0;
    case "object": return Object.fromEntries(Object.entries(d.properties ?? {}).filter(([, p]) => p.required !== false).map(([n, p]) => [n, empty(p)]));
    case "array": return [];
    case "union": return d.variants?.[0] ? empty(d.variants[0]) : {};
    case "literal": return d.values?.[0];
    case "enum": return d.values?.[0];
    default: return "";
  }
}
function chooseVariant(value: unknown) {
  const name = String(value);
  const next = (props.descriptor.variants ?? []).find(v => String(v.properties?.[props.descriptor.discriminator!]?.values?.[0]) === name);
  set(next ? { ...(empty(next) as object), [props.descriptor.discriminator!]: name } : {});
}
/** The field name shown to the writer (`coverAlt` → "Cover alt"); list items have no label of their own. */
/** `<input type="color">` only takes `#rrggbb`; other CSS colours open the picker at black. */
function pickerValue(value: unknown) {
  const css = typeof value === "string" ? value.trim() : "";
  const short = /^#([0-9a-f])([0-9a-f])([0-9a-f])$/i.exec(css);
  if (short) return `#${short[1]}${short[1]}${short[2]}${short[2]}${short[3]}${short[3]}`;
  return /^#[0-9a-f]{6}$/i.test(css) ? css : "#000000";
}
const cardItems = computed(() => props.descriptor.items?.type === "object" || props.descriptor.items?.type === "union");
const addLabel = computed(() => (props.descriptor.items?.label ? `Add ${props.descriptor.items.label.toLowerCase()}` : "Add item"));
const newId = () => set(crypto.randomUUID());
const locked = computed(() => props.readonly || props.descriptor.readonly === true);
/** Switching type drops the current block's fields, so a block holding a read-only value keeps its type. */
const variantLocked = computed(() => locked.value || (variant.value !== null && holdsReadonly(variant.value, viewValue.value)));
const title = computed(() => {
  if (props.descriptor.label) return props.descriptor.label;
  if (!props.label) return undefined;
  // A document's own title is what the page shows; its file name is the slug, shown above the form.
  if (props.label === "title" && props.path.length === 1) return "Display title";
  return humanize(props.label);
});
const phrase = computed(() => (props.label ? humanizeLower(props.label) : undefined));
const placeholder = computed(() => (phrase.value ? `Enter ${phrase.value}` : "Enter a value"));
</script>

<template>
  <div class="mb-3" :data-testid="`field-wrap-${key}`">
    <UFormField
      size="md"
      :label="label && descriptor.type !== 'boolean' ? title : undefined"
      :description="descriptor.description"
      :required="!optional"
      :error="fileError || fieldMediaError || (message ? `${key}: ${message}` : undefined)"
      :ui="{ label: 'text-xs', container: 'mt-1.5' }"
    >
      <template #error="{ error }">
        <span role="alert" :data-testid="`${id}-error`">{{ error }}</span>
      </template>

      <template v-if="descriptor.type === 'unsupported'">
        <p class="text-muted text-xs" :data-testid="`${id}-readonly`">Read only: {{ descriptor.reason }}</p>
        <pre v-if="viewValue !== undefined" class="whitespace-pre-wrap text-xs">{{ JSON.stringify(viewValue, null, 2) }}</pre>
      </template>

      <template v-else-if="descriptor.type === 'literal'">
        <p :id="id" class="text-muted text-sm">{{ descriptor.values?.[0] }}</p>
      </template>

      <UCheckbox v-else-if="descriptor.type === 'boolean'" :id="id" :data-testid="id" :label="title" :disabled="locked" :model-value="viewValue === true" @update:model-value="set($event === true)" />

      <UInput v-else-if="descriptor.type === 'number'" :id="id" :data-testid="id" type="number" class="w-full" :disabled="locked" :placeholder="placeholder" :model-value="viewValue as number | undefined" @update:model-value="setNumber" />

      <LabelTarget v-else-if="descriptor.type === 'date'" :id="id">
        <DatePicker :id="id" :data-testid="id" :disabled="locked" :model-value="viewValue as string | undefined" :clearable="optional" @update:model-value="setText" />
      </LabelTarget>

      <USelect v-else-if="descriptor.type === 'enum'" :id="id" :data-testid="id" :disabled="locked" class="w-full" :items="enumItems" :placeholder="optional ? 'Not set' : phrase ? `Choose ${phrase}` : 'Choose a value'" :model-value="choice(viewValue)" @update:model-value="setChoice" />

      <USelect v-else-if="choiceList" :id="id" :data-testid="id" :disabled="locked" multiple class="w-full" :items="choiceItems" :placeholder="phrase ? `Choose ${phrase}` : 'Choose values'" :model-value="listValue.map(String)" @update:model-value="setChoices" />

      <UInputTags v-else-if="stringList" :id="id" :data-testid="id" :disabled="locked" class="w-full" :model-value="listValue.map(String)" :placeholder="`Add ${phrase ?? 'items'}, press Enter`" add-on-blur @update:model-value="setTags" />

      <template v-else-if="descriptor.type === 'array'">
        <!-- Object items are cards, so their remove button sits inside the card's top-right corner. -->
        <div
          v-for="(item, index) in listValue"
          :key="index"
          :class="[cardItems ? 'relative mb-1.5' : 'mb-2 flex items-start gap-1', collapsible && 'rounded-md border border-default', dragFrom === index && 'opacity-40']"
          :data-testid="`${id}-item`"
          @dragover.prevent
          @drop.prevent="onDrop(index)"
        >
          <div v-if="collapsible" class="flex items-center gap-1 px-2 py-1">
            <UButton v-if="mayMove" type="button" color="neutral" variant="ghost" size="xs" square icon="i-hugeicons-drag-drop-vertical" class="cursor-grab active:cursor-grabbing" draggable="true" aria-label="Drag to reorder (Alt+Up or Alt+Down)" :data-testid="`${id}-handle-${index}`" @dragstart="onDragStart($event, index)" @dragend="dragFrom = null" @keydown="onHandleKey($event, index)" />
            <button type="button" class="min-w-0 flex-1 truncate text-left text-sm" :aria-expanded="isOpen(index)" :data-testid="`${id}-summary-${index}`" @click="toggleItem(index)">{{ itemSummary(descriptor.summary, item, index) }}</button>
            <UButton type="button" color="neutral" variant="ghost" size="xs" square :icon="isOpen(index) ? 'i-hugeicons-arrow-up-01' : 'i-hugeicons-arrow-down-01'" :aria-label="isOpen(index) ? 'Collapse item' : 'Expand item'" :data-testid="`${id}-toggle-${index}`" @click="toggleItem(index)" />
            <UButton v-if="mayRemoveAt(index)" type="button" color="neutral" variant="ghost" size="xs" square icon="i-hugeicons-cancel-01" aria-label="Remove item" :disabled="!mayRemove" :data-testid="`${id}-remove-${index}`" @click="removeItem(index)" />
          </div>
          <div v-if="collapsible" v-show="isOpen(index)" class="px-2 pb-2 [&>*]:mb-0" :data-testid="`${id}-body-${index}`">
            <FrontmatterForm :descriptor="descriptor.items!" :model-value="item" :path="[...path, index]" :errors="errors" :readonly="locked" @update:model-value="setItem(index, $event)" />
          </div>
          <template v-else>
            <UButton
              v-if="!cardItems && mayMove"
              type="button"
              color="neutral"
              variant="ghost"
              square
              icon="i-hugeicons-drag-drop-vertical"
              class="shrink-0 cursor-grab active:cursor-grabbing"
              draggable="true"
              aria-label="Drag to reorder (Alt+Up or Alt+Down)"
              :data-testid="`${id}-handle-${index}`"
              @dragstart="onDragStart($event, index)"
              @dragend="dragFrom = null"
              @keydown="onHandleKey($event, index)"
            />
            <div :class="cardItems ? '[&>*]:mb-0' : 'min-w-0 flex-1 [&>*]:mb-0'">
              <FrontmatterForm :descriptor="descriptor.items!" :model-value="item" :path="[...path, index]" :errors="errors" :readonly="locked" @update:model-value="setItem(index, $event)" />
            </div>
            <UButton
              v-if="cardItems && mayMove"
              type="button"
              color="neutral"
              variant="ghost"
              size="xs"
              square
              icon="i-hugeicons-drag-drop-vertical"
              class="absolute top-2 right-9 cursor-grab active:cursor-grabbing"
              draggable="true"
              aria-label="Drag to reorder (Alt+Up or Alt+Down)"
              :data-testid="`${id}-handle-${index}`"
              @dragstart="onDragStart($event, index)"
              @dragend="dragFrom = null"
              @keydown="onHandleKey($event, index)"
            />
            <UButton
              v-if="mayRemoveAt(index)"
              type="button"
              color="neutral"
              :variant="cardItems ? 'ghost' : 'outline'"
              :size="cardItems ? 'xs' : undefined"
              square
              icon="i-hugeicons-cancel-01"
              :class="cardItems ? 'absolute top-2 right-2' : 'shrink-0'"
              aria-label="Remove item"
              :disabled="!mayRemove"
              :data-testid="`${id}-remove-${index}`"
              @click="removeItem(index)"
            />
          </template>
        </div>
        <UButton v-if="!locked" type="button" color="neutral" variant="outline" size="sm" icon="i-hugeicons-plus-sign" :label="addLabel" :disabled="!mayAdd" :data-testid="`${id}-add`" @click="addItem" />
      </template>

      <fieldset v-else-if="descriptor.type === 'object'" :class="path.length ? 'rounded-md border border-default p-3 [&>*:last-child]:mb-0' : ''">
        <FrontmatterForm v-for="(child, name) in descriptor.properties" :key="name" :descriptor="child" :label="String(name)" :model-value="objectValue[name]" :path="[...path, name]" :errors="errors" :readonly="locked" @update:model-value="setChild(String(name), $event)" @image="setImage(String(name), $event, descriptor.properties)" />
      </fieldset>

      <fieldset v-else-if="descriptor.type === 'union'" class="rounded-md border border-default p-3">
        <USelect :id="id" :data-testid="id" class="w-full" :disabled="variantLocked" :items="variantItems" :placeholder="`Choose ${descriptor.discriminator}`" :model-value="choice(objectValue[descriptor.discriminator!])" @update:model-value="chooseVariant" />
        <template v-if="variant">
          <template v-for="(child, name) in variant.properties" :key="name">
            <FrontmatterForm v-if="name !== descriptor.discriminator" :descriptor="child" :label="String(name)" :model-value="objectValue[name]" :path="[...path, name]" :errors="errors" :readonly="locked || variant.readonly === true" class="mt-3" @update:model-value="setChild(String(name), $event)" @image="setImage(String(name), $event, variant.properties)" />
          </template>
        </template>
      </fieldset>

      <USelect v-else-if="descriptor.type === 'reference' && referenceIds" :id="id" :data-testid="id" :disabled="locked" class="w-full" :items="referenceItems" :placeholder="optional ? 'Not set' : `Choose a ${descriptor.collection} entry`" :model-value="choice(viewValue)" @update:model-value="setChoice" />
      <UInput v-else-if="descriptor.type === 'reference'" :id="id" :data-testid="id" type="text" class="w-full" :disabled="locked" :placeholder="`${descriptor.collection} entry`" :model-value="viewValue as string | undefined" @update:model-value="setText" />
      <LabelTarget v-else-if="descriptor.type === 'image'" :id="id">
        <!-- UFileUpload binds its attrs to the hidden input, so the test id sits on a wrapper. -->
        <div :data-testid="`${id}-uploader`">
          <UFileUpload
            :id="id"
            reset
            layout="grid"
            class="w-full"
            icon="i-hugeicons-image-upload"
            file-icon="i-hugeicons-image-not-found-01"
            label="Click to upload or drag an image here"
            description="PNG, JPEG, WebP, or GIF up to 10 MiB"
            :accept="ACCEPTED_IMAGES"
            :disabled="locked || unknownFieldMedia"
            :model-value="imageItem"
            :ui="{ base: 'aspect-video', files: 'size-full', file: 'size-full', fileLeadingAvatar: 'rounded-md bg-muted/30 [&>img]:object-contain' }"
            @update:model-value="onImageChange"
          />
        </div>
        <UButton v-if="imageFieldLibrary && !locked" type="button" color="neutral" variant="link" size="sm" icon="i-hugeicons-image-01" label="Choose existing" class="mt-1 px-0" :data-testid="`${id}-choose`" @click="chooseExisting" />
        <ImageDialog v-model:open="imageOpen" :file="imageFile" :source="imageSource" :library="imageFieldLibrary" @insert="chooseImage" @pick="pickImage" />
      </LabelTarget>

      <LabelTarget v-else-if="descriptor.type === 'code'" :id="id">
        <CodeField :id="id" :data-testid="id" :language="descriptor.language" :readonly="locked" :placeholder="placeholder" :model-value="typeof viewValue === 'string' ? viewValue : ''" @update:model-value="setText" />
      </LabelTarget>

      <div v-else-if="descriptor.type === 'color'" class="flex items-center gap-1">
        <UInput type="color" class="shrink-0" :ui="{ base: 'size-8 cursor-pointer p-0.5' }" :disabled="locked" :aria-label="`Pick ${phrase ?? 'colour'}`" :data-testid="`${id}-picker`" :model-value="pickerValue(viewValue)" @update:model-value="setText" />
        <UInput :id="id" :data-testid="id" type="text" class="min-w-0 flex-1" :disabled="locked" placeholder="#000000" :model-value="viewValue as string | undefined" @update:model-value="setText" />
      </div>

      <div v-else-if="descriptor.type === 'uuid'" class="flex gap-1">
        <UInput :id="id" :data-testid="id" class="flex-1" :disabled="locked" :model-value="viewValue as string | undefined" @update:model-value="setText" />
        <UButton v-if="!locked" type="button" size="sm" color="neutral" variant="outline" label="New id" @click="newId" />
      </div>

      <div v-else-if="descriptor.type === 'file'" class="grid gap-2">
        <UInput :id="id" :data-testid="id" class="w-full" :disabled="locked" :model-value="viewValue as string | undefined" @update:model-value="setText" />
        <template v-if="!locked && descriptor.media !== false && !unknownFieldMedia">
          <div class="flex flex-wrap items-center gap-2">
            <input type="file" class="text-sm" :accept="fileAccept" :data-testid="`${id}-file`" @change="onFile" />
            <UButton
              v-if="fileMediaEnabled"
              type="button"
              color="neutral"
              variant="link"
              size="sm"
              icon="i-hugeicons-folder-01"
              label="Choose existing"
              class="px-0"
              :data-testid="`${id}-choose`"
              @click="filePickerOpen = true"
            />
          </div>
          <UModal v-model:open="filePickerOpen" title="Choose a file" description="Pick a file already in this media library." :ui="{ content: 'sm:max-w-3xl' }">
            <template #body>
              <div class="h-80">
                <MediaLibrary
                  v-if="fieldLibrary"
                  mode="pick"
                  :project-id="content.projectId"
                  :library="fieldLibrary.name"
                  :accept="fileAccept"
                  :images-only="false"
                  @pick="pickFile"
                />
              </div>
            </template>
          </UModal>
        </template>
      </div>

      <UTextarea v-else-if="descriptor.type === 'string' && descriptor.multiline" :id="id" :data-testid="id" class="w-full" autoresize :rows="3" :disabled="locked" :placeholder="placeholder" :model-value="viewValue as string | undefined" @update:model-value="setText" />

      <!-- No native `pattern`: the save checks it (./validate.ts) and shows the author's message here. -->
      <UInput v-else :id="id" :data-testid="id" type="text" class="w-full" :disabled="locked" :placeholder="placeholder" :model-value="viewValue as string | undefined" @update:model-value="setText" />
    </UFormField>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import type { ModalProps } from "@nuxt/ui";
import UAlert from "@nuxt/ui/components/Alert.vue";
import UButton from "@nuxt/ui/components/Button.vue";
import UEmpty from "@nuxt/ui/components/Empty.vue";
import UIcon from "@nuxt/ui/components/Icon.vue";
import UModal from "@nuxt/ui/components/Modal.vue";
import { useDaemon } from "@/infrastructure";
import type { MediaFile } from "@/core/types";
import { toast } from "@/lib/toast";
import { useChangesStore } from "@/modules/changes";
import { useMediaLibraryStore } from "./mediaStore";

/**
 * The project's media library: its files with thumbnails, folder by folder. `manage` (the Media
 * page) uploads and deletes on the active change; `pick` (the image dialog) selects one image to
 * insert. Picking writes nothing: the dialog's own Upload new keeps a new file pending until Save.
 */
const props = withDefaults(defineProps<{
  projectId: string;
  /** Library name from `orso.yml`; defaults to `default`. */
  library?: string;
  mode?: "manage" | "pick";
  selected?: string | null;
  /** `accept` for the upload input; images when omitted. */
  accept?: string;
  /** When true (image picker), only image files are listed. */
  imagesOnly?: boolean;
}>(), { mode: "manage", selected: null, library: "default", accept: "image/png,image/jpeg,image/webp,image/gif", imagesOnly: undefined });
const emit = defineEmits<{ pick: [file: MediaFile] }>();

const media = useMediaLibraryStore();
const changes = useChangesStore();
const daemon = useDaemon();
const branch = computed(() => changes.active?.branch ?? null);
const IMAGE = /\.(png|jpe?g|webp|gif|avif|svg)$/i;
const pickImagesOnly = computed(() => props.imagesOnly ?? props.mode === "pick");

function thumbnail(file: MediaFile): string | null {
  return IMAGE.test(file.name) ? daemon.api.rawFileUrl(props.projectId, `${media.input}/${file.path}`) : null;
}
/** What the grid shows: every file to manage, only images when picking for an image field. */
const shown = computed(() => pickImagesOnly.value ? media.files.filter(f => IMAGE.test(f.name)) : media.files);
const parent = computed(() => media.path.split("/").slice(0, -1).join("/"));
const empty = computed(() => !media.loading && !media.loadError && !shown.value.length && !media.folders.length && !media.hasMore);

function openLibrary() {
  void media.open(props.projectId, "", props.library);
}
onMounted(openLibrary);
watch(() => [props.projectId, props.library] as const, openLibrary);

/**
 * An upload or delete this library started is over: a refusal is a toast (the reason in it), a
 * success closes the earlier refusal. A failed listing is not this: the panel shows it. One that
 * ends after the library moved to another project is not shown. The store tells this call how it
 * ended, so a failure another component started on the shared store is never toasted here.
 */
const UPLOAD_TOAST = "media-upload";
const DELETE_TOAST = "media-delete";
function reporter(id: string, title: string) {
  const project = props.projectId;
  return (error: string | null) => {
    if (project !== props.projectId) return;
    if (error) toast.error(title, { id, description: error });
    else toast.dismiss(id);
  };
}

const fileInput = ref<HTMLInputElement | null>(null);
async function uploadChosen(event: Event) {
  const input = event.target as HTMLInputElement;
  const chosen = [...(input.files ?? [])];
  input.value = "";
  await media.upload(chosen, branch.value, reporter(UPLOAD_TOAST, `Couldn't upload the ${chosen.length > 1 ? "files" : "file"}`));
}

/** The file waiting for delete confirmation. */
const deleting = ref<MediaFile | null>(null);
const confirmOpen = computed({ get: () => !!deleting.value, set: open => { if (!open) deleting.value = null; } });
async function confirmDelete() {
  const file = deleting.value;
  if (!file) return;
  await media.remove(file, branch.value, reporter(DELETE_TOAST, "Couldn't delete the file"));
  deleting.value = null;
}
const confirmContent = { "data-testid": "media-delete-dialog" } as ModalProps["content"];
</script>

<template>
  <section class="flex h-full min-h-0 flex-col gap-3" data-testid="media-library" :data-mode="mode">
    <header class="flex shrink-0 items-center gap-2">
      <slot name="leading" />
      <h2 v-if="mode === 'manage'" class="text-highlighted text-sm font-medium">Media</h2>
      <UButton v-if="media.path" type="button" color="neutral" variant="ghost" size="sm" icon="i-hugeicons-arrow-up-01" :label="media.path" data-testid="media-up" @click="media.open(projectId, parent, library)" />
      <span class="flex-1" />
      <input v-if="mode === 'manage'" ref="fileInput" type="file" multiple class="hidden" :accept="accept" data-testid="media-upload-input" @change="uploadChosen">
      <UButton
        v-if="mode === 'manage'"
        type="button"
        color="neutral"
        variant="outline"
        size="sm"
        icon="i-hugeicons-cloud-upload"
        label="Upload"
        :loading="media.busy"
        :disabled="!branch"
        :title="branch ? 'Upload images to the library' : 'Start a change to upload files'"
        data-testid="media-upload"
        @click="fileInput?.click()"
      />
    </header>
    <UAlert v-if="media.loadError" role="alert" color="error" variant="subtle" icon="i-hugeicons-alert-circle" :description="media.loadError" data-testid="media-error" />
    <UEmpty v-if="empty" variant="naked" icon="i-hugeicons-image-01" :title="mode === 'pick' ? 'No images yet' : 'No files yet'" :description="mode === 'pick' ? 'Images in the media library show here.' : 'Upload images to reuse them in any entry.'" data-testid="media-empty" />
    <div v-else class="min-h-0 flex-1 overflow-y-auto">
      <ul class="grid grid-cols-[repeat(auto-fill,minmax(8rem,1fr))] gap-3 p-0.5">
        <li v-for="folder in media.folders" :key="folder.path">
          <button type="button" class="hover:bg-elevated flex aspect-square w-full flex-col items-center justify-center gap-2 rounded-md border border-default text-sm" data-testid="media-folder" :data-media-path="folder.path" @click="media.open(projectId, folder.path, library)">
            <UIcon name="i-hugeicons-folder-01" class="text-muted size-8" />
            <span class="w-full truncate px-2 text-center">{{ folder.name }}</span>
          </button>
        </li>
        <li v-for="file in shown" :key="file.path">
          <component
            :is="mode === 'pick' ? 'button' : 'div'"
            :type="mode === 'pick' ? 'button' : undefined"
            class="group relative flex w-full flex-col overflow-hidden rounded-md border text-left"
            :class="mode === 'pick' && selected === file.path ? 'border-primary ring-primary ring-2' : 'border-default'"
            data-testid="media-file"
            :data-media-name="file.name"
            :aria-pressed="mode === 'pick' ? selected === file.path : undefined"
            :title="file.name"
            @click="mode === 'pick' && emit('pick', file)"
          >
            <span class="bg-muted/40 flex aspect-square items-center justify-center">
              <img v-if="thumbnail(file)" :src="thumbnail(file)!" alt="" loading="lazy" class="size-full object-cover">
              <UIcon v-else name="i-hugeicons-file-01" class="text-muted size-8" />
            </span>
            <span class="truncate px-2 py-1.5 text-xs">{{ file.name }}</span>
            <UButton
              v-if="mode === 'manage'"
              type="button"
              color="neutral"
              variant="solid"
              size="xs"
              square
              icon="i-hugeicons-delete-02"
              class="absolute top-1.5 right-1.5 opacity-0 group-hover:opacity-100 focus-visible:opacity-100"
              :aria-label="`Delete ${file.name}`"
              :disabled="!branch || media.busy"
              :title="branch ? `Delete ${file.name}` : 'Start a change to delete files'"
              data-testid="media-delete"
              @click="deleting = file"
            />
          </component>
        </li>
      </ul>
      <div v-if="media.hasMore" class="flex justify-center py-3">
        <UButton type="button" color="neutral" variant="outline" size="sm" label="Show more" :loading="media.loading" data-testid="media-more" @click="media.more()" />
      </div>
    </div>
    <p v-if="!branch && mode === 'manage'" class="text-muted text-xs" data-testid="media-needs-change">Start a change to upload or delete files.</p>
    <UModal :ui="{ content: 'max-w-md' }" v-model:open="confirmOpen" title="Delete file?" :description="deleting ? `${deleting.name} is removed from the library on this change. Entries that use it will show a broken image.` : ''" :content="confirmContent">
      <template #footer>
        <div class="flex w-full justify-end gap-2">
          <UButton type="button" color="neutral" variant="outline" label="Cancel" data-testid="media-delete-cancel" @click="deleting = null" />
          <UButton type="button" color="error" label="Delete" :loading="media.busy" data-testid="media-delete-confirm" @click="confirmDelete" />
        </div>
      </template>
    </UModal>
  </section>
</template>

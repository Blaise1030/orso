import { defineStore } from "pinia";
import { computed, reactive, ref } from "vue";
import { useDaemon } from "@/infrastructure";
import type { MediaFile, MediaFolder } from "@/core/types";
import { errorMessage } from "@orso/utils";

/** The library a single-object `media` configures. */
export const DEFAULT_LIBRARY = "default";
/** Files per page in the library view and the picker. */
export const MEDIA_PAGE_SIZE = 60;
const NEEDS_CHANGE = "Start a change to upload or delete files.";
/** What one upload request may carry: the daemon takes 20 files and 60 MiB per request. */
const BATCH_FILES = 20;
const BATCH_BYTES = 50 * 1024 * 1024;
/** The daemon refuses a file over this, and with it the rest of its request. */
const MAX_FILE_BYTES = 10 * 1024 * 1024;

/**
 * `files` in order, split into requests the daemon accepts. A file over 10 MiB goes in a request
 * of its own, so its refusal doesn't take the others with it.
 */
export function uploadBatches(files: File[]): File[][] {
  const batches: File[][] = [];
  let batch: File[] = []; let bytes = 0;
  for (const file of files) {
    if (file.size > MAX_FILE_BYTES) { batches.push([file]); continue; }
    if (batch.length && (batch.length >= BATCH_FILES || bytes + file.size > BATCH_BYTES)) { batches.push(batch); batch = []; bytes = 0; }
    batch.push(file); bytes += file.size;
  }
  if (batch.length) batches.push(batch);
  return batches;
}

export type MediaFolderController = ReturnType<typeof createMediaFolderController>;

/** Listing state for one library folder; the Media page store is one instance, pickers use their own. */
export function createMediaFolderController(ephemeral = false) {
  const daemon = useDaemon();
  const projectId = ref("");
  const library = ref(DEFAULT_LIBRARY);
  const path = ref("");
  /** The library's folder in the project, for thumbnails from the project's files. */
  const input = ref("");
  const folders = ref<MediaFolder[]>([]);
  const files = ref<MediaFile[]>([]);
  const page = ref(0);
  const total = ref(0);
  const loading = ref(false);
  const busy = ref(false);
  const error = ref<string | null>(null);
  const hasMore = computed(() => files.value.length < total.value);
  let request = 0;

  async function load(next: number) {
    const version = ++request;
    loading.value = true; error.value = null;
    try {
      const listing = await daemon.api.listMedia(projectId.value, library.value, { path: path.value, page: next, perPage: MEDIA_PAGE_SIZE });
      if (version !== request) return;
      input.value = listing.input;
      folders.value = listing.folders;
      files.value = next === 1 ? listing.files : [...files.value, ...listing.files];
      page.value = next; total.value = listing.total;
    } catch (err) {
      if (version !== request) return;
      if (next === 1) { folders.value = []; files.value = []; total.value = 0; }
      error.value = errorMessage(err);
    } finally {
      if (version === request) loading.value = false;
    }
  }

  /** Show library `name`'s folder `folder` (library-relative; "" is the library itself) from page 1. */
  async function open(project: string, folder = "", name = DEFAULT_LIBRARY) {
    projectId.value = project; path.value = folder; library.value = name || DEFAULT_LIBRARY;
    await load(1);
  }
  async function more() { if (hasMore.value && !loading.value) await load(page.value + 1); }

  async function mutate(branch: string | null, run: (branch: string) => Promise<void>) {
    if (!branch) { error.value = NEEDS_CHANGE; return; }
    busy.value = true; error.value = null;
    try { await run(branch); } catch (err) { error.value = errorMessage(err); } finally { busy.value = false; }
  }
  /** Upload into the open folder; returns the files the daemon stored (after rename). */
  async function upload(chosen: File[], branch: string | null): Promise<MediaFile[]> {
    if (!chosen.length) return [];
    const uploaded: MediaFile[] = [];
    await mutate(branch, async b => {
      let failure: unknown = null;
      for (const batch of uploadBatches(chosen)) {
        try {
          const res = await daemon.api.uploadMedia(projectId.value, library.value, { branch: b, path: path.value, files: batch });
          uploaded.push(...(res.files ?? []));
        } catch (err) { failure ??= err; }
      }
      await load(1);
      if (failure) throw failure;
    });
    return uploaded;
  }
  async function remove(file: MediaFile, branch: string | null) {
    await mutate(branch, async b => {
      await daemon.api.deleteMedia(projectId.value, library.value, { branch: b, path: file.path });
      files.value = files.value.filter(f => f.path !== file.path);
      await load(1);
    });
  }

  const api = {
    projectId, library, path, input, folders, files, page, total, loading, busy, error, hasMore, open, more, upload, remove,
  };
  return ephemeral ? reactive(api) : api;
}

/**
 * The open media library folder: its subfolders and the files paged in so far. Uploads and deletes
 * go onto the active change; without one they are refused here, before the daemon is asked.
 */
export const useMediaLibraryStore = defineStore("mediaLibrary", () => createMediaFolderController());

/** Upload into a library folder without switching the sidebar's open library. */
export async function uploadMediaToLibrary(
  daemon: ReturnType<typeof useDaemon>,
  projectId: string,
  library: string,
  folderPath: string,
  chosen: File[],
  branch: string | null,
): Promise<{ files: MediaFile[]; error: string | null }> {
  if (!chosen.length) return { files: [], error: null };
  if (!branch) return { files: [], error: NEEDS_CHANGE };
  const uploaded: MediaFile[] = [];
  let failure: string | null = null;
  for (const batch of uploadBatches(chosen)) {
    try {
      const res = await daemon.api.uploadMedia(projectId, library, { branch, path: folderPath, files: batch });
      uploaded.push(...(res.files ?? []));
    } catch (err) {
      failure ??= errorMessage(err);
    }
  }
  return { files: uploaded, error: failure };
}

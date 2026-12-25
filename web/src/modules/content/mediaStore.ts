import { defineStore } from "pinia";
import { computed, ref } from "vue";
import { useDaemon } from "@/infrastructure";
import type { MediaFile, MediaFolder } from "@/core/types";
import { errorMessage } from "@orso/utils";
import { onDraft } from "@/modules/changes";

/** The library a single-object `media` configures. */
export const DEFAULT_LIBRARY = "default";
/** Files per page in the library view and the picker. */
export const MEDIA_PAGE_SIZE = 60;
/** What a draft an upload or delete starts on the Live site is called. */
const DRAFT_NAME = "Media";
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

/** Told how an upload or delete ended: the failure's message, or null. */
type Done = (error: string | null) => void;

/**
 * The open media library folder: its subfolders and the files paged in so far. Uploads and deletes
 * go onto the branch the caller names; one the Live site refuses starts a draft and lands there.
 */
export const useMediaLibraryStore = defineStore("mediaLibrary", () => {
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
  /**
   * The latest failure of a load, upload or delete, for callers that show it next to their own
   * input (a file field). The library panel reads `loadError` instead and toasts the upload or
   * delete it started, told by the `done` callback of that call.
   */
  const error = ref<string | null>(null);
  /** Why the folder could not be listed; the library panel shows it where the files would be. */
  const loadError = ref<string | null>(null);
  const hasMore = computed(() => files.value.length < total.value);
  let request = 0;

  async function load(next: number) {
    const version = ++request;
    loading.value = true; error.value = null; loadError.value = null;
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
      error.value = loadError.value = errorMessage(err);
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

  /** `done` is told how this call ended: the failure's message, or null when it went through. */
  async function mutate(run: () => Promise<void>, done?: Done) {
    busy.value = true; error.value = null;
    let failed: string | null = null;
    try { await run(); } catch (err) { failed = error.value = errorMessage(err); } finally { busy.value = false; }
    done?.(failed);
  }
  /**
   * Upload into the open folder on `branch`, in batches, then list the folder again. A
   * refused batch doesn't stop the others; the first refusal is shown.
   */
  /** Upload into the open folder; returns the files the daemon stored (after rename). */
  async function upload(chosen: File[], branch: string, done?: Done): Promise<MediaFile[]> {
    if (!chosen.length) return [];
    const uploaded: MediaFile[] = [];
    const project = projectId.value, lib = library.value, folder = path.value;
    await mutate(async () => {
      let failure: unknown = null;
      for (const batch of uploadBatches(chosen)) {
        try {
          const res = await onDraft(project, DRAFT_NAME, branch, b => daemon.api.uploadMedia(project, lib, { branch: b, path: folder, files: batch }));
          uploaded.push(...(res.files ?? []));
        } catch (err) { failure ??= err; }
      }
      await load(1);
      if (failure) throw failure;
    }, done);
    return uploaded;
  }
  /**
   * Delete `file` on `branch`, then list the folder again from its first page: pages
   * are offsets into the folder, so keeping later pages would skip a file.
   */
  async function remove(file: MediaFile, branch: string, done?: Done) {
    const project = projectId.value, lib = library.value;
    await mutate(async () => {
      await onDraft(project, DRAFT_NAME, branch, b => daemon.api.deleteMedia(project, lib, { branch: b, path: file.path }));
      files.value = files.value.filter(f => f.path !== file.path);
      await load(1);
    }, done);
  }

  return { projectId, library, path, input, folders, files, page, total, loading, busy, error, loadError, hasMore, open, more, upload, remove };
});

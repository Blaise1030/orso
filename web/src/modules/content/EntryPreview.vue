<script setup lang="ts">
import { computed, ref, watch } from "vue";
import UButton from "@nuxt/ui/components/Button.vue";
import { errorMessage } from "@orso/utils";
import { isCrossSite } from "@/core/config";
import { useDaemon } from "@/core/daemon";
import { previewHref } from "@/core/previewOrigin";

/**
 * The entry's live page, framed beside the markdown editor. The dev server serves the saved
 * file, so the frame reloads when `refreshKey` changes (the entry's hash after Save).
 */
const props = defineProps<{
  projectId: string;
  collection: string;
  entryId: string;
  /** The dev server can serve the page. */
  ready: boolean;
  /** The saved entry's hash. A new one reloads the frame. */
  refreshKey: string;
}>();

const daemon = useDaemon();
/** The preview origin's cookie is `SameSite=Lax`, so a cross-site frame never signs in. */
const crossSite = computed(() => isCrossSite(window.location.origin, daemon.config.value.origin));
const path = ref<string | null>(null);
const src = ref("");
const error = ref<string | null>(null);
const loading = ref(false);
const reloadNonce = ref(0);
let run = 0;

async function load() {
  const ticket = ++run;
  if (!props.ready || crossSite.value) {
    path.value = null;
    src.value = "";
    error.value = null;
    loading.value = false;
    return;
  }
  loading.value = true;
  error.value = null;
  try {
    const [resolved, access] = await Promise.all([
      daemon.api.resolveContentPreviewPath(props.projectId, props.collection, props.entryId),
      daemon.api.previewAccess(props.projectId),
    ]);
    if (ticket !== run) return;
    path.value = resolved.path;
    // The frame has no cookie for the preview origin yet: the first load carries its token.
    src.value = previewHref(access, daemon.config.value.origin, resolved.path, true);
  } catch (e) {
    if (ticket !== run) return;
    path.value = null;
    src.value = "";
    error.value = errorMessage(e);
  } finally {
    if (ticket === run) loading.value = false;
  }
}

function reload() {
  reloadNonce.value += 1;
  void load();
}

watch(
  () => [props.projectId, props.collection, props.entryId, props.ready, props.refreshKey, crossSite.value] as const,
  () => { void load(); },
  { immediate: true },
);
</script>

<template>
  <section
    class="border-default bg-background flex h-[70cqh] min-h-0 w-full shrink-0 flex-col overflow-hidden border-t @3xl:sticky @3xl:top-0 @3xl:h-[100cqh] @3xl:w-1/2 @3xl:self-start @3xl:border-t-0 @3xl:border-l"
    data-testid="content-preview"
  >
    <div class="border-default flex h-9 shrink-0 items-center gap-1 border-b px-2">
      <span class="text-muted min-w-0 flex-1 truncate px-1 font-mono text-xs" data-testid="content-preview-path">{{ path ?? "Preview" }}</span>
      <UButton
        type="button"
        color="neutral"
        variant="ghost"
        size="xs"
        square
        icon="i-hugeicons-reload"
        class="text-muted shrink-0"
        aria-label="Reload preview"
        data-testid="content-preview-reload"
        :disabled="!ready || crossSite"
        @click="reload"
      />
    </div>
    <div class="relative min-h-0 flex-1">
      <iframe
        v-if="src"
        :key="`${src}:${refreshKey}:${reloadNonce}`"
        :src="src"
        title="Page preview"
        class="absolute inset-0 size-full border-0 bg-white"
        data-testid="content-preview-frame"
      />
      <p v-else class="text-muted flex h-full items-center justify-center px-6 text-center text-sm" data-testid="content-preview-status">
        <span v-if="!ready">Start the preview to see this page.</span>
        <span v-else-if="crossSite">The preview is on a different site, so the browser won't sign it in inside this frame. Open preview loads it in a new tab.</span>
        <span v-else-if="error" class="text-error">{{ error }}</span>
        <span v-else>Opening preview…</span>
      </p>
    </div>
  </section>
</template>
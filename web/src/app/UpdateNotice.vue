<script setup lang="ts">
import UAlert from "@nuxt/ui/components/Alert.vue";
import UButton from "@nuxt/ui/components/Button.vue";
import UModal from "@nuxt/ui/components/Modal.vue";
import { ref, watch } from "vue";
import UpdateActions from "@/app/UpdateActions.vue";
import {
  desktopUpdate,
  dismissDesktopUpdate,
  focusWhereAsked,
  restartAnyway,
  restartWarning,
} from "@/app/desktopUpdateStore";

/** The last warning: its text stays while the dialog fades out. */
const warning = ref(restartWarning.value);
watch(restartWarning, (next) => next && (warning.value = next), { flush: "sync" });
</script>

<template>
  <UAlert
    v-if="desktopUpdate.state !== 'none' && !desktopUpdate.dismissed"
    color="neutral"
    variant="outline"
    icon="i-hugeicons-download-01"
    :title="desktopUpdate.state === 'ready' ? `Orso v${desktopUpdate.version} is ready` : 'Update available'"
    close
    class="bg-default fixed right-4 bottom-4 z-50 w-88 shadow-md"
    role="status"
    data-testid="update-notice"
  >
    <template #description>
      <p v-if="desktopUpdate.state === 'manual'">orso v{{ desktopUpdate.version }} is ready to download.</p>
      <UpdateActions class="mt-2" />
    </template>
    <template #close>
      <UButton
        color="neutral"
        variant="ghost"
        size="xs"
        icon="i-hugeicons-cancel-01"
        aria-label="Dismiss"
        data-testid="update-dismiss"
        @click="dismissDesktopUpdate()"
      />
    </template>
  </UAlert>
  <!-- Asked for by the button above and by the one in Settings → About. -->
  <UModal
    :open="restartWarning !== null"
    title="Restart to update?"
    :close="false"
    :content="{ onCloseAutoFocus: focusWhereAsked }"
    :ui="{ content: 'max-w-md', footer: 'justify-end' }"
    @update:open="(open) => !open && (restartWarning = null)"
  >
    <template #description>
      <span v-if="warning?.agent" class="block">An agent is still working. Restarting stops it.</span>
      <span v-if="warning?.unsaved" class="block">You have unsaved changes. Restarting discards them.</span>
    </template>
    <template #footer>
      <UButton color="neutral" variant="outline" label="Not now" @click="restartWarning = null" />
      <UButton label="Restart anyway" @click="restartAnyway()" />
    </template>
  </UModal>
</template>

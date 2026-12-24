<script setup lang="ts">
import UAlert from "@nuxt/ui/components/Alert.vue";
import UButton from "@nuxt/ui/components/Button.vue";
import UpdateActions from "@/app/UpdateActions.vue";
import { desktopUpdate, dismissDesktopUpdate } from "@/app/desktopUpdateStore";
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
</template>

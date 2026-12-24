<script setup lang="ts">
// The buttons for the Mac app's own update, in the corner notice and in Settings → About.
import UButton from "@nuxt/ui/components/Button.vue";
import { detectMacArch, downloadUrlForArch } from "@/app/desktopUpdateCheck";
import { desktopUpdate, restarting, restartToUpdate } from "@/app/desktopUpdateStore";

function download() {
  window.open(downloadUrlForArch(detectMacArch()), "_blank", "noopener,noreferrer");
}
</script>

<template>
  <div class="flex flex-wrap items-center gap-1.5 whitespace-nowrap">
    <template v-if="desktopUpdate.state === 'ready'">
      <UButton size="sm" :loading="restarting" data-testid="update-restart" @click="restartToUpdate()">
        Restart to update
      </UButton>
      <UButton
        v-if="desktopUpdate.notesUrl"
        size="sm"
        variant="link"
        :to="desktopUpdate.notesUrl"
        target="_blank"
        data-testid="update-notes"
      >
        What's new
      </UButton>
    </template>
    <UButton v-else size="sm" data-testid="update-download" @click="download">Download update</UButton>
  </div>
</template>

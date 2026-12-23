<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import UApp from "@nuxt/ui/components/App.vue";
import { RouterView, useRouter } from "vue-router";
import CommandPalette from "@/app/CommandPalette.vue";
import DaemonUnreachable from "@/app/DaemonUnreachable.vue";
import SetupCheck from "@/app/SetupCheck.vue";
import UpdateNotice from "@/app/UpdateNotice.vue";
import { startDesktopUpdateCheck } from "@/app/desktopUpdateStore";
import {
  SETUP_WAIT_MS,
  closeOnboarding,
  dismissSetup,
  onboardingOpen,
  setupDismissed,
  setupIncomplete,
} from "@/app/setup";
import UIcon from "@nuxt/ui/components/Icon.vue";
import { useToast } from "@nuxt/ui/composables/useToast";
import { useDaemon } from "@/core/daemon";
import { useActionHandler } from "@/lib/keybindingDispatch";
import { connectKeybindingOverrides } from "@/lib/keybindingOverrides";
import { connectTabOrder } from "@/lib/tabOrder";
import { connectFeatures } from "@/lib/features";
import type { SetupStatus } from "@/core/types";
import { useTheme } from "@/lib/theme";
import { installToast } from "@/lib/toast";
import { AssistantDialog } from "@/modules/assistant";
import { useProjectsStore } from "@/modules/projects";
import { ScreenshotHost } from "@/modules/preview";

const daemon = useDaemon();
const projects = useProjectsStore();
// Applies the light/dark class for the whole app (and keeps it in sync with the system).
useTheme();
installToast(useToast());

// Keep the offline screen up (with a spinner) while a manual retry is in flight, instead of
// flashing the app back in.
const retrying = ref(false);
const showOffline = computed(() => daemon.status.value === "unreachable" || retrying.value);
let updateCheckStarted = false;

watch(daemon.status, (s) => {
  if (s === "open" || s === "unreachable") retrying.value = false;
  // First successful connect (or a retry after the daemon was down): fetch the project list.
  if (s === "open" && !projects.loaded) void projects.load();
  if (s === "open" && !updateCheckStarted) {
    updateCheckStarted = true;
    void daemon.api.health().then(
      (h) => startDesktopUpdateCheck(h.version),
      () => {},
    );
  }
});

// First-run setup check: shown instead of the shell when something is missing and the user
// hasn't moved on. Until the first status arrives the shell waits (at most SETUP_WAIT_MS from
// load); a failed check, or an older daemon without the endpoint, opens the shell.
const setup = ref<SetupStatus | null>(null);
const setupSkipped = ref(setupDismissed());
const setupPending = ref(!setupSkipped.value);
const showSetup = computed(
  () =>
    // Opened from Settings → "Setup guide": shown whatever the status says.
    onboardingOpen.value || (!setupSkipped.value && !!setup.value && setupIncomplete(setup.value)),
);

const setupTimer = setupPending.value ? setTimeout(() => (setupPending.value = false), SETUP_WAIT_MS) : undefined;
let setupRequested = false;
watch(
  daemon.status,
  (s) => {
    if (s !== "open" || setupRequested || !setupPending.value) return;
    setupRequested = true;
    daemon.api
      .setupStatus()
      .then((v) => {
        if (!setupPending.value) return;
        setup.value = v;
        // Daemon-backed dismiss survives ephemeral 127.0.0.1 ports; localStorage may not.
        if (v.setupDismissed) {
          dismissSetup();
          setupSkipped.value = true;
        }
      }, () => {})
      .finally(() => {
        clearTimeout(setupTimer);
        setupPending.value = false;
      });
  },
  { immediate: true },
);

function continueFromSetup() {
  closeOnboarding();
  dismissSetup();
  setupSkipped.value = true;
  void daemon.api.dismissSetup().catch(() => {
    /* local dismiss still opens the shell this session */
  });
}

function retry() {
  retrying.value = true;
  daemon.retry();
}

function connect(link: string) {
  retrying.value = daemon.connectTo(link);
}

/**
 * The app menu's Projects and Settings…: the desktop shell turns them into `orso:open-projects` /
 * `orso:open-settings` events. Their keys (⇧⌘O, ⌘, by default) come from the keybinding registry,
 * not the menu, so a rebound key is never shadowed by a native accelerator.
 */
const router = useRouter();
function go(path: string) {
  if (router.currentRoute.value.path !== path) void router.push(path);
}
const openAppSettings = () => go("/settings");
const openProjects = () => go("/");
useActionHandler("settings", openAppSettings);
useActionHandler("projects", openProjects);

onMounted(() => {
  window.addEventListener("orso:open-settings", openAppSettings);
  window.addEventListener("orso:open-projects", openProjects);
  daemon.start();
  // The rail's tab order lives with the daemon; bring it into this (possibly fresh) origin.
  void connectTabOrder({ load: daemon.api.railOrder, save: daemon.api.saveRailOrder });
  // Likewise the keybinding overrides: a desktop relaunch starts with empty local storage.
  void connectKeybindingOverrides({ load: daemon.api.keybindings, save: daemon.api.saveKeybindings });
  // And the experimental features turned on (Plugins), so a hidden tab stays as chosen.
  void connectFeatures({ load: daemon.api.features, save: daemon.api.saveFeatures });
});
onBeforeUnmount(() => {
  window.removeEventListener("orso:open-settings", openAppSettings);
  window.removeEventListener("orso:open-projects", openProjects);
  clearTimeout(setupTimer);
  daemon.stop();
});
</script>

<template>
  <!-- Nuxt UI context: tooltips, overlays, portals and the toaster (default look, top centre). -->
  <UApp :toaster="{ position: 'top-center', progress: false }" :tooltip="{ delayDuration: 400, skipDelayDuration: 300 }">
    <DaemonUnreachable
      v-if="showOffline"
      class="bg-background text-foreground"
      :origin="daemon.config.value.origin"
      :reason="daemon.reason.value"
      :connecting="retrying"
      @retry="retry"
      @connect="connect"
    />
    <div
      v-else-if="setupPending"
      class="bg-canvas text-muted-foreground flex h-svh items-center justify-center gap-2 text-sm"
      role="status"
      aria-busy="true"
      data-testid="setup-pending"
    >
      <UIcon name="i-hugeicons-loading-03" class="size-4 animate-spin" />
      <span>Loading…</span>
    </div>
    <SetupCheck
      v-else-if="showSetup"
      class="bg-background text-foreground"
      :initial="setup ?? undefined"
      @continue="continueFromSetup"
    />
    <div v-else class="bg-canvas text-foreground h-svh overflow-hidden">
      <RouterView />
      <CommandPalette />
      <AssistantDialog />
      <!-- Answers an agent's `orso ctl screenshot` from whichever page is open. -->
      <ScreenshotHost />
      <UpdateNotice />
    </div>
  </UApp>
</template>

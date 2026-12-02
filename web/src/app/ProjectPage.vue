<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { toast } from "@/lib/toast";
import ProjectRail from "@/app/ProjectRail.vue";
import Shell from "@/app/Shell.vue";
import Workspace from "@/app/Workspace.vue";
import { useDaemon } from "@/core/daemon";
import UButton from "@nuxt/ui/components/Button.vue";
import UTooltip from "@nuxt/ui/components/Tooltip.vue";
import { report } from "@/modules/changes/getLatest";
import ChangesBranchPicker from "@/modules/changes/ChangesBranchPicker.vue";
import GetLatestButton from "@/modules/changes/GetLatestButton.vue";
import TaskActions from "@/modules/changes/TaskActions.vue";
import { useChangesStore } from "@/modules/changes/store";
import ProjectSetupPrompt from "@/modules/projects/ProjectSetupPrompt.vue";
import { useProjectsStore } from "@/modules/projects/store";
import AgentFloatingHost from "@/modules/chat/AgentFloatingHost.vue";
import AgentPanel from "@/modules/chat/AgentPanel.vue";
import { useAgentOutboxStore } from "@/modules/chat/outbox";
import { useChatPanelLayout } from "@/lib/chatPanelLayout";
import { projectTabFromRoute } from "@/router";

const props = defineProps<{ id: string }>();

const daemon = useDaemon();
const route = useRoute();
const router = useRouter();
const projects = useProjectsStore();
const changes = useChangesStore();
const outbox = useAgentOutboxStore();
const panelLayout = useChatPanelLayout();
const shell = ref<InstanceType<typeof Shell> | null>(null);
/** Mirrors the docked chat column, so the rail can hide and show it. */
const dockedChatOpen = ref(true);
const floatingHost = ref<InstanceType<typeof AgentFloatingHost> | null>(null);

const project = computed(() => projects.projects.find((p) => p.id === props.id) ?? null);
/** No `orso.json` yet — ask before writing one and starting the preview. */
const needsSetup = computed(() => project.value?.devserver === "needsSetup");
/** Something was sent to the agent from a tab that normally hides it. */
const chatRequested = ref(false);
const showChat = computed(() => {
  if (needsSetup.value) return false;
  const tab = projectTabFromRoute(route.name);
  return chatRequested.value || tab === "preview" || tab === "content" || tab === "design" || tab === "code";
});
const sidebarChat = computed(() => showChat.value && !panelLayout.floating.value);

watch(
  () => route.name,
  () => {
    chatRequested.value = false;
  },
);
watch(
  () => outbox.sent,
  async () => {
    chatRequested.value = true;
    await nextTick();
    if (panelLayout.floating.value) floatingHost.value?.expand();
    else shell.value?.openChat();
  },
);

watch(
  () => props.id,
  (id) => {
    void changes.load(id).then(() => changes.loadConflicts(id)).catch(() => undefined);
  },
  { immediate: true },
);
const offBlocked = daemon.on("checkpoint.blocked", (e) => {
  if (e.projectId !== props.id) return;
  toast.error(e.reason);
});
const offUpdated = daemon.on("changes.updated", (e) => {
  if (e.projectId !== props.id) return;
  if (e.error || !e.result) {
    toast.error(e.error ?? "Couldn't sync with the live site");
    return;
  }
  report(e.result);
  void changes.applyUpdate(props.id, e.result).catch(() => undefined);
});
const offSync = daemon.on("sync.changed", (e) => {
  void changes.onSyncChanged(props.id, e).catch(() => undefined);
});
const offTurn = daemon.on("chat.turn", (e) => {
  if (e.projectId !== props.id) return;
  void changes.followActive(props.id).catch(() => undefined);
});
onBeforeUnmount(() => {
  offBlocked();
  offUpdated();
  offSync();
  offTurn();
  changes.stopStatusPolling();
});

// An unknown id (a stale link, or a project deleted elsewhere) goes back to the project list.
watch(
  () => projects.loaded && !project.value,
  (missing) => {
    if (!missing) return;
    toast.error(`Project "${props.id}" was not found`);
    void router.replace("/");
  },
  { immediate: true },
);
</script>

<template>
  <Shell
    ref="shell"
    :class="changes.active ? 'shell-in-task' : undefined"
    :show-chat="sidebarChat"
        hide-top-bar
    @chat-open="dockedChatOpen = $event"
  >
    <template #rail>
      <ProjectRail v-if="project" :project-id="project.id">
        <template #start>
          <!-- One segmented control inside a task: the task picker, then pull the latest live site in. -->
          <div class="flex items-center" data-testid="task-picker-group">
            <ChangesBranchPicker
              :project-id="project.id"
              badge
              :button-class="changes.active ? 'h-7 max-w-48 rounded-e-none' : 'h-7 max-w-48'"
            />
            <GetLatestButton
              v-if="changes.active"
              :project-id="project.id"
              button-class="size-7 justify-center rounded-s-none -ms-px"
            />
          </div>
        </template>
        <template #footer="{ reviewing }">
          <!-- Reviewing keeps only app settings: task controls and the chat belong to your own work. -->
          <TaskActions v-if="!reviewing" :project-id="project.id" :repo="project.repo ?? null" />
          <UTooltip text="Settings" :content="{ side: 'bottom' }">
            <UButton
              color="neutral"
              variant="outline"
              square
              icon="i-hugeicons-settings-01"
              aria-label="Settings"
              to="/settings"
              data-testid="app-settings"
              :ui="{ base: 'size-7 justify-center rounded-md', leadingIcon: 'size-4' }"
            />
          </UTooltip>
          <UTooltip v-if="sidebarChat && !reviewing" :text="dockedChatOpen ? 'Hide chat' : 'Show chat'" :content="{ side: 'bottom' }">
            <UButton
              type="button"
              color="neutral"
              variant="outline"
              square
              icon="i-hugeicons-chat-bot"
              :aria-label="dockedChatOpen ? 'Hide chat' : 'Show chat'"
              :aria-pressed="dockedChatOpen"
              data-testid="chat-toggle"
              :ui="{ base: 'size-7 justify-center rounded-md', leadingIcon: 'size-4' }"
              @click="shell?.toggleChat()"
            />
          </UTooltip>
        </template>
      </ProjectRail>
    </template>
    <template #workspace>
      <ProjectSetupPrompt v-if="project && needsSetup" :project-id="project.id" />
      <Workspace v-else-if="project" :project="project" />
    </template>
    <template #chat>
      <AgentPanel
        v-if="project && !needsSetup"
        :key="project.id"
        :project-id="project.id"
      />
    </template>
    <template #floating-agent>
      <AgentFloatingHost
        v-if="project && !needsSetup && panelLayout.floating.value"
        ref="floatingHost"
        :key="`float-${project.id}`"
        :project-id="project.id"
      />
    </template>
  </Shell>
</template>

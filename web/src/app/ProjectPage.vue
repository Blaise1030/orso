<script setup lang="ts">
import CoachMarks, { type CoachStep } from "./CoachMarks.vue";
import { computed, nextTick, onBeforeUnmount, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { toast } from "@/lib/toast";
import ProjectRail from "@/app/ProjectRail.vue";
import Shell from "@/app/Shell.vue";
import Workspace from "@/app/Workspace.vue";
import { useDaemon } from "@/core/daemon";
import UButton from "@nuxt/ui/components/Button.vue";
import UTooltip from "@nuxt/ui/components/Tooltip.vue";
import { ChangesBranchPicker, GetLatestButton, NewChangeDialog, TaskActions, newTaskOpen, useChangesStore } from "@/modules/changes";
import { GitWaiting, ProjectSetupPrompt, useProjectsStore } from "@/modules/projects";
import { useAssistantStore } from "@/modules/assistant";
import { FeedbackButton } from "@/modules/settings";
import { AgentFloatingHost, AgentPanel, useAgentOutboxStore } from "@/modules/chat";
import { useChatPanelLayout } from "@/lib/chatPanelLayout";
import { bindingKbds } from "@/lib/keybindings";
import { useActionHandler } from "@/lib/keybindingDispatch";
import { projectTabFromRoute } from "@/router";

const props = defineProps<{ id: string }>();

const daemon = useDaemon();
const route = useRoute();
const router = useRouter();
const projects = useProjectsStore();
const changes = useChangesStore();
const outbox = useAgentOutboxStore();
const assistant = useAssistantStore();
// orso's own git may still be downloading (macOS): the runtime store says, and its events say when it's in.
if (!assistant.snapshot && !assistant.loading) void assistant.load();
/** The first runtime snapshot is on its way: whether git is ready isn't known yet. */
const gitUnknown = computed(() => !assistant.snapshot && assistant.loading);
const panelLayout = useChatPanelLayout();
const shell = ref<InstanceType<typeof Shell> | null>(null);
/** Mirrors the docked chat column, so the rail can hide and show it. */
const dockedChatOpen = ref(true);
const floatingHost = ref<InstanceType<typeof AgentFloatingHost> | null>(null);

const project = computed(() => projects.projects.find((p) => p.id === props.id) ?? null);
/** No `orso.json` yet — ask before writing one and starting the preview. */
const needsSetup = computed(() => project.value?.devserver === "needsSetup");
/** Reviews has its own page with no task controls or chat, as in the rail. */
const reviewing = computed(() => projectTabFromRoute(route.name) === "review");
/** Something was sent to the agent from a tab that normally hides it. */
const chatRequested = ref(false);
const showChat = computed(() => {
  if (needsSetup.value) return false;
  const tab = projectTabFromRoute(route.name);
  return chatRequested.value || tab === "preview" || tab === "content" || tab === "design" || tab === "code";
});
const sidebarChat = computed(() => showChat.value && !panelLayout.floating.value);

// The New task key works anywhere in a project, Reviews included, so the one dialog lives here.
// Until the project has loaded there is no dialog or chat on screen, so the keys wait for it.
useActionHandler("newTask", () => {
  if (project.value) newTaskOpen.value = true;
});
// The chat key does what the chat toggle or the floating button does, and only where one is on screen.
useActionHandler("chat", () => {
  if (!project.value || !showChat.value || reviewing.value) return;
  if (panelLayout.floating.value) floatingHost.value?.toggle();
  else shell.value?.toggleChat();
});

watch(
  () => route.name,
  () => {
    chatRequested.value = false;
  },
);
// One dialog serves every project, so it doesn't stay open over the next one.
watch(
  () => props.id,
  () => {
    newTaskOpen.value = false;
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

// The chat header's dock / pop-out buttons switch the layout: open the chat where it lands.
watch(
  () => panelLayout.floating.value,
  async (floating) => {
    await nextTick();
    if (floating) floatingHost.value?.expand();
    else shell.value?.openChat();
  },
);

function loadChanges(id: string) {
  void changes.load(id).then(() => {
    // The live branch (`main`, or e.g. `master` for such a clone) names the live site everywhere.
    void changes.refreshDefaultBranch(id);
    return changes.loadConflicts(id);
  }).catch(() => undefined);
}
watch(() => props.id, loadChanges, { immediate: true });
/**
 * GitHub's main comes in before the preview first opens (F1.1); any failure opens on local main,
 * quietly (F1.3). Switching projects pulls too, but keeps the mounted workspace.
 */
const pulling = ref(true);
let pullRun = 0;
function pullMain(id: string, hold: boolean) {
  const run = ++pullRun;
  if (hold) pulling.value = true;
  void daemon.api.pullMain(id).catch(() => undefined).finally(() => {
    if (run === pullRun) pulling.value = false;
  });
}
watch(() => props.id, (id, was) => pullMain(id, was === undefined), { immediate: true });
// Only the open project's files are watched (fs.change); idle projects cost the daemon nothing.
watch(() => props.id, (id) => daemon.watch(id), { immediate: true });
// Tasks couldn't load while git downloaded; they load as soon as it's ready, with no click.
watch(
  () => assistant.gitReady,
  (ready, was) => {
    if (ready && !was) {
      loadChanges(props.id);
      pullMain(props.id, true);
    }
  },
);
const offBlocked = daemon.on("checkpoint.blocked", (e) => {
  if (e.projectId !== props.id) return;
  toast.error(e.reason);
});
const offSync = daemon.on("sync.changed", (e) => {
  void changes.onSyncChanged(props.id, e).catch(() => undefined);
});
const offTurn = daemon.on("chat.turn", (e) => {
  if (e.projectId !== props.id) return;
  void changes.followActive(props.id).catch(() => undefined);
});
onBeforeUnmount(() => {
  newTaskOpen.value = false;
  offBlocked();
  offSync();
  offTurn();
  daemon.watch(null);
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

const TOUR: CoachStep[] = [
  {
    anchors: ['[data-testid="task-picker-group"]'],
    title: "Edits happen on a task",
    body: "The live site can't be edited directly. Start a task, or pick one here, and every save goes on it.",
  },
  {
    anchors: ['[data-testid="task-status-group"]', '[data-testid="task-actions"]', '[data-testid="header-new-task"]'],
    title: "Send it for review",
    body: "When the task looks right, send it from here. A teammate checks the preview and greenlights it, or sends it back with notes.",
  },
  {
    anchors: ['[data-testid="mode-switch"]'],
    title: "Review, then publish",
    body: "Tasks sent to you land in Review. Once a task is greenlit, publish it and it goes live. Your own tasks stay in My work.",
  },
];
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
          <!-- One segmented control: the task picker, then pull the latest live site in. -->
          <div class="flex min-w-0 items-center" data-testid="task-picker-group">
            <ChangesBranchPicker
              :project-id="project.id"
              badge
              :button-class="changes.syncsWithLive ? 'h-7 min-w-0 max-w-56 @max-xl/rail:max-w-32 rounded-e-none' : 'h-7 min-w-0 max-w-56 @max-xl/rail:max-w-32'"
            />
            <!-- On the live site too: it pulls GitHub's main into your copy. -->
            <GetLatestButton
              :project-id="project.id"
              button-class="size-7 shrink-0 justify-center rounded-s-none -ms-px"
            />
          </div>
        </template>
        <template #footer="{ reviewing, fold }">
          <!-- Task controls and the chat belong to your own work, so they step aside while reviewing. App settings live in the app menu (⌘,). -->
          <TaskActions v-if="!reviewing" :project-id="project.id" :repo="project.repo ?? null" :fold="fold" />
          <FeedbackButton />
          <UTooltip v-if="sidebarChat && !reviewing" :text="dockedChatOpen ? 'Hide chat' : 'Show chat'" :kbds="bindingKbds('chat')" :content="{ side: 'bottom' }">
            <UButton
              type="button"
              color="neutral"
              variant="ghost"
              square
              icon="i-hugeicons-chat-bot"
              :aria-label="dockedChatOpen ? 'Hide chat' : 'Show chat'"
              :aria-pressed="dockedChatOpen"
              data-testid="chat-toggle"
              :ui="{ base: 'size-7 justify-center rounded-full', leadingIcon: 'size-4.5' }"
              @click="shell?.toggleChat()"
            />
          </UTooltip>
        </template>
      </ProjectRail>
    </template>
    <template #workspace>
      <!-- First visit: three steps through the model (task → review → publish). -->
      <CoachMarks v-if="project && !needsSetup" :steps="TOUR" tour-id="modes" />
      <ProjectSetupPrompt v-if="project && needsSetup" class="pt-(--shell-top) pe-(--shell-chat)" :project-id="project.id" />
      <!-- orso's own git is still downloading: wait here, and open the project when it's in. -->
      <template v-else-if="project && gitUnknown" />
      <GitWaiting v-else-if="project && !assistant.gitReady" class="pt-(--shell-top) pe-(--shell-chat)" />
      <p v-else-if="project && pulling" role="status" class="sr-only">Getting the live site from GitHub…</p>
      <Workspace v-else-if="project" :project="project" />
      <NewChangeDialog v-if="project" v-model:open="newTaskOpen" :project-id="project.id" />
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

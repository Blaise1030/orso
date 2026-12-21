<script setup lang="ts">
import { computed, defineAsyncComponent, ref, watch } from "vue";
import type { Project } from "@/core/types";
import { useRouter } from "vue-router";
import { bindingKbds } from "@/lib/keybindings";
import { toast } from "@/lib/toast";
import type { DropdownMenuItem } from "@nuxt/ui";
import { TaskActionsView } from "@orso/ui";
import UButton from "@nuxt/ui/components/Button.vue";
import UDropdownMenu from "@nuxt/ui/components/DropdownMenu.vue";
import UIcon from "@nuxt/ui/components/Icon.vue";
import UTooltip from "@nuxt/ui/components/Tooltip.vue";
import type { ChecksState, PrState, PrStatus } from "@/core/types";
import { errorMessage } from "@orso/utils";
import { GIT_WAITING } from "@/core/api";
import { ApiError } from "@/infrastructure";
import { useAssistantStore } from "@/modules/assistant";
import { newTaskOpen } from "./newTask";
import ProtectionHint from "./ProtectionHint.vue";
import PrTitleSheet from "./PrTitleSheet.vue";
import { PR_STATE_LABEL } from "./prStatus";
import { useChangesStore } from "./store";
import { usePublish } from "./usePublish";
import { useBranchChangesStore } from "./branchChanges";

/**
 * The task's status and every action on it, laid out in the header (no popup): status,
 * links out, share, ask for a greenlight, publish. On the live site: New task. (Sync with
 * the live site sits beside the task picker.)
 */
const props = defineProps<{ projectId: string; repo: string | null; /** The rail is short of room: 1 icons only, 2 one menu. */ fold?: number }>();
const store = useChangesStore();
const assistant = useAssistantStore();

type StatusIcon = { name: string; class: string };
const CHECK_ICON: Record<Exclude<ChecksState, "none">, StatusIcon> = {
  pending: { name: "i-hugeicons-clock-01", class: "text-warning animate-pulse" },
  passing: { name: "i-hugeicons-checkmark-circle-02", class: "text-success" },
  failing: { name: "i-hugeicons-cancel-circle", class: "text-error" },
};
const STATE_ICON: Record<PrState, StatusIcon> = {
  draft: { name: "i-hugeicons-dashed-line-circle", class: "text-muted" },
  open: { name: "i-hugeicons-record", class: "text-info" },
  approved: { name: "i-hugeicons-checkmark-badge-01", class: "text-success" },
  changes_requested: { name: "i-hugeicons-arrow-turn-backward", class: "text-warning" },
  merged: { name: "i-hugeicons-checkmark-circle-02", class: "text-success" },
  closed: { name: "i-hugeicons-cancel-circle", class: "text-muted" },
};
function statusIcon(s: PrStatus | null): StatusIcon {
  if (!s) return STATE_ICON.draft;
  if (s.state === "merged" || s.state === "closed") return STATE_ICON[s.state];
  return s.checks === "none" ? STATE_ICON[s.state] : CHECK_ICON[s.checks];
}

const status = computed(() => store.status);
/** Draft until the task is shared; then the review state, with checks when there are any. */
const label = computed(() => (status.value ? PR_STATE_LABEL[status.value.state] : "Draft"));
/** Checks live in the menu, not the label: "Checks failing" and friends. */
const CHECKS_TEXT: Record<Exclude<ChecksState, "none">, string> = {
  pending: "Checks running",
  passing: "Checks passing",
  failing: "Checks failing",
};
const checks = computed(() => {
  const s = status.value;
  if (!s || s.checks === "none" || s.state === "merged" || s.state === "closed") return null;
  return { text: CHECKS_TEXT[s.checks], icon: CHECK_ICON[s.checks] };
});
const icon = computed(() => statusIcon(status.value));
const sentBack = computed(() =>
  status.value?.state === "changes_requested" && status.value.sentBack
    ? `Sent back by ${status.value.sentBack.reviewer}: ${status.value.sentBack.comment}`
    : undefined,
);

const webUrl = (url?: string | null) => (url && /^https?:\/\/./i.test(url) ? url : null);
const prHref = computed(() => webUrl(status.value?.url || store.prUrl));
const previewHref = computed(() => webUrl(status.value?.previewUrl));

/** Open links through `window.open` so the desktop shell's new-window handler gets them. */
function openUrl(href: string) {
  window.open(href, "_blank", "noopener,noreferrer");
}
/** The status menu: who sent it back, the deployed preview, the PR on GitHub, the review step, Publish. */
const statusItems = computed<DropdownMenuItem[][]>(() => {
  const groups: DropdownMenuItem[][] = [];
  // After the first share to an unprotected main: suggest branch protection, until dismissed.
  if (store.protectionHint) groups.push([{ type: "label", slot: "protection" as const }]);
  if (checks.value) groups.push([{ type: "label", slot: "checks" as const }]);
  if (sentBack.value) groups.push([{ type: "label", slot: "sent-back" as const }]);
  const links: DropdownMenuItem[] = [];
  if (previewHref.value) {
    const href = previewHref.value;
    links.push({ label: "Open deployed preview", icon: "i-hugeicons-globe-02", "data-testid": "preview-deploy-link", onSelect: () => openUrl(href) });
  } else if (prHref.value) {
    // GitHub only has a preview once the latest update deployed successfully.
    links.push({
      label: "Deployed preview not ready",
      description: status.value?.checks === "failing" ? "The latest deploy failed" : "Waiting for the latest deploy",
      icon: "i-hugeicons-globe-02",
      disabled: true,
      "data-testid": "preview-deploy-pending",
    });
  }
  if (prHref.value) {
    const href = prHref.value;
    links.push({ label: "View on GitHub", icon: "i-hugeicons-git-pull-request", "data-testid": "pr-link", onSelect: () => openUrl(href) });
  }
  if (links.length === 0) links.push({ label: "Share the preview to get links", disabled: true, "data-testid": "status-no-links" });
  groups.push(links);
  // Moving the draft on: send it for review until someone was asked (no way back: F8.4).
  if (props.repo && (!status.value || status.value.state === "draft")) {
    groups.push([{
      label: store.markingReady || store.sharing ? "Sending…" : "Send for review",
      icon: "i-hugeicons-checkmark-circle-02",
      disabled: store.markingReady || store.sharing || shareBlocked.value,
      "data-testid": "ready-for-review",
      onSelect: () => (needsTitle.value ? askTitle("review") : void onReady()),
    }]);
  }
  // Publish puts the task live: last, on its own.
  if (publishing.visible.value) {
    groups.push([{
      label: publishing.label.value,
      description: publishing.canMerge.value ? "Put this task on the live site" : publishing.disabledReason.value,
      icon: "i-hugeicons-rocket-01",
      // The spinner replaces the rocket while publishing, and the menu stays open to show it.
      loading: store.publishing,
      color: "primary",
      disabled: store.publishing || !publishing.canMerge.value,
      "data-testid": "publish-change",
      onSelect: (event: Event) => {
        if (needsTitle.value) return askTitle("publish");
        event.preventDefault();
        void publishing.publish();
      },
    }]);
  }
  return groups;
});

/** Nothing new to push once the branch tip is the PR head. */
const showShare = computed(() => !status.value?.upToDate);
// Loaded on use: @/modules/projects imports @/router, which this module must not load first
// (routerCycle.test.ts: the Changes tab would render blank).
const projectsModule = () => import("@/modules/projects");
const ConnectGithubDialog = defineAsyncComponent(() => projectsModule().then((m) => m.ConnectGithubDialog));
/**
 * Connect to GitHub, opened by Share or Publish before the site is on GitHub (spec F4): `retryRepo`
 * opens it at Retry for a linked site that was never uploaded. Connecting never shares by itself.
 */
const connect = ref<{ project: Project; retryRepo?: string } | null>(null);
async function openConnect() {
  const project = (await projectsModule()).useProjectsStore().projects.find((p) => p.id === props.projectId);
  if (project) connect.value = { project, retryRepo: props.repo ?? undefined };
}
const publishing = usePublish(() => props.projectId, () => props.repo, () => void openConnect());
/** GitHub opens no pull request for a task without edits, so the first share waits for one. */
const shareBlocked = computed(() => !store.prUrl && !store.hasEdits);
const shareLabel = computed(() => {
  if (store.prUrl) return store.sharing ? "Updating…" : "Update preview";
  return store.sharing ? "Sharing…" : "Share preview";
});
/** What the shared view shows for Share preview. */
const shareAction = computed(() => ({
  label: shareLabel.value,
  icon: store.prUrl ? "i-hugeicons-cloud-upload" : "i-hugeicons-share-08",
  tooltip: shareBlocked.value ? "Make an edit first: there's nothing in this task to share yet." : shareLabel.value,
  loading: store.sharing,
  disabled: shareBlocked.value,
}));
async function onShare() {
  const branch = store.active?.branch;
  if (!branch) return;
  if (!props.repo) return void openConnect();
  try {
    await store.share(props.projectId, branch);
  } catch (e) {
    if (e instanceof ApiError && e.reason === "needs_upload") void openConnect();
    else if (!store.needsSignIn) toast.error(errorMessage(e));
  }
}

async function onReady() {
  const branch = store.active?.branch;
  if (!branch) return;
  try {
    await store.markReady(props.projectId, branch);
  } catch (e) {
    if (!store.needsSignIn) toast.error(errorMessage(e));
  }
}

/**
 * No pull request yet: Send for review and Publish ask for its title first (F6.1).
 * shortcut: a shared draft whose pull request status is hidden (a teammate's push not combined
 * yet, or GitHub not answering) asks too; the daemon then keeps the existing pull request and its
 * title. Upgrade to a "shared" flag from the daemon if writers find that confusing.
 */
const needsTitle = computed(() => !store.prUrl && !status.value);
const titleFor = ref<"review" | "publish" | null>(null);
function askTitle(action: "review" | "publish") {
  titleFor.value = action;
}
async function onTitle(title: string) {
  const action = titleFor.value;
  titleFor.value = null;
  if (action === "publish") return publishing.publish(title);
  const branch = store.active?.branch;
  if (!branch) return;
  try {
    // A combine to finish first answers no pull request: it opens instead.
    // shortcut: the confirmed title and the review request are dropped then; the writer picks Send
    // for review again after the combine. Keep them pending on the store if writers trip on it.
    if (await store.share(props.projectId, branch, title)) await store.markReady(props.projectId, branch);
  } catch (e) {
    if (e instanceof ApiError && e.reason === "needs_upload") void openConnect();
    else if (!store.needsSignIn) toast.error(errorMessage(e));
  }
}


/** The task's line counts against the live site, beside its status; opens the Changes page. */
const router = useRouter();
const diff = useBranchChangesStore();
watch(
  [() => props.projectId, () => store.active?.branch],
  ([id, branch]) => { if (branch) void diff.load(id); },
  { immediate: true },
);
function openChanges() {
  // By route name, not changesPath: importing @/router here is a cycle that leaves the Changes route without a component.
  void router.push({ name: "project-changes", params: { id: props.projectId } });
}
</script>

<template>
  <template v-if="!store.active">
    <UTooltip text="New task" :kbds="bindingKbds('newTask')" :content="{ side: 'bottom' }">
      <UButton
        color="primary"
        size="sm"
        class="rounded-full px-3"
        icon="i-hugeicons-plus-sign"
        :label="assistant.gitReady ? 'New task' : GIT_WAITING"
        :disabled="!assistant.gitReady"
        data-testid="header-new-task"
        @click="newTaskOpen = true"
      />
    </UTooltip>
  </template>
  <TaskActionsView
    v-else
    :fold="fold"
    more-label="More task actions"
    :share="showShare ? shareAction : null"
    :changes="{
      label: 'Changes',
      added: diff.added,
      removed: diff.removed,
      tooltip: `${diff.files.length} ${diff.files.length === 1 ? 'file' : 'files'} changed from the live site`,
    }"
    @share="onShare"
    @changes="openChanges"
  >
    <template #status>
      <!-- Status is a button: its menu holds the links out, the review step and Publish. -->
      <!-- Non-modal: a modal menu locks <body>, which restyles the whole workspace behind it. -->
      <UDropdownMenu :items="statusItems" :modal="false" :content="{ align: 'end' }" :ui="{ content: 'min-w-60' }">
        <UButton
          color="neutral"
          variant="ghost"
          size="sm"
          trailing-icon="i-hugeicons-arrow-down-01"
          :ui="{ trailingIcon: 'size-3.5 text-dimmed' }"
          :aria-label="`Task status: ${label}`"
          class="relative"
          data-testid="task-status"
          :data-state="status?.state ?? 'unshared'"
        >
          <UIcon :name="icon.name" class="size-3.5 shrink-0" :class="icon.class" aria-hidden="true" />
          <!-- Icon-only in a tight rail; the button's aria-label keeps the status. -->
          <span class="text-xs whitespace-nowrap @max-lg/rail:hidden">{{ label }}</span>
          <span
            v-if="store.protectionHint"
            class="bg-warning ring-background absolute -top-0.5 -right-0.5 size-2 rounded-full ring-2"
            aria-hidden="true"
            data-testid="task-status-hint"
          />
        </UButton>
        <template #checks>
          <span v-if="checks" class="flex items-center gap-2 text-xs font-normal" data-testid="task-checks">
            <UIcon :name="checks.icon.name" class="size-3.5 shrink-0" :class="checks.icon.class" aria-hidden="true" />
            <span :class="status?.checks === 'failing' ? 'text-error' : 'text-muted'">{{ checks.text }}</span>
          </span>
        </template>
        <template #protection>
          <div class="max-w-72 font-normal" @click.stop @keydown.stop>
            <ProtectionHint :project-id="projectId" flow />
          </div>
        </template>
        <template #sent-back>
          <span class="text-default max-w-64 text-xs font-normal whitespace-pre-wrap" data-testid="task-sent-back">{{ sentBack }}</span>
        </template>
      </UDropdownMenu>
    </template>
    <template #end>
      <UButton
        v-if="store.needsSignIn"
        color="neutral"
        variant="ghost"
        size="sm"
        icon="i-hugeicons-login-03"
        label="Connect GitHub"
        data-testid="share-sign-in"
        :to="{ path: '/settings', query: { tab: 'github' } }"
      />
    </template>
  </TaskActionsView>
  <PrTitleSheet
    :open="titleFor !== null"
    :name="store.active?.title ?? ''"
    :action="titleFor === 'publish' ? 'Publish' : 'Send for review'"
    @update:open="(o: boolean) => !o && (titleFor = null)"
    @confirm="onTitle"
  />
  <ConnectGithubDialog
    v-if="connect"
    :open="true"
    :project="connect.project"
    :retry-repo="connect.retryRepo"
    @update:open="(o: boolean) => !o && (connect = null)"
  />
</template>

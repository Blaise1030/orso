<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { toast } from "@/lib/toast";
import type { CommandPaletteGroup, CommandPaletteItem } from "@nuxt/ui";
import UBadge from "@nuxt/ui/components/Badge.vue";
import UButton from "@nuxt/ui/components/Button.vue";
import UFieldGroup from "@nuxt/ui/components/FieldGroup.vue";
import UModal from "@nuxt/ui/components/Modal.vue";
import ChangeMenu from "./ChangeMenu.vue";
import { errorMessage } from "@orso/utils";
import { cn } from "@/lib/utils";
import ConfirmSwitchDialog from "./ConfirmSwitchDialog.vue";
import DeleteChangeDialog from "./DeleteChangeDialog.vue";
import RenameDraftDialog from "./RenameDraftDialog.vue";
import type { Change } from "@/core/types";
import type { TaskState } from "./prStatus";
import { isContentTask, useChangesStore } from "./store";
import { GIT_WAITING } from "@/core/api";
import { useAssistantStore } from "@/modules/assistant";

/**
 * `embedded` draws the change list in the page (rail panel) instead of a second popup.
 * `split` is the live-site control: New draft + a joined changes dropdown.
 */
const props = defineProps<{
  projectId: string;
  buttonClass?: string;
  embedded?: boolean;
  split?: boolean;
  /** Show LIVE / DRAFT inside the trigger in place of the branch icon. */
  badge?: boolean;
}>();
const store = useChangesStore();
const assistant = useAssistantStore();
/** New draft makes a branch, so it waits while orso's own git downloads. */
const newDraftLabel = computed(() => (assistant.gitReady ? "New draft" : GIT_WAITING));

/** Parent (ChangePanel) can bind this to swap the whole panel into the picker. */
const open = defineModel<boolean>("open", { default: false });
/** The change awaiting delete confirmation. */
const toDelete = ref<Change | null>(null);
/** The draft being renamed. */
const toRename = ref<Change | null>(null);

async function refresh() {
  try {
    await store.list(props.projectId);
  } catch (e) {
    toast.error(errorMessage(e));
  }
}
watch(open, (isOpen) => {
  if (isOpen) void refresh();
});

const triggerLabel = computed(() => store.active?.title ?? store.defaultBranch);

async function onSelect(branch: string) {
  if (store.active?.branch === branch) {
    open.value = false;
    return;
  }
  // The modal hides the page behind it, toasts included, so close it before the switch starts.
  open.value = false;
  try {
    await store.switchTo(props.projectId, branch);
  } catch (e) {
    toast.error(errorMessage(e));
  }
}

async function onLiveSite() {
  if (!store.active) {
    open.value = false;
    return;
  }
  open.value = false;
  try {
    await store.goLive(props.projectId);
  } catch (e) {
    toast.error(errorMessage(e));
  }
}

function onDelete(branch: string) {
  const change = store.items.find((c) => c.branch === branch);
  if (!change) return;
  open.value = false;
  toDelete.value = change;
}

function onRename(branch: string) {
  const change = store.items.find((c) => c.branch === branch);
  if (!change) return;
  open.value = false;
  toRename.value = change;
}

async function onNewDraft() {
  open.value = false;
  try {
    await store.newDraft();
  } catch (e) {
    toast.error(errorMessage(e));
  }
}

/** The list opens centred on the screen, like the app's command palette; keeps the testid the e2e specs drive. */
const modalUi = {
  overlay: "bg-transparent bg-[linear-gradient(to_bottom,var(--background),color-mix(in_oklab,var(--background)_75%,transparent)_50%,color-mix(in_oklab,var(--background)_60%,transparent))] backdrop-blur-xl place-items-start justify-items-center pt-[15vh] sm:pt-[15vh]",
  content: "sm:max-w-2xl bg-transparent ring-0 shadow-none",
  body: "p-0",
};

/** A row in the menu: Live site, an open change, or the list's loading/empty note. */
interface ChangeRow extends CommandPaletteItem {
  checked?: boolean;
  prState?: TaskState;
  /** Set on change rows (not Live site). */
  branch?: string;
  /** A `content/*` task that can be deleted; never a task picked up from another branch. */
  deletable?: boolean;
  /** A draft here: one only on GitHub is named by its pull request. */
  renamable?: boolean;
  /** A task PR whose branch isn't local yet: picking it fetches it; nothing to delete. */
  remote?: boolean;
}

const groups = computed<CommandPaletteGroup<ChangeRow>[]>(() => {
  const busy = store.creating || store.switching || store.cleaningUp || store.deleting !== null;
  const rows: ChangeRow[] = [
    {
      label: "Live site",
      suffix: store.defaultBranch,
      slot: "change",
      checked: !store.active,
      disabled: busy,
      "data-testid": "live-site",
      onSelect: () => void onLiveSite(),
    },
  ];
  // Already-listed tasks stay on screen while the list refreshes; "Loading…" only on the first load.
  const tasks: ChangeRow[] = [];
  if (store.items.length === 0) {
    tasks.push({ label: store.listing ? "Loading…" : "No open drafts", slot: "note", disabled: true });
  }
  const noAnswer: TaskState | undefined = { checking: "checking" as const, failed: "unknown" as const, answered: undefined }[store.pullsState];
  for (const c of store.items) {
    tasks.push({
      label: c.title,
      // The branch is searchable too (the palette searches suffixes).
      suffix: c.branch,
      slot: "change",
      checked: c.branch === store.active?.branch,
      // The active task's status is polled for the header; use it so the two never disagree.
      prState: (c.branch === store.active?.branch && store.status ? store.status.state : c.prState) ?? noAnswer,
      branch: c.branch,
      remote: c.remote === true,
      renamable: !c.remote,
      deletable: !c.remote && isContentTask(c.branch),
      disabled: busy,
      "data-testid": "change-item",
      "data-branch": c.branch,
      ...(c.remote ? { "data-remote": "true" } : {}),
      onSelect: () => void onSelect(c.branch),
    });
  }
  if (store.pullsState === "checking" && store.items.length) {
    tasks.push({ label: "Checking GitHub for shared drafts…", slot: "note", disabled: true });
  } else if (store.pullsState === "failed") {
    tasks.push({
      label: "Couldn't get shared drafts from GitHub. Try again",
      icon: "i-hugeicons-refresh",
      "data-testid": "changes-retry",
      onSelect: () => void refresh(),
    });
  }
  const groupsList: CommandPaletteGroup<ChangeRow>[] = [
    { id: "changes", items: rows },
    { id: "drafts", label: "Drafts", items: tasks },
  ];
  // Split mode puts New draft on the primary segment while closed; once the list is open, offer it first.
  if (!props.split || open.value) {
    groupsList.unshift({
      id: "actions",
      items: [{ label: newDraftLabel.value, icon: "i-hugeicons-plus-sign", disabled: !assistant.gitReady, "data-testid": "new-change", onSelect: () => void onNewDraft() }],
    });
  }
  return groupsList;
});
</script>

<template>
  <div v-if="embedded" class="flex min-w-0 flex-1 flex-col gap-1.5">
    <!-- Open list replaces the current-change row instead of expanding under it. -->
    <div v-if="!open" class="flex items-center gap-1.5">
      <UFieldGroup v-if="split" class="flex w-full min-w-0 flex-1 items-center" data-testid="changes-split">
        <UButton
          type="button"
          color="neutral"
          variant="outline"
          size="sm"
          icon="i-hugeicons-plus-sign"
          :label="newDraftLabel"
          :disabled="!assistant.gitReady"
          class="min-w-0 flex-1 justify-center"
          data-testid="new-change"
          @click="onNewDraft"
        />
        <UButton
          type="button"
          color="neutral"
          variant="outline"
          size="sm"
          icon="i-hugeicons-unfold-more"
          label="Drafts"
          class="min-w-0 flex-1 justify-center"
          :ui="{ leadingIcon: 'size-3.5 text-dimmed' }"
          :aria-expanded="false"
          aria-label="Open drafts"
          title="Drafts"
          data-testid="changes-menu"
          @click="open = true"
        />
      </UFieldGroup>
      <UButton
        v-else
        color="neutral"
        variant="outline"
        size="sm"
        icon="i-hugeicons-git-branch"
        trailing-icon="i-hugeicons-unfold-more"
        :class="cn('max-w-56', props.buttonClass)"
        :ui="{ leadingIcon: 'text-muted', trailingIcon: 'size-3.5 text-dimmed' }"
        :aria-expanded="false"
        data-testid="changes-menu"
        @click="open = true"
      >
        <span class="truncate" data-testid="active-change">{{ triggerLabel }}</span>
      </UButton>
      <slot name="aside" />
    </div>
    <div v-else data-testid="changes-menu-content">
      <ChangeMenu :groups="groups" @rename="onRename" @delete="onDelete" />
    </div>
  </div>
  <!-- In the header on the live site: the segmented control itself, with the list as its own dropdown. -->
  <div v-else-if="split" class="flex items-center">
    <UFieldGroup class="flex w-60 items-center" data-testid="changes-split">
      <UButton
        type="button"
        color="neutral"
        variant="outline"
        size="sm"
        icon="i-hugeicons-plus-sign"
        :label="newDraftLabel"
        :disabled="!assistant.gitReady"
        class="min-w-0 flex-1 justify-center"
        data-testid="new-change"
        @click="onNewDraft"
      />
      <UButton
        type="button"
        color="neutral"
        variant="outline"
        size="sm"
        icon="i-hugeicons-unfold-more"
        label="Drafts"
        class="min-w-0 flex-1 justify-center"
        :ui="{ leadingIcon: 'size-3.5 text-dimmed' }"
        :aria-expanded="open"
        aria-label="Open drafts"
        title="Drafts"
        data-testid="changes-menu"
        @click="open = true"
      />
    </UFieldGroup>
  </div>
  <!-- `trigger` replaces the button that opens the list; the consumer then sets `open`. -->
  <slot v-else name="trigger">
    <UButton
      color="neutral"
      variant="ghost"
      size="sm"
      :icon="badge ? undefined : 'i-hugeicons-git-branch'"
      trailing-icon="i-hugeicons-unfold-more"
      :class="cn('max-w-56', badge && 'ps-1.5', props.buttonClass)"
      :ui="{ leadingIcon: 'text-muted', trailingIcon: 'size-3.5 text-dimmed' }"
      data-testid="changes-menu"
      @click="open = true"
    >
      <template v-if="badge" #leading>
        <UBadge
          v-if="store.active"
          color="neutral"
          variant="subtle"
          size="sm"
          label="DRAFT"
          class="shrink-0 px-1.5 py-0 text-[10px] font-semibold tracking-wide"
          data-testid="working-on"
        />
        <span v-else class="bg-success size-1.5 shrink-0 rounded-full" data-testid="on-live"><span class="sr-only">Live</span></span>
      </template>
      <span class="truncate" data-testid="active-change">{{ triggerLabel }}</span>
    </UButton>
  </slot>

  <UModal
    v-if="!embedded"
    v-model:open="open"
    title="Drafts"
    description="Search and switch drafts"
    scrollable
    :ui="modalUi"
  >
    <template #content>
      <div data-testid="changes-menu-content">
        <ChangeMenu :groups="groups" @rename="onRename" @delete="onDelete" />
      </div>
    </template>
  </UModal>

  <ConfirmSwitchDialog />

  <RenameDraftDialog v-model:change="toRename" />

  <DeleteChangeDialog v-model:change="toDelete" :project-id="projectId" />
</template>

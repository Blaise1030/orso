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
import NewChangeDialog from "./NewChangeDialog.vue";
import ConfirmSwitchDialog from "./ConfirmSwitchDialog.vue";
import DeleteChangeDialog from "./DeleteChangeDialog.vue";
import type { Change, PrState } from "@/core/types";
import { isContentTask, useChangesStore } from "./store";
import { GIT_WAITING } from "@/core/api";
import { useAssistantStore } from "@/modules/assistant";

/**
 * `embedded` draws the change list in the page (rail panel) instead of a second popup.
 * `split` is the live-site control: New change + a joined changes dropdown.
 */
const props = defineProps<{
  projectId: string;
  buttonClass?: string;
  embedded?: boolean;
  split?: boolean;
  /** Show LIVE / TASK inside the trigger in place of the branch icon. */
  badge?: boolean;
}>();
const store = useChangesStore();
const assistant = useAssistantStore();
/** New task makes a branch, so it waits while orso's own git downloads. */
const newTaskLabel = computed(() => (assistant.gitReady ? "New task" : GIT_WAITING));

/** Parent (ChangePanel) can bind this to swap the whole panel into the picker. */
const open = defineModel<boolean>("open", { default: false });
const showNewChange = ref(false);
/** The change awaiting delete confirmation. */
const toDelete = ref<Change | null>(null);

watch(open, async (isOpen) => {
  if (!isOpen) return;
  try {
    await store.list(props.projectId);
  } catch (e) {
    toast.error(errorMessage(e));
  }
});

const triggerLabel = computed(() => store.active?.title ?? store.defaultBranch);

function formatEdited(ts?: number): string {
  if (ts == null) return "";
  const diffSec = Math.max(0, Math.floor(Date.now() / 1000 - ts));
  if (diffSec < 60) return "just now";
  if (diffSec < 3600) return `${Math.floor(diffSec / 60)}m ago`;
  if (diffSec < 86400) return `${Math.floor(diffSec / 3600)}h ago`;
  return `${Math.floor(diffSec / 86400)}d ago`;
}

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

function onNewChange() {
  open.value = false;
  showNewChange.value = true;
}

/** The list opens centred on the screen, like the app's command palette; keeps the testid the e2e specs drive. */
const modalUi = { content: "top-[15vh] translate-y-0 overflow-hidden sm:max-w-lg", body: "p-0" };

/** A row in the menu: Live site, an open change, or the list's loading/empty note. */
interface ChangeRow extends CommandPaletteItem {
  checked?: boolean;
  prState?: PrState;
  /** Set on change rows (not Live site). */
  branch?: string;
  /** A `content/*` task that can be deleted; never a task picked up from another branch. */
  deletable?: boolean;
  /** A task PR whose branch isn't local yet: picking it fetches it; nothing to delete. */
  remote?: boolean;
}

const groups = computed<CommandPaletteGroup<ChangeRow>[]>(() => {
  const busy = store.switching || store.cleaningUp || store.deleting !== null;
  const rows: ChangeRow[] = [
    {
      label: "Live site",
      description: store.defaultBranch,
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
    tasks.push({ label: store.listing ? "Loading…" : "No open tasks", slot: "note", disabled: true });
  }
  for (const c of store.items) {
    tasks.push({
      label: c.title,
      // The branch is searchable too, as before.
      description: `${c.branch}${c.lastEdited != null ? ` · ${formatEdited(c.lastEdited)}` : ""}`,
      slot: "change",
      checked: c.branch === store.active?.branch,
      // The active task's status is polled for the header; use it so the two never disagree.
      prState: (c.branch === store.active?.branch && store.status ? store.status.state : c.prState) ?? undefined,
      branch: c.branch,
      remote: c.remote === true,
      deletable: !c.remote && isContentTask(c.branch),
      disabled: busy,
      "data-testid": "change-item",
      "data-branch": c.branch,
      ...(c.remote ? { "data-remote": "true" } : {}),
      onSelect: () => void onSelect(c.branch),
    });
  }
  const groupsList: CommandPaletteGroup<ChangeRow>[] = [
    { id: "changes", items: rows },
    { id: "tasks", label: "Tasks", items: tasks },
  ];
  // Split mode puts New change on the primary segment while closed; once the list is open, offer it here.
  if (!props.split || open.value) {
    groupsList.push({
      id: "actions",
      items: [{ label: newTaskLabel.value, icon: "i-hugeicons-plus-sign", disabled: !assistant.gitReady, "data-testid": "new-change", onSelect: onNewChange }],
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
          :label="newTaskLabel"
          :disabled="!assistant.gitReady"
          class="min-w-0 flex-1 justify-center"
          data-testid="new-change"
          @click="showNewChange = true"
        />
        <UButton
          type="button"
          color="neutral"
          variant="outline"
          size="sm"
          icon="i-hugeicons-unfold-more"
          label="Tasks"
          class="min-w-0 flex-1 justify-center"
          :ui="{ leadingIcon: 'size-3.5 text-dimmed' }"
          :aria-expanded="false"
          aria-label="Open tasks"
          title="Tasks"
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
      <ChangeMenu :groups="groups" @delete="onDelete" />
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
        :label="newTaskLabel"
        :disabled="!assistant.gitReady"
        class="min-w-0 flex-1 justify-center"
        data-testid="new-change"
        @click="showNewChange = true"
      />
      <UButton
        type="button"
        color="neutral"
        variant="outline"
        size="sm"
        icon="i-hugeicons-unfold-more"
        label="Tasks"
        class="min-w-0 flex-1 justify-center"
        :ui="{ leadingIcon: 'size-3.5 text-dimmed' }"
        :aria-expanded="open"
        aria-label="Open tasks"
        title="Tasks"
        data-testid="changes-menu"
        @click="open = true"
      />
    </UFieldGroup>
  </div>
  <template v-else>
    <UButton
      color="neutral"
      variant="outline"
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
          :color="store.active ? 'neutral' : 'success'"
          variant="subtle"
          size="sm"
          :label="store.active ? 'TASK' : 'LIVE'"
          class="shrink-0 px-1.5 py-0 text-[10px] font-semibold tracking-wide @max-md/rail:hidden"
          :data-testid="store.active ? 'working-on' : 'on-live'"
        />
      </template>
      <span class="truncate" data-testid="active-change">{{ triggerLabel }}</span>
    </UButton>
  </template>

  <UModal
    v-if="!embedded"
    v-model:open="open"
    title="Tasks"
    description="Search and switch tasks"
    :ui="modalUi"
  >
    <template #content>
      <div data-testid="changes-menu-content">
        <ChangeMenu :groups="groups" @delete="onDelete" />
      </div>
    </template>
  </UModal>

  <NewChangeDialog v-model:open="showNewChange" :project-id="projectId" />

  <ConfirmSwitchDialog />

  <DeleteChangeDialog v-model:change="toDelete" :project-id="projectId" />
</template>

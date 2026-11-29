<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { toast } from "@/lib/toast";
import type { CommandPaletteGroup, CommandPaletteItem, PopoverProps } from "@nuxt/ui";
import UButton from "@nuxt/ui/components/Button.vue";
import UPopover from "@nuxt/ui/components/Popover.vue";
import ChangeMenu from "./ChangeMenu.vue";
import { errorMessage } from "@orso/utils";
import { cn } from "@/lib/utils";
import NewChangeDialog from "./NewChangeDialog.vue";
import ConfirmSwitchDialog from "./ConfirmSwitchDialog.vue";
import DeleteChangeDialog from "./DeleteChangeDialog.vue";
import type { Change, PrState } from "@/core/types";
import { useChangesStore } from "./store";

/** `embedded` draws the change list in the page, for the rail panel, instead of a second popup. */
const props = defineProps<{ projectId: string; buttonClass?: string; embedded?: boolean }>();
const store = useChangesStore();

const open = ref(false);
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

const triggerLabel = computed(() => store.active?.title ?? "main");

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
  try {
    await store.switchTo(props.projectId, branch);
    open.value = false;
  } catch (e) {
    toast.error(errorMessage(e));
  }
}

async function onLiveSite() {
  if (!store.active) {
    open.value = false;
    return;
  }
  try {
    await store.goLive(props.projectId);
    open.value = false;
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

/** Popover panel keeps the testid the e2e specs drive. */
const popoverContent = { align: "start", "data-testid": "changes-menu-content" } as PopoverProps["content"];

/** A row in the menu: Live site, an open change, or the list's loading/empty note. */
interface ChangeRow extends CommandPaletteItem {
  checked?: boolean;
  prState?: PrState;
  /** Set on change rows (not Live site), which can be deleted. */
  branch?: string;
}

const groups = computed<CommandPaletteGroup<ChangeRow>[]>(() => {
  const busy = store.switching || store.cleaningUp || store.deleting !== null;
  const rows: ChangeRow[] = [
    {
      label: "Live site",
      description: "main",
      slot: "change",
      checked: !store.active,
      disabled: busy,
      "data-testid": "live-site",
      onSelect: () => void onLiveSite(),
    },
  ];
  if (store.listing || store.items.length === 0) {
    rows.push({ label: store.listing ? "Loading…" : "No open changes", slot: "note", disabled: true });
  }
  for (const c of store.items) {
    rows.push({
      label: c.title,
      // The branch is searchable too, as before.
      description: `${c.branch}${c.lastEdited != null ? ` · ${formatEdited(c.lastEdited)}` : ""}`,
      slot: "change",
      checked: c.branch === store.active?.branch,
      prState: c.prState ?? undefined,
      branch: c.branch,
      disabled: busy,
      "data-testid": "change-item",
      "data-branch": c.branch,
      onSelect: () => void onSelect(c.branch),
    });
  }
  return [
    { id: "changes", items: rows },
    {
      id: "actions",
      items: [{ label: "New change", icon: "i-hugeicons-plus-sign", "data-testid": "new-change", onSelect: onNewChange }],
    },
  ];
});
</script>

<template>
  <div v-if="embedded" class="flex min-w-0 flex-1 flex-col gap-2">
    <div class="flex items-center gap-2">
      <UButton
        color="neutral"
        variant="outline"
        size="sm"
        icon="i-hugeicons-git-branch"
        trailing-icon="i-hugeicons-unfold-more"
        :class="cn('max-w-56', props.buttonClass)"
        :ui="{ leadingIcon: 'text-muted', trailingIcon: 'size-3.5 text-dimmed' }"
        :aria-expanded="open"
        data-testid="changes-menu"
        @click="open = !open"
      >
        <span class="truncate">{{ triggerLabel }}</span>
      </UButton>
      <slot name="aside" />
    </div>
    <div v-if="open" data-testid="changes-menu-content">
      <ChangeMenu :groups="groups" @delete="onDelete" />
    </div>
  </div>
  <UPopover v-else v-model:open="open" :content="popoverContent" :ui="{ content: 'w-72' }">
    <UButton
      color="neutral"
      variant="outline"
      size="sm"
      icon="i-hugeicons-git-branch"
      trailing-icon="i-hugeicons-unfold-more"
      :class="cn('max-w-56', props.buttonClass)"
      :ui="{ leadingIcon: 'text-muted', trailingIcon: 'size-3.5 text-dimmed' }"
      data-testid="changes-menu"
    >
      <span class="truncate">{{ triggerLabel }}</span>
    </UButton>

    <template #content>
      <ChangeMenu :groups="groups" @delete="onDelete" />
    </template>
  </UPopover>

  <NewChangeDialog v-model:open="showNewChange" :project-id="projectId" />

  <ConfirmSwitchDialog />

  <DeleteChangeDialog v-model:change="toDelete" :project-id="projectId" />
</template>

<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { hugeicon } from "@/lib/hugeicon";
import { bindingKbds } from "@/lib/keybindings";
import { useActionHandler } from "@/lib/keybindingDispatch";
import { toast } from "@/lib/toast";
import type { CommandPaletteGroup, CommandPaletteItem, InputProps } from "@nuxt/ui";
import UCommandPalette from "@nuxt/ui/components/CommandPalette.vue";
import UIcon from "@nuxt/ui/components/Icon.vue";
import UModal from "@nuxt/ui/components/Modal.vue";
import { errorMessage } from "@orso/utils";
import { useChangesStore } from "@/modules/changes";
import { openAssistantSetup } from "@/modules/assistant";
import { filterGroups, type PaletteGroup, type PaletteItem } from "./palette/filter";
import { usePaletteGroups } from "./palette/usePaletteGroups";

const GitBranch = hugeicon("i-hugeicons-git-branch");

const open = ref(false);
const query = ref("");
const page = ref<"root" | "changes">("root");
const changes = useChangesStore();

const { projectId, groups, load } = usePaletteGroups({
  showChanges() {
    page.value = "changes";
    query.value = "";
    if (projectId.value) changes.list(projectId.value).catch((e) => toast.error(errorMessage(e)));
  },
  newDraft() {
    changes.newDraft().catch((e) => toast.error(errorMessage(e)));
  },
  showAssistant() {
    openAssistantSetup();
  },
});

// The key comes from the keybinding registry (⌘K by default), caught before the editor or terminal.
useActionHandler("palette", () => {
  open.value = !open.value;
});

watch(open, (isOpen) => {
  if (isOpen) load();
  else {
    query.value = "";
    page.value = "root";
  }
});

const changeGroups = computed<PaletteGroup[]>(() => {
  const id = projectId.value;
  if (!id) return [];
  return [{
    heading: changes.listing ? "Drafts (loading…)" : "Drafts",
    items: changes.items.map((c) => ({
      id: `change:${c.branch}`,
      label: c.title,
      hint: c.branch,
      icon: GitBranch,
      checked: c.branch === changes.active?.branch,
      run: async () => {
        if (c.branch === changes.active?.branch) return;
        try {
          await changes.switchTo(id, c.branch);
        } catch (e) {
          toast.error(errorMessage(e));
        }
      },
    })),
  }];
});

const visible = computed(() => filterGroups(page.value === "changes" ? changeGroups.value : groups.value, query.value));

function pick(item: PaletteItem) {
  if (!item.stay) open.value = false;
  void item.run();
}

function onInputKeydown(e: KeyboardEvent) {
  if (e.key === "Backspace" && !query.value && page.value !== "root") page.value = "root";
}

/** Filtering stays ours (`filterGroups`), so Nuxt UI's fuzzy search is switched off per group. */
const paletteGroups = computed<CommandPaletteGroup[]>(() =>
  visible.value.map((group) => ({
    id: `${page.value}:${group.heading}`,
    label: group.heading,
    ignoreFilter: true,
    items: group.items.map<CommandPaletteItem>((item) => ({
      id: item.id,
      label: item.label,
      suffix: item.hint,
      icon: item.icon,
      checked: item.checked,
      // The key that runs the same thing, read from the registry so a rebound key shows here at once.
      kbds: item.action ? bindingKbds(item.action) : undefined,
      "data-testid": `command-${item.id}`,
      onSelect: () => pick(item),
    })),
  })),
);

// `input` is bound onto UInput, which passes non-prop attrs (the testid, the keydown listener)
// through to the <input> itself.
const inputProps = {
  "data-testid": "command-palette-input",
  onKeydown: onInputKeydown,
} as unknown as InputProps;
</script>

<template>
  <UModal
    v-model:open="open"
    title="Command palette"
    description="Search commands, content and files"
    scrollable
    :ui="{ overlay: 'bg-transparent bg-[linear-gradient(to_bottom,var(--background),color-mix(in_oklab,var(--background)_75%,transparent)_50%,color-mix(in_oklab,var(--background)_60%,transparent))] backdrop-blur-xl place-items-start justify-items-center pt-[15vh] sm:pt-[15vh]', content: 'sm:max-w-2xl bg-transparent ring-0 shadow-none' }"
  >
    <template #content>
      <UCommandPalette
        v-model:search-term="query"
        data-testid="command-palette"
        :groups="paletteGroups"
        :fuse="{ resultLimit: Infinity }"
        preserve-group-order
        :input="inputProps"
        :placeholder="page === 'changes' ? 'Switch to draft…' : 'Type a command or search…'"
        :ui="{ root: 'divide-y-0', input: '[&>input]:h-16 [&>input]:text-lg [&>input]:ps-11 [&_[data-slot=leadingIcon]]:size-6', viewport: 'divide-y-0', item: 'items-center px-2.5 py-2 gap-2.5 data-highlighted:not-data-disabled:before:bg-default/60 data-highlighted:not-data-disabled:before:shadow-xs dark:data-highlighted:not-data-disabled:before:bg-accented', itemLabelSuffix: 'text-xs text-muted', itemLeadingIcon: 'text-highlighted', itemTrailingIcon: 'text-highlighted', itemLabelBase: 'text-highlighted' }"
      >
        <template #empty>
          <p class="text-muted py-6 text-center text-sm">
            {{ page === "changes" && changes.listing ? "Loading…" : "No results found." }}
          </p>
        </template>
        <template #item-trailing="{ item }">
          <UIcon v-if="item.checked" name="i-hugeicons-tick-02" class="text-success size-4" />
        </template>
      </UCommandPalette>
    </template>
  </UModal>
</template>

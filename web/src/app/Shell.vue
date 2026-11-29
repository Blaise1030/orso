<script setup lang="ts">
import { computed, nextTick, ref, useSlots, watch } from "vue";
import type { SplitterItem } from "@nuxt/ui";
import UButton from "@nuxt/ui/components/Button.vue";
import USplitter from "@nuxt/ui/components/Splitter.vue";
import { isMacDesktop } from "@/lib/desktop";
import { cn } from "@/lib/utils";

const emit = defineEmits<{ chatOpen: [open: boolean] }>();

const props = withDefaults(
  defineProps<{
    showChat?: boolean;
    /** The chat floats over the page, so its column collapses (but stays mounted). */
    chatDetached?: boolean;
    hideTopBar?: boolean;
    /** Inset the page by the floating session bar (h-9) so the bar can sit on the window edge. */
    floatingAgentChrome?: boolean;
  }>(),
  { showChat: true, chatDetached: false, floatingAgentChrome: false },
);

// The traffic lights end ~80px from the window's left edge; the rail now sits inside the top
// bar at its left edge, so the padding clears them before the first rail button.
const slots = useSlots();
const hasRail = !!slots.rail;
const macDesktop = isMacDesktop();
/** Header gutter to the screen edge (`px-3`); workspace outlet uses `px-2`. */
const topBarPadding = !macDesktop ? "px-3" : "pr-3 pl-24 fullscreen:px-3";

// Panel ids and the auto-save id match the old resizable layout, so saved widths carry over.
const panels = computed<SplitterItem[]>(() => [
  {
    id: "workspace",
    slot: "workspace-panel",
    defaultSize: props.showChat ? 65 : 100,
    minSize: props.showChat ? 30 : 100,
    class: "min-w-0",
  },
  ...(props.showChat
    ? [{ id: "chat", slot: "chat-panel", defaultSize: 35, minSize: 22, collapsible: true, collapsedSize: 0, class: "min-w-0" }]
    : []),
]);

/** reka-ui's SplitterPanel instances, in `panels` order. */
interface PanelHandle {
  collapse: () => void;
  expand: () => void;
  getSize: () => number;
  resize: (size: number) => void;
}
const splitter = ref<{ panelsRef: PanelHandle[] } | null>(null);
const workspacePanel = computed(() => splitter.value?.panelsRef[0] ?? null);
const chatPanel = computed(() => (props.showChat ? splitter.value?.panelsRef[1] ?? null : null));
/** The workspace's split before a page without chat takes the full width. */
let workspaceSize = 65;
const chatOpen = ref(true);
watch(chatOpen, (open) => emit("chatOpen", open), { immediate: true });

// Pages without an agent drop the chat column; a saved 65/35 split would leave its space empty.
watch(
  () => props.showChat,
  (show, was) => {
    if (!workspacePanel.value) return;
    if (!show) {
      workspaceSize = workspacePanel.value.getSize();
      workspacePanel.value.resize(100);
    } else if (was === false) {
      void nextTick(() => workspacePanel.value?.resize(workspaceSize));
    }
  },
);
function onCollapse(index: number) {
  if (index === 1) chatOpen.value = false;
}
function onExpand(index: number) {
  if (index === 1) chatOpen.value = true;
}

function toggleChat() {
  if (chatOpen.value) chatPanel.value?.collapse();
  else chatPanel.value?.expand();
}

function openChat() {
  if (!props.chatDetached) chatPanel.value?.expand();
}
defineExpose({ openChat, toggleChat, chatOpen });

watch(
  () => props.chatDetached,
  (detached) => {
    if (detached) chatPanel.value?.collapse();
    else chatPanel.value?.expand();
  },
);
</script>

<template>
  <div class="flex h-full overflow-hidden">
    <div class="flex min-w-0 flex-1 flex-col overflow-hidden">
      <USplitter
        ref="splitter"
        :items="panels"
        auto-save-id="orso-shell"
        class="bg-background min-h-0 flex-1"
        :ui="{
          handle: [
            'flex w-px items-center justify-center bg-background after:absolute after:inset-y-0 after:left-1/2 after:w-2 after:-translate-x-1/2',
            chatDetached ? 'hidden' : '',
          ].join(' '),
        }"
        @collapse="onCollapse"
        @expand="onExpand"
      >
        <template #workspace-panel>
          <div class="bg-background flex h-full min-h-0 w-full flex-col overflow-hidden">
            <header
              v-if="!hideTopBar || hasRail"
              :class="['bg-background flex h-9 shrink-0 items-center gap-3 pt-0.5', topBarPadding]"
              :data-tauri-drag-region="macDesktop ? 'deep' : undefined"
              data-testid="top-bar"
            >
              <div :class="hideTopBar ? 'flex min-w-0 flex-1 items-center' : ''">
                <slot name="rail" />
              </div>
              <div v-if="!hideTopBar" class="flex min-w-0 flex-1 items-center gap-3">
                <slot name="menubar" />
              </div>
              <div v-if="!hideTopBar" class="flex shrink-0 items-center gap-3">
                <slot name="actions" />
                <UButton
                  v-if="showChat && !chatDetached"
                  type="button"
                  color="neutral"
                  variant="ghost"
                  icon="i-hugeicons-chat-bot"
                  :aria-label="chatOpen ? 'Hide chat' : 'Show chat'"
                  :aria-pressed="chatOpen"
                  data-testid="chat-toggle"
                  @click="toggleChat"
                />
              </div>
            </header>
            <div
              class="bg-background relative flex min-h-0 flex-1 flex-col overflow-hidden"
              data-testid="workspace-stack"
            >
              <div
                :class="cn('min-h-0 flex-1 overflow-hidden', props.floatingAgentChrome && 'pb-9')"
                data-testid="workspace-frame"
              >
                <slot name="workspace" />
              </div>
              <slot name="floating-agent" />
            </div>
          </div>
        </template>
        <template #resize-handle>
          <div
            class="bg-accented group-hover:bg-inverted/70 group-data-[resize-handle-state=drag]:bg-inverted z-10 h-8 w-1 shrink-0 rounded-full transition-colors"
            aria-hidden="true"
          />
        </template>
        <template #chat-panel>
          <div class="bg-background h-full min-h-0 w-full overflow-hidden">
            <slot name="chat" />
          </div>
        </template>
      </USplitter>
    </div>
  </div>
</template>

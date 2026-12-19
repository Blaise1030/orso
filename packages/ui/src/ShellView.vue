<script setup lang="ts">
import { computed, nextTick, ref, useSlots, watch } from "vue";
import UButton from "@nuxt/ui/components/Button.vue";
import USplitter from "@nuxt/ui/components/Splitter.vue";

/**
 * The project page's frame: a top bar (the rail), the workspace, and a resizable chat column that
 * can collapse. The app's `Shell` wraps it with its window chrome; the marketing site's editor demo
 * renders it with a placeholder for a workspace. Consumers must define the `bg-shell`, `bg-sidebar`
 * and `bg-background` utilities (the app's theme does; the site's `global.css` maps them to its tokens).
 */
const emit = defineEmits<{ chatOpen: [open: boolean] }>();

const props = withDefaults(
  defineProps<{
    showChat?: boolean;
    /** The chat floats over the page, so its column collapses (but stays mounted). */
    chatDetached?: boolean;
    hideTopBar?: boolean;
    /** Extra classes for the top bar, e.g. the app's room for the window's traffic lights. */
    topBarClass?: string;
    /** Value of `data-tauri-drag-region` on the top bar, when the window is dragged by it. */
    dragRegion?: string;
    /** Where the splitter remembers its widths. */
    autoSaveId?: string;
  }>(),
  { showChat: true, chatDetached: false, topBarClass: "px-3", autoSaveId: "orso-shell" },
);

const slots = useSlots();
const hasRail = !!slots.rail;

/** The splitter's panel list (the shape of Nuxt UI's `SplitterItem`). */
interface Panel {
  id: string;
  slot: string;
  defaultSize: number;
  minSize: number;
  class: string;
  collapsible?: boolean;
  collapsedSize?: number;
}
// Panel ids and the auto-save id match the old resizable layout, so saved widths carry over.
const panels = computed<Panel[]>(() => [
  {
    id: "workspace",
    slot: "workspace-panel",
    defaultSize: props.showChat ? 60 : 100,
    minSize: props.showChat ? 30 : 100,
    class: "min-w-0",
  },
  ...(props.showChat
    ? [{ id: "chat", slot: "chat-panel", defaultSize: 40, minSize: 22, collapsible: true, collapsedSize: 0, class: "min-w-0" }]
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

// Pages without an agent drop the chat column; a saved 60/40 split would leave its space empty.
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

/**
 * Showing or hiding the chat slides the column instead of jumping. The chat keeps its open width
 * while it moves, so its text doesn't rewrap every frame; dragging the handle is never animated.
 */
const root = ref<HTMLElement | null>(null);
const chatContent = ref<HTMLElement | null>(null);
const slideWidth = ref<number | null>(null);
let slideEnd: ReturnType<typeof setTimeout> | undefined;
function slide(run: () => void) {
  const width = root.value?.clientWidth ?? 0;
  if (!width || window.matchMedia?.("(prefers-reduced-motion: reduce)").matches) return run();
  const before = chatContent.value?.offsetWidth ?? 0;
  run();
  const after = ((chatPanel.value?.getSize() ?? 0) * width) / 100;
  slideWidth.value = Math.round(Math.max(before, after));
  clearTimeout(slideEnd);
  slideEnd = setTimeout(() => (slideWidth.value = null), 260);
}

function toggleChat() {
  slide(() => {
    if (chatOpen.value) chatPanel.value?.collapse();
    else chatPanel.value?.expand();
  });
}

function openChat() {
  if (!props.chatDetached) slide(() => chatPanel.value?.expand());
}
defineExpose({ openChat, toggleChat, chatOpen });

watch(
  () => props.chatDetached,
  (detached) => {
    slide(() => {
      if (detached) chatPanel.value?.collapse();
      else chatPanel.value?.expand();
    });
  },
);
</script>

<template>
  <div ref="root" class="app-shell flex h-full overflow-hidden" data-shell :data-sliding="slideWidth !== null || undefined">
    <div class="flex min-w-0 flex-1 flex-col overflow-hidden">
      <USplitter
        ref="splitter"
        :items="panels as never"
        :auto-save-id="autoSaveId"
        class="bg-shell min-h-0 flex-1"
        :ui="{
          handle: [
            'flex w-px items-center justify-center bg-shell after:absolute after:inset-y-0 after:left-1/2 after:w-2 after:-translate-x-1/2',
            chatDetached ? 'hidden' : '',
          ].join(' '),
        }"
        @collapse="onCollapse"
        @expand="onExpand"
      >
        <template #workspace-panel>
          <div class="bg-shell flex h-full min-h-0 w-full flex-col overflow-hidden">
            <header
              v-if="!hideTopBar || hasRail"
              :class="['bg-sidebar flex min-h-12 shrink-0 items-center gap-3 py-1.5', topBarClass]"
              :data-tauri-drag-region="dragRegion"
              data-shell-bar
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
              class="bg-shell relative flex min-h-0 flex-1 flex-col overflow-hidden"
              data-testid="workspace-stack"
            >
              <div
                class="min-h-0 flex-1 overflow-hidden"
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
          <div
            ref="chatContent"
            class="bg-background h-full min-h-0 w-full overflow-hidden"
            :style="slideWidth !== null ? { width: `${slideWidth}px`, minWidth: `${slideWidth}px` } : undefined"
            data-shell-chat
          >
            <slot name="chat" />
          </div>
        </template>
      </USplitter>
    </div>
  </div>
</template>

<style>
/* Only while the chat is shown or hidden from a button or shortcut, never while dragging. */
[data-shell][data-sliding] [data-panel] {
  transition: flex-grow 220ms var(--ease-out, cubic-bezier(0.23, 1, 0.32, 1));
}
</style>

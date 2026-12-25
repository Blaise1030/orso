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

/** The top bar floats over the workspace; pages clear it with `--shell-top` (its live height, taller when the rail wraps). */
const topBar = ref<HTMLElement | null>(null);
const topBarHeight = ref(0);
watch(topBar, (el, _, onCleanup) => {
  if (!el || typeof ResizeObserver === "undefined") return;
  const observer = new ResizeObserver(() => { topBarHeight.value = el.offsetHeight; });
  observer.observe(el);
  onCleanup(() => observer.disconnect());
});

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
const besideChat = computed(() => props.showChat && !props.chatDetached && chatOpen.value);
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
/** The docked chat's column width; the outlet under it keeps its content clear with `--shell-chat` (6px more, so the handle sits mid-gap). */
const chatWidth = ref(0);
watch(chatContent, (el, _, onCleanup) => {
  const panel = el?.parentElement;
  if (!panel || typeof ResizeObserver === "undefined") return void (chatWidth.value = 0);
  const observer = new ResizeObserver(() => { chatWidth.value = panel.offsetWidth; });
  observer.observe(panel);
  onCleanup(() => observer.disconnect());
});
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
  <!-- One surface: the outlet fills the window, and the top bar floats over it, with the chat docked down its side.
       The splitter above it only sizes the chat; it lets clicks through everywhere but its bar, chat and handle. -->
  <div
    ref="root"
    class="app-shell bg-shell relative flex h-full overflow-hidden"
    data-shell
    :data-sliding="slideWidth !== null || undefined"
    :style="{ '--shell-top': `${topBarHeight}px`, '--shell-chat': `${chatWidth}px` }"
  >
    <div class="absolute inset-0 flex min-h-0 flex-col overflow-hidden" data-testid="workspace-stack">
      <div class="min-h-0 flex-1 overflow-hidden" data-testid="workspace-frame">
        <slot name="workspace" />
      </div>
      <slot name="floating-agent" />
    </div>
    <div class="pointer-events-none relative flex min-w-0 flex-1 flex-col overflow-hidden">
      <USplitter
        ref="splitter"
        :items="panels as never"
        :auto-save-id="autoSaveId"
        class="min-h-0 flex-1"
        :ui="{
          handle: [
            'pointer-events-auto flex w-0 items-center justify-center after:absolute after:inset-y-0 after:left-1/2 after:w-2 after:-translate-x-1/2',
            chatDetached ? 'hidden' : '',
          ].join(' '),
        }"
        @collapse="onCollapse"
        @expand="onExpand"
      >
        <template #workspace-panel>
          <div class="relative h-full min-h-0 w-full">
            <!-- 44px, whatever the text size: the Mac window buttons are centred on that (wails/trafficlights_darwin.go). -->
            <header
              v-if="!hideTopBar || hasRail"
              ref="topBar"
              :class="['pointer-events-auto absolute inset-x-0 top-0 z-30 flex min-h-[44px] items-center gap-3 bg-bar py-1.5', topBarClass]"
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
            class="h-full min-h-0 w-full overflow-hidden"
            :style="slideWidth !== null ? { width: `${slideWidth}px`, minWidth: `${slideWidth}px` } : undefined"
            data-shell-chat
          >
            <div class="pointer-events-auto bg-bar h-full min-h-0 overflow-hidden">
              <slot name="chat" />
            </div>
          </div>
        </template>
      </USplitter>
    </div>
    <!-- The page's border and shadow. The page runs under the bar and the chat, so its frame is drawn over all three;
         beside the docked chat it turns the corner, and the clipped layer fills outside the curve with the bar's colour. -->
    <div v-if="!hideTopBar || hasRail" class="pointer-events-none absolute top-(--shell-top) right-(--shell-chat) bottom-0 left-0 z-30" aria-hidden="true">
      <div v-if="besideChat" class="absolute inset-0 overflow-hidden">
        <div class="h-full rounded-tr-lg shadow-[0_0_0_0.5rem_var(--bar)]" />
      </div>
      <div
        :class="['absolute inset-0 border-t border-default shadow-[0_0_0.25rem_rgb(0_0_0/0.04)] dark:shadow-[0_0_0.25rem_rgb(0_0_0/0.2)]', besideChat && 'rounded-tr-lg border-r']"
        data-shell-outline
      />
    </div>
  </div>
</template>

<style>
/* A frame keeps the pointer to itself, which would stop a resize as soon as the cursor crosses into the preview. */
[data-shell]:has([data-resize-handle-state="drag"]) iframe {
  pointer-events: none;
}
[data-shell]:has([data-resize-handle-state="drag"]) {
  -webkit-user-select: none;
  user-select: none;
}
/* Only while the chat is shown or hidden from a button or shortcut, never while dragging. */
[data-shell][data-sliding] [data-panel] {
  transition: flex-grow 220ms var(--ease-out, cubic-bezier(0.23, 1, 0.32, 1));
}
</style>

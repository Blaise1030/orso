<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from "vue";
import UButton from "@nuxt/ui/components/Button.vue";
import UIcon from "@nuxt/ui/components/Icon.vue";
import { useChatPanelLayout } from "@/lib/chatPanelLayout";
import { cn } from "@/lib/utils";
import AgentPanel from "./AgentPanel.vue";
import { FAB_MARGIN, nudge, place, readFab, writeFab, type FabPosition } from "./fabPosition";
import { useChatStore } from "./store";

/**
 * The floating assistant: a card over the workspace that is just the message box until it
 * is expanded into the whole chat. The bar on top of it expands it, drags it anywhere or docks it.
 */
const props = defineProps<{ projectId: string }>();
const store = useChatStore();
const panelLayout = useChatPanelLayout();

const host = ref<HTMLElement | null>(null);
const card = ref<HTMLElement | null>(null);
const expanded = ref(false);
const position = ref<FabPosition>(readFab());

const dragging = ref(false);
/** Where the pointer and the card were when the press began. */
let start: { px: number; py: number; id: number; card: DOMRect } | null = null;

const chats = computed(() => store.chats[props.projectId] ?? []);
/** What the arrow shows while the chat is minimized: work in flight, or a queue that needs you. */
const status = computed<"running" | "paused" | "idle">(() => {
  if (chats.value.some(c => c.running || store.isChatRunning(props.projectId, c.id))) return "running";
  if (chats.value.some(c => store.isQueuePaused(props.projectId, c.id) && store.queued[props.projectId]?.[c.id]?.length)) return "paused";
  return "idle";
});

const cardStyle = computed(() => {
  const at = position.value;
  const offset = (v: number) => `calc(${FAB_MARGIN}px + ${v} * (100% - ${2 * FAB_MARGIN}px))`;
  const shift = (v: number) => `${-v * 100}%`;
  const height = `min(640px, calc(100% - ${2 * FAB_MARGIN}px))`;
  return {
    left: offset(at.x),
    top: offset(at.y),
    translate: `${shift(at.x)} ${shift(at.y)}`,
    width: `min(380px, calc(100% - ${2 * FAB_MARGIN}px))`,
    maxHeight: height,
    ...(expanded.value && { height }),
  };
});

onMounted(() => { void store.load(props.projectId); });

/** Grow and shrink between the two sizes. By script: WebKit can't transition to and from an auto height. */
let resize: Animation | undefined;
watch(expanded, async () => {
  const el = card.value;
  if (!el?.animate || matchMedia("(prefers-reduced-motion: reduce)").matches) return;
  const from = el.offsetHeight; // Mid-animation this is where it has got to, so a quick second press carries on from there.
  resize?.cancel();
  await nextTick();
  resize = el.animate(
    { height: [`${from}px`, `${el.offsetHeight}px`] },
    { duration: 240, easing: "cubic-bezier(0.23, 1, 0.32, 1)" },
  );
  resize.finished?.catch(() => {}); // Cancelling rejects it; that is the quick second press above.
});

function expand() { expanded.value = true; }
function minimize() { expanded.value = false; }
/** Either way, typing carries on in the message box. */
async function toggle() {
  expanded.value = !expanded.value;
  await nextTick();
  card.value?.querySelector<HTMLElement>("[data-testid='chat-input']")?.focus();
}

function onPointerDown(e: PointerEvent) {
  if (e.button !== 0 || !card.value) return;
  start = { px: e.clientX, py: e.clientY, id: e.pointerId, card: card.value.getBoundingClientRect() };
  dragging.value = true;
  (e.currentTarget as HTMLElement).setPointerCapture?.(e.pointerId);
}
function onPointerMove(e: PointerEvent) {
  if (!start || e.pointerId !== start.id || !host.value) return;
  const { left, top, width, height } = start.card;
  position.value = place(
    { left: left + e.clientX - start.px, top: top + e.clientY - start.py, width, height },
    host.value.getBoundingClientRect(),
  );
}
function onPointerEnd(e: PointerEvent) {
  if (!start || e.pointerId !== start.id) return;
  start = null;
  dragging.value = false;
  writeFab(position.value);
}

/** Arrow keys move the card, for keyboard users. */
function onKeydown(e: KeyboardEvent) {
  const step = ({ ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] } as const)[e.key as "ArrowLeft"];
  if (!step) return;
  e.preventDefault();
  position.value = nudge(position.value, ...step);
  writeFab(position.value);
}

defineExpose({ expand, minimize, toggle, close: minimize });
</script>

<template>
  <div ref="host" data-testid="agent-floating-host" class="pointer-events-none absolute inset-0 z-40 overflow-hidden">
    <div
      ref="card"
      data-testid="agent-floating-panel"
      :data-expanded="expanded"
      :class="cn(
        'border-default bg-island pointer-events-auto absolute flex flex-col overflow-hidden rounded-xl border shadow-sm',
        !dragging && 'transition-[left,top,translate] duration-150 ease-out motion-reduce:transition-none',
      )"
      :style="cardStyle"
    >
      <!-- One bar for both sizes: expand or collapse, the drag handle, and docking. -->
      <div class="flex h-9 shrink-0 items-center gap-1 px-1.5">
        <UButton
          color="neutral"
          variant="ghost"
          size="sm"
          square
          :icon="expanded ? 'i-hugeicons-arrow-down-01' : 'i-hugeicons-arrow-up-01'"
          class="relative"
          data-testid="agent-expand"
          :data-status="status"
          :aria-expanded="expanded"
          :aria-label="expanded ? 'Collapse assistant' : status === 'running' ? 'Open assistant, working' : status === 'paused' ? 'Open assistant, queue paused' : 'Open assistant'"
          :title="expanded ? 'Collapse' : 'Expand'"
          @click="toggle"
        >
          <template v-if="!expanded && status !== 'idle'" #trailing>
            <span
              data-testid="agent-expand-status"
              :class="cn('absolute top-0.5 right-0.5 size-2 rounded-full', status === 'running' ? 'bg-primary animate-pulse' : 'bg-warning')"
              aria-hidden="true"
            />
          </template>
        </UButton>
        <button
          type="button"
          data-testid="agent-drag"
          aria-label="Move assistant: drag, or use the arrow keys"
          title="Drag to move"
          :class="cn(
            'group focus-visible:outline-primary flex h-full min-w-0 flex-1 touch-none items-center justify-center rounded-md select-none focus-visible:outline-2 focus-visible:-outline-offset-2',
            dragging ? 'cursor-grabbing' : 'cursor-grab',
          )"
          @pointerdown="onPointerDown"
          @pointermove="onPointerMove"
          @pointerup="onPointerEnd"
          @pointercancel="onPointerEnd"
          @keydown="onKeydown"
        >
          <UIcon name="i-hugeicons-drag-drop-horizontal" class="text-dimmed group-hover:text-default size-4 transition-colors" aria-hidden="true" />
        </button>
        <UButton
          color="neutral"
          variant="ghost"
          size="sm"
          square
          icon="i-hugeicons-sidebar-right"
          aria-label="Move chat to the sidebar"
          title="Move to sidebar"
          data-testid="agent-dock-sidebar"
          @click="panelLayout.set('sidebar')"
        />
      </div>
      <AgentPanel class="min-h-0 flex-1" :project-id="projectId" layout="floating" :collapsed="!expanded" @expand="expand" />
    </div>
  </div>
</template>

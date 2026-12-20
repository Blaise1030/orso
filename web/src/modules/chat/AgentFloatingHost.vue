<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useElementSize } from "@vueuse/core";
import UIcon from "@nuxt/ui/components/Icon.vue";
import { cn } from "@/lib/utils";
import AgentPanel from "./AgentPanel.vue";
import { FAB_SIZE, fabBox, panelBox, readFab, snap, writeFab, type FabPosition } from "./fabPosition";
import { useChatStore } from "./store";

/**
 * The floating assistant: a button on an edge of the workspace (drag it, it snaps to the nearest
 * edge) that opens the chat as a card beside it. Sessions are switched from the chat's header.
 */
const props = defineProps<{ projectId: string }>();
const store = useChatStore();

const host = ref<HTMLElement | null>(null);
const { width, height } = useElementSize(host);

const expanded = ref(false);
/** Keep the panel mounted after the first open so in-flight turns survive minimize. */
const mounted = ref(false);
const position = ref<FabPosition>(readFab());

/** While dragging, the button follows the pointer; it snaps to an edge on release. */
const drag = ref<{ x: number; y: number } | null>(null);
let start: { px: number; py: number; x: number; y: number; id: number } | null = null;
let moved = false;

const fab = computed(() => drag.value ?? fabBox(position.value, width.value, height.value));
const panel = computed(() => panelBox(position.value, width.value, height.value));

const chats = computed(() => store.chats[props.projectId] ?? []);
/** What the button shows while the panel is closed: work in flight, or a queue that needs you. */
const status = computed<"running" | "paused" | "idle">(() => {
  if (chats.value.some(c => c.running || store.isChatRunning(props.projectId, c.id))) return "running";
  if (chats.value.some(c => store.isQueuePaused(props.projectId, c.id) && store.queued[props.projectId]?.[c.id]?.length)) return "paused";
  return "idle";
});

onMounted(() => { void store.load(props.projectId); });

function expand() {
  let id = store.activeChatId(props.projectId);
  if (!id) id = store.newChat(props.projectId);
  store.setActive(props.projectId, id);
  mounted.value = true;
  expanded.value = true;
}
function minimize() { expanded.value = false; }
function toggle() { if (expanded.value) minimize(); else expand(); }

function onPointerDown(e: PointerEvent) {
  if (e.button !== 0) return;
  start = { px: e.clientX, py: e.clientY, x: fab.value.x, y: fab.value.y, id: e.pointerId };
  moved = false;
  (e.currentTarget as HTMLElement).setPointerCapture?.(e.pointerId);
}
function onPointerMove(e: PointerEvent) {
  if (!start || e.pointerId !== start.id) return;
  const dx = e.clientX - start.px;
  const dy = e.clientY - start.py;
  if (!moved && Math.hypot(dx, dy) < 4) return;
  moved = true;
  const max = (n: number) => Math.max(0, n - FAB_SIZE);
  drag.value = {
    x: Math.min(max(width.value), Math.max(0, start.x + dx)),
    y: Math.min(max(height.value), Math.max(0, start.y + dy)),
  };
}
function onPointerUp(e: PointerEvent) {
  if (!start || e.pointerId !== start.id) return;
  start = null;
  if (moved && drag.value) {
    position.value = snap(drag.value.x + FAB_SIZE / 2, drag.value.y + FAB_SIZE / 2, width.value, height.value);
    writeFab(position.value);
    drag.value = null;
  } else toggle();
}
function onPointerCancel() { start = null; drag.value = null; }

/** Arrow keys move the button to another edge, for keyboard users. */
function onKeydown(e: KeyboardEvent) {
  const edge = ({ ArrowLeft: "left", ArrowRight: "right", ArrowUp: "top", ArrowDown: "bottom" } as const)[e.key as "ArrowLeft"];
  if (!edge || !e.altKey) return;
  e.preventDefault();
  position.value = { edge, along: position.value.along };
  writeFab(position.value);
}

defineExpose({ expand, minimize, toggle, close: minimize });
</script>

<template>
  <div ref="host" data-testid="agent-floating-host" class="pointer-events-none absolute inset-0 z-40 overflow-hidden">
    <Transition
      enter-active-class="transition duration-150 ease-out"
      enter-from-class="scale-90 opacity-0"
      leave-active-class="transition duration-100 ease-out"
      leave-to-class="scale-90 opacity-0"
    >
      <div
        v-if="mounted"
        v-show="expanded"
        data-testid="agent-floating-panel"
        :data-edge="position.edge"
        class="border-default bg-background/90 backdrop-blur-xl pointer-events-auto absolute flex flex-col overflow-hidden rounded-xl border shadow-pill"
        :style="{
          left: `${panel.x}px`,
          top: `${panel.y}px`,
          width: `${panel.width}px`,
          height: `${panel.height}px`,
          transformOrigin: panel.origin,
        }"
      >
        <AgentPanel class="min-h-0 flex-1" :project-id="projectId" layout="floating" @minimize="minimize" @close="minimize" />
      </div>
    </Transition>

    <button
      type="button"
      data-testid="agent-fab"
      :data-edge="position.edge"
      :data-status="status"
      :aria-expanded="expanded"
      :aria-label="expanded ? 'Hide assistant' : status === 'running' ? 'Open assistant, working' : status === 'paused' ? 'Open assistant, queue paused' : 'Open assistant'"
      title="Assistant — drag to move it to another edge"
      :class="cn(
        'pointer-events-auto absolute flex touch-none items-center justify-center rounded-full ring-1 select-none',
        'top-0 left-0 bg-default text-muted ring-accented shadow-sm hover:bg-elevated hover:text-highlighted focus-visible:outline-primary focus-visible:outline-2 focus-visible:outline-offset-2',
        // Moves with `translate` (no layout per frame); hover grows it only with a real pointer.
        drag ? 'cursor-grabbing scale-105' : 'cursor-grab transition-[translate,scale] duration-200 ease-out [@media(hover:hover)]:hover:scale-105 active:scale-95',
      )"
      :style="{ translate: `${fab.x}px ${fab.y}px`, width: `${FAB_SIZE}px`, height: `${FAB_SIZE}px` }"
      @pointerdown="onPointerDown"
      @pointermove="onPointerMove"
      @pointerup="onPointerUp"
      @pointercancel="onPointerCancel"
      @keydown.enter.prevent="toggle"
      @keydown.space.prevent="toggle"
      @keydown="onKeydown"
    >
      <UIcon :name="expanded ? 'i-hugeicons-arrow-down-01' : 'i-hugeicons-chat-bot'" class="size-3.5" aria-hidden="true" />
      <span
        v-if="!expanded && status !== 'idle'"
        data-testid="agent-fab-status"
        :class="cn('ring-background absolute -top-0.5 -right-0.5 size-2.5 rounded-full ring-2', status === 'running' ? 'bg-primary animate-pulse' : 'bg-warning')"
        aria-hidden="true"
      />
    </button>
  </div>
</template>

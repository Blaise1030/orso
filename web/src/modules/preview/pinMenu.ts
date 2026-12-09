import { defineStore } from "pinia";
import { computed, ref } from "vue";
import { useDaemon } from "@/infrastructure";
import { errorMessage } from "@orso/utils";
import { useAgentOutboxStore, useChatStore } from "@/modules/chat";
import { useCommentsStore } from "./comments";
import { createPinClient, type CanvasPin } from "./pinClient";
import { sessionAvailable } from "./pinState";

/** The pin whose menu is open, and where in its frame the menu goes. */
export interface SelectedPin {
  projectId: string;
  number: number;
  device: CanvasPin["device"];
  /** The marker's centre, in the frame's own px. */
  cx: number;
  cy: number;
}

/**
 * Clicking a canvas pin: opens the chat it started and a small menu beside it. Also loads the
 * project's saved pins (so they are back after a reload) and deletes one.
 */
export const usePinMenuStore = defineStore("previewPinMenu", () => {
  const daemon = useDaemon();
  const chat = useChatStore();
  const outbox = useAgentOutboxStore();
  const comments = useCommentsStore();
  const client = createPinClient(() => daemon.config.value);

  const selected = ref<SelectedPin | null>(null);
  /** Why the last delete failed; the menu stays open and shows it. */
  const error = ref<string | null>(null);
  const deleting = ref(false);
  const resolving = ref(false);
  /**
   * "Show resolved" in the canvas toolbar. Plain state: it is not saved anywhere, so every app
   * start begins with resolved pins hidden.
   */
  const showResolved = ref(false);

  const pin = computed(() =>
    selected.value ? (comments.pins[selected.value.projectId] ?? []).find((p) => p.number === selected.value!.number) : undefined,
  );
  /** The selected pin's chat is no longer in the project's history. */
  const orphaned = computed(() => !!selected.value && !!pin.value && !sessionAvailable(pin.value, chat.chats[selected.value.projectId]));

  /** The project's saved pins, as the daemon has them. A failure keeps the pins already shown. */
  async function loadPins(projectId: string) {
    try {
      comments.pins = { ...comments.pins, [projectId]: await client.list(projectId) };
    } catch (e) {
      console.warn("loading the canvas pins failed", e);
    }
  }

  /**
   * A pin was clicked in its frame: select it and show its chat. A pin whose chat is gone from
   * history leaves the chat panel as it is, and the menu says so, rather than opening an empty chat.
   */
  async function openPin(projectId: string, number: number, at: { cx: number; cy: number }) {
    const target = (comments.pins[projectId] ?? []).find((p) => p.number === number);
    if (!target) return;
    error.value = null;
    selected.value = { projectId, number, device: target.device, cx: at.cx, cy: at.cy };
    // A pin not in the history we have may be a chat that started since it was loaded: look again before deciding.
    if (!sessionAvailable(target, chat.chats[projectId]) || !chat.chats[projectId]) await chat.load(projectId);
    if (selected.value?.number !== number || selected.value.projectId !== projectId) return;
    if (!sessionAvailable(target, chat.chats[projectId])) return;
    chat.setActive(projectId, target.sessionId);
    // Bring the chat column into view if it was hidden.
    outbox.sent++;
  }

  /** Turn "Show resolved" on or off. A menu open on a resolved pin closes when that pin leaves the canvas. */
  function setShowResolved(on: boolean) {
    showResolved.value = on;
    if (!on && pin.value?.resolved) {
      selected.value = null;
      error.value = null;
    }
  }

  function close() {
    if (deleting.value || resolving.value) return;
    selected.value = null;
    error.value = null;
  }

  /** Delete the selected pin. Its chat stays in history. */
  async function deletePin() {
    const current = selected.value;
    if (!current || deleting.value || resolving.value) return;
    deleting.value = true;
    error.value = null;
    try {
      await client.remove(current.projectId, current.number);
      comments.pins = {
        ...comments.pins,
        [current.projectId]: (comments.pins[current.projectId] ?? []).filter((p) => p.number !== current.number),
      };
      selected.value = null;
    } catch (e) {
      error.value = errorMessage(e);
    } finally {
      deleting.value = false;
    }
  }

  /** Resolve (or reopen) the selected pin and close its menu. Only the pin changes; its chat is not touched. */
  async function setResolved(resolved: boolean) {
    const current = selected.value;
    if (!current || resolving.value || deleting.value) return;
    resolving.value = true;
    error.value = null;
    try {
      const updated = await client.setResolved(current.projectId, current.number, resolved);
      comments.pins = {
        ...comments.pins,
        [current.projectId]: (comments.pins[current.projectId] ?? []).map((p) => (p.number === current.number ? { ...p, resolved: updated.resolved } : p)),
      };
      selected.value = null;
    } catch (e) {
      error.value = errorMessage(e);
    } finally {
      resolving.value = false;
    }
  }

  return {
    selected, pin, orphaned, error, deleting, resolving, showResolved,
    loadPins, openPin, close, deletePin, setShowResolved,
    resolvePin: () => setResolved(true),
    reopenPin: () => setResolved(false),
  };
});

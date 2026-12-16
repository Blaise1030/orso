import { defineStore } from "pinia";
import { computed, ref } from "vue";
import { useDaemon } from "@/infrastructure";
import { errorMessage } from "@orso/utils";
import type { Device } from "@/components/ui/browser-frame";
import { useAgentOutboxStore, useAgentProvidersStore, useChatStore } from "@/modules/chat";
import { commentKeyAction, type KeyInput } from "./commentKeys";
import { commentPrompt } from "./commentPrompt";
import { relativeFile, type PickedElement } from "./elementPicker";
import { dataUrlToBlob, type PickPoint } from "./frameBridge";
import { createPinClient, type CanvasPin } from "./pinClient";

/** The daemon refuses longer text (`wails/preview/http.go`); check first so no chat starts for a pin it would refuse. */
const NOTE_MAX_BYTES = 4000;
const PAGE_TEXT_MAX_BYTES = 4000;
/** The frames on the canvas board. */
const CANVAS_DEVICES: Device[] = ["desktop", "tablet", "mobile"];
const bytes = (text: string) => new TextEncoder().encode(text).length;

/** A source file the page named, kept only when it is a short path inside the project. */
function projectFile(file: string | undefined): string | undefined {
  if (!file || file.length > 1000 || file.startsWith("/") || file.includes("\\")) return undefined;
  return file.split("/").includes("..") ? undefined : file;
}

/** Where a comment-mode click landed: enough to open a composer there and, later, to save a pin. */
export interface CommentSpot {
  device: Device;
  /** The page the frame was showing. */
  path: string;
  element: PickedElement;
  point: PickPoint;
}

/** The open composer: the spot, what is typed so far, and the element's picture (a PNG data URL). */
export interface Composer extends CommentSpot {
  text: string;
  screenshot?: string;
  /** The chat session this comment started. Kept so a retry reuses it instead of starting another. */
  session?: string;
  /** The note exactly as it was sent to that session. Set once the first message went through; the text is read-only from then on. */
  sentNote?: string;
}

/**
 * The canvas comment tool: whether it is on, the composer, and the pins left this session.
 * Leaving a comment starts a chat session, sends it the first message, then saves the pin.
 */
export const useCommentsStore = defineStore("previewComments", () => {
  const daemon = useDaemon();
  const chat = useChatStore();
  const providers = useAgentProvidersStore();
  const outbox = useAgentOutboxStore();
  const client = createPinClient(() => daemon.config.value);

  const commenting = ref(false);
  const composer = ref<Composer | null>(null);
  const submitting = ref(false);
  /** Why the last submit failed; the composer stays open and shows it. */
  const error = ref<string | null>(null);
  /** Pins left this session, by project. */
  const pins = ref<Record<string, CanvasPin[]>>({});

  /** Why each canvas frame can't take comments right now (`null`: it can). The board reports it. */
  const frameReasons = ref<Partial<Record<Device, string | null>>>({});
  /**
   * Why the tool is disabled, or `null` when some frame can take a comment. The tool is on the
   * whole board: it is disabled only when every frame has a reason, and the frames that do have
   * one keep it to themselves (the board says so on each frame).
   */
  const disabledReason = computed<string | null>(() => {
    const reasons = CANVAS_DEVICES.map((d) => frameReasons.value[d]);
    if (!reasons.every((r): r is string => !!r)) return null;
    return [...new Set(reasons)].join(" · ");
  });

  function setFrameReasons(next: Partial<Record<Device, string | null>>) {
    frameReasons.value = { ...next };
    if (!disabledReason.value) return;
    // The last frame that could take a comment can't any more: the tool stops. A note being written
    // is kept, as Esc keeps it: it can still be sent or cancelled.
    if (composer.value?.text.trim()) commenting.value = false;
    else setCommenting(false);
  }

  function setCommenting(on: boolean) {
    if (on && disabledReason.value) return;
    commenting.value = on;
    // A comment being sent finishes and shows its result; the tool just stops taking clicks.
    if (!on && !submitting.value) {
      composer.value = null;
      error.value = null;
    }
  }

  /** A shortcut key: from this app's own window, or forwarded by a frame's bridge. */
  function handleKey(input: KeyInput) {
    const action = commentKeyAction(input);
    if (action === "on") setCommenting(true);
    else if (action === "off") {
      // Esc closes an empty composer along with the tool; one with text keeps it.
      if (composer.value?.text.trim()) return;
      setCommenting(false);
    }
  }

  /** The designer clicked a spot: open the composer there. Nothing is sent and no chat exists yet. */
  function open(spot: CommentSpot, screenshot?: string) {
    // A composer with text in it is not thrown away by a click elsewhere.
    if (composer.value?.text.trim() || submitting.value) return;
    error.value = null;
    composer.value = { ...spot, text: "", screenshot };
  }

  function setText(text: string) {
    // Once the note went to the agent, the text can't change: the pin keeps the note that was sent.
    if (composer.value && composer.value.sentNote === undefined) composer.value.text = text;
  }

  /** Esc or a click away: closes an empty composer. Returns whether it closed. */
  function dismiss(): boolean {
    if (!composer.value || composer.value.text.trim() || submitting.value) return false;
    composer.value = null;
    error.value = null;
    return true;
  }

  /** Close the composer whatever it holds (its Cancel button). */
  function discard() {
    if (submitting.value) return;
    composer.value = null;
    error.value = null;
  }

  /**
   * Submit the composer: start a chat session and send it the first message, then save the pin
   * with that session's id. If a step fails the composer stays open with its text and the error,
   * and no pin is left (a chat that was already started stays in history).
   *
   * A retry continues from the step that failed (F1.9): the composer remembers the session once it
   * exists (`session`) and the note once it was sent (`sentNote`), so a retry never starts a second
   * chat or sends the note twice.
   */
  async function submit(projectId: string): Promise<boolean> {
    const current = composer.value;
    const note = current?.text.trim();
    if (!current || !note || submitting.value) return false;
    submitting.value = true;
    error.value = null;
    try {
      if (bytes(note) > NOTE_MAX_BYTES) {
        throw new Error(`That comment is too long. Keep it under ${NOTE_MAX_BYTES} characters of text.`);
      }
      if (bytes(current.element.selector) > PAGE_TEXT_MAX_BYTES || bytes(current.path) > PAGE_TEXT_MAX_BYTES) {
        throw new Error("This element can't be pinned: its address is too long.");
      }
      const element: PickedElement = { ...current.element };
      element.file = projectFile(element.file && relativeFile(element.file, projectId));
      if (!element.file) delete element.file;
      // Only `line:col` is kept.
      if (!element.file || !/^\d{1,9}:\d{1,9}$/.test(element.loc ?? "")) delete element.loc;

      if (current.session === undefined) {
        if (!providers.providers.length) await providers.loadProviders();
        const provider = providers.preferred;
        if (!provider) throw new Error("Set up your assistant to start chatting");
        const pick = providers.modelPick(provider);
        const model = providers.models[provider]?.some((m) => m.id === pick) ? pick : null;
        current.session = (await daemon.api.createChat(projectId, provider, model)).id;
      }
      const sessionId = current.session;
      if (current.sentNote === undefined) {
        let screenshot: string | undefined;
        const blob = current.screenshot ? dataUrlToBlob(current.screenshot) : null;
        if (blob) {
          try {
            screenshot = await daemon.api.attachChatFile(projectId, blob);
          } catch (e) {
            // The comment is still useful without the picture.
            console.warn("comment screenshot failed", e);
          }
        }
        await daemon.api.sendChatMessage(
          projectId,
          sessionId,
          commentPrompt({ note, path: current.path, device: current.device, element, screenshot }),
        );
        current.sentNote = note;
      }
      // If the note was already sent, it stands: the pin is saved with that note even if the text
      // was edited since (the composer's text is read-only by then), and nothing is sent again.
      const savedNote = current.sentNote;
      const pin = await client.create(projectId, {
        path: current.path,
        device: current.device,
        selector: element.selector,
        ...(element.file && { file: element.file }),
        ...(element.loc && { loc: element.loc }),
        fx: current.point.fx,
        fy: current.point.fy,
        x: current.point.x,
        y: current.point.y,
        sessionId,
        note: savedNote,
      });
      pins.value = { ...pins.value, [projectId]: [...(pins.value[projectId] ?? []), pin] };
      // Show the new session. The one the designer was in is left as it is, and keeps running.
      chat.setActive(projectId, sessionId);
      void chat.load(projectId);
      // Bring the chat column into view if it was hidden.
      outbox.sent++;
      composer.value = null;
      commenting.value = false;
      return true;
    } catch (e) {
      error.value = errorMessage(e);
      return false;
    } finally {
      submitting.value = false;
    }
  }

  return { commenting, composer, submitting, error, pins, disabledReason, setFrameReasons, setCommenting, handleKey, open, setText, dismiss, discard, submit };
});

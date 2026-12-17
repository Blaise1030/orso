import type { UiChunk } from "@/core/types";

export interface StreamBatchOptions {
  /** Hand the folded transcript to Vue. Called at most once per frame. */
  publish: () => void;
  /** Chunks that must render now, not at the next frame. Defaults to turn/permission/error ends. */
  isTerminal?: (chunk: UiChunk) => boolean;
  /** A throwing publish is reported here, never thrown back into the stream. */
  onError?: (e: unknown) => void;
  raf?: (fn: FrameRequestCallback) => number;
  caf?: (id: number) => void;
  setTimer?: (fn: () => void, ms: number) => unknown;
  clearTimer?: (id: unknown) => void;
}

export interface StreamBatch {
  /** Note a folded chunk; publishes at the next frame, or now for a terminal chunk. */
  schedule(chunk: UiChunk): void;
  /** Publish pending work now; a no-op when nothing is pending. */
  flush(): void;
  /** Drop pending work without publishing (stream closed/unmounted). */
  cancel(): void;
}

const TERMINAL = new Set(["turn_end", "permission", "question", "error"]);
/** A throttled rAF (background tab) must not hold text hostage longer than this. */
const FALLBACK_MS = 50;

export function createStreamBatch(opts: StreamBatchOptions): StreamBatch {
  const raf = opts.raf ?? ((fn: FrameRequestCallback) => requestAnimationFrame(fn));
  const caf = opts.caf ?? ((id: number) => cancelAnimationFrame(id));
  const setTimer = opts.setTimer ?? ((fn: () => void, ms: number) => setTimeout(fn, ms));
  const clearTimer = opts.clearTimer ?? ((id: unknown) => clearTimeout(id as ReturnType<typeof setTimeout>));
  const isTerminal = opts.isTerminal ?? ((chunk: UiChunk) => TERMINAL.has(chunk.type));

  let dirty = false;
  let frameId: number | null = null;
  let timerId: unknown = null;

  function disarm() {
    if (frameId !== null) { caf(frameId); frameId = null; }
    if (timerId !== null) { clearTimer(timerId); timerId = null; }
  }

  function flush() {
    if (!dirty) return;
    dirty = false;
    disarm();
    try {
      opts.publish();
    } catch (e) {
      // A failed render must not break the stream or skip terminal-chunk handling.
      opts.onError?.(e);
    }
  }

  return {
    schedule(chunk) {
      if (isTerminal(chunk)) { dirty = true; flush(); return; }
      dirty = true;
      if (frameId === null) frameId = raf(() => { frameId = null; flush(); });
      if (timerId === null) timerId = setTimer(() => { timerId = null; flush(); }, FALLBACK_MS);
    },
    flush,
    cancel() { dirty = false; disarm(); },
  };
}

import type { DaemonConfig } from "@/core/config";
import type { UiChunk } from "@/core/types";

/** `GET /api/chat/{project}/{chat}/stream` — the same token convention as `/ws/events`. */
export function buildChatStreamUrl(
  config: DaemonConfig,
  projectId: string,
  chatId: string,
  after?: number,
): string {
  const url = new URL(
    `/api/chat/${encodeURIComponent(projectId)}/${encodeURIComponent(chatId)}/stream`,
    config.origin,
  );
  if (config.token) url.searchParams.set("t", config.token);
  if (after !== undefined && after > 0) url.searchParams.set("after", String(after));
  return url.toString();
}

/** The subset of `EventSource` we use (so tests can inject a fake). */
export interface ChatStreamSource {
  onopen: ((ev: unknown) => void) | null;
  onmessage: ((ev: { data: unknown }) => void) | null;
  onerror: ((ev: unknown) => void) | null;
  close(): void;
}
export type ChatStreamFactory = (url: string) => ChatStreamSource;

export interface ChatStreamOptions {
  /**
   * Evaluated on connect, so origin/token/`after` changes are picked up.
   * `applied` is how many chunks this stream has already delivered.
   */
  url: (applied: number) => string;
  /**
   * How many chunks are already on screen before connect (passed as `after=`
   * and used as the starting applied count).
   */
  initialApplied?: () => number;
  onChunk?: (chunk: UiChunk) => void;
  onError?: () => void;
  createSource?: ChatStreamFactory;
}

export interface ChatStream {
  /** Attach the source. `false` when the browser has no `EventSource` (or one could not be made). */
  connect(): boolean;
  close(): void;
}

/** One SSE frame's JSON payload, or `null` for anything that is not a chunk. */
export function decodeChunk(raw: unknown): UiChunk | null {
  if (typeof raw !== "string") return null;
  let value: unknown;
  try {
    value = JSON.parse(raw);
  } catch {
    return null;
  }
  if (typeof value !== "object" || value === null || Array.isArray(value)) return null;
  const type = (value as Record<string, unknown>).type;
  if (typeof type !== "string") return null;
  return value as UiChunk;
}

export function createChatStream(opts: ChatStreamOptions): ChatStream {
  const createSource: ChatStreamFactory =
    opts.createSource ?? ((url) => new EventSource(url) as unknown as ChatStreamSource);
  let source: ChatStreamSource | null = null;
  let opened = false;
  let applied = opts.initialApplied?.() ?? 0;
  /** EventSource retried the previous URL; replace it with `after=applied`. */
  let replaceStaleUrl = false;

  function detach(s: ChatStreamSource) {
    s.onopen = s.onmessage = s.onerror = null;
  }

  function connect(): boolean {
    if (source) return true;
    let s: ChatStreamSource;
    try {
      s = createSource(opts.url(applied));
    } catch {
      return false;
    }
    source = s;
    s.onopen = () => {
      if (source !== s) return;
      if (replaceStaleUrl) {
        replaceStaleUrl = false;
        detach(s);
        s.close();
        if (source === s) source = null;
        connect();
        return;
      }
      opened = true;
    };
    s.onmessage = (ev) => {
      if (source !== s) return;
      const chunk = decodeChunk(ev.data);
      if (!chunk) return;
      applied += 1;
      opts.onChunk?.(chunk);
    };
    s.onerror = () => {
      if (source !== s) return;
      replaceStaleUrl = true;
      opts.onError?.();
    };
    return true;
  }

  return {
    connect,
    close() {
      if (!source) return;
      detach(source);
      source.close();
      source = null;
    },
  };
}

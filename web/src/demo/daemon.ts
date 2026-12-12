import type { DaemonEvent, UiChunk } from "@/core/types";
import { bindAgent } from "./agent";
import { route } from "./fixtures";

/** Where the fake daemon "lives": a path prefix on the page's own origin, so no CORS or tokens. */
const isDaemonPath = (path: string) => path.startsWith("/api/") || path.startsWith("/ws");

const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

async function readBody(init?: RequestInit): Promise<unknown> {
  if (typeof init?.body !== "string") return undefined;
  try {
    return JSON.parse(init.body);
  } catch {
    return undefined;
  }
}

/** Events the fake daemon pushes to the app's event socket. */
const subscribers = new Set<(event: DaemonEvent) => void>();
export const emit = (event: DaemonEvent) => subscribers.forEach((fn) => fn(event));

class FakeSocket {
  onopen: ((ev: unknown) => void) | null = null;
  onmessage: ((ev: { data: unknown }) => void) | null = null;
  onclose: ((ev: unknown) => void) | null = null;
  onerror: ((ev: unknown) => void) | null = null;
  readyState = 1;
  private push = (event: DaemonEvent) => this.onmessage?.({ data: JSON.stringify(event) });
  constructor() {
    subscribers.add(this.push);
    queueMicrotask(() => this.onopen?.({}));
  }
  send() {}
  close() {
    subscribers.delete(this.push);
    this.onclose?.({});
  }
}

/** Chat chunks the fake daemon streams, by chat id (the app reads them over `EventSource`). */
const chatStreams = new Map<string, Set<(chunk: UiChunk) => void>>();
export function emitChunk(chatId: string, chunk: UiChunk) {
  chatStreams.get(chatId)?.forEach((fn) => fn(chunk));
}

/** `GET /api/chat/{project}/{chat}/stream`: stays open and delivers whatever `emitChunk` sends for that chat. */
class FakeEventSource {
  onopen: ((ev: unknown) => void) | null = null;
  onmessage: ((ev: { data: unknown }) => void) | null = null;
  onerror: ((ev: unknown) => void) | null = null;
  readyState = 1;
  private chatId: string;
  private push = (chunk: UiChunk) => this.onmessage?.({ data: JSON.stringify(chunk) });
  constructor(url: string) {
    this.chatId = decodeURIComponent(new URL(url, location.href).pathname.split("/").at(-2) ?? "");
    const set = chatStreams.get(this.chatId) ?? new Set();
    chatStreams.set(this.chatId, set.add(this.push));
    queueMicrotask(() => this.onopen?.({}));
  }
  addEventListener() {}
  close() {
    chatStreams.get(this.chatId)?.delete(this.push);
  }
}

/** Route the app's daemon traffic to the in-memory fixtures. Call once, before the app starts. */
export function installFakeDaemon() {
  bindAgent({ chunk: emitChunk, event: emit });
  const realFetch = window.fetch.bind(window);
  window.fetch = async (input, init) => {
    const url = new URL(typeof input === "string" ? input : input instanceof URL ? input.href : input.url, location.href);
    if (url.origin !== location.origin || !isDaemonPath(url.pathname)) return realFetch(input, init);
    const method = (init?.method ?? (input instanceof Request ? input.method : "GET")).toUpperCase();
    const hit = await route(method, url.pathname, url.searchParams, await readBody(init));
    if (!hit) {
      console.warn(`[demo] unhandled ${method} ${url.pathname}${url.search}`);
      return json({ error: { code: "NOT_FOUND", message: `no demo route for ${method} ${url.pathname}` } }, 404);
    }
    return hit instanceof Response ? hit : json(hit.body, hit.status ?? 200);
  };
  const RealEventSource = window.EventSource;
  window.EventSource = new Proxy(RealEventSource, {
    construct(target, args: ConstructorParameters<typeof EventSource>) {
      const path = new URL(String(args[0]), location.href).pathname;
      return isDaemonPath(path) ? (new FakeEventSource(String(args[0])) as unknown as EventSource) : new target(...args);
    },
  });
  const RealSocket = window.WebSocket;
  window.WebSocket = new Proxy(RealSocket, {
    construct(target, args: ConstructorParameters<typeof WebSocket>) {
      const path = new URL(String(args[0]), location.href).pathname;
      return isDaemonPath(path) ? (new FakeSocket() as unknown as WebSocket) : new target(...args);
    },
  });
}

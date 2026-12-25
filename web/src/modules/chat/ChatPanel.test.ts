// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { PANEL_LAYOUT_KEY, useChatPanelLayout } from "@/lib/chatPanelLayout";
import { enableAutoUnmount, flushPromises, mount } from "@vue/test-utils";
import { promptText, typeIntoPrompt } from "@/test/promptInput";
import { createPinia, setActivePinia } from "pinia";
import { createApi } from "@/core/api";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";

const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));
vi.mock("@/lib/toast", () => ({ toast: { success: vi.fn(), error: vi.fn(), info: vi.fn(), dismiss: vi.fn() } }));

import { createMemoryHistory, createRouter } from "vue-router";
import ChatPanel from "./ChatPanel.vue";
import ChatMessage from "./ChatMessage.vue";
import { assistantDialogOpen, useAssistantStore } from "@/modules/assistant";
import { PHASE_LABEL, SYNC_ACTIONS } from "./parts";
import { useChatSteps } from "@/lib/chatSteps";
import { useAgentProvidersStore } from "./providers";
import { useChatStore } from "./store";
import { useProjectsStore } from "@/modules/projects";
import { useChangesStore } from "@/modules/changes";
import { usePreviewStore } from "@/modules/preview";
import { routes } from "@/router";
import { formatPageContext, splitPageContext } from "./pageContext";

enableAutoUnmount(afterEach);

const ORIGIN = "http://127.0.0.1:7800";

type Call = { method: string; url: string; init: RequestInit };
type Chunk = Record<string, unknown>;
type WireSync = {
  conflictSessionId: string;
  branch: string;
  tip: string;
  incoming: string;
  files: string[];
  phase: string;
  startedAt: number;
  repairAttempted: boolean;
};
type WireChat = {
  id: string;
  provider: string;
  model: string | null;
  title: string | null;
  updatedAt: number;
  live: boolean;
  running: boolean;
  kind?: "chat" | "sync";
  sync?: WireSync | null;
};
type History = { chunks: Chunk[]; provider: string; model: string | null; running: boolean; pendingPermissions?: string[] };

let calls: Call[];
let chats: WireChat[];
let histories: Record<string, History>;
let seq: number;
/** When set, chat history responses wait for it. */
let historyGate: Promise<void> | null;
/** When set, chat-list responses wait for it. */
let chatsGate: Promise<void> | null;
/** When set, the next message POST fails with it. */
let messageFailure: Response | null;
/** When set, the project is on the Live site: messages are refused with it until a draft starts. */
let liveSite: (() => Response) | null;
/** When set, starting a draft fails with it. */
let draftFailure: Response | null;
let messageGate: Promise<void> | null;
let createGate: Promise<void> | null;
/** Assistant setup responses; null keeps the legacy /api/chat/providers path. */
let setupStatus: unknown | null;
let setupRuntimes: unknown | null;

const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), { status, headers: { "content-type": "application/json" } });

function finish(id: string, chunks: Chunk[]) {
  histories[id]!.chunks.push(...chunks);
  histories[id]!.running = false;
  const chat = chats.find((c) => c.id === id);
  if (chat) chat.running = false;
  h.daemon.emit({ type: "chat.turn", projectId: "p1", chatId: id });
}

async function fetchMock(input: RequestInfo | URL, init: RequestInit = {}): Promise<Response> {
  const url = String(input);
  const method = (init.method ?? "GET").toUpperCase();
  calls.push({ method, url, init });
  const path = url.replace(ORIGIN, "");
  if (path === "/api/setup/status" && setupStatus) return json(setupStatus);
  if (path === "/api/setup/runtimes" && setupRuntimes) return json(setupRuntimes);
  if (path === "/api/chat/providers")
    return json({
      providers: ["cursor", "claude", "codex", "opencode"].map((id) => ({
        id,
        command: [id],
        acp: [id],
      })),
    });
  const models = path.match(/^\/api\/chat\/providers\/([^/]+)\/models$/);
  if (models)
    return json({
      models: [
        { id: `${models[1]}-fast`, name: "Fast" },
        { id: `${models[1]}-smart`, name: "Smart" },
      ],
    });
  if (path === "/api/chat/p1/attachments" && method === "POST")
    return json({ path: "/state/p1/attachments/abc123.png" });
  if (path === "/api/changes" && method === "POST") {
    if (draftFailure) return draftFailure;
    liveSite = null;
    const body = JSON.parse(String(init.body)) as { title: string };
    return json({ branch: "content/launch-week", title: body.title }, 201);
  }
  if (path === "/api/chat/p1" && method === "GET") {
    if (chatsGate) await chatsGate;
    return json({ chats, running: chats.find((c) => c.running)?.id ?? null });
  }
  if (path === "/api/chat/p1" && method === "POST") {
    if (createGate) {
      const gate = createGate;
      createGate = null;
      await gate;
    }
    const body = JSON.parse(String(init.body));
    const created: WireChat = {
      id: `c${++seq}`,
      provider: body.provider,
      model: body.model ?? null,
      title: null,
      updatedAt: Date.now(),
      live: true,
      running: false,
    };
    chats.unshift(created);
    histories[created.id] = {
      chunks: [],
      provider: created.provider,
      model: created.model,
      running: false,
    };
    return json(created, 201);
  }
  const stop = path.match(/^\/api\/chat\/p1\/([^/]+)\/stop$/);
  if (stop && method === "POST") {
    const id = stop[1]!;
    const chat = chats.find((c) => c.id === id);
    if (chat) chat.running = false;
    if (histories[id]) histories[id]!.running = false;
    return json({ stopped: true });
  }
  const model = path.match(/^\/api\/chat\/p1\/([^/]+)\/model$/);
  if (model && method === "POST") {
    const id = model[1]!;
    const body = JSON.parse(String(init.body));
    const chat = chats.find((c) => c.id === id);
    if (chat) chat.model = body.modelId;
    if (histories[id]) histories[id]!.model = body.modelId;
    return json({ model: body.modelId });
  }
  if (/^\/api\/chat\/p1\/[^/]+\/(approve|answer)$/.test(path) && method === "POST") return new Response(null, { status: 204 });
  if (/^\/api\/changes\/conflicts\/[^/]+\/sync\/[^/]+\/end$/.test(path) && method === "POST")
    return new Response(null, { status: 204 });
  const startSync = path.match(/^\/api\/changes\/conflicts\/([^/]+)\/sync$/);
  if (startSync && method === "POST") {
    const id = `c-new-${++seq}`;
    chats.unshift({ ...syncChat("working"), id, title: "Combining again" });
    histories[id] = { chunks: [], provider: "cursor", model: null, running: false };
    return json({ chatId: id });
  }
  const conflict = path.match(/^\/api\/changes\/conflicts\/([^/?]+)(?:\?.*)?$/);
  if (conflict && method === "GET")
    return json({
      id: conflict[1],
      projectId: "p1",
      branch: "content/page",
      tip: "tip",
      incoming: "incoming",
      base: "base",
      choices: {},
      files: [],
    });
  const message = path.match(/^\/api\/chat\/p1\/([^/]+)\/message$/);
  if (message && method === "POST") {
    if (messageGate) {
      const gate = messageGate;
      messageGate = null;
      await gate;
    }
    if (messageFailure) return messageFailure;
    if (liveSite) return liveSite();
    const id = message[1]!;
    const body = JSON.parse(String(init.body));
    histories[id]!.chunks.push({ type: "user_text", session_id: "s", text: body.text });
    histories[id]!.running = true;
    const chat = chats.find((c) => c.id === id);
    if (chat) chat.running = true;
    return json({ accepted: true }, 202);
  }
  const history = path.match(/^\/api\/chat\/p1\/([^/]+)$/);
  if (history && method === "GET") {
    if (historyGate) await historyGate;
    const found = histories[decodeURIComponent(history[1]!)];
    return found ? json(found) : json({ error: { code: "NOT_FOUND", message: "no such chat" } }, 404);
  }
  if (history && method === "DELETE") {
    const id = decodeURIComponent(history[1]!);
    chats = chats.filter((c) => c.id !== id);
    delete histories[id];
    return json({ deleted: true });
  }
  return json({ error: { code: "UNKNOWN", message: `unrouted ${method} ${path}` } }, 500);
}

/** Stand-in for the browser's `EventSource`, driven by the tests. */
class FakeEventSource {
  static instances: FakeEventSource[] = [];
  onopen: ((ev: unknown) => void) | null = null;
  onmessage: ((ev: { data: string }) => void) | null = null;
  onerror: ((ev: unknown) => void) | null = null;
  closed = false;
  readonly url: string;

  constructor(url: string) {
    this.url = url;
    FakeEventSource.instances.push(this);
  }

  close() {
    this.closed = true;
  }

  open() {
    this.onopen?.({});
  }

  frame(chunk: Chunk) {
    this.onmessage?.({ data: JSON.stringify(chunk) });
  }

  static forChat(id: string) {
    return FakeEventSource.instances.filter((s) => s.url.includes(`/api/chat/p1/${id}/stream`));
  }
}

async function streamFor(id: string) {
  return vi.waitFor(() => {
    const src = FakeEventSource.forChat(id).at(-1);
    expect(src).toBeDefined();
    return src!;
  });
}

const messagePosts = () => calls.filter((c) => c.method === "POST" && c.url.endsWith("/message"));const createPosts = () =>
  calls.filter((c) => c.method === "POST" && c.url === `${ORIGIN}/api/chat/p1`);
const rawTextOf = (call: Call) => JSON.parse(String(call.init.body)).text as string;
/** User-visible text (page-context wire block stripped) for existing send assertions. */
const textOf = (call: Call) => splitPageContext(rawTextOf(call)).text;

beforeEach(() => {
  localStorage.clear();
  calls = [];
  chats = [];
  histories = {};
  seq = 0;
  historyGate = null;
  chatsGate = null;
  liveSite = null;
  draftFailure = null;
  messageFailure = null;
  messageGate = null;
  createGate = null;
  setupStatus = null;
  setupRuntimes = null;
  assistantDialogOpen.value = false;
  FakeEventSource.instances = [];
  vi.stubGlobal("EventSource", FakeEventSource);
  vi.stubGlobal("fetch", vi.fn(fetchMock));
  const api = createApi({ origin: ORIGIN, token: "tok" }, (i, init) => fetchMock(i, init));
  h.daemon = createFakeDaemon(api);
  setActivePinia(createPinia());
});

afterEach(() => {
  vi.unstubAllGlobals();
});

function testRouter() {
  return createRouter({ history: createMemoryHistory(), routes });
}

async function mountPanel() {
  const router = testRouter();
  await router.push("/p/p1/preview");
  await router.isReady();
  const w = mount(ChatPanel, {
    props: { projectId: "p1", active: true },
    attachTo: document.body,
    global: { plugins: [router] },
  });
  await flushPromises();
  return Object.assign(w, { router });
}

/** A sync chat summary as the daemon lists it, with the combine it is doing. */
function syncChat(phase: string): WireChat {
  return {
    id: "c1",
    provider: "cursor",
    model: null,
    title: "Combining About",
    updatedAt: 1,
    live: true,
    running: false,
    kind: "sync",
    sync: {
      conflictSessionId: "cs1",
      branch: "content/page",
      tip: "tip",
      incoming: "incoming",
      files: ["page.md"],
      phase,
      startedAt: 1,
      repairAttempted: false,
    },
  };
}

/** A ready runtime as the setup endpoints report it. */
function readyRuntime(version = "1.0.0") {
  return { phase: "ready", version, source: "managed", progress: null, message: null };
}

/** `GET /api/setup/status` + `/runtimes` for a set of assistant readiness values. */
function setupWith(providers: { id: string; chatReady: boolean; signedIn?: boolean | null }[]) {
  const full = providers.map((p) => ({
    name: p.id,
    available: true,
    runtime: readyRuntime(),
    installed: true,
    signedIn: p.signedIn ?? null,
    freeModels: p.id === "opencode",
    reason: null,
    ...p,
  }));
  setupStatus = {
    git: true,
    gh: true,
    githubSignedIn: true,
    projectsDir: "/projects",
    providers: full,
  };
  setupRuntimes = { node: null, providers: full };
}

async function send(w: Awaited<ReturnType<typeof mountPanel>>, text: string) {
  await typeIntoPrompt(w, text);
  await w.find("[data-testid='chat-send']").trigger("click");
  await vi.waitFor(() => expect(messagePosts().length).toBeGreaterThan(0));
  await flushPromises();
}

/** The agent and model picker: provider tabs and a searchable model list. */
function agentPicker(w: Awaited<ReturnType<typeof mountPanel>>) {
  const trigger = () => w.find("[data-testid='chat-agent']");
  const list = () =>
    [
      ...document.body.querySelectorAll<HTMLElement>(
        "[data-testid='chat-model-item'], [data-testid='chat-model-sub-item']",
      ),
    ];
  return {
    label: () => trigger().text(),
    provider: () => trigger().attributes("data-provider"),
    groups: () => {
      const subs = [...document.body.querySelectorAll<HTMLElement>("[data-testid='chat-agent-sub']")].map(
        (g) => g.dataset.provider,
      );
      if (subs.length) return subs;
      return [...new Set(list().map((i) => i.dataset.provider).filter((p): p is string => !!p))];
    },
    open: async () => {
      await trigger().trigger("click");
      await flushPromises();
    },
    tab: async (p: string) => {
      const el = document.body.querySelector<HTMLElement>(`[data-testid='chat-agent-sub'][data-provider='${p}']`);
      el?.click();
      await flushPromises();
    },
    items: () => list().map((i) => i.dataset.value),
    choose: async (id: string) => {
      const p = id.split(":")[0]!;
      document.body.querySelector<HTMLElement>(`[data-testid='chat-agent-sub'][data-provider='${p}']`)?.click();
      await flushPromises();
      await vi.waitFor(() => expect(list().some((i) => i.dataset.value === id)).toBe(true));
      list()
        .find((i) => i.dataset.value === id)!
        .click();
      await flushPromises();
    },
  };
}

describe("ChatPanel", () => {
  it("shows an approval card for a pending permission and posts the answer", async () => {
    chats = [{ id: "c1", provider: "cursor", model: null, title: "Chat", updatedAt: 1, live: true, running: true }];
    histories.c1 = {
      provider: "cursor", model: null, running: true,
      chunks: [
        { type: "user_text", session_id: "s", text: "go" },
        { type: "permission", session_id: "s", request_id: "7", tool_call: { title: "Run npm install" }, options: [] },
      ],
      pendingPermissions: ["7"],
    } as History;
    useChatStore().setActive("p1", "c1");
    const w = await mountPanel();
    expect(w.find("[data-testid='chat-approval-title']").text()).toBe("Run npm install");
    await w.find("[data-testid='chat-approval-allow']").trigger("click");
    await flushPromises();
    const post = calls.find((c) => c.url.endsWith("/api/chat/p1/c1/approve"))!;
    expect(JSON.parse(String(post.init.body))).toEqual({ requestId: "7", allow: true });
    expect(w.find("[data-testid='chat-approval']").exists()).toBe(false);
  });

  it("replaces the composer with the agent's question until it is answered", async () => {
    chats = [{ id: "c1", provider: "opencode", model: null, title: "Chat", updatedAt: 1, live: true, running: true }];
    histories.c1 = {
      provider: "opencode", model: null, running: true,
      chunks: [
        { type: "user_text", session_id: "s", text: "go" },
        {
          type: "question", session_id: "s", request_id: "0", message: "Questions",
          requested_schema: {
            type: "object",
            properties: {
              q0: { type: "string", title: "Colour", oneOf: [{ const: "Red", title: "Red" }, { const: "Blue", title: "Blue" }] },
              q0_custom: { type: "string", title: "Colour (other)" },
            },
          },
        },
      ],
      pendingPermissions: ["0"],
    } as History;
    useChatStore().setActive("p1", "c1");
    const w = await mountPanel();
    expect(w.find("[data-testid='chat-question']").exists()).toBe(true);
    expect(w.find("[data-testid='chat-composer']").exists()).toBe(false);
    await w.get("[data-testid='chat-question-option-q0-1']").trigger("click");
    await flushPromises();
    const post = calls.find((c) => c.url.endsWith("/api/chat/p1/c1/answer"))!;
    expect(JSON.parse(String(post.init.body))).toEqual({ requestId: "0", action: "accept", content: { q0: "Blue" } });
    expect(w.find("[data-testid='chat-question']").exists()).toBe(false);
    expect(w.find("[data-testid='chat-composer']").exists()).toBe(true);
  });

  it("shows a pending approval before a question the agent asked at the same time", async () => {
    chats = [{ id: "c1", provider: "claude", model: null, title: "Chat", updatedAt: 1, live: true, running: true }];
    histories.c1 = {
      provider: "claude", model: null, running: true,
      chunks: [
        { type: "permission", session_id: "s", request_id: "7", tool_call: { title: "Run a command" }, options: [] },
        { type: "question", session_id: "s", request_id: "8", message: "Speed?", requested_schema: { type: "object", properties: { q: { type: "string" } } } },
      ],
      pendingPermissions: ["7", "8"],
    } as History;
    useChatStore().setActive("p1", "c1");
    const w = await mountPanel();
    expect(w.find("[data-testid='chat-approval']").exists()).toBe(true);
    expect(w.find("[data-testid='chat-question']").exists()).toBe(false);
    await w.get("[data-testid='chat-approval-allow']").trigger("click");
    await flushPromises();
    expect(w.find("[data-testid='chat-approval']").exists()).toBe(false);
    expect(w.find("[data-testid='chat-question']").exists()).toBe(true);
  });

  it("declines the question on Skip", async () => {
    chats = [{ id: "c1", provider: "opencode", model: null, title: "Chat", updatedAt: 1, live: true, running: true }];
    histories.c1 = {
      provider: "opencode", model: null, running: true,
      chunks: [
        { type: "question", session_id: "s", request_id: "4", message: "Name?", requested_schema: { type: "object", properties: { name: { type: "string" } } } },
      ],
      pendingPermissions: ["4"],
    } as History;
    useChatStore().setActive("p1", "c1");
    const w = await mountPanel();
    await w.get("[data-testid='chat-question-skip']").trigger("click");
    await flushPromises();
    const post = calls.find((c) => c.url.endsWith("/api/chat/p1/c1/answer"))!;
    expect(JSON.parse(String(post.init.body))).toEqual({ requestId: "4", action: "decline" });
  });

  it("ignores an answered question left in the transcript", async () => {
    chats = [{ id: "c1", provider: "opencode", model: null, title: "Chat", updatedAt: 1, live: true, running: false }];
    histories.c1 = {
      provider: "opencode", model: null, running: false,
      chunks: [{ type: "question", session_id: "s", request_id: "5", message: "Old", requested_schema: {} }],
      pendingPermissions: [],
    } as History;
    useChatStore().setActive("p1", "c1");
    const w = await mountPanel();
    expect(w.find("[data-testid='chat-question']").exists()).toBe(false);
    expect(w.find("[data-testid='chat-composer']").exists()).toBe(true);
  });

  it("shows one approval at a time and says how many more are waiting", async () => {
    chats = [{ id: "c1", provider: "cursor", model: null, title: "Chat", updatedAt: 1, live: true, running: true }];
    histories.c1 = {
      provider: "cursor", model: null, running: true,
      chunks: [
        { type: "user_text", session_id: "s", text: "go" },
        { type: "permission", session_id: "s", request_id: "1", tool_call: { title: "Fetch a page" }, options: [] },
        { type: "permission", session_id: "s", request_id: "2", tool_call: { title: "Edit a file" }, options: [] },
        { type: "permission", session_id: "s", request_id: "3", tool_call: { title: "Run a command" }, options: [] },
      ],
      pendingPermissions: ["1", "2", "3"],
    } as History;
    useChatStore().setActive("p1", "c1");
    const w = await mountPanel();
    expect(w.findAll("[data-testid='chat-approval']")).toHaveLength(1);
    expect(w.get("[data-testid='chat-approval']").text()).toContain("Approval needed · 2 more waiting");
    expect(w.get("[data-testid='chat-approval-title']").text()).toBe("Fetch a page");
    await w.get("[data-testid='chat-approval-allow']").trigger("click");
    await flushPromises();
    expect(w.findAll("[data-testid='chat-approval']")).toHaveLength(1);
    expect(w.get("[data-testid='chat-approval-title']").text()).toBe("Edit a file");
    expect(w.get("[data-testid='chat-approval']").text()).toContain("1 more waiting");
  });

  it("shows the approval's command as code, clipped with Show all, and keeps the actions", async () => {
    const command = Array.from({ length: 14 }, (_, i) => `echo line ${i}`).join("\n");
    chats = [{ id: "c1", provider: "cursor", model: null, title: "Chat", updatedAt: 1, live: true, running: true }];
    histories.c1 = {
      provider: "cursor", model: null, running: true,
      chunks: [
        { type: "user_text", session_id: "s", text: "go" },
        {
          type: "permission", session_id: "s", request_id: "8",
          tool_call: { title: command, kind: "execute", rawInput: { command } }, options: [],
        },
      ],
      pendingPermissions: ["8"],
    } as History;
    useChatStore().setActive("p1", "c1");
    const w = await mountPanel();
    const card = w.get("[data-testid='chat-approval']");
    expect(card.text()).toContain("Approval needed");
    expect(card.get("[data-testid='chat-approval-kind']").text()).toBe("Run a command");
    const code = card.get("[data-testid='chat-approval-title']");
    expect(code.element.tagName).toBe("CODE");
    expect(code.element.parentElement!.tagName).toBe("PRE");
    expect(code.text()).toBe(command);
    const pre = code.element.parentElement!;
    expect(pre.className).toContain("font-mono");
    expect(pre.className).toContain("max-h-48");
    expect(pre.className).not.toContain("text-warning");
    const toggle = card.get("[data-testid='chat-approval-toggle']");
    expect(toggle.text()).toBe("Show all");
    await toggle.trigger("click");
    expect(pre.className).not.toContain("max-h-48");
    expect(card.get("[data-testid='chat-approval-toggle']").text()).toBe("Show less");
    expect(card.find("[data-testid='chat-approval-allow']").exists()).toBe(true);
    expect(card.find("[data-testid='chat-approval-deny']").exists()).toBe(true);
  });

  it("shows a short approval without a Show all toggle", async () => {
    chats = [{ id: "c1", provider: "cursor", model: null, title: "Chat", updatedAt: 1, live: true, running: true }];
    histories.c1 = {
      provider: "cursor", model: null, running: true,
      chunks: [
        { type: "permission", session_id: "s", request_id: "9", tool_call: { title: "Run npm install" }, options: [] },
      ],
      pendingPermissions: ["9"],
    } as History;
    useChatStore().setActive("p1", "c1");
    const w = await mountPanel();
    expect(w.get("[data-testid='chat-approval-kind']").text()).toBe("Run a tool");
    expect(w.get("[data-testid='chat-approval-title']").element.tagName).toBe("CODE");
    expect(w.find("[data-testid='chat-approval-toggle']").exists()).toBe(false);
  });

  it("offers tool approvals beside the agent picker", async () => {
    const w = await mountPanel();
    expect(w.find("[data-testid='chat-header'] [data-testid='chat-auto-approve']").exists()).toBe(false);
    const composer = w.find("[data-testid='chat-composer']");
    expect(composer.find("[data-testid='chat-agent']").exists()).toBe(true);
    expect(composer.find("[data-testid='chat-auto-approve']").attributes("data-approve")).toBe("ask");
  });

  it("starts with recent messages and loads earlier history when scrolling to the top", async () => {
    chats = [{ id: "c1", provider: "cursor", model: null, title: "Long chat", updatedAt: 1, live: true, running: false }];
    histories.c1 = {
      provider: "cursor", model: null, running: false,
      chunks: Array.from({ length: 12 }, (_, i) => [
        { type: "user_text", session_id: "s", text: `Prompt ${i}` },
        { type: "text_delta", session_id: "s", text: `Reply ${i}` },
        { type: "turn_end", session_id: "s", stop_reason: "end_turn" },
      ]).flat(),
    };
    useChatStore().setActive("p1", "c1");
    const w = await mountPanel();
    expect(w.findAll("[data-testid='chat-message']")).toHaveLength(10);
    expect(w.find("[data-testid='chat-load-earlier']").exists()).toBe(false);
    expect(w.text()).toContain("Reply 11");
    expect(w.text()).not.toContain("Prompt 0");
    const viewport = w.get<HTMLElement>("[data-testid='chat-viewport']");
    viewport.element.scrollTop = 200;
    await viewport.trigger("scroll");
    expect(w.findAll("[data-testid='chat-message']")).toHaveLength(10);
    viewport.element.scrollTop = 60;
    await viewport.trigger("scroll");
    expect(w.findAll("[data-testid='chat-message']")).toHaveLength(20);
    viewport.element.scrollTop = 0;
    await viewport.trigger("scroll");
    expect(w.findAll("[data-testid='chat-message']")).toHaveLength(24);
    expect(w.text()).toContain("Prompt 0");
  });

  it("caps the mounted window at 60 and offers Show latest when the tail is trimmed", async () => {
    chats = [{ id: "c1", provider: "cursor", model: null, title: "Huge chat", updatedAt: 1, live: true, running: false }];
    histories.c1 = {
      provider: "cursor", model: null, running: false,
      // 62 messages: just over the 60 cap, so the tail trims (a bigger chat only makes the test slower).
      chunks: Array.from({ length: 31 }, (_, i) => [
        { type: "user_text", session_id: "s", text: `Prompt ${i}` },
        { type: "text_delta", session_id: "s", text: `Reply ${i}` },
        { type: "turn_end", session_id: "s", stop_reason: "end_turn" },
      ]).flat(),
    };
    useChatStore().setActive("p1", "c1");
    const w = await mountPanel();
    expect(w.findAll("[data-testid='chat-message']")).toHaveLength(10);
    const viewport = w.get<HTMLElement>("[data-testid='chat-viewport']");
    for (let i = 0; i < 6; i++) {
      viewport.element.scrollTop = 0;
      await viewport.trigger("scroll");
    }
    // Mounted count is capped even though all 62 messages are in the transcript.
    expect(w.findAll("[data-testid='chat-message']").length).toBeLessThanOrEqual(60);
    expect(w.text()).toContain("Prompt 0");
    const jump = w.find("[data-testid='chat-jump-latest']");
    expect(jump.exists()).toBe(true);
    await jump.trigger("click");
    await flushPromises();
    expect(w.text()).toContain("Reply 30");
    expect(w.text()).not.toContain("Prompt 0");
    expect(w.find("[data-testid='chat-jump-latest']").exists()).toBe(false);
  });

  it("keeps the mounted window capped after sending into a long chat", async () => {
    chats = [{ id: "c1", provider: "cursor", model: null, title: "Huge chat", updatedAt: 1, live: true, running: false }];
    histories.c1 = {
      provider: "cursor", model: null, running: false,
      // 62 messages: just over the 60 cap, so the tail trims (a bigger chat only makes the test slower).
      chunks: Array.from({ length: 31 }, (_, i) => [
        { type: "user_text", session_id: "s", text: `Prompt ${i}` },
        { type: "text_delta", session_id: "s", text: `Reply ${i}` },
        { type: "turn_end", session_id: "s", stop_reason: "end_turn" },
      ]).flat(),
    };
    useChatStore().setActive("p1", "c1");
    const w = await mountPanel();
    const viewport = w.get<HTMLElement>("[data-testid='chat-viewport']");
    for (let i = 0; i < 6; i++) {
      viewport.element.scrollTop = 0;
      await viewport.trigger("scroll");
    }
    await w.get("[data-testid='chat-jump-latest']").trigger("click");
    await send(w, "one more");
    expect(w.findAll("[data-testid='chat-message']").length).toBeLessThanOrEqual(60);
  });

  it("collapsed, shows just the message box and asks for the whole chat when a message is sent", async () => {
    const w = await mountPanel();
    expect(w.get("[data-testid='chat-header']").isVisible()).toBe(true);
    await w.setProps({ collapsed: true });
    expect(w.get("[data-testid='chat-header']").isVisible()).toBe(false);
    expect(w.get("[data-testid='chat-composer']").isVisible()).toBe(true);
    await send(w, "hi");
    expect(w.emitted("expand")).toHaveLength(1);
  });

  it("clears the sent chat's persisted draft immediately, not after a debounce", async () => {
    const w = await mountPanel();
    await typeIntoPrompt(w, "send me");
    const id = useChatStore().activeChatId("p1") ?? "draft";
    // Let the debounce persist it, as a real typing pause would.
    await new Promise((r) => setTimeout(r, 350));
    await w.find("[data-testid='chat-send']").trigger("click");
    await vi.waitFor(() => expect(messagePosts().length).toBeGreaterThan(0));
    const savedId = useChatStore().activeChatId("p1")!;
    expect(window.localStorage.getItem(`orso.chat.draft.p1.${savedId}`)).toBeNull();
    expect(window.localStorage.getItem(`orso.chat.draft.p1.${id}`)).toBeNull();
    expect(useChatStore().draft("p1", savedId)).toBe("");
  });

  it("restores each chat's draft when switching chats, without sending", async () => {
    chats = [
      { id: "c1", provider: "cursor", model: null, title: "One", updatedAt: 2, live: true, running: false },
      { id: "c2", provider: "cursor", model: null, title: "Two", updatedAt: 1, live: true, running: false },
    ];
    histories.c1 = { provider: "cursor", model: null, running: false, chunks: [{ type: "user_text", session_id: "s", text: "One body" }] };
    histories.c2 = { provider: "cursor", model: null, running: false, chunks: [{ type: "user_text", session_id: "s", text: "Two body" }] };
    useChatStore().setActive("p1", "c1");
    const w = await mountPanel();
    await typeIntoPrompt(w, "draft for one");
    useChatStore().setActive("p1", "c2");
    await flushPromises();
    expect(promptText(w)).toBe("");
    await typeIntoPrompt(w, "draft for two");
    useChatStore().setActive("p1", "c1");
    await flushPromises();
    expect(promptText(w)).toBe("draft for one");
    expect(messagePosts()).toHaveLength(0);
  });

  it("loads a user message into the composer for edit-and-resend", async () => {
    chats = [{ id: "c1", provider: "cursor", model: null, title: "One", updatedAt: 1, live: true, running: false }];
    histories.c1 = { provider: "cursor", model: null, running: false, chunks: [{ type: "user_text", session_id: "s", text: "Make it pop" }, { type: "text_delta", session_id: "s", text: "Done" }] };
    useChatStore().setActive("p1", "c1");
    const w = await mountPanel();
    await w.get("[data-testid='chat-message-edit']").trigger("click");
    await flushPromises();
    expect(promptText(w)).toBe("Make it pop");
    expect(messagePosts()).toHaveLength(0);
  });

  it("reopens a visited chat from cache without a loading state, then revalidates", async () => {
    chats = [
      { id: "c1", provider: "cursor", model: null, title: "One", updatedAt: 2, live: true, running: false },
      { id: "c2", provider: "cursor", model: null, title: "Two", updatedAt: 1, live: true, running: false },
    ];
    histories.c1 = { provider: "cursor", model: null, running: false, chunks: [{ type: "user_text", session_id: "s", text: "Cached hello" }, { type: "text_delta", session_id: "s", text: "Cached reply" }] };
    histories.c2 = { provider: "cursor", model: null, running: false, chunks: [{ type: "user_text", session_id: "s", text: "Other chat" }] };
    useChatStore().setActive("p1", "c1");
    const w = await mountPanel();
    expect(w.text()).toContain("Cached reply");

    let release!: () => void;
    historyGate = new Promise<void>((r) => (release = r));
    useChatStore().setActive("p1", "c2");
    await flushPromises();
    useChatStore().setActive("p1", "c1");
    await flushPromises();
    // The gate is still holding every history fetch, yet the cached transcript is on screen.
    expect(w.find("[data-testid='chat-loading']").exists()).toBe(false);
    expect(w.text()).toContain("Cached reply");

    histories.c1 = { provider: "cursor", model: null, running: false, chunks: [{ type: "user_text", session_id: "s", text: "Replaced" }] };
    release();
    historyGate = null;
    await flushPromises();
    await vi.waitFor(() => expect(w.text()).toContain("Replaced"));
    expect(w.text()).not.toContain("Cached reply");
  });

  it("shows a page-context badge and injects preview path into the outbound message", async () => {
    usePreviewStore().setFramePath("p1", "/about");
    const w = await mountPanel();
    expect(w.find("[data-testid='chat-page-context']").text()).toContain("Preview · /about");
    await send(w, "hi");
    expect(rawTextOf(messagePosts()[0]!)).toBe(
      `hi\n${formatPageContext({ tab: "preview", fields: { path: "/about", viewport: "desktop" } })}`,
    );
    expect(textOf(messagePosts()[0]!)).toBe("hi");
  });

  it("shows the preview device as its own chip and sends it unless removed", async () => {
    usePreviewStore().setFramePath("p1", "/about");
    usePreviewStore().device = "mobile";
    const w = await mountPanel();
    expect(w.get("[data-testid='chat-device']").text()).toBe("Mobile");
    await send(w, "hi");
    expect(rawTextOf(messagePosts()[0]!)).toBe(
      `hi\n${formatPageContext({ tab: "preview", fields: { path: "/about", viewport: "mobile (390px wide)" } })}`,
    );

    finish(useChatStore().activeChatId("p1")!, [{ type: "text_delta", session_id: "s", text: "ok" }]);
    await vi.waitFor(() => expect(w.find("[data-testid='chat-send']").exists()).toBe(true));
    await w.get("[data-testid='chat-device-remove']").trigger("click");
    await flushPromises();
    expect(w.find("[data-testid='chat-device']").exists()).toBe(false);
    expect(w.find("[data-testid='chat-page-context']").exists()).toBe(true);
    await send(w, "again");
    expect(rawTextOf(messagePosts()[1]!)).toBe(
      `again\n${formatPageContext({ tab: "preview", fields: { path: "/about" } })}`,
    );

    // Picking another device brings the chip back.
    usePreviewStore().device = "tablet";
    await flushPromises();
    expect(w.get("[data-testid='chat-device']").text()).toBe("Tablet");
  });

  it("injects content collection and entry from the route", async () => {
    const router = testRouter();
    await router.push("/p/p1/content/posts/hello");
    await router.isReady();
    const w = mount(ChatPanel, {
      props: { projectId: "p1", active: true },
      attachTo: document.body,
      global: { plugins: [router] },
    });
    await flushPromises();
    expect(w.find("[data-testid='chat-page-context']").text()).toContain("Content · posts/hello");
    await send(w as Awaited<ReturnType<typeof mountPanel>>, "edit this");
    expect(rawTextOf(messagePosts()[0]!)).toBe(
      `edit this\n${formatPageContext({ tab: "content", fields: { collection: "posts", entry: "hello" } })}`,
    );
  });

  it("keeps sticky content context after leaving for another module until dismissed", async () => {
    const router = testRouter();
    await router.push("/p/p1/content/posts/hello");
    await router.isReady();
    const w = mount(ChatPanel, {
      props: { projectId: "p1", active: true },
      attachTo: document.body,
      global: { plugins: [router] },
    });
    await flushPromises();
    expect(w.find("[data-testid='chat-page-context-remove']").exists()).toBe(true);

    await router.push("/p/p1/design");
    await flushPromises();
    expect(w.find("[data-testid='chat-page-context']").text()).toContain("Content · posts/hello");
    expect(w.find("[data-testid='chat-page-context-remove']").exists()).toBe(true);

    await send(w as Awaited<ReturnType<typeof mountPanel>>, "keep going");
    expect(rawTextOf(messagePosts()[0]!)).toBe(
      `keep going\n${formatPageContext({ tab: "content", fields: { collection: "posts", entry: "hello" } })}`,
    );

    await w.find("[data-testid='chat-page-context-remove']").trigger("click");
    await flushPromises();
    expect(w.find("[data-testid='chat-page-context']").exists()).toBe(false);
  });

  it("creates the new chat when a request starts one while a saved chat is open", async () => {
    // The preview's New page: startNew() then send() at once, before the draft has loaded.
    chats = [{ id: "saved", provider: "cursor", model: null, title: "One", updatedAt: 2, live: true, running: false }];
    histories.saved = { provider: "cursor", model: null, running: false, chunks: [{ type: "user_text", session_id: "s", text: "Old" }] };
    useChatStore().setActive("p1", "saved");
    const w = await mountPanel();
    const panel = w.vm as unknown as { startNew(): void; send(text: string): Promise<void> };
    panel.startNew();
    await panel.send("I want to create a page.");
    await flushPromises();
    expect(createPosts()).toHaveLength(1);
    const message = messagePosts()[0]!;
    expect(message.url).not.toContain("/saved/");
    expect(w.text()).not.toContain("no such chat");
  });

  it("creates a chat, posts only the new message with auth, then renders the saved reply", async () => {
    useChatSteps().set(true);
    const w = await mountPanel();
    await send(w, "hi");
    const create = createPosts()[0]!;
    expect(JSON.parse(String(create.init.body))).toEqual({ provider: "cursor" });
    const message = messagePosts()[0]!;
    expect(textOf(message)).toBe("hi");
    expect(new Headers(message.init.headers).get("Authorization")).toBe("Bearer tok");
    expect(w.text()).toContain("hi");

    const id = useChatStore().activeChatId("p1")!;
    finish(id, [
      { type: "thought_delta", session_id: "s", text: "Looking at about.md" },
      {
        type: "tool_call",
        session_id: "s",
        tool_call: {
          toolCallId: "t1",
          kind: "edit",
          title: "Edit about.md",
          status: "pending",
          locations: [{ path: "about.md" }],
        },
      },
      { type: "tool_call_update", session_id: "s", tool_call: { toolCallId: "t1", status: "completed" } },
      { type: "text_delta", session_id: "s", text: "Hello " },
      { type: "text_delta", session_id: "s", text: "there" },
      { type: "checkpoint", sha: "abcdef1234", summary: "Hello there", files: ["about.md"] },
      { type: "turn_end", session_id: "s", stop_reason: "end_turn" },
    ]);
    await vi.waitFor(() => expect(w.text()).toContain("Hello there"));
    expect(w.text()).toContain("Worked through 2 steps");
    expect(w.text()).toContain("Saved 1 file");
    expect(w.text()).not.toContain("Working on it…");
  });

  it("uploads a picked image and sends its saved path with the message", async () => {
    const w = await mountPanel();
    const input = w.find<HTMLInputElement>("[data-testid='chat-attach-input']");
    const file = new File([new Uint8Array([0x89])], "cat.png", { type: "image/png" });
    Object.defineProperty(input.element, "files", { value: [file], configurable: true });
    await input.trigger("change");
    await vi.waitFor(() => expect(w.find("[data-testid='chat-attachment']").text()).toContain("cat.png"));
    expect(calls.some((c) => c.method === "POST" && c.url === `${ORIGIN}/api/chat/p1/attachments`)).toBe(true);
    await typeIntoPrompt(w, "use this image");
    await w.find("[data-testid='chat-send']").trigger("click");
    await vi.waitFor(() => expect(messagePosts()).toHaveLength(1));
    expect(textOf(messagePosts()[0]!)).toContain("/state/p1/attachments/abc123.png");
    await vi.waitFor(() => expect(w.find("[data-testid='chat-attachment']").exists()).toBe(false));
  });

  it("groups chat-capable agents and locks the chat's agent after it is created", async () => {
    const w = await mountPanel();
    const picker = agentPicker(w);
    expect(picker.provider()).toBe("cursor");
    await picker.open();
    expect(picker.groups()).toEqual(["cursor", "claude", "codex", "opencode"]);
    await picker.choose("claude:default");
    expect(picker.provider()).toBe("claude");
    await send(w, "hi");
    expect(JSON.parse(String(createPosts()[0]!.init.body)).provider).toBe("claude");
    await picker.open();
    expect(picker.groups()).toEqual(["claude"]);
  });

  it("offers each agent's models after its Default, and sends no model for Default", async () => {
    const w = await mountPanel();
    const picker = agentPicker(w);
    expect(picker.label()).toBe("Cursor");
    await picker.open();
    await picker.tab("opencode");
    await vi.waitFor(() =>
      expect(picker.items().filter((v) => v!.startsWith("opencode:"))).toEqual([
        "opencode:default",
        "opencode:opencode-fast",
        "opencode:opencode-smart",
      ]),
    );
    await picker.choose("opencode:default");
    expect(picker.label()).toBe("OpenCode");
    await send(w, "hi");
    const body = JSON.parse(String(createPosts()[0]!.init.body));
    expect(body.provider).toBe("opencode");
    expect(body).not.toHaveProperty("model");
  });

  it("picks a model from another assistant's submenu", async () => {
    const w = await mountPanel();
    const picker = agentPicker(w);
    await picker.open();
    await picker.choose("codex:codex-smart");
    expect(picker.provider()).toBe("codex");
    expect(picker.label()).toBe("Smart");
  });

  describe("assistant readiness", () => {
    it("offers only assistants that can chat, in recommendation order", async () => {
      setupWith([
        { id: "cursor", chatReady: false, signedIn: true },
        { id: "claude", chatReady: true, signedIn: true },
        { id: "opencode", chatReady: true, signedIn: null },
      ]);
      const w = await mountPanel();
      const picker = agentPicker(w);
      expect(picker.provider()).toBe("opencode");
      await picker.open();
      expect(picker.groups()).toEqual(["opencode", "claude"]);
      await picker.choose("claude:default");
      expect(picker.provider()).toBe("claude");
    });

    it("starts a new chat with the first ready assistant in the user's order", async () => {
      setupWith([
        { id: "cursor", chatReady: false, signedIn: false },
        { id: "claude", chatReady: true, signedIn: true },
        { id: "codex", chatReady: true, signedIn: true },
        { id: "opencode", chatReady: true, signedIn: null },
      ]);
      (setupStatus as { assistantOrder: string[] }).assistantOrder = ["cursor", "codex", "claude"];
      const w = await mountPanel();
      const picker = agentPicker(w);
      // Cursor comes first but needs a sign-in, so Codex is the default.
      expect(picker.provider()).toBe("codex");
      await picker.open();
      expect(picker.groups()).toEqual(["codex", "claude", "opencode"]);
      await send(w, "hi");
      expect(JSON.parse(String(createPosts()[0]!.init.body)).provider).toBe("codex");
    });

    it("keeps an existing chat's assistant whatever the order", async () => {
      setupWith([
        { id: "claude", chatReady: true, signedIn: true },
        { id: "opencode", chatReady: true, signedIn: null },
      ]);
      (setupStatus as { assistantOrder: string[] }).assistantOrder = ["claude"];
      chats = [{ id: "c1", provider: "opencode", model: null, title: "Old chat", updatedAt: 1, live: true, running: false }];
      histories.c1 = { provider: "opencode", model: null, running: false, chunks: [] };
      useChatStore().setActive("p1", "c1");
      const w = await mountPanel();
      expect(agentPicker(w).provider()).toBe("opencode");
    });

    it("keeps the open chat's assistant even when it needs attention", async () => {
      setupWith([
        { id: "cursor", chatReady: false, signedIn: false },
        { id: "opencode", chatReady: true, signedIn: null },
      ]);
      chats = [{ id: "c1", provider: "cursor", model: null, title: "Old chat", updatedAt: 1, live: true, running: false }];
      histories.c1 = { provider: "cursor", model: null, running: false, chunks: [] };
      useChatStore().setActive("p1", "c1");
      const w = await mountPanel();
      const picker = agentPicker(w);
      expect(picker.provider()).toBe("cursor");
      await picker.open();
      expect(picker.groups()).toEqual(["cursor"]);
    });

    it("blocks the composer and offers setup when no assistant can chat", async () => {
      setupWith([{ id: "cursor", chatReady: false, signedIn: false }]);
      const w = await mountPanel();
      const card = w.find("[data-testid='chat-no-assistant']");
      expect(card.text()).toContain("Set up your assistant");
      expect(card.text()).not.toContain("No agent is available");
      expect(w.find("[data-testid='chat-send']").attributes("aria-label")).toBe(
        "Set up your assistant to start chatting",
      );
      await w.find("[data-testid='chat-setup']").trigger("click");
      expect(assistantDialogOpen.value).toBe(true);
    });

    it("blocks sending with Downloading Git… while git downloads, and unblocks when git is ready (F3.2)", async () => {
      setupWith([{ id: "cursor", chatReady: true, signedIn: true }]);
      setupRuntimes = {
        ...(setupRuntimes as object),
        git: { phase: "downloading", version: null, source: null, progress: 30, message: null },
      };
      const w = await mountPanel();
      await typeIntoPrompt(w, "Make the title bigger");
      const send = () => w.find("[data-testid='chat-send']");
      expect(send().attributes("aria-label")).toBe("Downloading Git…");
      expect(send().attributes("disabled")).toBeDefined();

      h.daemon.emit({ type: "setup.runtime", runtime: "git", phase: "ready", version: "2.56.1", source: "managed", progress: null });
      await flushPromises();
      expect(send().attributes("aria-label")).toBe("Send");
      expect(send().attributes("disabled")).toBeUndefined();
    });

    it("opens Settings → Assistant from the picker's last item", async () => {
      const w = await mountPanel();
      const picker = agentPicker(w);
      await picker.open();
      const item = [...document.body.querySelectorAll<HTMLElement>("[data-testid='chat-agent-setup']")].at(-1)!;
      expect(item.textContent).toContain("Manage assistants…");
      const push = vi.spyOn(w.router, "push");
      item.click();
      await flushPromises();
      // Spy: mounting AppSettingsPage in this harness can abort the navigation.
      expect(push).toHaveBeenCalledWith("/settings?tab=assistant");
      expect(assistantDialogOpen.value).toBe(false);
    });

    it("maps a missing-binary send failure to a Set up action", async () => {
      messageFailure = json(
        { error: { code: "UNKNOWN", message: "spawn cursor ENOENT" } },
        500,
      );
      const w = await mountPanel();
      await send(w, "hi");
      await vi.waitFor(() => expect(w.find("[data-testid='chat-error']").exists()).toBe(true));
      expect(w.find("[data-testid='chat-error']").text()).toBe("spawn cursor ENOENT");
      expect(w.find("[data-testid='chat-error-action']").text()).toBe("Set up");
      await w.find("[data-testid='chat-error-action']").trigger("click");
      expect(assistantDialogOpen.value).toBe(true);
    });

    it("retries the last send from a failed assistant card", async () => {
      chats = [{ id: "c1", provider: "cursor", model: null, title: "Chat", updatedAt: 1, live: true, running: false }];
      histories.c1 = {
        provider: "cursor",
        model: null,
        running: false,
        chunks: [
          { type: "user_text", session_id: "s", text: "make it pop" },
          { type: "error", message: "the turn crashed" },
        ],
      };
      useChatStore().setActive("p1", "c1");
      const w = await mountPanel();
      const retry = w.find("[data-testid='assistant-error-retry']");
      expect(retry.text()).toBe("Try again");
      await retry.trigger("click");
      await vi.waitFor(() => expect(messagePosts()).toHaveLength(1));
      expect(textOf(messagePosts()[0]!)).toBe("make it pop");
    });

    it("opens setup with the assistant's sign-in steps from a login card action", async () => {
      chats = [{ id: "c1", provider: "cursor", model: null, title: "Chat", updatedAt: 1, live: true, running: false }];
      histories.c1 = {
        provider: "cursor",
        model: null,
        running: false,
        chunks: [{ type: "user_text", session_id: "s", text: "hi" }],
      };
      useChatStore().setActive("p1", "c1");
      const w = await mountPanel();
      w.findComponent(ChatMessage).vm.$emit("assistantAction", { action: "signIn", provider: "cursor" });
      await flushPromises();
      expect(assistantDialogOpen.value).toBe(true);
      // The guide shows the CLI's own sign-in command; orso no longer runs the sign-in.
      expect(useAssistantStore().guideOpen("cursor")).toBe(true);
      expect(calls.some((c) => c.url.includes("/sign-in"))).toBe(false);
    });

    it("uses assistant wording on the empty state", async () => {
      const w = await mountPanel();
      expect(w.text()).toContain("Your assistant edits your site");
      expect(w.text()).not.toContain("The agent edits");
      expect(w.text()).not.toContain("No agent is available");
    });
  });

  it("sends the model picked for a new chat and updates an existing chat's model", async () => {
    const w = await mountPanel();
    const picker = agentPicker(w);
    await picker.open();
    await vi.waitFor(() => expect(picker.items()).toContain("cursor:cursor-smart"));
    await picker.choose("cursor:cursor-smart");
    await send(w, "hi");
    expect(JSON.parse(String(createPosts()[0]!.init.body))).toEqual({ provider: "cursor", model: "cursor-smart" });

    const id = useChatStore().activeChatId("p1")!;
    finish(id, [{ type: "text_delta", session_id: "s", text: "Hello there" }]);
    await vi.waitFor(() => expect(w.text()).toContain("Hello there"));

    await picker.open();
    await picker.choose("cursor:cursor-fast");
    await send(w, "again");
    const model = calls.find((c) => c.method === "POST" && c.url === `${ORIGIN}/api/chat/p1/${id}/model`);
    expect(JSON.parse(String(model!.init.body))).toEqual({ modelId: "cursor-fast" });
    expect(calls.indexOf(model!)).toBeLessThan(calls.indexOf(messagePosts()[1]!));
  });

  it("refreshes the chat list when the history opens", async () => {
    const w = await mountPanel();
    chats.unshift({
      id: "c9",
      provider: "cursor",
      model: null,
      title: "From another tab",
      updatedAt: Date.now(),
      live: true,
      running: false,
    });
    histories.c9 = { chunks: [], provider: "cursor", model: null, running: false };
    await w.find("[data-testid='chat-history-toggle']").trigger("click");
    await vi.waitFor(() => {
      expect(document.body.textContent).toContain("From another tab");
    });
  });

  it("adds a newly created chat to the history without waiting for its turn to end", async () => {
    const w = await mountPanel();
    await send(w, "hi");
    const id = useChatStore().activeChatId("p1")!;
    await vi.waitFor(() => expect(useChatStore().chats.p1?.map((c) => c.id)).toContain(id));
    await w.find("[data-testid='chat-history-toggle']").trigger("click");
    await flushPromises();
    const items = [...document.body.querySelectorAll("[data-testid='chat-history-item']")];
    expect(items).toHaveLength(1);
  });

  it("marks the chat running in the store until chat.turn ends it", async () => {
    const w = await mountPanel();
    const store = useChatStore();
    expect(store.running.p1 ?? null).toBeNull();
    await send(w, "hello");
    const id = store.activeChatId("p1")!;
    expect(store.running.p1).toBe(id);
    finish(id, [{ type: "text_delta", session_id: "s", text: "Done" }]);
    await vi.waitFor(() => expect(store.running.p1).toBeNull());
  });

  it("renders streamed chunks and ends the turn from the stream, without chat.turn", async () => {
    const w = await mountPanel();
    await send(w, "hello");
    const id = useChatStore().activeChatId("p1")!;
    const src = await streamFor(id);
    src.open();
    src.frame({ type: "user_text", session_id: "s", text: "hello" });
    src.frame({ type: "text_delta", session_id: "s", text: "Streamed " });
    src.frame({ type: "text_delta", session_id: "s", text: "reply" });
    await vi.waitFor(() => expect(w.text()).toContain("Streamed reply"));
    expect(w.find("[data-testid='chat-working']").exists()).toBe(true);
    // The optimistic bubble was replaced by the echoed user_text, not added next to it.
    expect(w.findAll("[data-testid='chat-message']")).toHaveLength(2);

    src.frame({ type: "turn_end", session_id: "s", stop_reason: "end_turn" });
    await vi.waitFor(() => expect(w.find("[data-testid='chat-working']").exists()).toBe(false));
  });

  it("acts on a permission that lands between text deltas in the same burst", async () => {
    const w = await mountPanel();
    await send(w, "hello");
    const id = useChatStore().activeChatId("p1")!;
    const src = await streamFor(id);
    src.open();
    src.frame({ type: "user_text", session_id: "s", text: "hello" });
    src.frame({ type: "text_delta", session_id: "s", text: "Working " });
    src.frame({ type: "permission", session_id: "s", request_id: "9", tool_call: { toolCallId: "t9", title: "Read a.md" }, options: [] });
    src.frame({ type: "text_delta", session_id: "s", text: "on it" });
    await vi.waitFor(() => expect(w.find("[data-testid='chat-approval']").exists()).toBe(true));
    expect(w.get("[data-testid='chat-approval-title']").text()).toBe("Read a.md");
    src.frame({ type: "turn_end", session_id: "s", stop_reason: "end_turn" });
    await vi.waitFor(() => expect(w.find("[data-testid='chat-approval']").exists()).toBe(false));
  });

  it("keeps the streaming tail mounted while the window is trimmed above", async () => {
    chats = [{ id: "c1", provider: "cursor", model: null, title: "Huge chat", updatedAt: 1, live: true, running: true }];
    histories.c1 = {
      provider: "cursor", model: null, running: true,
      // 62 messages: just over the 60 cap, so the tail trims (a bigger chat only makes the test slower).
      chunks: Array.from({ length: 31 }, (_, i) => [
        { type: "user_text", session_id: "s", text: `Prompt ${i}` },
        { type: "text_delta", session_id: "s", text: `Reply ${i}` },
      ]).flat(),
    };
    useChatStore().setActive("p1", "c1");
    const w = await mountPanel();
    const viewport = w.get<HTMLElement>("[data-testid='chat-viewport']");
    for (let i = 0; i < 6; i++) {
      viewport.element.scrollTop = 0;
      await viewport.trigger("scroll");
    }
    expect(w.find("[data-testid='chat-jump-latest']").exists()).toBe(true);
    const src = await streamFor("c1");
    // No open(): the replay-skip would swallow these live frames as duplicates.
    src.frame({ type: "user_text", session_id: "s", text: "Fresh prompt" });
    src.frame({ type: "text_delta", session_id: "s", text: "Fresh reply" });
    await vi.waitFor(() => expect(w.text()).toContain("Fresh reply"));
  });

  it("drops a streamed approval once its tool runs, and clears approvals at turn end", async () => {
    const w = await mountPanel();
    await send(w, "hello");
    const id = useChatStore().activeChatId("p1")!;
    const src = await streamFor(id);
    src.open();
    src.frame({ type: "user_text", session_id: "s", text: "hello" });
    src.frame({ type: "permission", session_id: "s", request_id: "1", tool_call: { toolCallId: "t1", title: "Read a.md" }, options: [] });
    src.frame({ type: "permission", session_id: "s", request_id: "2", tool_call: { toolCallId: "t2", title: "Read b.md" }, options: [] });
    await vi.waitFor(() => expect(w.get("[data-testid='chat-approval']").text()).toContain("1 more waiting"));
    // Answered elsewhere: the tool ran, so its card goes.
    src.frame({ type: "tool_call_update", session_id: "s", tool_call: { toolCallId: "t1", status: "completed" } });
    await vi.waitFor(() => expect(w.get("[data-testid='chat-approval-title']").text()).toBe("Read b.md"));
    expect(w.get("[data-testid='chat-approval']").text()).not.toContain("more waiting");
    src.frame({ type: "turn_end", session_id: "s", stop_reason: "end_turn" });
    await vi.waitFor(() => expect(w.find("[data-testid='chat-approval']").exists()).toBe(false));
  });

  it("shows no approval card for streamed requests when auto-approve is on", async () => {
    useProjectsStore().projects = [{ id: "p1", name: "p1", port: 1, autoApprove: true } as never];
    const w = await mountPanel();
    await send(w, "hello");
    const id = useChatStore().activeChatId("p1")!;
    const src = await streamFor(id);
    src.open();
    src.frame({ type: "user_text", session_id: "s", text: "hello" });
    src.frame({ type: "permission", session_id: "s", request_id: "1", tool_call: { toolCallId: "t1", title: "Read a.md" }, options: [] });
    src.frame({ type: "text_delta", session_id: "s", text: "Still going" });
    await vi.waitFor(() => expect(w.text()).toContain("Still going"));
    expect(w.find("[data-testid='chat-approval']").exists()).toBe(false);
  });

  it("opens the stream with after= so history already on screen is not re-applied", async () => {
    chats = [{ id: "c1", provider: "cursor", model: null, title: "Chat", updatedAt: 1, live: true, running: false }];
    histories.c1 = {
      provider: "cursor", model: null, running: false,
      chunks: [
        { type: "user_text", session_id: "s", text: "hi" },
        { type: "text_delta", session_id: "s", text: "Hello there" },
      ],
    };
    useChatStore().setActive("p1", "c1");
    const w = await mountPanel();
    const src = await streamFor("c1");
    expect(src.url).toContain("after=2");
    src.open();
    // Daemon skipped the prefix; only a live delta arrives.
    src.frame({ type: "text_delta", session_id: "s", text: " more" });
    await flushPromises();
    expect(w.findAll("[data-testid='chat-message']")).toHaveLength(2);
    expect(w.text()).toContain("Hello there more");
  });

  it("closes the old chat's stream when another chat opens", async () => {
    chats = [
      { id: "c1", provider: "cursor", model: null, title: "One", updatedAt: 2, live: true, running: false },
      { id: "c2", provider: "cursor", model: null, title: "Two", updatedAt: 1, live: true, running: false },
    ];
    histories.c1 = { provider: "cursor", model: null, running: false, chunks: [] };
    histories.c2 = { provider: "cursor", model: null, running: false, chunks: [] };
    useChatStore().setActive("p1", "c1");
    await mountPanel();
    const first = await streamFor("c1");
    useChatStore().setActive("p1", "c2");
    await vi.waitFor(() => expect(first.closed).toBe(true));
    await streamFor("c2");
  });

  it("stops the running turn on the daemon and clears the spinner when it ends", async () => {
    const w = await mountPanel();
    await send(w, "hi");
    const id = useChatStore().activeChatId("p1")!;
    await vi.waitFor(() => expect(w.find("[data-testid='chat-stop']").exists()).toBe(true));
    await w.find("[data-testid='chat-stop']").trigger("click");
    await vi.waitFor(() =>
      expect(calls.some((c) => c.method === "POST" && c.url === `${ORIGIN}/api/chat/p1/${id}/stop`)).toBe(true),
    );
    finish(id, [{ type: "text_delta", session_id: "s", text: "Stopped" }]);
    await vi.waitFor(() => expect(w.find("[data-testid='chat-stop']").exists()).toBe(false));
  });

  it("queues a follow-up on Enter and sends it after the active turn ends", async () => {
    const w = await mountPanel();
    await send(w, "hi");
    const id = useChatStore().activeChatId("p1")!;
    await vi.waitFor(() => expect(w.find("[data-testid='chat-stop']").exists()).toBe(true));
    await typeIntoPrompt(w, "next");
    await w.get("[data-testid='chat-input']").trigger("keydown", { key: "Enter" });
    await flushPromises();
    expect(messagePosts()).toHaveLength(1);
    expect(promptText(w)).toBe("");
    expect(w.get("[data-testid='chat-queued']").text()).toContain("next");
    finish(id, [{ type: "turn_end", session_id: "s", stop_reason: "end_turn" }]);
    await vi.waitFor(() => expect(messagePosts()).toHaveLength(2));
    expect(textOf(messagePosts()[1]!)).toBe("next");
    expect(w.find("[data-testid='chat-queued']").exists()).toBe(false);
  });

  it("keeps queued messages in order and lets one be removed before sending", async () => {
    const w = await mountPanel();
    await send(w, "first");
    const id = useChatStore().activeChatId("p1")!;
    for (const text of ["second", "third", "fourth"]) {
      await typeIntoPrompt(w, text);
      await w.get("[data-testid='chat-queue']").trigger("click");
    }
    expect(messagePosts()).toHaveLength(1);
    expect(w.findAll("[data-testid='chat-queued-item']").map(item => item.text())).toEqual([
      expect.stringContaining("second"), expect.stringContaining("third"), expect.stringContaining("fourth"),
    ]);
    await w.findAll("[data-testid='chat-queued-remove']")[1]!.trigger("click");
    finish(id, [{ type: "turn_end", session_id: "s", stop_reason: "end_turn" }]);
    await vi.waitFor(() => expect(messagePosts()).toHaveLength(2));
    expect(textOf(messagePosts()[1]!)).toBe("second");
    finish(id, [{ type: "turn_end", session_id: "s", stop_reason: "end_turn" }]);
    await vi.waitFor(() => expect(messagePosts()).toHaveLength(3));
    expect(textOf(messagePosts()[2]!)).toBe("fourth");
  });

  it("sends a selected queued message next when the current turn finishes", async () => {
    const w = await mountPanel();
    await send(w, "first");
    const id = useChatStore().activeChatId("p1")!;
    for (const text of ["second", "third"]) {
      await typeIntoPrompt(w, text);
      await w.get("[data-testid='chat-queue']").trigger("click");
    }
    const sendButtons = w.findAll("[data-testid='chat-queued-send']");
    expect(sendButtons[1]!.attributes("aria-label")).toBe("Send queued message: third");
    await sendButtons[1]!.trigger("click");
    expect(messagePosts()).toHaveLength(1);
    finish(id, [{ type: "turn_end", session_id: "s", stop_reason: "end_turn" }]);
    await vi.waitFor(() => expect(messagePosts()).toHaveLength(2));
    expect(textOf(messagePosts()[1]!)).toBe("third");
    finish(id, [{ type: "turn_end", session_id: "s", stop_reason: "end_turn" }]);
    await vi.waitFor(() => expect(messagePosts()).toHaveLength(3));
    expect(textOf(messagePosts()[2]!)).toBe("second");
  });

  it("pauses queued prompts when the running turn is stopped", async () => {
    const w = await mountPanel();
    await send(w, "first");
    const id = useChatStore().activeChatId("p1")!;
    await typeIntoPrompt(w, "next");
    await w.get("[data-testid='chat-queue']").trigger("click");
    await w.get("[data-testid='chat-stop']").trigger("click");
    finish(id, [{ type: "turn_end", session_id: "s", stop_reason: "cancelled" }]);
    await flushPromises();
    expect(messagePosts()).toHaveLength(1);
    expect(w.get("[data-testid='chat-queued']").text()).toContain("next");
    await w.get("[data-testid='chat-resume']").trigger("click");
    await vi.waitFor(() => expect(messagePosts()).toHaveLength(2));
    expect(textOf(messagePosts()[1]!)).toBe("next");
  });

  it("drains the rest of the queue one by one after Resume from Stop", async () => {
    const w = await mountPanel();
    await send(w, "first");
    const id = useChatStore().activeChatId("p1")!;
    for (const text of ["second", "third", "fourth"]) {
      await typeIntoPrompt(w, text);
      await w.get("[data-testid='chat-queue']").trigger("click");
    }
    await w.get("[data-testid='chat-stop']").trigger("click");
    finish(id, [{ type: "turn_end", session_id: "s", stop_reason: "cancelled" }]);
    await flushPromises();
    expect(messagePosts()).toHaveLength(1);
    expect(w.find("[data-testid='chat-resume']").exists()).toBe(true);
    await w.get("[data-testid='chat-resume']").trigger("click");
    await vi.waitFor(() => expect(messagePosts()).toHaveLength(2));
    expect(textOf(messagePosts()[1]!)).toBe("second");
    finish(id, [{ type: "turn_end", session_id: "s", stop_reason: "end_turn" }]);
    await vi.waitFor(() => expect(messagePosts()).toHaveLength(3));
    expect(textOf(messagePosts()[2]!)).toBe("third");
    finish(id, [{ type: "turn_end", session_id: "s", stop_reason: "end_turn" }]);
    await vi.waitFor(() => expect(messagePosts()).toHaveLength(4));
    expect(textOf(messagePosts()[3]!)).toBe("fourth");
    expect(w.find("[data-testid='chat-queued']").exists()).toBe(false);
  });

  it("releases a paused queue when a new message is sent", async () => {
    const w = await mountPanel();
    await send(w, "first");
    const id = useChatStore().activeChatId("p1")!;
    await typeIntoPrompt(w, "held");
    await w.get("[data-testid='chat-queue']").trigger("click");
    await w.get("[data-testid='chat-stop']").trigger("click");
    finish(id, [{ type: "turn_end", session_id: "s", stop_reason: "cancelled" }]);
    await flushPromises();
    expect(messagePosts()).toHaveLength(1);
    expect(w.get("[data-testid='chat-queued']").text()).toContain("held");
    await typeIntoPrompt(w, "fresh");
    await w.get("[data-testid='chat-send']").trigger("click");
    await flushPromises();
    await vi.waitFor(() => expect(messagePosts()).toHaveLength(2));
    expect(textOf(messagePosts()[1]!)).toBe("held");
    finish(id, [{ type: "turn_end", session_id: "s", stop_reason: "end_turn" }]);
    await vi.waitFor(() => expect(messagePosts()).toHaveLength(3));
    expect(textOf(messagePosts()[2]!)).toBe("fresh");
  });

  it("preserves a held queue across panel remount until Resume", async () => {
    const w = await mountPanel();
    await send(w, "first");
    const id = useChatStore().activeChatId("p1")!;
    await typeIntoPrompt(w, "next");
    await w.get("[data-testid='chat-queue']").trigger("click");
    await w.get("[data-testid='chat-stop']").trigger("click");
    finish(id, [{ type: "turn_end", session_id: "s", stop_reason: "cancelled" }]);
    await flushPromises();
    expect(messagePosts()).toHaveLength(1);
    w.unmount();
    const reopened = await mountPanel();
    await flushPromises();
    expect(messagePosts()).toHaveLength(1);
    expect(reopened.get("[data-testid='chat-queued']").text()).toContain("next");
    await reopened.get("[data-testid='chat-resume']").trigger("click");
    await vi.waitFor(() => expect(messagePosts()).toHaveLength(2));
  });

  it("releases the hold when a new prompt is queued after Stop", async () => {
    const w = await mountPanel();
    await send(w, "first");
    const id = useChatStore().activeChatId("p1")!;
    await w.get("[data-testid='chat-stop']").trigger("click");
    await typeIntoPrompt(w, "next");
    await w.get("[data-testid='chat-queue']").trigger("click");
    finish(id, [{ type: "turn_end", session_id: "s", stop_reason: "cancelled" }]);
    await vi.waitFor(() => expect(messagePosts()).toHaveLength(2));
    expect(textOf(messagePosts()[1]!)).toBe("next");
  });

  it("keeps a failed queued prompt for retry", async () => {
    const w = await mountPanel();
    await send(w, "first");
    const id = useChatStore().activeChatId("p1")!;
    await typeIntoPrompt(w, "next");
    await w.get("[data-testid='chat-queue']").trigger("click");
    messageFailure = json({ error: { code: "UNKNOWN", message: "temporary failure" } }, 500);
    finish(id, [{ type: "turn_end", session_id: "s", stop_reason: "end_turn" }]);
    await vi.waitFor(() => expect(w.find("[data-testid='chat-error']").exists()).toBe(true));
    expect(messagePosts()).toHaveLength(2);
    expect(w.get("[data-testid='chat-queued']").text()).toContain("next");
    messageFailure = null;
    await w.get("[data-testid='chat-resume']").trigger("click");
    await vi.waitFor(() => expect(messagePosts()).toHaveLength(3));
    expect(textOf(messagePosts()[2]!)).toBe("next");
  });

  it("queues an uploaded attachment with its prompt", async () => {
    const w = await mountPanel();
    await send(w, "first");
    const id = useChatStore().activeChatId("p1")!;
    const input = w.get<HTMLInputElement>("[data-testid='chat-attach-input']");
    Object.defineProperty(input.element, "files", { value: [new File(["image"], "cat.png", { type: "image/png" })], configurable: true });
    await input.trigger("change");
    await vi.waitFor(() => expect(w.find("[data-testid='chat-attachment']").exists()).toBe(true));
    await typeIntoPrompt(w, "use this");
    await w.get("[data-testid='chat-queue']").trigger("click");
    expect(messagePosts()).toHaveLength(1);
    finish(id, [{ type: "turn_end", session_id: "s", stop_reason: "end_turn" }]);
    await vi.waitFor(() => expect(messagePosts()).toHaveLength(2));
    expect(textOf(messagePosts()[1]!)).toContain("use this\n/state/p1/attachments/abc123.png");
  });

  it("keeps a queue with its chat and sends it after that chat finishes in the background", async () => {
    const w = await mountPanel();
    await send(w, "first");
    const id = useChatStore().activeChatId("p1")!;
    await typeIntoPrompt(w, "next");
    await w.get("[data-testid='chat-queue']").trigger("click");
    useChatStore().newChat("p1");
    await flushPromises();
    expect(w.find("[data-testid='chat-queued']").exists()).toBe(false);
    finish(id, [{ type: "turn_end", session_id: "s", stop_reason: "end_turn" }]);
    await vi.waitFor(() => expect(messagePosts()).toHaveLength(2));
    expect(textOf(messagePosts()[1]!)).toBe("next");
    useChatStore().setActive("p1", id);
    await flushPromises();
    expect(messagePosts()).toHaveLength(2);
  });

  it("drains the old chat if selection changes while its turn-end reload is pending", async () => {
    const w = await mountPanel();
    await send(w, "first");
    const id = useChatStore().activeChatId("p1")!;
    await typeIntoPrompt(w, "next");
    await w.get("[data-testid='chat-queue']").trigger("click");
    let release!: () => void;
    historyGate = new Promise<void>(resolve => { release = resolve; });
    finish(id, [{ type: "turn_end", session_id: "s", stop_reason: "end_turn" }]);
    useChatStore().newChat("p1");
    release();
    await vi.waitFor(() => expect(messagePosts()).toHaveLength(2));
    expect(textOf(messagePosts()[1]!)).toBe("next");
  });

  it("runs turns in two chats independently", async () => {
    const w = await mountPanel();
    await send(w, "first chat");
    const first = useChatStore().activeChatId("p1")!;
    useChatStore().newChat("p1");
    await flushPromises();
    await send(w, "second chat");
    const second = useChatStore().activeChatId("p1")!;
    expect(second).not.toBe(first);
    expect(messagePosts().map(textOf)).toEqual(["first chat", "second chat"]);
    expect(useChatStore().runningChatIds("p1").sort()).toEqual([first, second].sort());

    finish(first, [{ type: "turn_end", session_id: "s", stop_reason: "end_turn" }]);
    await vi.waitFor(() => expect(useChatStore().runningChatIds("p1")).toEqual([second]));
    expect(w.find("[data-testid='chat-stop']").exists()).toBe(true);
  });

  it("allows another chat to send while the first chat's POST is pending", async () => {
    let release!: () => void;
    messageGate = new Promise<void>(resolve => { release = resolve; });
    const w = await mountPanel();
    await typeIntoPrompt(w, "first chat");
    await w.get("[data-testid='chat-send']").trigger("click");
    await vi.waitFor(() => expect(messagePosts()).toHaveLength(1));
    const first = useChatStore().activeChatId("p1")!;
    useChatStore().newChat("p1");
    await flushPromises();
    await typeIntoPrompt(w, "second chat");
    await w.get("[data-testid='chat-send']").trigger("click");
    await vi.waitFor(() => expect(messagePosts()).toHaveLength(2));
    expect(textOf(messagePosts()[1]!)).toBe("second chat");
    expect(useChatStore().activeChatId("p1")).not.toBe(first);
    release();
    await flushPromises();
    expect(w.text()).not.toContain("first chat");
  });

  it("finishes creating a draft in its own session after another chat is selected", async () => {
    chats = [{ id: "existing", provider: "claude", model: null, title: "Existing", updatedAt: 1, live: true, running: false }];
    histories.existing = { chunks: [], provider: "claude", model: null, running: false };
    const draft = useChatStore().newChat("p1");
    let release!: () => void;
    createGate = new Promise<void>(resolve => { release = resolve; });
    const w = await mountPanel();
    await typeIntoPrompt(w, "draft prompt");
    await w.get("[data-testid='chat-send']").trigger("click");
    await vi.waitFor(() => expect(createPosts()).toHaveLength(1));
    useChatStore().setActive("p1", "existing");
    await flushPromises();
    release();
    await vi.waitFor(() => expect(messagePosts()).toHaveLength(1));
    expect(useChatStore().activeChatId("p1")).toBe("existing");
    expect(messagePosts()[0]!.url).toContain("/c1/message");
    expect(w.text()).not.toContain("draft prompt");
    expect(useChatStore().queued.p1?.[draft]).toBeUndefined();
  });

  it("recovers a queued prompt after reconnecting when the turn event was missed", async () => {
    const w = await mountPanel();
    await send(w, "first");
    const id = useChatStore().activeChatId("p1")!;
    await typeIntoPrompt(w, "next");
    await w.get("[data-testid='chat-queue']").trigger("click");
    histories[id]!.running = false;
    h.daemon.simulateReconnect();
    await vi.waitFor(() => expect(messagePosts()).toHaveLength(2));
    expect(textOf(messagePosts()[1]!)).toBe("next");
  });

  it("is busy until the draft's history check finishes, and while a turn runs", async () => {
    let release!: () => void;
    historyGate = new Promise((r) => (release = r));
    const w = mount(ChatPanel, { props: { projectId: "p1", active: true }, attachTo: document.body });
    const vm = w.vm as unknown as { busy: boolean; send(t: string): Promise<void> };
    expect(vm.busy).toBe(true);
    release();
    await flushPromises();
    expect(vm.busy).toBe(false);
    void vm.send("hi");
    expect(vm.busy).toBe(true);
    await vi.waitFor(() => expect(w.find("[data-testid='chat-stop']").exists()).toBe(true));
    expect(vm.busy).toBe(true);
  });

  it("offers three suggestions on an empty chat that fill the input", async () => {
    const w = await mountPanel();
    const suggestions = w.findAll("[data-testid='chat-suggestion']");
    expect(suggestions.map((s) => s.text())).toEqual([
      "Write a new blog post about our latest update",
      "Make the homepage headline punchier",
      "Fix typos on the About page",
    ]);
    await suggestions[1]!.trigger("click");
    expect(promptText(w)).toBe(
      "Make the homepage headline punchier",
    );
    expect(createPosts()).toHaveLength(0);
  });

  it("shows a refused turn's message in an alert", async () => {
    messageFailure = json({ error: { code: "CONFLICT", message: "A chat turn is already running" } }, 409);
    const w = await mountPanel();
    await send(w, "hi");
    await vi.waitFor(() => expect(w.find("[data-testid='chat-error']").exists()).toBe(true));
    expect(w.find("[data-testid='chat-error']").text()).toBe("A chat turn is already running");
    expect(useChatStore().running.p1 ?? null).toBeNull();
    messageFailure = null;
    await typeIntoPrompt(w, "try again");
    await w.get("[data-testid='chat-send']").trigger("click");
    await vi.waitFor(() => expect(messagePosts()).toHaveLength(2));
    expect(textOf(messagePosts()[1]!)).toBe("try again");
  });

  describe("on the Live site", () => {
    const refused = () => json({ error: { code: "CHANGE_REQUIRED", message: "Start a change first" } }, 409);
    const createdDrafts = () => calls.filter((c) => c.method === "POST" && c.url === `${ORIGIN}/api/changes`).map((c) => JSON.parse(String(c.init.body)));
    const PROMPT = "Make the homepage hero shorter and punchier please";
    beforeEach(() => { useChangesStore().projectId = "p1"; });

    it("a message starts a draft named after it, then is sent once, asking nothing", async () => {
      liveSite = refused;
      const w = await mountPanel();
      await send(w, PROMPT);
      await vi.waitFor(() => expect(messagePosts()).toHaveLength(2));
      expect(createdDrafts()).toEqual([{ project: "p1", title: "Make the homepage hero shorter and…" }]);
      // Both posts are the same message to the same chat; the first was refused.
      expect(messagePosts()[1]!.url).toBe(messagePosts()[0]!.url);
      expect(textOf(messagePosts()[1]!)).toBe(textOf(messagePosts()[0]!));
      const [id] = Object.keys(histories);
      expect(histories[id!]!.chunks.filter((c) => c.type === "user_text")).toHaveLength(1);
      expect(document.body.querySelector("[role=dialog]")).toBeNull();
      expect(w.find("[data-testid='chat-error']").exists()).toBe(false);
      expect(promptText(w)).toBe("");
    });

    it("a queued message starts a draft and is sent once", async () => {
      const w = await mountPanel();
      await send(w, "first");
      const id = useChatStore().activeChatId("p1")!;
      await typeIntoPrompt(w, PROMPT);
      await w.get("[data-testid='chat-queue']").trigger("click");
      liveSite = refused;
      finish(id, [{ type: "turn_end", session_id: "s", stop_reason: "end_turn" }]);
      await vi.waitFor(() => expect(messagePosts()).toHaveLength(3));
      await flushPromises();
      expect(createdDrafts()).toEqual([{ project: "p1", title: "Make the homepage hero shorter and…" }]);
      expect(histories[id]!.chunks.filter((c) => c.type === "user_text").map((c) => splitPageContext(String(c.text)).text)).toEqual(["first", PROMPT]);
      expect(w.findAll("[data-testid='chat-queued-item']")).toHaveLength(0);
    });

    it("a message queued in another chat starts a draft and is sent once", async () => {
      const w = await mountPanel();
      await send(w, "first");
      const id = useChatStore().activeChatId("p1")!;
      await typeIntoPrompt(w, PROMPT);
      await w.get("[data-testid='chat-queue']").trigger("click");
      useChatStore().newChat("p1");
      await flushPromises();
      liveSite = refused;
      finish(id, [{ type: "turn_end", session_id: "s", stop_reason: "end_turn" }]);
      await vi.waitFor(() => expect(messagePosts()).toHaveLength(3));
      expect(createdDrafts()).toEqual([{ project: "p1", title: "Make the homepage hero shorter and…" }]);
      expect(histories[id]!.chunks.filter((c) => c.type === "user_text").map((c) => splitPageContext(String(c.text)).text)).toEqual(["first", PROMPT]);
      expect(useChatStore().isQueuePaused("p1", id)).toBe(false);
    });

    it("names the draft from the typed words, not the page context or attached files around them", async () => {
      liveSite = refused;
      const w = await mountPanel();
      void (w.vm as unknown as { send(t: string): Promise<void> }).send(
        "[page-context]\ntab: preview\npath: /\n[/page-context]\nUse this photo\n/state/p1/attachments/0123456789abcdef.png",
      );
      await vi.waitFor(() => expect(messagePosts()).toHaveLength(2));
      expect(createdDrafts()).toEqual([{ project: "p1", title: "Use this photo" }]);
    });

    it("a draft that can't start says why and puts the message back in the composer", async () => {
      liveSite = refused;
      draftFailure = json({ error: { code: "UNKNOWN", message: "Couldn't reach GitHub" } }, 500);
      const w = await mountPanel();
      await send(w, PROMPT);
      await vi.waitFor(() => expect(w.find("[data-testid='chat-error']").exists()).toBe(true));
      expect(w.get("[data-testid='chat-error']").text()).toBe("Couldn't reach GitHub");
      expect(promptText(w)).toBe(PROMPT);
      expect(messagePosts()).toHaveLength(1);
    });

    it("a message whose draft can't start goes back above what was typed since", async () => {
      liveSite = refused;
      draftFailure = json({ error: { code: "UNKNOWN", message: "Couldn't reach GitHub" } }, 500);
      const w = await mountPanel();
      let release!: () => void;
      messageGate = new Promise<void>((resolve) => { release = resolve; });
      await send(w, PROMPT);
      await vi.waitFor(() => expect(messagePosts()).toHaveLength(1));
      await typeIntoPrompt(w, "And the footer");
      release();
      await vi.waitFor(() => expect(w.find("[data-testid='chat-error']").exists()).toBe(true));
      const id = useChatStore().activeChatId("p1")!;
      expect(useChatStore().draft("p1", id)).toBe(`${PROMPT}\n\nAnd the footer`);
    });

    it("a queued message whose draft can't start stays in the queue only", async () => {
      const w = await mountPanel();
      await send(w, "first");
      const id = useChatStore().activeChatId("p1")!;
      await typeIntoPrompt(w, PROMPT);
      await w.get("[data-testid='chat-queue']").trigger("click");
      liveSite = refused;
      draftFailure = json({ error: { code: "UNKNOWN", message: "Couldn't reach GitHub" } }, 500);
      finish(id, [{ type: "turn_end", session_id: "s", stop_reason: "end_turn" }]);
      await vi.waitFor(() => expect(w.find("[data-testid='chat-error']").exists()).toBe(true));
      expect(w.findAll("[data-testid='chat-queued-item']")).toHaveLength(1);
      expect(promptText(w)).toBe("");
    });
  });

  it("starts an empty chat with a new active id", async () => {
    histories["c-old"] = {
      chunks: [{ type: "user_text", session_id: "s", text: "Earlier question" }],
      provider: "claude",
      model: null,
      running: false,
    };
    chats = [
      { id: "c-old", provider: "claude", model: null, title: "Old chat", updatedAt: 1, live: false, running: false },
    ];
    useChatStore().setActive("p1", "c-old");
    const w = await mountPanel();
    expect(w.text()).toContain("Earlier question");
    await w.find("[data-testid='chat-new']").trigger("click");
    await flushPromises();
    const id = useChatStore().activeChatId("p1");
    expect(id).not.toBe("c-old");
    expect(id).toBeTruthy();
    expect(w.text()).not.toContain("Earlier question");
    expect(w.findAll("[data-testid='chat-suggestion']")).toHaveLength(3);
  });

  it("uses the app background whether docked or floating", async () => {
    const docked = mount(ChatPanel, {
      props: { projectId: "p1", active: true, layout: "sidebar" },
      attachTo: document.body,
    });
    await flushPromises();
    expect(docked.get("[data-testid='chat-panel']").classes()).toContain("bg-transparent");
    expect(docked.get("[data-testid='chat-panel']").classes()).not.toContain("bg-card");
    docked.unmount();

    const floating = mount(ChatPanel, {
      props: { projectId: "p1", active: true, layout: "floating" },
      attachTo: document.body,
    });
    await flushPromises();
    expect(floating.get("[data-testid='chat-panel']").classes()).toContain("bg-transparent");
    floating.unmount();
  });

  it("keeps history and new-chat when floating, and leaves docking to the card around it", async () => {
    const w = mount(ChatPanel, {
      props: { projectId: "p1", active: true, layout: "floating" },
      attachTo: document.body,
    });
    await flushPromises();
    expect(w.find("[data-testid='chat-new']").exists()).toBe(true);
    expect(w.find("[data-testid='agent-pop-out']").exists()).toBe(false);
  });

  it("pops the docked chat out into the floating window", async () => {
    const w = mount(ChatPanel, { props: { projectId: "p1", active: true }, attachTo: document.body });
    await flushPromises();
    expect(w.find("[data-testid='agent-dock-sidebar']").exists()).toBe(false);
    const layout = useChatPanelLayout();
    layout.set("sidebar");
    await w.get("[data-testid='agent-pop-out']").trigger("click");
    expect(layout.layout.value).toBe("floating");
    expect(localStorage.getItem(PANEL_LAYOUT_KEY)).toBeNull();
  });

  it("loads a chat picked from the history", async () => {
    histories["c-old"] = {
      chunks: [
        { type: "user_text", session_id: "s", text: "Earlier question" },
        { type: "text_delta", session_id: "s", text: "Earlier answer" },
      ],
      provider: "claude",
      model: null,
      running: false,
    };
    chats = [
      { id: "c-old", provider: "claude", model: null, title: "Old chat", updatedAt: 1, live: false, running: false },
    ];
    const w = await mountPanel();
    await w.find("[data-testid='chat-history-toggle']").trigger("click");
    await flushPromises();
    const list = document.body.querySelector("[data-testid='chat-history']")!;
    const item = [...list.querySelectorAll<HTMLButtonElement>("[data-testid='chat-history-item']")].find((b) =>
      b.textContent?.includes("Old chat"),
    )!;
    item.click();
    await flushPromises();
    expect(calls.some((c) => c.method === "GET" && c.url === `${ORIGIN}/api/chat/p1/c-old`)).toBe(true);
    expect(useChatStore().activeChatId("p1")).toBe("c-old");
    await vi.waitFor(() => expect(w.text()).toContain("Earlier answer"));
    expect(agentPicker(w).provider()).toBe("claude");
  });

  it("deletes a chat from the history after confirming", async () => {
    chats = [
      { id: "c-old", provider: "claude", model: null, title: "Old chat", updatedAt: 1, live: false, running: false },
    ];
    histories["c-old"] = { chunks: [], provider: "claude", model: null, running: false };
    const w = await mountPanel();
    await w.find("[data-testid='chat-history-toggle']").trigger("click");
    await flushPromises();
    const list = document.body.querySelector("[data-testid='chat-history']")!;
    const del = list.querySelector<HTMLButtonElement>("[data-testid='chat-history-delete']")!;
    expect(del.getAttribute("aria-label")).toBe("Delete Old chat");
    del.click();
    await flushPromises();
    const deletes = () => calls.filter((c) => c.method === "DELETE" && c.url === `${ORIGIN}/api/chat/p1/c-old`);
    expect(deletes()).toHaveLength(0);
    document.body.querySelector<HTMLButtonElement>("[data-testid='chat-delete-confirm']")!.click();
    await vi.waitFor(() => expect(deletes()).toHaveLength(1));
    await vi.waitFor(() => expect(useChatStore().chats.p1).toEqual([]));
  });

  it("resumes a turn still running when the chat loads", async () => {
    histories["c-live"] = {
      chunks: [{ type: "user_text", session_id: "s", text: "Go" }],
      provider: "cursor",
      model: null,
      running: true,
    };
    chats = [
      { id: "c-live", provider: "cursor", model: null, title: null, updatedAt: 1, live: true, running: true },
    ];
    useChatStore().setActive("p1", "c-live");
    const w = await mountPanel();
    await vi.waitFor(() => expect(w.find("[data-testid='chat-stop']").exists()).toBe(true));
    expect(useChatStore().running.p1).toBe("c-live");
    finish("c-live", [{ type: "text_delta", session_id: "s", text: "Hello there" }]);
    await vi.waitFor(() => expect(w.text()).toContain("Hello there"));
    expect(w.find("[data-testid='chat-stop']").exists()).toBe(false);
  });

  it("shows a loading indicator while the conversation loads", async () => {
    let release!: () => void;
    historyGate = new Promise((r) => (release = r));
    const w = await mountPanel();
    expect(w.find("[data-testid='chat-loading']").exists()).toBe(true);
    expect(w.find("[data-testid='chat-suggestion']").exists()).toBe(false);
    release();
    await flushPromises();
    expect(w.find("[data-testid='chat-loading']").exists()).toBe(false);
    expect(w.findAll("[data-testid='chat-suggestion']")).toHaveLength(3);
  });

  it("keeps the typed text and disables Send while the history loads", async () => {
    let release!: () => void;
    historyGate = new Promise((r) => (release = r));
    const w = await mountPanel();
    await typeIntoPrompt(w, "hi");
    const sendButton = w.find<HTMLButtonElement>("[data-testid='chat-send']");
    expect(sendButton.element.disabled).toBe(true);
    await sendButton.trigger("click");
    await flushPromises();
    expect(promptText(w)).toBe("hi");
    expect(createPosts()).toHaveLength(0);
    release();
    await flushPromises();
    expect(w.find<HTMLButtonElement>("[data-testid='chat-send']").element.disabled).toBe(false);
  });

  it("queues an exposed send until the history has loaded", async () => {
    let release!: () => void;
    historyGate = new Promise((r) => (release = r));
    const w = mount(ChatPanel, { props: { projectId: "p1", active: true }, attachTo: document.body });
    const sent = (w.vm as unknown as { send(t: string): Promise<void> }).send("hi");
    await flushPromises();
    expect(messagePosts()).toHaveLength(0);
    release();
    await sent;
    await flushPromises();
    expect(messagePosts()).toHaveLength(1);
    expect(textOf(messagePosts()[0]!)).toBe("hi");
  });

  it("exposes insert and send for the outbox", async () => {
    const w = await mountPanel();
    const vm = w.vm as unknown as { insert(t: string): void; send(t: string): Promise<void> };
    vm.insert("Fix the footer");
    await flushPromises();
    expect(promptText(w)).toBe("Fix the footer");
    await vm.send("Ship it");
    await vi.waitFor(() => expect(messagePosts()).toHaveLength(1));
    expect(textOf(messagePosts()[0]!)).toBe("Ship it");
  });

  it("shows a working indicator and leaves room under the last message while a turn runs", async () => {
    const w = await mountPanel();
    expect(w.find("[data-testid='chat-working']").exists()).toBe(false);
    await send(w, "hi");
    await vi.waitFor(() => expect(w.find("[data-testid='chat-working']").exists()).toBe(true));
    expect(w.find("[data-testid='chat-working']").text()).toBe("Working on it…");
    // The running text shimmers through Nuxt UI's UChatShimmer.
    expect(w.find("[data-testid='chat-working'] [data-slot='base']").text()).toBe("Working on it…");
    expect(w.find("[data-testid='chat-messages']").classes()).toContain("pb-10");
    const id = useChatStore().activeChatId("p1")!;
    finish(id, [{ type: "text_delta", session_id: "s", text: "Done" }]);
    await vi.waitFor(() => expect(w.find("[data-testid='chat-working']").exists()).toBe(false));
    expect(w.find("[data-testid='chat-messages']").classes()).not.toContain("pb-10");
  });

  it("reloads only the active chat when chat.turn fires", async () => {
    histories["c-old"] = {
      chunks: [{ type: "user_text", session_id: "s", text: "Earlier question" }],
      provider: "claude",
      model: null,
      running: false,
    };
    histories["c-other"] = {
      chunks: [{ type: "user_text", session_id: "s", text: "Other" }],
      provider: "claude",
      model: null,
      running: false,
    };
    chats = [
      { id: "c-old", provider: "claude", model: null, title: "Old chat", updatedAt: 1, live: false, running: false },
    ];
    useChatStore().setActive("p1", "c-old");
    const w = await mountPanel();
    expect(w.text()).toContain("Earlier question");
    const before = calls.length;
    h.daemon.emit({ type: "chat.turn", projectId: "p1", chatId: "c-other" });
    await flushPromises();
    expect(calls.slice(before).some((c) => c.url === `${ORIGIN}/api/chat/p1/c-other`)).toBe(false);
    histories["c-old"]!.chunks.push({ type: "text_delta", session_id: "s", text: "Earlier answer" });
    h.daemon.emit({ type: "chat.turn", projectId: "p1", chatId: "c-old" });
    await vi.waitFor(() => expect(w.text()).toContain("Earlier answer"));
  });

  it("fades the message list at its edges under a borderless header", async () => {
    const w = await mountPanel();
    await send(w, "hi");
    await vi.waitFor(() => expect(w.find("[data-testid='chat-viewport']").exists()).toBe(true));
    // Overlays, not a scroll-driven mask: a mask repaints the whole transcript on every scroll frame.
    expect(w.find("[data-testid='chat-viewport']").classes()).not.toContain("scroll-fade-y");
    expect(w.find("[data-testid='scroll-fade-top']").exists()).toBe(true);
    expect(w.find("[data-testid='scroll-fade-bottom']").exists()).toBe(true);
    // Docked, the panel behind the list is the top bar's colour.
    expect(w.find("[data-testid='scroll-fade-top']").classes()).toContain("from-bar");
    expect(w.find("[data-testid='scroll-fade-bottom']").classes()).toContain("from-bar");
    expect(w.find("[data-testid='chat-header']").classes()).not.toContain("border-b");
  });

  describe("sync chats", () => {
    const openSync = async (phase: string, chunks: Chunk[] = []) => {
      chats = [syncChat(phase)];
      histories.c1 = { chunks, provider: "cursor", model: null, running: false };
      useChatStore().setActive("p1", "c1");
      return mountPanel();
    };

    it("renders stage lines without agent steps and offers End sync", async () => {
      const w = await openSync("working", [
        { type: "user_text", session_id: "s", text: "combine these" },
        { type: "thought_delta", session_id: "s", text: "Pondering the pages" },
        {
          type: "tool_call",
          session_id: "s",
          tool_call: { toolCallId: "t1", kind: "read", status: "pending", locations: [{ path: "page.md" }] },
        },
        { type: "text_delta", session_id: "s", text: "I'll keep both changes." },
        { type: "sync_status", phase: "working", text: "Reading your pages…" },
      ]);
      await vi.waitFor(() =>
        expect(w.find("[data-testid='sync-status']").text()).toBe("Reading your pages…"),
      );
      expect(w.find("[data-testid='chat-steps']").exists()).toBe(false);
      expect(w.text()).toContain("I'll keep both changes.");
      expect(w.find("[data-testid='sync-phase']").text()).toBe(PHASE_LABEL.working);
      expect(w.find("[data-testid='sync-end']").text()).toBe(SYNC_ACTIONS.end);
      expect(w.find("[data-testid='chat-composer']").exists()).toBe(true);
      expect(w.find("[data-testid='sync-final']").exists()).toBe(false);
    });

    it("wears the phase as a quiet badge once combined", async () => {
      const w = await openSync("combined");
      await vi.waitFor(() =>
        expect(w.find("[data-testid='sync-phase']").text()).toBe(PHASE_LABEL.combined),
      );
      const badge = w.find("[data-testid='sync-phase']");
      // Nuxt UI badge (root slot "base"), soft = quiet.
      expect(badge.attributes("data-slot")).toBe("base");
      expect(badge.classes()).toContain("bg-elevated");
    });

    it("keeps a combining phase in a quiet badge", async () => {
      const w = await openSync("working");
      await vi.waitFor(() =>
        expect(w.find("[data-testid='sync-phase']").text()).toBe(PHASE_LABEL.working),
      );
      const badge = w.find("[data-testid='sync-phase']");
      // Nuxt UI badge (root slot "base"), soft = quiet.
      expect(badge.attributes("data-slot")).toBe("base");
      expect(badge.classes()).toContain("bg-elevated");
    });

    it("keeps a stopped phase in an outline badge", async () => {
      const w = await openSync("expired");
      await vi.waitFor(() =>
        expect(w.find("[data-testid='sync-phase']").text()).toBe(PHASE_LABEL.expired),
      );
      const badge = w.find("[data-testid='sync-phase']");
      // Nuxt UI badge (root slot "base"), outline variant.
      expect(badge.attributes("data-slot")).toBe("base");
      expect(badge.classes()).toContain("ring");
      expect(badge.classes()).not.toContain("bg-elevated");
    });

    it("hides a raw agent error and its path from a sync transcript", async () => {
      const w = await openSync("ended", [
        { type: "user_text", session_id: "s", text: "combine these" },
        {
          type: "error",
          message: "failed to spawn ACP agent `/usr/local/bin/cursor-agent`: No such file or directory",
        },
        { type: "sync_status", phase: "ended", text: "Your assistant isn't available." },
      ]);
      await vi.waitFor(() =>
        expect(w.find("[data-testid='sync-status']").text()).toBe("Your assistant isn't available."),
      );
      expect(w.text()).not.toContain("cursor-agent");
      expect(w.text()).not.toContain("/usr/local/bin");
    });

    it("keeps a raw agent error in a normal chat", async () => {
      chats = [
        { id: "c1", provider: "cursor", model: null, title: "Chat", updatedAt: 1, live: true, running: false },
      ];
      histories.c1 = {
        provider: "cursor",
        model: null,
        running: false,
        chunks: [
          { type: "user_text", session_id: "s", text: "hi" },
          { type: "error", message: "failed to spawn ACP agent `/usr/local/bin/cursor-agent`" },
        ],
      };
      useChatStore().setActive("p1", "c1");
      const w = await mountPanel();
      // Normal chats keep the error as a setup card; the binary path stays out of the UI
      // (sync chats drop the error entirely — see the test above).
      await vi.waitFor(() => expect(w.find("[data-testid='assistant-error']").exists()).toBe(true));
      expect(w.text()).toContain("Your assistant isn’t set up");
      expect(w.text()).not.toContain("/usr/local/bin");
      expect(w.text()).not.toContain("cursor-agent");
    });

    it("locks the composer with the stage copy while checking", async () => {
      const w = await openSync("checking", [
        { type: "sync_status", phase: "checking", text: "Checking the site still works…" },
      ]);
      await vi.waitFor(() =>
        expect(w.find("[data-testid='chat-locked']").text()).toBe(PHASE_LABEL.checking),
      );
      expect(w.find("[data-testid='chat-input']").exists()).toBe(false);
      expect(w.find("[data-testid='sync-end']").exists()).toBe(true);
    });

    it("keeps a combined sync read-only, with no final actions and no composer", async () => {
      const w = await openSync("combined", [
        { type: "sync_status", phase: "combined", text: "Done. Your changes and the latest site are combined." },
      ]);
      await vi.waitFor(() =>
        expect(w.find("[data-testid='sync-phase']").text()).toBe(PHASE_LABEL.combined),
      );
      expect(w.find("[data-testid='chat-composer']").exists()).toBe(false);
      expect(w.find("[data-testid='sync-end']").exists()).toBe(false);
      expect(w.find("[data-testid='sync-final']").exists()).toBe(false);
      expect(w.find("[data-testid='sync-pick']").exists()).toBe(false);
      expect(w.find("[data-testid='sync-again']").exists()).toBe(false);
    });

    it.each(["ended", "expired"] as const)("labels a %s sync as Ended", async (phase) => {
      const w = await openSync(phase);
      await vi.waitFor(() => expect(w.find("[data-testid='sync-phase']").text()).toBe("Ended"));
      expect(w.find("[data-testid='sync-final']").exists()).toBe(true);
      expect(w.find("[data-testid='sync-pick']").text()).toBe(SYNC_ACTIONS.pick);
      expect(w.find("[data-testid='sync-again']").text()).toBe(SYNC_ACTIONS.again);
      expect(w.find("[data-testid='sync-end']").exists()).toBe(false);
    });

    it("ends the combine from the chat summary, without a remembered session", async () => {
      const w = await openSync("working");
      const changes = useChangesStore();
      expect(changes.syncSessionId).toBeNull();
      await w.find("[data-testid='sync-end']").trigger("click");
      await vi.waitFor(() =>
        expect(
          calls.some(
            (c) =>
              c.method === "POST"
              && c.url === `${ORIGIN}/api/changes/conflicts/cs1/sync/c1/end`,
          ),
        ).toBe(true),
      );
      expect(changes.syncSessionId).toBeNull();
    });

    it("picks the changes by hand from the summary after a reload", async () => {
      const w = await openSync("ended");
      const changes = useChangesStore();
      expect(changes.syncSessionId).toBeNull();
      await w.find("[data-testid='sync-pick']").trigger("click");
      await vi.waitFor(() => expect(changes.selectedConflictId).toBe("cs1"));
      expect(changes.currentConflict?.id).toBe("cs1");
      expect(
        calls.some(
          (c) =>
            c.method === "GET"
            && c.url === `${ORIGIN}/api/changes/conflicts/cs1?project=p1`,
        ),
      ).toBe(true);
    });

    it("combines again with the summary's session after a reload", async () => {
      const w = await openSync("ended");
      expect(useChangesStore().syncSessionId).toBeNull();
      await vi.waitFor(() => expect(useAgentProvidersStore().provider).toBe("cursor"));
      await w.find("[data-testid='sync-again']").trigger("click");
      await vi.waitFor(() => {
        const post = calls.find(
          (c) => c.method === "POST" && c.url === `${ORIGIN}/api/changes/conflicts/cs1/sync`,
        );
        expect(post).toBeDefined();
        expect(JSON.parse(String(post!.init.body))).toEqual({ project: "p1", provider: "cursor" });
      });
      await vi.waitFor(() => expect(useChatStore().activeChatId("p1")).not.toBe("c1"));
    });

    it("issues both final actions on an expired sync", async () => {
      const w = await openSync("expired");
      const changes = useChangesStore();
      await vi.waitFor(() => expect(w.find("[data-testid='sync-pick']").exists()).toBe(true));

      await w.find("[data-testid='sync-pick']").trigger("click");
      await vi.waitFor(() => expect(changes.selectedConflictId).toBe("cs1"));
      expect(changes.currentConflict?.id).toBe("cs1");
      expect(
        calls.some(
          (c) =>
            c.method === "GET"
            && c.url === `${ORIGIN}/api/changes/conflicts/cs1?project=p1`,
        ),
      ).toBe(true);

      await vi.waitFor(() => expect(useAgentProvidersStore().provider).toBe("cursor"));
      await w.find("[data-testid='sync-again']").trigger("click");
      await vi.waitFor(() => {
        const post = calls.find(
          (c) => c.method === "POST" && c.url === `${ORIGIN}/api/changes/conflicts/cs1/sync`,
        );
        expect(post).toBeDefined();
        expect(JSON.parse(String(post!.init.body))).toEqual({ project: "p1", provider: "cursor" });
      });
      await vi.waitFor(() => expect(useChatStore().activeChatId("p1")).not.toBe("c1"));
    });

    it("drops steps once a late chat summary marks the transcript as a sync", async () => {
      let release!: () => void;
      chatsGate = new Promise((r) => (release = r));
      chats = [syncChat("working")];
      histories.c1 = {
        provider: "cursor",
        model: null,
        running: false,
        chunks: [
          { type: "user_text", session_id: "s", text: "combine these" },
          { type: "thought_delta", session_id: "s", text: "Pondering the pages" },
          {
            type: "tool_call",
            session_id: "s",
            tool_call: { toolCallId: "t1", kind: "read", status: "pending", locations: [{ path: "page.md" }] },
          },
          { type: "text_delta", session_id: "s", text: "I'll keep both changes." },
          { type: "sync_status", phase: "working", text: "Reading your pages…" },
        ],
      };
      useChatStore().setActive("p1", "c1");
      const w = await mountPanel();
      // The history rendered before the chat list landed, so it still shows the step group.
      expect(w.find("[data-testid='chat-steps']").exists()).toBe(true);
      release();
      await vi.waitFor(() => expect(w.find("[data-testid='chat-steps']").exists()).toBe(false));
      expect(w.find("[data-testid='sync-status']").text()).toBe("Reading your pages…");
      expect(w.text()).toContain("I'll keep both changes.");
    });

    it("marks a combining chat with a status icon in history", async () => {
      const w = await openSync("working");
      await w.find("[data-testid='chat-history-toggle']").trigger("click");
      await vi.waitFor(() => {
        const item = document.body.querySelector("[data-testid='chat-history-item']")!;
        expect(item.getAttribute("data-status")).toBe("combining");
      });
    });

    it("does not follow a finished sync chat", async () => {
      const w = await openSync("combined");
      await vi.waitFor(() =>
        expect(w.find("[data-testid='sync-phase']").text()).toBe(PHASE_LABEL.combined),
      );
      await flushPromises();
      expect(FakeEventSource.forChat("c1").filter((s) => !s.closed)).toHaveLength(0);
    });

    it("stops following the stream when the sync ends", async () => {
      const w = await openSync("working");
      const src = await streamFor("c1");
      src.open();
      expect(src.closed).toBe(false);

      chats = [syncChat("ended")];
      await useChatStore().load("p1");
      await vi.waitFor(() => expect(src.closed).toBe(true));
      await flushPromises();
      expect(FakeEventSource.forChat("c1").filter((s) => !s.closed)).toHaveLength(0);
      // The ended chat still renders, now with the final actions.
      await vi.waitFor(() => expect(w.find("[data-testid='sync-pick']").exists()).toBe(true));
    });

    it("shows the closing line the stream never delivered once the sync ends", async () => {
      const w = await openSync("working");
      const src = await streamFor("c1");
      src.open();

      // The daemon saved the closing line, but the event announcing the end beat it down the stream.
      const done = "Done. Your changes and the latest site are combined.";
      histories.c1 = {
        chunks: [{ type: "sync_status", phase: "combined", text: done }],
        provider: "cursor",
        model: null,
        running: false,
      };
      chats = [syncChat("combined")];
      await useChatStore().load("p1");

      await vi.waitFor(() => expect(w.find("[data-testid='sync-status']").text()).toBe(done));
      await flushPromises();
      expect(FakeEventSource.forChat("c1").filter((s) => !s.closed)).toHaveLength(0);
    });

    it("keeps its copy free of implementation words", () => {
      const forbidden = /branch|commit|merge|conflict|worktree|checkout|clone|\bgit\b|origin|main|markers|npm|<<<<<<</i;
      const copy = [
        ...Object.values(PHASE_LABEL),
        SYNC_ACTIONS.end,
        SYNC_ACTIONS.pick,
        SYNC_ACTIONS.again,
      ];
      for (const text of copy) expect(text).not.toMatch(forbidden);
    });
  });

  describe("element references", () => {
    type Vm = { insertReference(t: string): void };
    const ref1 = '[element <section id="hero"> "Stop building" in src/Hero.astro:5:69] /p/attachments/a.png ';
    const ref2 = "[element <h1> at `h1`]";
    const badges = (w: Awaited<ReturnType<typeof mountPanel>>) =>
      w.findAll("[data-testid='chat-reference']").map((b) => b.text());
    type EditorEl = HTMLElement & { editor: { commands: { insertContent: (c: string) => boolean; focus: (p: string) => boolean } } };
    /** Type at the end of the input, after any badges, as the person would. */
    const typeAtEnd = async (w: Awaited<ReturnType<typeof mountPanel>>, text: string) => {
      const { editor } = w.get("[data-testid='chat-input']").element as EditorEl;
      editor.commands.focus("end");
      editor.commands.insertContent(text);
      await flushPromises();
    };
    const clickSend = async (w: Awaited<ReturnType<typeof mountPanel>>) => {
      await w.get("[data-testid='chat-send']").trigger("click");
      await vi.waitFor(() => expect(messagePosts().length).toBeGreaterThan(0));
      await flushPromises();
    };

    it("puts a picked element in the text as an inline badge", async () => {
      const w = await mountPanel();
      const vm = w.vm as unknown as Vm;
      vm.insertReference(ref1);
      vm.insertReference(ref2);
      await flushPromises();
      expect(badges(w)).toEqual(["section#hero", "h1"]);
      // The badges are inside the input, not chips beside it.
      expect(w.get("[data-testid='chat-input']").findAll("[data-testid='chat-reference']")).toHaveLength(2);
    });

    it("sends each badge as its reference, where it sits in the sentence", async () => {
      const w = await mountPanel();
      await typeIntoPrompt(w, "Make ");
      (w.vm as unknown as Vm).insertReference(ref2);
      await flushPromises();
      await typeAtEnd(w, "bigger");
      await clickSend(w);
      expect(textOf(messagePosts()[0]!)).toBe(`Make ${ref2} bigger`);
    });

    it("picks the same element once, removes a badge with its close button, and clears after sending", async () => {
      const w = await mountPanel();
      const vm = w.vm as unknown as Vm;
      vm.insertReference(ref1);
      vm.insertReference(ref2);
      vm.insertReference(ref2);
      await flushPromises();
      expect(badges(w)).toEqual(["section#hero", "h1"]);
      await w.findAll("[data-testid='chat-reference-remove']")[1]!.trigger("click");
      await flushPromises();
      expect(badges(w)).toEqual(["section#hero"]);
      await typeAtEnd(w, "only the hero");
      await clickSend(w);
      expect(textOf(messagePosts()[0]!)).toBe(`${ref1.trim()}  only the hero`);
      expect(badges(w)).toHaveLength(0);
      expect(promptText(w)).toBe("");
    });

    it("sends with only picked elements", async () => {
      const w = await mountPanel();
      (w.vm as unknown as Vm).insertReference(ref2);
      await flushPromises();
      await clickSend(w);
      expect(textOf(messagePosts()[0]!)).toBe(ref2);
    });

    it("gives a badge its screenshot path once it arrives", async () => {
      const w = await mountPanel();
      const vm = w.vm as unknown as Vm & { replaceReference(from: string, to: string): void };
      vm.insertReference(ref2);
      await flushPromises();
      vm.replaceReference(ref2, `${ref2} /p/attachments/b.png`);
      await flushPromises();
      expect(badges(w)).toEqual(["h1"]);
      await clickSend(w);
      expect(textOf(messagePosts()[0]!)).toBe(`${ref2} /p/attachments/b.png`);
    });
  });
});

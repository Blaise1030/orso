// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from "vitest";
import { createPinia, setActivePinia } from "pinia";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";

const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));

import { useAgentOutboxStore, useChatStore } from "@/modules/chat";
import { useCommentsStore } from "./comments";
import { usePinMenuStore } from "./pinMenu";

const stored = (number: number, over: Record<string, unknown> = {}) => ({
  number,
  path: "/pricing",
  device: "desktop",
  selector: "h1",
  fx: 0,
  fy: 0,
  x: 1,
  y: 2,
  sessionId: `chat-${number}`,
  note: `note ${number}`,
  createdAt: 1,
  resolved: false,
  ...over,
});
const summary = (id: string) => ({ id, provider: "claude", kind: "chat", updatedAt: 1, live: false, running: false });

/** The daemon: its chat list and its pin routes, recorded in the order they are called. */
function setup(opts: { chats?: string[]; pins?: ReturnType<typeof stored>[]; deleteStatus?: number } = {}) {
  const listChats = vi.fn(async () => ({ chats: (opts.chats ?? []).map(summary), running: null }));
  h.daemon = createFakeDaemon({ listChats });
  const requests: string[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      requests.push(`${init?.method} ${new URL(url).pathname}`);
      if (init?.method === "DELETE") {
        return opts.deleteStatus && opts.deleteStatus !== 200
          ? new Response(JSON.stringify({ error: { code: "EIO", message: "deleting the pin failed: disk full" } }), { status: opts.deleteStatus })
          : new Response(JSON.stringify({ deleted: 1 }), { status: 200 });
      }
      return new Response(JSON.stringify({ pins: opts.pins ?? [] }), { status: 200 });
    }),
  );
  setActivePinia(createPinia());
  return { menu: usePinMenuStore(), comments: useCommentsStore(), chat: useChatStore(), outbox: useAgentOutboxStore(), listChats, requests };
}

beforeEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  window.localStorage.clear();
});

describe("F2.2: pins are back after a reload", () => {
  it("loads the project's saved pins from the daemon, with their numbers and sessions", async () => {
    const { menu, comments } = setup({ pins: [stored(1), stored(2, { sessionId: "chat-x" })] });
    await menu.loadPins("site-1");
    expect(comments.pins["site-1"]!.map((p) => [p.number, p.sessionId])).toEqual([[1, "chat-1"], [2, "chat-x"]]);
  });

  it("keeps what it has when the daemon can't be reached", async () => {
    const { menu, comments } = setup();
    comments.pins = { "site-1": [stored(1)] as never };
    vi.stubGlobal("fetch", vi.fn(async () => { throw new TypeError("offline"); }));
    await menu.loadPins("site-1");
    expect(comments.pins["site-1"]).toHaveLength(1);
  });
});

describe("F2.1: clicking a pin opens its chat", () => {
  it("makes that pin's session the active chat, selects the pin and remembers where its menu goes", async () => {
    const { menu, comments, chat } = setup({ chats: ["chat-1", "chat-2"] });
    comments.pins = { "site-1": [stored(1), stored(2)] as never };
    chat.setActive("site-1", "chat-1");

    await menu.openPin("site-1", 2, { cx: 40, cy: 50 });

    expect(chat.activeChatId("site-1")).toBe("chat-2");
    expect(menu.selected).toEqual({ projectId: "site-1", number: 2, device: "desktop", cx: 40, cy: 50 });
    expect(menu.orphaned).toBe(false);
  });

  it("brings the chat column into view when it was hidden, but only for a pin whose chat exists", async () => {
    const { menu, comments, outbox } = setup({ chats: ["chat-1"] });
    comments.pins = { "site-1": [stored(1), stored(2)] as never };

    await menu.openPin("site-1", 1, { cx: 1, cy: 1 });
    expect(outbox.sent).toBe(1);

    await menu.openPin("site-1", 2, { cx: 1, cy: 1 });
    expect(outbox.sent).toBe(1);
  });

  it("clicking another pin moves the selection and the chat; closing the menu clears it but leaves the chat open", async () => {
    const { menu, comments, chat } = setup({ chats: ["chat-1", "chat-2"] });
    comments.pins = { "site-1": [stored(1), stored(2, { device: "tablet" })] as never };
    await menu.openPin("site-1", 1, { cx: 1, cy: 1 });
    await menu.openPin("site-1", 2, { cx: 9, cy: 9 });
    expect(menu.selected).toMatchObject({ number: 2, device: "tablet" });

    menu.close();

    expect(menu.selected).toBeNull();
    expect(chat.activeChatId("site-1")).toBe("chat-2");
  });

  it("ignores a click on a pin it doesn't know", async () => {
    const { menu, chat } = setup({ chats: ["chat-1"] });
    chat.setActive("site-1", "chat-1");
    await menu.openPin("site-1", 7, { cx: 1, cy: 1 });
    expect(menu.selected).toBeNull();
    expect(chat.activeChatId("site-1")).toBe("chat-1");
  });
});

describe("F2.3: a pin whose chat is gone", () => {
  it("is orphaned, leaves the active chat alone (no empty chat), and still has its note to show", async () => {
    const { menu, comments, chat } = setup({ chats: ["chat-2", "chat-3"] });
    comments.pins = { "site-1": [stored(1, { note: "make this bigger" })] as never };
    chat.setActive("site-1", "chat-3");

    await menu.openPin("site-1", 1, { cx: 5, cy: 5 });

    expect(menu.orphaned).toBe(true);
    expect(menu.pin?.note).toBe("make this bigger");
    expect(chat.activeChatId("site-1")).toBe("chat-3");
  });

  it("F2.5: with 50 sessions kept and a 51st started, the oldest pin is orphaned and the newest opens", async () => {
    const ids = Array.from({ length: 50 }, (_, i) => `chat-${i + 2}`);
    const { menu, comments } = setup({ chats: ids });
    comments.pins = { "site-1": [stored(1), stored(51)] as never };

    await menu.openPin("site-1", 1, { cx: 1, cy: 1 });
    expect(menu.orphaned).toBe(true);
    await menu.openPin("site-1", 51, { cx: 1, cy: 1 });
    expect(menu.orphaned).toBe(false);
  });

  it("looks again before calling a pin orphaned, so a chat that started after the list was loaded still opens", async () => {
    const { menu, comments, chat, listChats } = setup({ chats: ["chat-1"] });
    comments.pins = { "site-1": [stored(1)] as never };
    chat.chats = { "site-1": [] };

    await menu.openPin("site-1", 1, { cx: 1, cy: 1 });

    expect(listChats).toHaveBeenCalledTimes(1);
    expect(menu.orphaned).toBe(false);
    expect(chat.activeChatId("site-1")).toBe("chat-1");
  });

  it("loads the chat history first when it hasn't been loaded", async () => {
    const { menu, comments, listChats } = setup({ chats: [] });
    comments.pins = { "site-1": [stored(1)] as never };
    await menu.openPin("site-1", 1, { cx: 1, cy: 1 });
    expect(listChats).toHaveBeenCalledWith("site-1");
    expect(menu.orphaned).toBe(true);
  });
});

describe("F4.4: Delete pin", () => {
  it("removes that pin, closes the menu and leaves the chat in history", async () => {
    const { menu, comments, chat, requests } = setup({ chats: ["chat-1", "chat-2"] });
    comments.pins = { "site-1": [stored(1), stored(2)] as never };
    await menu.openPin("site-1", 1, { cx: 1, cy: 1 });

    await menu.deletePin();

    expect(requests).toContain("DELETE /api/projects/site-1/pins/1");
    expect(comments.pins["site-1"]!.map((p) => p.number)).toEqual([2]);
    expect(menu.selected).toBeNull();
    expect(chat.chats["site-1"]!.map((c) => c.id)).toEqual(["chat-1", "chat-2"]);
  });

  it("a failed delete keeps the pin and the menu and says why", async () => {
    const { menu, comments } = setup({ chats: ["chat-1"], deleteStatus: 500 });
    comments.pins = { "site-1": [stored(1)] as never };
    await menu.openPin("site-1", 1, { cx: 1, cy: 1 });

    await menu.deletePin();

    expect(comments.pins["site-1"]).toHaveLength(1);
    expect(menu.selected).not.toBeNull();
    expect(menu.error).toBe("deleting the pin failed: disk full");
  });
});

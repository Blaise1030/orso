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
function setup(opts: { chats?: string[]; pins?: ReturnType<typeof stored>[]; deleteStatus?: number; patchStatus?: number } = {}) {
  const listChats = vi.fn(async () => ({ chats: (opts.chats ?? []).map(summary), running: null }));
  h.daemon = createFakeDaemon({ listChats });
  const requests: string[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      requests.push(`${init?.method} ${new URL(url).pathname}`);
      if (init?.method === "PATCH") {
        const number = Number(new URL(url).pathname.split("/").pop());
        const resolved = JSON.parse(init.body as string).resolved;
        return opts.patchStatus && opts.patchStatus !== 200
          ? new Response(JSON.stringify({ error: { code: "EIO", message: "updating the pin failed: disk full" } }), { status: opts.patchStatus })
          : new Response(JSON.stringify(stored(number, { resolved })), { status: 200 });
      }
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

describe("F4.1: Resolve", () => {
  it("marks that pin resolved, closes the menu and leaves its chat in history and active", async () => {
    const { menu, comments, chat, requests } = setup({ chats: ["chat-1", "chat-2"] });
    comments.pins = { "site-1": [stored(1), stored(2)] as never };
    await menu.openPin("site-1", 1, { cx: 1, cy: 1 });

    await menu.resolvePin();

    expect(requests).toContain("PATCH /api/projects/site-1/pins/1");
    expect(comments.pins["site-1"]!.map((p) => [p.number, p.resolved])).toEqual([[1, true], [2, false]]);
    expect(menu.selected).toBeNull();
    expect(chat.chats["site-1"]!.map((c) => c.id)).toEqual(["chat-1", "chat-2"]);
    expect(chat.activeChatId("site-1")).toBe("chat-1");
    expect(requests.filter((r) => r.includes("/chat"))).toEqual([]);
  });

  it("a failed resolve keeps the pin open and the menu up, and says why", async () => {
    const { menu, comments } = setup({ chats: ["chat-1"], patchStatus: 500 });
    comments.pins = { "site-1": [stored(1)] as never };
    await menu.openPin("site-1", 1, { cx: 1, cy: 1 });

    await menu.resolvePin();

    expect(comments.pins["site-1"]![0]!.resolved).toBe(false);
    expect(menu.selected).not.toBeNull();
    expect(menu.error).toBe("updating the pin failed: disk full");
    expect(menu.resolving).toBe(false);
  });
});

describe("a resolve in flight", () => {
  it("is not raced by a Delete pin on the same pin, and Esc does not close the menu under it", async () => {
    const { menu, comments, requests } = setup({ chats: ["chat-1"] });
    comments.pins = { "site-1": [stored(1)] as never };
    await menu.openPin("site-1", 1, { cx: 1, cy: 1 });
    let finish!: (r: Response) => void;
    vi.stubGlobal("fetch", vi.fn((url: string, init?: RequestInit) => {
      requests.push(`${init?.method} ${new URL(url).pathname}`);
      return new Promise<Response>((resolve) => (finish = resolve));
    }));
    requests.length = 0;

    const resolving = menu.resolvePin();
    await menu.deletePin();
    menu.close();

    expect(requests).toEqual(["PATCH /api/projects/site-1/pins/1"]);
    expect(menu.selected).not.toBeNull();
    finish(new Response(JSON.stringify(stored(1, { resolved: true })), { status: 200 }));
    await resolving;
    expect(comments.pins["site-1"]![0]!.resolved).toBe(true);
  });
});

describe("F4.2: Show resolved and Reopen", () => {
  it("Show resolved starts off, and turning it on or off changes nothing the next app start can read", () => {
    const { menu } = setup();
    expect(menu.showResolved).toBe(false);

    menu.setShowResolved(true);
    expect(menu.showResolved).toBe(true);
    expect(window.localStorage.length).toBe(0);
    expect(window.sessionStorage.length).toBe(0);

    // The app starting again is a new store: it is off again.
    setActivePinia(createPinia());
    expect(usePinMenuStore().showResolved).toBe(false);
  });

  it("Reopen makes a resolved pin open again, closes the menu and keeps the toggle where it was", async () => {
    const { menu, comments, requests } = setup({ chats: ["chat-1"] });
    comments.pins = { "site-1": [stored(1, { resolved: true })] as never };
    menu.setShowResolved(true);
    await menu.openPin("site-1", 1, { cx: 1, cy: 1 });

    await menu.reopenPin();

    expect(requests).toContain("PATCH /api/projects/site-1/pins/1");
    expect(comments.pins["site-1"]![0]!.resolved).toBe(false);
    expect(menu.selected).toBeNull();
    expect(menu.showResolved).toBe(true);
  });

  it("a resolved pin can be clicked while it is shown: it opens its chat and a menu that offers Reopen", async () => {
    const { menu, comments, chat } = setup({ chats: ["chat-1", "chat-2"] });
    comments.pins = { "site-1": [stored(1), stored(2, { resolved: true })] as never };
    menu.setShowResolved(true);

    await menu.openPin("site-1", 2, { cx: 1, cy: 1 });

    expect(chat.activeChatId("site-1")).toBe("chat-2");
    expect(menu.pin?.resolved).toBe(true);
  });

  it("turning Show resolved off closes the menu of a resolved pin (it just left the canvas) but not an open pin's", async () => {
    const { menu, comments } = setup({ chats: ["chat-1", "chat-2"] });
    comments.pins = { "site-1": [stored(1), stored(2, { resolved: true })] as never };
    menu.setShowResolved(true);
    await menu.openPin("site-1", 2, { cx: 1, cy: 1 });
    menu.setShowResolved(false);
    expect(menu.selected).toBeNull();

    await menu.openPin("site-1", 1, { cx: 1, cy: 1 });
    menu.setShowResolved(true);
    menu.setShowResolved(false);
    expect(menu.selected).toMatchObject({ number: 1 });
  });
});

describe("F4.3: a finished agent turn", () => {
  it("leaves a resolved pin resolved and an open pin open, and writes nothing to the pins", async () => {
    const { comments, chat, requests } = setup({ chats: ["chat-1", "chat-2"] });
    comments.pins = { "site-1": [stored(1, { resolved: true }), stored(2)] as never };
    await chat.load("site-1");
    const before = JSON.parse(JSON.stringify(comments.pins));
    requests.length = 0;

    // Pin 1's session runs, finishes (the turn event the daemon sends, and the local end of the run),
    // and the chat list refreshes with the session no longer running.
    chat.setChatRunning("site-1", "chat-1", true);
    chat.setChatRunning("site-1", "chat-1", false);
    h.daemon.emit({ type: "chat.turn", projectId: "site-1", chatId: "chat-1" } as never);
    await chat.load("site-1");

    expect(comments.pins).toEqual(before);
    expect(comments.pins["site-1"]![0]!.resolved).toBe(true);
    expect(comments.pins["site-1"]![1]!.resolved).toBe(false);
    expect(requests.filter((r) => /^(PATCH|DELETE|POST|PUT)/.test(r))).toEqual([]);
  });
});

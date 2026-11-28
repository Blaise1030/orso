// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from "vitest";
import { createPinia, setActivePinia } from "pinia";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";

const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));

import { useChatStore } from "./store";

function setup(api: Record<string, unknown> = {}) {
  h.daemon = createFakeDaemon(api);
  setActivePinia(createPinia());
  return useChatStore();
}

beforeEach(() => {
  vi.restoreAllMocks();
  window.localStorage.clear();
});

describe("chat store", () => {
  it("moves queued follow-ups from a draft id to its saved chat id", () => {
    const store = setup();
    store.enqueue("site", "draft", "second", "Second");
    store.enqueue("site", "draft", "third", "Third");
    store.setQueuePaused("site", "draft", true);
    store.moveQueued("site", "draft", "saved");
    expect(store.queued.site?.draft).toBeUndefined();
    expect(store.queued.site?.saved?.map(item => item.body)).toEqual(["second", "third"]);
    expect(store.isQueuePaused("site", "draft")).toBe(false);
    expect(store.isQueuePaused("site", "saved")).toBe(true);
  });

  it("newChat sets and persists the active chat id", () => {
    const store = setup();
    const id = store.newChat("site");
    expect(id).toMatch(/^[A-Za-z0-9_-]{1,64}$/);
    expect(store.activeChatId("site")).toBe(id);
    expect(window.localStorage.getItem("orso.chat.active.site")).toBe(id);

    setActivePinia(createPinia());
    expect(useChatStore().activeChatId("site")).toBe(id);
    expect(useChatStore().activeChatId("other")).toBeNull();
  });

  it("load fills chats and running for the project", async () => {
    const listChats = vi.fn(async () => ({
      chats: [{ id: "c1", provider: "claude", title: "Hi", updatedAt: 1 }],
      running: "c1",
    }));
    const store = setup({ listChats });
    await store.load("site");
    expect(listChats).toHaveBeenCalledWith("site");
    expect(store.chats.site?.map((c) => c.id)).toEqual(["c1"]);
    expect(store.running.site).toBe("c1");
  });

  it("tracks concurrent running chats independently", async () => {
    const store = setup({ listChats: vi.fn(async () => ({
      chats: [
        { id: "c1", provider: "claude", title: "One", updatedAt: 2, live: true, running: true },
        { id: "c2", provider: "codex", title: "Two", updatedAt: 1, live: true, running: true },
      ],
      running: "c1",
    })) });
    await store.load("site");
    expect(store.runningChatIds("site")).toEqual(["c1", "c2"]);
    store.setChatRunning("site", "c1", false);
    expect(store.runningChatIds("site")).toEqual(["c2"]);
  });

  it("reloads the list on chat.turn for the project", async () => {
    const listChats = vi.fn(async () => ({ chats: [], running: null }));
    const store = setup({ listChats });
    await store.load("site");
    expect(listChats).toHaveBeenCalledTimes(1);

    h.daemon.emit({ type: "chat.turn", projectId: "site", chatId: "c1" });
    expect(listChats).toHaveBeenCalledTimes(2);
    expect(listChats).toHaveBeenLastCalledWith("site");
  });

  it("remove deletes the chat and starts a new one if it was active", async () => {
    const listChats = vi.fn(async () => ({
      chats: [
        { id: "c1", provider: "claude", title: "One", updatedAt: 2 },
        { id: "c2", provider: "claude", title: "Two", updatedAt: 1 },
      ],
      running: null,
    }));
    const deleteChat = vi.fn(async () => ({ deleted: true }));
    const store = setup({ listChats, deleteChat });
    await store.load("site");
    store.setActive("site", "c1");

    await store.remove("site", "c2");
    expect(deleteChat).toHaveBeenCalledWith("site", "c2");
    expect(store.chats.site?.map((c) => c.id)).toEqual(["c1"]);
    expect(store.activeChatId("site")).toBe("c1");

    await store.remove("site", "c1");
    expect(store.chats.site).toEqual([]);
    expect(store.activeChatId("site")).not.toBe("c1");
    expect(store.activeChatId("site")).toBeTruthy();
  });

  it("caches transcripts per chat and evicts the least recently used beyond eight", () => {
    const store = setup();
    const chunks = [{ type: "user_text", text: "hi" }] as never[];
    store.cacheTranscript("site", "c1", chunks);
    expect(store.cachedChunks("site", "c1")).toEqual(chunks);
    expect(store.cachedChunks("site", "nope")).toBeNull();
    // Eight more chats overflow the cache of eight; c1 (cached first) is evicted.
    for (let i = 2; i <= 9; i++) store.cacheTranscript("site", `c${i}`, chunks);
    expect(store.cachedChunks("site", "c1")).toBeNull();
    expect(store.cachedChunks("site", "c9")).toEqual(chunks);
  });

  it("dropChatData clears the cached transcript for the chat", () => {
    const store = setup();
    const chunks = [{ type: "user_text", text: "hi" }] as never[];
    store.cacheTranscript("site", "c1", chunks);
    store.dropChatData("site", "c1");
    expect(store.cachedChunks("site", "c1")).toBeNull();
  });

  it("keeps drafts per chat, persists them debounced, and clears on demand", () => {
    vi.useFakeTimers();
    try {
      const store = setup();
      store.setDraft("site", "c1", "first");
      store.setDraft("site", "c2", "second");
      expect(store.draft("site", "c1")).toBe("first");
      expect(store.draft("site", "c2")).toBe("second");
      expect(store.draft("site", "c3")).toBe("");
      // Five rapid edits write storage once, 300ms after the last one.
      for (const text of ["a", "ab", "abc", "abcd", "abcde"]) store.setDraft("site", "c1", text);
      expect(window.localStorage.getItem("orso.chat.draft.site.c1")).toBeNull();
      vi.advanceTimersByTime(300);
      expect(window.localStorage.getItem("orso.chat.draft.site.c1")).toBe("abcde");
      store.clearDraft("site", "c1");
      expect(store.draft("site", "c1")).toBe("");
      expect(window.localStorage.getItem("orso.chat.draft.site.c1")).toBeNull();
      // A fresh store hydrates the surviving draft from storage.
      setActivePinia(createPinia());
      expect(useChatStore().draft("site", "c2")).toBe("second");
    } finally {
      vi.useRealTimers();
    }
  });

  it("remove keeps the chat when the daemon refuses", async () => {
    const listChats = vi.fn(async () => ({
      chats: [{ id: "c1", provider: "claude", title: "One", updatedAt: 1 }],
      running: "c1",
    }));
    const deleteChat = vi.fn(async () => {
      throw new Error("The agent is working in this chat");
    });
    const store = setup({ listChats, deleteChat });
    await store.load("site");
    await expect(store.remove("site", "c1")).rejects.toThrow("working in this chat");
    expect(store.chats.site?.map((c) => c.id)).toEqual(["c1"]);
  });
});

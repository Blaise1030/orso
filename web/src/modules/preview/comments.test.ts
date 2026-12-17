// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from "vitest";
import { createPinia, setActivePinia } from "pinia";
import { flushPromises } from "@vue/test-utils";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";

const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));

import { useAgentOutboxStore, useAgentProvidersStore, useChatStore } from "@/modules/chat";
import { useCommentsStore, type CommentSpot } from "./comments";

const spot: CommentSpot = {
  device: "desktop",
  path: "/pricing",
  element: {
    label: "h1.title",
    tag: '<h1 class="title">',
    selector: "body > main > h1",
    text: "Pricing",
    file: "/Users/me/orso-projects/site-1/src/pages/pricing.astro",
    loc: "4:3",
  },
  point: { x: 120, y: 1080, cx: 100, cy: 80, fx: 0.25, fy: 0.5 },
};

const key = (k: string, extra: Record<string, unknown> = {}) => ({
  key: k,
  editable: false,
  ctrlKey: false,
  metaKey: false,
  altKey: false,
  ...extra,
});

const savedPin = (body: Record<string, unknown>) => ({ ...body, number: 1, createdAt: 9, resolved: false });

/** The daemon's chat and pin routes, recorded in the order they are called. */
function setup(over: { createChat?: () => Promise<unknown>; sendChatMessage?: () => Promise<void>; pin?: (b: Record<string, unknown>) => Response } = {}) {
  const calls: string[] = [];
  const createChat = vi.fn(async (...args: unknown[]) => {
    calls.push("createChat");
    return over.createChat ? over.createChat() : { id: "chat-new", provider: "claude", updatedAt: 1, args };
  });
  const sendChatMessage = vi.fn(async (...args: unknown[]) => {
    calls.push("sendChatMessage");
    if (over.sendChatMessage) return over.sendChatMessage();
    void args;
  });
  const attachChatFile = vi.fn(async () => "/tmp/orso/shots/h1.png");
  const listChats = vi.fn(async () => ({ chats: [], running: null }));
  h.daemon = createFakeDaemon({ createChat, sendChatMessage, attachChatFile, listChats });
  const fetchMock = vi.fn(async (_url: string, init?: RequestInit) => {
    calls.push("POST pin");
    const body = JSON.parse(init!.body as string);
    return over.pin ? over.pin(body) : new Response(JSON.stringify(savedPin(body)), { status: 201 });
  });
  vi.stubGlobal("fetch", fetchMock);
  setActivePinia(createPinia());
  const providers = useAgentProvidersStore();
  providers.providers = [{ id: "claude", command: ["claude"] }];
  providers.provider = "claude";
  return { store: useCommentsStore(), chat: useChatStore(), outbox: useAgentOutboxStore(), calls, createChat, sendChatMessage, attachChatFile, fetchMock };
}

beforeEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  window.localStorage.clear();
});

describe("F1.1: the comment tool's keys", () => {
  it("C turns it on; Esc or V turn it off", () => {
    const { store } = setup();
    store.handleKey(key("c"));
    expect(store.commenting).toBe(true);
    store.handleKey(key("Escape"));
    expect(store.commenting).toBe(false);
    store.handleKey(key("C"));
    store.handleKey(key("v"));
    expect(store.commenting).toBe(false);
  });

  it("C and V do nothing while typing", () => {
    const { store } = setup();
    store.handleKey(key("c", { editable: true }));
    expect(store.commenting).toBe(false);
    store.setCommenting(true);
    store.handleKey(key("v", { editable: true }));
    expect(store.commenting).toBe(true);
  });
});

const ALL_OFF = { desktop: "This page failed to build. Fix the error to comment.", tablet: "This page failed to build. Fix the error to comment.", mobile: "This page failed to build. Fix the error to comment." };

describe("F1.8: the tool is disabled when no frame's page can take a comment", () => {
  it("is available until every frame has a reason, and the reason is the frames' own", () => {
    const { store } = setup();
    expect(store.disabledReason).toBeNull();
    store.setFrameReasons({ desktop: "Remove the old Orso integration from this site" });
    expect(store.disabledReason).toBeNull();
    store.setFrameReasons({ desktop: "Remove the old Orso integration from this site", tablet: "Remove the old Orso integration from this site", mobile: null });
    expect(store.disabledReason).toBeNull();
    store.setFrameReasons({ desktop: "Remove the old Orso integration from this site", tablet: "Remove the old Orso integration from this site", mobile: "Remove the old Orso integration from this site" });
    expect(store.disabledReason).toBe("Remove the old Orso integration from this site");
  });

  it("names each distinct reason once when the frames differ", () => {
    const { store } = setup();
    store.setFrameReasons({ desktop: "A", tablet: "B", mobile: "A" });
    expect(store.disabledReason).toBe("A · B");
  });

  it("the C shortcut and the toolbar toggle leave the tool off while it is disabled", () => {
    const { store } = setup();
    store.setFrameReasons(ALL_OFF);
    store.handleKey(key("c"));
    expect(store.commenting).toBe(false);
    store.setCommenting(true);
    expect(store.commenting).toBe(false);
  });

  it("turns the tool off, and closes an empty composer, when the last frame that could comment is disabled", () => {
    const { store } = setup();
    store.setCommenting(true);
    store.open(spot);
    store.setFrameReasons(ALL_OFF);
    expect(store.commenting).toBe(false);
    expect(store.composer).toBeNull();
  });

  it("keeps a composer that has text when the pages go down, and its submit still works", async () => {
    const { store, sendChatMessage } = setup();
    store.setCommenting(true);
    store.open(spot);
    store.setText("make this bigger");
    store.setFrameReasons(ALL_OFF);
    expect(store.commenting).toBe(false);
    expect(store.composer?.text).toBe("make this bigger");
    expect(await store.submit("site-1")).toBe(true);
    expect(sendChatMessage).toHaveBeenCalledTimes(1);
  });

  it("is enabled again, without a reload, once the page recovers", () => {
    const { store } = setup();
    store.setFrameReasons(ALL_OFF);
    store.handleKey(key("c"));
    expect(store.commenting).toBe(false);
    store.setFrameReasons({ desktop: null, tablet: null, mobile: null });
    expect(store.disabledReason).toBeNull();
    store.handleKey(key("c"));
    expect(store.commenting).toBe(true);
  });

  it("a frame's reason is dropped when the board goes away, so the next board starts enabled", () => {
    const { store } = setup();
    store.setFrameReasons(ALL_OFF);
    store.setFrameReasons({});
    expect(store.disabledReason).toBeNull();
  });

  it("a comment being sent is not thrown away when the pages go down", async () => {
    const { store } = setup();
    store.setCommenting(true);
    store.open(spot);
    store.setText("make this bigger");
    const sent = store.submit("site-1");
    store.setFrameReasons(ALL_OFF);
    expect(store.composer).not.toBeNull();
    await sent;
  });
});

describe("F1.2 and F1.3: the composer", () => {
  it("opens at the click with the element, and sends nothing and creates no chat", () => {
    const { store, createChat, sendChatMessage, fetchMock } = setup();
    store.setCommenting(true);

    store.open(spot, "data:image/png;base64,AA");

    expect(store.composer).toMatchObject({ device: "desktop", path: "/pricing", text: "" });
    expect(store.composer?.element.label).toBe("h1.title");
    expect(createChat).not.toHaveBeenCalled();
    expect(sendChatMessage).not.toHaveBeenCalled();
    expect(fetchMock).not.toHaveBeenCalled();
    expect(store.pins).toEqual({});
  });

  it("an empty composer closes on Esc or a click away, leaving no pin and no chat", () => {
    const { store, createChat, fetchMock } = setup();
    store.setCommenting(true);
    store.open(spot);
    expect(store.dismiss()).toBe(true);
    expect(store.composer).toBeNull();

    store.open(spot);
    store.handleKey(key("Escape"));
    expect(store.composer).toBeNull();
    expect(store.commenting).toBe(false);

    expect(createChat).not.toHaveBeenCalled();
    expect(fetchMock).not.toHaveBeenCalled();
    expect(store.pins).toEqual({});
  });

  it("a composer with text is not thrown away by a click away, Esc or another click on the page", () => {
    const { store } = setup();
    store.setCommenting(true);
    store.open(spot);
    store.setText("make this bigger");

    expect(store.dismiss()).toBe(false);
    store.handleKey(key("Escape"));
    store.open({ ...spot, device: "tablet" });

    expect(store.commenting).toBe(true);
    expect(store.composer).toMatchObject({ device: "desktop", text: "make this bigger" });
  });

  it("another click on the page moves an empty composer there", () => {
    const { store } = setup();
    store.setCommenting(true);
    store.open(spot);
    store.open({ ...spot, device: "tablet", path: "/" });
    expect(store.composer).toMatchObject({ device: "tablet", path: "/" });
  });
});

describe("F1.4: submitting a comment", () => {
  it("starts a chat, sends the first message, then saves the pin with that session", async () => {
    const { store, calls, createChat, sendChatMessage, attachChatFile, fetchMock } = setup();
    store.setCommenting(true);
    store.open(spot, "data:image/png;base64,AAAA");
    store.setText("  make this bigger ");

    await expect(store.submit("site-1")).resolves.toBe(true);

    expect(calls).toEqual(["createChat", "sendChatMessage", "POST pin"]);
    // The element's picture is uploaded to this project as the PNG the page took.
    expect(attachChatFile).toHaveBeenCalledTimes(1);
    const [shotProject, shot] = attachChatFile.mock.calls[0] as unknown as [string, Blob];
    expect(shotProject).toBe("site-1");
    expect(shot.type).toBe("image/png");
    expect(shot.size).toBe(3);
    expect(createChat).toHaveBeenCalledWith("site-1", "claude", null);
    const [project, session, text] = sendChatMessage.mock.calls[0] as unknown as [string, string, string];
    expect([project, session]).toEqual(["site-1", "chat-new"]);
    expect(text).toContain("make this bigger");
    expect(text).toContain("Page: /pricing");
    expect(text).toContain("Frame: Desktop");
    expect(text).toContain("Element: h1.title");
    expect(text).toContain("Selector: body > main > h1");
    expect(text).toContain("Source: src/pages/pricing.astro:4:3");
    expect(text).toContain("Screenshot of the element: /tmp/orso/shots/h1.png");

    const [url, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toBe("http://127.0.0.1:7800/api/projects/site-1/pins");
    expect(JSON.parse(init.body as string)).toEqual({
      path: "/pricing",
      device: "desktop",
      selector: "body > main > h1",
      file: "src/pages/pricing.astro",
      loc: "4:3",
      fx: 0.25,
      fy: 0.5,
      // The page point (scroll included), not the frame's viewport point the composer used.
      x: 120,
      y: 1080,
      sessionId: "chat-new",
      note: "make this bigger",
    });
    expect(store.pins["site-1"]).toHaveLength(1);
    expect(store.pins["site-1"]![0]).toMatchObject({ number: 1, sessionId: "chat-new", note: "make this bigger" });
  });

  it("uploads no picture and leaves the screenshot line out when the page took none", async () => {
    const { store, attachChatFile, sendChatMessage } = setup();
    store.open(spot);
    store.setText("make this bigger");

    await store.submit("site-1");

    expect(attachChatFile).not.toHaveBeenCalled();
    expect((sendChatMessage.mock.calls[0] as unknown as string[])[2]).not.toContain("Screenshot");
  });

  it("does not submit an empty note", async () => {
    const { store, createChat } = setup();
    store.open(spot);
    store.setText("   ");
    await expect(store.submit("site-1")).resolves.toBe(false);
    expect(createChat).not.toHaveBeenCalled();
    expect(store.composer).not.toBeNull();
  });
});

describe("F1.5: after a comment", () => {
  it("shows the new session, turns the tool off, and leaves the session the designer was in running", async () => {
    const { store, chat, outbox } = setup();
    // The daemon's list: the old session mid-turn, the new one just started.
    (h.daemon.api as Record<string, unknown>).listChats = vi.fn(async () => ({
      chats: [
        { id: "chat-new", provider: "claude", updatedAt: 2, running: true },
        { id: "chat-old", provider: "claude", updatedAt: 1, running: true },
      ],
      running: "chat-old",
    }));
    chat.setActive("site-1", "chat-old");
    chat.setChatRunning("site-1", "chat-old", true);
    const before = outbox.sent;
    store.setCommenting(true);
    store.open(spot);
    store.setText("make this bigger");

    await store.submit("site-1");
    await flushPromises();

    expect(chat.activeChatId("site-1")).toBe("chat-new");
    expect(chat.isChatRunning("site-1", "chat-old")).toBe(true);
    expect(store.commenting).toBe(false);
    expect(store.composer).toBeNull();
    // The chat column is asked to show itself.
    expect(outbox.sent).toBe(before + 1);
  });
});

describe("F1.7: a failed submit", () => {
  it("keeps the composer open with its text and the error when the chat can't be started, and saves no pin", async () => {
    const { store, chat, fetchMock } = setup({
      createChat: async () => {
        throw new Error("Set up your assistant to start chatting");
      },
    });
    chat.setActive("site-1", "chat-old");
    store.setCommenting(true);
    store.open(spot);
    store.setText("make this bigger");

    await expect(store.submit("site-1")).resolves.toBe(false);

    expect(store.composer?.text).toBe("make this bigger");
    expect(store.error).toBe("Set up your assistant to start chatting");
    expect(store.commenting).toBe(true);
    expect(fetchMock).not.toHaveBeenCalled();
    expect(store.pins).toEqual({});
    expect(chat.activeChatId("site-1")).toBe("chat-old");
  });

  it("keeps the composer open with its text and the error when the first message fails", async () => {
    const { store, fetchMock } = setup({
      sendChatMessage: async () => {
        throw new Error("Start a change first");
      },
    });
    store.open(spot);
    store.setText("make this bigger");

    await expect(store.submit("site-1")).resolves.toBe(false);

    expect(store.composer?.text).toBe("make this bigger");
    expect(store.error).toBe("Start a change first");
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("keeps the composer open with its text and the error when the pin can't be saved, and leaves no pin; a retry works", async () => {
    let fail = true;
    const { store, chat, createChat } = setup({
      pin: (body) =>
        fail
          ? new Response(JSON.stringify({ error: { code: "EIO", message: "saving the pin failed: disk full" } }), { status: 500 })
          : new Response(JSON.stringify(savedPin(body)), { status: 201 }),
    });
    chat.setActive("site-1", "chat-old");
    store.setCommenting(true);
    store.open(spot);
    store.setText("make this bigger");

    await expect(store.submit("site-1")).resolves.toBe(false);

    expect(store.composer?.text).toBe("make this bigger");
    expect(store.error).toBe("saving the pin failed: disk full");
    expect(store.pins).toEqual({});
    expect(chat.activeChatId("site-1")).toBe("chat-old");

    fail = false;
    await expect(store.submit("site-1")).resolves.toBe(true);
    // A retry continues from the pin save: no second chat (F1.9).
    expect(createChat).toHaveBeenCalledTimes(1);
    expect(store.error).toBeNull();
    expect(store.pins["site-1"]).toHaveLength(1);
  });
});

describe("F1.9: a retry continues from the step that failed", () => {
  const pinBody = (fetchMock: ReturnType<typeof setup>["fetchMock"], n: number) =>
    JSON.parse((fetchMock.mock.calls[n] as unknown as [string, RequestInit])[1].body as string);

  it("when starting the chat failed, the retry starts it, then sends the note once", async () => {
    let fail = true;
    const { store, calls, createChat, sendChatMessage } = setup({
      createChat: async () => {
        if (fail) throw new Error("no agent");
        return { id: "chat-new", provider: "claude", updatedAt: 1 };
      },
    });
    store.open(spot);
    store.setText("make this bigger");
    await expect(store.submit("site-1")).resolves.toBe(false);
    expect(store.composer?.session).toBeUndefined();

    fail = false;
    await expect(store.submit("site-1")).resolves.toBe(true);

    expect(createChat).toHaveBeenCalledTimes(2);
    expect(sendChatMessage).toHaveBeenCalledTimes(1);
    expect(calls.slice(-3)).toEqual(["createChat", "sendChatMessage", "POST pin"]);
  });

  it("when sending the note failed, the retry reuses the session and sends the note once more", async () => {
    let fail = true;
    const { store, createChat, sendChatMessage, fetchMock } = setup({
      sendChatMessage: async () => {
        if (fail) throw new Error("Start a change first");
      },
    });
    store.open(spot);
    store.setText("make this bigger");
    await expect(store.submit("site-1")).resolves.toBe(false);
    expect(store.composer?.session).toBe("chat-new");
    // The note never arrived, so the text is still editable.
    store.setText("make this much bigger");
    expect(store.composer?.text).toBe("make this much bigger");

    fail = false;
    await expect(store.submit("site-1")).resolves.toBe(true);

    expect(createChat).toHaveBeenCalledTimes(1);
    expect(sendChatMessage).toHaveBeenCalledTimes(2);
    expect((sendChatMessage.mock.calls[1] as unknown as string[])[1]).toBe("chat-new");
    expect(pinBody(fetchMock, 0)).toMatchObject({ sessionId: "chat-new", note: "make this much bigger" });
  });

  it("when saving the pin failed, the retry only saves the pin; edits after the note was sent don't resend it", async () => {
    let fail = true;
    const { store, createChat, sendChatMessage, fetchMock } = setup({
      pin: (body) => (fail ? new Response("{}", { status: 500 }) : new Response(JSON.stringify(savedPin(body)), { status: 201 })),
    });
    store.open(spot);
    store.setText("make this bigger");
    await expect(store.submit("site-1")).resolves.toBe(false);
    expect(store.composer).toMatchObject({ session: "chat-new", sentNote: "make this bigger" });

    // The note was delivered: the text is read-only, so an edit does not change it.
    store.setText("something else");
    expect(store.composer?.text).toBe("make this bigger");

    fail = false;
    await expect(store.submit("site-1")).resolves.toBe(true);

    expect(createChat).toHaveBeenCalledTimes(1);
    expect(sendChatMessage).toHaveBeenCalledTimes(1);
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(pinBody(fetchMock, 1)).toMatchObject({ sessionId: "chat-new", note: "make this bigger" });
    expect(store.pins["site-1"]).toHaveLength(1);
  });

  it("after Cancel, a new comment starts clean: a new chat and a new message", async () => {
    const { store, createChat, sendChatMessage } = setup({ pin: () => new Response("{}", { status: 500 }) });
    store.setCommenting(true);
    store.open(spot);
    store.setText("make this bigger");
    await expect(store.submit("site-1")).resolves.toBe(false);

    store.discard();
    expect(store.composer).toBeNull();
    store.open(spot);
    expect(store.composer?.session).toBeUndefined();
    expect(store.composer?.sentNote).toBeUndefined();
    store.setText("make this bigger");
    await store.submit("site-1");

    expect(createChat).toHaveBeenCalledTimes(2);
    expect(sendChatMessage).toHaveBeenCalledTimes(2);
  });

  it("closing the tool also starts clean", async () => {
    const { store, createChat } = setup({ pin: () => new Response("{}", { status: 500 }) });
    store.setCommenting(true);
    store.open(spot);
    store.setText("hi");
    await store.submit("site-1");

    store.setCommenting(false);
    store.setCommenting(true);
    store.open(spot);
    store.setText("hi");
    await store.submit("site-1");

    expect(createChat).toHaveBeenCalledTimes(2);
  });
});

describe("what the page names is checked before anything is sent", () => {
  it("a comment the daemon would refuse as too long starts no chat, so a retry can't run the agent twice", async () => {
    const { store, createChat, sendChatMessage, fetchMock } = setup();
    store.open(spot);
    store.setText("x".repeat(4001));

    await expect(store.submit("site-1")).resolves.toBe(false);

    expect(store.error).toMatch(/too long/);
    expect(store.composer?.text).toHaveLength(4001);
    expect(createChat).not.toHaveBeenCalled();
    expect(sendChatMessage).not.toHaveBeenCalled();
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("a source file outside the project, or a location that isn't line:col, is left out of the pin and the message", async () => {
    const { store, sendChatMessage, fetchMock } = setup();
    store.open({ ...spot, element: { ...spot.element, file: "/etc/passwd", loc: "1:2" } });
    store.setText("hi");

    await expect(store.submit("site-1")).resolves.toBe(true);

    const body = JSON.parse((fetchMock.mock.calls[0] as unknown as [string, RequestInit])[1].body as string);
    expect("file" in body || "loc" in body).toBe(false);
    expect((sendChatMessage.mock.calls[0] as unknown as string[])[2]).not.toContain("Source:");
  });

  it("closing the tool while a comment is being sent doesn't discard it", async () => {
    let release!: () => void;
    const { store } = setup({ sendChatMessage: () => new Promise<void>((r) => (release = r)) });
    store.setCommenting(true);
    store.open(spot);
    store.setText("hi");

    const pending = store.submit("site-1");
    await vi.waitFor(() => expect(release).toBeTypeOf("function"));
    store.setCommenting(false);
    expect(store.composer?.text).toBe("hi");
    release();
    await expect(pending).resolves.toBe(true);
    expect(store.pins["site-1"]).toHaveLength(1);
  });
});

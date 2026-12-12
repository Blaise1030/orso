import { describe, expect, it, vi } from "vitest";
import type { DaemonEvent, UiChunk } from "@/core/types";
import { bindAgent, branchDiff, chatHistory, checkpointLog, createChat, listChats, sendMessage } from "./agent";

/** Run one scripted turn to its end and return what it streamed. */
async function turn(text: string) {
  vi.useFakeTimers();
  const chunks: UiChunk[] = [];
  const events: DaemonEvent[] = [];
  bindAgent({ chunk: (_id, chunk) => chunks.push(chunk), event: (event) => events.push(event) });
  const chat = createChat("claude");
  sendMessage(chat.id, text);
  await vi.runAllTimersAsync();
  vi.useRealTimers();
  return { chat, chunks, events };
}

describe("demo assistant", () => {
  it("answers the headline request with an edit, a checkpoint and the end of the turn", async () => {
    const { chat, chunks, events } = await turn("Make the homepage headline punchier\n\n[tab: preview path: /]");
    expect(chunks.map((c) => c.type)).toEqual(expect.arrayContaining(["user_text", "tool_call", "checkpoint", "turn_end"]));
    expect(chunks.at(-1)).toMatchObject({ type: "turn_end" });
    expect(events.map((e) => e.type)).toEqual(expect.arrayContaining(["checkpoint.created", "chat.turn"]));
    expect(branchDiff()).toContain('+      "headline": "Your repo is the CMS.",');
    expect(checkpointLog().checkpoints[0]?.summary).toBe("Make the homepage headline punchier");
    expect(listTitle(chat.id)).toBe("Make the homepage headline punchier");
  });

  it("keeps the replayable history and treats unknown chats as drafts", async () => {
    const { chat } = await turn("Fix typos on the About page");
    expect(chatHistory(chat.id)?.chunks.some((c) => c.type === "text_delta")).toBe(true);
    expect(chatHistory("never-seen")).toBeNull();
  });

  it("explains itself for a request it has no script for", async () => {
    const { chunks } = await turn("Translate everything to Malay");
    const text = chunks.flatMap((c) => (c.type === "text_delta" ? [c.text] : [])).join("");
    expect(text).toContain("prepared requests");
  });
});

const listTitle = (id: string) => listChats().chats.find((c) => c.id === id)?.title;

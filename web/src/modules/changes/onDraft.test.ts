import { beforeEach, describe, expect, it, vi } from "vitest";
import { createPinia, setActivePinia } from "pinia";
import { ApiError } from "@/core/api";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";

const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));
import { chatDraftName, onDraft, useChangesStore } from "@/modules/changes";

describe("chatDraftName", () => {
  it.each([
    ["Fix the typo", "Fix the typo"],
    ["Make the hero shorter and punchier", "Make the hero shorter and punchier"],
    ["Make the homepage hero shorter and punchier please", "Make the homepage hero shorter and…"],
    ["  Fix\n\nthe   typo ", "Fix the typo"],
    // Exactly 40 characters stay whole; 41 are cut to 40 with the "…".
    ["a".repeat(40), "a".repeat(40)],
    ["a".repeat(41), `${"a".repeat(39)}…`],
    // Six words of exactly 40 characters with a seventh after them: the "…" still fits in 40.
    ["Rewrite the pricing page introduction so readers", "Rewrite the pricing page introduction s…"],
    // Six words longer than 40 characters: the limit cuts first, with no space before the "…".
    ["Reorganise documentation navigation, breadcrumbs and footers", "Reorganise documentation navigation, br…"],
    ["Reorganise the documentation navigation b footers", "Reorganise the documentation navigation…"],
    // Characters, not UTF-16 units: an emoji is never cut in half.
    ["🎉".repeat(41), `${"🎉".repeat(39)}…`],
    ["", "New draft"],
  ])("%j is named %j", (message, name) => {
    expect(chatDraftName(message)).toBe(name);
  });
});

describe("onDraft", () => {
  const refused = () => new ApiError("CHANGE_REQUIRED", "Start a change first", 409);
  let createChange: ReturnType<typeof vi.fn>;
  beforeEach(() => {
    createChange = vi.fn(async (_p: string, title: string) => ({ branch: "content/new", title }));
    h.daemon = createFakeDaemon({ createChange });
    setActivePinia(createPinia());
    useChangesStore().projectId = "p";
  });

  it("starts a draft when the Live site refuses, then sends once more on it", async () => {
    const send = vi.fn().mockRejectedValueOnce(refused()).mockResolvedValueOnce("saved");
    await expect(onDraft("p", "Design", "main", send)).resolves.toBe("saved");
    expect(createChange.mock.calls).toEqual([["p", "Design"]]);
    expect(send.mock.calls).toEqual([["main"], ["content/new"]]);
  });

  it("a write that is taken, or refused for another reason, starts no draft", async () => {
    await onDraft("p", "Design", "main", async () => "saved");
    const other = new ApiError("CONFLICT", "File changed", 409, { reason: "stale_content" });
    await expect(onDraft("p", "Design", "main", async () => { throw other; })).rejects.toBe(other);
    expect(createChange).not.toHaveBeenCalled();
  });

  it("an edit opened on the Live site goes to the draft that is open now; one opened on a draft stays there", async () => {
    useChangesStore().active = { branch: "content/chat", title: "Chat" };
    const send = vi.fn(async (_branch: string) => "saved");
    await onDraft("p", "Design", "main", send);
    await onDraft("p", "Design", "content/a", send);
    expect(send.mock.calls).toEqual([["content/chat"], ["content/a"]]);
    expect(createChange).not.toHaveBeenCalled();
  });

  it("rejects with why the draft can't start, sending nothing more", async () => {
    createChange.mockRejectedValueOnce(new Error("Couldn't reach GitHub"));
    const send = vi.fn().mockRejectedValue(refused());
    await expect(onDraft("p", "Design", "main", send)).rejects.toThrow("Couldn't reach GitHub");
    expect(send).toHaveBeenCalledTimes(1);
  });

  it("starts no draft in another project the writer moved to meanwhile", async () => {
    const refusal = refused();
    const send = vi.fn(async () => { useChangesStore().projectId = "q"; throw refusal; });
    await expect(onDraft("p", "Design", "main", send)).rejects.toBe(refusal);
    expect(createChange).not.toHaveBeenCalled();
    expect(send).toHaveBeenCalledTimes(1);
  });

  it("sends on the new draft even when the writer opened another project while it started", async () => {
    createChange.mockImplementationOnce(async (_p: string, title: string) => {
      useChangesStore().projectId = "q";
      return { branch: "content/new", title };
    });
    const send = vi.fn().mockRejectedValueOnce(refused()).mockResolvedValueOnce("saved");
    await expect(onDraft("p", "Design", "main", send)).resolves.toBe("saved");
    expect(send.mock.calls).toEqual([["main"], ["content/new"]]);
    expect([useChangesStore().projectId, useChangesStore().active]).toEqual(["q", null]);
  });

  it("a draft closed in another window no longer counts: the write starts a new one", async () => {
    h.daemon = createFakeDaemon({ createChange, activeChange: async () => { throw new ApiError("ENOENT", "No active change", 404); } });
    setActivePinia(createPinia());
    Object.assign(useChangesStore(), { projectId: "p", active: { branch: "content/gone", title: "Gone" } });
    const send = vi.fn().mockRejectedValueOnce(refused()).mockResolvedValueOnce("saved");
    await expect(onDraft("p", "Design", "main", send)).resolves.toBe("saved");
    expect(send.mock.calls).toEqual([["content/gone"], ["content/new"]]);
  });
});

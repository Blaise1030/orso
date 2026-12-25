// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";
import { ApiError } from "@/core/api";
import type { PrStatus } from "@/core/types";

const h = vi.hoisted(() => ({
  daemon: null as unknown as FakeDaemon,
  toastLoading: vi.fn(),
  toastInfo: vi.fn(),
  toastSuccess: vi.fn(),
  toastWarning: vi.fn(),
  toastError: vi.fn(),
  toastDismiss: vi.fn(),
}));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));
vi.mock("@/lib/toast", () => ({
  toast: {
    loading: h.toastLoading,
    info: h.toastInfo,
    success: h.toastSuccess,
    warning: h.toastWarning,
    error: h.toastError,
    dismiss: h.toastDismiss,
  },
}));

import { DEPLOY_POLL_MS, DEPLOY_TIMEOUT_MS, LIST_POLL_MS, LIST_RETRY_MS, SQUASH_NOTE_KEY, SQUASH_UNAVAILABLE, STATUS_POLL_MS, useChangesStore } from "./store";
import { useFilesStore } from "@/modules/files";
import { usePreviewStore } from "@/modules/preview";
import { useContentStore } from "@/modules/content";
import { useAgentProvidersStore, useChatStore } from "@/modules/chat";
import { useDesignStore } from "@/modules/design";
import { useSettingsStore } from "@/modules/settings";

function setup(api: Record<string, unknown> = {}) {
  h.daemon = createFakeDaemon(api);
  setActivePinia(createPinia());
  return useChangesStore();
}

const HINT = {
  settingsUrl: "https://github.com/acme/site/settings/branches",
  docsUrl: "/api/docs/branch-protection",
};

beforeEach(() => {
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

describe("changes store", () => {
  // F2.1, F4.1: a save refused on the Live site starts a draft named after what was saved.
  it("ensureDraft starts a draft with the given name and makes it current", async () => {
    const createChange = vi.fn(async () => ({ branch: "content/introducing-orso", title: "Introducing orso" }));
    const store = setup({ createChange, tree: vi.fn(async () => ({ entries: [] })) });
    store.projectId = "site";
    await store.ensureDraft("Introducing orso");
    expect(createChange).toHaveBeenCalledWith("site", "Introducing orso");
    expect(store.active).toEqual({ branch: "content/introducing-orso", title: "Introducing orso" });
  });

  // F2.4: two saves refused before the first draft exists start exactly one draft.
  it("ensureDraft called twice before the first draft exists creates one draft", async () => {
    let finish!: (c: { branch: string; title: string }) => void;
    const createChange = vi.fn(() => new Promise<{ branch: string; title: string }>((r) => { finish = r; }));
    const store = setup({ createChange, tree: vi.fn(async () => ({ entries: [] })) });
    store.projectId = "site";
    const first = store.ensureDraft("Introducing orso");
    const second = store.ensureDraft("Introducing orso");
    await flushPromises();
    expect(createChange).toHaveBeenCalledTimes(1);
    finish({ branch: "content/introducing-orso", title: "Introducing orso" });
    await Promise.all([first, second]);
    expect(createChange).toHaveBeenCalledTimes(1);
    expect(store.active?.branch).toBe("content/introducing-orso");
    // A refusal that comes back after the draft exists uses it too.
    await store.ensureDraft("Introducing orso");
    expect(createChange).toHaveBeenCalledTimes(1);
  });

  // F2.5: on a draft there is nothing to start.
  it("ensureDraft on a draft starts none", async () => {
    const createChange = vi.fn();
    const store = setup({ createChange });
    store.projectId = "site";
    store.active = { branch: "content/launch", title: "Launch" };
    await store.ensureDraft("Introducing orso");
    expect(createChange).not.toHaveBeenCalled();
  });

  // The writer opened another project while the draft was starting: that project's state stays.
  it("a draft that starts after another project was opened leaves that project's draft alone", async () => {
    const finish: Record<string, (c: { branch: string; title: string }) => void> = {};
    const createChange = vi.fn((id: string) => new Promise<{ branch: string; title: string }>((r) => { finish[id] = r; }));
    const store = setup({ createChange, tree: vi.fn(async () => ({ entries: [] })) });
    store.projectId = "site";
    const first = store.ensureDraft("Design");
    store.projectId = "other";
    // The other project's own save starts its own draft, not the first project's.
    const second = store.ensureDraft("Site settings");
    expect(createChange.mock.calls).toEqual([["site", "Design"], ["other", "Site settings"]]);
    finish.site!({ branch: "content/design", title: "Design" });
    await expect(first).resolves.toEqual({ branch: "content/design", title: "Design" });
    expect([store.projectId, store.active]).toEqual(["other", null]);
    finish.other!({ branch: "content/site-settings", title: "Site settings" });
    await second;
    expect(store.active?.branch).toBe("content/site-settings");
  });

  // A failed start can be tried again.
  it("ensureDraft rejects when the draft can't start, and a later call tries again", async () => {
    const createChange = vi.fn().mockRejectedValueOnce(new Error("offline")).mockResolvedValueOnce({ branch: "content/a", title: "A" });
    const store = setup({ createChange, tree: vi.fn(async () => ({ entries: [] })) });
    store.projectId = "site";
    await expect(store.ensureDraft("A")).rejects.toThrow("offline");
    await store.ensureDraft("A");
    expect(createChange).toHaveBeenCalledTimes(2);
  });

  describe("a list GitHub is slow to answer", () => {
    const LOCAL = { branch: "content/a", title: "A" };
    const REMOTE = { branch: "feat/b", title: "B", remote: true, prState: "open" as const };
    beforeEach(() => void vi.useFakeTimers());
    afterEach(() => void vi.useRealTimers());

    it("shows local tasks at once, then the rest when GitHub answers", async () => {
      const listChanges = vi.fn()
        .mockResolvedValueOnce({ changes: [LOCAL], defaultBranch: "main", prsPending: true })
        .mockResolvedValue({ changes: [{ ...LOCAL, prState: "draft" }, REMOTE], defaultBranch: "main" });
      const store = setup({ listChanges });
      const done = store.list("site");
      await vi.advanceTimersByTimeAsync(0);
      expect(store.items.map((c) => c.branch)).toEqual(["content/a"]);
      expect(store.pullsState).toBe("checking");
      await vi.advanceTimersByTimeAsync(LIST_POLL_MS);
      await done;
      expect(store.items).toEqual([{ ...LOCAL, prState: "draft" }, REMOTE]);
      expect(store.pullsState).toBe("answered");
      expect(store.listing).toBe(false);
    });

    it("keeps what the last list said, main's protection included, and gives up in the end", async () => {
      const listChanges = vi.fn()
        .mockResolvedValueOnce({ changes: [{ ...LOCAL, prState: "draft" }, REMOTE], defaultBranch: "main", mainProtected: true })
        .mockResolvedValue({ changes: [LOCAL], defaultBranch: "main", mainProtected: false, prsPending: true });
      const store = setup({ listChanges });
      await store.list("site");
      const done = store.list("site");
      await vi.advanceTimersByTimeAsync(LIST_RETRY_MS + LIST_POLL_MS);
      await done;
      expect(store.items).toEqual([{ ...LOCAL, prState: "draft" }, REMOTE]);
      expect(store.mainProtected).toBe(true);
      expect(store.pullsState).toBe("failed");
      expect(store.listing).toBe(false);
    });

    it("stops asking once another project is open", async () => {
      const listChanges = vi.fn(async () => ({ changes: [LOCAL], defaultBranch: "main", prsPending: true }));
      const store = setup({ listChanges });
      const done = store.list("site");
      await vi.advanceTimersByTimeAsync(0);
      store.projectId = "other";
      await vi.advanceTimersByTimeAsync(LIST_POLL_MS);
      await done;
      expect(listChanges).toHaveBeenCalledTimes(1);
    });
  });

  it("sets active change after create", async () => {
    const createChange = vi.fn(async () => ({
      branch: "content/launch-week",
      title: "Launch week",
    }));
    const store = setup({ createChange, tree: vi.fn(async () => ({ entries: [] })) });
    await store.create("site", "New post: Launch week");
    expect(createChange).toHaveBeenCalledWith("site", "New post: Launch week");
    expect(store.active).toEqual({ branch: "content/launch-week", title: "Launch week" });
    expect(store.projectId).toBe("site");
  });

  it("create refreshes files and preview", async () => {
    const store = setup({
      createChange: vi.fn(async () => ({ branch: "content/x", title: "X" })),
      tree: vi.fn(async () => ({ entries: [] })),
    });
    const files = useFilesStore();
    files.projectId = "site";
    const refresh = vi.spyOn(files, "refresh").mockResolvedValue();
    const preview = usePreviewStore();
    const reload = vi.spyOn(preview, "reload");

    await store.create("site", "X");
    expect(refresh).toHaveBeenCalled();
    expect(reload).toHaveBeenCalled();
  });

  it("list loads open changes", async () => {
    const listChanges = vi.fn(async () => ({ changes: [
      { branch: "content/newer", title: "Newer", lastEdited: 200 },
      { branch: "content/older", title: "Older", lastEdited: 100 },
    ], defaultBranch: "main" }));
    const store = setup({ listChanges });
    await store.list("site");
    expect(listChanges).toHaveBeenCalledWith("site");
    expect(store.items.map((c) => c.branch)).toEqual(["content/newer", "content/older"]);
  });

  it("the live branch is main until the daemon names the repo's default branch", async () => {
    const store = setup({ listChanges: vi.fn(async () => ({ changes: [], defaultBranch: "master" })) });
    expect(store.defaultBranch).toBe("main");
    await store.list("site");
    expect(store.defaultBranch).toBe("master");
  });

  it("refreshDefaultBranch reads it quietly and keeps main when the list fails", async () => {
    const listChanges = vi.fn(async () => ({ changes: [{ branch: "content/a", title: "A" }], defaultBranch: "master" }));
    const store = setup({ listChanges, activeChange: vi.fn(async () => { throw new Error("nope"); }) });
    store.projectId = "site";
    await store.refreshDefaultBranch("site");
    expect(store.defaultBranch).toBe("master");
    expect(store.listing).toBe(false);

    const failing = setup({ listChanges: vi.fn(async () => { throw new Error("git not ready"); }) });
    failing.projectId = "site";
    await failing.refreshDefaultBranch("site");
    expect(failing.defaultBranch).toBe("main");
    expect(failing.error).toBeNull();
  });

  // Drafts instead of tasks, F6.2/F6.3 (#572): Publish waits for an approval only on a protected main.
  it("reads whether main is protected with the draft list, and forgets it for another project", async () => {
    const listChanges = vi.fn(async () => ({ changes: [], defaultBranch: "main", mainProtected: true }));
    const store = setup({ listChanges, activeChange: vi.fn(async () => { throw new Error("nope"); }) });
    expect(store.mainProtected).toBe(false);
    store.projectId = "site";
    await store.refreshDefaultBranch("site");
    expect(store.mainProtected).toBe(true);
    listChanges.mockResolvedValue({ changes: [], defaultBranch: "main", mainProtected: false });
    await store.list("site");
    expect(store.mainProtected).toBe(false);
    listChanges.mockResolvedValue({ changes: [], defaultBranch: "main", mainProtected: true });
    await store.list("site");
    await store.load("other");
    expect(store.mainProtected).toBe(false);
  });

  it("going live on a master repo refreshes every view for master", async () => {
    const open = [{ branch: "content/lw", title: "LW" }];
    const store = setup({
      leaveChange: vi.fn(async () => ({ branch: "master" })),
      liveSiteUrl: vi.fn(async () => null),
      listChanges: vi.fn(async () => ({ changes: open, defaultBranch: "master" })),
      tree: vi.fn(async () => ({ entries: [] })),
    });
    vi.spyOn(useFilesStore(), "refresh").mockResolvedValue();
    const refreshForBranch = vi.spyOn(useContentStore(), "refreshForBranch").mockResolvedValue();
    vi.spyOn(useDesignStore(), "refreshForBranch").mockResolvedValue();
    vi.spyOn(useSettingsStore(), "refreshForBranch").mockResolvedValue();
    store.projectId = "site";
    store.active = { branch: "content/lw", title: "LW" };

    await store.goLive("site");

    expect(store.defaultBranch).toBe("master");
    expect(refreshForBranch).toHaveBeenLastCalledWith("master");
  });

  it("switchTo a remote task asks the daemon to pick it up", async () => {
    const switchChange = vi.fn(async () => ({ branch: "content/fix-typo", title: "Fix the typo" }));
    const store = setup({ switchChange, tree: vi.fn(async () => ({ entries: [] })) });
    store.items = [{ branch: "content/fix-typo", title: "Fix the typo", remote: true, prState: "open" }];

    await store.switchTo("site", "content/fix-typo");

    expect(switchChange).toHaveBeenCalledWith("site", "content/fix-typo", { remote: true });
    expect(store.active).toEqual({ branch: "content/fix-typo", title: "Fix the typo" });
  });

  it("switching branch closes the last branch's conflict toast and sync error; a failed switch keeps them", async () => {
    let fail = true;
    const switchChange = vi.fn(async () => {
      if (fail) throw new Error("checkout failed");
      return { branch: "content/alpha", title: "Alpha" };
    });
    const store = setup({ switchChange, tree: vi.fn(async () => ({ entries: [] })) });
    store.syncError = "Couldn't start combining";
    h.toastDismiss.mockClear();

    await expect(store.switchTo("site", "content/alpha")).rejects.toThrow();
    expect(h.toastDismiss).not.toHaveBeenCalledWith("changes-conflict");
    expect(store.syncError).toBe("Couldn't start combining");

    fail = false;
    await store.switchTo("site", "content/alpha");
    expect(h.toastDismiss).toHaveBeenCalledWith("changes-conflict");
    expect(store.syncError).toBeNull();
  });

  it("switchTo a remote task with a chat running fetches nothing until confirmed", async () => {
    const switchChange = vi.fn(async () => ({ branch: "content/fix-typo", title: "Fix the typo" }));
    const stopChat = vi.fn(async () => ({ stopped: true }));
    const store = setup({ switchChange, stopChat, tree: vi.fn(async () => ({ entries: [] })) });
    useChatStore().running.site = "c1";
    store.active = { branch: "content/old", title: "Old" };
    store.items = [{ branch: "content/fix-typo", title: "Fix the typo", remote: true }];

    expect(await store.switchTo("site", "content/fix-typo")).toBeNull();
    expect(store.pendingSwitch?.toTitle).toBe("Fix the typo");
    expect(switchChange).not.toHaveBeenCalled();

    await store.confirmSwitch();
    expect(switchChange).toHaveBeenCalledWith("site", "content/fix-typo", { remote: true });
  });

  it("switchTo sets active and refreshes tree/preview", async () => {
    const switchChange = vi.fn(async () => ({
      branch: "content/alpha",
      title: "Alpha",
    }));
    const store = setup({
      switchChange,
      tree: vi.fn(async () => ({ entries: [] })),
    });
    const files = useFilesStore();
    files.projectId = "site";
    const refresh = vi.spyOn(files, "refresh").mockResolvedValue();
    const preview = usePreviewStore();
    const reload = vi.spyOn(preview, "reload");

    await store.switchTo("site", "content/alpha");
    expect(switchChange).toHaveBeenCalledWith("site", "content/alpha");
    expect(store.active).toEqual({ branch: "content/alpha", title: "Alpha" });
    expect(refresh).toHaveBeenCalled();
    expect(reload).toHaveBeenCalled();
  });

  it("switchTo still reloads the preview when the content refresh fails", async () => {
    const store = setup({
      switchChange: vi.fn(async () => ({ branch: "content/alpha", title: "Alpha" })),
      tree: vi.fn(async () => ({ entries: [] })),
    });
    vi.spyOn(useFilesStore(), "refresh").mockResolvedValue();
    vi.spyOn(useContentStore(), "refreshForBranch").mockRejectedValue(new Error("preview not ready"));
    vi.spyOn(useDesignStore(), "refreshForBranch").mockResolvedValue();
    vi.spyOn(useSettingsStore(), "refreshForBranch").mockResolvedValue();
    const reload = vi.spyOn(usePreviewStore(), "reload");

    await store.switchTo("site", "content/alpha");
    expect(store.active?.branch).toBe("content/alpha");
    expect(reload).toHaveBeenCalled();
  });

  it("switchTo and create refresh Content for the new branch", async () => {
    const store = setup({
      switchChange: vi.fn(async () => ({ branch: "content/alpha", title: "Alpha" })),
      createChange: vi.fn(async () => ({ branch: "content/beta", title: "Beta" })),
      tree: vi.fn(async () => ({ entries: [] })),
    });
    vi.spyOn(useFilesStore(), "refresh").mockResolvedValue();
    const refreshForBranch = vi.spyOn(useContentStore(), "refreshForBranch").mockResolvedValue();

    await store.switchTo("site", "content/alpha");
    expect(refreshForBranch).toHaveBeenLastCalledWith("content/alpha");
    await store.create("site", "Beta");
    expect(refreshForBranch).toHaveBeenLastCalledWith("content/beta");
  });

  it("switchTo surfaces checkpoint-first errors", async () => {
    const store = setup({
      switchChange: vi.fn(async () => {
        throw new ApiError("CONFLICT", "Uncommitted changes — checkpoint first", 409);
      }),
    });
    await expect(store.switchTo("site", "content/alpha")).rejects.toBeInstanceOf(ApiError);
    expect(store.error).toMatch(/checkpoint/i);
  });

  it("switchTo with a chat running defers to a confirm and cancel leaves active unchanged", async () => {
    const switchChange = vi.fn(async () => ({ branch: "content/new", title: "New" }));
    const stopChat = vi.fn(async () => ({ stopped: true }));
    const store = setup({
      switchChange,
      stopChat,
      tree: vi.fn(async () => ({ entries: [] })),
    });
    useChatStore().running.site = "c1";
    store.active = { branch: "content/old", title: "Old" };
    store.items = [{ branch: "content/new", title: "New" }];

    const result = await store.switchTo("site", "content/new");

    expect(switchChange).not.toHaveBeenCalled();
    expect(result).toBeNull();
    expect(store.pendingSwitch).toEqual({
      projectId: "site",
      branch: "content/new",
      fromTitle: "Old",
      toTitle: "New",
    });

    store.cancelSwitch();
    expect(store.pendingSwitch).toBeNull();
    expect(store.active).toEqual({ branch: "content/old", title: "Old" });
    expect(switchChange).not.toHaveBeenCalled();
    expect(stopChat).not.toHaveBeenCalled();
  });

  it("confirming the switch stops the chat then switches", async () => {
    const switchChange = vi.fn(async () => ({ branch: "content/new", title: "New" }));
    const stopChat = vi.fn(async () => ({ stopped: true }));
    const store = setup({
      switchChange,
      stopChat,
      tree: vi.fn(async () => ({ entries: [] })),
    });
    const files = useFilesStore();
    files.projectId = "site";
    vi.spyOn(files, "refresh").mockResolvedValue();
    vi.spyOn(usePreviewStore(), "reload");
    useChatStore().running.site = "c1";
    store.active = { branch: "content/old", title: "Old" };
    store.items = [{ branch: "content/new", title: "New" }];

    await store.switchTo("site", "content/new");
    const change = await store.confirmSwitch();

    expect(stopChat).toHaveBeenCalledWith("site", "c1");
    expect(switchChange).toHaveBeenCalledWith("site", "content/new");
    expect(change).toEqual({ branch: "content/new", title: "New" });
    expect(store.active).toEqual({ branch: "content/new", title: "New" });
    expect(store.pendingSwitch).toBeNull();
  });

  it("stops every running chat before switching drafts", async () => {
    const switchChange = vi.fn(async () => ({ branch: "content/new", title: "New" }));
    const stopChat = vi.fn(async () => ({ stopped: true }));
    const store = setup({ switchChange, stopChat, tree: vi.fn(async () => ({ entries: [] })) });
    const files = useFilesStore();
    files.projectId = "site";
    vi.spyOn(files, "refresh").mockResolvedValue();
    vi.spyOn(usePreviewStore(), "reload");
    const chats = useChatStore();
    chats.setChatRunning("site", "c1", true);
    chats.setChatRunning("site", "c2", true);
    chats.enqueue("site", "c1", "queued one", "queued one");
    chats.enqueue("site", "c2", "queued two", "queued two");
    store.active = { branch: "content/old", title: "Old" };
    store.items = [{ branch: "content/new", title: "New" }];

    expect(await store.switchTo("site", "content/new")).toBeNull();
    await store.confirmSwitch();
    expect(stopChat).toHaveBeenCalledWith("site", "c1");
    expect(stopChat).toHaveBeenCalledWith("site", "c2");
    expect(stopChat).toHaveBeenCalledTimes(2);
    expect(chats.isQueuePaused("site", "c1")).toBe(true);
    expect(chats.isQueuePaused("site", "c2")).toBe(true);
    expect(switchChange).toHaveBeenCalledOnce();
  });

  it("switchTo toasts 'Opening this draft…' when it actually switches", async () => {
    const store = setup({
      switchChange: vi.fn(async () => ({ branch: "content/alpha", title: "Alpha" })),
      tree: vi.fn(async () => ({ entries: [] })),
    });
    const files = useFilesStore();
    files.projectId = "site";
    vi.spyOn(files, "refresh").mockResolvedValue();

    await store.switchTo("site", "content/alpha");

    expect(h.toastInfo).toHaveBeenCalledWith("Opening this draft…");
  });

  it("a canceled switch shows no toast", async () => {
    const store = setup({
      switchChange: vi.fn(async () => ({ branch: "content/new", title: "New" })),
      stopChat: vi.fn(async () => ({ stopped: true })),
      tree: vi.fn(async () => ({ entries: [] })),
    });
    useChatStore().running.site = "c1";
    store.active = { branch: "content/old", title: "Old" };
    store.items = [{ branch: "content/new", title: "New" }];

    await store.switchTo("site", "content/new");
    store.cancelSwitch();

    expect(h.toastInfo).not.toHaveBeenCalled();
  });

  it("confirming a held switch toasts once the switch runs", async () => {
    const store = setup({
      switchChange: vi.fn(async () => ({ branch: "content/new", title: "New" })),
      stopChat: vi.fn(async () => ({ stopped: true })),
      tree: vi.fn(async () => ({ entries: [] })),
    });
    const files = useFilesStore();
    files.projectId = "site";
    vi.spyOn(files, "refresh").mockResolvedValue();
    useChatStore().running.site = "c1";
    store.active = { branch: "content/old", title: "Old" };
    store.items = [{ branch: "content/new", title: "New" }];

    await store.switchTo("site", "content/new");
    expect(h.toastInfo).not.toHaveBeenCalled();
    await store.confirmSwitch();
    expect(h.toastInfo).toHaveBeenCalledWith("Opening this draft…");
  });

  it("toasts 'Updating tools for this draft…' when deps install for the open project", async () => {
    const store = setup();
    store.projectId = "site";

    h.daemon.emit({ type: "preview.deps_installing", projectId: "site" });

    expect(h.toastInfo).toHaveBeenCalledWith("Updating tools for this draft…");
  });

  it("refreshes content and preview once deps install finishes and the preview is ready", async () => {
    const store = setup();
    store.projectId = "site";
    store.active = { branch: "content/new", title: "New" };
    const content = useContentStore();
    const refreshForBranch = vi.spyOn(content, "refreshForBranch").mockResolvedValue();
    vi.spyOn(useFilesStore(), "refresh").mockResolvedValue();
    vi.spyOn(useDesignStore(), "refreshForBranch").mockResolvedValue();
    vi.spyOn(useSettingsStore(), "refreshForBranch").mockResolvedValue();
    const preview = usePreviewStore();
    const reload = vi.spyOn(preview, "reload");

    h.daemon.emit({ type: "preview.deps_installing", projectId: "site" });
    h.daemon.emit({ type: "devserver.status", projectId: "site", state: "starting" });
    expect(refreshForBranch).not.toHaveBeenCalled();

    h.daemon.emit({ type: "devserver.status", projectId: "site", state: "ready", port: 4321 });
    await vi.waitFor(() => expect(refreshForBranch).toHaveBeenCalledWith("content/new"));
    await vi.waitFor(() => expect(reload).toHaveBeenCalled());

    // A later ready (a plain restart) does not refresh content again.
    refreshForBranch.mockClear();
    h.daemon.emit({ type: "devserver.status", projectId: "site", state: "ready", port: 4321 });
    await flushPromises();
    expect(refreshForBranch).not.toHaveBeenCalled();
  });

  it("does not refresh content on ready when no install ran for the open project", async () => {
    const store = setup();
    store.projectId = "site";
    store.active = { branch: "content/new", title: "New" };
    const content = useContentStore();
    const refreshForBranch = vi.spyOn(content, "refreshForBranch").mockResolvedValue();

    h.daemon.emit({ type: "preview.deps_installing", projectId: "other" });
    h.daemon.emit({ type: "devserver.status", projectId: "site", state: "ready", port: 4321 });
    await flushPromises();
    expect(refreshForBranch).not.toHaveBeenCalled();
  });

  it("stays quiet when deps install for another project", async () => {
    const store = setup();
    store.projectId = "site";

    h.daemon.emit({ type: "preview.deps_installing", projectId: "other" });

    expect(h.toastInfo).not.toHaveBeenCalled();
  });

  it("a failed stop aborts the switch and stays on the old draft", async () => {
    const switchChange = vi.fn();
    const stopChat = vi.fn(async () => {
      throw new ApiError("IO", "could not stop the agent", 500);
    });
    const store = setup({ switchChange, stopChat });
    useChatStore().running.site = "c1";
    store.active = { branch: "content/old", title: "Old" };
    store.items = [{ branch: "content/new", title: "New" }];

    await store.switchTo("site", "content/new");
    await expect(store.confirmSwitch()).rejects.toBeInstanceOf(ApiError);

    expect(store.error).toMatch(/could not stop the agent/i);
    expect(switchChange).not.toHaveBeenCalled();
    expect(store.active).toEqual({ branch: "content/old", title: "Old" });
  });

  it("load sets active from GET /api/changes/active", async () => {
    const activeChange = vi.fn(async () => ({
      branch: "content/launch-week",
      title: "Launch week",
    }));
    const store = setup({ activeChange });
    await store.load("site");
    expect(activeChange).toHaveBeenCalledWith("site");
    expect(store.active?.title).toBe("Launch week");
  });

  it("loads old tasks as drafts: names, PRs and the checked-out one as current, as the daemon gives them (F7.1, F7.2)", async () => {
    const listChanges = vi.fn(async () => ({ changes: [
      { branch: "content/spring-launch", title: "Spring launch", prState: "open" },
      { branch: "content/fix-hero", title: "Fix hero" },
    ], defaultBranch: "main" }));
    const activeChange = vi.fn(async () => ({ branch: "content/fix-hero", title: "Fix hero" }));
    const store = setup({ listChanges, activeChange });
    await store.load("site");
    await store.list("site");
    expect(store.items.map((c) => [c.title, c.prState ?? null])).toEqual([["Spring launch", "open"], ["Fix hero", null]]);
    expect(store.active?.branch).toBe("content/fix-hero");
  });

  it("load clears active when none (ENOENT)", async () => {
    const store = setup({
      activeChange: vi.fn(async () => {
        throw new ApiError("ENOENT", "no active change", 404);
      }),
    });
    store.active = { branch: "content/old", title: "Old" };
    await store.load("site");
    expect(store.active).toBeNull();
    expect(store.error).toBeNull();
  });

  it("load fetches the live site URL when on main", async () => {
    const liveSiteUrl = vi.fn(async () => "https://acme.pages.dev");
    const store = setup({
      activeChange: vi.fn(async () => {
        throw new ApiError("ENOENT", "no active change", 404);
      }),
      liveSiteUrl,
    });
    await store.load("site");
    expect(liveSiteUrl).toHaveBeenCalledWith("site");
    expect(store.liveUrl).toBe("https://acme.pages.dev");
  });

  it("knows whether the active change has edits, and re-checks after each save", async () => {
    const changeHasEdits = vi.fn().mockResolvedValueOnce(false).mockResolvedValue(true);
    const store = setup({
      activeChange: vi.fn(async () => ({ branch: "content/lw", title: "LW" })),
      changeStatus: vi.fn(async () => null),
      changeHasEdits,
    });
    await store.load("site");
    await vi.waitFor(() => expect(store.hasEdits).toBe(false));
    expect(changeHasEdits).toHaveBeenCalledWith("site", "content/lw");

    // Another project's save says nothing about this task.
    const saved = { type: "checkpoint.created", sha: "abc", summary: "s", author: "a", ts: 1 } as const;
    h.daemon.emit({ ...saved, projectId: "other" });
    await flushPromises();
    expect(changeHasEdits).toHaveBeenCalledTimes(1);

    h.daemon.emit({ ...saved, projectId: "site" });
    await vi.waitFor(() => expect(store.hasEdits).toBe(true));
  });

  it("load clears the live site URL when opening a change", async () => {
    const liveSiteUrl = vi.fn(async () => "https://acme.pages.dev");
    const store = setup({
      activeChange: vi.fn(async () => ({ branch: "content/lw", title: "LW" })),
      changeStatus: vi.fn(async () => null),
      liveSiteUrl,
    });
    store.liveUrl = "https://stale.pages.dev";
    await store.load("site");
    expect(liveSiteUrl).not.toHaveBeenCalled();
    expect(store.liveUrl).toBeNull();
  });

  it("ignores stale load responses after project switch", async () => {
    let resolveA!: (v: { branch: string; title: string }) => void;
    const a = new Promise<{ branch: string; title: string }>((r) => {
      resolveA = r;
    });
    const activeChange = vi.fn(async (id: string) => {
      if (id === "a") return a;
      return { branch: "content/b", title: "Project B" };
    });
    const store = setup({ activeChange });

    const loadA = store.load("a");
    await store.load("b");
    expect(store.active?.title).toBe("Project B");

    resolveA({ branch: "content/a", title: "Project A" });
    await loadA;
    expect(store.active?.title).toBe("Project B");
    expect(store.projectId).toBe("b");
  });

  it("clears active when starting load for a new project", async () => {
    let resolveB!: (v: { branch: string; title: string }) => void;
    const b = new Promise<{ branch: string; title: string }>((r) => {
      resolveB = r;
    });
    const activeChange = vi.fn(async (id: string) => {
      if (id === "a") return { branch: "content/a", title: "Project A" };
      return b;
    });
    const store = setup({ activeChange });
    await store.load("a");
    expect(store.active?.title).toBe("Project A");

    const loadB = store.load("b");
    expect(store.active).toBeNull();
    resolveB({ branch: "content/b", title: "Project B" });
    await loadB;
    expect(store.active?.title).toBe("Project B");
  });

  it("error does not leave a foreign active title", async () => {
    const store = setup({
      activeChange: vi.fn(async () => {
        throw new ApiError("GIT_ERR", "git failed", 500);
      }),
    });
    store.active = { branch: "content/foreign", title: "Foreign" };
    await store.load("site");
    expect(store.active).toBeNull();
    expect(store.error).toMatch(/git failed/i);
  });

  it("share sets prUrl and clears needsSignIn", async () => {
    const shareChange = vi.fn(async () => ({
      branch: "content/launch-week",
      title: "Launch week",
      prUrl: "https://github.com/acme/site/pull/1",
    }));
    const store = setup({ shareChange });
    store.active = { branch: "content/launch-week", title: "Launch week" };
    store.needsSignIn = true;

    const url = await store.share("site", "content/launch-week");
    expect(shareChange).toHaveBeenCalledWith("site", "content/launch-week", undefined);
    expect(url).toBe("https://github.com/acme/site/pull/1");
    expect(store.prUrl).toBe("https://github.com/acme/site/pull/1");
    expect(store.needsSignIn).toBe(false);
    expect(store.active?.prUrl).toBe("https://github.com/acme/site/pull/1");
  });

  it("share 403 surfaces push-access error", async () => {
    const store = setup({
      shareChange: vi.fn(async () => {
        throw new ApiError("SANDBOX", "You don't have push access", 403);
      }),
    });
    store.active = { branch: "content/x", title: "X" };
    await expect(store.share("site", "content/x")).rejects.toBeInstanceOf(ApiError);
    expect(store.error).toMatch(/push access/i);
    expect(store.needsSignIn).toBe(false);
  });

  it("share 401 sets needsSignIn without error text", async () => {
    const store = setup({
      shareChange: vi.fn(async () => {
        throw new ApiError("UNAUTH", "your GitHub session expired — sign in again", 401);
      }),
    });
    store.active = { branch: "content/x", title: "X" };
    await expect(store.share("site", "content/x")).rejects.toBeInstanceOf(ApiError);
    expect(store.needsSignIn).toBe(true);
    expect(store.error).toBeNull();
  });

  it("share without an app sign-in (gh only) sets needsSignIn without error text", async () => {
    const store = setup({
      shareChange: vi.fn(async () => {
        throw new ApiError("GITHUB_ERR", "sign in with GitHub first", 400, { reason: "github_sign_in" });
      }),
    });
    store.active = { branch: "content/x", title: "X" };
    await expect(store.share("site", "content/x")).rejects.toBeInstanceOf(ApiError);
    expect(store.needsSignIn).toBe(true);
    expect(store.error).toBeNull();
  });

  describe("PR status", () => {
    const draft = {
      number: 1,
      url: "https://github.com/acme/site/pull/1",
      state: "draft" as const,
      checks: "pending" as const,
      previewUrl: null,
    };

    async function withActive(changeStatus: ReturnType<typeof vi.fn>) {
      const store = setup({
        activeChange: vi.fn(async () => ({ branch: "content/lw", title: "LW" })),
        changeStatus,
      });
      await store.load("site");
      return store;
    }

    afterEach(() => {
      vi.useRealTimers();
    });

    it("load fetches the active change's PR status and its link", async () => {
      const changeStatus = vi.fn(async () => draft);
      const store = await withActive(changeStatus);
      expect(changeStatus).toHaveBeenCalledWith("site", "content/lw");
      expect(store.status).toEqual(draft);
      expect(store.prUrl).toBe(draft.url);
      store.stopStatusPolling();
    });

    it("polls while a PR exists", async () => {
      vi.useFakeTimers();
      const changeStatus = vi
        .fn()
        .mockResolvedValueOnce(draft)
        .mockResolvedValueOnce({ ...draft, state: "open", checks: "passing" });
      const store = await withActive(changeStatus);
      expect(changeStatus).toHaveBeenCalledTimes(1);
      await vi.advanceTimersByTimeAsync(STATUS_POLL_MS);
      expect(changeStatus).toHaveBeenCalledTimes(2);
      expect(store.status?.state).toBe("open");
      store.stopStatusPolling();
    });

    it("does not poll without a PR", async () => {
      vi.useFakeTimers();
      const changeStatus = vi.fn(async () => null);
      const store = await withActive(changeStatus);
      expect(store.status).toBeNull();
      await vi.advanceTimersByTimeAsync(STATUS_POLL_MS * 3);
      expect(changeStatus).toHaveBeenCalledTimes(1);
    });

    it("stops polling when the PR goes away or the change is left", async () => {
      vi.useFakeTimers();
      const changeStatus = vi.fn().mockResolvedValueOnce(draft).mockResolvedValue(null);
      const store = await withActive(changeStatus);
      await vi.advanceTimersByTimeAsync(STATUS_POLL_MS * 3);
      expect(changeStatus).toHaveBeenCalledTimes(2);
      expect(store.status).toBeNull();
    });

    it("share starts polling the new PR", async () => {
      vi.useFakeTimers();
      const changeStatus = vi.fn().mockResolvedValueOnce(null).mockResolvedValue(draft);
      const store = setup({
        activeChange: vi.fn(async () => ({ branch: "content/lw", title: "LW" })),
        shareChange: vi.fn(async () => ({
          branch: "content/lw",
          title: "LW",
          prUrl: draft.url,
        })),
        changeStatus,
      });
      await store.load("site");
      expect(store.status).toBeNull();
      await store.share("site", "content/lw");
      expect(store.status).toEqual(draft);
      await vi.advanceTimersByTimeAsync(STATUS_POLL_MS);
      expect(changeStatus).toHaveBeenCalledTimes(3);
      store.stopStatusPolling();
    });

    it("overlapping refreshes keep a single poll timer", async () => {
      vi.useFakeTimers();
      const changeStatus = vi.fn(async () => draft);
      const store = await withActive(changeStatus);
      await Promise.all([store.refreshStatus(), store.refreshStatus()]);
      const before = changeStatus.mock.calls.length;
      // Stopping must cancel every scheduled poll: no orphaned timer keeps polling.
      store.stopStatusPolling();
      await vi.advanceTimersByTimeAsync(STATUS_POLL_MS * 3);
      expect(changeStatus.mock.calls.length).toBe(before);
    });

    it("switchTo stops the old change's polling before switching", async () => {
      vi.useFakeTimers();
      const changeStatus = vi.fn(async () => draft);
      let finishSwitch!: (c: { branch: string; title: string }) => void;
      const store = setup({
        activeChange: vi.fn(async () => ({ branch: "content/lw", title: "LW" })),
        changeStatus,
        switchChange: vi.fn(
          () => new Promise((resolve) => (finishSwitch = resolve)),
        ),
        tree: vi.fn(async () => ({ entries: [] })),
      });
      await store.load("site");
      vi.spyOn(useFilesStore(), "refresh").mockResolvedValue();
      const switching = store.switchTo("site", "content/other");
      await vi.advanceTimersByTimeAsync(STATUS_POLL_MS * 2);
      expect(changeStatus).toHaveBeenCalledTimes(1);
      finishSwitch({ branch: "content/other", title: "Other" });
      await switching;
      expect(changeStatus).toHaveBeenLastCalledWith("site", "content/other");
      store.stopStatusPolling();
    });

    it("loading another project stops the previous project's polling", async () => {
      vi.useFakeTimers();
      const changeStatus = vi.fn(async () => draft);
      const activeChange = vi
        .fn()
        .mockResolvedValueOnce({ branch: "content/lw", title: "LW" })
        .mockReturnValueOnce(new Promise(() => {}));
      const store = setup({ activeChange, changeStatus });
      await store.load("site");
      void store.load("other");
      await vi.advanceTimersByTimeAsync(STATUS_POLL_MS * 2);
      expect(changeStatus).toHaveBeenCalledTimes(1);
      expect(store.status).toBeNull();
    });
  });

  describe("sync state", () => {
    afterEach(() => {
      vi.useRealTimers();
    });

    it("load reads whether syncing would change anything", async () => {
      const changesSyncNeeded = vi.fn(async () => false);
      const store = setup({
        activeChange: vi.fn(async () => ({ branch: "content/lw", title: "LW" })),
        changeStatus: vi.fn(async () => null),
        changesSyncNeeded,
      });
      await store.load("site");
      expect(changesSyncNeeded).toHaveBeenCalledWith("site");
      expect(store.syncNeeded).toBe(false);
    });

    it("re-reads sync state with the PR status poll", async () => {
      vi.useFakeTimers();
      const changesSyncNeeded = vi.fn(async () => true);
      const pr = {
        number: 1,
        url: "https://github.com/acme/site/pull/1",
        state: "open" as const,
        checks: "none" as const,
        previewUrl: null,
        mergeable: true,
        mergeableState: "clean",
        upToDate: false,
      };
      const store = setup({
        activeChange: vi.fn(async () => ({ branch: "content/lw", title: "LW" })),
        changeStatus: vi.fn(async () => pr),
        changesSyncNeeded,
      });
      await store.load("site");
      expect(changesSyncNeeded).toHaveBeenCalledTimes(1);
      await vi.advanceTimersByTimeAsync(STATUS_POLL_MS);
      expect(changesSyncNeeded).toHaveBeenCalledTimes(2);
      store.stopStatusPolling();
    });

    it("keeps sync enabled when the check fails", async () => {
      const store = setup({
        activeChange: vi.fn(async () => ({ branch: "content/lw", title: "LW" })),
        changeStatus: vi.fn(async () => null),
        changesSyncNeeded: vi.fn(async () => {
          throw new Error("GitHub is unreachable");
        }),
      });
      await store.load("site");
      expect(store.syncNeeded).toBeNull();
    });
  });

  it("share exposes the protection hint for an unprotected main", async () => {
    const store = setup({
      shareChange: vi.fn(async () => ({
        branch: "content/x",
        title: "X",
        prUrl: "https://github.com/acme/site/pull/1",
        protectionHint: {
          settingsUrl: "https://github.com/acme/site/settings/branches",
          docsUrl: "/api/docs/branch-protection",
        },
      })),
    });
    store.active = { branch: "content/x", title: "X" };
    await store.share("site", "content/x");
    expect(store.protectionHint).toEqual({
      settingsUrl: "https://github.com/acme/site/settings/branches",
      docsUrl: "/api/docs/branch-protection",
    });
  });

  it("share without a hint (protected / unknown) leaves it hidden", async () => {
    const store = setup({
      shareChange: vi.fn(async () => ({
        branch: "content/x",
        title: "X",
        prUrl: "https://github.com/acme/site/pull/1",
        protectionHint: null,
      })),
    });
    store.active = { branch: "content/x", title: "X" };
    await store.share("site", "content/x");
    expect(store.protectionHint).toBeNull();
  });

  it("dismissing the protection hint persists it for that project", async () => {
    const dismissProtectionHint = vi.fn(async () => ({ dismissed: true }));
    const store = setup({ dismissProtectionHint });
    store.protectionHint = HINT;
    await store.dismissProtectionHint("site");
    expect(dismissProtectionHint).toHaveBeenCalledWith("site");
    expect(store.protectionHint).toBeNull();
  });

  it("switching project clears a shown protection hint", async () => {
    const store = setup({
      activeChange: vi.fn(async () => ({ branch: "content/y", title: "Y" })),
    });
    store.projectId = "site";
    store.protectionHint = HINT;
    await store.load("other");
    expect(store.protectionHint).toBeNull();
  });

  it("a failed dismissal keeps the protection hint", async () => {
    const store = setup({
      dismissProtectionHint: vi.fn(async () => {
        throw new ApiError("IO", "disk full", 500);
      }),
    });
    store.protectionHint = HINT;
    await expect(store.dismissProtectionHint("site")).rejects.toBeInstanceOf(ApiError);
    expect(store.protectionHint).toEqual(HINT);
  });

  it("create and switch clear a shown protection hint", async () => {
    const store = setup({
      createChange: vi.fn(async () => ({ branch: "content/x", title: "X" })),
      switchChange: vi.fn(async () => ({ branch: "content/y", title: "Y" })),
      tree: vi.fn(async () => ({ entries: [] })),
    });
    store.protectionHint = HINT;
    await store.create("site", "X");
    expect(store.protectionHint).toBeNull();
    store.protectionHint = HINT;
    await store.switchTo("site", "content/y");
    expect(store.protectionHint).toBeNull();
  });

  it("a new share hides the previous hint, and a failed share leaves it hidden", async () => {
    let fail!: (e: unknown) => void;
    const store = setup({
      shareChange: vi.fn(
        () =>
          new Promise((_, reject) => {
            fail = reject;
          }),
      ),
    });
    store.active = { branch: "content/x", title: "X" };
    store.protectionHint = HINT;
    const sharing = store.share("site", "content/x");
    expect(store.protectionHint).toBeNull();
    fail(new ApiError("SANDBOX", "You don't have push access", 403));
    await expect(sharing).rejects.toBeInstanceOf(ApiError);
    expect(store.protectionHint).toBeNull();
  });

  it("getLatest updates changes, refreshes files, preview, list and active", async () => {
    const result = {
      mainUpdated: true,
      mainDiverged: false,
      updated: [
        { branch: "content/a", title: "A" },
        { branch: "content/b", title: "B" },
      ],
      conflicts: [],
    };
    const updateChanges = vi.fn(async () => result);
    const listChanges = vi.fn(async () => ({ changes: [{ branch: "content/a", title: "A", lastEdited: 300 }], defaultBranch: "main" }));
    const activeChange = vi.fn(async () => ({ branch: "content/a", title: "A" }));
    const store = setup({
      updateChanges,
      listChanges,
      activeChange,
      tree: vi.fn(async () => ({ entries: [] })),
    });
    const files = useFilesStore();
    files.projectId = "site";
    const refresh = vi.spyOn(files, "refresh").mockResolvedValue();
    const reload = vi.spyOn(usePreviewStore(), "reload");

    await expect(store.getLatest("site")).resolves.toEqual(result);
    expect(updateChanges).toHaveBeenCalledWith("site");
    expect(refresh).toHaveBeenCalled();
    expect(reload).toHaveBeenCalled();
    expect(listChanges).toHaveBeenCalledWith("site");
    expect(activeChange).toHaveBeenCalledWith("site");
    expect(store.items).toEqual([{ branch: "content/a", title: "A", lastEdited: 300 }]);
    expect(store.active).toEqual({ branch: "content/a", title: "A" });
    expect(store.updating).toBe(false);
  });

  it("getLatest surfaces errors (e.g. uncommitted changes)", async () => {
    const store = setup({
      updateChanges: vi.fn(async () => {
        throw new ApiError("CONFLICT", "Uncommitted changes — checkpoint first", 409);
      }),
    });
    await expect(store.getLatest("site")).rejects.toBeInstanceOf(ApiError);
    expect(store.error).toMatch(/checkpoint/i);
    expect(store.updating).toBe(false);
  });
});

describe("changes store deleteChange", () => {
  it("deleting the active change returns to main and drops it from the list", async () => {
    const deleteChange = vi.fn(async () => ({ branch: "main", closedPr: 4 }));
    const store = setup({
      activeChange: vi.fn(async () => ({ branch: "content/lw", title: "LW" })),
      changeStatus: vi.fn(async () => null),
      deleteChange,
      tree: vi.fn(async () => ({ entries: [] })),
    });
    await store.load("site");
    store.items = [
      { branch: "content/lw", title: "LW" },
      { branch: "content/other", title: "Other" },
    ];
    const files = useFilesStore();
    files.projectId = "site";
    const refresh = vi.spyOn(files, "refresh").mockResolvedValue();

    await expect(store.deleteChange("site", "content/lw")).resolves.toEqual({ closedPr: 4 });

    expect(deleteChange).toHaveBeenCalledWith("site", "content/lw");
    expect(store.active).toBeNull();
    expect(store.status).toBeNull();
    expect(store.items.map((c) => c.branch)).toEqual(["content/other"]);
    expect(store.deleting).toBeNull();
    expect(refresh).toHaveBeenCalled();
  });

  it("keeps the change and surfaces the error when GitHub refuses", async () => {
    const store = setup({
      activeChange: vi.fn(async () => ({ branch: "content/lw", title: "LW" })),
      changeStatus: vi.fn(async () => null),
      deleteChange: vi.fn(async () => {
        throw new ApiError("SANDBOX", "You don't have permission to close this task's pull request", 403);
      }),
    });
    await store.load("site");
    store.items = [{ branch: "content/lw", title: "LW" }];
    await expect(store.deleteChange("site", "content/lw")).rejects.toThrow();
    expect(store.active?.branch).toBe("content/lw");
    expect(store.items).toHaveLength(1);
    expect(store.error).toContain("permission");
    expect(store.deleting).toBeNull();
    store.stopStatusPolling();
  });
});

describe("changes store cleanup", () => {
  const merged = {
    number: 1,
    url: "https://github.com/acme/site/pull/1",
    state: "merged" as const,
    checks: "none" as const,
    previewUrl: null,
    mergeable: true,
    mergeableState: "clean",
    upToDate: true,
  };

  it("deletes the merged change, returns to main and drops it from the list", async () => {
    const cleanupChange = vi.fn(async () => ({ branch: "main" }));
    const store = setup({
      activeChange: vi.fn(async () => ({ branch: "content/lw", title: "LW" })),
      changeStatus: vi.fn(async () => merged),
      cleanupChange,
      tree: vi.fn(async () => ({ entries: [] })),
    });
    await store.load("site");
    store.items = [
      { branch: "content/lw", title: "LW" },
      { branch: "content/other", title: "Other" },
    ];
    const files = useFilesStore();
    files.projectId = "site";
    const refresh = vi.spyOn(files, "refresh").mockResolvedValue();
    const reload = vi.spyOn(usePreviewStore(), "reload");

    await store.cleanup("site", "content/lw");

    expect(cleanupChange).toHaveBeenCalledWith("site", "content/lw");
    expect(store.active).toBeNull();
    expect(store.status).toBeNull();
    expect(store.prUrl).toBeNull();
    expect(store.items.map((c) => c.branch)).toEqual(["content/other"]);
    expect(store.cleaningUp).toBe(false);
    expect(refresh).toHaveBeenCalled();
    expect(reload).toHaveBeenCalled();
  });

  it("keeps the change and surfaces the error when cleanup is refused", async () => {
    const store = setup({
      activeChange: vi.fn(async () => ({ branch: "content/lw", title: "LW" })),
      changeStatus: vi.fn(async () => merged),
      cleanupChange: vi.fn(async () => {
        throw new ApiError("CONFLICT", "This task has not been merged yet", 409);
      }),
    });
    await store.load("site");
    await expect(store.cleanup("site", "content/lw")).rejects.toThrow();
    expect(store.active?.branch).toBe("content/lw");
    expect(store.error).toContain("not been merged");
    expect(store.cleaningUp).toBe(false);
    store.stopStatusPolling();
  });
  it("stops status polling before the request and resumes it if cleanup fails", async () => {
    vi.useFakeTimers();
    try {
      const changeStatus = vi.fn(async () => merged);
      let refuse!: (e: unknown) => void;
      const store = setup({
        activeChange: vi.fn(async () => ({ branch: "content/lw", title: "LW" })),
        changeStatus,
        cleanupChange: vi.fn(
          () =>
            new Promise((_, reject) => {
              refuse = reject;
            }),
        ),
      });
      await store.load("site");
      expect(changeStatus).toHaveBeenCalledTimes(1);
      const cleaning = store.cleanup("site", "content/lw");
      await vi.advanceTimersByTimeAsync(STATUS_POLL_MS * 2);
      expect(changeStatus).toHaveBeenCalledTimes(1);
      refuse(new ApiError("CONFLICT", "not merged", 409));
      await expect(cleaning).rejects.toThrow();
      expect(changeStatus).toHaveBeenCalledTimes(2);
      store.stopStatusPolling();
    } finally {
      vi.useRealTimers();
    }
  });

  it("returns whether main was updated", async () => {
    const store = setup({
      cleanupChange: vi.fn(async () => ({ branch: "main", mainUpdated: false })),
      tree: vi.fn(async () => ({ entries: [] })),
    });
    vi.spyOn(useFilesStore(), "refresh").mockResolvedValue();
    await expect(store.cleanup("site", "content/lw")).resolves.toEqual({ mainUpdated: false });
  });
});

describe("changes store goLive", () => {
  it("leaves an open change on main without deleting it", async () => {
    const open = [{ branch: "content/lw", title: "LW" }];
    const leaveChange = vi.fn(async () => ({ branch: "main" }));
    const cleanupChange = vi.fn(async () => ({ branch: "main", mainUpdated: true }));
    const liveSiteUrl = vi.fn(async () => "https://acme.pages.dev");
    const store = setup({
      leaveChange,
      cleanupChange,
      liveSiteUrl,
      listChanges: vi.fn(async () => ({ changes: open, defaultBranch: "main" })),
      tree: vi.fn(async () => ({ entries: [] })),
    });
    vi.spyOn(useFilesStore(), "refresh").mockResolvedValue();
    store.active = { branch: "content/lw", title: "LW" };
    store.items = open;
    const reload = vi.spyOn(usePreviewStore(), "reload");

    await store.goLive("site");

    expect(leaveChange).toHaveBeenCalledWith("site");
    expect(cleanupChange).not.toHaveBeenCalled();
    expect(store.active).toBeNull();
    expect(store.status).toBeNull();
    expect(store.items).toEqual(open);
    expect(reload).toHaveBeenCalled();
    expect(liveSiteUrl).toHaveBeenCalledWith("site");
    expect(store.liveUrl).toBe("https://acme.pages.dev");
  });

  it("cleans up when the active change is no longer open", async () => {
    const leaveChange = vi.fn(async () => ({ branch: "main" }));
    const cleanupChange = vi.fn(async () => ({ branch: "main", mainUpdated: true }));
    const store = setup({
      leaveChange,
      cleanupChange,
      listChanges: vi.fn(async () => ({ changes: [], defaultBranch: "main" })),
      tree: vi.fn(async () => ({ entries: [] })),
    });
    vi.spyOn(useFilesStore(), "refresh").mockResolvedValue();
    store.active = { branch: "content/lw", title: "LW" };
    store.items = [];

    await store.goLive("site");

    expect(cleanupChange).toHaveBeenCalledWith("site", "content/lw");
    expect(leaveChange).not.toHaveBeenCalled();
    expect(store.active).toBeNull();
  });

  it("is a no-op when already on the live site", async () => {
    const leaveChange = vi.fn(async () => ({ branch: "main" }));
    const cleanupChange = vi.fn(async () => ({ branch: "main", mainUpdated: true }));
    const store = setup({ leaveChange, cleanupChange });
    store.active = null;

    await store.goLive("site");

    expect(leaveChange).not.toHaveBeenCalled();
    expect(cleanupChange).not.toHaveBeenCalled();
  });

  it("warns when cleanup could not update main", async () => {
    const store = setup({
      cleanupChange: vi.fn(async () => ({ branch: "main", mainUpdated: false })),
      listChanges: vi.fn(async () => ({ changes: [], defaultBranch: "main" })),
      tree: vi.fn(async () => ({ entries: [] })),
    });
    vi.spyOn(useFilesStore(), "refresh").mockResolvedValue();
    store.active = { branch: "content/lw", title: "LW" };
    store.items = [];

    await store.goLive("site");

    expect(h.toastWarning).toHaveBeenCalledWith(
      "Cleaned up, but main couldn't be updated from GitHub — it may be out of date",
    );
  });
});

describe("changes store publish", () => {
  const pr: PrStatus = {
    number: 1,
    url: "https://github.com/acme/site/pull/1",
    state: "merged",
    checks: "none",
    previewUrl: null,
    mergeable: true,
    mergeableState: "clean",
    upToDate: true,
  };

  function publishStore(api: Record<string, unknown> = {}) {
    const store = setup({
      publishChange: vi.fn(async () => pr),
      cleanupChange: vi.fn(async () => ({ branch: "main", mainUpdated: true })),
      listChanges: vi.fn(async () => ({ changes: [], defaultBranch: "main" })),
      tree: vi.fn(async () => ({ entries: [] })),
      ...api,
    });
    vi.spyOn(useFilesStore(), "refresh").mockResolvedValue();
    return store;
  }

  // Drafts instead of tasks, F6.1 (#572).
  it("sends the pull request title the writer confirmed with publish and share", async () => {
    const publishChange = vi.fn(async () => pr);
    const shareChange = vi.fn(async () => ({ branch: "content/lw", title: "Spring", prUrl: pr.url }));
    const store = publishStore({ publishChange, shareChange, changeStatus: vi.fn(async () => null), changeHasEdits: vi.fn(async () => true) });
    await store.share("site", "content/lw", "Spring");
    expect(shareChange).toHaveBeenCalledWith("site", "content/lw", "Spring");
    await store.publish("site", "content/lw", "Spring");
    expect(publishChange).toHaveBeenCalledWith("site", "content/lw", "Spring");
  });

  it("publishes then cleans up onto main", async () => {
    const publishChange = vi.fn(async () => pr);
    const cleanupChange = vi.fn(async () => ({ branch: "main", mainUpdated: true }));
    const store = publishStore({ publishChange, cleanupChange });
    store.active = { branch: "content/lw", title: "LW" };
    store.items = [
      { branch: "content/lw", title: "LW" },
      { branch: "content/other", title: "Other" },
    ];
    const reload = vi.spyOn(usePreviewStore(), "reload");
    try {
      await expect(store.publish("site", "content/lw")).resolves.toBe("published");
      expect(publishChange).toHaveBeenCalledWith("site", "content/lw", undefined);
      expect(cleanupChange).toHaveBeenCalledWith("site", "content/lw");
      expect(store.active).toBeNull();
      expect(store.status).toBeNull();
      expect(store.prUrl).toBeNull();
      expect(store.items.map((c) => c.branch)).toEqual(["content/other"]);
      expect(store.publishing).toBe(false);
      expect(reload).toHaveBeenCalled();
    } finally {
      store.stopStatusPolling();
    }
  });

  it("warns when main couldn't be updated during the post-publish cleanup", async () => {
    const store = publishStore({
      cleanupChange: vi.fn(async () => ({ branch: "main", mainUpdated: false })),
    });
    store.active = { branch: "content/lw", title: "LW" };
    try {
      await expect(store.publish("site", "content/lw")).resolves.toBe("published");
      expect(h.toastWarning).toHaveBeenCalledWith(
        "Cleaned up, but main couldn't be updated from GitHub — it may be out of date",
      );
    } finally {
      store.stopStatusPolling();
    }
  });

  it("notes once per project when the repository refused the squash", async () => {
    localStorage.removeItem(SQUASH_NOTE_KEY);
    const store = publishStore({ publishChange: vi.fn(async () => ({ ...pr, squashUnavailable: true })) });
    try {
      await expect(store.publish("site", "content/lw")).resolves.toBe("published");
      expect(h.toastInfo).toHaveBeenCalledWith(SQUASH_UNAVAILABLE);
      h.toastInfo.mockClear();
      await store.publish("site", "content/next");
      expect(h.toastInfo).not.toHaveBeenCalledWith(SQUASH_UNAVAILABLE);
      await store.publish("other", "content/lw");
      expect(h.toastInfo).toHaveBeenCalledWith(SQUASH_UNAVAILABLE);
    } finally {
      store.stopStatusPolling();
      localStorage.removeItem(SQUASH_NOTE_KEY);
    }
  });

  it("has no squash note for an ordinary publish", async () => {
    localStorage.removeItem(SQUASH_NOTE_KEY);
    const store = publishStore();
    try {
      await store.publish("site", "content/lw");
      expect(h.toastInfo).not.toHaveBeenCalledWith(SQUASH_UNAVAILABLE);
    } finally {
      store.stopStatusPolling();
    }
  });

  it("keeps the merged change when cleanup fails after publish", async () => {
    const store = publishStore({
      cleanupChange: vi.fn(async () => {
        throw new ApiError("CONFLICT", "This task has not been merged yet", 409);
      }),
    });
    store.active = { branch: "content/lw", title: "LW" };
    try {
      await expect(store.publish("site", "content/lw")).rejects.toThrow(/not been merged/);
      expect(store.active).toEqual({ branch: "content/lw", title: "LW" });
      expect(store.publishing).toBe(false);
    } finally {
      store.stopStatusPolling();
    }
  });

  it("is in flight while the publish request is pending", async () => {
    let release!: (pr: PrStatus) => void;
    const publishChange = vi.fn(
      () => new Promise<PrStatus>((resolve) => (release = resolve)),
    );
    const store = publishStore({ publishChange });
    store.active = { branch: "content/lw", title: "LW" };
    try {
      const pending = store.publish("site", "content/lw");
      expect(store.publishing).toBe(true);
      release(pr);
      await expect(pending).resolves.toBe("published");
      expect(store.publishing).toBe(false);
    } finally {
      store.stopStatusPolling();
    }
  });

  it("surfaces publish failures and keeps the change", async () => {
    const cleanupChange = vi.fn(async () => ({ branch: "main", mainUpdated: true }));
    const store = publishStore({
      publishChange: vi.fn(async () => {
        throw new ApiError("SANDBOX", "Ask an owner to add you to this site.", 403);
      }),
      cleanupChange,
    });
    store.active = { branch: "content/lw", title: "LW" };
    await expect(store.publish("site", "content/lw")).rejects.toBeInstanceOf(ApiError);
    expect(store.active).toEqual({ branch: "content/lw", title: "LW" });
    expect(cleanupChange).not.toHaveBeenCalled();
    expect(store.publishing).toBe(false);
  });

  it("a publish blocked by a stale session asks for sign-in", async () => {
    const store = publishStore({
      publishChange: vi.fn(async () => {
        throw new ApiError("UNAUTH", "your GitHub session expired — sign in again", 401);
      }),
    });
    store.active = { branch: "content/lw", title: "LW" };
    await expect(store.publish("site", "content/lw")).rejects.toBeInstanceOf(ApiError);
    expect(store.needsSignIn).toBe(true);
  });
});

describe("changes store deploy tracking", () => {
  const SHA = "a".repeat(40);
  const pr: PrStatus = {
    number: 1,
    url: "https://github.com/acme/site/pull/1",
    state: "merged",
    checks: "none",
    previewUrl: null,
    mergeable: true,
    mergeableState: "clean",
    upToDate: true,
  };

  function deployStore(api: Record<string, unknown> = {}) {
    return setup({
      publishChange: vi.fn(async () => ({ ...pr, mergeSha: SHA })),
      deployStatus: vi.fn(async () => ({ state: "building" })),
      cleanupChange: vi.fn(async () => ({ branch: "main", mainUpdated: true })),
      listChanges: vi.fn(async () => ({ changes: [], defaultBranch: "main" })),
      tree: vi.fn(async () => ({ entries: [] })),
      ...api,
    });
  }

  afterEach(() => {
    vi.useRealTimers();
  });

  it("waits for the deploy before saying it's live", async () => {
    vi.useFakeTimers();
    const deployStatus = vi
      .fn()
      .mockResolvedValueOnce({ state: "building" })
      .mockResolvedValueOnce({ state: "live" });
    const store = deployStore({ deployStatus });
    store.active = { branch: "content/lw", title: "LW" };
    try {
      await store.publish("site", "content/lw");
      store.stopStatusPolling();
      expect(h.toastLoading).toHaveBeenCalledWith(
        "Published. Waiting for the site to update…",
        { id: expect.any(String) },
      );
      expect(h.toastSuccess).not.toHaveBeenCalled();

      await vi.advanceTimersByTimeAsync(DEPLOY_POLL_MS);
      expect(deployStatus).toHaveBeenCalledWith("site", SHA);
      expect(h.toastSuccess).not.toHaveBeenCalled();
      expect(store.deploy).toBe("building");

      await vi.advanceTimersByTimeAsync(DEPLOY_POLL_MS);
      expect(h.toastSuccess).toHaveBeenCalledWith("It's live.", { id: expect.any(String) });
      expect(store.deploy).toBe("live");
    } finally {
      store.stopDeployTracking();
    }
  });

  it("says the site didn't update when the deploy fails", async () => {
    vi.useFakeTimers();
    const store = deployStore({ deployStatus: vi.fn(async () => ({ state: "failed" })) });
    store.active = { branch: "content/lw", title: "LW" };
    try {
      await store.publish("site", "content/lw");
      store.stopStatusPolling();
      await vi.advanceTimersByTimeAsync(DEPLOY_POLL_MS);
      expect(h.toastError).toHaveBeenCalledWith(
        "Published, but the site didn't update. Ask an owner to check it.",
        { id: expect.any(String) },
      );
      expect(h.toastSuccess).not.toHaveBeenCalled();
      expect(store.deploy).toBe("failed");
    } finally {
      store.stopDeployTracking();
    }
  });

  // F3.3: the deploy was skipped because no host is connected, so nothing went live.
  it("says the site isn't connected to a host when its deploy was skipped, with the help article", async () => {
    vi.useFakeTimers();
    const open = vi.spyOn(window, "open").mockReturnValue(null);
    const deployStatus = vi.fn(async () => ({ state: "not_set_up" }));
    const store = deployStore({ deployStatus });
    store.active = { branch: "content/lw", title: "LW" };
    try {
      await store.publish("site", "content/lw");
      store.stopStatusPolling();
      await vi.advanceTimersByTimeAsync(DEPLOY_POLL_MS);
      expect(h.toastInfo).toHaveBeenCalledWith(
        "Published, but this site isn't connected to a host yet.",
        expect.objectContaining({ id: "orso-deploy", actions: [expect.objectContaining({ label: "How to connect it" })] }),
      );
      expect(h.toastSuccess).not.toHaveBeenCalled();
      expect(h.toastError).not.toHaveBeenCalled();
      expect(store.deploy).toBe("not_set_up");

      h.toastInfo.mock.calls[0]![1].actions[0].onClick();
      expect(open).toHaveBeenCalledWith(
        "https://projectorso.cc/help/publish-to-cloudflare/",
        "_blank",
        "noopener,noreferrer",
      );

      // Settled: no timer keeps asking GitHub.
      await vi.advanceTimersByTimeAsync(DEPLOY_POLL_MS * 3);
      expect(deployStatus).toHaveBeenCalledTimes(1);
    } finally {
      store.stopDeployTracking();
    }
  });

  it("closes the not-connected message when another project opens", async () => {
    vi.useFakeTimers();
    const store = deployStore({ deployStatus: vi.fn(async () => ({ state: "not_set_up" })) });
    store.active = { branch: "content/lw", title: "LW" };
    try {
      await store.publish("site", "content/lw");
      await vi.advanceTimersByTimeAsync(DEPLOY_POLL_MS);
      await store.load("site");
      expect(h.toastDismiss).not.toHaveBeenCalledWith("orso-deploy");
      await store.load("other");
      expect(h.toastDismiss).toHaveBeenCalledWith("orso-deploy");
    } finally {
      store.stopStatusPolling();
      store.stopDeployTracking();
    }
  });

  it("gives up on a deploy that never reports, without claiming it shipped", async () => {
    vi.useFakeTimers();
    const deployStatus = vi.fn(async () => ({ state: "unknown" }));
    const store = deployStore({ deployStatus });
    store.active = { branch: "content/lw", title: "LW" };
    try {
      await store.publish("site", "content/lw");
      store.stopStatusPolling();
      await vi.advanceTimersByTimeAsync(DEPLOY_TIMEOUT_MS);
      expect(h.toastInfo).toHaveBeenCalledWith(
        "Published. The site is taking longer than usual to update.",
        { id: expect.any(String) },
      );
      expect(h.toastSuccess).not.toHaveBeenCalled();
      expect(h.toastError).not.toHaveBeenCalled();

      // Settled: no timer keeps asking GitHub.
      const asked = deployStatus.mock.calls.length;
      await vi.advanceTimersByTimeAsync(DEPLOY_POLL_MS * 3);
      expect(deployStatus.mock.calls.length).toBe(asked);
    } finally {
      store.stopDeployTracking();
    }
  });

  it("replaces the deploy it is watching when another publish starts", async () => {
    vi.useFakeTimers();
    const after = "b".repeat(40);
    const deployStatus = vi.fn(async (_id: string, sha: string) => ({
      state: sha === after ? "live" : "building",
    }));
    const publishChange = vi
      .fn()
      .mockResolvedValueOnce({ ...pr, mergeSha: SHA })
      .mockResolvedValueOnce({ ...pr, mergeSha: after });
    const store = deployStore({ publishChange, deployStatus });
    store.active = { branch: "content/lw", title: "LW" };
    try {
      await store.publish("site", "content/lw");
      store.stopStatusPolling();
      await vi.advanceTimersByTimeAsync(DEPLOY_POLL_MS);

      await store.publish("site", "content/lw");
      store.stopStatusPolling();
      await vi.advanceTimersByTimeAsync(DEPLOY_POLL_MS);

      expect(deployStatus).toHaveBeenLastCalledWith("site", after);
      // One toast, updated in place, and only the new deploy gets to finish it.
      expect(h.toastSuccess).toHaveBeenCalledTimes(1);
      expect(h.toastSuccess).toHaveBeenCalledWith("It's live.", { id: "orso-deploy" });
      const asked = deployStatus.mock.calls.map((call) => call[1]);
      expect(asked.filter((sha) => sha === SHA)).toHaveLength(1);
    } finally {
      store.stopDeployTracking();
    }
  });

  it("says only that it published when GitHub reports no merge commit", async () => {
    vi.useFakeTimers();
    const deployStatus = vi.fn();
    const store = deployStore({ publishChange: vi.fn(async () => pr), deployStatus });
    store.active = { branch: "content/lw", title: "LW" };
    try {
      await store.publish("site", "content/lw");
      store.stopStatusPolling();
      expect(h.toastInfo).toHaveBeenCalledWith("Published. The site should update shortly.");
      expect(h.toastSuccess).not.toHaveBeenCalled();
      await vi.advanceTimersByTimeAsync(DEPLOY_POLL_MS * 2);
      expect(deployStatus).not.toHaveBeenCalled();
      expect(store.deploy).toBeNull();
    } finally {
      store.stopDeployTracking();
    }
  });
});

describe("changes store sync chats", () => {
  const conflictResult = {
    mainUpdated: true,
    mainDiverged: false,
    updated: [],
    conflicts: [{ branch: "content/a", title: "A" }],
    conflictSessions: { "content/a": "s1" },
  };


  function setupSync(api: Record<string, unknown> = {}) {
    const store = setup({
      activeChange: vi.fn(async () => ({ branch: "content/a", title: "A" })),
      listChanges: vi.fn(async () => ({ changes: [], defaultBranch: "main" })),
      listConflicts: vi.fn(async () => []),
      listChats: vi.fn(async () => ({ chats: [], running: null })),
      tree: vi.fn(async () => ({ entries: [] })),
      ...api,
    });
    vi.spyOn(useFilesStore(), "refresh").mockResolvedValue();
    return store;
  }

  it("applyUpdate_with_conflict_starts_a_sync_chat", async () => {
    const startSyncChat = vi.fn(async () => ({ chatId: "c1" }));
    const getConflict = vi.fn();
    const store = setupSync({ startSyncChat, getConflict });
    useAgentProvidersStore().provider = "fake";
    const setActive = vi.spyOn(useChatStore(), "setActive").mockImplementation(() => {});

    await store.applyUpdate("site", conflictResult);

    expect(startSyncChat).toHaveBeenCalledWith("site", "s1", "fake");
    expect(setActive).toHaveBeenCalledWith("site", "c1");
    expect(getConflict).not.toHaveBeenCalled();
    expect(store.selectedConflictId).toBeNull();
    expect(store.syncSessionId).toBe("s1");
    expect(store.syncError).toBeNull();
  });

  it("start_sync_without_provider_fails_plainly", async () => {
    const startSyncChat = vi.fn(async () => ({ chatId: "c1" }));
    const store = setupSync({ startSyncChat });
    useAgentProvidersStore().provider = null;

    await store.startSyncChat("site", "s1");

    expect(startSyncChat).not.toHaveBeenCalled();
    expect(store.syncSessionId).toBeNull();
    expect(store.syncError).toBe("Your assistant isn't available.");
    expect(h.toastError).toHaveBeenCalledWith("Your assistant isn't available.", { id: "changes-conflict" });
  });

  it("sync_start_error_is_plain", async () => {
    const store = setupSync({
      startSyncChat: vi.fn(async () => {
        throw new ApiError("CONFLICT", "Combining is in progress.", 409);
      }),
    });
    useAgentProvidersStore().provider = "fake";

    await store.startSyncChat("site", "s1");

    expect(store.syncSessionId).toBeNull();
    expect(store.syncError).toBe("Couldn't start combining. Please try again.");
    expect(h.toastError).toHaveBeenCalledWith("Couldn't start combining. Please try again.", { id: "changes-conflict" });
  });

  it("onSyncChanged_combined_refreshes_and_never_publishes", async () => {
    const startSyncChat = vi.fn(async () => ({ chatId: "c1" }));
    const publishChange = vi
      .fn()
      .mockResolvedValueOnce({ conflict: { branch: "content/a", sessionId: "s1" } });
    const cleanupChange = vi.fn(async () => ({ branch: "main", mainUpdated: true }));
    const activeChange = vi.fn(async () => ({ branch: "content/a", title: "A" }));
    const listChanges = vi.fn(async () => ({ changes: [], defaultBranch: "main" }));
    const listConflicts = vi.fn(async () => []);
    const store = setupSync({
      startSyncChat,
      publishChange,
      cleanupChange,
      activeChange,
      listChanges,
      listConflicts,
    });
    useAgentProvidersStore().provider = "fake";
    store.projectId = "site";
    store.active = { branch: "content/a", title: "A" };
    const reload = vi.spyOn(usePreviewStore(), "reload");

    try {
      await expect(store.publish("site", "content/a")).resolves.toBe("combining");
      expect(startSyncChat).toHaveBeenCalledWith("site", "s1", "fake");
      expect(store.syncSessionId).toBe("s1");
      expect(store.status).toBeNull();

      await store.onSyncChanged("site", {
        type: "sync.changed",
        projectId: "site",
        conflictSessionId: "s1",
        chatId: "c1",
        phase: "combined",
      });

      expect(useFilesStore().refresh).toHaveBeenCalled();
      expect(reload).toHaveBeenCalled();
      expect(activeChange).toHaveBeenCalledWith("site");
      expect(listChanges).toHaveBeenCalledWith("site");
      expect(listConflicts).toHaveBeenCalledWith("site");
      // Publishing stays an explicit click (F3.2): the daemon may push the change, never merge it.
      expect(publishChange).toHaveBeenCalledTimes(1);
      expect(cleanupChange).not.toHaveBeenCalled();
      expect(store.active).toEqual({ branch: "content/a", title: "A" });
    } finally {
      store.stopStatusPolling();
      store.stopDeployTracking();
    }
  });

  it("onSyncChanged_combined_starts_the_next_leftover_combine", async () => {
    const startSyncChat = vi.fn(async () => ({ chatId: "c2" }));
    const listConflicts = vi.fn(async () => [{ id: "s2", branch: "content/b" }]);
    const store = setupSync({ startSyncChat, listConflicts });
    useAgentProvidersStore().provider = "fake";
    store.projectId = "site";
    store.syncSessionId = "s1";

    await store.onSyncChanged("site", {
      type: "sync.changed",
      projectId: "site",
      conflictSessionId: "s1",
      chatId: "c1",
      phase: "combined",
    });

    expect(startSyncChat).toHaveBeenCalledWith("site", "s2", "fake");
    expect(store.syncSessionId).toBe("s2");
  });

  it("onSyncChanged_ignores_other_project", async () => {
    const activeChange = vi.fn();
    const store = setupSync({ activeChange });
    store.projectId = "site";
    store.syncSessionId = "s1";

    await store.onSyncChanged("site", {
      type: "sync.changed",
      projectId: "other",
      conflictSessionId: "s1",
      chatId: "c1",
      phase: "combined",
    });
    await store.onSyncChanged("site", {
      type: "sync.changed",
      projectId: "site",
      conflictSessionId: "s2",
      chatId: "c1",
      phase: "combined",
    });

    expect(activeChange).not.toHaveBeenCalled();
  });

  it("loadConflicts_reopens_the_sync_chat", async () => {
    const syncChatStatus = vi.fn(async () => ({ chatId: "c1", phase: "working" as const }));
    const store = setupSync({
      listConflicts: vi.fn(async () => [{ id: "s1", branch: "content/a" }]),
      syncChatStatus,
    });
    const chats = useChatStore();
    const loadChats = vi.spyOn(chats, "load").mockResolvedValue();
    const setActive = vi.spyOn(chats, "setActive").mockImplementation(() => {});

    await store.loadConflicts("site");

    expect(syncChatStatus).toHaveBeenCalledWith("site", "s1");
    expect(loadChats).toHaveBeenCalledWith("site");
    expect(setActive).toHaveBeenCalledWith("site", "c1");
    expect(store.syncSessionId).toBe("s1");
    expect(store.selectedConflictId).toBeNull();
    expect(store.currentConflict).toBeNull();

    const missing = setupSync({
      listConflicts: vi.fn(async () => [{ id: "s1", branch: "content/a" }]),
      syncChatStatus: vi.fn(async () => {
        throw new ApiError("ENOENT", "no sync in progress", 404);
      }),
    });
    const missingChats = useChatStore();
    const missingLoad = vi.spyOn(missingChats, "load").mockResolvedValue();
    const missingActive = vi.spyOn(missingChats, "setActive");

    await missing.loadConflicts("site");

    expect(missingLoad).not.toHaveBeenCalled();
    expect(missingActive).not.toHaveBeenCalled();
    expect(missing.syncSessionId).toBeNull();
    expect(missing.selectedConflictId).toBeNull();
  });

  it("combineAgain_starts_a_new_sync_chat", async () => {
    const startSyncChat = vi.fn(async () => ({ chatId: "c2" }));
    const store = setupSync({ startSyncChat });
    useAgentProvidersStore().provider = "fake";
    store.syncSessionId = "s1";
    store.syncError = "Couldn't start combining. Please try again.";
    const setActive = vi.spyOn(useChatStore(), "setActive").mockImplementation(() => {});

    await store.combineAgain("site");

    expect(startSyncChat).toHaveBeenCalledWith("site", "s1", "fake");
    expect(setActive).toHaveBeenCalledWith("site", "c2");
    expect(store.syncError).toBeNull();
  });

  it("pickMyself_opens_the_conflict_view", async () => {
    const session = { id: "s1", branch: "content/a", files: [], choices: {} };
    const getConflict = vi.fn(async () => session);
    const store = setupSync({ getConflict });
    store.syncSessionId = "s1";
    store.syncError = "Couldn't start combining. Please try again.";

    await store.pickMyself("site");

    expect(getConflict).toHaveBeenCalledWith("site", "s1");
    expect(store.selectedConflictId).toBe("s1");
    expect(store.currentConflict).toEqual(session);
  });

  it("pickMyself_reports_a_missing_session_instead_of_rejecting", async () => {
    const getConflict = vi.fn(async () => {
      throw new ApiError("ENOENT", "no such conflict", 404);
    });
    const store = setupSync({ getConflict });
    store.syncSessionId = "s1";

    await expect(store.pickMyself("site")).resolves.toBeUndefined();

    expect(h.toastError).toHaveBeenCalledWith("Something went wrong. Please try again.", { id: "changes-conflict" });
    expect(store.selectedConflictId).toBeNull();
    expect(store.currentConflict).toBeNull();
  });
});

describe("conflict actions", () => {
  const session = { id: "s1", branch: "content/a", files: [{ path: "src/a.mdx" }], choices: {} };
  const TOAST = { id: "changes-conflict" };

  /** A store with the conflict `s1` open, as the conflict view has it. */
  async function openStore(api: Record<string, unknown> = {}) {
    const store = setup({
      getConflict: vi.fn(async () => session),
      chooseConflict: vi.fn(async () => ({ tree: "t", complete: true })),
      finishConflict: vi.fn(async () => ({ pushed: false })),
      abandonConflict: vi.fn(async () => ({ abandoned: true })),
      listConflicts: vi.fn(async () => []),
      listChanges: vi.fn(async () => ({ changes: [], defaultBranch: "main" })),
      activeChange: vi.fn(async () => ({ branch: "content/a", title: "A" })),
      tree: vi.fn(async () => ({ entries: [] })),
      ...api,
    });
    vi.spyOn(useFilesStore(), "refresh").mockResolvedValue();
    await store.openConflict("site", "s1");
    return store;
  }
  const refused = (message: string) => new ApiError("UNKNOWN", message, 500);

  it("a failed choice toasts the reason, sets no inline error, and leaves the conflict as it was", async () => {
    const store = await openStore({ chooseConflict: vi.fn().mockRejectedValue(refused("disk full")) });
    await expect(store.chooseConflict("site", "src/a.mdx", "yours")).rejects.toBeInstanceOf(ApiError);
    expect(h.toastError).toHaveBeenCalledTimes(1);
    expect(h.toastError).toHaveBeenCalledWith("Couldn't save your choice", { ...TOAST, description: "disk full" });
    expect(store.conflictError).toBeNull();
    expect(store.currentConflict?.choices).toEqual({});
    expect(store.selectedConflictId).toBe("s1");
    expect(h.toastDismiss).not.toHaveBeenCalled();
  });

  it("a failed finish toasts the reason, sets no inline error, and keeps the conflict open", async () => {
    const store = await openStore({ finishConflict: vi.fn().mockRejectedValue(refused("merge failed")) });
    await store.chooseConflict("site", "src/a.mdx", "yours");
    h.toastDismiss.mockClear();
    await expect(store.finishConflict("site")).rejects.toBeInstanceOf(ApiError);
    expect(h.toastError).toHaveBeenCalledWith("Couldn't finish resolving", { ...TOAST, description: "merge failed" });
    expect(store.conflictError).toBeNull();
    expect(store.selectedConflictId).toBe("s1");
    expect(store.currentConflict?.choices).toEqual({ "src/a.mdx": "yours" });
    expect(store.candidate?.complete).toBe(true);
    expect(h.toastDismiss).not.toHaveBeenCalled();
  });

  it("a failed abandon toasts the reason, sets no inline error, and keeps the conflict open", async () => {
    const store = await openStore({ abandonConflict: vi.fn().mockRejectedValue(new TypeError("Failed to fetch")) });
    await expect(store.abandonConflict("site")).rejects.toBeInstanceOf(TypeError);
    expect(h.toastError).toHaveBeenCalledWith("Couldn't stop resolving", { ...TOAST, description: "Failed to fetch" });
    expect(store.conflictError).toBeNull();
    expect(store.selectedConflictId).toBe("s1");
    expect(store.currentConflict?.choices).toEqual({});
    expect(h.toastDismiss).not.toHaveBeenCalled();
  });

  /** Each action, how to start it on an open conflict, and the daemon call that fails. */
  const ACTIONS = [
    { name: "choose", api: "chooseConflict", title: "Couldn't save your choice", run: (s: ReturnType<typeof useChangesStore>) => s.chooseConflict("site", "src/a.mdx", "yours") },
    { name: "finish", api: "finishConflict", title: "Couldn't finish resolving", run: (s: ReturnType<typeof useChangesStore>) => s.finishConflict("site") },
    { name: "abandon", api: "abandonConflict", title: "Couldn't stop resolving", run: (s: ReturnType<typeof useChangesStore>) => s.abandonConflict("site") },
  ] as const;

  for (const action of ACTIONS) {
    it(`${action.name} failing twice uses one toast id, carrying the latest reason`, async () => {
      const failing = vi.fn()
        .mockRejectedValueOnce(refused("disk full"))
        .mockRejectedValueOnce(refused("permission denied"));
      const store = await openStore({ [action.api]: failing });
      // Finish only runs on a fully decided conflict.
      store.candidate = { tree: "t", complete: true };
      await expect(action.run(store)).rejects.toBeInstanceOf(ApiError);
      await expect(action.run(store)).rejects.toBeInstanceOf(ApiError);
      expect(h.toastError.mock.calls).toEqual([
        [action.title, { ...TOAST, description: "disk full" }],
        [action.title, { ...TOAST, description: "permission denied" }],
      ]);
    });

    it(`${action.name} failing after another project was opened toasts nothing`, async () => {
      let fail!: (err: unknown) => void;
      const pendingCall = vi.fn(() => new Promise<never>((_, reject) => { fail = reject; }));
      const store = await openStore({ [action.api]: pendingCall });
      store.candidate = { tree: "t", complete: true };
      const pending = action.run(store);
      await store.openConflict("other", "s9");
      fail(refused("disk full"));
      await expect(pending).rejects.toBeInstanceOf(ApiError);
      expect(h.toastError).not.toHaveBeenCalled();
      expect(store.conflictError).toBeNull();
    });
  }

  it("a failure of a different action replaces the toast of the first instead of stacking a second", async () => {
    const store = await openStore({
      chooseConflict: vi.fn().mockRejectedValue(refused("disk full")),
      abandonConflict: vi.fn().mockRejectedValue(refused("permission denied")),
    });
    await expect(store.chooseConflict("site", "src/a.mdx", "yours")).rejects.toBeInstanceOf(ApiError);
    await expect(store.abandonConflict("site")).rejects.toBeInstanceOf(ApiError);
    expect(h.toastError.mock.calls.map((c) => c[1])).toEqual([
      { ...TOAST, description: "disk full" },
      { ...TOAST, description: "permission denied" },
    ]);
  });

  it("an action that then succeeds closes the failure toast", async () => {
    const chooseConflict = vi.fn()
      .mockRejectedValueOnce(refused("disk full"))
      .mockResolvedValueOnce({ tree: "t", complete: true });
    const store = await openStore({ chooseConflict });
    await expect(store.chooseConflict("site", "src/a.mdx", "yours")).rejects.toBeInstanceOf(ApiError);
    expect(h.toastDismiss).not.toHaveBeenCalled();
    await store.chooseConflict("site", "src/a.mdx", "yours");
    expect(h.toastDismiss).toHaveBeenCalledWith("changes-conflict");
  });

  it("a finish that pushed the change says it is shared", async () => {
    const store = await openStore({ finishConflict: vi.fn(async () => ({ pushed: true })) });
    await store.chooseConflict("site", "src/a.mdx", "yours");
    await store.finishConflict("site");
    expect(h.toastSuccess).toHaveBeenCalledWith("Combined and shared.");
  });

  it("a finish whose push met another teammate push starts combining again", async () => {
    const startSyncChat = vi.fn(async () => ({ chatId: "c2" }));
    const store = await openStore({ startSyncChat, listConflicts: vi.fn(async () => [session]) });
    useAgentProvidersStore().provider = "fake";
    await store.chooseConflict("site", "src/a.mdx", "yours");
    await store.finishConflict("site");
    expect(startSyncChat).toHaveBeenCalledWith("site", "s1", "fake");
  });

  it("a finish that pushed nothing doesn't claim it is shared", async () => {
    const store = await openStore({ finishConflict: vi.fn(async () => ({ pushed: false })) });
    await store.chooseConflict("site", "src/a.mdx", "yours");
    await store.finishConflict("site");
    for (const t of [h.toastSuccess, h.toastInfo]) {
      expect(t.mock.calls.flat().join(" ")).not.toContain("shared");
    }
  });

  it("a successful finish and a successful abandon each close the failure toast", async () => {
    const finished = await openStore();
    await finished.chooseConflict("site", "src/a.mdx", "yours");
    h.toastDismiss.mockClear();
    await finished.finishConflict("site");
    expect(h.toastDismiss).toHaveBeenCalledTimes(1);
    expect(h.toastDismiss).toHaveBeenCalledWith("changes-conflict");
    const abandoned = await openStore();
    h.toastDismiss.mockClear();
    await abandoned.abandonConflict("site");
    expect(h.toastDismiss).toHaveBeenCalledTimes(1);
    expect(h.toastDismiss).toHaveBeenCalledWith("changes-conflict");
  });

  it("a conflict that can't be opened stays an inline error with no toast", async () => {
    const store = setup({ getConflict: vi.fn().mockRejectedValue(refused("cannot read the session")) });
    await expect(store.openConflict("site", "s1")).rejects.toBeInstanceOf(ApiError);
    expect(store.conflictError).toBe("cannot read the session");
    expect(store.currentConflict).toBeNull();
    expect(h.toastError).not.toHaveBeenCalled();
  });

  for (const action of ACTIONS) {
    it(`a ${action.name} that starts clears a stale inline load error`, async () => {
      const getConflict = vi.fn().mockResolvedValueOnce(session).mockRejectedValueOnce(refused("cannot read the session"));
      const store = await openStore({ getConflict });
      store.candidate = { tree: "t", complete: true };
      await expect(store.openConflict("site", "s1")).rejects.toBeInstanceOf(ApiError);
      expect(store.conflictError).toBe("cannot read the session");
      expect(store.currentConflict).not.toBeNull();
      await action.run(store);
      expect(store.conflictError).toBeNull();
    });
  }

  it("a reload that fails after a finish that worked is not reported as the finish failing", async () => {
    const store = await openStore({ listConflicts: vi.fn().mockRejectedValue(refused("cannot list sessions")) });
    await store.chooseConflict("site", "src/a.mdx", "yours");
    await expect(store.finishConflict("site")).rejects.toBeInstanceOf(ApiError);
    expect(h.toastError).not.toHaveBeenCalled();
    expect(store.conflictError).toBe("cannot list sessions");
  });
});

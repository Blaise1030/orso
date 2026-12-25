// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from "vitest";
import { flushPromises, mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";
import ChangesBranchPicker from "./ChangesBranchPicker.vue";
import { useChangesStore } from "./store";
import { emitGitReady, gitDownloading } from "@/test/managedGit";
import { useChatStore } from "@/modules/chat";

const h = vi.hoisted(() => ({
  daemon: null as unknown as FakeDaemon,
  toastError: vi.fn(),
}));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));
vi.mock("@/lib/toast", () => ({ toast: { error: h.toastError, success: vi.fn(), info: vi.fn() } }));

afterEach(() => {
  document.body.innerHTML = "";
});

function mountPicker(
  opts: {
    active?: { branch: string; title: string } | null;
    api?: Record<string, unknown>;
    split?: boolean;
    embedded?: boolean;
    badge?: boolean;
  } = {},
) {
  h.daemon = createFakeDaemon({
    listChanges: vi.fn(async () => ({ changes: [], defaultBranch: "main" })),
    ...opts.api,
  });
  setActivePinia(createPinia());
  const store = useChangesStore();
  store.active = opts.active === undefined ? { branch: "content/lw", title: "LW" } : opts.active;
  const wrapper = mount(ChangesBranchPicker, {
    props: {
      projectId: "site",
      split: opts.split,
      embedded: opts.embedded,
      badge: opts.badge,
    },
    attachTo: document.body,
  });
  return { store, wrapper };
}

async function openMenu(wrapper: ReturnType<typeof mount>) {
  await wrapper.get('[data-testid="changes-menu"]').trigger("click");
  await flushPromises();
}

describe("ChangesBranchPicker", () => {
  it("shows a live dot or DRAFT inside the button in place of the branch icon", async () => {
    const { store, wrapper } = mountPicker({ active: null, badge: true });
    const button = () => wrapper.get('[data-testid="changes-menu"]');
    expect(button().get('[data-testid="on-live"]').text()).toBe("Live");
    expect(button().find(".i-hugeicons-git-branch, [class*='git-branch']").exists()).toBe(false);
    store.active = { branch: "content/pricing", title: "Pricing" };
    await flushPromises();
    expect(button().get('[data-testid="working-on"]').text()).toBe("DRAFT");
    expect(button().text()).toContain("Pricing");
  });

  it("keeps the branch icon without the badge", () => {
    const { wrapper } = mountPicker({ active: null });
    expect(wrapper.find('[data-testid="on-live"]').exists()).toBe(false);
  });

  it("lists Live site first, then each draft by name under Drafts, with the current one marked (F5.1, F7.2)", async () => {
    const { wrapper } = mountPicker({
      active: { branch: "content/b", title: "Spring launch" },
      api: {
        listChanges: vi.fn(async () => ({
          changes: [
            { branch: "content/a", title: "Fix hero" },
            { branch: "content/b", title: "Spring launch", prState: "open" },
          ],
          defaultBranch: "main",
        })),
      },
    });
    await openMenu(wrapper);
    const content = document.body.querySelector('[data-testid="changes-menu-content"]')!;
    const text = content.textContent ?? "";
    expect(text).not.toContain("Tasks");
    expect(text.indexOf("Live site")).toBeLessThan(text.indexOf("Drafts"));
    expect(text.indexOf("Drafts")).toBeLessThan(text.indexOf("Fix hero"));
    expect(text.indexOf("Fix hero")).toBeLessThan(text.indexOf("Spring launch"));
    const row = (sel: string) => document.body.querySelector(sel)?.textContent ?? "";
    expect(row('[data-testid="change-item"][data-branch="content/b"]')).toContain("Current");
    expect(row('[data-testid="change-item"][data-branch="content/a"]')).not.toContain("Current");
    expect(row('[data-testid="live-site"]')).not.toContain("Current");
    wrapper.unmount();
  });

  it("marks Live site current when no draft is open (F5.1)", async () => {
    const { wrapper } = mountPicker({ active: null });
    await openMenu(wrapper);
    expect(document.body.querySelector('[data-testid="live-site"]')?.textContent).toContain("Current");
    wrapper.unmount();
  });

  it("picking another draft switches to it and the button shows its name (F5.2)", async () => {
    const switchChange = vi.fn(async () => ({ branch: "content/a", title: "Fix hero" }));
    const { store, wrapper } = mountPicker({
      active: { branch: "content/b", title: "Spring launch" },
      api: {
        listChanges: vi.fn(async () => ({
          changes: [
            { branch: "content/a", title: "Fix hero" },
            { branch: "content/b", title: "Spring launch" },
          ],
          defaultBranch: "main",
        })),
        switchChange,
        changeStatus: vi.fn(async () => null),
        tree: vi.fn(async () => []),
      },
    });
    const switchTo = vi.spyOn(store, "switchTo");
    await openMenu(wrapper);
    document.body.querySelector<HTMLElement>('[data-testid="change-item"][data-branch="content/a"]')!.click();
    await flushPromises();
    expect(switchTo).toHaveBeenCalledWith("site", "content/a");
    expect(switchChange).toHaveBeenCalledWith("site", "content/a");
    expect(wrapper.get('[data-testid="active-change"]').text()).toBe("Fix hero");
    wrapper.unmount();
  });

  it("names the repo's default branch under Live site and on the button (e.g. master)", async () => {
    const { wrapper } = mountPicker({
      active: null,
      api: { listChanges: vi.fn(async () => ({ changes: [], defaultBranch: "master" })) },
    });
    await openMenu(wrapper);
    const live = document.body.querySelector('[data-testid="live-site"]');
    expect(live?.textContent).toContain("master");
    expect(live?.textContent).not.toContain("main");
    expect(wrapper.get('[data-testid="changes-menu"]').text()).toContain("master");
    wrapper.unmount();
  });

  it("keeps listed tasks on screen while the list refreshes, without a Loading row", async () => {
    const { store, wrapper } = mountPicker({
      api: { listChanges: vi.fn(async () => ({ changes: [{ branch: "content/a", title: "A task" }], defaultBranch: "main" })) },
    });
    await openMenu(wrapper);
    store.listing = true; // a background refresh
    await flushPromises();
    const content = document.body.querySelector('[data-testid="changes-menu-content"]')?.textContent ?? "";
    expect(content).toContain("A task");
    expect(content).not.toContain("Loading…");
  });

  it("disables the New draft button with Downloading Git… while git downloads, until git is ready (F3.2)", async () => {
    const { wrapper } = mountPicker({ active: null, split: true });
    gitDownloading();
    await flushPromises();
    const button = () => wrapper.get('[data-testid="new-change"]');
    expect(button().text()).toBe("Downloading Git…");
    expect(button().attributes("disabled")).toBeDefined();

    emitGitReady(h.daemon);
    await flushPromises();
    expect(button().text()).toBe("New draft");
    expect(button().attributes("disabled")).toBeUndefined();
    wrapper.unmount();
  });

  it("disables New draft in the switcher with Downloading Git… while git downloads, until git is ready (F3.2)", async () => {
    const { wrapper } = mountPicker({ active: null });
    gitDownloading();
    await openMenu(wrapper);
    const item = () => document.body.querySelector<HTMLElement>('[data-testid="new-change"]')!;
    expect(item().textContent).toContain("Downloading Git…");
    expect(item().hasAttribute("data-disabled")).toBe(true);

    emitGitReady(h.daemon);
    // The open palette re-renders its items a tick after the store changes; wait for it rather than racing it.
    await vi.waitFor(() => expect(item().textContent).toContain("New draft"));
    expect(item().hasAttribute("data-disabled")).toBe(false);
    wrapper.unmount();
  });

  it("on live site shows a New change split with a changes dropdown", async () => {
    const { wrapper } = mountPicker({ active: null, split: true, embedded: true });
    expect(wrapper.get('[data-testid="new-change"]').text()).toContain("New draft");
    expect(wrapper.get('[data-testid="changes-menu"]').text()).toContain("Drafts");
    expect(wrapper.get('[data-testid="changes-menu"]').classes()).toContain("flex-1");
    expect(wrapper.get('[data-testid="changes-split"]').classes()).toEqual(
      expect.arrayContaining(["flex", "w-full", "items-center"]),
    );
    expect(wrapper.find('[data-testid="changes-menu-content"]').exists()).toBe(false);
    await wrapper.get('[data-testid="changes-menu"]').trigger("click");
    await flushPromises();
    // The list replaces the split row in place; New change moves into the menu.
    expect(wrapper.find('[data-testid="changes-menu"]').exists()).toBe(false);
    expect(document.body.querySelector('[data-testid="changes-menu-content"]')).toBeTruthy();
    expect(document.body.querySelector('[data-testid="live-site"]')).toBeTruthy();
    expect(document.body.querySelector('[data-testid="changes-menu-content"] [data-testid="new-change"]')).toBeTruthy();
    wrapper.unmount();
  });

  it("in the header on live site, the segmented Changes segment opens its own dropdown", async () => {
    const { wrapper } = mountPicker({ active: null, split: true });
    expect(wrapper.get('[data-testid="new-change"]').text()).toContain("New draft");
    expect(wrapper.get('[data-testid="changes-menu"]').text()).toContain("Drafts");
    expect(wrapper.get('[data-testid="changes-split"]').classes()).toContain("w-60");
    await openMenu(wrapper);
    expect(document.body.querySelector('[data-testid="changes-menu-content"]')).toBeTruthy();
    expect(document.body.querySelector('[data-testid="live-site"]')).toBeTruthy();
    wrapper.unmount();
  });

  it("replaces the current change row when the embedded menu opens", async () => {
    const { wrapper } = mountPicker({ embedded: true });
    expect(wrapper.get('[data-testid="changes-menu"]').text()).toContain("LW");
    await openMenu(wrapper);
    expect(wrapper.find('[data-testid="changes-menu"]').exists()).toBe(false);
    expect(wrapper.find('[data-testid="changes-menu-content"]').exists()).toBe(true);
    wrapper.unmount();
  });

  it("always offers Live site in the menu", async () => {
    const { wrapper } = mountPicker();
    await openMenu(wrapper);
    const live = document.body.querySelector('[data-testid="live-site"]');
    expect(live?.textContent).toContain("Live site");
    expect(live?.textContent).toContain("main");
  });

  it("returns to the live site when Live site is chosen", async () => {
    const { store, wrapper } = mountPicker();
    const goLive = vi.spyOn(store, "goLive").mockResolvedValue();
    await openMenu(wrapper);
    document.body.querySelector<HTMLElement>('[data-testid="live-site"]')!.click();
    await flushPromises();
    expect(goLive).toHaveBeenCalledWith("site");
  });

  it("marks Live site selected when there is no active change", async () => {
    const { wrapper } = mountPicker({ active: null });
    expect(wrapper.get('[data-testid="changes-menu"]').text()).toContain("main");
    await openMenu(wrapper);
    const check = document.body.querySelector('[data-testid="live-site"] svg');
    expect(check?.classList.contains("text-success")).toBe(true);
  });

  it("uses a command search field to filter changes", async () => {
    const { wrapper } = mountPicker();
    await openMenu(wrapper);
    const search = document.body.querySelector<HTMLInputElement>('[data-testid="changes-search"]');
    expect(search).toBeTruthy();
    expect(search?.placeholder).toBe("Search drafts…");
    // The search field is a large, Spotlight-style input.
    expect(search?.parentElement?.classList.contains("[&>input]:h-16")).toBe(true);
    // The search field filters a listbox of changes (the command palette).
    expect(search?.closest('[role="listbox"], :has([role="listbox"])')?.querySelector('[data-testid="change-item"], [data-testid="live-site"]')).toBeTruthy();
  });

  it("New draft in the switcher starts one at once, from the Live site or a draft, asking nothing (F3.1)", async () => {
    for (const active of [null, { branch: "content/a", title: "A" }]) {
      const createChange = vi.fn(async () => ({ branch: "content/new-draft", title: "New draft" }));
      const { store, wrapper } = mountPicker({ active, badge: true, api: { createChange, tree: vi.fn(async () => ({ entries: [] })) } });
      store.projectId = "site";
      await openMenu(wrapper);
      document.body.querySelector<HTMLElement>('[data-testid="new-change"]')!.click();
      await vi.waitFor(() => expect(wrapper.get('[data-testid="active-change"]').text()).toBe("New draft"));
      expect(createChange.mock.calls).toEqual([["site", ""]]);
      expect(document.body.querySelector("[role=dialog] input")).toBeNull();
      wrapper.unmount();
    }
  });

  it("a New draft that can't start says why", async () => {
    const { store, wrapper } = mountPicker({ active: null, split: true, api: { createChange: vi.fn(async () => { throw new Error("GitHub can't be reached"); }) } });
    store.projectId = "site";
    await wrapper.get('[data-testid="new-change"]').trigger("click");
    await flushPromises();
    expect(h.toastError).toHaveBeenCalledWith("GitHub can't be reached");
    wrapper.unmount();
  });

  it("holds the switcher's rows while a draft is starting, and frees them when it fails", async () => {
    let fail!: (e: Error) => void;
    const createChange = vi.fn(() => new Promise((_, reject) => { fail = reject; }));
    const { store, wrapper } = mountPicker({ active: null, api: { createChange, listChanges: vi.fn(async () => ({ changes: [{ branch: "content/a", title: "A" }], defaultBranch: "main" })) } });
    store.projectId = "site";
    const held = (id: string) => document.body.querySelector<HTMLElement>(`[data-testid="${id}"]`)?.hasAttribute("data-disabled");
    await openMenu(wrapper);
    document.body.querySelector<HTMLElement>('[data-testid="new-change"]')!.click();
    await flushPromises();
    await openMenu(wrapper);
    await vi.waitFor(() => expect(held("change-item")).toBe(true));
    expect(held("live-site")).toBe(true);
    fail(new Error("offline"));
    await vi.waitFor(() => expect(held("change-item")).toBe(false));
    expect(held("live-site")).toBe(false);
    wrapper.unmount();
  });

  describe("remote tasks", () => {
    const REMOTE = { branch: "content/fix-typo", title: "Fix the typo", remote: true, prState: "draft" as const };
    const row = (branch: string) =>
      document.body.querySelector<HTMLElement>(`[data-testid="change-item"][data-branch="${branch}"]`);

    it("shows a remote row with a Remote badge and its state, and no delete", async () => {
      const { wrapper } = mountPicker({
        api: { listChanges: vi.fn(async () => ({ changes: [{ branch: "content/lw", title: "LW" }, REMOTE], defaultBranch: "main" })) },
      });
      await openMenu(wrapper);
      expect(row("content/fix-typo")?.textContent).toContain("Fix the typo");
      expect(row("content/fix-typo")?.textContent).toContain("content/fix-typo");
      expect(row("content/fix-typo")?.dataset.remote).toBe("true");
      expect(row("content/fix-typo")?.querySelector('[data-testid="change-remote"]')).not.toBeNull();
      expect(row("content/fix-typo")?.querySelector<HTMLElement>('[data-testid="change-pr-state"]')?.dataset.state).toBe("draft");
      expect(row("content/fix-typo")?.querySelector('[data-testid="change-delete"]')).toBeNull();
      expect(row("content/lw")?.dataset.remote).toBeUndefined();
      expect(row("content/lw")?.querySelector('[data-testid="change-remote"]')).toBeNull();
      wrapper.unmount();
    });

    it("wraps a long branch name and title instead of cutting them off (#263)", async () => {
      const branch = "feature/pricing-copy-with-a-long-name";
      const { wrapper } = mountPicker({
        api: {
          listChanges: vi.fn(async () => ({
            changes: [{ branch, title: "Pricing page copy", remote: true, prState: "open" }],
            defaultBranch: "main",
          })),
        },
      });
      await openMenu(wrapper);
      const r = row(branch)!;
      const branchText = [...r.querySelectorAll<HTMLElement>("span")].find((s) => s.textContent?.trim() === branch)!;
      const titleText = [...r.querySelectorAll<HTMLElement>("span")].find((s) => s.textContent?.trim() === "Pricing page copy")!;
      for (const el of [branchText, titleText]) {
        expect(el.closest(".truncate")).toBeNull();
        expect(el.closest(".whitespace-normal")).not.toBeNull();
      }
      // Layout can't be measured here; e2e/specs/changes/picker-long-branch.spec.ts checks nothing is clipped.
      expect(r.querySelector('[data-testid="change-pr-state"]')?.textContent?.trim()).toBe("Waiting for review");
      expect(r.querySelector('[data-testid="change-remote"]')?.textContent?.trim()).toBe("Remote");
      wrapper.unmount();
    });

    it("offers no delete on a picked-up task that isn't content/* (F3.8)", async () => {
      // Neither row is active, so only the branch decides.
      const { wrapper } = mountPicker({
        active: { branch: "content/other", title: "Other" },
        api: {
          listChanges: vi.fn(async () => ({ changes: [
            { branch: "feature/x", title: "Feature X" },
            { branch: "content/lw", title: "LW" },
          ], defaultBranch: "main" })),
        },
      });
      await openMenu(wrapper);
      expect(row("feature/x")?.textContent).toContain("Feature X");
      expect(row("feature/x")?.querySelector('[data-testid="change-delete"]')).toBeNull();
      expect(row("content/lw")?.querySelector('[data-testid="change-delete"]')).not.toBeNull();
      wrapper.unmount();
    });

    it("selecting a remote row while a chat runs asks first and fetches nothing", async () => {
      const switchChange = vi.fn(async () => REMOTE);
      const { store, wrapper } = mountPicker({
        api: { listChanges: vi.fn(async () => ({ changes: [REMOTE], defaultBranch: "main" })), switchChange },
      });
      useChatStore().running.site = "c1";
      await openMenu(wrapper);
      row("content/fix-typo")!.click();
      await flushPromises();
      expect(store.pendingSwitch?.branch).toBe("content/fix-typo");
      expect(document.body.querySelector('[data-testid="confirm-switch"]')).not.toBeNull();
      expect(switchChange).not.toHaveBeenCalled();
      wrapper.unmount();
    });

    it("a failed pick-up shows the daemon's error, naming the branch", async () => {
      const switchChange = vi.fn(async () => {
        throw new Error("Couldn't fetch content/fix-typo: no such ref");
      });
      const { store, wrapper } = mountPicker({
        api: { listChanges: vi.fn(async () => ({ changes: [REMOTE], defaultBranch: "main" })), switchChange },
      });
      await openMenu(wrapper);
      row("content/fix-typo")!.click();
      await flushPromises();
      expect(switchChange).toHaveBeenCalledWith("site", "content/fix-typo", { remote: true });
      expect(h.toastError).toHaveBeenCalledWith(expect.stringContaining("content/fix-typo"));
      expect(store.active).toEqual({ branch: "content/lw", title: "LW" });
      wrapper.unmount();
    });
  });

  // F4.4: the writer renames a draft from its row.
  describe("renaming a draft", () => {
    const find = (id: string) => document.body.querySelector<HTMLElement>(`[data-testid="${id}"]`);
    const rowRename = (branch: string) =>
      document.body.querySelector<HTMLElement>(`[data-testid="change-item"][data-branch="${branch}"] [data-testid="change-rename"]`);

    function mountWithDrafts(renameChange = vi.fn(async (_p: string, branch: string, title: string) => ({ branch, title }))) {
      const changes = [
        { branch: "content/lw", title: "LW" },
        { branch: "feature/x", title: "Feature" },
        { branch: "content/theirs", title: "Theirs", remote: true, prState: "open" },
      ];
      return { ...mountPicker({ api: { listChanges: vi.fn(async () => ({ changes, defaultBranch: "main" })), renameChange } }), renameChange };
    }

    async function openRename(wrapper: ReturnType<typeof mount>) {
      await openMenu(wrapper);
      expect(rowRename("content/lw")).not.toBeNull();
      rowRename("content/lw")!.click();
      await flushPromises();
    }

    async function type(name: string) {
      const input = find("rename-draft-input") as HTMLInputElement;
      input.value = name;
      input.dispatchEvent(new Event("input"));
      await flushPromises();
    }

    it("offers it on every draft here, not on the Live site or one that is only on GitHub", async () => {
      const { wrapper } = mountWithDrafts();
      await openMenu(wrapper);
      expect(rowRename("content/lw")).not.toBeNull();
      expect(rowRename("feature/x")).not.toBeNull();
      expect(rowRename("content/theirs")).toBeNull();
      expect(find("live-site")?.querySelector('[data-testid="change-rename"]')).toBeNull();
      wrapper.unmount();
    });

    it("asks for the name, prefilled, without switching to the draft, and shows the new one", async () => {
      const { store, wrapper, renameChange } = mountWithDrafts();
      const switchTo = vi.spyOn(store, "switchTo");
      await openRename(wrapper);
      expect((find("rename-draft-input") as HTMLInputElement).value).toBe("LW");
      await type("   ");
      expect(find("rename-draft-submit")?.hasAttribute("disabled")).toBe(true);
      await type(" Launch post ");
      find("rename-draft-submit")!.click();
      await flushPromises();
      expect(renameChange.mock.calls).toEqual([["site", "content/lw", "Launch post"]]);
      expect(find("rename-draft")).toBeNull();
      expect(store.active?.title).toBe("Launch post");
      expect(switchTo).not.toHaveBeenCalled();
      wrapper.unmount();
    });

    it("renames the draft whose row was picked, not the current one", async () => {
      const { store, wrapper, renameChange } = mountWithDrafts();
      await openMenu(wrapper);
      rowRename("feature/x")!.click();
      await flushPromises();
      expect((find("rename-draft-input") as HTMLInputElement).value).toBe("Feature");
      await type("Navigation");
      find("rename-draft-submit")!.click();
      await flushPromises();
      expect(renameChange.mock.calls).toEqual([["site", "feature/x", "Navigation"]]);
      expect(store.items.map((c) => c.title)).toEqual(["LW", "Navigation", "Theirs"]);
      expect(store.active?.title).toBe("LW");
      wrapper.unmount();
    });

    it("says why it was refused and keeps what was typed", async () => {
      const { store, wrapper } = mountWithDrafts(vi.fn(async () => { throw new Error("disk full"); }));
      await openRename(wrapper);
      await type("Launch post");
      find("rename-draft-submit")!.click();
      await flushPromises();
      expect(h.toastError).toHaveBeenCalledWith("disk full");
      expect((find("rename-draft-input") as HTMLInputElement).value).toBe("Launch post");
      expect(store.active?.title).toBe("LW");
      wrapper.unmount();
    });

    it("cancel renames nothing", async () => {
      const { wrapper, renameChange } = mountWithDrafts();
      await openRename(wrapper);
      await type("Launch post");
      find("rename-draft-cancel")!.click();
      await flushPromises();
      expect(find("rename-draft")).toBeNull();
      expect(renameChange).not.toHaveBeenCalled();
      wrapper.unmount();
    });
  });

  describe("deleting a change", () => {
    const OPEN = { branch: "content/draft", title: "Draft", prState: "draft" as const };

    function mountWithChanges(deleteChange = vi.fn(async () => ({ branch: "main", closedPr: 7 }))) {
      const api = {
        listChanges: vi.fn(async () => ({ changes: [{ branch: "content/lw", title: "LW" }, OPEN], defaultBranch: "main" })),
        deleteChange,
        changeStatus: vi.fn(async () => null),
        changeHasEdits: vi.fn(async () => true),
        tree: vi.fn(async () => []),
        liveUrl: vi.fn(async () => null),
      };
      return { ...mountPicker({ api }), deleteChange };
    }

    function rowDelete(branch: string) {
      return document.body.querySelector<HTMLElement>(
        `[data-testid="change-item"][data-branch="${branch}"] [data-testid="change-delete"]`,
      );
    }

    it("shows every task's status: not shared, or its review state", async () => {
      const { wrapper } = mountWithChanges();
      await openMenu(wrapper);
      const state = (branch: string) =>
        document.body.querySelector<HTMLElement>(`[data-testid="change-item"][data-branch="${branch}"] [data-testid="change-pr-state"]`);
      expect(state("content/lw")?.textContent?.trim()).toBe("Not shared");
      expect(state("content/lw")?.dataset.state).toBe("unshared");
      expect(state("content/draft")?.textContent?.trim()).toBe("Preview shared");
      expect(document.body.querySelector('[data-testid="live-site"] [data-testid="change-pr-state"]')).toBeNull();
      wrapper.unmount();
    });

    it("never calls a task not shared before GitHub has said so, and offers another try", async () => {
      const { store, wrapper } = mountWithChanges();
      await openMenu(wrapper);
      const lw = () => document.body.querySelector<HTMLElement>('[data-branch="content/lw"] [data-testid="change-pr-state"]');
      const retry = () => document.body.querySelector<HTMLElement>('[data-testid="changes-retry"]');
      store.pullsState = "checking";
      await vi.waitFor(() => expect(lw()?.textContent?.trim()).toBe("Checking…"));
      expect(retry()).toBeNull();
      store.pullsState = "failed";
      await vi.waitFor(() => expect(lw()?.textContent?.trim()).toBe("Unknown"));
      retry()!.click();
      await flushPromises();
      expect(store.pullsState).toBe("answered");
      await vi.waitFor(() => expect(lw()?.textContent?.trim()).toBe("Not shared"));
      wrapper.unmount();
    });

    it("offers delete on change rows only, not on Live site", async () => {
      const { wrapper } = mountWithChanges();
      await openMenu(wrapper);
      expect(rowDelete("content/draft")).not.toBeNull();
      expect(document.body.querySelector('[data-testid="live-site"] [data-testid="change-delete"]')).toBeNull();
    });

    it("asks before deleting, without switching to the change", async () => {
      const { store, wrapper, deleteChange } = mountWithChanges();
      const switchTo = vi.spyOn(store, "switchTo");
      await openMenu(wrapper);
      rowDelete("content/draft")!.click();
      await flushPromises();
      expect(switchTo).not.toHaveBeenCalled();
      expect(deleteChange).not.toHaveBeenCalled();
      const dialog = document.body.querySelector('[data-testid="delete-change"]');
      expect(dialog?.textContent).toContain("Delete “Draft”?");
      expect(document.body.querySelector('[data-testid="delete-change-closes-pr"]')).not.toBeNull();

      document.body.querySelector<HTMLElement>('[data-testid="delete-change-confirm"]')!.click();
      await flushPromises();
      expect(deleteChange).toHaveBeenCalledWith("site", "content/draft");
      expect(store.items.map((c) => c.branch)).toEqual(["content/lw"]);
      expect(store.active?.branch).toBe("content/lw");
    });

    it("cancel leaves the change alone", async () => {
      const { wrapper, deleteChange } = mountWithChanges();
      await openMenu(wrapper);
      rowDelete("content/draft")!.click();
      await flushPromises();
      document.body.querySelector<HTMLElement>('[data-testid="delete-change-cancel"]')!.click();
      await flushPromises();
      expect(deleteChange).not.toHaveBeenCalled();
      expect(document.body.querySelector('[data-testid="delete-change"]')).toBeNull();
    });

    it("keeps the dialog open and reports a refusal", async () => {
      const refuse = vi.fn(async () => {
        throw new Error("You don't have permission to close this draft's pull request");
      });
      const { store, wrapper } = mountWithChanges(refuse);
      await openMenu(wrapper);
      rowDelete("content/draft")!.click();
      await flushPromises();
      document.body.querySelector<HTMLElement>('[data-testid="delete-change-confirm"]')!.click();
      await flushPromises();
      expect(h.toastError).toHaveBeenCalledWith("You don't have permission to close this draft's pull request");
      expect(document.body.querySelector('[data-testid="delete-change"]')).not.toBeNull();
      expect(store.items.map((c) => c.branch)).toContain("content/draft");
    });
  });
});

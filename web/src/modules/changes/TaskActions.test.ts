// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from "vitest";
import { DOMWrapper, flushPromises, mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import type { PrStatus } from "@/core/types";
import { createFakeDaemon } from "@/test/fakeDaemon";
import TaskActions from "./TaskActions.vue";
import { useChangesStore } from "./store";
import { newTaskOpen } from "./newTask";
import { clearBinding, resetOverrides, setBinding } from "@/lib/keybindings";
import { emitGitReady, gitDownloading } from "@/test/managedGit";
import { ApiError } from "@/core/api";
import { toast } from "@/lib/toast";
import { useProjectsStore } from "@/modules/projects";

const routerPush = vi.hoisted(() => vi.fn());
vi.mock("vue-router", async (orig) => ({ ...(await orig<typeof import("vue-router")>()), useRouter: () => ({ push: routerPush }) }));
const DIFF = "diff --git a/a.md b/a.md\n--- a/a.md\n+++ b/a.md\n@@ -1 +1,2 @@\n-old\n+new\n+more\n";
const d = vi.hoisted(() => ({ daemon: null as unknown as import("@/test/fakeDaemon").FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => d.daemon }));
vi.mock("@/lib/toast", () => ({ toast: { error: vi.fn(), success: vi.fn(), info: vi.fn() } }));

afterEach(() => {
  document.body.innerHTML = "";
  newTaskOpen.value = false;
  resetOverrides();
  vi.unstubAllGlobals();
});

function pr(state: PrStatus["state"], extra: Partial<PrStatus> = {}): PrStatus {
  return { state, checks: "none", url: "https://github.com/acme/site/pull/1", ...extra } as PrStatus;
}

async function mountActions(
  active: { branch: string; title: string } | null,
  status: PrStatus | null = null,
  { repo = "acme/site", api = {} }: { repo?: string | null; api?: Record<string, unknown> } = {},
) {
  d.daemon = createFakeDaemon({
    listChanges: vi.fn(async () => ({ changes: [], defaultBranch: "main" })),
    getActiveChange: vi.fn(async () => null),
    branchDiff: vi.fn(async () => ({ base: "origin/main", branch: "content/pricing", diff: DIFF })),
    ...api,
  });
  setActivePinia(createPinia());
  useProjectsStore().projects = [{ id: "site", name: "Site", port: 4000, devserver: "ready", autoApprove: false, repo }];
  const store = useChangesStore();
  store.active = active;
  store.status = status;
  if (status) store.prUrl = status.url;
  const wrapper = mount(TaskActions, {
    props: { projectId: "site", repo },
    attachTo: document.body,
    global: {
      stubs: {
        NewChangeDialog: { props: ["open"], template: '<div data-testid="new-change-dialog" :data-open="open" />' },
        // The header's TooltipProvider supplies tooltips in the app.
        UTooltip: { props: ["text", "kbds"], template: `<div :data-tooltip="text" :data-kbds="(kbds ?? []).join(' ')"><slot /></div>` },
        ProtectionHint: { template: '<div data-testid="protection-hint">Protect main so merges need review</div>' },
        ConnectGithubDialog: {
          props: ["open", "project", "retryRepo"],
          emits: ["update:open"],
          template: `<div data-testid="connect-github-dialog" :data-open="open" :data-project="project.id" :data-retry-repo="retryRepo ?? ''"><button data-testid="connect-github-close" @click="$emit('update:open', false)" /></div>`,
        },
      },
    },
  });
  await flushPromises();
  return { wrapper, store };
}

const task = { branch: "content/pricing", title: "Pricing refresh" };

describe("TaskActions", () => {
  it("shows the task's line counts beside its status, opening the Changes page", async () => {
    const { wrapper } = await mountActions(task, pr("open"));
    const group = wrapper.get('[data-testid="task-status-group"]');
    expect(group.find('[data-testid="task-changes"]').exists()).toBe(true);
    expect(group.find('[data-testid="task-status"]').exists()).toBe(true);
    expect(wrapper.get('[data-testid="task-changes-added"]').text()).toBe("+2");
    expect(wrapper.get('[data-testid="task-changes-removed"]').text()).toBe("−1");
    await wrapper.get('[data-testid="task-changes"]').trigger("click");
    expect(routerPush).toHaveBeenCalledWith({ name: "project-changes", params: { id: "site" } });
  });

  it("opens its status menu without locking the page underneath", async () => {
    const { wrapper } = await mountActions(task, pr("draft"));
    await wrapper.get('[data-testid="task-status"]').trigger("keydown", { key: "Enter" });
    await flushPromises();
    expect(new DOMWrapper(document.body).find('[data-testid="ready-for-review"]').exists()).toBe(true);
    // A modal menu sets these on <body>, restyling the whole workspace behind it.
    expect(document.body.style.pointerEvents).not.toBe("none");
    expect(document.body.style.overflow).not.toBe("hidden");
  });

  it("has no Changes button on the live site", async () => {
    const { wrapper } = await mountActions(null);
    expect(wrapper.find('[data-testid="task-changes"]').exists()).toBe(false);
  });

  it("on the live site offers only New task, which opens the shared new task dialog", async () => {
    const { wrapper } = await mountActions(null);
    expect(wrapper.find('[data-testid="task-actions"]').exists()).toBe(false);
    expect(newTaskOpen.value).toBe(false);
    await wrapper.get('[data-testid="header-new-task"]').trigger("click");
    expect(newTaskOpen.value).toBe(true);
    // The one dialog lives on the project page (so Mod+N reaches it from Reviews too); the header only opens it.
    expect(wrapper.find('[data-testid="new-change-dialog"]').exists()).toBe(false);
  });

  it("shows the New task key when hovering the New task button, and follows a changed key (F3.1, F3.3)", async () => {
    vi.stubGlobal("navigator", { platform: "MacIntel", userAgent: "" });
    const { wrapper } = await mountActions(null);
    const tip = () => wrapper.get('[data-testid="header-new-task"]').element.closest("[data-tooltip]") as HTMLElement;
    expect(tip().dataset.tooltip).toBe("New task");
    expect(tip().dataset.kbds).toBe("⌘N");
    setBinding("newTask", "Mod+Shift+K");
    await flushPromises();
    expect(tip().dataset.kbds).toBe("⇧⌘K");
    clearBinding("newTask");
    await flushPromises();
    expect(tip().dataset.kbds).toBe("");
  });

  it("writes the New task key the Ctrl way outside macOS (F3.1)", async () => {
    vi.stubGlobal("navigator", { platform: "Win32", userAgent: "" });
    const { wrapper } = await mountActions(null);
    expect((wrapper.get('[data-testid="header-new-task"]').element.closest("[data-tooltip]") as HTMLElement).dataset.kbds).toBe("Ctrl+N");
  });

  it("puts the actions in the header, and the links in the status menu", async () => {
    const { wrapper } = await mountActions(task, pr("draft", { previewUrl: "https://preview.example.com" }));
    expect(wrapper.get('[data-testid="task-status"]').text()).toContain("Preview shared");
    // Update preview comes first, then the status menu; Publish is not in the header itself.
    const share = wrapper.get('[data-testid="share-preview"]').element;
    const statusButton = wrapper.get('[data-testid="task-status"]').element;
    expect(share.compareDocumentPosition(statusButton) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(wrapper.find('[data-testid="publish-change"]').exists()).toBe(false);

    // The status is a button whose menu opens the deployed preview and the PR on GitHub.
    const open = vi.spyOn(window, "open").mockReturnValue(null);
    await wrapper.get('[data-testid="task-status"]').trigger("keydown", { key: "Enter" });
    await flushPromises();
    const body = new DOMWrapper(document.body);
    expect(body.get('[data-testid="preview-deploy-link"]').text()).toContain("Open deployed preview");
    expect(body.get('[data-testid="ready-for-review"]').text()).toContain("Send for review");
    expect(body.get('[data-testid="publish-change"]').text()).toContain("Publish");
    expect(wrapper.find('[data-testid="ready-for-review"]').exists()).toBe(false);
    await body.get('[data-testid="pr-link"]').trigger("click");
    expect(open).toHaveBeenCalledWith("https://github.com/acme/site/pull/1", "_blank", "noopener,noreferrer");
    open.mockRestore();
  });

  it("shows Draft and Share preview before the task is shared", async () => {
    const { wrapper } = await mountActions(task);
    expect(wrapper.get('[data-testid="task-status"]').text()).toContain("Draft");
    expect(wrapper.get('[data-testid="share-preview"]').text()).toContain("Share preview");
    expect(wrapper.get('[data-testid="task-status"]').attributes("data-state")).toBe("unshared");
  });

  it("suggests protecting main from the status menu, with a dot on the button", async () => {
    const { wrapper, store } = await mountActions(task, pr("draft"));
    expect(wrapper.find('[data-testid="task-status-hint"]').exists()).toBe(false);
    store.protectionHint = { settingsUrl: "https://github.com/acme/site/settings/branches", docsUrl: "/api/docs/branch-protection" } as never;
    await flushPromises();
    expect(wrapper.find('[data-testid="task-status-hint"]').exists()).toBe(true);
    await wrapper.get('[data-testid="task-status"]').trigger("keydown", { key: "Enter" });
    await flushPromises();
    const hint = new DOMWrapper(document.body).get('[data-testid="protection-hint"]');
    expect(hint.text()).toContain("Protect main so merges need review");
    wrapper.unmount();
  });

  // F8.4
  it("has no Back to draft while waiting for review", async () => {
    const { wrapper } = await mountActions(task, pr("open"));
    expect(wrapper.get('[data-testid="task-status"]').text()).toContain("Waiting for review");
    await wrapper.get('[data-testid="task-status"]').trigger("keydown", { key: "Enter" });
    await flushPromises();
    const body = new DOMWrapper(document.body);
    expect(body.find('[data-testid="convert-to-draft"]').exists()).toBe(false);
    expect(body.text()).not.toContain("Back to draft");
  });

  it("says the deployed preview is not ready instead of hiding it", async () => {
    const { wrapper } = await mountActions(task, pr("draft", { checks: "failing", previewUrl: null }));
    await wrapper.get('[data-testid="task-status"]').trigger("keydown", { key: "Enter" });
    await flushPromises();
    const pending = new DOMWrapper(document.body).get('[data-testid="preview-deploy-pending"]');
    expect(pending.text()).toContain("Deployed preview not ready");
    expect(pending.text()).toContain("The latest deploy failed");
  });

  it("disables New task with Downloading Git… while git downloads, and turns it on when git is ready (F3.2)", async () => {
    const { wrapper } = await mountActions(null);
    gitDownloading();
    await flushPromises();
    const button = () => wrapper.get('[data-testid="header-new-task"]');
    expect(button().attributes("disabled")).toBeDefined();
    expect(button().text()).toBe("Downloading Git…");

    emitGitReady(d.daemon);
    await flushPromises();
    expect(button().attributes("disabled")).toBeUndefined();
    expect(button().text()).toBe("New task");
  });

  it("disables Publish in the status menu with Downloading Git… while git downloads, until git is ready (F3.2)", async () => {
    const { wrapper } = await mountActions(task, pr("draft"));
    gitDownloading();
    await flushPromises();
    await wrapper.get('[data-testid="task-status"]').trigger("keydown", { key: "Enter" });
    await flushPromises();
    const item = () => new DOMWrapper(document.body).get('[data-testid="publish-change"]');
    expect(item().text()).toContain("Downloading Git…");
    expect(item().attributes("data-disabled")).toBeDefined();

    emitGitReady(d.daemon);
    await flushPromises();
    expect(item().text()).toContain("Publish");
    expect(item().text()).not.toContain("Downloading Git…");
    expect(item().attributes("data-disabled")).toBeUndefined();
  });

  it("publishes from the status menu", async () => {
    const { wrapper, store } = await mountActions(task, pr("draft"));
    const publish = vi.spyOn(store, "publish").mockResolvedValue(undefined as never);
    await wrapper.get('[data-testid="task-status"]').trigger("keydown", { key: "Enter" });
    await flushPromises();
    await new DOMWrapper(document.body).get('[data-testid="publish-change"]').trigger("click");
    expect(publish).toHaveBeenCalledWith("site", "content/pricing", undefined);
  });

  it("keeps checks out of the label and shows them in the menu", async () => {
    const { wrapper } = await mountActions(task, pr("open", { checks: "failing" }));
    expect(wrapper.get('[data-testid="task-status"]').text()).toContain("Waiting for review");
    expect(wrapper.get('[data-testid="task-status"]').text()).not.toContain("Checks");
    await wrapper.get('[data-testid="task-status"]').trigger("keydown", { key: "Enter" });
    await flushPromises();
    expect(new DOMWrapper(document.body).get('[data-testid="task-checks"]').text()).toBe("Checks failing");
  });
});

// Drafts instead of tasks: Send for review and Publish (F6.1–F6.5, F8.4; #572).
describe("TaskActions Send for review and Publish", () => {
  const body = () => new DOMWrapper(document.body);
  async function openMenu(wrapper: Awaited<ReturnType<typeof mountActions>>["wrapper"]) {
    await wrapper.get('[data-testid="task-status"]').trigger("keydown", { key: "Enter" });
    await flushPromises();
  }
  /** The pull request title sheet: its field, after the writer picked an action. */
  const titleInput = () => document.querySelector<HTMLInputElement>('[data-testid="pr-title-input"]');
  async function confirmTitle(title?: string) {
    const input = titleInput()!;
    if (title !== undefined) {
      input.value = title;
      input.dispatchEvent(new Event("input", { bubbles: true }));
      await flushPromises();
    }
    document.querySelector<HTMLButtonElement>('[data-testid="pr-title-submit"]')!.click();
    await flushPromises();
  }

  // F8.4
  it("reads Draft before sharing and Preview shared once a preview is shared", async () => {
    expect((await mountActions(task)).wrapper.get('[data-testid="task-status"]').text()).toContain("Draft");
    const shared = (await mountActions(task, pr("draft"))).wrapper.get('[data-testid="task-status"]').text();
    expect(shared).toContain("Preview shared");
  });

  // F6.1, F6.2
  it("Publish on a draft with no pull request asks for its title, prefilled with the draft's name", async () => {
    const { wrapper, store } = await mountActions(task);
    const publish = vi.spyOn(store, "publish").mockResolvedValue("published");
    await openMenu(wrapper);
    expect(body().get('[data-testid="publish-change"]').attributes("data-disabled")).toBeUndefined();
    await body().get('[data-testid="publish-change"]').trigger("click");
    await flushPromises();
    expect(publish).not.toHaveBeenCalled();
    expect(titleInput()?.value).toBe("Pricing refresh");
    await confirmTitle("New pricing");
    expect(publish).toHaveBeenCalledWith("site", "content/pricing", "New pricing");
  });

  // F6.1
  it("Send for review on a draft with no pull request asks for its title, then shares and asks for review", async () => {
    const { wrapper, store } = await mountActions(task);
    const share = vi.spyOn(store, "share").mockResolvedValue("https://github.com/acme/site/pull/1");
    const ready = vi.spyOn(store, "markReady").mockResolvedValue();
    await openMenu(wrapper);
    expect(body().get('[data-testid="ready-for-review"]').text()).toContain("Send for review");
    await body().get('[data-testid="ready-for-review"]').trigger("click");
    await flushPromises();
    expect(share).not.toHaveBeenCalled();
    expect(titleInput()?.value).toBe("Pricing refresh");
    await confirmTitle("New pricing");
    expect(share).toHaveBeenCalledWith("site", "content/pricing", "New pricing");
    expect(ready).toHaveBeenCalledWith("site", "content/pricing");
    // Asked for review only once the pull request exists.
    expect(share.mock.invocationCallOrder[0]).toBeLessThan(ready.mock.invocationCallOrder[0]!);
  });

  // F6.3
  it("Send for review on a shared preview asks for review without a title", async () => {
    const { wrapper, store } = await mountActions(task, pr("draft"));
    const ready = vi.spyOn(store, "markReady").mockResolvedValue();
    await openMenu(wrapper);
    await body().get('[data-testid="ready-for-review"]').trigger("click");
    await flushPromises();
    expect(titleInput()).toBeNull();
    expect(ready).toHaveBeenCalledWith("site", "content/pricing");
  });

  // F6.3
  it("on a protected main, Publish says Needs approval until the pull request is approved", async () => {
    for (const status of [null, pr("draft"), pr("open")]) {
      const { wrapper, store } = await mountActions(task, status);
      store.mainProtected = true;
      await openMenu(wrapper);
      const publish = vi.spyOn(store, "publish").mockResolvedValue("published");
      const item = body().get('[data-testid="publish-change"]');
      expect(item.text()).toContain("Needs approval");
      expect(item.attributes("data-disabled")).toBeDefined();
      await item.trigger("click");
      await flushPromises();
      expect(publish).not.toHaveBeenCalled();
      expect(titleInput()).toBeNull();
      wrapper.unmount();
      document.body.innerHTML = "";
    }
    const { wrapper, store } = await mountActions(task, pr("approved"));
    store.mainProtected = true;
    const publish = vi.spyOn(store, "publish").mockResolvedValue("published");
    await openMenu(wrapper);
    const item = body().get('[data-testid="publish-change"]');
    expect(item.attributes("data-disabled")).toBeUndefined();
    await item.trigger("click");
    expect(publish).toHaveBeenCalledWith("site", "content/pricing", undefined);
  });

  // F6.5
  it("when GitHub refuses the merge, shows its reason with a link to the pull request and keeps the draft", async () => {
    const refused = new ApiError("CONFLICT", "Couldn't publish. GitHub says: Required status check is failing.", 409, {
      reason: "merge_refused",
      details: [{ path: ["prUrl"], message: "https://github.com/acme/site/pull/7" }],
    });
    const cleanupChange = vi.fn();
    const { wrapper, store } = await mountActions(task, pr("draft"), {
      api: { publishChange: vi.fn(async () => { throw refused; }), cleanupChange, changeStatus: vi.fn(async () => pr("open")), changeHasEdits: vi.fn(async () => true) },
    });
    vi.mocked(toast.error).mockClear();
    await openMenu(wrapper);
    await body().get('[data-testid="publish-change"]').trigger("click");
    await flushPromises();
    expect(toast.error).toHaveBeenCalledTimes(1);
    const [message, options] = vi.mocked(toast.error).mock.calls[0]!;
    expect(message).toBe("Couldn't publish. GitHub says: Required status check is failing.");
    expect(options?.actions?.[0]?.label).toBe("View on GitHub");
    const open = vi.spyOn(window, "open").mockReturnValue(null);
    options!.actions![0]!.onClick();
    expect(open).toHaveBeenCalledWith("https://github.com/acme/site/pull/7", "_blank", "noopener,noreferrer");
    open.mockRestore();
    expect(cleanupChange).not.toHaveBeenCalled();
    expect(store.active?.branch).toBe("content/pricing");
    store.stopStatusPolling();
  });
});

// Connect to GitHub before sharing (docs/specs/2026-12-19-github-connect.md, F4).
describe("TaskActions before the site is on GitHub", () => {
  const needsUpload = () =>
    new ApiError("CONFLICT", "Your site isn't on GitHub yet.", 409, { reason: "needs_upload" });
  const dialog = (w: { find: (s: string) => DOMWrapper<Element> }) => w.find('[data-testid="connect-github-dialog"]');

  // F4.1, F4.3
  it("on a site with no repo, Share opens Connect to GitHub, and closing it shares nothing", async () => {
    const shareChange = vi.fn();
    const { wrapper } = await mountActions(task, null, { repo: null, api: { shareChange } });
    vi.mocked(toast.error).mockClear();
    expect(dialog(wrapper).exists()).toBe(false);
    await wrapper.get('[data-testid="share-preview"]').trigger("click");
    await flushPromises();
    expect(dialog(wrapper).exists(), "the Connect to GitHub dialog").toBe(true);
    expect(dialog(wrapper).attributes("data-open")).toBe("true");
    expect(dialog(wrapper).attributes("data-project")).toBe("site");
    expect(dialog(wrapper).attributes("data-retry-repo")).toBe("");
    expect(shareChange).not.toHaveBeenCalled();
    expect(toast.error).not.toHaveBeenCalled();

    // Done in the dialog closes it; sharing stays a separate click.
    await wrapper.get('[data-testid="connect-github-close"]').trigger("click");
    await flushPromises();
    expect(dialog(wrapper).exists()).toBe(false);
    expect(shareChange).not.toHaveBeenCalled();
  });

  // F4.2
  it("when Share finds the site never uploaded, opens Connect to GitHub at Retry for its repo, with no toast", async () => {
    const shareChange = vi.fn(async () => {
      throw needsUpload();
    });
    const { wrapper } = await mountActions(task, null, { api: { shareChange } });
    vi.mocked(toast.error).mockClear();
    await wrapper.get('[data-testid="share-preview"]').trigger("click");
    await flushPromises();
    expect(shareChange).toHaveBeenCalledTimes(1);
    expect(dialog(wrapper).exists(), "the Connect to GitHub dialog").toBe(true);
    expect(dialog(wrapper).attributes("data-open")).toBe("true");
    expect(dialog(wrapper).attributes("data-retry-repo")).toBe("acme/site");
    expect(toast.error).not.toHaveBeenCalled();
  });

  // F4.2
  it("when Publish finds the site never uploaded, opens Connect to GitHub at Retry for its repo, with no toast", async () => {
    const publishChange = vi.fn(async () => {
      throw needsUpload();
    });
    const { wrapper } = await mountActions(task, pr("draft"), { api: { publishChange } });
    vi.mocked(toast.error).mockClear();
    await wrapper.get('[data-testid="task-status"]').trigger("keydown", { key: "Enter" });
    await flushPromises();
    await new DOMWrapper(document.body).get('[data-testid="publish-change"]').trigger("click");
    await flushPromises();
    expect(publishChange).toHaveBeenCalledTimes(1);
    expect(dialog(wrapper).exists(), "the Connect to GitHub dialog").toBe(true);
    expect(dialog(wrapper).attributes("data-retry-repo")).toBe("acme/site");
    expect(toast.error).not.toHaveBeenCalled();
  });

  it("still shows other Share errors as a toast", async () => {
    const shareChange = vi.fn(async () => {
      throw new ApiError("GITHUB_ERR", "GitHub is down", 502);
    });
    const { wrapper } = await mountActions(task, null, { api: { shareChange } });
    vi.mocked(toast.error).mockClear();
    await wrapper.get('[data-testid="share-preview"]').trigger("click");
    await flushPromises();
    expect(toast.error).toHaveBeenCalledWith("GitHub is down");
    expect(dialog(wrapper).exists()).toBe(false);
  });
});

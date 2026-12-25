// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from "vitest";
import { DOMWrapper, enableAutoUnmount, flushPromises, mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import type { PrStatus } from "@/core/types";
import { createFakeDaemon } from "@/test/fakeDaemon";
import TaskActions from "./TaskActions.vue";
import { useChangesStore } from "./store";
import { emitGitReady, gitDownloading } from "@/test/managedGit";
import { ApiError } from "@/core/api";
import { toast } from "@/lib/toast";
import { useProjectsStore } from "@/modules/projects";

const routerPush = vi.hoisted(() => vi.fn());
vi.mock("vue-router", async (orig) => ({ ...(await orig<typeof import("vue-router")>()), useRouter: () => ({ push: routerPush }) }));
const DIFF = "diff --git a/a.md b/a.md\n--- a/a.md\n+++ b/a.md\n@@ -1 +1,2 @@\n-old\n+new\n+more\n";
const d = vi.hoisted(() => ({ daemon: null as unknown as import("@/test/fakeDaemon").FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => d.daemon }));
vi.mock("@/lib/toast", () => ({ toast: { error: vi.fn(), success: vi.fn(), info: vi.fn(), dismiss: vi.fn() } }));

afterEach(() => {
  document.body.innerHTML = "";
  vi.unstubAllGlobals();
});
// Before the body is emptied: a dialog still open would otherwise render into nothing.
enableAutoUnmount(afterEach);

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

/** Open the task's menu; its items are teleported to the body. */
async function openMenu(wrapper: Awaited<ReturnType<typeof mountActions>>["wrapper"]) {
  await wrapper.get('[data-testid="task-status"]').trigger("keydown", { key: "Enter" });
  await flushPromises();
  return new DOMWrapper(document.body);
}

describe("TaskActions", () => {
  it("shows the task's line counts beside Changes, which opens the Changes page", async () => {
    const { wrapper } = await mountActions(task, pr("open"));
    const body = await openMenu(wrapper);
    expect(body.get('[data-testid="task-changes-added"]').text()).toBe("+2");
    expect(body.get('[data-testid="task-changes-removed"]').text()).toBe("−1");
    await body.get('[data-testid="task-changes"]').trigger("click");
    expect(routerPush).toHaveBeenCalledWith({ name: "project-changes", params: { id: "site" } });
  });

  it("names the task on the button, and asks for the task list from Switch task", async () => {
    const { wrapper } = await mountActions(task, pr("open"));
    expect(wrapper.get('[data-testid="active-change"]').text()).toBe("Pricing refresh");
    expect(wrapper.get('[data-testid="working-on"]').text()).toBe("DRAFT");
    await (await openMenu(wrapper)).get('[data-testid="changes-menu"]').trigger("click");
    expect(wrapper.emitted("switchTask")).toHaveLength(1);
  });

  it("shows on the button whether the task could go live", async () => {
    const { wrapper, store } = await mountActions(task, pr("open", { mergeable: true, mergeableState: "clean" }));
    expect(wrapper.get('[data-testid="task-status-label"]').text()).toBe("Ready");
    expect(wrapper.get('[data-testid="task-status"]').attributes("aria-label")).toBe("Draft: Pricing refresh, Waiting for review, Ready to publish");
    store.status = null;
    await flushPromises();
    expect(wrapper.get('[data-testid="task-status-label"]').text()).toBe("Draft");
  });

  it("syncs with the live site from the menu, unless it is up to date or orso never syncs the task", async () => {
    const { wrapper, store } = await mountActions(task);
    const sync = () => new DOMWrapper(document.body).find('[data-testid="get-latest"]');
    const run = vi.spyOn(store, "getLatest").mockResolvedValue({ mainUpdated: false, updated: [], conflicts: [] } as never);
    store.syncNeeded = false;
    await openMenu(wrapper);
    expect(sync().text()).toBe("Up to date with live site");
    expect(sync().attributes("data-disabled")).toBeDefined();
    store.syncNeeded = true;
    await flushPromises();
    await sync().trigger("click");
    expect(run).toHaveBeenCalledWith("site");
    store.active = { branch: "feature/x", title: "Feature X" };
    await flushPromises();
    await openMenu(wrapper);
    expect(sync().exists()).toBe(false);
  });

  it("turns Share off once the task is up to date, or when there is nothing to share, and says why", async () => {
    const shared = await mountActions(task, pr("draft", { upToDate: true }));
    const share = async (w: typeof shared.wrapper) => (await openMenu(w)).get('[data-testid="share-preview"]');
    const done = await share(shared.wrapper);
    expect(done.text()).toBe("Preview is up to date");
    expect(done.attributes("data-disabled")).toBeDefined();
    shared.wrapper.unmount();
    const { wrapper, store } = await mountActions(task);
    store.hasEdits = false;
    const blocked = await share(wrapper);
    expect(blocked.text()).toContain("make an edit first");
    expect(blocked.attributes("data-disabled")).toBeDefined();
  });

  it("keeps its items in place when the status arrives while it is open", async () => {
    const { wrapper, store } = await mountActions(task);
    await openMenu(wrapper);
    const ids = () => [...document.body.querySelectorAll('[role="menuitem"]')].map((e) => e.getAttribute("data-testid"));
    const fixed = ["changes-menu", "share-preview", "task-changes", "get-latest", "publish-change"];
    expect(ids().slice(0, 5)).toEqual(fixed);
    store.status = pr("open", { checks: "failing", upToDate: true });
    store.syncNeeded = false;
    await flushPromises();
    expect(ids().slice(0, 5)).toEqual(fixed);
    expect(ids()).toContain("pr-link");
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

  it("shows nothing on the live site", async () => {
    const { wrapper } = await mountActions(null);
    expect(wrapper.find("button").exists()).toBe(false);
  });

  it("puts every action and link in the task's menu", async () => {
    const { wrapper } = await mountActions(task, pr("draft", { previewUrl: "https://preview.example.com" }));
    expect(wrapper.get('[data-testid="task-status"]').text()).toContain("Preview shared");
    expect(wrapper.find('[data-testid="publish-change"]').exists()).toBe(false);

    // The status is a button whose menu opens the deployed preview and the PR on GitHub.
    const open = vi.spyOn(window, "open").mockReturnValue(null);
    await wrapper.get('[data-testid="task-status"]').trigger("keydown", { key: "Enter" });
    await flushPromises();
    const body = new DOMWrapper(document.body);
    expect(body.get('[data-testid="share-preview"]').text()).toContain("Update preview");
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
    expect(wrapper.get('[data-testid="task-status"]').attributes("data-state")).toBe("unshared");
    expect((await openMenu(wrapper)).get('[data-testid="share-preview"]').text()).toContain("Share preview");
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
    const { wrapper, store } = await mountActions(task, pr("approved", { mergeable: true, mergeableState: "clean" }));
    store.mainProtected = true;
    await flushPromises();
    expect(wrapper.get('[data-testid="task-status-label"]').text()).toBe("Ready");
    const publish = vi.spyOn(store, "publish").mockResolvedValue("published");
    await openMenu(wrapper);
    const item = body().get('[data-testid="publish-change"]');
    expect(item.attributes("data-disabled")).toBeUndefined();
    await item.trigger("click");
    expect(publish).toHaveBeenCalledWith("site", "content/pricing", undefined);
  });

  // F6.3: GitHub can call it mergeable when main's rules ask for no review; the button must not contradict Publish.
  it("on a protected main, the button doesn't say Ready before the approval", async () => {
    const { wrapper, store } = await mountActions(task, pr("open", { mergeable: true, mergeableState: "clean" }));
    store.mainProtected = true;
    await flushPromises();
    expect(wrapper.get('[data-testid="task-status-label"]').text()).toBe("Waiting for review");
    expect(wrapper.get('[data-testid="task-status"]').attributes("aria-label")).not.toContain("Ready to publish");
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
    await (await openMenu(wrapper)).get('[data-testid="share-preview"]').trigger("click");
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
    await (await openMenu(wrapper)).get('[data-testid="share-preview"]').trigger("click");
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
    await (await openMenu(wrapper)).get('[data-testid="share-preview"]').trigger("click");
    await flushPromises();
    expect(toast.error).toHaveBeenCalledWith("GitHub is down");
    expect(dialog(wrapper).exists()).toBe(false);
  });
});

// Orso creates the GitHub repository, F4.3 (docs/specs/2026-12-25-create-github-repo.md).
describe("TaskActions on a draft that changes a workflow", () => {
  const FILE = ".github/workflows/deploy.yml";
  const OTHER = ".github/workflows/nightly.yml";
  /** The daemon's answers: refused until the call carries allowWorkflows (the last argument). */
  const refusedUntilAllowed = (answer: unknown) =>
    vi.fn(async (_project: string, _branch: string, _title?: string, allowWorkflows?: boolean) => {
      if (allowWorkflows) return answer;
      throw new ApiError("CONFLICT", "Workflow files changed.", 409, {
        reason: "workflow_changes",
        details: [{ path: ["workflow"], message: FILE }, { path: ["workflow"], message: OTHER }],
      });
    });
  const SHARED = { branch: "content/pricing", title: "Pricing refresh", prUrl: "https://github.com/acme/site/pull/1" };
  const body = () => new DOMWrapper(document.body);
  const dialog = () => body().find('[data-testid="workflow-changes"]');
  async function click(testid: string) {
    await body().get(`[data-testid="${testid}"]`).trigger("click");
    await flushPromises();
  }

  it("Share names the files and the secrets, and shares only once confirmed", async () => {
    const shareChange = refusedUntilAllowed(SHARED);
    const { wrapper, store } = await mountActions(task, null, { api: { shareChange } });
    vi.mocked(toast.error).mockClear();
    await openMenu(wrapper);
    await click("share-preview");
    expect(dialog().exists(), "the workflow dialog").toBe(true);
    expect(dialog().text()).toContain(FILE);
    expect(dialog().text()).toContain(OTHER);
    expect(dialog().text()).toContain("the repository's secrets");
    expect(shareChange.mock.calls).toEqual([["site", "content/pricing", undefined]]);

    await click("workflow-changes-confirm");
    expect(shareChange.mock.calls.slice(1)).toEqual([["site", "content/pricing", undefined, true]]);
    expect(store.prUrl).toBe(SHARED.prUrl);
    expect(dialog().exists()).toBe(false);
    expect(toast.error).not.toHaveBeenCalled();
    store.stopStatusPolling();
  });

  it("Publish asks too, and keeps the confirmed title", async () => {
    const publishChange = refusedUntilAllowed({ number: 1, url: SHARED.prUrl, state: "merged" });
    const cleanupChange = vi.fn(async () => ({ branch: "main", mainUpdated: true }));
    const { wrapper, store } = await mountActions(task, null, { api: { publishChange, cleanupChange } });
    vi.mocked(toast.error).mockClear();
    await openMenu(wrapper);
    await click("publish-change");
    await click("pr-title-submit");
    expect(dialog().exists(), "the workflow dialog").toBe(true);
    expect(dialog().text()).toContain(FILE);
    expect(dialog().text()).toContain(OTHER);
    expect(dialog().text()).toContain("the repository's secrets");
    expect(cleanupChange).not.toHaveBeenCalled();

    await click("workflow-changes-confirm");
    expect(publishChange.mock.calls).toEqual([
      ["site", "content/pricing", "Pricing refresh"],
      ["site", "content/pricing", "Pricing refresh", true],
    ]);
    expect(cleanupChange).toHaveBeenCalledTimes(1);
    expect(toast.error).not.toHaveBeenCalled();
    store.stopStatusPolling();
  });

  it.each([
    ["Share", "share-preview", "shareChange"],
    ["Publish", "publish-change", "publishChange"],
  ])("cancelling %s sends nothing, shows no error and offers it again", async (_name, item, method) => {
    const call = refusedUntilAllowed(SHARED);
    const { wrapper, store } = await mountActions(task, pr("draft"), { api: { [method]: call } });
    vi.mocked(toast.error).mockClear();
    await openMenu(wrapper);
    await click(item);
    expect(dialog().exists(), "the workflow dialog").toBe(true);
    await click("workflow-changes-cancel");
    expect(dialog().exists()).toBe(false);
    expect(call).toHaveBeenCalledTimes(1);
    expect(store.sharing || store.publishing).toBe(false);
    expect(toast.error).not.toHaveBeenCalled();
    // Publish keeps the menu open while it runs.
    if (!body().find(`[data-testid="${item}"]`).exists()) await openMenu(wrapper);
    await click(item);
    expect(dialog().exists(), "the workflow dialog, asked again").toBe(true);
  });

  it("Escape counts as Cancel", async () => {
    const shareChange = refusedUntilAllowed(SHARED);
    const { wrapper, store } = await mountActions(task, null, { api: { shareChange } });
    await openMenu(wrapper);
    await click("share-preview");
    expect(dialog().exists(), "the workflow dialog").toBe(true);
    await dialog().trigger("keydown", { key: "Escape" });
    await flushPromises();
    expect(dialog().exists()).toBe(false);
    expect(store.sharing).toBe(false);
    expect(shareChange).toHaveBeenCalledTimes(1);
  });

  it("confirming Send for review shares with the title, then asks for the review", async () => {
    const shareChange = refusedUntilAllowed(SHARED);
    const markChangeReady = vi.fn(async () => pr("open"));
    const { wrapper, store } = await mountActions(task, null, { api: { shareChange, markChangeReady } });
    await openMenu(wrapper);
    await click("ready-for-review");
    await click("pr-title-submit");
    expect(dialog().exists(), "the workflow dialog").toBe(true);
    expect(markChangeReady).not.toHaveBeenCalled();
    await click("workflow-changes-confirm");
    expect(shareChange.mock.calls.slice(1)).toEqual([["site", "content/pricing", "Pricing refresh", true]]);
    expect(markChangeReady).toHaveBeenCalledWith("site", "content/pricing");
    store.stopStatusPolling();
  });

  it("cancelling Send for review asks nobody for a review", async () => {
    const shareChange = refusedUntilAllowed(SHARED);
    const markChangeReady = vi.fn();
    const { wrapper } = await mountActions(task, null, { api: { shareChange, markChangeReady } });
    await openMenu(wrapper);
    await click("ready-for-review");
    await click("pr-title-submit");
    expect(dialog().exists(), "the workflow dialog").toBe(true);
    await click("workflow-changes-cancel");
    expect(shareChange).toHaveBeenCalledTimes(1);
    expect(markChangeReady).not.toHaveBeenCalled();
  });

  /** A Share whose refusal arrives only when `refuse` is called. */
  function slowRefusal() {
    let refuse!: () => void;
    const shareChange = vi.fn(
      (_project: string, _branch: string, _title?: string, _allowWorkflows?: boolean) =>
        new Promise((_resolve, reject) => {
          refuse = () =>
            reject(new ApiError("CONFLICT", "Workflow files changed.", 409, {
              reason: "workflow_changes",
              details: [{ path: ["workflow"], message: FILE }],
            }));
        }),
    );
    return { shareChange, refuse: () => refuse() };
  }

  it.each([
    ["another draft", async (_w: { setProps: (p: object) => Promise<void> }, store: ReturnType<typeof useChangesStore>) => {
      store.active = { branch: "content/other", title: "Other" };
    }],
    ["another project", async (w: { setProps: (p: object) => Promise<void> }) => w.setProps({ projectId: "other" })],
    ["a page without the task's menu", async (w: { unmount: () => void }) => w.unmount()],
  ] as [string, (w: never, store: ReturnType<typeof useChangesStore>) => Promise<void>][])(
    "asks nothing and says so when the writer moved to %s before the answer",
    async (_where, move) => {
      const { shareChange, refuse } = slowRefusal();
      const { wrapper, store } = await mountActions(task, null, { api: { shareChange } });
      vi.mocked(toast.error).mockClear();
      await openMenu(wrapper);
      await click("share-preview");
      await move(wrapper as never, store);
      await flushPromises();
      refuse();
      await flushPromises();
      expect(dialog().exists()).toBe(false);
      expect(toast.error).toHaveBeenCalledWith("Workflow files changed.");
      expect(store.sharing).toBe(false);
      expect(shareChange).toHaveBeenCalledTimes(1);
    },
  );

  it("a second question cancels the first, so neither action stays stuck", async () => {
    const shareChange = refusedUntilAllowed(SHARED);
    const publishChange = refusedUntilAllowed(null);
    const { store } = await mountActions(task, pr("draft"), { api: { shareChange, publishChange } });
    void store.publish("site", "content/pricing");
    void store.share("site", "content/pricing");
    await flushPromises();
    await click("workflow-changes-cancel");
    expect(dialog().exists()).toBe(false);
    expect([store.publishing, store.sharing]).toEqual([false, false]);
  });

  it("shows hidden characters in a file name", async () => {
    const shareChange = vi.fn(async () => {
      throw new ApiError("CONFLICT", "Workflow files changed.", 409, {
        reason: "workflow_changes",
        details: [{ path: ["workflow"], message: ".github/workflows/a\u202Elmy.yml" }],
      });
    });
    const { wrapper } = await mountActions(task, null, { api: { shareChange } });
    await openMenu(wrapper);
    await click("share-preview");
    expect(dialog().text()).toContain(".github/workflows/a\\u{202e}lmy.yml");
  });

  it("leaving the project while it asks counts as Cancel", async () => {
    const shareChange = refusedUntilAllowed(SHARED);
    const { wrapper, store } = await mountActions(task, null, { api: { shareChange } });
    await openMenu(wrapper);
    await click("share-preview");
    expect(dialog().exists(), "the workflow dialog").toBe(true);
    wrapper.unmount();
    await flushPromises();
    expect(store.sharing).toBe(false);
    expect(shareChange).toHaveBeenCalledTimes(1);
  });
});

// Orso creates the GitHub repository, F4.5 (docs/specs/2026-12-25-create-github-repo.md).
describe("TaskActions when GitHub refuses the draft's workflow file", () => {
  const MESSAGE = "orso needs your permission to upload this site's deploy workflow.";
  const URL = "https://github.com/apps/projectorso/installations/new";
  /** As the daemon answers: asks about the workflow first, then says GitHub refused it. */
  const refuse = (refusal = new ApiError("GIT_ERR", MESSAGE, 500, { reason: "workflow_not_allowed" })) =>
    vi.fn(async (_project: string, _branch: string, _title?: string, allowWorkflows?: boolean) => {
      if (allowWorkflows) throw refusal;
      throw new ApiError("CONFLICT", "Workflow files changed.", 409, {
        reason: "workflow_changes",
        details: [{ path: ["workflow"], message: ".github/workflows/deploy.yml" }],
      });
    });
  const status = (manageAccessUrl?: string) =>
    vi.fn(async () => ({ configured: true, deviceFlow: true, source: "oauth", user: { login: "ada", id: 1, name: null, avatarUrl: "" }, manageAccessUrl }));
  async function confirmWorkflows() {
    await new DOMWrapper(document.body).get('[data-testid="workflow-changes-confirm"]').trigger("click");
    await flushPromises();
  }
  /** Clicks `item` in the task's menu, confirms, and returns the one error toast it leaves. */
  async function clickFor(item: string, api: Record<string, unknown>) {
    const { wrapper, store } = await mountActions(task, pr("draft"), { api });
    vi.mocked(toast.error).mockClear();
    await (await openMenu(wrapper)).get(`[data-testid="${item}"]`).trigger("click");
    await flushPromises();
    await confirmWorkflows();
    expect(toast.error).toHaveBeenCalledTimes(1);
    // The writer can click it again once approved.
    expect([store.sharing, store.publishing]).toEqual([false, false]);
    return vi.mocked(toast.error).mock.calls[0]!;
  }

  it.each([
    ["Share", "share-preview", "shareChange"],
    ["Publish", "publish-change", "publishChange"],
  ])("%s asks for the permission, with Approve on GitHub", async (_, item, call) => {
    const [message, options] = await clickFor(item, { [call]: refuse(), githubStatus: status(URL) });
    expect(message).toBe(MESSAGE);
    // It stays until closed: approving happens on another page.
    expect(options).toMatchObject({ duration: 0, description: expect.stringContaining("then try again") });
    expect(options?.actions?.map((a) => a.label)).toEqual(["Approve on GitHub"]);
    const open = vi.spyOn(window, "open").mockReturnValue(null);
    options!.actions![0]!.onClick();
    expect(open).toHaveBeenCalledWith(URL, "_blank", "noopener,noreferrer");
    open.mockRestore();
  });

  it.each([
    ["Share", "share-preview", "shareChange"],
    ["Publish", "publish-change", "publishChange"],
  ])("%s says who to ask when there is no link to approve it", async (_, item, call) => {
    const [message, options] = await clickFor(item, { [call]: refuse(), githubStatus: status() });
    expect(message).toBe(MESSAGE);
    expect(options).toMatchObject({ description: expect.stringContaining("Ask whoever set up orso's GitHub access") });
    expect(options?.actions).toBeUndefined();
  });

  it.each([
    ["Share", "share-preview", "shareChange"],
    ["Publish", "publish-change", "publishChange"],
  ])("%s through gh or an OAuth App shows GitHub's words, with nothing to approve", async (_, item, call) => {
    const said = "GitHub says: refusing to allow an OAuth App to create or update workflow";
    const [message, options] = await clickFor(item, { [call]: refuse(new ApiError("GIT_ERR", said, 500)), githubStatus: status(URL) });
    expect(message).toBe(said);
    expect(options?.actions).toBeUndefined();
  });

  it.each([
    ["Share", "share-preview", "shareChange"],
    ["Publish", "publish-change", "publishChange"],
  ])("clicking %s again takes the explanation away, since it never closes itself", async (_, item, call) => {
    const [, options] = await clickFor(item, { [call]: refuse(), githubStatus: status(URL) });
    expect(options?.id).toEqual(expect.any(String));
    vi.mocked(toast.dismiss).mockClear();
    const body = new DOMWrapper(document.body);
    if (!body.find(`[data-testid="${item}"]`).exists()) {
      await body.get('[data-testid="task-status"]').trigger("keydown", { key: "Enter" });
      await flushPromises();
    }
    await body.get(`[data-testid="${item}"]`).trigger("click");
    await flushPromises();
    expect(toast.dismiss).toHaveBeenCalledWith(options!.id);
  });

  it("Send for review explains it too, and asks nobody for a review", async () => {
    const markChangeReady = vi.fn();
    const { wrapper } = await mountActions(task, null, { api: { shareChange: refuse(), githubStatus: status(URL), markChangeReady, changeHasEdits: vi.fn(async () => true) } });
    vi.mocked(toast.error).mockClear();
    await (await openMenu(wrapper)).get('[data-testid="ready-for-review"]').trigger("click");
    await flushPromises();
    await new DOMWrapper(document.body).get('[data-testid="pr-title-submit"]').trigger("click");
    await flushPromises();
    await confirmWorkflows();
    expect(vi.mocked(toast.error).mock.calls.map(([m, o]) => [m, o?.actions?.[0]?.label])).toEqual([[MESSAGE, "Approve on GitHub"]]);
    expect(markChangeReady).not.toHaveBeenCalled();
  });
});

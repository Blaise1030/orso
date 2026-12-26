// @vitest-environment happy-dom
import { describe, expect, it, vi } from "vitest";
import { flushPromises, mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import type { PrStatus } from "@/core/types";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";
import PublishButton from "./PublishButton.vue";
import { useChangesStore } from "./store";
import { emitGitReady, gitDownloading } from "@/test/managedGit";

const h = vi.hoisted(() => ({ toastError: vi.fn(), toastSuccess: vi.fn() }));
vi.mock("@/lib/toast", () => ({ toast: { error: h.toastError, success: h.toastSuccess, dismiss: vi.fn() } }));
const d = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => d.daemon }));

const open: PrStatus = {
  number: 1,
  url: "https://github.com/acme/site/pull/1",
  state: "open",
  checks: "none",
  previewUrl: null,
  mergeable: true,
  mergeableState: "clean",
  upToDate: true,
};
const merged: PrStatus = { ...open, state: "merged" };

function mountWith(opts: { status?: PrStatus | null; repo?: string | null } = {}) {
  d.daemon = createFakeDaemon();
  setActivePinia(createPinia());
  const store = useChangesStore();
  if (opts.status !== null) store.status = opts.status ?? open;
  store.active = { branch: "content/lw", title: "LW" };
  const repo = opts.repo === undefined ? "acme/site" : opts.repo;
  const wrapper = mount(PublishButton, {
    props: { projectId: "site", repo },
  });
  return { store, wrapper };
}

describe("PublishButton", () => {
  it("shows on a GitHub-backed active change that isn't live yet", () => {
    const { wrapper } = mountWith();
    expect(wrapper.get('[data-testid="publish-change"]').text()).toBe("Publish");
  });

  it("is disabled with Downloading Git… while git downloads, and turns on when git is ready (F3.2)", async () => {
    const { wrapper } = mountWith();
    gitDownloading();
    await flushPromises();
    const button = () => wrapper.get('[data-testid="publish-change"]');
    expect(button().text()).toBe("Downloading Git…");
    expect(button().attributes("disabled")).toBeDefined();

    emitGitReady(d.daemon);
    await flushPromises();
    expect(button().text()).toBe("Publish");
    expect(button().attributes("disabled")).toBeUndefined();
  });

  it("is hidden for template projects without a GitHub repo", () => {
    const { wrapper } = mountWith({ repo: null });
    expect(wrapper.find('[data-testid="publish-change"]').exists()).toBe(false);
  });

  it("is hidden once the change is live", () => {
    const { wrapper } = mountWith({ status: merged });
    expect(wrapper.find('[data-testid="publish-change"]').exists()).toBe(false);
  });

  it("publishes the active change without claiming it is live yet", async () => {
    const { store, wrapper } = mountWith();
    const publish = vi.spyOn(store, "publish").mockResolvedValue("published");
    await wrapper.get('[data-testid="publish-change"]').trigger("click");
    await flushPromises();
    expect(publish).toHaveBeenCalledWith("site", "content/lw", undefined);
    expect(h.toastSuccess).not.toHaveBeenCalled();
    expect(h.toastError).not.toHaveBeenCalled();
  });

  it("stays quiet when the publish opened a combine first", async () => {
    const { store, wrapper } = mountWith();
    vi.spyOn(store, "publish").mockResolvedValue("combining");
    await wrapper.get('[data-testid="publish-change"]').trigger("click");
    await flushPromises();
    expect(h.toastSuccess).not.toHaveBeenCalled();
    expect(h.toastError).not.toHaveBeenCalled();
  });

  it("is disabled when GitHub says the pull request cannot be merged", async () => {
    const { wrapper } = mountWith({
      status: { ...open, mergeable: false, mergeableState: "dirty" },
    });
    const button = wrapper.get('[data-testid="publish-change"]');
    expect(button.attributes("disabled")).toBeDefined();
    expect(button.attributes("title")).toBe("This draft can't be published yet.");
  });

  it("is disabled when branch protection blocks the merge", async () => {
    const { wrapper } = mountWith({
      status: { ...open, mergeable: true, mergeableState: "blocked" },
    });
    expect(wrapper.get('[data-testid="publish-change"]').attributes("disabled")).toBeDefined();
  });

  it("is disabled while a reviewer has sent the change back, even if GitHub says it can merge", async () => {
    const { wrapper } = mountWith({
      status: { ...open, state: "changes_requested", mergeable: true, mergeableState: "clean", sentBack: { reviewer: "Grace", comment: "Fix it" } },
    });
    const button = wrapper.get('[data-testid="publish-change"]');
    expect(button.attributes("disabled")).toBeDefined();
    expect(button.attributes("title")).toBe("A reviewer sent this draft back.");
  });

  it("is disabled once the pull request is closed", async () => {
    const { wrapper } = mountWith({ status: { ...open, state: "closed" } });
    const button = wrapper.get('[data-testid="publish-change"]');
    expect(button.attributes("disabled")).toBeDefined();
    expect(button.attributes("title")).toBe("This draft was closed without publishing.");
  });

  it("stays enabled for a draft, which Publish marks ready itself", async () => {
    const { wrapper } = mountWith({
      status: { ...open, state: "draft", mergeable: false, mergeableState: "draft" },
    });
    expect(wrapper.get('[data-testid="publish-change"]').attributes("disabled")).toBeUndefined();
  });

  it("stays enabled while GitHub has not worked out mergeability", async () => {
    const { wrapper } = mountWith({
      status: { ...open, mergeable: null, mergeableState: "unknown" },
    });
    const button = wrapper.get('[data-testid="publish-change"]');
    expect(button.attributes("disabled")).toBeUndefined();
    expect(button.attributes("title")).toBeUndefined();
  });

  it("shows the in-flight state while publishing", async () => {
    const { store, wrapper } = mountWith();
    store.publishing = true;
    await flushPromises();
    const button = wrapper.get('[data-testid="publish-change"]');
    expect(button.attributes("disabled")).toBeDefined();
    expect(button.text()).toBe("Publishing…");
  });

  it("toasts the failure message without the live copy", async () => {
    const { store, wrapper } = mountWith();
    vi.spyOn(store, "publish").mockRejectedValue(new Error("Ask an owner to add you to this site."));
    await wrapper.get('[data-testid="publish-change"]').trigger("click");
    await flushPromises();
    expect(h.toastError).toHaveBeenCalledWith("Ask an owner to add you to this site.");
    expect(h.toastSuccess).not.toHaveBeenCalled();
  });
});

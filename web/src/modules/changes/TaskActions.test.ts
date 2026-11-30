// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from "vitest";
import { DOMWrapper, flushPromises, mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import type { PrStatus } from "@/core/types";
import { createFakeDaemon } from "@/test/fakeDaemon";
import TaskActions from "./TaskActions.vue";
import { useChangesStore } from "./store";

vi.mock("@/core/daemon", () => ({
  useDaemon: () => createFakeDaemon({ listChanges: vi.fn(async () => []), getActiveChange: vi.fn(async () => null) }),
}));
vi.mock("@/lib/toast", () => ({ toast: { error: vi.fn(), success: vi.fn(), info: vi.fn() } }));

afterEach(() => {
  document.body.innerHTML = "";
});

function pr(state: PrStatus["state"], extra: Partial<PrStatus> = {}): PrStatus {
  return { state, checks: "none", url: "https://github.com/acme/site/pull/1", ...extra } as PrStatus;
}

async function mountActions(active: { branch: string; title: string } | null, status: PrStatus | null = null) {
  setActivePinia(createPinia());
  const store = useChangesStore();
  store.active = active;
  store.status = status;
  if (status) store.prUrl = status.url;
  const wrapper = mount(TaskActions, {
    props: { projectId: "site", repo: "acme/site" },
    attachTo: document.body,
    global: {
      stubs: {
        NewChangeDialog: { props: ["open"], template: '<div data-testid="new-change-dialog" :data-open="open" />' },
        // The header's TooltipProvider supplies tooltips in the app.
        UTooltip: { template: "<div><slot /></div>" },
      },
    },
  });
  await flushPromises();
  return { wrapper, store };
}

const task = { branch: "content/pricing", title: "Pricing refresh" };

describe("TaskActions", () => {
  it("on the live site offers only New task, which opens the new task dialog", async () => {
    const { wrapper } = await mountActions(null);
    expect(wrapper.find('[data-testid="task-actions"]').exists()).toBe(false);
    expect(wrapper.get('[data-testid="new-change-dialog"]').attributes("data-open")).toBe("false");
    await wrapper.get('[data-testid="header-new-task"]').trigger("click");
    expect(wrapper.get('[data-testid="new-change-dialog"]').attributes("data-open")).toBe("true");
  });

  it("puts the actions in the header, and the links in the status menu", async () => {
    const { wrapper } = await mountActions(task, pr("draft", { previewUrl: "https://preview.example.com" }));
    expect(wrapper.get('[data-testid="task-status"]').text()).toContain("Draft");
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
    expect(body.get('[data-testid="ready-for-review"]').text()).toContain("Ask for review");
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

  it("offers Back to draft in the status menu while waiting for review", async () => {
    const { wrapper, store } = await mountActions(task, pr("open"));
    const convert = vi.spyOn(store, "convertToDraft").mockResolvedValue(undefined as never);
    expect(wrapper.get('[data-testid="task-status"]').text()).toContain("Waiting for review");
    await wrapper.get('[data-testid="task-status"]').trigger("keydown", { key: "Enter" });
    await flushPromises();
    await new DOMWrapper(document.body).get('[data-testid="convert-to-draft"]').trigger("click");
    expect(convert).toHaveBeenCalledWith("site", "content/pricing");
  });

  it("says the deployed preview is not ready instead of hiding it", async () => {
    const { wrapper } = await mountActions(task, pr("draft", { checks: "failing", previewUrl: null }));
    await wrapper.get('[data-testid="task-status"]').trigger("keydown", { key: "Enter" });
    await flushPromises();
    const pending = new DOMWrapper(document.body).get('[data-testid="preview-deploy-pending"]');
    expect(pending.text()).toContain("Deployed preview not ready");
    expect(pending.text()).toContain("The latest deploy failed");
  });

  it("publishes from the status menu", async () => {
    const { wrapper, store } = await mountActions(task, pr("draft"));
    const publish = vi.spyOn(store, "publish").mockResolvedValue(undefined as never);
    await wrapper.get('[data-testid="task-status"]').trigger("keydown", { key: "Enter" });
    await flushPromises();
    await new DOMWrapper(document.body).get('[data-testid="publish-change"]').trigger("click");
    expect(publish).toHaveBeenCalledWith("site", "content/pricing");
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

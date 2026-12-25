// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from "vitest";
import { flushPromises, mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { createFakeDaemon } from "@/test/fakeDaemon";
import ChangePanel from "./ChangePanel.vue";
import { useChangesStore } from "./store";

vi.mock("@/core/daemon", () => ({
  useDaemon: () =>
    createFakeDaemon({
      listChanges: vi.fn(async () => ({ changes: [], defaultBranch: "main" })),
      getActiveChange: vi.fn(async () => null),
    }),
}));
vi.mock("@/lib/toast", () => ({ toast: { error: vi.fn(), success: vi.fn(), info: vi.fn() } }));

afterEach(() => {
  document.body.innerHTML = "";
});

async function mountPanel(active: { branch: string; title: string } | null) {
  setActivePinia(createPinia());
  const store = useChangesStore();
  store.active = active;
  store.load = vi.fn(async () => undefined);
  const wrapper = mount(ChangePanel, {
    props: { projectId: "site" },
    attachTo: document.body,
    global: {
      stubs: {
        ChangesBranchPicker: {
          props: ["projectId", "embedded", "split", "buttonClass", "open"],
          emits: ["update:open"],
          template: `<div data-testid="changes-branch-picker" :data-split="split ? 'true' : undefined">
            <button type="button" data-testid="changes-menu" @click="$emit('update:open', true)">Open</button>
            <slot name="aside" />
          </div>`,
        },
        GetLatestButton: { template: '<div data-testid="get-latest" />' },
        SharePreviewButton: { template: '<div data-testid="share-preview-panel" />' },
      },
    },
  });
  await flushPromises();
  return { wrapper, store };
}

async function openPanel(active: { branch: string; title: string }) {
  const mounted = await mountPanel(active);
  await mounted.wrapper.get('[data-testid="change-panel-trigger"]').trigger("click");
  await flushPromises();
  return mounted;
}

describe("ChangePanel", () => {
  it("labels the open panel as currently working on a change", async () => {
    const { wrapper } = await openPanel({ branch: "content/lw", title: "Landing rewrite" });
    const triggerLabel = wrapper.get('[data-testid="active-change"]');
    expect(triggerLabel.text()).toBe("Landing rewrite");
    expect(triggerLabel.classes()).toEqual(expect.arrayContaining(["text-xs", "truncate"]));
    expect(triggerLabel.classes()).not.toContain("sr-only");
    const panel = document.body.querySelector('[data-testid="change-panel"]');
    expect(panel?.textContent).toContain("You are currently working on");
    expect(panel?.textContent).not.toContain("This task");
    wrapper.unmount();
  });

  it("on the live site shows the segmented control and live-site button in place, with no popup", async () => {
    const { wrapper } = await mountPanel(null);
    expect(document.body.querySelector('[data-testid="change-panel-live"]')).toBeTruthy();
    expect(document.body.querySelector('[data-testid="change-panel-trigger"]')).toBeNull();
    expect(document.body.querySelector('[data-testid="change-panel"]')).toBeNull();
    const picker = document.body.querySelector('[data-testid="changes-branch-picker"]');
    expect(picker?.getAttribute("data-split")).toBe("true");
    expect(document.body.querySelector('[data-testid="share-preview-panel"]')).toBeTruthy();
    expect(document.body.querySelector('[data-testid="get-latest"]')).toBeNull();
    wrapper.unmount();
  });

  it("on a change keeps the branch picker with Get latest", async () => {
    const { wrapper } = await openPanel({ branch: "content/lw", title: "Landing rewrite" });
    const picker = document.body.querySelector('[data-testid="changes-branch-picker"]');
    expect(picker).toBeTruthy();
    expect(picker?.getAttribute("data-split")).toBeNull();
    expect(document.body.querySelector('[data-testid="get-latest"]')).toBeTruthy();
    wrapper.unmount();
  });

  it("swaps the panel into a full branch picker with a back button", async () => {
    const { wrapper } = await openPanel({ branch: "content/lw", title: "Landing rewrite" });
    expect(document.body.querySelector('[data-testid="share-preview-panel"]')).toBeTruthy();
    expect(document.body.querySelector('[data-testid="changes-back"]')).toBeNull();

    // The panel is a popover, so its content lives in the document body, not in the wrapper.
    (document.body.querySelector('[data-testid="changes-menu"]') as HTMLElement).click();
    await flushPromises();

    expect(document.body.querySelector('[data-testid="changes-back"]')).toBeTruthy();
    expect(document.body.querySelector('[data-testid="share-preview-panel"]')).toBeNull();
    expect(document.body.textContent).toContain("Switch draft");

    (document.body.querySelector('[data-testid="changes-back"]') as HTMLElement).click();
    await flushPromises();
    expect(document.body.querySelector('[data-testid="share-preview-panel"]')).toBeTruthy();
    expect(document.body.querySelector('[data-testid="changes-back"]')).toBeNull();
    wrapper.unmount();
  });
});

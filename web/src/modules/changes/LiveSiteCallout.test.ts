// @vitest-environment happy-dom
import { flushPromises, mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { describe, expect, it, vi } from "vitest";
import { createFakeDaemon } from "@/test/fakeDaemon";
import LiveSiteCallout from "./LiveSiteCallout.vue";
import { useChangesStore } from "./store";

vi.mock("@/core/daemon", () => ({ useDaemon: () => createFakeDaemon({}) }));

async function mountCallout(opts: { repo: string | null; active: boolean; loading?: boolean }) {
  setActivePinia(createPinia());
  const store = useChangesStore();
  store.projectId = "site";
  store.loading = opts.loading ?? false;
  store.active = opts.active ? ({ branch: "content/pricing", title: "Pricing" } as never) : null;
  const wrapper = mount(LiveSiteCallout, {
    props: { projectId: "site", repo: opts.repo },
    global: {
      stubs: { NewChangeDialog: { props: ["open"], template: '<div data-testid="new-change-dialog" :data-open="open" />' } },
    },
  });
  await flushPromises();
  return wrapper;
}

describe("LiveSiteCallout", () => {
  it("on a GitHub project's live site, says so and opens the new task dialog", async () => {
    const w = await mountCallout({ repo: "acme/site", active: false });
    expect(w.get('[data-testid="live-site-callout"]').text()).toContain("can't be edited directly");
    expect(w.get('[data-testid="new-change-dialog"]').attributes("data-open")).toBe("false");
    await w.get('[data-testid="live-site-create-task"]').trigger("click");
    expect(w.get('[data-testid="new-change-dialog"]').attributes("data-open")).toBe("true");
  });

  it("stays hidden on a task, while loading, and for local-only projects", async () => {
    expect((await mountCallout({ repo: "acme/site", active: true })).find('[data-testid="live-site-callout"]').exists()).toBe(false);
    expect((await mountCallout({ repo: "acme/site", active: false, loading: true })).find('[data-testid="live-site-callout"]').exists()).toBe(false);
    expect((await mountCallout({ repo: null, active: false })).find('[data-testid="live-site-callout"]').exists()).toBe(false);
  });
});

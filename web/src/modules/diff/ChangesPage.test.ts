// @vitest-environment happy-dom
import { describe, expect, it, vi } from "vitest";
import { flushPromises, mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { defineComponent, h } from "vue";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";

const hDaemon = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => hDaemon.daemon }));
vi.mock("@/modules/checkpoints/ChangedFilesTree.vue", () => ({
  __esModule: true,
  default: defineComponent({
    props: { files: { type: Array, required: true } },
    setup: (props) => () => h("ul", { "data-testid": "changed-tree" }, (props.files as { path: string; status: string }[]).map(f => h("li", { "data-status": f.status }, f.path))),
  }),
}));
vi.mock("@/modules/checkpoints/DiffView.vue", () => ({
  __esModule: true,
  default: defineComponent({ props: { diff: { type: Object, required: true } }, setup: () => () => h("pre", { "data-testid": "diff" }) }),
}));

import ChangesPage from "./ChangesPage.vue";

const DIFF = [
  "diff --git a/site/index.astro b/site/index.astro",
  "--- a/site/index.astro",
  "+++ b/site/index.astro",
  "@@ -1,2 +1,3 @@",
  " <h1>Hi</h1>",
  "-<p>old</p>",
  "+<p>new</p>",
  "+<p>more</p>",
  "diff --git a/site/new.md b/site/new.md",
  "new file mode 100644",
  "--- /dev/null",
  "+++ b/site/new.md",
  "@@ -0,0 +1 @@",
  "+fresh",
  "",
].join("\n");

async function mountPage(diff: string) {
  const branchDiff = vi.fn(async () => ({ base: "origin/main", branch: "content/x", diff }));
  hDaemon.daemon = createFakeDaemon({ branchDiff, listChanges: vi.fn(async () => []) });
  setActivePinia(createPinia());
  const w = mount(ChangesPage, { props: { projectId: "p" } });
  await flushPromises();
  return { w, branchDiff };
}

describe("ChangesPage", () => {
  it("lists what the task changes against the live site, with counts and diffs", async () => {
    const { w, branchDiff } = await mountPage(DIFF);
    expect(branchDiff).toHaveBeenCalledWith("p");
    expect(w.get("[data-testid='changes-summary']").text()).toBe("2 files changed from the live site");
    expect(w.text()).toContain("+3");
    expect(w.text()).toContain("−1");
    expect(w.findAll("[data-testid='changed-tree'] li").map(li => [li.text(), li.attributes("data-status")])).toEqual([
      ["site/index.astro", "modified"],
      ["site/new.md", "added"],
    ]);
    expect(w.findAll("[data-testid='diff']")).toHaveLength(2);
  });

  it("says so when nothing differs", async () => {
    const { w } = await mountPage("");
    expect(w.get("[data-testid='changes-empty']").text()).toContain("No changes from the live site");
  });
});

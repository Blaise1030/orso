// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from "vitest";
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
import { useChangesStore } from "./store";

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

/**
 * A controllable IntersectionObserver: `near` decides which observed elements start near the
 * viewport, and `reveal` brings one into range later, as scrolling would.
 */
function stubObserver(near: (el: Element) => boolean = () => true) {
  const observers: { cb: IntersectionObserverCallback; els: Element[]; self: IntersectionObserver; options?: IntersectionObserverInit }[] = [];
  class IO {
    cb: IntersectionObserverCallback;
    els: Element[] = [];
    constructor(cb: IntersectionObserverCallback, options?: IntersectionObserverInit) {
      this.cb = cb;
      observers.push({ cb, els: this.els, self: this as unknown as IntersectionObserver, options });
    }
    observe(el: Element) {
      this.els.push(el);
      this.cb([{ target: el, isIntersecting: near(el) } as IntersectionObserverEntry], this as unknown as IntersectionObserver);
    }
    unobserve(el: Element) {
      this.els.splice(this.els.indexOf(el), 1);
    }
    disconnect() {
      this.els.length = 0;
    }
  }
  vi.stubGlobal("IntersectionObserver", IO);
  return {
    observers,
    reveal(el: Element) {
      for (const o of observers) {
        const target = o.els.find((x) => x.contains(el));
        if (target) o.cb([{ target, isIntersecting: true } as IntersectionObserverEntry], o.self);
      }
    },
  };
}
afterEach(() => vi.unstubAllGlobals());

async function mountPage(diff: string) {
  const branchDiff = vi.fn(async () => ({ base: "origin/main", branch: "content/x", diff }));
  hDaemon.daemon = createFakeDaemon({ branchDiff, listChanges: vi.fn(async () => ({ changes: [], defaultBranch: "main" })) });
  setActivePinia(createPinia());
  const w = mount(ChangesPage, { props: { projectId: "p" } });
  await flushPromises();
  return { w, branchDiff };
}

describe("ChangesPage", () => {
  it("lists what the task changes against the live site, with counts and diffs", async () => {
    stubObserver();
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

  it("renders a file's diff only once its section comes near the screen", async () => {
    const io = stubObserver((el) => el.closest("[data-path]")?.getAttribute("data-path") === "site/index.astro");
    const { w } = await mountPage(DIFF);
    const sections = w.findAll("[data-testid='changes-file']");
    expect(sections.map((s) => s.findAll("[data-testid='diff']").length)).toEqual([1, 0]);
    // The file still names itself and keeps a height, so scrolling and the tree's jumps land close.
    const waiting = sections[1]!.get("[data-testid='changes-file-placeholder']");
    expect(waiting.text()).toContain("site/new.md");
    // Header 40px + one hunk separator 32px + one diff line at 20px.
    expect((waiting.element as HTMLElement).style.minHeight).toBe("92px");

    io.reveal(waiting.element);
    await flushPromises();
    expect(sections.map((s) => s.findAll("[data-testid='diff']").length)).toEqual([1, 1]);
    expect(w.find("[data-testid='changes-file-placeholder']").exists()).toBe(false);
  });

  it("counts a diff as near the screen within 800px of the diffs pane, not of the window", async () => {
    const io = stubObserver(() => false);
    const { w } = await mountPage(DIFF);
    const pane = w.get("[data-testid='changes-diffs-scroll']").element;
    expect(io.observers.length).toBeGreaterThan(0);
    // The diffs scroll inside their own pane, which clips them before the window sees them.
    for (const o of io.observers) expect(o.options).toMatchObject({ root: pane, rootMargin: "800px 0px" });
  });

  it("sizes each placeholder from its file's diff, so bigger diffs hold more room", async () => {
    stubObserver(() => false);
    const { w } = await mountPage(DIFF);
    const heights = w.findAll("[data-testid='changes-file-placeholder']").map((p) => (p.element as HTMLElement).style.minHeight);
    // index.astro: one hunk of four lines (40 + 32 + 4 × 20); new.md: one hunk of one line.
    expect(heights).toEqual(["152px", "92px"]);
  });

  it("fetches the diff again when the task's branch changes", async () => {
    stubObserver();
    const { branchDiff } = await mountPage(DIFF);
    expect(branchDiff).toHaveBeenCalledTimes(1);
    useChangesStore().active = { branch: "content/other", title: "Other" };
    await flushPromises();
    expect(branchDiff).toHaveBeenCalledTimes(2);
  });

  it("shows every diff where the browser cannot tell what is on screen", async () => {
    vi.stubGlobal("IntersectionObserver", undefined);
    const { w } = await mountPage(DIFF);
    expect(w.findAll("[data-testid='diff']")).toHaveLength(2);
  });

  it("says so when nothing differs", async () => {
    const { w } = await mountPage("");
    expect(w.get("[data-testid='changes-empty']").text()).toContain("No changes from the live site");
  });
});

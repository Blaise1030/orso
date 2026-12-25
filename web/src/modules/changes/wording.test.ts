// @vitest-environment happy-dom
// F8.1 (#574): nothing the changes module puts on screen says "task". Each case draws one state and
// names a line only that state shows, so an empty render can't pass.
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { DOMWrapper, enableAutoUnmount, flushPromises, mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { TooltipProvider } from "reka-ui";
import { h, type Component } from "vue";
import type { Change, ChangesUpdate, PrStatus } from "@/core/types";
import { toast } from "@/lib/toast";
import { createFakeDaemon } from "@/test/fakeDaemon";
import { readText } from "@/test/readText";
import ChangePanel from "./ChangePanel.vue";
import ChangesBranchPicker from "./ChangesBranchPicker.vue";
import ChangesPage from "./ChangesPage.vue";
import CleanupChangeButton from "./CleanupChangeButton.vue";
import ConfirmSwitchDialog from "./ConfirmSwitchDialog.vue";
import ConflictView from "./ConflictView.vue";
import DeleteChangeDialog from "./DeleteChangeDialog.vue";
import { report } from "./getLatest";
import GetLatestButton from "./GetLatestButton.vue";
import PrMenu from "./PrMenu.vue";
import ProtectionHint from "./ProtectionHint.vue";
import PrTitleSheet from "./PrTitleSheet.vue";
import RenameDraftDialog from "./RenameDraftDialog.vue";
import SharePreviewButton from "./SharePreviewButton.vue";
import { useChangesStore } from "./store";
import TaskActions from "./TaskActions.vue";
import WorkflowChangesDialog from "./WorkflowChangesDialog.vue";

const d = vi.hoisted(() => ({ daemon: null as unknown }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => d.daemon }));
vi.mock("vue-router", async (orig) => ({ ...(await orig<typeof import("vue-router")>()), useRouter: () => ({ push: vi.fn() }) }));
vi.mock("@/lib/toast", () => ({ toast: { error: vi.fn(), success: vi.fn(), info: vi.fn(), warning: vi.fn(), loading: vi.fn(), dismiss: vi.fn() } }));

const active: Change = { branch: "content/pricing", title: "Pricing refresh" };
const teammates: Change = { branch: "feature/hero", title: "Hero", prState: "open", remote: true };
const pr = (state: PrStatus["state"], extra: Partial<PrStatus> = {}): PrStatus => ({
  number: 7, url: "https://github.com/acme/site/pull/7", state, checks: "failing", previewUrl: "https://pr-7.site.test",
  mergeable: true, mergeableState: "clean", upToDate: false, ...extra,
});
const DIFF = "diff --git a/x.md b/x.md\n--- a/x.md\n+++ b/x.md\n@@ -1 +1 @@\n-old\n+new\n";
const session = {
  id: "s1", projectId: "site", branch: active.branch, tip: "a", incoming: "b", base: "c", choices: {},
  files: [{ path: "src/hero.mdx", binary: false, oursOid: "d", theirsOid: "e", baseOid: "f", patch: "--- a/x\n+++ b/x\n@@ -1 +1 @@\n-old\n+new\n" }],
};

let list: Change[];
let current: Change | null;
beforeEach(() => {
  vi.clearAllMocks();
  list = [];
  current = null;
  d.daemon = createFakeDaemon({
    listChanges: vi.fn(async () => ({ changes: list, defaultBranch: "main" })),
    activeChange: vi.fn(async () => current),
    branchDiff: vi.fn(async () => ({ base: "origin/main", branch: active.branch, diff: "" })),
    getConflict: vi.fn(async () => session),
    tree: vi.fn(async () => ({ entries: [] })),
  });
  setActivePinia(createPinia());
});
afterEach(() => { document.body.innerHTML = ""; });
enableAutoUnmount(afterEach);

const body = () => new DOMWrapper(document.body);
async function draw(component: Component, props: Record<string, unknown> = {}) {
  mount({ render: () => h(TooltipProvider, null, () => h(component, { projectId: "site", repo: "acme/site", ...props })) }, {
    attachTo: document.body,
    // A real tooltip draws its text only on hover; this one always has it, for readText.
    global: { stubs: { UTooltip: { props: ["text"], template: `<div :data-tooltip="text"><slot /></div>` } } },
  });
  await flushPromises();
}
async function open(testid: string) {
  await body().get(`[data-testid="${testid}"]`).trigger("keydown", { key: "Enter" });
  await flushPromises();
}
async function click(testid: string) {
  await body().get(`[data-testid="${testid}"]`).trigger("click");
  await flushPromises();
}
/** On a draft, with or without a pull request. */
function onDraft(status: PrStatus | null = null, hasEdits = true) {
  const store = useChangesStore();
  store.projectId = "site";
  store.active = current = active;
  list = [active];
  store.status = status;
  store.prUrl = status?.url ?? null;
  store.hasEdits = hasEdits;
  return store;
}
const protectionHint = { settingsUrl: "https://github.com/acme/site/settings", docsUrl: "https://docs.github.com" };

const states: [name: string, shows: string, draw: () => Promise<unknown>][] = [
  ["the switcher with no drafts", "No open ", async () => { await draw(ChangesBranchPicker); await click("changes-menu"); }],
  ["the switcher while GitHub is asked", "Checking GitHub", async () => {
    list = [active, teammates];
    await draw(ChangesBranchPicker); await click("changes-menu");
    useChangesStore().pullsState = "checking"; await flushPromises();
  }],
  ["the switcher when GitHub doesn't answer", "Try again", async () => {
    list = [active, teammates];
    await draw(ChangesBranchPicker); await click("changes-menu");
    useChangesStore().pullsState = "failed"; await flushPromises();
  }],
  ["the status menu with nothing to share", "Make an edit first", async () => { onDraft(null, false); await draw(TaskActions); await open("task-status"); }],
  ["the status menu ready to publish", "on the live site", async () => { onDraft(pr("approved")); await draw(TaskActions); await open("task-status"); }],
  ["the status menu with conflicts", "can't be published yet", async () => { onDraft(pr("open", { mergeable: false, mergeableState: "dirty" })); await draw(TaskActions); await open("task-status"); }],
  ["the status menu sent back", "Fix the price", async () => { onDraft(pr("changes_requested", { sentBack: { reviewer: "Grace", comment: "Fix the price" } })); await draw(TaskActions); await open("task-status"); }],
  ["the status menu of a closed pull request", "closed without publishing", async () => { onDraft(pr("closed")); await draw(TaskActions); await open("task-status"); }],
  ["the status menu with the protection hint", "Protect main", async () => { onDraft(pr("draft")).protectionHint = protectionHint; await draw(TaskActions); await open("task-status"); }],
  ["the change panel's picker", "Switch ", async () => { onDraft(); await draw(ChangePanel); await click("change-panel-trigger"); await click("changes-menu"); }],
  ["the share button with nothing to share", "share yet", async () => { onDraft(null, false); await draw(SharePreviewButton); }],
  ["the pull request menu", "Send for review", async () => { onDraft(pr("draft")); await draw(PrMenu, { variant: "secondary" }); await open("pr-menu"); }],
  ["the clean up button", "Clean up", async () => { onDraft(pr("merged")); await draw(CleanupChangeButton); }],
  ["the protection hint", "Branch settings", async () => { onDraft().protectionHint = protectionHint; await draw(ProtectionHint); }],
  ["the sync button", "ync", async () => { await draw(GetLatestButton); }],
  ["the Changes page with edits", "1 file changed", async () => {
    onDraft();
    Object.assign((d.daemon as { api: object }).api, { branchDiff: async () => ({ base: "origin/main", branch: active.branch, diff: DIFF }) });
    await draw(ChangesPage);
  }],
  ["the Changes page with nothing changed", "No changes from the live site", async () => { await draw(ChangesPage); }],
  ["the conflict page while stopping", "Yes, stop", async () => { await useChangesStore().openConflict("site", "s1"); await draw(ConflictView); await click("abandon-conflict"); }],
  ["the delete dialog", "Delete “Pricing refresh”?", async () => { onDraft(pr("open")); await draw(DeleteChangeDialog, { change: { ...active, prState: "open" } }); }],
  ["the rename dialog", "Draft name", async () => { await draw(RenameDraftDialog, { change: active }); }],
  ["the switch dialog", "Continue on", async () => {
    useChangesStore().pendingSwitch = { projectId: "site", branch: null, fromTitle: "Pricing refresh", toTitle: "Hero" };
    await draw(ConfirmSwitchDialog);
  }],
  ["the pull request title sheet", "Reviewers see this title", async () => { await draw(PrTitleSheet, { open: true, name: "Pricing refresh", action: "Publish" }); }],
  ["the workflow question", "changes what GitHub runs", async () => {
    onDraft().pendingWorkflows = { files: [".github/workflows/deploy.yml"], action: "Share preview", answer: () => {} };
    await draw(WorkflowChangesDialog);
  }],
];

it.each(states)("%s doesn't say task", async (_name, shows, render) => {
  await render();
  // The switcher's list redraws a moment after its data changes.
  await vi.waitFor(() => expect(readText()).toContain(shows));
  expect(readText()).not.toMatch(/task/i);
});

it("the toasts after a sync don't say task", () => {
  const result = (over: Partial<ChangesUpdate>): ChangesUpdate => ({ mainUpdated: true, mainDiverged: false, updated: [], conflicts: [], ...over });
  report(result({ updated: [active, teammates] }));
  report(result({ skipped: active }));
  report(result({ mainDiverged: true, updated: [active] }));
  const said = [toast.success, toast.info, toast.warning].map((t) => JSON.stringify(vi.mocked(t).mock.calls));
  expect(said[0]).toContain("Up to date");
  expect(said[1]).toContain("wasn't updated");
  expect(said[2]).toContain("left as is");
  expect(said.join()).not.toMatch(/task/i);
});

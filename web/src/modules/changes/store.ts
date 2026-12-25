import { defineStore } from "pinia";
import { computed, onScopeDispose, ref } from "vue";
import { until } from "@vueuse/core";
import { toast } from "@/lib/toast";
import { ApiError, GIT_WAITING } from "@/core/api";
import { useDaemon } from "@/core/daemon";
import type { Change, ChangeList, ChangesUpdate, ConflictCandidate, ConflictChoice, ConflictSession, DeployState, PrStatus, ProtectionHint, SyncChangedEvent } from "@/core/types";
import { errorMessage } from "@orso/utils";
import { useFilesStore } from "@/modules/files";
import { usePreviewStore } from "@/modules/preview";
import { useContentStore } from "@/modules/content";
import { useDesignStore } from "@/modules/design";
import { useSettingsStore } from "@/modules/settings";
import { useAgentProvidersStore, useChatStore } from "@/modules/chat";
import { useAssistantStore } from "@/modules/assistant";

const SYNC_UNAVAILABLE = "Your assistant isn't available.";
const SYNC_START_FAILED = "Couldn't start combining. Please try again.";
const SYNC_REQUEST_FAILED = "Something went wrong. Please try again.";

/** A switch held until the user confirms, because a chat turn is running. */
interface PendingSwitch {
  projectId: string;
  /** Null for a new draft, which has no branch yet. */
  branch: string | null;
  fromTitle: string;
  toTitle: string;
  /** A remote task: confirming fetches it first. */
  remote?: true;
}

/** How often the active change's PR status is re-read while it has a PR. */
export const STATUS_POLL_MS = 20_000;

/** How often, and for how long, a list missing GitHub's slow answers is asked for again. */
export const LIST_POLL_MS = 1_000;
export const LIST_RETRY_MS = 30_000;

/** How often a publish's deploy is re-read while it's still running. */
export const DEPLOY_POLL_MS = 5_000;

/** Stop watching a deploy after this long; it may still land, so say only that. */
export const DEPLOY_TIMEOUT_MS = 10 * 60_000;

const DEPLOY_WAITING = "Published. Waiting for the site to update…";
const DEPLOY_FAILED = "Published, but the site didn't update. Ask an owner to check it.";
const DEPLOY_NOT_SET_UP = "Published, but this site isn't connected to a host yet.";
const HOST_HELP_URL = "https://projectorso.cc/help/publish-to-cloudflare/";
const DEPLOY_SLOW = "Published. The site is taking longer than usual to update.";
const DEPLOY_UNVERIFIED = "Published. The site should update shortly.";
/** One toast for the deploy being watched, so a later publish updates it instead of stacking. */
const DEPLOY_TOAST_ID = "orso-deploy";
/** One toast for a failed conflict or sync action: a repeat replaces it, a later success or a branch switch closes it. */
const CONFLICT_TOAST_ID = "changes-conflict";
/** GitHub refused the draft's workflow file (workflowRefused.ts); stays until the next Share or Publish. */
export const WORKFLOW_REFUSED_TOAST_ID = "workflow-refused";

export const SQUASH_UNAVAILABLE =
  "This repository doesn't allow squash merging, so orso merged normally. Change it in the repository's settings or set mergeMethod in orso.json.";
/** Projects already told that squash merging is off, kept in this browser so the note shows once. */
export const SQUASH_NOTE_KEY = "orso.publish.squashNoted";

/** Tell the writer once per project that GitHub refused the squash and orso fell back to a merge commit. */
function noteSquashUnavailable(projectId: string) {
  let noted: string[] = [];
  try {
    const saved: unknown = JSON.parse(localStorage.getItem(SQUASH_NOTE_KEY) ?? "[]");
    if (Array.isArray(saved)) noted = saved.filter((id): id is string => typeof id === "string");
  } catch { /* unreadable storage: show the note */ }
  if (noted.includes(projectId)) return;
  toast.info(SQUASH_UNAVAILABLE);
  try { localStorage.setItem(SQUASH_NOTE_KEY, JSON.stringify([...noted, projectId])); } catch { /* blocked: it may show again */ }
}

/** A task orso started (`content/*`), as opposed to one picked up from another branch. */
export function isContentTask(branch: string): boolean {
  return branch.startsWith("content/");
}

/** What the daemon calls a draft started without a name, until its first save names it. */
const NEW_DRAFT = "New draft";

export const useChangesStore = defineStore("changes", () => {
  const daemon = useDaemon();

  const projectId = ref<string | null>(null);
  const active = ref<Change | null>(null);
  /**
   * Whether Sync with live site applies to where you are: on the live site or a `content/*`
   * task. A task picked up from another branch (e.g. `feature/x`) is never synced, deleted or
   * conflict-resolved by orso.
   */
  const syncsWithLive = computed(() => !active.value || isContentTask(active.value.branch));
  const items = ref<Change[]>([]);
  /**
   * The project's default branch, the live site: `main` unless the repo's `origin/HEAD` names
   * another (e.g. `master`). Read with the task list; `main` until then.
   */
  const defaultBranch = ref("main");
  /** The project's `main` is known to be protected: Publish waits for an approval (F6.3). */
  const mainProtected = ref(false);
  const prUrl = ref<string | null>(null);
  /** "Protect main" hint from the last share; null when hidden. */
  const protectionHint = ref<ProtectionHint | null>(null);
  const creating = ref(false);
  const sharing = ref(false);
  const markingReady = ref(false);
  const convertingToDraft = ref(false);
  const publishing = ref(false);
  const switching = ref(false);
  const updating = ref(false);
  const cleaningUp = ref(false);
  /** Branch of the change being deleted; null when none is. */
  const deleting = ref<string | null>(null);
  const listing = ref(false);
  /** Whether GitHub has told us about every task's PR: `checking` while a slow answer is awaited, `failed` once given up on. */
  const pullsState = ref<"answered" | "checking" | "failed">("answered");
  const loading = ref(false);
  const error = ref<string | null>(null);
  /** A switch paused for confirmation because a chat turn is running. */
  const pendingSwitch = ref<PendingSwitch | null>(null);
  /** Share or Publish paused: the workflow files the writer must allow first, and their answer. */
  const pendingWorkflows = ref<{ files: string[]; action: string; answer: (allow: boolean) => void } | null>(null);
  /** The draft on screen, as `project/branch`, while a dialog there can ask about its workflows. */
  const workflowDialogOn = ref<string | null>(null);
  /** Share failed with expired/missing auth — show a sign-in prompt. */
  const needsSignIn = ref(false);
  /** PR state / checks / preview URL of the active change; null without a PR. */
  const status = ref<PrStatus | null>(null);
  /**
   * Whether the active change differs from `main`. GitHub opens no pull request for a change
   * without edits, so sharing waits for one. Unknown counts as true, leaving sharing open.
   */
  const hasEdits = ref(true);
  /** The deploy a publish set off; null when none is being watched. */
  const deploy = ref<DeployState | null>(null);
  /** Production site URL while on `main`; null on a change or when unknown. */
  const liveUrl = ref<string | null>(null);
  /** Whether Get latest would change anything; null while unknown (the button stays enabled). */
  const syncNeeded = ref<boolean | null>(null);
  const conflictSessions = ref<ConflictSession[]>([]);
  const selectedConflictId = ref<string | null>(null);
  const currentConflict = ref<ConflictSession | null>(null);
  const candidate = ref<ConflictCandidate | null>(null);
  const conflictLoading = ref(false);
  const conflictError = ref<string | null>(null);
  /** The conflict session whose sync chat is open; null when there is none. */
  const syncSessionId = ref<string | null>(null);
  /** A plain sentence about why starting or stopping a combine failed. */
  const syncError = ref<string | null>(null);
  let pollTimer: ReturnType<typeof setTimeout> | null = null;
  /** Bumped by every stop/refresh: a refresh that finds it changed is stale and neither
   *  applies its result nor schedules a poll, so at most one timer ever exists. */
  let statusRun = 0;
  let deployTimer: ReturnType<typeof setTimeout> | null = null;
  /** Bumped by every stop/start: a poll that finds it changed is stale and stays quiet. */
  let deployRun = 0;

  function stopStatusPolling() {
    statusRun++;
    if (pollTimer !== null) clearTimeout(pollTimer);
    pollTimer = null;
  }

  /**
   * Re-read the active change's PR status, then poll again only while a PR exists.
   * Failures keep the last known status (GitHub may be briefly unreachable).
   */
  async function refreshStatus() {
    stopStatusPolling();
    const run = statusRun;
    const id = projectId.value;
    const branch = active.value?.branch;
    if (!id || !branch) {
      status.value = null;
      hasEdits.value = true;
      return;
    }
    void refreshEdits();
    try {
      const pr = await daemon.api.changeStatus(id, branch);
      if (run !== statusRun) return;
      status.value = pr;
      if (pr) prUrl.value = pr.url;
    } catch {
      if (run !== statusRun) return;
    }
    await refreshSync();
    if (run !== statusRun) return;
    if (status.value) {
      pollTimer = setTimeout(() => void refreshStatus(), STATUS_POLL_MS);
    }
  }

  /** Re-read whether the active change has edits; a failure leaves the last answer. */
  async function refreshEdits() {
    const id = projectId.value;
    const branch = active.value?.branch;
    if (!id || !branch) return;
    try {
      const edits = await daemon.api.changeHasEdits(id, branch);
      if (projectId.value === id && active.value?.branch === branch) hasEdits.value = edits;
    } catch {
      // Keep the last answer; sharing reports its own errors.
    }
  }

  /**
   * Re-read the production site URL while on `main`. Failures and change branches clear it
   * so the header link stays hidden rather than pointing at a stale preview.
   */
  async function refreshLiveUrl() {
    const id = projectId.value;
    if (!id || active.value) {
      liveUrl.value = null;
      return;
    }
    try {
      liveUrl.value = await daemon.api.liveSiteUrl(id);
    } catch {
      liveUrl.value = null;
    }
  }

  /**
   * Re-read whether Get latest would change anything. A failure leaves it unknown, so the
   * button stays enabled rather than being wrongly disabled.
   */
  async function refreshSync() {
    const id = projectId.value;
    if (!id) {
      syncNeeded.value = null;
      return;
    }
    try {
      const needed = await daemon.api.changesSyncNeeded(id);
      if (projectId.value === id) syncNeeded.value = needed;
    } catch {
      if (projectId.value === id) syncNeeded.value = null;
    }
  }

  /** Cancel any deploy watch in flight; a late answer from it stays quiet. */
  function stopDeployTracking() {
    deployRun++;
    if (deployTimer !== null) clearTimeout(deployTimer);
    deployTimer = null;
    deploy.value = null;
  }

  /**
   * Watch the deploy a publish set off, until it ships, fails, or takes too long. Its toast
   * is the only place the app claims "It's live": the merge itself proves nothing, since the
   * site is rebuilt after it. A publish that starts while one is being watched replaces it.
   */
  function trackDeploy(id: string, sha: string) {
    stopDeployTracking();
    const run = deployRun;
    const started = Date.now();
    deploy.value = "building";
    toast.loading(DEPLOY_WAITING, { id: DEPLOY_TOAST_ID });

    const poll = async () => {
      const status = await daemon.api.deployStatus(id, sha).catch(() => null);
      if (run !== deployRun) return;
      const state: DeployState = status?.state ?? "unknown";
      if (state === "live" || state === "failed") {
        deploy.value = state;
        if (state === "live") toast.success("It's live.", { id: DEPLOY_TOAST_ID });
        else toast.error(DEPLOY_FAILED, { id: DEPLOY_TOAST_ID });
        return;
      }
      if (state === "not_set_up") {
        deploy.value = state;
        toast.info(DEPLOY_NOT_SET_UP, {
          id: DEPLOY_TOAST_ID,
          duration: 0,
          actions: [{ label: "How to connect it", onClick: () => void window.open(HOST_HELP_URL, "_blank", "noopener,noreferrer") }],
        });
        return;
      }
      if (Date.now() - started >= DEPLOY_TIMEOUT_MS) {
        deploy.value = "unknown";
        toast.info(DEPLOY_SLOW, { id: DEPLOY_TOAST_ID });
        return;
      }
      deploy.value = state;
      deployTimer = setTimeout(() => void poll(), DEPLOY_POLL_MS);
    };
    deployTimer = setTimeout(() => void poll(), DEPLOY_POLL_MS);
  }

  /** Refresh every view after the working tree moved; `branch` when the project switched to it. */
  async function refreshTreeAndPreview(branch?: string) {
    // One failing refresh (content cannot be served until the preview is up) must not
    // block the others or the preview reload: each store surfaces its own error.
    await Promise.allSettled([
      useFilesStore().refresh(),
      branch ? useContentStore().refreshForBranch(branch) : undefined,
      branch ? useDesignStore().refreshForBranch(branch) : undefined,
      branch ? useSettingsStore().refreshForBranch(branch) : undefined,
    ]);
    usePreviewStore().reload();
  }

  async function load(id: string) {
    if (projectId.value !== id) {
      stopStatusPolling();
      // It stays until closed, and "this site" would now mean the wrong one.
      if (deploy.value === "not_set_up") toast.dismiss(DEPLOY_TOAST_ID);
      active.value = null;
      prUrl.value = null;
      status.value = null;
      liveUrl.value = null;
      syncNeeded.value = null;
      protectionHint.value = null;
      items.value = [];
      pullsState.value = "answered";
      defaultBranch.value = "main";
      mainProtected.value = false;
      error.value = null;
      needsSignIn.value = false;
      conflictSessions.value = [];
      selectedConflictId.value = null;
      currentConflict.value = null;
      candidate.value = null;
      syncSessionId.value = null;
      syncError.value = null;
    }
    projectId.value = id;
    loading.value = true;
    error.value = null;
    try {
      const change = await daemon.api.activeChange(id);
      if (projectId.value !== id) return;
      active.value = change;
      if (change.prUrl) prUrl.value = change.prUrl;
    } catch (e) {
      if (projectId.value !== id) return;
      active.value = null;
      prUrl.value = null;
      status.value = null;
      stopStatusPolling();
      if (e instanceof ApiError && e.code === "ENOENT") {
        error.value = null;
      } else {
        error.value = errorMessage(e);
      }
    } finally {
      if (projectId.value === id) loading.value = false;
    }
    if (projectId.value !== id) return;
    if (active.value) {
      liveUrl.value = null;
      await refreshStatus();
    } else {
      await Promise.all([refreshSync(), refreshLiveUrl()]);
    }
  }

  /** The live branch and its protection, from a list of the project's drafts. */
  function readListed(id: string, listed: ChangeList) {
    if (projectId.value !== id) return;
    if (listed.defaultBranch) defaultBranch.value = listed.defaultBranch;
    // Not told yet: keep what an earlier list said.
    if (!listed.prsPending || listed.mainProtected) mainProtected.value = listed.mainProtected === true;
  }

  /**
   * Reads the project's drafts, handing over each answer: at once with what is known, then again
   * until GitHub has told the rest. False when it hasn't after LIST_RETRY_MS, or `current` ended it.
   */
  async function readList(id: string, onList: (listed: ChangeList) => void, current: () => boolean): Promise<boolean> {
    const deadline = Date.now() + LIST_RETRY_MS;
    for (;;) {
      const listed = await daemon.api.listChanges(id);
      if (!current()) return false;
      onList(listed);
      if (!listed.prsPending) return true;
      if (Date.now() >= deadline) return false;
      await new Promise((resolve) => setTimeout(resolve, LIST_POLL_MS));
      if (!current()) return false;
    }
  }

  /** Rows GitHub hasn't answered for keep what the last list said about them. */
  function keepKnown(listed: Change[], known: Change[]): Change[] {
    const local = listed.map((c) => (c.prState ? c : { ...c, prState: known.find((k) => k.branch === c.branch)?.prState }));
    return [...local, ...known.filter((k) => k.remote && !listed.some((c) => c.branch === k.branch))];
  }

  /** Read the project's default branch (with the task list) without touching the list's busy or error state. */
  async function refreshDefaultBranch(id: string) {
    try {
      await readList(id, (listed) => readListed(id, listed), () => projectId.value === id);
    } catch {
      // Best effort: the live branch stays as it was (`main` by default) until the next list.
    }
  }

  let listTurn = 0;
  async function list(id: string) {
    const turn = ++listTurn;
    const current = () => turn === listTurn && projectId.value === id;
    projectId.value = id;
    listing.value = true;
    error.value = null;
    try {
      const answered = await readList(id, (listed) => {
        items.value = listed.prsPending ? keepKnown(listed.changes, items.value) : listed.changes;
        pullsState.value = listed.prsPending ? "checking" : "answered";
        readListed(id, listed);
      }, current);
      if (!answered && current()) pullsState.value = "failed";
    } catch (e) {
      if (!current()) return;
      items.value = [];
      pullsState.value = "answered";
      error.value = errorMessage(e);
      throw e;
    } finally {
      if (turn === listTurn) listing.value = false;
    }
  }

  /** A blank `title` lets the daemon name it "New draft". `description` says what the change is for; it becomes the body of its GitHub page. */
  async function create(id: string, title: string, description?: string): Promise<Change> {
    const trimmed = title.trim();
    creating.value = true;
    error.value = null;
    needsSignIn.value = false;
    const from = projectId.value;
    try {
      const change = description?.trim()
        ? await daemon.api.createChange(id, trimmed, description)
        : await daemon.api.createChange(id, trimmed);
      // The writer opened another project meanwhile: its state is not this draft's.
      if (projectId.value !== from && projectId.value !== id) return change;
      projectId.value = id;
      active.value = change;
      clearConflictNotice();
      prUrl.value = null;
      status.value = null;
      liveUrl.value = null;
      stopStatusPolling();
      protectionHint.value = null;
      void refreshEdits();
      await refreshTreeAndPreview(change.branch);
      return change;
    } catch (e) {
      error.value = errorMessage(e);
      throw e;
    } finally {
      creating.value = false;
    }
  }

  /** The draft being started in each project. */
  const drafting = new Map<string, Promise<Change>>();
  function draftOnce(id: string, start: () => Promise<Change>): Promise<Change> {
    const running = drafting.get(id);
    if (running) return running;
    const started = start().finally(() => { drafting.delete(id); });
    drafting.set(id, started);
    return started;
  }
  /**
   * A save the Live site refused: start a draft named `name` from GitHub's main and make it
   * current. A call while one is starting waits for it, and one on a draft does nothing, so
   * saves sent together start one draft. Returns the draft to save on.
   */
  function ensureDraft(name: string): Promise<Change> {
    if (active.value) return Promise.resolve(active.value);
    const id = projectId.value;
    if (!id) return Promise.reject(new Error("No project is open"));
    return draftOnce(id, () => create(id, name));
  }

  /**
   * Start an empty draft from GitHub's main (F3). Like a switch, it waits for the user's word while
   * a chat is running. A call while a draft is starting waits for that one; one during a switch,
   * delete or clean-up does nothing, as the switcher's rows are off then.
   */
  async function newDraft(): Promise<void> {
    const id = projectId.value;
    if (!id) throw new Error("No project is open");
    if (!useAssistantStore().gitReady) throw new Error(GIT_WAITING);
    if (switching.value || cleaningUp.value || deleting.value !== null) return;
    if (useChatStore().runningChatIds(id).length) {
      pendingSwitch.value = { projectId: id, branch: null, fromTitle: active.value?.title ?? "the live site", toTitle: "a new draft" };
      return;
    }
    await startNewDraft(id);
  }

  const startingIn = ref<string | null>(null);
  /** New draft is saving edits and starting here: the editors take no typing, which would follow into it. */
  const startingDraft = computed(() => startingIn.value !== null && startingIn.value === projectId.value);
  function startNewDraft(id: string): Promise<Change> {
    return draftOnce(id, async () => {
      startingIn.value = id;
      toast.info("Starting a new draft…");
      try {
        await saveTyped(id);
        return await create(id, "");
      } finally {
        if (startingIn.value === id) startingIn.value = null;
      }
    });
  }

  /** Save what is typed but not saved yet to the current draft (F3.2); throws when any of it can't be. */
  async function saveTyped(id: string) {
    if (!active.value) return;
    const content = useContentStore();
    const settings = useSettingsStore();
    const design = useDesignStore();
    // Unlike the other two, Content doesn't share a save already on its way.
    await until(() => content.saving || !!content.creation?.busy).toBe(false);
    if (content.projectId === id && content.untouched) content.discardCreate();
    const editors = [
      { name: "Content", typed: () => content.projectId === id && (content.dirty || content.creating), save: () => content.saveDraft(content.creating ? active.value?.branch : undefined) },
      { name: "Settings", typed: () => settings.projectId === id && settings.dirty, save: () => settings.save() },
      { name: "Design", typed: () => design.projectId === id && design.dirty, save: () => design.save() },
    ];
    for (const editor of editors) if (editor.typed()) await editor.save().catch(() => undefined);
    const left = editors.filter((editor) => editor.typed()).map((editor) => editor.name);
    if (left.length) throw new Error(`Couldn't save your edits in ${left.join(" and ")}, so no new draft was started. Save or discard them first.`);
  }

  /** Give a draft the writer's own name (F4.4); its branch keeps its name. */
  async function renameDraft(branch: string, name: string): Promise<void> {
    const id = projectId.value;
    if (!id) throw new Error("No project is open");
    const { title } = await daemon.api.renameChange(id, branch, name);
    if (projectId.value !== id) return;
    showName(branch, title);
    // A list on its way may have been read before the rename.
    if (listing.value) void list(id).catch(() => undefined);
  }
  /** Whether `branch` is a New draft nothing has named yet, as far as this window knows. */
  function isNewDraft(id: string, branch: string): boolean {
    // A save can land after its draft was left: the branch says enough then, and the daemon checks the name.
    if (projectId.value !== id || active.value?.branch !== branch) return /^content\/new-draft(-\d+)?$/.test(branch);
    return active.value.title === NEW_DRAFT;
  }
  /** `name` was just saved on `branch`: a New draft takes that name (F4.3). When that fails, the next save names it. */
  async function nameNewDraft(id: string, branch: string, name: string): Promise<void> {
    if (!isNewDraft(id, branch)) return;
    try {
      const { title } = await daemon.api.renameChange(id, branch, name, { ifNew: true });
      // The writer may have renamed it since.
      if (isNewDraft(id, branch) && projectId.value === id) showName(branch, title);
    } catch { /* it stays a New draft */ }
  }
  function showName(branch: string, title: string) {
    const named = (c: Change) => (c.branch === branch ? { ...c, title } : c);
    if (active.value) active.value = named(active.value);
    items.value = items.value.map(named);
  }

  async function switchTo(id: string, branch: string): Promise<Change | null> {
    const target = items.value.find((c) => c.branch === branch);
    const remote = target?.remote === true;
    // A chat turn is running for this project: hold the switch until the user confirms,
    // so the agent is never left mid-thought on the wrong draft.
    if (useChatStore().runningChatIds(id).length) {
      pendingSwitch.value = {
        projectId: id,
        branch,
        fromTitle: active.value?.title ?? "the live site",
        toTitle: target?.title ?? branch,
        ...(remote ? { remote: true as const } : {}),
      };
      return null;
    }
    return performSwitch(id, branch, remote);
  }

  /** `remote` picks up a task PR's branch that isn't local yet. */
  /** The writer left the branch a conflict was about: its error no longer applies. */
  function clearConflictNotice() {
    toast.dismiss(CONFLICT_TOAST_ID);
    syncError.value = null;
  }

  async function performSwitch(id: string, branch: string, remote = false): Promise<Change> {
    toast.info("Opening this draft…");
    // The old change's poll must not fire mid-switch.
    stopStatusPolling();
    switching.value = true;
    error.value = null;
    try {
      const change = remote
        ? await daemon.api.switchChange(id, branch, { remote: true })
        : await daemon.api.switchChange(id, branch);
      projectId.value = id;
      active.value = change;
      clearConflictNotice();
      prUrl.value = change.prUrl ?? null;
      status.value = null;
      liveUrl.value = null;
      protectionHint.value = null;
      await refreshTreeAndPreview(change.branch);
      await refreshStatus();
      return change;
    } catch (e) {
      error.value = errorMessage(e);
      throw e;
    } finally {
      switching.value = false;
    }
  }

  /** Continue the held switch: stop the chat run first, then switch. A failed stop aborts. */
  async function confirmSwitch(): Promise<Change> {
    const pending = pendingSwitch.value;
    if (!pending) throw new Error("Nothing to confirm");
    pendingSwitch.value = null;
    // Before the chat is stopped: edits that can't be saved leave it running.
    if (pending.branch === null) await saveTyped(pending.projectId);
    try {
      const chats = useChatStore();
      for (const runningId of chats.runningChatIds(pending.projectId)) {
        chats.setQueuePaused(pending.projectId, runningId, true);
        await daemon.api.stopChat(pending.projectId, runningId);
      }
    } catch (e) {
      error.value = errorMessage(e);
      throw e;
    }
    if (pending.branch === null) {
      await startNewDraft(pending.projectId);
      return active.value!;
    }
    return performSwitch(pending.projectId, pending.branch, pending.remote === true);
  }

  function cancelSwitch() {
    pendingSwitch.value = null;
  }

  /** Refresh every view after a Get latest. */
  async function applyUpdate(id: string, result: ChangesUpdate) {
    await refreshTreeAndPreview();
    // Branch tips (and so "last edited") moved; a failed list refresh is not an update failure.
    await Promise.all([load(id), list(id).catch(() => undefined)]);
    const first = result.conflicts.find((c) => result.conflictSessions?.[c.branch]);
    if (first) await startSyncChat(id, result.conflictSessions![first.branch]!);
  }

  /**
   * Open the chat that combines the conflict session with the latest site. The
   * chat is the whole surface now: its transcript carries progress and questions.
   */
  async function startSyncChat(id: string, sessionId: string) {
    // The assistant new chats start with: the first ready one in the user's order.
    const provider = useAgentProvidersStore().preferred;
    if (!provider) {
      syncError.value = SYNC_UNAVAILABLE;
      toast.error(SYNC_UNAVAILABLE, { id: CONFLICT_TOAST_ID });
      return;
    }
    syncError.value = null;
    try {
      const { chatId } = await daemon.api.startSyncChat(id, sessionId, provider);
      syncSessionId.value = sessionId;
      const chats = useChatStore();
      await chats.load(id);
      chats.setActive(id, chatId);
    } catch {
      // The daemon's own copy talks about git, so only our plain sentence is shown.
      syncError.value = SYNC_START_FAILED;
      toast.error(SYNC_START_FAILED, { id: CONFLICT_TOAST_ID });
    }
  }

  /**
   * End a sync chat, releasing the draft for manual choices. The session and chat come
   * from the chat's own summary when the caller has them; the remembered session is a
   * fallback for callers that do not.
   */
  async function endSyncChat(
    id: string,
    sessionId = syncSessionId.value,
    chatId = useChatStore().activeChatId(id),
  ) {
    if (!sessionId || !chatId) return;
    syncError.value = null;
    try {
      await daemon.api.endSyncChat(id, sessionId, chatId);
      if (syncSessionId.value === sessionId) syncSessionId.value = null;
      await useChatStore().load(id);
    } catch (e) {
      // Already ended elsewhere: there is nothing left to stop.
      if (e instanceof ApiError && e.status === 404) {
        if (syncSessionId.value === sessionId) syncSessionId.value = null;
        return;
      }
      syncError.value = SYNC_REQUEST_FAILED;
      toast.error(SYNC_REQUEST_FAILED, { id: CONFLICT_TOAST_ID });
    }
  }

  /** Leave the chat and pick each file by hand in the conflict view. */
  async function pickMyself(id: string, sessionId = syncSessionId.value) {
    if (!sessionId) return;
    try {
      await openConflict(id, sessionId);
    } catch {
      // The session may be gone (a combine can finish, or another tab ended it).
      // Never reject: the click gets one plain line instead of an unhandled error.
      toast.error(SYNC_REQUEST_FAILED, { id: CONFLICT_TOAST_ID });
    }
  }

  /** Ask the assistant to combine this draft again, opening a fresh chat. */
  async function combineAgain(id: string, sessionId = syncSessionId.value) {
    if (!sessionId) return;
    await startSyncChat(id, sessionId);
  }

  /** Follow the open sync chat; when it lands, refresh everything. The daemon pushes a shared
   *  change itself after its combine; publishing stays an explicit click. */
  async function onSyncChanged(id: string, event: SyncChangedEvent) {
    if (event.projectId !== id || event.conflictSessionId !== syncSessionId.value) return;
    await useChatStore().load(id);
    if (event.phase !== "combined") return;
    await refreshTreeAndPreview();
    await Promise.all([
      load(id),
      list(id).catch(() => undefined),
      daemon.api.listConflicts(id).then(
        (sessions) => (conflictSessions.value = sessions),
        () => undefined,
      ),
    ]);
    // Get latest can leave a combine per conflicting change, but only one runs at a time.
    const next = conflictSessions.value.find((s) => s.id !== event.conflictSessionId);
    if (next) await startSyncChat(id, next.id);
  }

  /** Re-read the active change (the agent may have started or switched one); refresh every
   *  view when it moved. */
  async function followActive(id: string) {
    const before = active.value?.branch;
    await load(id);
    if (projectId.value !== id || active.value?.branch === before) return;
    await Promise.all([refreshTreeAndPreview(active.value?.branch ?? defaultBranch.value), list(id).catch(() => undefined)]);
  }

  /** The daemon moved these drafts of `id`: re-read them, and the site's files when the open one moved. */
  async function draftsMoved(id: string, branches: string[]) {
    if (projectId.value !== id || !branches.length) return;
    await Promise.all([load(id), list(id).catch(() => undefined)]);
    if (projectId.value === id && active.value && branches.includes(active.value.branch)) await refreshTreeAndPreview();
  }

  /** Get latest: pull `main` and merge it into every open change, then refresh every view. */
  async function getLatest(id: string): Promise<ChangesUpdate> {
    updating.value = true;
    error.value = null;
    try {
      const result = await daemon.api.updateChanges(id);
      await applyUpdate(id, result);
      return result;
    } catch (e) {
      error.value = errorMessage(e);
      throw e;
    } finally {
      updating.value = false;
    }
  }

  async function loadConflicts(id: string) {
    conflictSessions.value = await daemon.api.listConflicts(id);
    const sessions = conflictSessions.value;
    const selected = sessions.find((s) => s.id === selectedConflictId.value);
    if (selected) {
      await openConflict(id, selected.id);
      return;
    }
    selectedConflictId.value = null;
    currentConflict.value = null;
    candidate.value = null;
    if (!sessions.length) return;
    // Only one combine can run per project; try the remembered session first, then the rest.
    const ordered = sessions
      .filter((s) => s.id === syncSessionId.value)
      .concat(sessions.filter((s) => s.id !== syncSessionId.value));
    for (const session of ordered) {
      try {
        const status = await daemon.api.syncChatStatus(id, session.id);
        syncSessionId.value = session.id;
        const chats = useChatStore();
        await chats.load(id);
        chats.setActive(id, status.chatId);
        return;
      } catch (e) {
        if (e instanceof ApiError && e.status === 404) continue;
        return;
      }
    }
  }

  async function openConflict(id: string, sessionId: string) {
    conflictLoading.value = true;
    conflictError.value = null;
    try {
      const session = await daemon.api.getConflict(id, sessionId);
      projectId.value = id;
      selectedConflictId.value = sessionId;
      currentConflict.value = session;
      candidate.value = session.candidate ?? null;
    } catch (e) {
      conflictError.value = errorMessage(e);
      throw e;
    } finally {
      conflictLoading.value = false;
    }
  }

  /**
   * A failed action (choosing a side, finishing, abandoning) is a toast: the view stays as it was
   * and the writer retries. Opening a conflict is a load, and keeps its inline `conflictError`.
   * A failure that lands after another project was opened is not theirs to see.
   */
  function failConflictAction(id: string, title: string, e: unknown) {
    if (projectId.value !== id) return;
    toast.error(title, { id: CONFLICT_TOAST_ID, description: errorMessage(e) });
  }

  async function chooseConflict(id: string, path: string, choice: ConflictChoice) {
    const session = currentConflict.value;
    if (!session) return;
    conflictError.value = null;
    try {
      candidate.value = await daemon.api.chooseConflict(id, session.id, path, choice);
      currentConflict.value = { ...session, choices: { ...session.choices, [path]: choice } };
      toast.dismiss(CONFLICT_TOAST_ID);
    } catch (e) {
      failConflictAction(id, "Couldn't save your choice", e);
      throw e;
    }
  }

  async function finishConflict(id: string) {
    const sessionId = selectedConflictId.value;
    if (!sessionId || !candidate.value?.complete) return;
    conflictError.value = null;
    let pushed: boolean;
    try {
      ({ pushed } = await daemon.api.finishConflict(id, sessionId));
    } catch (e) {
      failConflictAction(id, "Couldn't finish resolving", e);
      throw e;
    }
    toast.dismiss(CONFLICT_TOAST_ID);
    if (pushed) toast.success("Combined and shared.");
    selectedConflictId.value = null;
    currentConflict.value = null;
    candidate.value = null;
    // The finish worked: a reload that fails now is a load failure, not the finish failing.
    try {
      await refreshTreeAndPreview();
      await Promise.all([load(id), list(id).catch(() => undefined)]);
      await loadConflicts(id);
    } catch (e) {
      conflictError.value = errorMessage(e);
      throw e;
    }
    // A teammate pushed again first: the daemon opened the next combine, under the same id.
    if (!pushed && conflictSessions.value.some((s) => s.id === sessionId)) await startSyncChat(id, sessionId);
  }

  async function abandonConflict(id: string) {
    const sessionId = selectedConflictId.value;
    if (!sessionId) return;
    conflictError.value = null;
    try {
      await daemon.api.abandonConflict(id, sessionId);
    } catch (e) {
      failConflictAction(id, "Couldn't stop resolving", e);
      throw e;
    }
    toast.dismiss(CONFLICT_TOAST_ID);
    selectedConflictId.value = null;
    currentConflict.value = null;
    candidate.value = null;
    try {
      await loadConflicts(id);
    } catch (e) {
      conflictError.value = errorMessage(e);
      throw e;
    }
  }

  /**
   * Return to the live site (`main`). Open changes are kept; a change that is no longer
   * open (already on `main`) is cleaned up. No-op when already on the live site.
   */
  async function goLive(id: string): Promise<void> {
    const branch = active.value?.branch;
    if (!branch) return;
    const previous = items.value;
    try {
      await list(id);
    } catch {
      // Keep the last known open list when refresh fails.
      items.value = previous;
    }
    const stillOpen = items.value.some((c) => c.branch === branch);
    if (stillOpen) {
      switching.value = true;
      error.value = null;
      stopStatusPolling();
      try {
        await daemon.api.leaveChange(id);
        projectId.value = id;
        active.value = null;
        clearConflictNotice();
        prUrl.value = null;
        status.value = null;
        protectionHint.value = null;
        await refreshTreeAndPreview(defaultBranch.value);
        void refreshSync();
        void refreshLiveUrl();
      } catch (e) {
        error.value = errorMessage(e);
        void refreshStatus();
        throw e;
      } finally {
        switching.value = false;
      }
      return;
    }
    const { mainUpdated } = await cleanup(id, branch);
    if (!mainUpdated) {
      toast.warning(
        "Cleaned up, but main couldn't be updated from GitHub — it may be out of date",
      );
    }
  }

  /**
   * Delete a change for good: its open PR is closed and its branch deleted on GitHub and
   * locally. Deleting the active change lands on `main`.
   */
  async function deleteChange(id: string, branch: string): Promise<{ closedPr: number | null }> {
    const wasActive = active.value?.branch === branch;
    if (wasActive) stopStatusPolling();
    deleting.value = branch;
    error.value = null;
    try {
      const result = await daemon.api.deleteChange(id, branch);
      projectId.value = id;
      items.value = items.value.filter((c) => c.branch !== branch);
      if (wasActive) {
        active.value = null;
        prUrl.value = null;
        status.value = null;
        protectionHint.value = null;
        await refreshTreeAndPreview(defaultBranch.value);
        void refreshLiveUrl();
      }
      void refreshSync();
      return { closedPr: result.closedPr ?? null };
    } catch (e) {
      error.value = errorMessage(e);
      if (wasActive) void refreshStatus();
      throw e;
    } finally {
      deleting.value = null;
    }
  }

  /**
   * Clean up a merged change: back on updated `main`, the change gone from the list.
   * `mainUpdated` is false when GitHub couldn't be reached to update `main`.
   */
  async function cleanup(id: string, branch: string): Promise<{ mainUpdated: boolean }> {
    // The change's poll must not fire mid-cleanup.
    stopStatusPolling();
    cleaningUp.value = true;
    error.value = null;
    try {
      const result = await daemon.api.cleanupChange(id, branch);
      projectId.value = id;
      items.value = items.value.filter((c) => c.branch !== branch);
      if (active.value?.branch === branch) {
        stopStatusPolling();
        active.value = null;
        prUrl.value = null;
        status.value = null;
      }
      await refreshTreeAndPreview(defaultBranch.value);
      void refreshSync();
      void refreshLiveUrl();
      return { mainUpdated: result.mainUpdated !== false };
    } catch (e) {
      error.value = errorMessage(e);
      // Still on the change: keep its status fresh.
      void refreshStatus();
      throw e;
    } finally {
      cleaningUp.value = false;
    }
  }

  /**
   * Run `send`, and when the daemon says the draft changes workflow files, ask the writer and send
   * it again if they allow it. Null when they cancel: nothing was pushed. Off that draft by then,
   * there is nobody to ask, so the refusal is thrown.
   */
  async function askingAboutWorkflows<T>(draft: string, action: string, send: (...allow: [true?]) => Promise<T>): Promise<T | null> {
    toast.dismiss(WORKFLOW_REFUSED_TOAST_ID);
    try {
      return await send();
    } catch (e) {
      if (!(e instanceof ApiError) || e.reason !== "workflow_changes" || workflowDialogOn.value !== draft) throw e;
      const files = (e.details ?? []).map((d) => d.message);
      const allowed = await new Promise<boolean>((resolve) => {
        pendingWorkflows.value?.answer(false); // one question at a time: the newer one wins
        pendingWorkflows.value = {
          files,
          action,
          answer: (allow) => {
            pendingWorkflows.value = null;
            resolve(allow);
          },
        };
      });
      return allowed ? await send(true) : null;
    }
  }

  /** The pull request's address; null when a combine comes first or the writer cancelled. */
  async function share(id: string, branch: string, title?: string): Promise<string | null> {
    sharing.value = true;
    error.value = null;
    needsSignIn.value = false;
    protectionHint.value = null;
    try {
      const result = await askingAboutWorkflows(`${id}/${branch}`, "Send to GitHub", (...allow) => daemon.api.shareChange(id, branch, title, ...allow));
      if (!result) return null;
      projectId.value = id;
      if (result.conflict) {
        await startSyncChat(id, result.conflict.sessionId);
        return null;
      }
      prUrl.value = result.prUrl;
      protectionHint.value = result.protectionHint ?? null;
      if (active.value?.branch === branch) {
        active.value = { ...active.value, title: result.title, prUrl: result.prUrl ?? undefined };
        await refreshStatus();
      }
      void refreshSync();
      return result.prUrl;
    } catch (e) {
      if (e instanceof ApiError && e.needsGithubSignIn) {
        needsSignIn.value = true;
        error.value = null;
      } else {
        error.value = errorMessage(e);
      }
      throw e;
    } finally {
      sharing.value = false;
    }
  }

  /** Hide the "protect main" hint for this project from now on (persisted by the daemon). */
  async function dismissProtectionHint(id: string) {
    await daemon.api.dismissProtectionHint(id);
    protectionHint.value = null;
  }

  // Toast "Updating tools…" only when the installing project is the one the writer has open,
  // and remember the install: the switch-time refresh ran before the preview could serve
  // content, so content (like the preview) must refresh once the install is done.
  let installPending = false;
  const offDepsInstalling = daemon.on("preview.deps_installing", (e) => {
    if (e.projectId !== projectId.value) return;
    installPending = true;
    toast.info("Updating tools for this draft…");
  });
  const offDevserverStatus = daemon.on("devserver.status", (e) => {
    if (e.projectId !== projectId.value || e.state !== "ready" || !installPending) return;
    installPending = false;
    void refreshTreeAndPreview(active.value?.branch ?? defaultBranch.value);
  });
  // A save (or an agent's turn) committed to the change: it may have its first edit now.
  const offCheckpoint = daemon.on("checkpoint.created", (e) => {
    if (e.projectId === projectId.value && active.value) void refreshEdits();
  });
  // A turn that saved edits on a New draft had the daemon name it.
  const offChatTurn = daemon.on("chat.turn", (e) => {
    const branch = active.value?.branch;
    if (e.projectId !== projectId.value || !branch || !isNewDraft(e.projectId, branch)) return;
    void daemon.api.activeChange(e.projectId).then((c) => {
      if (projectId.value === e.projectId && c.branch === branch && isNewDraft(e.projectId, branch)) showName(branch, c.title);
    }).catch(() => undefined);
  });
  onScopeDispose(() => {
    offChatTurn();
    offDepsInstalling();
    offDevserverStatus();
    offCheckpoint();
  });

  /**
   * Mark the change's draft PR ready for review and show the status it returns. No immediate
   * re-read: GitHub's REST view can lag the GraphQL write and still say draft. Polling resumes
   * after the usual interval.
   */
  async function markReady(id: string, branch: string): Promise<void> {
    markingReady.value = true;
    needsSignIn.value = false;
    try {
      const pr = await daemon.api.markChangeReady(id, branch);
      if (projectId.value === id && active.value?.branch === branch) {
        stopStatusPolling();
        status.value = pr;
        if (pr) {
          prUrl.value = pr.url;
          pollTimer = setTimeout(() => void refreshStatus(), STATUS_POLL_MS);
        }
      }
    } catch (e) {
      if (e instanceof ApiError && e.needsGithubSignIn) {
        needsSignIn.value = true;
      }
      throw e;
    } finally {
      markingReady.value = false;
    }
  }

  /**
   * Put a change waiting for a greenlight back to draft and show the status it returns. No
   * immediate re-read: GitHub's REST view can lag the GraphQL write and still say open.
   */
  async function convertToDraft(id: string, branch: string): Promise<void> {
    convertingToDraft.value = true;
    needsSignIn.value = false;
    try {
      const pr = await daemon.api.convertChangeToDraft(id, branch);
      if (projectId.value === id && active.value?.branch === branch) {
        stopStatusPolling();
        status.value = pr;
        if (pr) {
          prUrl.value = pr.url;
          pollTimer = setTimeout(() => void refreshStatus(), STATUS_POLL_MS);
        }
      }
    } catch (e) {
      if (e instanceof ApiError && e.needsGithubSignIn) {
        needsSignIn.value = true;
      }
      throw e;
    } finally {
      convertingToDraft.value = false;
    }
  }

  /**
   * Publish the change: push it, share it (opening a pull request if it has none), mark it
   * ready, merge it on GitHub, then clean up onto updated `main`. Clean up stays available when
   * the merge happened outside orso, or when this post-publish cleanup fails.
   *
   * Returns `combining` when someone else moved the change first: the combine dialog opens.
   * Finishing it pushes the change but never publishes it; Publish is offered again.
   * `cancelled`: the writer didn't allow its workflow changes.
   */
  async function publish(id: string, branch: string, title?: string): Promise<"published" | "combining" | "cancelled"> {
    publishing.value = true;
    needsSignIn.value = false;
    try {
      const sent = await askingAboutWorkflows(`${id}/${branch}`, "Publish", async (...allow) => ({ result: await daemon.api.publishChange(id, branch, title, ...allow) }));
      if (!sent) return "cancelled";
      const { result } = sent;
      projectId.value = id;
      if (result && "conflict" in result) {
        await startSyncChat(id, result.conflict.sessionId);
        return "combining";
      }
      // The merge itself is done: say so even if the cleanup after it fails.
      if (result?.squashUnavailable) noteSquashUnavailable(id);
      const { mainUpdated } = await cleanup(id, branch);
      if (!mainUpdated) {
        toast.warning(
          "Cleaned up, but main couldn't be updated from GitHub — it may be out of date",
        );
      }
      // The merge is done; the site is rebuilt after it. Claim "live" only once it shipped.
      const sha = result?.mergeSha;
      if (sha) trackDeploy(id, sha);
      else toast.info(DEPLOY_UNVERIFIED);
      return "published";
    } catch (e) {
      if (e instanceof ApiError && e.needsGithubSignIn) {
        needsSignIn.value = true;
      }
      throw e;
    } finally {
      publishing.value = false;
    }
  }

  return {
    projectId,
    active,
    syncsWithLive,
    items,
    defaultBranch,
    mainProtected,
    prUrl,
    protectionHint,
    creating,
    startingDraft,
    sharing,
    markingReady,
    convertingToDraft,
    hasEdits,
    publishing,
    switching,
    updating,
    cleaningUp,
    deleting,
    listing,
    pullsState,
    loading,
    error,
    pendingSwitch,
    pendingWorkflows,
    workflowDialogOn,
    needsSignIn,
    status,
    deploy,
    liveUrl,
    syncNeeded,
    conflictSessions,
    selectedConflictId,
    currentConflict,
    candidate,
    conflictLoading,
    conflictError,
    syncSessionId,
    syncError,
    load,
    list,
    refreshDefaultBranch,
    create,
    ensureDraft,
    newDraft,
    renameDraft,
    nameNewDraft,
    switchTo,
    confirmSwitch,
    cancelSwitch,
    getLatest,
    applyUpdate,
    draftsMoved,
    followActive,
    loadConflicts,
    openConflict,
    chooseConflict,
    finishConflict,
    abandonConflict,
    startSyncChat,
    endSyncChat,
    pickMyself,
    combineAgain,
    onSyncChanged,
    share,
    goLive,
    cleanup,
    deleteChange,
    markReady,
    convertToDraft,
    publish,
    refreshStatus,
    stopStatusPolling,
    stopDeployTracking,
    dismissProtectionHint,
  };
});

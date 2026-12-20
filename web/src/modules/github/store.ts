import { defineStore } from "pinia";
import { onScopeDispose, ref } from "vue";
import { ApiError } from "@/core/api";
import { useDaemon } from "@/core/daemon";
import type { DeviceStart, GithubRepo, GithubStatus, GithubUser, SetupStatus } from "@/core/types";
import { errorMessage } from "@orso/utils";
import { markRan } from "@/app/freshSetup";
import { GH_COMMANDS } from "./guide";

export const useGithubStore = defineStore("github", () => {
  const daemon = useDaemon();
  const configured = ref(false);
  const deviceFlow = ref(false);
  const source = ref<GithubStatus["source"]>(null);
  const user = ref<GithubUser | null>(null);
  /** Where to choose the repositories orso's app can use; null when there is no such link. */
  const manageAccessUrl = ref<string | null>(null);
  /** Why the person was signed out, from the daemon; null when there is nothing to say. */
  const notice = ref<GithubStatus["notice"] | null>(null);
  /** Cached `GET /api/setup/status` for the GitHub settings page. */
  const setup = ref<SetupStatus | null>(null);
  /** True after a failed `loadSetup`; cleared on the next successful fetch. */
  const setupError = ref(false);
  /** The code being shown while the user approves it on github.com. */
  const device = ref<DeviceStart | null>(null);
  const error = ref<string | null>(null);
  const repos = ref<GithubRepo[]>([]);
  const reposLoading = ref(false);
  let timer: ReturnType<typeof setTimeout> | null = null;
  /** Bumped on every cancel/sign-in so results from superseded flows are ignored. */
  let flow = 0;
  /** Bumped when a sign-in finishes, so an older status answer can't undo it. */
  let signIns = 0;
  onScopeDispose(stopTimer);

  async function load() {
    const before = signIns;
    const s = await daemon.api.githubStatus();
    configured.value = s.configured;
    deviceFlow.value = s.deviceFlow;
    if (before !== signIns) return; // a sign-in finished while this was in flight
    source.value = s.source;
    user.value = s.user;
    manageAccessUrl.value = s.manageAccessUrl ?? null;
    notice.value = s.notice ?? null;
  }

  /** Fetch setup prerequisites and the GitHub account; keeps the last good setup on failure. */
  async function loadSetup() {
    try {
      const [next] = await Promise.all([
        daemon.api.setupStatus(),
        load().catch(() => {
          // Without GitHub status the account row keeps the manual sign-in hint.
        }),
      ]);
      setup.value = next;
      setupError.value = false;
    } catch {
      setupError.value = true;
    }
  }

  function stopTimer() {
    if (timer) clearTimeout(timer);
    timer = null;
  }

  function schedule(id: number, seconds: number) {
    stopTimer();
    if (id !== flow) return;
    timer = setTimeout(() => void poll(id, seconds), seconds * 1000);
  }

  async function signIn() {
    cancel();
    const id = flow;
    try {
      const start = await daemon.api.githubDeviceStart();
      if (id !== flow) return;
      device.value = start;
      schedule(id, start.interval);
    } catch (e) {
      if (id === flow) error.value = errorMessage(e);
    }
  }

  /** The device-flow poll answer has no repository-access link; read just that from the status. */
  async function loadManageAccessUrl() {
    try {
      const url = (await daemon.api.githubStatus()).manageAccessUrl ?? null;
      if (source.value === "oauth") manageAccessUrl.value = url; // signed out meanwhile: keep it cleared
    } catch {
      // Without it the list keeps the no-link text; the next status load fills it in.
    }
  }

  async function poll(id: number, interval: number) {
    timer = null;
    if (id !== flow || !device.value) return;
    try {
      const r = await daemon.api.githubDevicePoll();
      if (id !== flow || !device.value) return; // cancelled or superseded while in flight
      switch (r.status) {
        case "pending":
          schedule(id, interval);
          break;
        case "slowDown":
          schedule(id, r.interval);
          break;
        case "signedIn":
          signIns++;
          user.value = r.user;
          source.value = "oauth";
          device.value = null;
          // No command runs for orso's own sign-in; dev fresh setup counts this instead.
          markRan(GH_COMMANDS.signIn);
          void loadManageAccessUrl();
          break;
        case "expired":
          error.value = "The sign-in code expired. Try again.";
          device.value = null;
          break;
        case "denied":
          error.value = "Sign-in was cancelled on GitHub.";
          device.value = null;
          break;
      }
    } catch (e) {
      if (id !== flow) return;
      error.value = errorMessage(e);
      device.value = null;
    }
  }

  function cancel() {
    flow++;
    stopTimer();
    device.value = null;
    error.value = null;
  }

  async function signOut() {
    await daemon.api.githubSignOut();
    user.value = null;
    source.value = null;
    manageAccessUrl.value = null;
    repos.value = [];
    void load().catch(() => {}); // a gh login may still apply
  }

  async function loadRepos() {
    reposLoading.value = true;
    try {
      repos.value = await daemon.api.githubRepos();
    } catch (e) {
      // The daemon signs the user out when GitHub rejects the token; mirror that here.
      if (user.value && e instanceof ApiError && e.code === "GITHUB_ERR" && e.status === 400) {
        user.value = null;
        repos.value = [];
        void load().catch(() => {}); // resync with the daemon's real state
      }
      throw e;
    } finally {
      reposLoading.value = false;
    }
  }

  /** Make a new, empty repo under the signed-in account. */
  async function createRepo(name: string, isPrivate: boolean): Promise<GithubRepo> {
    return daemon.api.githubCreateRepo(name, isPrivate);
  }

  return {
    configured,
    deviceFlow,
    source,
    user,
    manageAccessUrl,
    notice,
    setup,
    setupError,
    device,
    error,
    repos,
    reposLoading,
    load,
    loadSetup,
    signIn,
    cancel,
    signOut,
    loadRepos,
    createRepo,
  };
});

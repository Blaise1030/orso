// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi, type Mock } from "vitest";
import { enableAutoUnmount, flushPromises, mount } from "@vue/test-utils";
import { nextTick } from "vue";
import { createPinia, setActivePinia } from "pinia";
import { createMemoryHistory, createRouter } from "vue-router";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";
import { ApiError, NetworkError } from "@/core/api";
import type { Project, RuntimeStatus, SetupProvider, SetupStatus, Template } from "@/core/types";

const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));
const toastMock = vi.hoisted(() => ({
  error: vi.fn(),
  warning: vi.fn(),
  success: vi.fn(),
  info: vi.fn(),
  loading: vi.fn(),
  dismiss: vi.fn(),
}));
vi.mock("@/lib/toast", () => ({ toast: toastMock }));

import SetupCheck from "./SetupCheck.vue";
import { useAssistantStore, PROVIDER_NAMES } from "@/modules/assistant";

const runtime = (over: Partial<RuntimeStatus> = {}): RuntimeStatus => ({
  phase: "ready",
  version: "2.2.5",
  source: "managed",
  progress: null,
  message: null,
  downloadBytes: 157_286_400,
  ...over,
});

const notDownloaded = (): RuntimeStatus =>
  runtime({ phase: "notDownloaded", version: null, source: null, progress: null });

const provider = (id: string, over: Partial<SetupProvider> = {}): SetupProvider => ({
  id,
  name: PROVIDER_NAMES[id] ?? id,
  available: true,
  runtime: runtime(),
  installed: true,
  signedIn: true,
  chatReady: true,
  freeModels: false,
  reason: null,
  ...over,
});

const freshProvider = (id: string): SetupProvider =>
  provider(id, {
    available: false,
    runtime: notDownloaded(),
    installed: false,
    signedIn: null,
    chatReady: false,
    freeModels: id === "opencode",
  });

const status = (over: Partial<SetupStatus> = {}): SetupStatus => ({
  git: true,
  gh: true,
  githubSignedIn: true,
  node: runtime({ version: "24.0.0" }),
  providers: [provider("opencode", { freeModels: true })],
  projectsDir: "/Users/ada/orso-projects",
  ...over,
});

/** No assistant installed yet; GitHub and the site builder are ready, so it opens on step 3. */
const freshAssistants = (): SetupStatus =>
  status({ providers: ["opencode", "claude", "codex", "cursor"].map(freshProvider) });

const signedOut = { configured: true, deviceFlow: true, source: null, user: null };
const signedIn = {
  ...signedOut,
  source: "oauth" as const,
  user: { login: "ada", id: 1, name: null, avatarUrl: "" },
};

function mountCheck(
  api: Record<string, unknown> = {},
  value: SetupStatus | (() => Promise<SetupStatus>) = status(),
  stubs: Record<string, boolean> = {},
  props: { initial?: SetupStatus } = {},
) {
  h.daemon = createFakeDaemon({
    setupStatus: vi.fn(typeof value === "function" ? value : async () => value),
    // Keep the status authoritative: the empty runtime snapshot merges nothing over it.
    setupRuntimes: vi.fn(async () => ({ providers: [] })),
    githubStatus: vi.fn(async () => signedOut),
    runInTerminal: vi.fn(async () => {}),
    ...api,
  });
  setActivePinia(createPinia());
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: "/:p(.*)*", component: { template: "<div />" } }] });
  return mount(SetupCheck, { props, attachTo: document.body, global: { plugins: [router], stubs } });
}

/** The fake daemon's api, as the vi.fn stubs mountCheck put there. */
const api = () => h.daemon.api as unknown as Record<string, Mock>;

const testId = (w: ReturnType<typeof mount>, id: string) =>
  w.get(`[data-testid='${id}']`);

const active = (w: ReturnType<typeof mount>, id: string) =>
  w.find(`[data-testid='${id}']`).exists() && testId(w, id).attributes("data-active") === "true";

async function toGithub(w: ReturnType<typeof mount>) {
  await flushPromises();
  if (active(w, "onboarding-step-github")) return;
  await testId(w, "onboarding-dot-1").trigger("click");
  await flushPromises();
}

async function toSite(w: ReturnType<typeof mount>) {
  await flushPromises();
  if (active(w, "onboarding-step-site")) return;
  // From the welcome, Continue (GitHub is signed in); from the assistant step, its dot.
  const control = active(w, "onboarding-step-github") ? "onboarding-github-continue" : "onboarding-dot-2";
  await testId(w, control).trigger("click");
  await flushPromises();
}

async function toAssistant(w: ReturnType<typeof mount>) {
  await flushPromises();
  if (active(w, "onboarding-step-assistant")) return;
  await toSite(w);
  await testId(w, "onboarding-next").trigger("click");
  await flushPromises();
}

enableAutoUnmount(afterEach);
afterEach(() => vi.clearAllMocks());

/** The radio-card option (Nuxt UI `URadioGroup` item) that holds the element with this testid. */
function option(w: ReturnType<typeof mountCheck>, id: string) {
  const item = w.findAll("[data-slot='item']").find((i) => i.find(`[data-testid='${id}']`).exists());
  if (!item) throw new Error(`no radio option holds ${id}`);
  return item;
}
/** The option's radio control, which carries `aria-checked` and takes the click. */
function radio(w: ReturnType<typeof mountCheck>, id: string) {
  return option(w, id).get("[role='radio']");
}

describe("onboarding step 1: GitHub", () => {
  const signedOutStatus = () => status({ githubSignedIn: false });

  it("opens on a welcome with the logo and the GitHub guide while signed out", async () => {
    const w = mountCheck({}, signedOutStatus());
    await flushPromises();

    expect(active(w, "onboarding-step-github")).toBe(true);
    expect(w.find("[data-testid='onboarding-step-site']").exists()).toBe(false);
    expect(w.find("[data-testid='onboarding-step-assistant']").exists()).toBe(false);
    const step = testId(w, "onboarding-step-github");
    expect(w.find("[data-testid='onboarding-logo']").exists()).toBe(true);
    expect(step.text()).toContain("Welcome to orso");
    expect(step.find("[data-testid='onboarding-github-sign-in-button']").exists()).toBe(true);
    expect(step.text()).toContain("or");
    expect(testId(w, "onboarding-github-sign-in").text()).toContain("gh auth login --web");
    expect(w.find("[data-testid='onboarding-github-account']").exists()).toBe(false);
    expect(w.find("[data-testid='onboarding-github-skip']").exists()).toBe(false);
    expect(w.find("[data-testid='onboarding-github-tools']").exists()).toBe(false);
    // Step 1 has the progress dots, but no Back and no Skip.
    expect(testId(w, "onboarding-dot-1").attributes("aria-current")).toBe("step");
    // A step not reached yet can't be jumped to.
    expect(testId(w, "onboarding-dot-2").attributes("disabled")).toBeDefined();
    await testId(w, "onboarding-dot-2").trigger("click");
    await flushPromises();
    expect(active(w, "onboarding-step-github")).toBe(true);
    expect(w.find("[data-testid='onboarding-back']").exists()).toBe(false);
    expect(w.find("[data-testid='onboarding-skip']").exists()).toBe(false);
  });

  it("#535 F3.2: says why an old-app sign-in was dropped, beside the sign-in button", async () => {
    const w = mountCheck({ githubStatus: vi.fn(async () => ({ ...signedOut, notice: "reauthRepoAccess" })) }, signedOutStatus());
    await flushPromises();
    const notice = testId(w, "onboarding-step-github").get("[data-testid='github-reauth-notice']");
    expect(notice.text()).toContain("orso now asks GitHub for access to only the repositories you choose.");
    expect(notice.get("a").attributes("href")).toBe("https://github.com/settings/applications");
  });

  it("keeps Continue disabled while signed out and enables it after sign-in", async () => {
    let account: typeof signedOut | typeof signedIn = signedOut;
    const w = mountCheck({ githubStatus: vi.fn(async () => account) }, signedOutStatus());
    await flushPromises();

    // No Continue until signed in.
    expect(w.find("[data-testid='onboarding-next']").exists()).toBe(false);
    expect(w.find("[data-testid='onboarding-github-continue']").exists()).toBe(false);

    account = signedIn;
    await testId(w, "setup-recheck").trigger("click");
    await flushPromises();
    // Signed in with the rest ready: the form moves on by itself; going back shows the account.
    await toGithub(w);
    expect(testId(w, "onboarding-github-account").text()).toContain("Signed in as ada.");
    expect(w.find("[data-testid='onboarding-github-sign-in']").exists()).toBe(false);

    await testId(w, "onboarding-github-continue").trigger("click");
    await flushPromises();
    expect(active(w, "onboarding-step-site")).toBe(true);
  });

  it("Sign out shows the GitHub sign-in again and disables Continue", async () => {
    let account: typeof signedOut | typeof signedIn = signedIn;
    const githubSignOut = vi.fn(async () => {
      account = signedOut;
    });
    const w = mountCheck(
      { githubStatus: vi.fn(async () => account), githubSignOut },
      async () => status({ githubSignedIn: account.user != null }),
    );
    await toGithub(w);
    expect(testId(w, "onboarding-github-account").text()).toContain("Signed in as ada.");

    await testId(w, "onboarding-github-sign-out").trigger("click");
    await flushPromises();

    expect(githubSignOut).toHaveBeenCalledTimes(1);
    expect(active(w, "onboarding-step-github")).toBe(true);
    expect(w.find("[data-testid='onboarding-github-account']").exists()).toBe(false);
    expect(w.find("[data-testid='onboarding-github-sign-in-button']").exists()).toBe(true);
    expect(w.find("[data-testid='onboarding-github-continue']").exists()).toBe(false);
  });

  it("Refresh checks the setup and the GitHub account again", async () => {
    const w = mountCheck({}, signedOutStatus());
    await flushPromises();
    const setupStatus = api().setupStatus;
    const githubStatus = api().githubStatus;
    const [setupBefore, githubBefore] = [setupStatus.mock.calls.length, githubStatus.mock.calls.length];

    await testId(w, "setup-recheck").trigger("click");
    await flushPromises();
    expect(setupStatus.mock.calls.length).toBeGreaterThan(setupBefore);
    expect(githubStatus.mock.calls.length).toBeGreaterThan(githubBefore);
  });

  it("with orso's own sign-in, one button starts it and shows the code", async () => {
    const githubDeviceStart = vi.fn(async () => ({
      userCode: "ABCD-1234",
      verificationUri: "https://github.com/login/device",
      expiresIn: 900,
      interval: 5,
    }));
    const w = mountCheck({ githubDeviceStart }, status({ gh: false, githubSignedIn: false }));
    await toGithub(w);

    expect(w.find("[data-testid='github-guide-install']").exists()).toBe(false);
    await testId(w, "onboarding-github-sign-in-button").trigger("click");
    await flushPromises();

    expect(githubDeviceStart).toHaveBeenCalledTimes(1);
    expect(testId(w, "onboarding-github-code").text()).toBe("ABCD-1234");
    const writeText = vi.fn(async () => {});
    Object.defineProperty(window.navigator, "clipboard", { configurable: true, value: { writeText } });
    await testId(w, "onboarding-github-code-copy").trigger("click");
    expect(writeText).toHaveBeenCalledWith("ABCD-1234");
    // While the code shows, the gh command is not offered as well.
    expect(w.find("[data-testid='onboarding-github-copy']").exists()).toBe(false);
  });

  it("without orso's own sign-in, offers only the gh command to copy", async () => {
    const w = mountCheck(
      { githubStatus: vi.fn(async () => ({ ...signedOut, deviceFlow: false })) },
      status({ git: false, gh: false, githubSignedIn: false }),
    );
    await toGithub(w);

    const step = testId(w, "onboarding-step-github");
    expect(step.find("[data-testid='onboarding-github-sign-in-button']").exists()).toBe(false);
    expect(testId(w, "onboarding-github-sign-in").text()).toContain("gh auth login --web");
    // orso brings its own git: no Git step.
    expect(step.text()).not.toContain("xcode-select");
    expect(step.text()).not.toContain("Install Git");
  });

  it("copies the gh sign-in command", async () => {
    const writeText = vi.fn(async () => {});
    Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });
    const w = mountCheck({}, status({ githubSignedIn: false }));
    await toGithub(w);

    await testId(w, "onboarding-github-copy").trigger("click");
    expect(writeText).toHaveBeenCalledWith("gh auth login --web");
  });

  it("hides the GitHub guide once signed in", async () => {
    const w = mountCheck({}, status());
    await toGithub(w);
    expect(w.find("[data-testid='github-guide']").exists()).toBe(false);
    expect(testId(w, "onboarding-github-account").text()).toContain("You're signed in to GitHub.");
  });

  it("opens on the site builder when GitHub is signed in but the site builder is missing", async () => {
    const w = mountCheck({}, status({ node: notDownloaded() }));
    await flushPromises();

    expect(active(w, "onboarding-step-site")).toBe(true);
    expect(active(w, "onboarding-step-github")).toBe(false);
    expect(w.find("[data-testid='onboarding-step-assistant']").exists()).toBe(false);
    expect(w.text()).toContain("Add it to build and preview your sites.");
  });
});

describe("onboarding step 2: site builder", () => {
  it("gates Continue on the site builder and downloads it", async () => {
    const downloadRuntime = vi.fn(async () => runtime({ phase: "downloading", progress: 0 }));
    const cancelRuntime = vi.fn(async () => notDownloaded());
    const w = mountCheck(
      { downloadRuntime, cancelRuntime },
      status({
        providers: [provider("opencode", { freeModels: true })],
        node: notDownloaded(),
      }),
    );
    await flushPromises();

    await toSite(w);
    expect(w.text()).toContain("Add it to build and preview your sites.");
    expect(w.text()).toContain("Next, the site builder.");
    expect(testId(w, "onboarding-site-primary").text()).toContain("Download");
    expect(testId(w, "onboarding-next").attributes("disabled")).toBeDefined();

    await testId(w, "onboarding-site-primary").trigger("click");
    await flushPromises();
    expect(downloadRuntime).toHaveBeenCalledWith("node");
    expect(w.find("[data-testid='onboarding-site-progress']").exists()).toBe(true);
    expect(testId(w, "onboarding-site-primary").text()).toContain("Cancel");

    h.daemon.emit({ type: "setup.runtime", runtime: "node", phase: "downloading", progress: 65 });
    await nextTick();
    expect(testId(w, "onboarding-site-progress").text()).toContain("65%");

    await testId(w, "onboarding-site-primary").trigger("click");
    await flushPromises();
    expect(cancelRuntime).toHaveBeenCalledWith("node");

    h.daemon.emit({
      type: "setup.runtime",
      runtime: "node",
      phase: "ready",
      version: "24.0.0",
      source: "managed",
    });
    await nextTick();
    expect(testId(w, "onboarding-next").attributes("disabled")).toBeUndefined();

    await testId(w, "onboarding-next").trigger("click");
    await flushPromises();
    expect(active(w, "onboarding-step-assistant")).toBe(true);
  });

  it("retries a failed site-builder download", async () => {
    const retryRuntime = vi.fn(async () => runtime({ phase: "downloading", progress: 1 }));
    const w = mountCheck(
      { retryRuntime },
      status({
        providers: [provider("opencode", { freeModels: true })],
        node: runtime({ phase: "downloadError", version: null, message: "Network" }),
      }),
    );
    await flushPromises();
    await toSite(w);

    expect(testId(w, "onboarding-site-primary").text()).toContain("Retry");
    expect(toastMock.error).toHaveBeenCalledWith(
      "We couldn't download the site builder",
      expect.objectContaining({ description: "Check your connection and try again. (Network)" }),
    );
    await testId(w, "onboarding-site-primary").trigger("click");
    await flushPromises();
    expect(retryRuntime).toHaveBeenCalledWith("node");
    expect(testId(w, "onboarding-site-primary").text()).toContain("Cancel");
  });

  it("shows the site-builder version and source when ready", async () => {
    const w = mountCheck();
    await flushPromises();
    await toSite(w);

    expect(testId(w, "onboarding-site-primary").text()).toContain("Continue");
    expect(w.text()).toContain("Version 24.0.0");
    expect(w.text()).toContain("Downloaded by orso");
    expect(testId(w, "onboarding-next").attributes("disabled")).toBeUndefined();
  });
});

// Sizes from agent-runtime.lock.json (darwin-arm64): Node 26.13.0 and dugite-native git 2.56.1.
const NODE_BYTES = 58_334_661;
const GIT_BYTES = 63_505_330;

const nodeMissing = (): RuntimeStatus => ({ ...notDownloaded(), downloadBytes: NODE_BYTES });
const gitMissing = (): RuntimeStatus => ({ ...notDownloaded(), downloadBytes: GIT_BYTES });
const nodeReady = (): RuntimeStatus => runtime({ version: "26.13.0", downloadBytes: NODE_BYTES });
const gitReady = (): RuntimeStatus => runtime({ version: "2.56.1", downloadBytes: GIT_BYTES });
const nodeDownloading = (progress: number): RuntimeStatus =>
  runtime({ phase: "downloading", version: null, source: null, progress, downloadBytes: NODE_BYTES });
const gitDownloading = (progress: number): RuntimeStatus =>
  runtime({ phase: "downloading", version: null, source: null, progress, downloadBytes: GIT_BYTES });

/** Onboarding on a Mac: an assistant is ready, so it opens on the Site builder step. */
function mountSite(node: RuntimeStatus, git: RuntimeStatus | null, api: Record<string, unknown> = {}) {
  return mountCheck(
    {
      setupRuntimes: vi.fn(async () => ({ node, git, providers: [] })),
      ...api,
    },
    status({ providers: [provider("opencode", { freeModels: true })], node }),
  );
}

const busy = () =>
  new ApiError("CONFLICT", "that download is already running; wait for it or cancel it", 409);

describe("onboarding step 2: the site builder includes git", () => {
  it("F1.2: shows one size, Node's and git's added up, when both are missing", async () => {
    const w = mountSite(nodeMissing(), gitMissing());
    await toSite(w);
    // 121,839,991 bytes ≈ 116.2 MB.
    expect(testId(w, "onboarding-site-size").text()).toBe("About 116 MB");
  });

  it("F1.2: counts git while its startup download is still running", async () => {
    const w = mountSite(nodeMissing(), gitDownloading(20));
    await toSite(w);
    expect(testId(w, "onboarding-site-size").text()).toBe("About 116 MB");
  });

  it("F1.2: shows git's size only when Node is already in", async () => {
    const w = mountSite(nodeReady(), gitMissing());
    await toSite(w);
    // 63,505,330 bytes ≈ 60.6 MB.
    expect(testId(w, "onboarding-site-size").text()).toBe("About 61 MB");
    expect(w.find("[data-testid='onboarding-site-ready']").exists()).toBe(false);
  });

  it("F1.4: shows Node's size only when git is already installed, and downloads only Node", async () => {
    const downloadRuntime = vi.fn(async () => nodeDownloading(0));
    const w = mountSite(nodeMissing(), gitReady(), { downloadRuntime });
    await toSite(w);
    // 58,334,661 bytes ≈ 55.6 MB.
    expect(testId(w, "onboarding-site-size").text()).toBe("About 56 MB");

    await testId(w, "onboarding-site-primary").trigger("click");
    await flushPromises();
    expect(downloadRuntime.mock.calls).toEqual([["node"]]);
  });

  it("without managed git (Linux), the card is Node's alone and Ready once Node is in", async () => {
    const w = mountSite(nodeMissing(), null);
    await toSite(w);
    expect(testId(w, "onboarding-site-size").text()).toBe("About 56 MB");

    h.daemon.emit({ type: "setup.runtime", runtime: "node", phase: "ready", version: "26.13.0", source: "managed" });
    await nextTick();
    // Ready moves the form on by itself; back on step 2 the card says Ready.
    expect(active(w, "onboarding-step-assistant")).toBe(true);
    await toSite(w);
    expect(w.find("[data-testid='onboarding-site-ready']").exists()).toBe(true);
    expect(testId(w, "onboarding-next").attributes("disabled")).toBeUndefined();
  });

  it("F1.3: Download while git's startup download runs starts only Node, with one combined bar", async () => {
    const downloadRuntime = vi.fn(async () => nodeDownloading(0));
    const w = mountSite(nodeMissing(), gitDownloading(20), { downloadRuntime });
    await toSite(w);
    expect(testId(w, "onboarding-site-primary").text()).toContain("Download");

    await testId(w, "onboarding-site-primary").trigger("click");
    await flushPromises();
    expect(downloadRuntime.mock.calls).toEqual([["node"]]);
    expect(w.findAll("[data-testid='onboarding-site-progress']")).toHaveLength(1);

    // Node 50% of 58.3 MB plus git 20% of 63.5 MB is 34% of the 121.8 MB.
    h.daemon.emit({ type: "setup.runtime", runtime: "node", phase: "downloading", progress: 50 });
    await nextTick();
    expect(testId(w, "onboarding-site-progress").text()).toContain("34%");

    // Node done, git still at 20%: 58% overall, the bar stays, and it isn't Ready.
    h.daemon.emit({ type: "setup.runtime", runtime: "node", phase: "ready", version: "26.13.0", source: "managed" });
    await nextTick();
    expect(testId(w, "onboarding-site-progress").text()).toContain("58%");
    expect(w.find("[data-testid='onboarding-site-ready']").exists()).toBe(false);
    expect(testId(w, "onboarding-next").attributes("disabled")).toBeDefined();

    h.daemon.emit({ type: "setup.runtime", runtime: "git", phase: "ready", version: "2.56.1", source: "managed" });
    await nextTick();
    // Ready moves the form on by itself; back on step 2 the card says Ready, with no bar.
    expect(active(w, "onboarding-step-assistant")).toBe(true);
    await toSite(w);
    expect(w.find("[data-testid='onboarding-site-progress']").exists()).toBe(false);
    expect(w.find("[data-testid='onboarding-site-ready']").exists()).toBe(true);
    expect(testId(w, "onboarding-next").attributes("disabled")).toBeUndefined();
  });

  it("F1.3: isn't Ready while git is ready and Node still downloads", async () => {
    const downloadRuntime = vi.fn(async () => nodeDownloading(0));
    const w = mountSite(nodeMissing(), gitReady(), { downloadRuntime });
    await toSite(w);
    await testId(w, "onboarding-site-primary").trigger("click");
    await flushPromises();
    expect(downloadRuntime.mock.calls).toEqual([["node"]]);

    // Only Node counts toward the bar: git was in before the click.
    h.daemon.emit({ type: "setup.runtime", runtime: "node", phase: "downloading", progress: 40 });
    await nextTick();
    expect(testId(w, "onboarding-site-progress").text()).toContain("40%");
    expect(w.find("[data-testid='onboarding-site-ready']").exists()).toBe(false);
  });

  it("F1.3: a Busy answer for git counts as joining its download, not as an error", async () => {
    const downloadRuntime = vi.fn(async (id: string) => {
      if (id === "git") throw busy();
      return nodeDownloading(0);
    });
    // The page still thinks git hasn't started; the daemon already started it.
    const w = mountSite(nodeMissing(), gitMissing(), { downloadRuntime });
    await toSite(w);

    await testId(w, "onboarding-site-primary").trigger("click");
    await flushPromises();
    expect(downloadRuntime.mock.calls.map(([id]) => id).sort()).toEqual(["git", "node"]);
    expect(w.find("[data-testid='onboarding-site-error']").exists()).toBe(false);
    expect(testId(w, "onboarding-site-primary").text()).toContain("Cancel");
    expect(testId(w, "onboarding-site-primary").text()).not.toContain("Retry");
    expect(toastMock.error).not.toHaveBeenCalled();

    // git's own events then drive its part of the bar.
    h.daemon.emit({ type: "setup.runtime", runtime: "git", phase: "downloading", progress: 20 });
    await nextTick();
    expect(testId(w, "onboarding-site-progress").text()).toContain("10%");
  });

  it("F1.5: a failed git download shows its error and a Retry that fetches only git", async () => {
    const retryRuntime = vi.fn(async () => gitDownloading(1));
    const downloadRuntime = vi.fn();
    const w = mountSite(
      nodeReady(),
      runtime({ phase: "downloadError", version: null, source: null, message: "Network is down", downloadBytes: GIT_BYTES }),
      { retryRuntime, downloadRuntime },
    );
    await toSite(w);

    expect(w.find("[data-testid='onboarding-site-error']").exists()).toBe(true);
    expect(testId(w, "onboarding-site-error").text()).toContain("Network is down");
    expect(testId(w, "onboarding-site-primary").text()).toContain("Retry");
    await testId(w, "onboarding-site-primary").trigger("click");
    await flushPromises();
    expect(retryRuntime.mock.calls).toEqual([["git"]]);
    expect(downloadRuntime).not.toHaveBeenCalled();
  });

  it("F1.5: a failed Node download retries only Node while git downloads on", async () => {
    const retryRuntime = vi.fn(async () => nodeDownloading(1));
    const downloadRuntime = vi.fn();
    const w = mountSite(
      runtime({ phase: "downloadError", version: null, source: null, message: "Disk full", downloadBytes: NODE_BYTES }),
      gitDownloading(30),
      { retryRuntime, downloadRuntime },
    );
    await toSite(w);

    expect(w.find("[data-testid='onboarding-site-error']").exists()).toBe(true);
    expect(testId(w, "onboarding-site-error").text()).toContain("Disk full");
    expect(testId(w, "onboarding-site-primary").text()).toContain("Retry");
    await testId(w, "onboarding-site-primary").trigger("click");
    await flushPromises();
    expect(retryRuntime.mock.calls).toEqual([["node"]]);
    expect(downloadRuntime).not.toHaveBeenCalled();
    expect(w.find("[data-testid='onboarding-site-error']").exists()).toBe(false);
  });
});

const nodeFailed = (): RuntimeStatus =>
  runtime({ phase: "downloadError", version: null, source: null, message: "Disk full", downloadBytes: NODE_BYTES });
const gitFailed = (): RuntimeStatus =>
  runtime({ phase: "downloadError", version: null, source: null, message: "Network is down", downloadBytes: GIT_BYTES });

describe("the site builder card while git downloads by itself", () => {
  it("doesn't skip to step 3 on the shell's status when the runtime snapshot can't load and git is missing", async () => {
    h.daemon = createFakeDaemon({
      setupStatus: vi.fn(async () => {
        throw new NetworkError("cannot reach daemon");
      }),
      setupRuntimes: vi.fn(async () => ({ providers: [] })),
      githubStatus: vi.fn(async () => signedOut),
    });
    setActivePinia(createPinia());
    // The shell already fetched a status: Node is in, git (orso's own) isn't yet.
    const initial = status({
      git: false,
      providers: [provider("opencode", { freeModels: true })],
      node: nodeReady(),
    });
    const w = mount(SetupCheck, { attachTo: document.body, props: { initial } });
    await flushPromises();

    expect(testId(w, "onboarding-step-site").attributes("data-active")).toBe("true");
    expect(w.find("[data-testid='onboarding-step-assistant']").exists()).toBe(false);
  });

  it("offers no Cancel for git's own startup download once Node is in", async () => {
    const cancelRuntime = vi.fn(async () => gitMissing());
    const w = mountSite(nodeReady(), gitDownloading(30), { cancelRuntime });
    await toSite(w);

    const primary = testId(w, "onboarding-site-primary");
    expect(primary.text()).toContain("Downloading…");
    expect(primary.attributes("disabled")).toBeDefined();
    await primary.trigger("click");
    await flushPromises();
    expect(cancelRuntime).not.toHaveBeenCalled();
    expect(testId(w, "onboarding-site-progress").text()).toContain("30%");
  });

  it("Cancel stops Node but leaves git's startup download running", async () => {
    const downloadRuntime = vi.fn(async () => nodeDownloading(0));
    const cancelRuntime = vi.fn(async () => nodeMissing());
    const w = mountSite(nodeMissing(), gitDownloading(20), { downloadRuntime, cancelRuntime });
    await toSite(w);
    await testId(w, "onboarding-site-primary").trigger("click");
    await flushPromises();
    expect(testId(w, "onboarding-site-primary").text()).toContain("Cancel");

    await testId(w, "onboarding-site-primary").trigger("click");
    await flushPromises();
    expect(cancelRuntime.mock.calls).toEqual([["node"]]);
  });

  it("Cancel also stops a git download the card itself started", async () => {
    const downloadRuntime = vi.fn(async (id: string) => (id === "git" ? new Promise(() => {}) : nodeDownloading(0)));
    const cancelRuntime = vi.fn(async (id: string) => (id === "git" ? gitMissing() : nodeMissing()));
    const w = mountSite(nodeMissing(), gitMissing(), { downloadRuntime, cancelRuntime });
    await toSite(w);
    await testId(w, "onboarding-site-primary").trigger("click");
    await flushPromises();
    h.daemon.emit({ type: "setup.runtime", runtime: "git", phase: "downloading", progress: 5 });
    await nextTick();

    await testId(w, "onboarding-site-primary").trigger("click");
    await flushPromises();
    expect(cancelRuntime.mock.calls.map(([id]) => id).sort()).toEqual(["git", "node"]);
  });

  it("shows a git failure from the daemon's reply even when no event says so", async () => {
    const downloadRuntime = vi.fn(async (id: string) =>
      id === "git"
        ? runtime({ phase: "downloadError", version: null, source: null, message: "checksum mismatch", downloadBytes: GIT_BYTES })
        : nodeDownloading(0),
    );
    const w = mountSite(nodeReady(), gitMissing(), { downloadRuntime });
    await toSite(w);
    await testId(w, "onboarding-site-primary").trigger("click");
    await flushPromises();

    expect(w.find("[data-testid='onboarding-site-error']").exists()).toBe(true);
    expect(testId(w, "onboarding-site-error").text()).toContain("checksum mismatch");
    expect(testId(w, "onboarding-site-primary").text()).toContain("Retry");
  });
});

describe("F1.5: Retry fetches only what is missing", () => {
  it.each([
    { name: "both failed", node: nodeFailed, git: gitFailed, retried: ["git", "node"], downloaded: [] },
    { name: "Node failed, git not started", node: nodeFailed, git: gitMissing, retried: ["node"], downloaded: ["git"] },
    { name: "git failed, Node not started", node: nodeMissing, git: gitFailed, retried: ["git"], downloaded: ["node"] },
    { name: "git failed, Node ready", node: nodeReady, git: gitFailed, retried: ["git"], downloaded: [] },
  ])("$name", async ({ node, git, retried, downloaded }) => {
    const retryRuntime = vi.fn(async (id: string) => (id === "git" ? gitDownloading(0) : nodeDownloading(0)));
    const downloadRuntime = vi.fn(async (id: string) => (id === "git" ? gitDownloading(0) : nodeDownloading(0)));
    const w = mountSite(node(), git(), { retryRuntime, downloadRuntime });
    await toSite(w);

    expect(testId(w, "onboarding-site-primary").text()).toContain("Retry");
    await testId(w, "onboarding-site-primary").trigger("click");
    await flushPromises();
    expect(retryRuntime.mock.calls.map(([id]) => id).sort()).toEqual(retried);
    expect(downloadRuntime.mock.calls.map(([id]) => id).sort()).toEqual(downloaded);
  });
});

describe("onboarding step 3: assistant", () => {
  it("renders four cards, OpenCode selected, with its install guide and no download button", async () => {
    const w = mountCheck({}, freshAssistants());
    await flushPromises();

    expect(active(w, "onboarding-step-assistant")).toBe(true);
    expect(w.text()).toContain("Set up your assistant.");
    expect(w.text()).toContain("Pick the one that makes changes to your site.");
    expect(w.text()).toContain("OpenCode is free to start; the others use your plan.");

    const ids = ["opencode", "claude", "codex", "cursor"];
    for (const id of ids) {
      expect(w.find(`[data-testid='onboarding-provider-${id}']`).exists()).toBe(true);
      expect(testId(w, `onboarding-not-installed-${id}`).text()).toBe("Not installed");
    }

    expect(radio(w, "onboarding-provider-opencode").attributes("aria-checked")).toBe("true");
    for (const id of ["claude", "codex", "cursor"]) {
      expect(radio(w, `onboarding-provider-${id}`).attributes("aria-checked")).toBe("false");
    }

    const guide = testId(w, "assistant-guide-opencode");
    expect(guide.text()).toContain("Install OpenCode");
    expect(guide.text()).toContain("curl -fsSL https://opencode.ai/v2/install | bash");
    expect(guide.find("[data-testid='assistant-guide-copy-install-opencode']").exists()).toBe(true);
    expect(guide.text()).toContain("opencode auth login");

    expect(w.find("[data-testid^='onboarding-setup-']").exists()).toBe(false);
    expect(w.find("[data-testid='onboarding-existing']").exists()).toBe(false);
    expect(w.find("[data-testid='setup-terminal']").exists()).toBe(false);
    expect(testId(w, "onboarding-next").text()).toContain("Start building");
    expect(testId(w, "onboarding-next").attributes("disabled")).toBeDefined();
    expect(w.findAll("[data-testid^='onboarding-dot-']")).toHaveLength(3);
    expect(testId(w, "onboarding-dot-3").attributes("aria-current")).toBe("step");
    expect(w.find("[data-testid='onboarding-skip']").exists()).toBe(false);
  });

  it("switches the guide with the selection, and polls only for the selected assistant", async () => {
    const w = mountCheck({}, freshAssistants());
    await flushPromises();
    const store = useAssistantStore();
    expect(store.guides).toEqual(["opencode"]);

    await radio(w, "onboarding-provider-claude").trigger("click");
    await flushPromises();

    expect(radio(w, "onboarding-provider-claude").attributes("aria-checked")).toBe("true");
    expect(w.findAll("[role='radio'][aria-checked='true']")).toHaveLength(1);
    expect(w.find("[data-testid='assistant-guide-opencode']").exists()).toBe(false);
    const guide = testId(w, "assistant-guide-claude");
    expect(guide.text()).toContain("curl -fsSL https://claude.ai/install.sh | bash");
    expect(guide.text()).toContain("claude auth login");
    expect(store.guides).toEqual(["claude"]);
  });

  it("runs a command in Terminal only when its Run button is clicked, not when an assistant is picked", async () => {
    const w = mountCheck({}, freshAssistants());
    await flushPromises();
    const runInTerminal = api().runInTerminal;

    await radio(w, "onboarding-provider-claude").trigger("click");
    await flushPromises();
    expect(runInTerminal).not.toHaveBeenCalled();

    await testId(w, "assistant-guide-copy-install-claude-run").trigger("click");
    await flushPromises();
    expect(runInTerminal).toHaveBeenCalledTimes(1);
    expect(runInTerminal).toHaveBeenCalledWith("curl -fsSL https://claude.ai/install.sh | bash");
  });

  it("does not start the sign-in command by itself when the install finishes", async () => {
    let next = status({ providers: [freshProvider("opencode")] });
    const setupStatus = vi.fn(async () => next);
    const w = mountCheck({ setupStatus }, async () => next);
    await flushPromises();
    const runInTerminal = api().runInTerminal;

    await testId(w, "assistant-guide-copy-install-opencode-run").trigger("click");
    await flushPromises();
    expect(runInTerminal).toHaveBeenCalledTimes(1);

    // The daemon now sees OpenCode installed but signed out.
    next = status({
      providers: [provider("opencode", { freeModels: true, signedIn: false, chatReady: false })],
    });
    await testId(w, "assistant-guide-recheck-opencode").trigger("click");
    await flushPromises();

    expect(testId(w, "assistant-guide-sign-in-opencode").text()).toContain("opencode auth login");
    expect(runInTerminal).toHaveBeenCalledTimes(1);
    expect(runInTerminal).not.toHaveBeenCalledWith("opencode auth login");
  });

  it("ticks off install for an installed, signed-out assistant and shows its sign-in command", async () => {
    const w = mountCheck(
      {},
      status({
        providers: [
          freshProvider("opencode"),
          provider("claude", { runtime: runtime({ source: "system" }), signedIn: false, chatReady: false }),
        ],
      }),
    );
    await flushPromises();

    await radio(w, "onboarding-provider-claude").trigger("click");
    await flushPromises();

    expect(testId(w, "onboarding-status-claude").text()).toContain("Sign-in required");
    expect(w.find("[data-testid='onboarding-not-installed-claude']").exists()).toBe(false);
    expect(testId(w, "assistant-guide-install-claude").attributes("data-done")).toBe("true");
    const signIn = testId(w, "assistant-guide-sign-in-claude");
    expect(signIn.attributes("data-done")).toBeUndefined();
    expect(signIn.text()).toContain("claude auth login");
    expect(testId(w, "onboarding-next").attributes("disabled")).toBeDefined();
  });

  it("lets the user start building once they finish in Terminal and the check sees it", async () => {
    let next = status({
      providers: [freshProvider("opencode"), provider("claude", { signedIn: false, chatReady: false })],
    });
    const setupStatus = vi.fn(async () => next);
    const w = mountCheck({ setupStatus }, async () => next);
    await flushPromises();
    await radio(w, "onboarding-provider-claude").trigger("click");
    await flushPromises();
    expect(testId(w, "onboarding-next").attributes("disabled")).toBeDefined();

    next = status({
      providers: [freshProvider("opencode"), provider("claude", { signedIn: true, chatReady: true })],
    });
    await testId(w, "assistant-guide-recheck-claude").trigger("click");
    await flushPromises();

    expect(w.find("[data-testid^='assistant-guide-']").exists()).toBe(false);
    expect(useAssistantStore().guides).toEqual([]);
    expect(testId(w, "onboarding-next").attributes("disabled")).toBeUndefined();
    await testId(w, "onboarding-next").trigger("click");
    expect(w.emitted("continue")).toHaveLength(1);
  });

  it("lets the user pick another ready assistant without a guide", async () => {
    const w = mountCheck(
      {},
      status({
        providers: [
          provider("opencode", { freeModels: true }),
          provider("claude", { runtime: runtime({ source: "system" }), signedIn: true, chatReady: true }),
        ],
      }),
    );
    await flushPromises();
    expect(active(w, "onboarding-step-assistant")).toBe(true);

    await radio(w, "onboarding-provider-claude").trigger("click");
    await flushPromises();
    expect(radio(w, "onboarding-provider-claude").attributes("aria-checked")).toBe("true");
    expect(w.find("[data-testid^='assistant-guide-']").exists()).toBe(false);
    expect(testId(w, "onboarding-next").attributes("disabled")).toBeUndefined();
  });

  it("with the status already fetched, opens straight on the assistant step, never showing step 1", async () => {
    // As App.vue mounts it, with the status it fetched; the assistant list still loads.
    const w = mountCheck({}, status(), { transition: false }, { initial: status() });
    expect(w.find("[data-testid='onboarding-step-github']").exists()).toBe(false);

    await flushPromises();
    expect(active(w, "onboarding-step-assistant")).toBe(true);
    // Nothing moved on under the user, so focus stays put.
    expect(document.activeElement).not.toBe(testId(w, "onboarding-step-assistant").get("h1").element);
  });

  it("opens on the assistant step when GitHub and the site builder are ready", async () => {
    const w = mountCheck();
    await flushPromises();

    expect(active(w, "onboarding-step-assistant")).toBe(true);
    // One step at a time: the done steps aren't on the page.
    expect(w.findAll("[data-step]")).toHaveLength(1);
    expect(w.find("[data-testid='onboarding-step-github']").exists()).toBe(false);
    expect(w.find("[data-testid='onboarding-step-site']").exists()).toBe(false);
  });

  it("finishes with Start building", async () => {
    const w = mountCheck();
    await toAssistant(w);

    expect(testId(w, "onboarding-next").text()).toContain("Start building");
    await testId(w, "onboarding-next").trigger("click");
    expect(w.emitted("continue")).toHaveLength(1);
  });

  it("rechecks from the guide and finishes with Start building", async () => {
    let next = freshAssistants();
    const setupStatus = vi.fn(async () => next);
    const setupRuntimes = vi.fn(async () => ({ providers: [] }));
    const w = mountCheck({ setupStatus, setupRuntimes }, async () => next);
    await flushPromises();

    await testId(w, "assistant-guide-recheck-opencode").trigger("click");
    await flushPromises();
    expect(setupStatus).toHaveBeenCalled();
    expect(setupRuntimes).toHaveBeenCalled();

    next = status();
    await testId(w, "assistant-guide-recheck-opencode").trigger("click");
    await flushPromises();
    expect(testId(w, "onboarding-next").attributes("disabled")).toBeUndefined();

    await testId(w, "onboarding-next").trigger("click");
    expect(w.emitted("continue")).toHaveLength(1);
  });

  it("closes its guide when it unmounts, so polling stops", async () => {
    const w = mountCheck({}, freshAssistants());
    await flushPromises();
    const store = useAssistantStore();
    expect(store.guides).toEqual(["opencode"]);

    w.unmount();
    expect(store.guides).toEqual([]);
  });

  it("walks back through the steps", async () => {
    const w = mountCheck();
    await toAssistant(w);

    // An icon button, named for screen readers.
    expect(testId(w, "onboarding-back").attributes("aria-label")).toBe("Back");
    await testId(w, "onboarding-back").trigger("click");
    await flushPromises();
    expect(active(w, "onboarding-step-site")).toBe(true);
    expect(w.findAll("[data-step]")).toHaveLength(1);

    await testId(w, "onboarding-back").trigger("click");
    await flushPromises();
    expect(active(w, "onboarding-step-github")).toBe(true);
    expect(w.findAll("[data-step]")).toHaveLength(1);
    expect(w.find("[data-testid='onboarding-back']").exists()).toBe(false);
  });

  it("moves focus to the new step's heading once it has faded in", async () => {
    const w = mountCheck({}, status(), { transition: false });
    await toAssistant(w);

    await testId(w, "onboarding-back").trigger("click");
    await vi.waitFor(() => {
      expect(document.activeElement).toBe(testId(w, "onboarding-step-site").get("h1").element);
    });
  });

  it("lets a completed dot jump back", async () => {
    const w = mountCheck();
    await toAssistant(w);

    await testId(w, "onboarding-dot-1").trigger("click");
    await flushPromises();
    expect(active(w, "onboarding-step-github")).toBe(true);
  });
});

describe("onboarding copy and failures", () => {
  it("never shows developer words in any step", async () => {
    const banned = /\b(agent|cli|acp|sdk|npx|path|runtime)\b|vibe coding/i;

    // Signed out: the welcome and its GitHub guide.
    const welcome = mountCheck({}, status({ githubSignedIn: false }));
    await flushPromises();
    expect(welcome.text()).not.toMatch(banned);
    welcome.unmount();

    // Signed in with everything ready: walk each of the three steps.
    const w = mountCheck();
    await toGithub(w);
    expect(w.text()).not.toMatch(banned);

    await toSite(w);
    expect(w.text()).not.toMatch(banned);

    await toAssistant(w);
    expect(active(w, "onboarding-step-assistant")).toBe(true);
    expect(w.text()).not.toMatch(banned);
  });

  it("shows a friendly message, not the raw error, when the check fails", async () => {
    const w = mountCheck({}, async () => {
      throw new NetworkError("cannot reach daemon at http://127.0.0.1:7800");
    });
    await flushPromises();

    expect(toastMock.error).toHaveBeenCalledWith(
      "We couldn't check your setup just now",
      expect.objectContaining({ description: "Make sure orso is still running, then check again." }),
    );
    expect(JSON.stringify(toastMock.error.mock.calls)).not.toContain("127.0.0.1");
    expect(w.text()).not.toContain("cannot reach daemon");
    expect(w.text()).not.toContain("127.0.0.1");
  });
});

const ASTRO: Template = { id: "astro-starter", name: "Astro", description: "A blog-ready Astro site.", framework: "astro" };
const EXISTING: Project = { id: "blog", name: "Blog", port: 4000, devserver: "ready", autoApprove: false, repo: null };
const DOWNLOAD_FAILED = "Couldn't download the astro-starter template. Check your connection and try again.";

/** Onboarding with everything ready, and the daemon's project list `list` (onboarding loads it). */
async function mountWithProjects(list: Project[], api: Record<string, unknown> = {}) {
  const w = mountCheck({ listProjects: vi.fn(async () => list), templates: vi.fn(async () => ({ templates: [ASTRO] })), ...api });
  await toAssistant(w);
  return w;
}

const buttonNamed = (w: ReturnType<typeof mount>, name: string) => {
  const b = w.findAll("button").find((x) => x.text().trim() === name);
  expect(b, `button "${name}"`).toBeDefined();
  return b!;
};

/** The radio control of the option card whose label is `name`. */
const radioNamed = (w: ReturnType<typeof mount>, name: string) => {
  const item = w.findAll("[data-slot='item']").find((i) => i.text().includes(name));
  expect(item, `option "${name}"`).toBeDefined();
  return item!.get("[role='radio']");
};

describe("onboarding step 4: your first site", () => {
  // F6.1
  it("with no projects, Continue on the assistant step opens 'Your first site' with its two choices", async () => {
    const w = await mountWithProjects([]);
    expect(testId(w, "onboarding-next").text()).toBe("Continue");
    expect(w.findAll("[data-testid^='onboarding-dot-']")).toHaveLength(4);

    await testId(w, "onboarding-next").trigger("click");
    await flushPromises();

    expect(w.emitted("continue")).toBeUndefined();
    expect(active(w, "onboarding-step-first-site")).toBe(true);
    const step = testId(w, "onboarding-step-first-site");
    expect(step.get("h1").text()).toContain("Your first site");
    // Two radio cards, neither picked yet.
    const choices = step.findAll("[role='radio']");
    expect(choices).toHaveLength(2);
    for (const name of ["Start from a template", "Use a GitHub repository"]) {
      expect(radioNamed(w, name).attributes("aria-checked")).toBe("false");
    }
    expect(testId(w, "onboarding-dot-4").attributes("aria-current")).toBe("step");
  });

  // F6.4
  it("Skip for now leaves onboarding on the Projects screen, as Start building does", async () => {
    const w = await mountWithProjects([]);
    // Reopened from Settings → "Setup guide", the page underneath is Settings.
    await w.vm.$router.push("/settings");
    await testId(w, "onboarding-next").trigger("click");
    await flushPromises();

    await buttonNamed(w, "Skip for now").trigger("click");
    await flushPromises();
    expect(w.emitted("continue")).toHaveLength(1);
    // Closes on the Projects screen: no project page was pushed.
    expect(w.vm.$router.currentRoute.value.path).toBe("/");
  });

  // F6.5
  it("with a project already, there is no 4th step and the assistant step ends with Start building", async () => {
    const w = await mountWithProjects([EXISTING]);

    expect(testId(w, "onboarding-next").text()).toBe("Start building");
    expect(w.findAll("[data-testid^='onboarding-dot-']")).toHaveLength(3);
    await testId(w, "onboarding-next").trigger("click");
    await flushPromises();

    expect(w.emitted("continue")).toHaveLength(1);
    expect(w.find("[data-testid='onboarding-step-first-site']").exists()).toBe(false);
  });

  // F6.6
  it("a failed template download shows the error and keeps onboarding open", async () => {
    const createProject = vi.fn(async () => {
      throw new ApiError("GITHUB_ERR", DOWNLOAD_FAILED, 502);
    });
    const w = await mountWithProjects([], { createProject });
    await testId(w, "onboarding-next").trigger("click");
    await flushPromises();

    await radioNamed(w, "Start from a template").trigger("click");
    await flushPromises();
    expect(radioNamed(w, "Start from a template").attributes("aria-checked")).toBe("true");
    await testId(w, "template-astro-starter").trigger("click");
    await flushPromises();
    const input = document.body.querySelector<HTMLInputElement>("input[aria-label='Project name']");
    expect(input, "the New project dialog's name field").not.toBeNull();
    input!.value = "Offline Site";
    input!.dispatchEvent(new Event("input"));
    await flushPromises();
    document.body.querySelector<HTMLFormElement>("#new-project-form")?.dispatchEvent(new Event("submit", { cancelable: true }));
    await flushPromises();

    expect(createProject).toHaveBeenCalledExactlyOnceWith("Offline Site", "astro-starter");
    expect(document.body.querySelector("[role='dialog'] [role='alert']")?.textContent?.trim()).toBe(DOWNLOAD_FAILED);
    expect(w.emitted("continue")).toBeUndefined();
    expect(active(w, "onboarding-step-first-site")).toBe(true);
    expect(w.vm.$router.currentRoute.value.path).toBe("/");
  });

  // Create-repo spec F2.7: the wizard uses the same dialog, so its site goes to GitHub too.
  it.each(["Open site", "Retry"])("F2.7: offers the first site a repository too, and when GitHub refuses, waits for %s", async (choice) => {
    const site: Project = { ...EXISTING, id: "first-site", name: "First Site" };
    const repo = "ada/first-site";
    const createGithubRepo = vi
      .fn()
      .mockRejectedValueOnce(new ApiError("SANDBOX", "no", 403, { reason: "create_not_allowed" }))
      .mockResolvedValueOnce({ fullName: repo, private: true, defaultBranch: "main", canPush: true, pushedAt: null });
    const connectProject = vi.fn(async () => ({ project: { ...site, repo }, uploaded: true }));
    const w = await mountWithProjects([], {
      githubStatus: vi.fn(async () => signedIn),
      createProject: vi.fn(async () => site),
      createGithubRepo,
      connectProject,
    });
    await testId(w, "onboarding-next").trigger("click");
    await flushPromises();
    await radioNamed(w, "Start from a template").trigger("click");
    await flushPromises();
    await testId(w, "template-astro-starter").trigger("click");
    await flushPromises();
    expect(document.body.querySelector("[role='dialog'] [role='checkbox']")?.getAttribute("aria-checked")).toBe("true");
    const input = document.body.querySelector<HTMLInputElement>("input[aria-label='Project name']")!;
    input.value = "First Site";
    input.dispatchEvent(new Event("input"));
    await flushPromises();
    document.body.querySelector<HTMLFormElement>("#new-project-form")!.dispatchEvent(new Event("submit", { cancelable: true }));
    await flushPromises();

    expect(createGithubRepo).toHaveBeenCalledExactlyOnceWith("first-site", true);
    expect(document.body.querySelector("[role='dialog'] [role='alert']")?.textContent).toContain("needs your permission");
    expect(w.emitted("continue")).toBeUndefined();
    expect(active(w, "onboarding-step-first-site")).toBe(true);

    const next = [...document.body.querySelectorAll<HTMLButtonElement>("[role='dialog'] button")].find(
      (b) => b.textContent?.trim() === choice,
    );
    next!.click();
    await flushPromises();
    expect(connectProject).toHaveBeenCalledTimes(choice === "Retry" ? 1 : 0);
    expect(w.vm.$router.currentRoute.value.path).toMatch(/^\/p\/first-site/);
    expect(w.emitted("continue")).toHaveLength(1);
  });
});

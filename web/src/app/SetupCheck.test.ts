// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from "vitest";
import { enableAutoUnmount, flushPromises, mount } from "@vue/test-utils";
import { nextTick } from "vue";
import { createPinia, setActivePinia } from "pinia";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";
import { ApiError, NetworkError } from "@/core/api";
import type { RuntimeStatus, SetupProvider, SetupStatus } from "@/core/types";

const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
const hTerm = vi.hoisted(() => ({
  run: vi.fn(),
  emitExit: null as null | ((command: string, code: number | null) => void),
}));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));
vi.mock("@/app/SetupTerminal.vue", async () => {
  const { defineComponent, h, ref } = await import("vue");
  return {
    default: defineComponent({
      name: "SetupTerminal",
      props: { label: { type: String, default: null } },
      setup(_, { expose, emit }) {
        const state = ref<"idle" | "running" | "done" | "failed">("idle");
        function run(command: string) {
          hTerm.run(command);
          state.value = "running";
          emit("status", "running", `Running ${command}`);
        }
        hTerm.emitExit = (command, code) => emit("exit", command, code);
        expose({ run, state });
        return () => h("div", { "data-testid": "setup-terminal" });
      },
    }),
  };
});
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
  providers: [provider("opencode", { freeModels: true, signedIn: null })],
  projectsDir: "/Users/ada/orso-projects",
  ...over,
});

const freshProviders = () => ["opencode", "claude", "codex", "cursor"].map(freshProvider);

/** A brand-new user: nothing set up, signed out of GitHub. */
const fresh = (): SetupStatus =>
  status({ githubSignedIn: false, node: notDownloaded(), providers: freshProviders() });

/** GitHub and the site builder done: setup opens on the assistant, the last step. */
const assistantLeft = (): SetupStatus => status({ providers: freshProviders() });

const signedOut = { configured: true, deviceFlow: true, source: null, user: null };

function mountCheck(
  api: Record<string, unknown> = {},
  value: SetupStatus | (() => Promise<SetupStatus>) = status(),
) {
  h.daemon = createFakeDaemon({
    setupStatus: vi.fn(typeof value === "function" ? value : async () => value),
    // Keep the status authoritative: the empty runtime snapshot merges nothing over it.
    setupRuntimes: vi.fn(async () => ({ providers: [] })),
    githubStatus: vi.fn(async () => signedOut),
    ...api,
  });
  setActivePinia(createPinia());
  return mount(SetupCheck, { attachTo: document.body });
}

const testId = (w: ReturnType<typeof mount>, id: string) =>
  w.get(`[data-testid='${id}']`);

/** Whether a step is on the page and is the active one. */
function active(w: ReturnType<typeof mount>, id: string): boolean {
  const step = w.find(`[data-testid='${id}']`);
  return step.exists() && step.attributes("data-active") === "true";
}

/** To step 2 through its dot, for fixtures that already reached it (GitHub signed in). */
async function toSite(w: ReturnType<typeof mount>) {
  await flushPromises();
  if (active(w, "onboarding-step-site")) return;
  await testId(w, "onboarding-dot-2").trigger("click");
  await flushPromises();
}

/** Back to step 1, which is always reachable. */
async function toGithub(w: ReturnType<typeof mount>) {
  await flushPromises();
  if (active(w, "onboarding-step-github")) return;
  await testId(w, "onboarding-dot-1").trigger("click");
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

describe("onboarding order: GitHub, site builder, assistant", () => {
  it("opens a brand-new user on GitHub, step 1 of 3", async () => {
    const w = mountCheck({}, fresh());
    await flushPromises();

    expect(testId(w, "onboarding-step-github").attributes("data-step")).toBe("1");
    expect(active(w, "onboarding-step-github")).toBe(true);
    expect(w.find("[data-testid='onboarding-step-site']").exists()).toBe(false);
    expect(w.find("[data-testid='onboarding-step-assistant']").exists()).toBe(false);
    expect(testId(w, "onboarding-dot-1").attributes("aria-current")).toBe("step");
    expect(testId(w, "onboarding-dot-2").attributes("disabled")).toBeDefined();
    expect(testId(w, "onboarding-dot-3").attributes("disabled")).toBeDefined();
    expect(testId(w, "onboarding-next").text()).toBe("Continue");
    expect(["1", "2", "3"].map((n) => testId(w, `onboarding-dot-${n}`).attributes("aria-label"))).toEqual([
      "Step 1 of 3: GitHub",
      "Step 2 of 3: Site builder",
      "Step 3 of 3: Assistant",
    ]);
    // orso's own sign-in (as in the /try demo): the device-flow button is on step 1.
    expect(w.find("[data-testid='github-guide-sign-in-button']").exists()).toBe(true);
  });

  it("keeps GitHub optional: Skip for now and Continue both go on to the site builder", async () => {
    const w = mountCheck({}, fresh());
    await flushPromises();
    expect(testId(w, "onboarding-next").attributes("disabled")).toBeUndefined();

    await testId(w, "onboarding-github-skip").trigger("click");
    await flushPromises();
    expect(testId(w, "onboarding-step-site").attributes("data-step")).toBe("2");
    expect(active(w, "onboarding-step-site")).toBe(true);
    expect(testId(w, "onboarding-next").text()).toBe("Continue");
    expect(w.emitted("continue")).toBeUndefined();

    const again = mountCheck({}, fresh());
    await flushPromises();
    await testId(again, "onboarding-next").trigger("click");
    await flushPromises();
    expect(active(again, "onboarding-step-site")).toBe(true);
    expect(again.emitted("continue")).toBeUndefined();
  });

  it("after GitHub is skipped, a finished site builder still moves on to the assistant", async () => {
    const w = mountCheck({}, status({ githubSignedIn: false, node: notDownloaded() }));
    await flushPromises();
    await testId(w, "onboarding-github-skip").trigger("click");
    await flushPromises();

    h.daemon.emit({ type: "setup.runtime", runtime: "node", phase: "ready", version: "24.0.0", source: "managed" });
    await flushPromises();
    expect(active(w, "onboarding-step-assistant")).toBe(true);
  });

  it("starts on the site builder once GitHub is signed in", async () => {
    const w = mountCheck({}, status({ node: notDownloaded(), providers: freshProviders() }));
    await flushPromises();
    expect(active(w, "onboarding-step-site")).toBe(true);
    expect(w.find("[data-testid='onboarding-step-assistant']").exists()).toBe(false);
  });

  it("counts an in-app GitHub sign-in the status hasn't caught up with yet", async () => {
    const w = mountCheck(
      { githubStatus: vi.fn(async () => ({ ...signedOut, user: { login: "ada", name: null, avatarUrl: null } })) },
      status({ githubSignedIn: false, node: notDownloaded(), providers: freshProviders() }),
    );
    await flushPromises();
    expect(active(w, "onboarding-step-site")).toBe(true);
  });

  it("starts on the assistant once GitHub and the site builder are done", async () => {
    const w = mountCheck({}, assistantLeft());
    await flushPromises();
    expect(testId(w, "onboarding-step-assistant").attributes("data-step")).toBe("3");
    expect(active(w, "onboarding-step-assistant")).toBe(true);
    expect(testId(w, "onboarding-dot-3").attributes("aria-current")).toBe("step");
  });

  it("waits on the assistant, then finishes with Start building", async () => {
    let next = assistantLeft();
    const w = mountCheck({ setupStatus: vi.fn(async () => next) }, async () => next);
    await flushPromises();
    expect(testId(w, "onboarding-next").attributes("disabled")).toBeDefined();

    next = status();
    await testId(w, "assistant-guide-recheck-opencode").trigger("click");
    await flushPromises();
    expect(active(w, "onboarding-step-assistant")).toBe(true);
    expect(testId(w, "onboarding-next").text()).toContain("Start building");
    expect(testId(w, "onboarding-next").attributes("disabled")).toBeUndefined();
    await testId(w, "onboarding-next").trigger("click");
    expect(w.emitted("continue")).toHaveLength(1);
  });
});

describe("onboarding step 3: assistant", () => {
  it("renders four cards, OpenCode selected, with its install guide and no download button", async () => {
    const w = mountCheck({}, assistantLeft());
    await flushPromises();

    expect(active(w, "onboarding-step-assistant")).toBe(true);
    expect(w.text()).toContain("Set up your assistant.");
    expect(w.text()).toContain(
      "Pick the assistant that makes changes to your site, then set it up in Terminal. OpenCode is free to start; the others use the account you already have.",
    );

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
    expect(testId(w, "onboarding-next").attributes("disabled")).toBeDefined();
    expect(w.findAll("[data-testid^='onboarding-dot-']")).toHaveLength(3);
    expect(testId(w, "onboarding-dot-3").attributes("aria-current")).toBe("step");
    expect(w.find("[data-testid='onboarding-skip']").exists()).toBe(true);
  });

  it("switches the guide with the selection, and polls only for the selected assistant", async () => {
    const w = mountCheck({}, assistantLeft());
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

  it("runs a command only when its Run button is clicked, not when an assistant is picked", async () => {
    const w = mountCheck({}, assistantLeft());
    await flushPromises();

    await radio(w, "onboarding-provider-claude").trigger("click");
    await flushPromises();
    expect(hTerm.run).not.toHaveBeenCalled();

    await testId(w, "assistant-guide-copy-install-claude-run").trigger("click");
    await flushPromises();
    expect(hTerm.run).toHaveBeenCalledTimes(1);
    expect(hTerm.run).toHaveBeenCalledWith("curl -fsSL https://claude.ai/install.sh | bash");
  });

  it("does not start the sign-in command by itself when the install finishes", async () => {
    let next = status({ providers: [freshProvider("opencode")] });
    const setupStatus = vi.fn(async () => next);
    const w = mountCheck({ setupStatus }, async () => next);
    await flushPromises();

    await testId(w, "assistant-guide-copy-install-opencode-run").trigger("click");
    await flushPromises();
    expect(hTerm.run).toHaveBeenCalledTimes(1);

    // The daemon now sees OpenCode installed but signed out.
    next = status({
      providers: [provider("opencode", { freeModels: true, signedIn: false, chatReady: false })],
    });
    hTerm.emitExit?.("curl -fsSL https://opencode.ai/v2/install | bash", 0);
    await flushPromises();

    expect(testId(w, "assistant-guide-sign-in-opencode").text()).toContain("opencode auth login");
    expect(hTerm.run).toHaveBeenCalledTimes(1);
    expect(hTerm.run).not.toHaveBeenCalledWith("opencode auth login");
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
  });

  it("enables Start building once the user finishes in Terminal and the check sees it", async () => {
    let next = status({
      providers: [freshProvider("opencode"), provider("claude", { signedIn: false, chatReady: false })],
    });
    const setupStatus = vi.fn(async () => next);
    const w = mountCheck({ setupStatus }, async () => next);
    await flushPromises();
    await radio(w, "onboarding-provider-claude").trigger("click");
    await flushPromises();
    expect(w.find("[data-testid='onboarding-step-assistant']").exists()).toBe(true);

    next = status({
      providers: [freshProvider("opencode"), provider("claude", { signedIn: true, chatReady: true })],
    });
    await testId(w, "assistant-guide-recheck-claude").trigger("click");
    await flushPromises();

    expect(testId(w, "onboarding-next").text()).toContain("Start building");
    expect(testId(w, "onboarding-next").attributes("disabled")).toBeUndefined();
    expect(useAssistantStore().guides).toEqual([]);
  });

  it("lets the user go back and pick a ready assistant without a guide", async () => {
    const w = mountCheck(
      {},
      status({
        providers: [
          provider("opencode", { freeModels: true, signedIn: null }),
          provider("claude", { runtime: runtime({ source: "system" }), signedIn: true, chatReady: true }),
        ],
      }),
    );
    await flushPromises();

    // Everything is done, so the form opens on the last step; pick another assistant there.
    expect(active(w, "onboarding-step-assistant")).toBe(true);

    await radio(w, "onboarding-provider-claude").trigger("click");
    await flushPromises();
    expect(radio(w, "onboarding-provider-claude").attributes("aria-checked")).toBe("true");
    expect(w.find("[data-testid^='assistant-guide-']").exists()).toBe(false);
    expect(testId(w, "onboarding-next").attributes("disabled")).toBeUndefined();
  });

  it("with everything done, opens on the last step and keeps the done steps above", async () => {
    const w = mountCheck();
    await flushPromises();

    expect(active(w, "onboarding-step-assistant")).toBe(true);
    // Done steps stay above in the scroll, but aren't the active one.
    expect(testId(w, "onboarding-step-github").attributes("data-active")).toBeUndefined();
    expect(testId(w, "onboarding-step-site").attributes("data-active")).toBeUndefined();
  });

  it("stops on the site builder before a connected OpenCode", async () => {
    const w = mountCheck(
      {},
      status({
        providers: [provider("opencode", { freeModels: true, signedIn: null })],
        node: notDownloaded(),
      }),
    );
    await flushPromises();

    expect(testId(w, "onboarding-step-site").attributes("data-active")).toBe("true");
    expect(w.find("[data-testid='onboarding-step-assistant']").exists()).toBe(false);
    expect(w.text()).toContain("Add the site builder.");
  });

  it("rechecks from the guide and skips setup", async () => {
    let next = assistantLeft();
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
    expect(testId(w, "onboarding-next").text()).toContain("Start building");

    await testId(w, "onboarding-skip").trigger("click");
    expect(w.emitted("continue")).toHaveLength(1);
  });

  it("closes its guide when it unmounts, so polling stops", async () => {
    const w = mountCheck({}, assistantLeft());
    await flushPromises();
    const store = useAssistantStore();
    expect(store.guides).toEqual(["opencode"]);

    w.unmount();
    expect(store.guides).toEqual([]);
  });
});

describe("onboarding step 2: site builder", () => {
  it("gates Continue on the site builder and downloads it", async () => {
    const downloadRuntime = vi.fn(async () => runtime({ phase: "downloading", progress: 0 }));
    const cancelRuntime = vi.fn(async () => notDownloaded());
    const w = mountCheck(
      { downloadRuntime, cancelRuntime },
      status({
        providers: [provider("opencode", { freeModels: true, signedIn: null })],
        node: notDownloaded(),
      }),
    );
    await flushPromises();

    await toSite(w);
    expect(w.text()).toContain("Add the site builder.");
    expect(w.text()).toContain(
      "orso uses this to install packages and preview your site. It is downloaded once.",
    );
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

    // The assistant is ready too, so the form moves on to the last step.
    expect(active(w, "onboarding-step-assistant")).toBe(true);
  });

  it("retries a failed site-builder download", async () => {
    const retryRuntime = vi.fn(async () => runtime({ phase: "downloading", progress: 1 }));
    const w = mountCheck(
      { retryRuntime },
      status({
        providers: [provider("opencode", { freeModels: true, signedIn: null })],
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
    status({ providers: [provider("opencode", { freeModels: true, signedIn: null })], node }),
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
  it("doesn't skip to the assistant on the shell's status when the runtime snapshot can't load and git is missing", async () => {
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
      providers: [provider("opencode", { freeModels: true, signedIn: null })],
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

describe("onboarding step 1: GitHub", () => {
  it("keeps GitHub optional and skips it to the site builder", async () => {
    const w = mountCheck();
    await flushPromises();
    await toGithub(w);

    expect(w.text()).toContain("Connect GitHub.");
    expect(w.text()).toContain(
      "Share previews and publish when you are ready. You can do this later.",
    );
    expect(w.find("[data-testid='onboarding-github-account']").exists()).toBe(true);

    await testId(w, "onboarding-github-skip").trigger("click");
    await flushPromises();
    expect(active(w, "onboarding-step-site")).toBe(true);
    expect(w.emitted("continue")).toBeUndefined();
  });

  it("with orso's own sign-in, has no GitHub tools row and no gh install step", async () => {
    const w = mountCheck({}, status({ gh: false, githubSignedIn: false }));
    await flushPromises();
    await toGithub(w);

    expect(w.find("[data-testid='onboarding-github-tools']").exists()).toBe(false);
    expect(w.find("[data-testid='github-guide-install']").exists()).toBe(false);
    expect(w.find("[data-testid='github-guide-sign-in-button']").exists()).toBe(true);
  });

  it("without orso's own sign-in, asks for the GitHub tools", async () => {
    const w = mountCheck(
      { githubStatus: vi.fn(async () => ({ ...signedOut, deviceFlow: false })) },
      status({ gh: false, githubSignedIn: false }),
    );
    await flushPromises();
    await toGithub(w);

    expect(w.find("[data-testid='onboarding-github-tools']").exists()).toBe(true);
    expect(w.find("[data-testid='github-guide-install']").exists()).toBe(true);
  });

  it("F1.6: has no Git row and no xcode-select command, even when the Mac has no git", async () => {
    const w = mountCheck({ githubStatus: vi.fn(async () => ({ ...signedOut, deviceFlow: false })) }, status({ git: false, gh: false, githubSignedIn: false }));
    await flushPromises();
    await toGithub(w);

    const step = testId(w, "onboarding-step-github");
    expect(step.find("[data-testid='onboarding-git']").exists()).toBe(false);
    expect(step.find("[data-testid='github-guide-git']").exists()).toBe(false);
    expect(step.text()).not.toContain("xcode-select");
    expect(step.text()).not.toContain("Install Git");
    // The GitHub tools and sign-in steps are still there.
    expect(testId(w, "github-guide-install").text()).toContain("brew install gh");
  });

  it("guides the GitHub sign-in in Terminal when the account is missing", async () => {
    const w = mountCheck({ githubStatus: vi.fn(async () => ({ ...signedOut, deviceFlow: false })) }, status({ githubSignedIn: false }));
    await flushPromises();
    await toGithub(w);

    expect(testId(w, "onboarding-github-account").text()).toContain(
      "Sign in so orso can open your sites and share your changes.",
    );
    // No in-app sign-in: the guide shows gh's own command instead.
    expect(w.find("[data-testid='setup-sign-in']").exists()).toBe(false);
    expect(testId(w, "github-guide-install").attributes("data-done")).toBe("true");
    expect(testId(w, "github-guide-sign-in").text()).toContain("gh auth login --web");
  });

  it("hides the GitHub guide once Git, gh and the account are all ready", async () => {
    const w = mountCheck({}, status());
    await flushPromises();
    await toGithub(w);
    expect(w.find("[data-testid='github-guide']").exists()).toBe(false);
  });

  it("walks back through the steps", async () => {
    const w = mountCheck();
    await flushPromises();
    expect(active(w, "onboarding-step-assistant")).toBe(true);

    await testId(w, "onboarding-back").trigger("click");
    await flushPromises();
    expect(active(w, "onboarding-step-site")).toBe(true);

    await testId(w, "onboarding-back").trigger("click");
    await flushPromises();
    expect(active(w, "onboarding-step-github")).toBe(true);
    expect(testId(w, "onboarding-back").attributes("disabled")).toBeDefined();
  });

  it("stays on a step the user went back to when a recheck comes in", async () => {
    const w = mountCheck();
    await flushPromises();
    await testId(w, "onboarding-dot-1").trigger("click");
    await flushPromises();

    await testId(w, "setup-recheck").trigger("click");
    await flushPromises();
    expect(active(w, "onboarding-step-github")).toBe(true);
  });

  it("lets a completed dot jump back", async () => {
    const w = mountCheck();
    await flushPromises();

    await testId(w, "onboarding-dot-1").trigger("click");
    await flushPromises();
    expect(active(w, "onboarding-step-github")).toBe(true);
  });
});

describe("onboarding copy and failures", () => {
  it("never shows developer words in any step", async () => {
    const w = mountCheck();
    await flushPromises();

    const banned = /\b(agent|cli|acp|sdk|npx|path|runtime)\b|vibe coding/i;
    expect(w.text()).not.toMatch(banned);

    // Everything is done, so all three steps are on the page.
    for (const id of ["github", "site", "assistant"]) {
      expect(w.find(`[data-testid='onboarding-step-${id}']`).exists()).toBe(true);
    }

    // A brand-new user's first screen: signed out, with the GitHub sign-in guide.
    const first = mountCheck({}, fresh());
    await flushPromises();
    expect(first.find("[data-testid='github-guide']").exists()).toBe(true);
    expect(first.text()).not.toMatch(banned);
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

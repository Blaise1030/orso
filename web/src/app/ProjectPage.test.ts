// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { clearBinding, resetOverrides, setBinding } from "@/lib/keybindings";
import { useChatPanelLayout } from "@/lib/chatPanelLayout";
import { flushPromises, mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { createMemoryHistory, createRouter, type Router } from "vue-router";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";
import { readText } from "@/test/readText";
import type { Project } from "@/core/types";
import { useProjectsStore } from "@/modules/projects";
import { useChangesStore } from "@/modules/changes";
import { useAgentOutboxStore, useChatStore } from "@/modules/chat";
import { routes } from "@/router";

const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon, toastError: vi.fn(), toastInfo: vi.fn(), openChat: vi.fn(), toggleChat: vi.fn(), toggleFloating: vi.fn() }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));
vi.mock("@/lib/toast", () => ({ toast: { error: h.toastError, info: h.toastInfo, dismiss: vi.fn() } }));

import CoachMarks from "./CoachMarks.vue";
import ProjectPage from "./ProjectPage.vue";
import { setFeature } from "@/lib/features";

const project = (id: string): Project => ({
  id,
  name: `Site ${id}`,
  port: 4000,
  devserver: "ready",
  autoApprove: false,
  repo: null,
});

// The page's children have their own tests; stubs keep this one about routing.
const stubs = {
  Shell: {
    props: ["showChat", "hideTopBar"],
    methods: { openChat: () => h.openChat(), toggleChat: () => h.toggleChat() },
    template:
      "<div data-testid='shell' :data-show-chat='showChat' :data-hide-top-bar='hideTopBar'><slot name='rail' /><slot v-if='!hideTopBar' name='menubar' /><slot name='workspace' /><slot name='chat' /><slot name='floating-agent' /></div>",
  },
  EditorMenubar: { props: ["projectId"], template: "<div data-testid='branch-menubar' />" },
  ProjectPageHeading: {
    props: ["title", "icon", "description"],
    template:
      "<div data-testid='page-heading'><span v-if='icon' data-testid='page-heading-icon'>{{ icon }}</span><h1>{{ title }}</h1><p v-if='description'>{{ description }}</p></div>",
  },
  ProjectRail: { template: "<div data-testid='project-rail'><slot name='start' /><slot name='footer' /></div>" },
  ChangesBranchPicker: { template: "<div data-testid='changes-menu' />" },
  GetLatestButton: { template: "<div data-testid='get-latest' />" },
  TaskActions: { template: "<div data-testid='task-actions' />" },
  // Shows what the real tooltip is given: its text and keys.
  UTooltip: { props: ["text", "kbds"], template: `<div :data-tooltip="text" :data-kbds="(kbds ?? []).join(' ')"><slot /></div>` },
  ChangePanel: { template: "<div data-testid='change-panel-trigger' />" },
  Workspace: { props: ["project"], template: "<div data-testid='workspace'>{{ project.id }}</div>" },
  AgentPanel: {
    props: ["projectId"],
    template: "<div data-testid='chat'>{{ projectId }}</div>",
  },
  AgentFloatingHost: { methods: { toggle: () => h.toggleFloating() }, template: "<div data-testid='floating-host' />" },
  GithubAccount: { template: "<div data-testid='github-account' />" },
};

const setupStatus = () => ({ git: false, gh: true, githubSignedIn: true, providers: [], projectsDir: "/p" });
/** The daemon's setup answers while orso's own git downloads, `progress`% in. */
function gitDownloading(progress: number) {
  return {
    setupStatus: vi.fn(async () => setupStatus()),
    setupRuntimes: vi.fn(async () => ({
      node: null,
      git: { phase: "downloading", version: null, source: null, progress, message: null },
      providers: [],
    })),
  };
}

/** The daemon runs the system git (Linux): nothing to wait for. */
const systemGit = {
  setupStatus: vi.fn(async () => setupStatus()),
  setupRuntimes: vi.fn(async () => ({ node: null, git: null, providers: [] })),
};

let router: Router;
// A mounted page keeps its key handlers until it is unmounted, so every page is unmounted after its test.
const pages: { unmount(): void }[] = [];

async function mountAt(path: string, api: Record<string, unknown> = {}, unstubbed: Record<string, boolean> = {}) {
  h.daemon = createFakeDaemon({ listProjects: vi.fn(async () => [project("a")]), ...systemGit, ...api });
  setActivePinia(createPinia());
  router = createRouter({ history: createMemoryHistory(), routes });
  await router.push(path);
  const id = router.currentRoute.value.params.id as string;
  const w = mount(ProjectPage, { props: { id }, global: { plugins: [router], stubs: { ...stubs, ...unstubbed } } });
  pages.push(w);
  await useProjectsStore().load();
  await flushPromises();
  return w;
}

beforeEach(() => {
  // These cover the docked chat; floating is the default.
  localStorage.setItem("orso.chat.panelLayout", "sidebar");
  h.toastError.mockClear();
  h.toastInfo.mockClear();
  h.openChat.mockClear();
  h.toggleChat.mockClear();
  h.toggleFloating.mockClear();
  resetOverrides();
  vi.stubGlobal("navigator", { platform: "MacIntel", userAgent: "" });
});

afterEach(() => {
  setFeature("plugins", false);
  pages.splice(0).forEach((w) => w.unmount());
  vi.unstubAllGlobals();
  // The layout is shared across tests: the floating ones must not leave it floating.
  useChatPanelLayout().set("sidebar");
});

const press = (init: KeyboardEventInit) => {
  const e = new KeyboardEvent("keydown", { bubbles: true, cancelable: true, ...init });
  window.dispatchEvent(e);
  return e;
};
const modN = { key: "n", code: "KeyN", metaKey: true };
const modJ = { key: "j", code: "KeyJ", metaKey: true };

describe("ProjectPage", () => {
  it("shows get latest beside the picker on the live site only: a task has it in its menu", async () => {
    const w = await mountAt("/p/a/preview");
    const changes = useChangesStore();
    expect(w.find("[data-testid='leave-task']").exists()).toBe(false);
    // On the live site it pulls GitHub's main into your copy.
    expect(w.get("[data-testid='changes-menu']").element.nextElementSibling?.getAttribute("data-testid")).toBe("get-latest");
    expect(w.get("[data-testid='shell']").classes()).not.toContain("shell-in-task");

    changes.active = { branch: "content/pricing", title: "Pricing refresh" };
    await flushPromises();
    expect(w.find("[data-testid='get-latest']").exists()).toBe(false);
    // The frame around the inset takes the task tint only inside a task.
    expect(w.get("[data-testid='shell']").classes()).toContain("shell-in-task");
    expect(w.find("[data-testid='leave-task']").exists()).toBe(false);
  });

  it("watches only the open project's files: switching moves the watch, leaving drops it", async () => {
    const w = await mountAt("/p/a");
    expect(h.daemon.watched).toEqual(["a"]);
    await w.setProps({ id: "b" });
    expect(h.daemon.watched).toEqual(["a", "b"]);
    w.unmount();
    pages.splice(pages.indexOf(w), 1);
    expect(h.daemon.watched).toEqual(["a", "b", null]);
  });

  it("shows the project named by the route", async () => {
    const w = await mountAt("/p/a");
    expect(w.find("[data-testid='workspace']").text()).toBe("a");
    expect(w.find("[data-testid='chat']").text()).toBe("a");
    expect(router.currentRoute.value.path).toBe("/p/a/preview");
  });

  it("asks before setup when the project needs orso.json", async () => {
    h.daemon = createFakeDaemon({
      listProjects: vi.fn(async () => [{ ...project("a"), devserver: "needsSetup" as const }]),
    });
    setActivePinia(createPinia());
    router = createRouter({ history: createMemoryHistory(), routes });
    await router.push("/p/a");
    const w = mount(ProjectPage, {
      props: { id: "a" },
      global: {
        plugins: [router],
        stubs: {
          ...stubs,
          ProjectSetupPrompt: {
            props: ["projectId"],
            template: "<div data-testid='project-setup-prompt'>{{ projectId }}</div>",
          },
        },
      },
    });
    pages.push(w);
    await useProjectsStore().load();
    await flushPromises();
    expect(w.find("[data-testid='project-setup-prompt']").text()).toBe("a");
    expect(w.find("[data-testid='workspace']").exists()).toBe(false);
    expect(w.find("[data-testid='chat']").exists()).toBe(false);
  });

  it("shows the agent beside the design editor", async () => {
    const w = await mountAt("/p/a/design");
    expect(w.find("[data-testid='shell']").attributes("data-show-chat")).toBe("true");
  });

  it("sizes the docked chat toggle like the other rail controls", async () => {
    const w = await mountAt("/p/a/preview");
    const toggle = w.get("[data-testid='chat-toggle']");
    expect(toggle.classes()).toContain("size-7");
    expect(toggle.classes()).not.toContain("size-9");
  });

  it("shows the chat key on the docked chat toggle, and follows a changed key (F3.1, F3.3)", async () => {
    const w = await mountAt("/p/a/preview");
    const tip = () => w.get("[data-testid='chat-toggle']").element.closest("[data-tooltip]") as HTMLElement;
    expect(tip().dataset.tooltip).toBe("Hide chat");
    expect(tip().dataset.kbds).toBe("⌘J");
    setBinding("chat", "Mod+Shift+K");
    await flushPromises();
    expect(tip().dataset.kbds).toBe("⇧⌘K");
    clearBinding("chat");
    await flushPromises();
    expect(tip().dataset.kbds).toBe("");
  });

  it("writes the chat key the Ctrl way outside macOS (F3.1)", async () => {
    vi.stubGlobal("navigator", { platform: "Win32", userAgent: "" });
    const w = await mountAt("/p/a/preview");
    expect((w.get("[data-testid='chat-toggle']").element.closest("[data-tooltip]") as HTMLElement).dataset.kbds).toBe("Ctrl+J");
  });

  it("keeps app settings out of the top bar: they open from the app menu or ⌘,", async () => {
    const w = await mountAt("/p/a/preview");
    expect(w.find("[data-testid='app-settings']").exists()).toBe(false);
    expect(w.find("[data-testid='github-account']").exists()).toBe(false);
  });

  it("keeps the task picker at the bottom of your own work, not of Reviews", async () => {
    for (const path of ["/p/a/preview", "/p/a/review", "/p/a/history"]) {
      const w = await mountAt(path);
      expect(w.find("[data-testid='task-dock'] [data-testid='task-picker-group']").exists()).toBe(path !== "/p/a/review");
      expect(w.find("[data-testid='page-heading']").exists()).toBe(false);
      w.unmount();
    }
  });

  it("opens the agent when something is sent to it, even from a tab that hides it", async () => {
    const w = await mountAt("/p/a/history");
    const shell = () => w.find("[data-testid='shell']");
    expect(shell().attributes("data-show-chat")).toBe("false");

    useAgentOutboxStore().send({ kind: "text", text: "Restore this version", submit: true });
    useAgentOutboxStore().drain();
    await flushPromises();

    expect(shell().attributes("data-show-chat")).toBe("true");
    expect(h.openChat).toHaveBeenCalled();

    await router.push("/p/a/preview");
    await router.push("/p/a/history");
    await flushPromises();
    expect(shell().attributes("data-show-chat")).toBe("false");
  });

  it("sends an unknown project id home with a toast", async () => {
    await mountAt("/p/gone");
    expect(router.currentRoute.value.path).toBe("/");
    expect(h.toastError).toHaveBeenCalledWith('Project "gone" was not found');
  });

  it("toasts checkpoint.blocked for the open project", async () => {
    await mountAt("/p/a");
    h.daemon.emit({ type: "checkpoint.blocked", projectId: "a", reason: "Start a draft first" });
    expect(h.toastError).toHaveBeenCalledWith("Start a draft first");
  });

  it("ignores checkpoint.blocked for another project", async () => {
    await mountAt("/p/a");
    h.daemon.emit({ type: "checkpoint.blocked", projectId: "other", reason: "not this one" });
    expect(h.toastError).not.toHaveBeenCalled();
  });

  it("shows Downloading Git… with its progress in place of the workspace while git downloads (F3.1)", async () => {
    const w = await mountAt("/p/a", gitDownloading(40));

    const waiting = w.get("[data-testid='git-waiting']");
    expect(waiting.text()).toContain("Downloading Git…");
    expect(waiting.text()).toContain("40%");
    expect(waiting.find("[role='progressbar']").exists()).toBe(true);
    expect(w.find("[data-testid='workspace']").exists()).toBe(false);

    h.daemon.emit({ type: "setup.runtime", runtime: "git", phase: "downloading", progress: 75 });
    await flushPromises();
    expect(w.get("[data-testid='git-waiting']").text()).toContain("75%");
  });

  it("opens the project when runtime events report git ready, with no click (F3.1)", async () => {
    const activeChange = vi.fn(async () => ({ branch: "content/pricing", title: "Pricing" }));
    const w = await mountAt("/p/a", { ...gitDownloading(90), activeChange });
    const before = activeChange.mock.calls.length;

    h.daemon.emit({ type: "setup.runtime", runtime: "git", phase: "ready", version: "2.56.1", source: "managed", progress: null });
    await flushPromises();

    expect(w.find("[data-testid='git-waiting']").exists()).toBe(false);
    expect(w.get("[data-testid='workspace']").text()).toBe("a");
    // The tasks it couldn't load while git downloaded load now.
    expect(activeChange.mock.calls.length).toBeGreaterThan(before);
  });

  it("opens nothing until the runtime snapshot says whether git is ready, so a direct link never flashes the project (F3.1)", async () => {
    let answer: (s: unknown) => void = () => {};
    const w = await mountAt("/p/a", {
      setupStatus: vi.fn(async () => setupStatus()),
      setupRuntimes: vi.fn(() => new Promise((r) => (answer = r))),
    });
    expect(w.find("[data-testid='workspace']").exists()).toBe(false);
    expect(w.find("[data-testid='git-waiting']").exists()).toBe(false);

    answer({ node: null, git: { phase: "downloading", version: null, source: null, progress: 5, message: null }, providers: [] });
    await flushPromises();
    expect(w.find("[data-testid='workspace']").exists()).toBe(false);
    expect(w.get("[data-testid='git-waiting']").text()).toContain("Downloading Git…");
  });

  it("shows the workspace, not the waiting state, when the daemon runs the system git", async () => {
    const w = await mountAt("/p/a", systemGit);
    expect(w.find("[data-testid='git-waiting']").exists()).toBe(false);
    expect(w.get("[data-testid='workspace']").text()).toBe("a");
  });

  it("pulls GitHub's main before it shows the workspace and its preview (F1.1)", async () => {
    let done!: (v: { updated: boolean }) => void;
    const pullMain = vi.fn(() => new Promise<{ updated: boolean }>((resolve) => (done = resolve)));
    const w = await mountAt("/p/a/preview", { pullMain });
    expect(pullMain).toHaveBeenCalledWith("a");
    expect(w.find("[data-testid='workspace']").exists()).toBe(false);
    expect(w.get("[role='status']").text()).toBe("Getting the live site from GitHub…");
    done({ updated: true });
    await flushPromises();
    expect(w.find("[data-testid='workspace']").exists()).toBe(true);
  });

  it("starts the first-run tour only once the workspace it points at is there", async () => {
    let done!: (v: { updated: boolean }) => void;
    const pullMain = vi.fn(() => new Promise<{ updated: boolean }>((resolve) => (done = resolve)));
    const w = await mountAt("/p/a/preview", { pullMain });
    expect(w.findComponent(CoachMarks).exists()).toBe(false);
    done({ updated: true });
    await flushPromises();
    expect(w.findComponent(CoachMarks).exists()).toBe(true);
  });

  it("opens the project on local main with no error when GitHub can't be reached (F1.3)", async () => {
    const pullMain = vi.fn(async () => {
      throw new Error("unreachable");
    });
    const w = await mountAt("/p/a/preview", { pullMain });
    expect(pullMain).toHaveBeenCalledWith("a");
    expect(w.find("[data-testid='workspace']").exists()).toBe(true);
    expect(h.toastError).not.toHaveBeenCalled();
  });

  it.each(["unreachable", "diverged"])("opens the project quietly when main stays put (%s; F1.2, F1.3)", async (reason) => {
    const pullMain = vi.fn(async () => ({ updated: false, reason }));
    const w = await mountAt("/p/a/preview", { pullMain });
    expect(w.find("[data-testid='workspace']").exists()).toBe(true);
    expect(h.toastError).not.toHaveBeenCalled();
  });

  it("says so when opening the project updated its drafts (#605)", async () => {
    const pullMain = vi.fn(async () => ({ updated: true, drafts: [{ branch: "content/a", title: "A", commit: "a2" }] }));
    const w = await mountAt("/p/a/preview", { pullMain });
    expect(h.toastInfo).toHaveBeenCalledWith("Updated with the latest site changes", expect.objectContaining({ actions: [expect.objectContaining({ label: "Undo" })] }));
    expect(w.find("[data-testid='workspace']").exists()).toBe(true);
  });

  it("names the project whose drafts were updated after the writer moved to another", async () => {
    let done!: (v: unknown) => void;
    const pullMain = vi.fn((id: string) => (id === "a" ? new Promise((resolve) => (done = resolve)) : Promise.resolve({ updated: false })));
    const w = await mountAt("/p/a/preview", { listProjects: vi.fn(async () => [project("a"), project("b")]), pullMain });
    await w.setProps({ id: "b" });
    done({ updated: true, drafts: [{ branch: "content/a", title: "A", commit: "a2" }] });
    await flushPromises();
    expect(h.toastInfo).toHaveBeenCalledWith("Updated with the latest site changes", expect.objectContaining({ description: "In Site a" }));
  });

  it("keeps the workspace while it pulls the next project's main, when switching projects", async () => {
    const pullMain = vi.fn(async (id: string) => (id === "a" ? { updated: false } : new Promise<never>(() => {})));
    h.daemon = createFakeDaemon({ listProjects: vi.fn(async () => [project("a"), project("b")]), ...systemGit, pullMain });
    setActivePinia(createPinia());
    router = createRouter({ history: createMemoryHistory(), routes });
    await router.push("/p/a/preview");
    const w = mount(ProjectPage, { props: { id: "a" }, global: { plugins: [router], stubs } });
    pages.push(w);
    await useProjectsStore().load();
    await flushPromises();
    await w.setProps({ id: "b" });
    await flushPromises();
    expect(pullMain).toHaveBeenCalledWith("b");
    expect(w.get("[data-testid='workspace']").text()).toBe("b");
  });

  it("waits for the latest pull, not an earlier one, before it shows the workspace", async () => {
    const answers: ((v: { updated: boolean }) => void)[] = [];
    const pullMain = vi.fn(() => new Promise<{ updated: boolean }>((resolve) => answers.push(resolve)));
    const w = await mountAt("/p/a", { ...gitDownloading(90), pullMain });
    h.daemon.emit({ type: "setup.runtime", runtime: "git", phase: "ready", version: "2.56.1", source: "managed", progress: null });
    await flushPromises();
    expect(answers).toHaveLength(2);
    answers[0]({ updated: false });
    await flushPromises();
    expect(w.find("[data-testid='workspace']").exists()).toBe(false);
    answers[1]({ updated: true });
    await flushPromises();
    expect(w.find("[data-testid='workspace']").exists()).toBe(true);
  });

  it("stops PR status polling when the page unmounts", async () => {
    const w = await mountAt("/p/a");
    const stop = vi.spyOn(useChangesStore(), "stopStatusPolling");
    w.unmount();
    expect(stop).toHaveBeenCalled();
  });
});

describe("project shortcuts", () => {
  it("starts a draft in the open project on Mod+N, on a tab and in Reviews (F3.1)", async () => {
    for (const path of ["/p/a/preview", "/p/a/review"]) {
      const createChange = vi.fn(async () => ({ branch: "content/new-draft", title: "New draft" }));
      const w = await mountAt(path, { createChange });
      const e = press(modN);
      await flushPromises();
      expect(e.defaultPrevented).toBe(true);
      expect(createChange.mock.calls).toEqual([["a", ""]]);
      expect(useChangesStore().active?.title).toBe("New draft");
      expect(document.querySelector("[role=dialog]")).toBeNull();
      w.unmount();
    }
  });

  it("takes no typing while the draft starts, so none of it follows into the new one (F3.2)", async () => {
    let finish!: (c: unknown) => void;
    const w = await mountAt("/p/a/content", { createChange: vi.fn(() => new Promise((r) => { finish = r; })) });
    const inert = () => (w.get("[data-testid='workspace']").element as HTMLElement).inert;
    expect(inert()).toBeFalsy();
    press(modN);
    await flushPromises();
    expect(inert()).toBe(true);
    finish({ branch: "content/new-draft", title: "New draft" });
    await vi.waitFor(() => expect(inert()).toBe(false));
  });

  it("says why when Mod+N can't start a draft", async () => {
    await mountAt("/p/a/preview", { createChange: vi.fn(async () => { throw new Error("GitHub can't be reached"); }) });
    press(modN);
    await flushPromises();
    expect(h.toastError).toHaveBeenCalledWith("GitHub can't be reached");
  });

  it("asks on Mod+N in Reviews too while a chat is running", async () => {
    const w = await mountAt("/p/a/review");
    useChatStore().running.a = "c1";
    press(modN);
    await flushPromises();
    expect(document.querySelectorAll('[data-testid="confirm-switch"]')).toHaveLength(1);
    w.unmount();
  });

  it("ignores Mod+N and Mod+J until the project has loaded", async () => {
    const createChange = vi.fn();
    h.daemon = createFakeDaemon({ listProjects: vi.fn(async () => [project("a")]), createChange });
    setActivePinia(createPinia());
    router = createRouter({ history: createMemoryHistory(), routes });
    await router.push("/p/a/preview");
    const w = mount(ProjectPage, { props: { id: "a" }, global: { plugins: [router], stubs } });
    pages.push(w);
    // Projects not loaded yet: there is no rail, chat toggle or draft on screen.
    press(modN);
    press(modJ);
    await useProjectsStore().load();
    await flushPromises();
    expect(createChange).not.toHaveBeenCalled();
    expect(h.toggleChat).not.toHaveBeenCalled();
  });

  it("shows and hides the docked chat on Mod+J", async () => {
    const w = await mountAt("/p/a/preview");
    press(modJ);
    press(modJ);
    expect(h.toggleChat).toHaveBeenCalledTimes(2);
    expect(h.toggleFloating).not.toHaveBeenCalled();
    w.unmount();
  });

  it("toggles the floating chat button on Mod+J when the chat floats", async () => {
    localStorage.setItem("orso.chat.panelLayout", "floating");
    useChatPanelLayout().set("floating");
    const w = await mountAt("/p/a/content");
    press(modJ);
    expect(h.toggleFloating).toHaveBeenCalledTimes(1);
    expect(h.toggleChat).not.toHaveBeenCalled();
    w.unmount();
  });

  it.each(["sidebar", "floating"] as const)("does nothing on Mod+J where the chat is not available (%s layout)", async (layout) => {
    useChatPanelLayout().set(layout);
    // A tab with no chat (Plugins), the Reviews view, and a project that still needs setup.
    // Plugins is an experimental tab: turned on here so its own page is what's tested.
    setFeature("plugins", true);
    for (const path of ["/p/a/plugins", "/p/a/review"]) {
      const w = await mountAt(path);
      // The layout took effect: the floating button is there only when the chat floats.
      expect(w.find("[data-testid='floating-host']").exists()).toBe(layout === "floating");
      press(modJ);
      expect(h.toggleChat).not.toHaveBeenCalled();
      expect(h.toggleFloating).not.toHaveBeenCalled();
      w.unmount();
    }
    h.daemon = createFakeDaemon({
      listProjects: vi.fn(async () => [{ ...project("a"), devserver: "needsSetup" as const }]),
    });
    setActivePinia(createPinia());
    router = createRouter({ history: createMemoryHistory(), routes });
    await router.push("/p/a");
    const w = mount(ProjectPage, {
      props: { id: "a" },
      global: {
        plugins: [router],
        stubs: { ...stubs, ProjectSetupPrompt: { template: "<div data-testid='project-setup-prompt' />" } },
      },
    });
    pages.push(w);
    await useProjectsStore().load();
    await flushPromises();
    expect(w.find("[data-testid='project-setup-prompt']").exists()).toBe(true);
    press(modJ);
    expect(h.toggleChat).not.toHaveBeenCalled();
    expect(h.toggleFloating).not.toHaveBeenCalled();
  });

  it("handles neither Mod+J nor Mod+N once the project page is gone", async () => {
    const w = await mountAt("/p/a/preview");
    w.unmount();
    const keys = [press(modJ), press(modN)];
    expect(keys.map((e) => e.defaultPrevented)).toEqual([false, false]);
    expect(h.toggleChat).not.toHaveBeenCalled();
  });
});

it("says draft, never task, on the live site and on a draft, with the real draft controls (F8.1)", async () => {
  const real = { ChangesBranchPicker: false, GetLatestButton: false, TaskActions: false, ProjectPageHeading: false };
  const w = await mountAt("/p/a/preview", { listChanges: vi.fn(async () => ({ changes: [], defaultBranch: "main" })) }, real);
  expect(readText(w.element.parentElement!)).toContain("main");
  expect(readText(w.element.parentElement!)).not.toMatch(/task/i);
  useChangesStore().active = { branch: "content/pricing", title: "Pricing refresh" };
  await flushPromises();
  expect(readText(w.element.parentElement!)).toContain("Pricing refresh");
  expect(readText(w.element.parentElement!)).not.toMatch(/task/i);
});

it.each(["/p/a/preview", "/p/a/review", "/p/a/history", "/p/a/plugins"])("says nothing about tasks on %s, nor while Git downloads (F8.1)", async (path) => {
  const w = await mountAt(path, {}, { ProjectPageHeading: false });
  expect(w.find("[data-testid='workspace']").exists()).toBe(true);
  expect(readText(w.element.parentElement!)).not.toMatch(/task/i);
  const waiting = await mountAt(path, gitDownloading(40), { ProjectPageHeading: false });
  expect(readText(waiting.element.parentElement!)).toContain("Downloading Git…");
  expect(readText(waiting.element.parentElement!)).not.toMatch(/task/i);
});

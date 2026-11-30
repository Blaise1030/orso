// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises, mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { createMemoryHistory, createRouter, type Router } from "vue-router";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";
import type { Project } from "@/core/types";
import { useProjectsStore } from "@/modules/projects/store";
import { useChangesStore } from "@/modules/changes/store";
import { useAgentOutboxStore } from "@/modules/chat/outbox";
import { routes } from "@/router";

const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon, toastError: vi.fn(), openChat: vi.fn() }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));
vi.mock("@/lib/toast", () => ({ toast: { error: h.toastError } }));

import ProjectPage from "./ProjectPage.vue";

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
    methods: { openChat: () => h.openChat() },
    template:
      "<div data-testid='shell' :data-show-chat='showChat' :data-hide-top-bar='hideTopBar'><slot name='rail' /><slot v-if='!hideTopBar' name='menubar' /><slot name='workspace' /><slot name='chat' /></div>",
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
  UTooltip: { template: "<div><slot /></div>" },
  ChangePanel: { template: "<div data-testid='change-panel-trigger' />" },
  Workspace: { props: ["project"], template: "<div data-testid='workspace'>{{ project.id }}</div>" },
  AgentPanel: {
    props: ["projectId"],
    template: "<div data-testid='chat'>{{ projectId }}</div>",
  },
  GithubAccount: { template: "<div data-testid='github-account' />" },
};

let router: Router;

async function mountAt(path: string) {
  h.daemon = createFakeDaemon({ listProjects: vi.fn(async () => [project("a")]) });
  setActivePinia(createPinia());
  router = createRouter({ history: createMemoryHistory(), routes });
  await router.push(path);
  const id = router.currentRoute.value.params.id as string;
  const w = mount(ProjectPage, { props: { id }, global: { plugins: [router], stubs } });
  await useProjectsStore().load();
  await flushPromises();
  return w;
}

beforeEach(() => {
  h.toastError.mockClear();
  h.openChat.mockClear();
});

describe("ProjectPage", () => {
  it("shows get latest only inside a task, with no back button", async () => {
    const w = await mountAt("/p/a/preview");
    const changes = useChangesStore();
    expect(w.find("[data-testid='leave-task']").exists()).toBe(false);
    expect(w.find("[data-testid='get-latest']").exists()).toBe(false);
    expect(w.get("[data-testid='shell']").classes()).not.toContain("shell-in-task");

    changes.active = { branch: "content/pricing", title: "Pricing refresh" };
    await flushPromises();
    // Pulling the latest live site sits right after the task picker.
    expect(w.get("[data-testid='changes-menu']").element.nextElementSibling?.getAttribute("data-testid")).toBe("get-latest");
    // The frame around the inset takes the task tint only inside a task.
    expect(w.get("[data-testid='shell']").classes()).toContain("shell-in-task");
    expect(w.find("[data-testid='leave-task']").exists()).toBe(false);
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

  it("places the docked agent toggle to the right of the settings button", async () => {
    const w = await mountAt("/p/a/preview");
    const footer = w.get("[data-testid='project-rail']");
    const ids = [...footer.element.querySelectorAll("[data-testid]")].map(
      (el) => el.getAttribute("data-testid"),
    );
    expect(ids.indexOf("change-panel-trigger")).toBeLessThan(ids.indexOf("app-settings"));
    expect(ids.indexOf("app-settings")).toBeLessThan(ids.indexOf("chat-toggle"));
  });

  it("links the settings button to app settings instead of showing the GitHub avatar", async () => {
    const w = await mountAt("/p/a/preview");
    expect(w.get("[data-testid='app-settings']").attributes("href")).toBe("/settings");
    expect(w.find("[data-testid='github-account']").exists()).toBe(false);
  });

  it("uses the branch picker on editor tabs and a page title on review and history", async () => {
    const preview = await mountAt("/p/a/preview");
    expect(preview.find("[data-testid='branch-menubar']").exists()).toBe(true);
    expect(preview.find("[data-testid='page-heading']").exists()).toBe(false);
    preview.unmount();

    const review = await mountAt("/p/a/review");
    expect(review.find("[data-testid='branch-menubar']").exists()).toBe(false);
    expect(review.find("[data-testid='page-heading'] h1").text()).toBe("Changes for review");
    expect(review.get("[data-testid='page-heading-icon']").text()).toBe("i-hugeicons-task-done-01");
    review.unmount();

    const history = await mountAt("/p/a/history");
    expect(history.find("[data-testid='branch-menubar']").exists()).toBe(false);
    expect(history.find("[data-testid='page-heading'] h1").text()).toBe("History");
    expect(history.get("[data-testid='page-heading-icon']").text()).toBe("i-hugeicons-clock-04");
    history.unmount();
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
    h.daemon.emit({ type: "checkpoint.blocked", projectId: "a", reason: "Start a task first" });
    expect(h.toastError).toHaveBeenCalledWith("Start a task first");
  });

  it("ignores checkpoint.blocked for another project", async () => {
    await mountAt("/p/a");
    h.daemon.emit({ type: "checkpoint.blocked", projectId: "other", reason: "not this one" });
    expect(h.toastError).not.toHaveBeenCalled();
  });

  it("stops PR status polling when the page unmounts", async () => {
    const w = await mountAt("/p/a");
    const stop = vi.spyOn(useChangesStore(), "stopStatusPolling");
    w.unmount();
    expect(stop).toHaveBeenCalled();
  });
});

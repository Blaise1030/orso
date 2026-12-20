// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises, mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { createMemoryHistory, createRouter, type Router } from "vue-router";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";
import type { GithubUser, Project } from "@/core/types";

const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));
vi.mock("@/lib/toast", () => ({ toast: { success: vi.fn(), error: vi.fn(), info: vi.fn() } }));

import { useGithubStore } from "@/modules/github";
import ProjectsGrid from "./ProjectsGrid.vue";

const p = (id: string, devserver: Project["devserver"]): Project => ({
  id,
  name: `Site ${id}`,
  port: 4000,
  devserver,
  autoApprove: false,
  repo: null,
});

const ada: GithubUser = { login: "ada", id: 42, name: "Ada", avatarUrl: "a.png" };

let api: Record<string, ReturnType<typeof vi.fn>>;
let router: Router;

function mountGrid({ user = null }: { user?: GithubUser | null } = {}) {
  h.daemon = createFakeDaemon(api);
  setActivePinia(createPinia());
  if (user) useGithubStore().user = user;
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/", component: { template: "<div />" } },
      { path: "/settings", component: { template: "<div />" } },
      { path: "/p/:id/:tab?", component: { template: "<div />" } },
    ],
  });
  return mount(ProjectsGrid, { attachTo: document.body, global: { plugins: [router] } });
}

const byText = (text: string) =>
  [...document.body.querySelectorAll("button")].find((b) => b.textContent?.includes(text));

async function chooseDelete(w: ReturnType<typeof mountGrid>, name: string) {
  await w.find(`[aria-label='Actions for ${name}']`).trigger("click");
  await flushPromises();
  const item = [...document.body.querySelectorAll("[role='menuitem']")].find((m) =>
    m.textContent?.includes("Delete"),
  ) as HTMLElement;
  item.click();
  await flushPromises();
}

beforeEach(() => {
  localStorage.clear();
  api = {
    listProjects: vi.fn(async () => [p("a", "ready"), p("b", "crashed")]),
    templates: vi.fn(async () => ({
      templates: [{ id: "astro-starter", name: "Astro", description: "Astro site", framework: "astro" }],
    })),
    createProject: vi.fn(async (name: string) => ({ ...p("new", "starting"), name })),
    deleteProject: vi.fn(async (id: string) => ({ deleted: id })),
    setupStatus: vi.fn(async () => ({
      git: true,
      gh: true,
      githubSignedIn: true,
      providers: [],
      projectsDir: "/p",
    })),
    setupRuntimes: vi.fn(async () => ({ providers: [] })),
  };
});
afterEach(() => {
  document.body.innerHTML = "";
});

describe("ProjectsGrid", () => {
  it("orders the page: brand, start actions, then recent projects; the account is in the header", async () => {
    const w = mountGrid({ user: { login: "ada", id: 1, name: "Ada", avatarUrl: "" } });
    await flushPromises();
    const brand = w.get("[data-testid='home-brand']");
    expect(brand.get("[data-testid='home-logo']").classes()).toContain("size-14");
    expect(brand.get("h1").text()).toBe("orso");
    const actions = brand.element.nextElementSibling as HTMLElement;
    expect(actions.dataset.testid).toBe("home-actions");
    expect([...actions.querySelectorAll("button")].map((b) => b.textContent?.trim())).toEqual([
      "Open project…",
      "New project…",
      "Clone…",
    ]);
    expect(w.findAll("h2").map((h) => h.text())).toEqual(["Recent projects"]);
    const header = w.get("[data-testid='page-header']");
    expect(header.classes()).toEqual(expect.arrayContaining(["relative", "z-10", "bg-canvas"]));
    expect(header.find("[aria-hidden='true'].bg-linear-to-b").exists()).toBe(true);
    expect(header.find("[data-testid='account-slot'] [data-testid='github-account']").exists()).toBe(true);
    expect(header.find("svg.bear-mark").exists()).toBe(false);
    w.unmount();
  });

  it("swaps the view in place, no dialog, and hides the start actions there", async () => {
    const w = mountGrid();
    await flushPromises();
    const shown = () =>
      ["home-actions", "home-recent", "home-open", "home-new", "home-clone"].filter((id) =>
        w.find(`[data-testid='${id}']`).exists(),
      );
    expect(shown()).toEqual(["home-actions", "home-recent"]);
    byText("New project…")!.click();
    await flushPromises();
    expect(shown()).toEqual(["home-new"]);
    expect(w.find("[data-testid='home-new'] [data-testid='template-astro-starter']").exists()).toBe(true);
    await w.get("button[aria-label='Back to recent projects']").trigger("click");
    byText("Clone…")!.click();
    await flushPromises();
    expect(shown()).toEqual(["home-clone"]);
    expect(w.find("[data-testid='home-clone'] [data-testid='repo-browser']").exists()).toBe(true);
    expect(document.body.querySelector("[role='dialog']")).toBeNull();
    w.unmount();
  });

  it.each([
    ["New project…", "home-new", "Create from a template"],
    ["Clone…", "home-clone", "Clone a repository"],
    ["Open project…", "home-open", "Open a folder"],
  ])("%s has a heading with a back button to recent projects", async (button, id, heading) => {
    const w = mountGrid();
    await flushPromises();
    byText(button)!.click();
    await flushPromises();
    const view = w.get(`[data-testid='${id}']`);
    expect(view.findAll("h2").map((h) => h.text())).toEqual([heading]); // once: no repeated label
    await view.get("button[aria-label='Back to recent projects']").trigger("click");
    await flushPromises();
    expect(w.find(`[data-testid='${id}']`).exists()).toBe(false);
    expect(w.find("[data-testid='home-recent']").exists()).toBe(true);
    w.unmount();
  });

  it("opens a local folder by path in a browser", async () => {
    api.openLocalProject = vi.fn(async (path: string) => ({ ...p("mine", "starting"), local: true, name: path }));
    const w = mountGrid();
    await flushPromises();
    byText("Open project…")!.click();
    await flushPromises();
    const input = w.get("[data-testid='home-open'] input[aria-label='Folder path']");
    await input.setValue("/Users/ada/site");
    await w.get("[data-testid='home-open'] form").trigger("submit");
    await flushPromises();
    expect(api.openLocalProject).toHaveBeenCalledWith("/Users/ada/site");
    expect(router.currentRoute.value.path).toBe("/p/mine/preview");
    w.unmount();
  });

  it("shows why a folder can't be opened", async () => {
    api.openLocalProject = vi.fn(async () => {
      throw new Error("this folder isn't a git repository");
    });
    const w = mountGrid();
    await flushPromises();
    byText("Open project…")!.click();
    await flushPromises();
    await w.get("[data-testid='home-open'] input").setValue("/tmp/x");
    await w.get("[data-testid='home-open'] form").trigger("submit");
    await flushPromises();
    expect(w.get("[data-testid='home-open'] [role='alert']").text()).toContain("isn't a git repository");
    expect(router.currentRoute.value.path).toBe("/");
    w.unmount();
  });

  it("uses the native folder picker in the Mac app, and does nothing when it's cancelled", async () => {
    document.documentElement.dataset.desktop = "macos";
    try {
      api.pickFolder = vi
        .fn()
        .mockResolvedValueOnce({ path: null })
        .mockResolvedValueOnce({ path: "/Users/ada/site" });
      api.openLocalProject = vi.fn(async () => ({ ...p("mine", "starting"), local: true }));
      const w = mountGrid();
      await flushPromises();
      byText("Open project…")!.click();
      await flushPromises();
      expect(api.pickFolder).toHaveBeenCalledTimes(1);
      expect(api.openLocalProject).not.toHaveBeenCalled();
      expect(w.find("[data-testid='home-open']").exists()).toBe(false);

      byText("Open project…")!.click();
      await flushPromises();
      expect(api.openLocalProject).toHaveBeenCalledWith("/Users/ada/site");
      expect(router.currentRoute.value.path).toBe("/p/mine/preview");
      w.unmount();
    } finally {
      delete document.documentElement.dataset.desktop;
    }
  });

  it("removes a local project from orso without saying its files are deleted", async () => {
    api.listProjects = vi.fn(async () => [{ ...p("a", "ready"), local: true }]);
    const w = mountGrid();
    await flushPromises();
    await w.find("[aria-label='Actions for Site a']").trigger("click");
    await flushPromises();
    ([...document.body.querySelectorAll("[role='menuitem']")].find((m) =>
      m.textContent?.includes("Remove from orso"),
    ) as HTMLElement).click();
    await flushPromises();
    expect(document.body.textContent).toContain("Remove Site a from orso?");
    expect(document.body.textContent).toContain("Its folder and files stay where they are.");
    expect(document.body.textContent).not.toContain("permanently");
    byText("Remove")!.click();
    await flushPromises();
    expect(api.deleteProject).toHaveBeenCalledWith("a");
    w.unmount();
  });

  it.each([
    ["ada/site", "ada/site"],
    ["https://github.com/ada/site", "ada/site"],
    ["https://github.com/ada/site.git", "ada/site"],
  ])("clones %s from Clone…, then opens it", async (typed, repo) => {
    api.cloneProject = vi.fn(async () => ({ ...p("cloned", "starting"), repo }));
    const w = mountGrid();
    await flushPromises();
    byText("Clone…")!.click();
    await flushPromises();
    const input = document.body.querySelector<HTMLInputElement>("input[aria-label='Repository']")!;
    input.value = typed;
    input.dispatchEvent(new Event("input"));
    await flushPromises();
    document.body.querySelector("[data-testid='home-clone'] form")!.dispatchEvent(new Event("submit", { cancelable: true }));
    await flushPromises();
    expect(api.cloneProject).toHaveBeenCalledWith(repo);
    expect(router.currentRoute.value.path).toBe("/p/cloned/preview");
    w.unmount();
  });

  it("won't clone something that isn't owner/name or a GitHub URL", async () => {
    api.cloneProject = vi.fn();
    const w = mountGrid();
    await flushPromises();
    byText("Clone…")!.click();
    await flushPromises();
    const input = document.body.querySelector<HTMLInputElement>("input[aria-label='Repository']")!;
    input.value = "just-a-name";
    input.dispatchEvent(new Event("input"));
    await flushPromises();
    expect(document.body.querySelector<HTMLButtonElement>("[data-testid='home-clone'] form button[type='submit']")!.disabled).toBe(true);
    document.body.querySelector("[data-testid='home-clone'] form")!.dispatchEvent(new Event("submit", { cancelable: true }));
    await flushPromises();
    expect(api.cloneProject).not.toHaveBeenCalled();
    w.unmount();
  });

  it("lists projects newest first with status badges", async () => {
    const w = mountGrid();
    await flushPromises();
    const cards = w.findAll("[data-testid^='project-']").filter((c) => c.attributes("data-testid") !== "project-grid" && c.attributes("data-testid") !== "project-status");
    expect(cards).toHaveLength(2);
    expect(cards.map((c) => c.attributes("data-testid"))).toEqual(["project-b", "project-a"]);
    const badges = w.findAll("[data-testid='project-status']").map((b) => b.text());
    expect(badges).toEqual(["Crashed", "Ready"]);
    w.unmount();
  });

  it("shows only the five most recent projects", async () => {
    api.listProjects = vi.fn(async () => ["1", "2", "3", "4", "5", "6", "7"].map((id) => p(id, "ready")));
    const w = mountGrid();
    await flushPromises();
    const rows = w
      .findAll("[data-testid^='project-']")
      .map((c) => c.attributes("data-testid")!)
      .filter((id) => id !== "project-grid" && id !== "project-status");
    expect(rows).toEqual(["project-7", "project-6", "project-5", "project-4", "project-3"]);
    w.unmount();
  });

  it("opens a project from its row, but the actions menu does not navigate", async () => {
    const w = mountGrid();
    await flushPromises();
    const row = w.find("[data-testid='project-a']");
    expect(row.text()).toContain("Site a");
    const open = row.get("a");
    expect(open.attributes("href")).toBe("/p/a/preview");
    expect(open.text()).toBe("Open");
    await w.find("[aria-label='Actions for Site a']").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.path).toBe("/");
    await open.trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.path).toBe("/p/a/preview");
    w.unmount();
  });

  it("creates a project from New project…", async () => {
    const w = mountGrid();
    await flushPromises();
    byText("New project…")!.click();
    await flushPromises();
    (document.body.querySelector("[data-testid='template-astro-starter']") as HTMLElement).click();
    await flushPromises();
    const input = document.body.querySelector<HTMLInputElement>("input[aria-label='Project name']")!;
    input.value = "Landing";
    input.dispatchEvent(new Event("input"));
    await flushPromises();
    [...document.body.querySelectorAll("form")].at(-1)!.dispatchEvent(new Event("submit", { cancelable: true }));
    await flushPromises();
    expect(api.createProject).toHaveBeenCalledWith("Landing", "astro-starter");
    expect(router.currentRoute.value.path).toBe("/p/new/preview");
    w.unmount();
  });

  it("asks for confirmation before deleting, then deletes", async () => {
    const w = mountGrid();
    await flushPromises();
    await chooseDelete(w, "Site a");
    expect(api.deleteProject).not.toHaveBeenCalled();
    expect(document.body.textContent).toContain("Delete Site a?");
    byText("Delete project")!.click();
    await flushPromises();
    expect(api.deleteProject).toHaveBeenCalledWith("a");
    expect(w.emitted("deleted")?.[0]).toEqual(["a"]);
    expect(w.text()).not.toContain("Site a");
    w.unmount();
  });

  it("does not delete when cancelled", async () => {
    const w = mountGrid();
    await flushPromises();
    await chooseDelete(w, "Site b");
    byText("Cancel")!.click();
    await flushPromises();
    expect(api.deleteProject).not.toHaveBeenCalled();
    w.unmount();
  });

  it("offers Invite in the project actions with a checklist and collaborators link", async () => {
    api.listProjects = vi.fn(async () => [{ ...p("a", "ready"), repo: "acme/site" }]);
    const w = mountGrid();
    await flushPromises();
    await w.find("[aria-label='Actions for Site a']").trigger("click");
    await flushPromises();
    const item = [...document.body.querySelectorAll("[role='menuitem']")].find((m) =>
      m.textContent?.includes("Invite"),
    ) as HTMLElement;
    expect(item).toBeTruthy();
    item.click();
    await flushPromises();
    expect(document.body.textContent).toContain("Add your teammate on GitHub");
    expect(document.body.textContent).toContain("They sign in with GitHub");
    expect(document.body.textContent).toContain("They open this site");
    const link = document.body.querySelector<HTMLAnchorElement>("[data-testid='invite-collaborators-link']");
    expect(link?.getAttribute("href")).toBe("https://github.com/acme/site/settings/access");
    w.unmount();
  });

  // Connect to GitHub F1.1
  it("offers Connect to GitHub only for a project with no repo, and it opens the dialog", async () => {
    api.listProjects = vi.fn(async () => [p("a", "ready"), { ...p("b", "ready"), repo: "acme/site" }]);
    api.githubStatus = vi.fn(async () => ({ configured: true, deviceFlow: true, source: "oauth", user: ada }));
    const w = mountGrid({ user: ada });
    await flushPromises();
    const menuItems = async (name: string) => {
      await w.find(`[aria-label='Actions for ${name}']`).trigger("click");
      await flushPromises();
      const items = [...document.body.querySelectorAll<HTMLElement>("[role='menuitem']")];
      return items;
    };
    const linked = (await menuItems("Site b")).map((m) => m.textContent?.trim());
    expect(linked).toContain("Invite");
    expect(linked).not.toContain("Connect to GitHub");
    document.body.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }));
    await flushPromises();
    const connect = (await menuItems("Site a")).find((m) => m.textContent?.trim() === "Connect to GitHub");
    expect(connect).toBeTruthy();
    connect!.click();
    await flushPromises();
    expect(document.body.querySelector("[data-testid='connect-github-create'] a")?.getAttribute("href")).toContain("name=a&");
    w.unmount();
  });

  it("keeps the header draggable only on desktop", async () => {
    const browser = mountGrid();
    await flushPromises();
    expect(browser.get("[data-testid='page-header']").attributes("data-tauri-drag-region")).toBeUndefined();
    browser.unmount();

    document.documentElement.dataset.desktop = "macos";
    try {
      const desktop = mountGrid();
      await flushPromises();
      const header = desktop.get("[data-testid='page-header']");
      expect(header.attributes("data-tauri-drag-region")).toBe("");
      expect(header.element.nextElementSibling).toBe(desktop.get("[data-testid='projects-scroll']").element);
      desktop.unmount();
    } finally {
      delete document.documentElement.dataset.desktop;
    }
  });
});

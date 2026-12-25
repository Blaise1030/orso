// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from "vitest";
import { createPinia, setActivePinia } from "pinia";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";
import type { Project } from "@/core/types";

const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon, toastInfo: vi.fn(), toastError: vi.fn() }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));
vi.mock("@/lib/toast", () => ({ toast: { info: h.toastInfo, success: vi.fn(), error: h.toastError } }));

import { ApiError } from "@/core/api";
import { useProjectsStore } from "./store";

const project = (id: string, over: Partial<Project> = {}): Project => ({
  id,
  name: id,
  port: 4000,
  devserver: "ready",
  autoApprove: false,
  repo: null,
  ...over,
});

function setup(api: Record<string, (...a: never[]) => unknown>) {
  h.daemon = createFakeDaemon(api);
  setActivePinia(createPinia());
  return useProjectsStore();
}

beforeEach(() => localStorage.clear());

describe("projects store", () => {
  it("loads the project list", async () => {
    const store = setup({ listProjects: vi.fn(async () => [project("a"), project("b")]) });
    await store.load();
    expect(store.projects.map((p) => p.id)).toEqual(["a", "b"]);
    expect(store.loaded).toBe(true);
    expect(store.error).toBeNull();
  });

  it("records a load error", async () => {
    const store = setup({
      listProjects: vi.fn(async () => {
        throw new Error("boom");
      }),
    });
    await store.load();
    expect(store.error).toBe("boom");
    expect(store.loaded).toBe(false);
  });

  it("loads the templates, and toasts when they can't be loaded", async () => {
    const tpl = { id: "astro-starter", name: "Astro", description: "d", framework: "astro" };
    const templates = vi.fn(async () => ({ templates: [tpl] }));
    const store = setup({ templates });
    await store.loadTemplates();
    expect(store.templates).toEqual([tpl]);

    const failing = setup({
      templates: vi.fn(async () => {
        throw new Error("daemon down");
      }),
    });
    await failing.loadTemplates();
    expect(failing.templates).toEqual([]);
    expect(h.toastError).toHaveBeenCalledWith("daemon down");
  });

  it("creates a project with a trimmed name", async () => {
    const createProject = vi.fn(async (name: string) => project("my-site", { name }));
    const store = setup({ createProject });
    const created = await store.create("  My Site ", "astro-starter");
    expect(createProject).toHaveBeenCalledWith("My Site", "astro-starter");
    expect(created.id).toBe("my-site");
    expect(store.projects).toHaveLength(1);
    expect(store.projects[0]!.name).toBe("My Site");
  });

  it("rejects an empty name without calling the daemon", async () => {
    const createProject = vi.fn();
    const store = setup({ createProject });
    await expect(store.create("   ")).rejects.toThrow(/required/);
    expect(createProject).not.toHaveBeenCalled();
  });

  it("removes a project", async () => {
    const deleteProject = vi.fn(async () => ({ deleted: "a" }));
    const store = setup({ listProjects: async () => [project("a"), project("b")], deleteProject });
    await store.load();
    await store.remove("a");
    expect(deleteProject).toHaveBeenCalledWith("a");
    expect(store.projects.map((p) => p.id)).toEqual(["b"]);
  });

  it("applies devserver.status events and reloads after reconnect", async () => {
    const listProjects = vi.fn(async () => [project("a", { devserver: "starting", port: 1 })]);
    const store = setup({ listProjects });
    await store.load();
    h.daemon.emit({ type: "devserver.status", projectId: "a", state: "ready", port: 4321 });
    expect(store.projects[0]).toMatchObject({ devserver: "ready", port: 4321 });
    h.daemon.simulateReconnect();
    expect(listProjects).toHaveBeenCalledTimes(2);
  });

  it("keeps a devserver.status event that arrives while an older list is still loading", async () => {
    let answer!: (list: Project[]) => void;
    const listProjects = vi.fn(() => new Promise<Project[]>((r) => { answer = r; }));
    const store = setup({ listProjects });
    const loading = store.load();
    h.daemon.emit({ type: "devserver.status", projectId: "a", state: "ready", port: 4001 });
    answer([project("a", { devserver: "starting" }), project("b", { devserver: "starting" })]);
    await loading;
    expect(store.projects.map((p) => [p.devserver, p.port])).toEqual([["ready", 4001], ["starting", 4000]]);

    // A list asked for after the event is newer than it.
    const again = store.load();
    answer([project("a", { devserver: "crashed" })]);
    await again;
    expect(store.projects[0]!.devserver).toBe("crashed");
  });

  it("reloads the list when the event socket first opens: earlier events were missed", async () => {
    let state: Project["devserver"] = "starting";
    h.daemon = createFakeDaemon({ listProjects: async () => [project("a", { devserver: state })] });
    h.daemon.status.value = "connecting";
    setActivePinia(createPinia());
    const store = useProjectsStore();
    await store.load();
    state = "ready";
    h.daemon.status.value = "open";
    await vi.waitFor(() => expect(store.projects[0]!.devserver).toBe("ready"));
  });

  it("ignores an older list that answers after a newer one", async () => {
    const answers: ((list: Project[]) => void)[] = [];
    const store = setup({ listProjects: () => new Promise<Project[]>((r) => answers.push(r)) });
    const older = store.load();
    const newer = store.load();
    answers[1]!([project("a", { devserver: "ready" })]);
    await newer;
    answers[0]!([project("a", { devserver: "starting" })]);
    await older;
    expect(store.projects[0]!.devserver).toBe("ready");
  });

  it("shows no error from an older load that fails while a newer one is on its way", async () => {
    const calls: { ok: (list: Project[]) => void; fail: (e: Error) => void }[] = [];
    const store = setup({ listProjects: () => new Promise<Project[]>((ok, fail) => calls.push({ ok, fail })) });
    const older = store.load();
    const newer = store.load();
    calls[0]!.fail(new Error("boom"));
    await older;
    expect(store.error).toBeNull();
    expect(store.loading).toBe(true);
    calls[1]!.ok([project("a")]);
    await newer;
    expect(store.error).toBeNull();
    expect(store.loading).toBe(false);
  });

  it("reloads the list when the server reports events.lagged", async () => {
    const listProjects = vi.fn(async () => [project("a")]);
    setup({ listProjects });
    h.daemon.emit({ type: "events.lagged", missed: 5 });
    await vi.waitFor(() => expect(listProjects).toHaveBeenCalledTimes(1));
  });

  it("toasts Opening [site] when cloning a repo", async () => {
    const cloneProject = vi.fn(async () => project("site", { name: "site", repo: "acme/site" }));
    const store = setup({ cloneProject });
    const created = await store.cloneRepo("acme/site");
    expect(h.toastInfo).toHaveBeenCalledWith("Opening site\u2026");
    expect(created.repo).toBe("acme/site");
  });

  it("connects a project to a GitHub repo and shows the repo on its card", async () => {
    const connectProject = vi.fn(async () => ({ project: project("a", { repo: "ada/a" }), uploaded: true }));
    const store = setup({ listProjects: async () => [project("a"), project("b")], connectProject });
    await store.load();
    const result = await store.connectRepo("a", "ada/a");
    expect(connectProject).toHaveBeenCalledWith("a", "ada/a");
    expect(result.uploaded).toBe(true);
    expect(store.projects.map((p) => p.repo)).toEqual(["ada/a", null]);
  });

  // F3.2, and create-repo spec F4.2: the link is kept when the upload fails, so the card shows the repo.
  it.each(["push_failed", "workflow_not_allowed"])("shows the repo on the card when connecting linked it but the upload failed (%s)", async (reason) => {
    const connectProject = vi.fn(async () => {
      throw new ApiError("GIT_ERR", "git push failed", 500, { reason });
    });
    const store = setup({ listProjects: async () => [project("a"), project("b")], connectProject });
    await store.load();
    await expect(store.connectRepo("a", "ada/a")).rejects.toMatchObject({ reason });
    expect(store.projects.map((p) => p.repo)).toEqual(["ada/a", null]);
  });

  it.each([
    ["refused", new ApiError("CONFLICT", "other files", 409, { reason: "unrelated_history" })],
    ["failed before linking", new ApiError("GIT_ERR", "git fetch failed", 500)],
  ])("leaves the card as it was when connecting was %s", async (_, err) => {
    const connectProject = vi.fn(async () => {
      throw err;
    });
    const store = setup({ listProjects: async () => [project("a")], connectProject });
    await store.load();
    await expect(store.connectRepo("a", "ada/a")).rejects.toBe(err);
    expect(store.projects[0]!.repo).toBeNull();
  });

  it("patches autoApprove", async () => {
    const updateProject = vi.fn(async (id: string) => project(id, { autoApprove: true }));
    const store = setup({ listProjects: async () => [project("a")], updateProject });
    await store.load();
    await store.setAutoApprove("a", true);
    expect(updateProject).toHaveBeenCalledWith("a", { autoApprove: true });
    expect(store.projects[0]!.autoApprove).toBe(true);
  });
});

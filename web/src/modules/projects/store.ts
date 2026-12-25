import { defineStore } from "pinia";
import { onScopeDispose, ref, watch } from "vue";
import { toast } from "@/lib/toast";
import { useDaemon } from "@/core/daemon";
import { ApiError } from "@/infrastructure";
import type { ConnectResult, Project, Template } from "@/core/types";
import { errorMessage } from "@orso/utils";

export const useProjectsStore = defineStore("projects", () => {
  const daemon = useDaemon();

  const projects = ref<Project[]>([]);
  const loading = ref(false);
  const loaded = ref(false);
  const creating = ref(false);
  const error = ref<string | null>(null);
  const templates = ref<Template[]>([]);

  let loads = 0;
  let applied = 0;
  /** Each project's last dev server event, with the newest load that had started by then. */
  const events = new Map<string, { load: number; devserver: Project["devserver"]; port?: number }>();

  async function load() {
    const run = ++loads;
    loading.value = true;
    error.value = null;
    try {
      const list = await daemon.api.listProjects();
      if (run < applied) return;
      applied = run;
      // An event that arrived while this list was on its way is newer than the list.
      projects.value = list.map((p) => {
        const e = events.get(p.id);
        return e && e.load >= run ? { ...p, devserver: e.devserver, port: e.port ?? p.port } : p;
      });
      loaded.value = true;
    } catch (e) {
      if (run === loads) error.value = errorMessage(e);
    } finally {
      if (run === loads) loading.value = false;
    }
  }

  /** Load the starters the gallery offers, in the daemon's order. */
  async function loadTemplates() {
    try {
      templates.value = (await daemon.api.templates()).templates;
    } catch (e) {
      toast.error(errorMessage(e));
    }
  }

  /** Create a project (the caller navigates to it). Throws on failure so the dialog can show the error. */
  async function create(name: string, template?: string): Promise<Project> {
    const trimmed = name.trim();
    if (!trimmed) throw new Error("Project name is required");
    creating.value = true;
    try {
      const project = await daemon.api.createProject(trimmed, template);
      projects.value = [...projects.value.filter((p) => p.id !== project.id), project];
      return project;
    } finally {
      creating.value = false;
    }
  }

  /** Open a GitHub repository as a project (the daemon clones it). */
  async function cloneRepo(repo: string): Promise<Project> {
    toast.info(`Opening ${repo.split("/").pop() ?? repo}…`);
    creating.value = true;
    try {
      const project = await daemon.api.cloneProject(repo);
      projects.value = [...projects.value.filter((p) => p.id !== project.id), project];
      return project;
    } finally {
      creating.value = false;
    }
  }

  /** Link a project to its GitHub repo and upload the site; the card then shows the repo,
   *  also when the upload failed (`push_failed`, `workflow_not_allowed`), since the link is kept. */
  async function connectRepo(id: string, repo: string): Promise<ConnectResult> {
    try {
      const result = await daemon.api.connectProject(id, repo);
      projects.value = projects.value.map((p) => (p.id === id ? result.project : p));
      return result;
    } catch (e) {
      if (e instanceof ApiError && (e.reason === "push_failed" || e.reason === "workflow_not_allowed")) {
        projects.value = projects.value.map((p) => (p.id === id ? { ...p, repo } : p));
      }
      throw e;
    }
  }

  /** Open a git repository on this machine as a project, where it is. */
  async function openLocal(path: string): Promise<Project> {
    const project = await daemon.api.openLocalProject(path);
    projects.value = [...projects.value.filter((p) => p.id !== project.id), project];
    return project;
  }

  /** The Mac app's native folder picker: the chosen folder, or null when cancelled. */
  async function pickFolder(): Promise<string | null> {
    return (await daemon.api.pickFolder()).path;
  }

  /** Delete a project (the api client sends the daemon's mandatory `?confirm=true`). */
  async function remove(id: string) {
    await daemon.api.deleteProject(id);
    projects.value = projects.value.filter((p) => p.id !== id);
  }

  async function setAutoApprove(id: string, autoApprove: boolean) {
    const updated = await daemon.api.updateProject(id, { autoApprove });
    projects.value = projects.value.map((p) => (p.id === id ? { ...p, ...updated } : p));
  }

  /** Write starter `orso.json` + skills, then start the preview. */
  async function init(id: string): Promise<Project> {
    const updated = await daemon.api.initProject(id);
    projects.value = projects.value.map((p) => (p.id === id ? { ...p, ...updated } : p));
    return updated;
  }

  const offs = [
    daemon.on("devserver.status", (e) => {
      events.set(e.projectId, { load: loads, devserver: e.state, port: e.port });
      projects.value = projects.value.map((p) =>
        p.id === e.projectId
          ? { ...p, devserver: e.state, port: e.port ?? p.port }
          : p,
      );
    }),
    // Events in a gap (socket drop, or the server reporting `events.lagged`) are gone: refetch.
    daemon.onReconnected(() => void load()),
    daemon.on("events.lagged", () => void load()),
  ];
  // Events sent before the socket first opened are gone too, and that isn't a reconnect.
  if (daemon.status.value !== "open") {
    const stop = watch(daemon.status, (status) => {
      if (status !== "open") return;
      stop();
      void load();
    });
  }
  onScopeDispose(() => offs.forEach((off) => off()));

  return {
    projects,
    loading,
    loaded,
    creating,
    error,
    templates,
    loadTemplates,
    cloneRepo,
    connectRepo,
    openLocal,
    pickFolder,
    load,
    create,
    remove,
    setAutoApprove,
    init,
  };
});

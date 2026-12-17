import { createRouter, createWebHistory, type RouteRecordRaw, type RouterHistory } from "vue-router";
import HomePage from "@/app/HomePage.vue";
import ProjectPage from "@/app/ProjectPage.vue";
import { firstTab, isTabHidden } from "@/lib/tabOrder";

// Each tab's panel loads when it is first opened, so start-up doesn't pay for the editor,
// the file trees and every other panel at once. The shell and the home page stay in the app chunk.
import { CheckpointsPanel } from "@/modules/checkpoints";
import { ContentPanel } from "@/modules/content";
import { DesignPanel } from "@/modules/design";
import { ChangesPage } from "@/modules/changes";
import { FilesPanel } from "@/modules/files";
import { PluginsPanel } from "@/modules/plugins";
import { ReviewPanel } from "@/modules/review";
import { AppSettingsPage, SettingsPanel } from "@/modules/settings";

/** URL segment for a project workspace page (matches the tab labels). */
export type ProjectTab = "preview" | "content" | "design" | "code" | "changes" | "history" | "review" | "settings" | "plugins";

/** App-level settings tabs, kept in the URL so a section can be linked to directly. */
export type AppSettingsTab = "assistant" | "builder" | "github" | "appearance" | "keybindings" | "experimental" | "about";

export const APP_SETTINGS_TABS: readonly AppSettingsTab[] = [
  "assistant",
  "builder",
  "github",
  "appearance",
  "keybindings",
  "experimental",
  "about",
];

const ProjectPreviewPage = { name: "ProjectPreviewPage", render: () => null };

// Project pages live under `/p/`, the prefix the daemon serves `index.html` for (see
// `spaRoutePrefixes` in wails/static/static.go), so deep links and reloads work.
/** Plugins and Code are off until turned on in Settings: until then a link to one opens the first tab. */
function leaveIfHidden(tab: ProjectTab, id: string) {
  return isTabHidden(tab) ? { name: `project-${firstTab()}`, params: { id } } : true;
}

export const routes: RouteRecordRaw[] = [
  { path: "/", name: "home", component: HomePage },
  { path: "/settings", name: "app-settings", component: AppSettingsPage },
  {
    path: "/p/:id",
    component: ProjectPage,
    props: true,
    children: [
      // A bare project link opens the first tab in the viewer's rail order.
      { path: "", redirect: () => ({ name: `project-${firstTab()}` }) },
      { path: "preview", name: "project-preview", component: ProjectPreviewPage },
      {
        path: "content/:collection?/:entry(.*)?",
        name: "project-content",
        component: ContentPanel,
        props: (r) => ({
          projectId: r.params.id as string,
          collection: (r.params.collection as string) || undefined,
          entry: (r.params.entry as string) || undefined,
        }),
      },
      {
        path: "design",
        name: "project-design",
        component: DesignPanel,
        props: (r) => ({ projectId: r.params.id as string }),
      },
      {
        path: "code/:path(.*)?",
        name: "project-code",
        component: FilesPanel,
        beforeEnter: (to) => leaveIfHidden("code", to.params.id as string),
        props: (r) => ({ projectId: r.params.id as string, path: (r.params.path as string) || undefined }),
      },
      {
        // What the open task changes against the live site; opened from the header's Changes button.
        path: "changes",
        name: "project-changes",
        component: ChangesPage,
        props: (r) => ({ projectId: r.params.id as string }),
      },
      {
        path: "history/:sha?",
        name: "project-history",
        component: CheckpointsPanel,
        props: (r) => ({ projectId: r.params.id as string, sha: (r.params.sha as string) || undefined }),
      },
      {
        path: "review/:number?",
        name: "project-review",
        component: ReviewPanel,
        props: (r) => ({
          projectId: r.params.id as string,
          number: r.params.number ? Number(r.params.number) : undefined,
          page: "conversation",
        }),
      },
      {
        path: "review/:number/files",
        name: "project-review-files",
        component: ReviewPanel,
        props: (r) => ({ projectId: r.params.id as string, number: Number(r.params.number), page: "files" }),
      },
      {
        path: "plugins",
        name: "project-plugins",
        component: PluginsPanel,
        beforeEnter: (to) => leaveIfHidden("plugins", to.params.id as string),
        props: (r) => ({ projectId: r.params.id as string }),
      },
      {
        path: "settings",
        name: "project-settings",
        component: SettingsPanel,
        props: (r) => ({ projectId: r.params.id as string }),
      },
    ],
  },
  { path: "/:pathMatch(.*)*", redirect: "/" },
];

/** A project tab's path; with no tab, the first one in the viewer's rail order. */
export function projectPath(id: string, tab: ProjectTab = firstTab()) {
  return `/p/${encodeURIComponent(id)}/${tab}`;
}

/** App-level settings, with the tab in the query so every section is linkable. */
export function settingsPath(tab: AppSettingsTab = "assistant") {
  return `/settings?tab=${tab}`;
}

/** Each segment is encoded but the slashes are kept, so nested paths read naturally in the URL. */
const segments = (path: string) => path.split("/").map(encodeURIComponent).join("/");

export function contentPath(id: string, collection?: string | null, entry?: string | null) {
  const base = projectPath(id, "content");
  if (!collection) return base;
  return entry ? `${base}/${encodeURIComponent(collection)}/${segments(entry)}` : `${base}/${encodeURIComponent(collection)}`;
}

export function codePath(id: string, path?: string | null) {
  const base = projectPath(id, "code");
  return path ? `${base}/${segments(path)}` : base;
}

export function changesPath(id: string) {
  return projectPath(id, "changes");
}

export function historyPath(id: string, sha?: string | null) {
  const base = projectPath(id, "history");
  return sha ? `${base}/${encodeURIComponent(sha)}` : base;
}

/** A change's page: its Conversation (default) or its Review (the preview and what changed). */
export type ReviewPage = "conversation" | "files";

export function reviewPath(id: string, number?: number | null, page: ReviewPage = "conversation") {
  const base = projectPath(id, "review");
  if (!number) return base;
  return page === "files" ? `${base}/${number}/files` : `${base}/${number}`;
}

export function projectTabFromRoute(name: string | symbol | null | undefined): ProjectTab {
  if (name === "project-content") return "content";
  if (name === "project-design") return "design";
  if (name === "project-code") return "code";
  if (name === "project-changes") return "changes";
  if (name === "project-history") return "history";
  if (name === "project-review" || name === "project-review-files") return "review";
  if (name === "project-settings") return "settings";
  if (name === "project-plugins") return "plugins";
  return "preview";
}

export function createAppRouter(history: RouterHistory = createWebHistory()) {
  return createRouter({ history, routes });
}

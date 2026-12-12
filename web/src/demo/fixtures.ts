import { branchDiff, chatHistory, checkpointLog, createChat, listChats, sendMessage } from "./agent";
import { designDoc, file, saveDesign, saveSettings, settings, tree } from "./repo";
import { contentCatalog, contentEntries, contentEntry, contentPreviewPath, saveEntry } from "./content";
import type { Change, GithubStatus, Project, SetupStatus } from "@/core/types";

export const DEMO_PROJECT: Project = {
  id: "demo",
  name: "orso-site",
  port: 4321,
  devserver: "ready",
  autoApprove: false,
  repo: "orso/site",
};

const SETUP: SetupStatus = {
  git: true,
  gh: true,
  githubSignedIn: true,
  providers: [{ id: "claude", name: "Claude Code", available: true, installed: true, signedIn: true, chatReady: true }],
  projectsDir: "/Users/you/Orso",
  setupDismissed: true,
  assistantOrder: null,
};

const GITHUB: GithubStatus = {
  configured: true,
  deviceFlow: false,
  source: "cli",
  user: { login: "you", id: 1, name: "You", avatarUrl: "" },
};

export const DEMO_TASK: Change = { branch: "task/launch-week", title: "Launch week", lastEdited: Math.floor(Date.now() / 1000) - 600 };

export type Hit = { body: unknown; status?: number } | Response | null;
type Handler = (m: RegExpMatchArray, query: URLSearchParams, body: unknown) => Hit | Promise<Hit>;

/** Each entry: method, path pattern, answer. The first match wins. */
const routes: [string, RegExp, Handler][] = [
  ["GET", /^\/api\/health$/, () => ({ body: { ok: true, version: "demo" } })],
  ["GET", /^\/api\/projects$/, () => ({ body: { projects: [DEMO_PROJECT] } })],
  ["GET", /^\/api\/setup\/status$/, () => ({ body: SETUP })],
  ["GET", /^\/api\/github\/status$/, () => ({ body: GITHUB })],
  ["GET", /^\/api\/setup\/rail-order$/, () => ({ body: { order: null } })],
  ["GET", /^\/api\/setup\/keybindings$/, () => ({ body: { overrides: null } })],
  ["GET", /^\/api\/setup\/features$/, () => ({ body: { enabled: [] } })],
  ["GET", /^\/api\/content\/collections$/, () => ({ body: contentCatalog() })],
  ["GET", /^\/api\/content\/entries$/, (_m, q) => ({ body: contentEntries(q.get("collection") ?? "") })],
  [
    "GET",
    /^\/api\/content\/entry$/,
    (_m, q) => {
      const entry = contentEntry(q.get("collection") ?? "", q.get("id") ?? "");
      return entry ? { body: entry } : { body: { error: { code: "NOT_FOUND", message: "no such entry" } }, status: 404 };
    },
  ],
  ["PUT", /^\/api\/content\/entry$/, (_m, _q, body) => ({ body: saveEntry(body as Parameters<typeof saveEntry>[0]) })],
  ["POST", /^\/api\/content\/preview-path$/, (_m, _q, body) => {
    const b = body as { collection: string; id: string };
    return { body: contentPreviewPath(b.collection, b.id) };
  }],
  ["GET", /^\/api\/content\/history$/, () => ({ body: { versions: [] } })],
  ["GET", /^\/api\/tree$/, (_m, q) => ({ body: tree(q.get("path") ?? "") })],
  [
    "GET",
    /^\/api\/file$/,
    (_m, q) => {
      const found = file(q.get("path") ?? "");
      return found ? { body: found } : { body: { error: { code: "NOT_FOUND", message: "no such file" } }, status: 404 };
    },
  ],
  ["GET", /^\/api\/design$/, () => ({ body: designDoc() })],
  ["PUT", /^\/api\/design$/, (_m, _q, body) => ({ body: saveDesign(body as Parameters<typeof saveDesign>[0]) })],
  ["GET", /^\/api\/settings$/, () => ({ body: settings() })],
  ["PUT", /^\/api\/settings$/, (_m, _q, body) => ({ body: saveSettings(body as Parameters<typeof saveSettings>[0]) })],
  ["GET", /^\/api\/changes\/active$/, () => ({ body: DEMO_TASK })],
  ["GET", /^\/api\/changes$/, () => ({ body: { changes: [DEMO_TASK] } })],
  ["GET", /^\/api\/changes\/[^/]+\/edits$/, () => ({ body: { hasEdits: true } })],
  ["GET", /^\/api\/changes\/[^/]+\/status$/, () => ({ body: { pr: null } })],
  ["GET", /^\/api\/branch-diff$/, () => ({ body: { base: "main", branch: DEMO_TASK.branch, diff: branchDiff() } })],
  ["GET", /^\/api\/changes\/sync$/, () => ({ body: { needed: false } })],
  ["GET", /^\/api\/changes\/live$/, () => ({ body: { url: null } })],
  ["GET", /^\/api\/changes\/conflicts$/, () => ({ body: { sessions: [] } })],
  ["GET", /^\/api\/projects\/[^/]+\/reviews$/, () => ({ body: { reviews: [], more: false } })],
  ["GET", /^\/api\/projects\/[^/]+\/pins$/, () => ({ body: { pins: [] } })],
  ["GET", /^\/api\/projects\/[^/]+\/preview$/, () => ({ body: { port: 4321, token: null } })],
  ["GET", /^\/api\/chat\/providers$/, () => ({ body: { providers: [{ id: "claude", command: ["claude"], acp: ["claude-acp"], displayName: "Claude Code" }] } })],
  ["GET", /^\/api\/chat\/providers\/[^/]+\/models$/, () => ({ body: { models: [{ id: "default", name: "Default" }] } })],
  ["GET", /^\/api\/setup\/runtimes$/, () => ({ body: { providers: SETUP.providers } })],
  ["GET", /^\/api\/chat\/[^/]+\/([^/]+)$/, (m) => {
      const history = chatHistory(decodeURIComponent(m[1]!));
      return history ? { body: history } : { body: { error: { code: "NOT_FOUND", message: "no such chat" } }, status: 404 };
    }],
  ["GET", /^\/api\/chat\/[^/]+$/, () => ({ body: listChats() })],
  ["POST", /^\/api\/chat\/[^/]+$/, (_m, _q, body) => ({ body: createChat((body as { provider?: string })?.provider ?? "claude") })],
  [
    "POST",
    /^\/api\/chat\/[^/]+\/([^/]+)\/message$/,
    (m, _q, body) => (sendMessage(decodeURIComponent(m[1]!), String((body as { text?: string })?.text ?? "")) ? new Response(null, { status: 202 }) : null),
  ],
  ["GET", /^\/api\/checkpoints$/, () => ({ body: checkpointLog() })],
  ["GET", /^\/api\/setup\/tours$/, () => ({ body: { seen: ["modes"] } })],
];

/** The demo daemon's REST surface: `null` means "not handled" (the caller logs it and answers 404). */
export async function route(method: string, path: string, query: URLSearchParams, body: unknown): Promise<Hit> {
  for (const [m, pattern, handler] of routes) {
    if (m !== method) continue;
    const match = path.match(pattern);
    if (match) return handler(match, query, body);
  }
  return null;
}

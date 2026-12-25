import { branchDiff, hasEdits, resetTaskEdits, chatHistory, checkpointLog, createChat, listChats, sendMessage } from "./agent";
import { designDoc, file, saveDesign, saveSettings, settings, tree } from "./repo";
import { contentCatalog, contentEntries, contentEntry, contentPreviewPath, saveEntry } from "./content";
import {
  cleanupTask, currentTask, startTask, closedInbox, commentOnReview, decideReview, deployLink, deployState, draftTask, publishTask, readyTask, renameTask,
  reviewConversation, reviewDetail, REVIEW_HEAD, canStartTask, reviewDiff, reviewInbox, reviewPreview, shareTask, taskGone, taskPrUrl, taskStatus,
} from "./review";
import type { Project } from "@/core/types";
import * as setup from "./setup";

export const DEMO_PROJECT: Project = {
  id: "demo",
  name: "orso-site",
  port: 4321,
  devserver: "ready",
  autoApprove: false,
  repo: "orso/site",
};


export type Hit = { body: unknown; status?: number } | Response | null;
type Handler = (m: RegExpMatchArray, query: URLSearchParams, body: unknown) => Hit | Promise<Hit>;

/** Each entry: method, path pattern, answer. The first match wins. */
const routes: [string, RegExp, Handler][] = [
  ["GET", /^\/api\/health$/, () => ({ body: { ok: true, version: "demo" } })],
  ["GET", /^\/api\/projects$/, () => ({ body: { projects: [DEMO_PROJECT] } })],
  ["GET", /^\/api\/setup\/status$/, () => ({ body: setup.setupStatus() })],
  ["POST", /^\/api\/setup\/terminal$/, (_m, _q, body) => setup.runInTerminal(String((body as { command?: unknown })?.command ?? ""))],
  ["POST", /^\/api\/setup\/dismiss$/, () => ({ body: setup.dismissSetup() })],
  ["GET", /^\/api\/setup\/runtimes$/, () => ({ body: setup.setupRuntimes() })],
  ["POST", /^\/api\/setup\/runtimes\/node\/(download|retry)$/, () => ({ body: setup.downloadNode() })],
  ["POST", /^\/api\/setup\/runtimes\/node\/cancel$/, () => ({ body: setup.cancelNode() })],
  ["GET", /^\/api\/github\/status$/, () => ({ body: setup.githubStatus() })],
  ["POST", /^\/api\/github\/device$/, () => ({ body: setup.deviceStart() })],
  ["POST", /^\/api\/github\/device\/poll$/, () => ({ body: setup.devicePoll() })],
  ["POST", /^\/api\/github\/signout$/, () => ({ body: setup.githubSignOut() })],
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
  // After a publish the task is cleaned up and the app is back on main (ENOENT = no active task).
  ["GET", /^\/api\/changes\/active$/, () => (taskGone() ? { body: { error: { code: "ENOENT", message: "on main" } }, status: 404 } : { body: { ...currentTask(), prUrl: taskPrUrl() ?? undefined } })],
  ["POST", /^\/api\/changes$/, (_m, _q, body) => {
    if (!canStartTask()) return { body: { error: { code: "CONFLICT", message: "The demo keeps one draft at a time. Publish this one first." } }, status: 409 };
    resetTaskEdits();
    return { body: startTask((body as { title?: string })?.title?.trim() || "New draft") };
  }],
  ["PATCH", /^\/api\/changes\/[^/]+$/, (_m, _q, body) => {
    const { title, ifNew } = body as { title: string; ifNew?: boolean };
    return { body: renameTask(title, ifNew === true) };
  }],
  ["GET", /^\/api\/changes$/, () => ({ body: { changes: taskGone() ? [] : [currentTask()], defaultBranch: "main" } })],
  ["GET", /^\/api\/changes\/[^/]+\/edits$/, () => ({ body: { hasEdits: hasEdits() } })],
  ["GET", /^\/api\/changes\/[^/]+\/status$/, () => ({ body: { pr: taskStatus() } })],
  ["POST", /^\/api\/changes\/[^/]+\/share$/, () => ({ body: shareTask(currentTask()) })],
  ["POST", /^\/api\/changes\/[^/]+\/ready$/, () => ({ body: { pr: readyTask() } })],
  ["POST", /^\/api\/changes\/[^/]+\/draft$/, () => ({ body: { pr: draftTask() } })],
  ["POST", /^\/api\/changes\/[^/]+\/publish$/, () => ({ body: { pr: publishTask() } })],
  ["POST", /^\/api\/changes\/[^/]+\/cleanup$/, () => ({ body: cleanupTask() })],
  ["GET", /^\/api\/projects\/[^/]+\/deploy$/, () => ({ body: deployState() })],
  ["GET", /^\/api\/projects\/[^/]+\/deploy-url$/, () => ({ body: deployLink() })],
  ["GET", /^\/api\/branch-diff$/, () => ({ body: { base: "main", branch: currentTask().branch, diff: branchDiff() } })],
  ["GET", /^\/api\/changes\/sync$/, () => ({ body: { needed: false } })],
  ["GET", /^\/api\/changes\/live$/, () => ({ body: { url: null } })],
  ["GET", /^\/api\/changes\/conflicts$/, () => ({ body: { sessions: [] } })],
  ["GET", /^\/api\/projects\/[^/]+\/reviews$/, (_m, q) => ({ body: q.get("state") === "closed" ? closedInbox() : reviewInbox() })],
  [
    "GET",
    /^\/api\/projects\/[^/]+\/reviews\/(\d+)$/,
    (m) => {
      const detail = reviewDetail(Number(m[1]));
      return detail ? { body: detail } : { body: { error: { code: "NOT_FOUND", message: "no such change" } }, status: 404 };
    },
  ],
  ["GET", /^\/api\/projects\/[^/]+\/reviews\/\d+\/diff$/, () => new Response(reviewDiff(), { headers: { "Content-Type": "text/plain", "X-Head-Sha": REVIEW_HEAD } })],
  ["GET", /^\/api\/projects\/[^/]+\/reviews\/\d+\/conversation$/, () => ({ body: reviewConversation() })],
  ["GET", /^\/api\/projects\/[^/]+\/reviews\/\d+\/preview$/, () => ({ body: reviewPreview() })],
  ["POST", /^\/api\/projects\/[^/]+\/reviews\/\d+\/decision$/, (_m, _q, body) => {
    const b = body as { decision: string; comment?: string };
    decideReview(b.decision, b.comment);
    return new Response(null, { status: 204 });
  }],
  ["POST", /^\/api\/projects\/[^/]+\/reviews\/\d+\/comments$/, (_m, _q, body) => ({ body: commentOnReview(String((body as { body?: string })?.body ?? "")) })],
  ["GET", /^\/api\/projects\/[^/]+\/preview$/, () => ({ body: { port: 4321, token: null } })],
  ["GET", /^\/api\/chat\/providers$/, () => ({ body: { providers: setup.chatProviders() } })],
  ["GET", /^\/api\/chat\/providers\/[^/]+\/models$/, () => ({ body: { models: [{ id: "default", name: "Default" }] } })],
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

import type { ChatSummary, Checkpoint, DaemonEvent, UiChunk } from "@/core/types";
import { DEMO_PROJECT } from "./fixtures";
import { addBlogPost } from "./content";

/**
 * The demo's assistant: a script, not a model. It answers the three suggested requests (and
 * anything else, politely) by streaming the same chunks the real daemon streams, so the app's own
 * chat renders them: thinking, tool calls, text, a checkpoint, the end of the turn.
 *
 * "Make the homepage headline punchier" really changes the page the visitor is looking at: it
 * writes the new headline to `sessionStorage`, which the embedded landing page applies (see
 * `EditorMode.vue`), and the diff and history in the app move with it.
 */
export interface AgentHooks {
  /** Push a chunk to whoever is streaming this chat. */
  chunk(chatId: string, chunk: UiChunk): void;
  /** Push a daemon event over the event socket. */
  event(event: DaemonEvent): void;
}

export const HEADLINE_KEY = "orso-demo:headline";
const OLD_HEADLINE = "Your GitHub repository is already an AI-native CMS.";
const NEW_HEADLINE = "Your repo is the CMS.";
const EN_JSON = "src/i18n/messages/en.json";

const chats: ChatSummary[] = [];
const logs = new Map<string, UiChunk[]>();
let headlineChanged = false;
/** A task started after a publish: it begins with no edits, without the launch week block. */
let freshTask = false;
let hooks: AgentHooks | null = null;
export const bindAgent = (h: AgentHooks) => (hooks = h);

const LAUNCH_BLOCK = [
  '+      "launch": {',
  '+        "badge": "Launch week",',
  '+        "title": "Five days, five releases",',
  '+        "body": "Follow along as we ship a new feature every day.",',
  '+        "cta": "See the schedule",',
  '+        "days": ["Mon: Forms", "Tue: Preview", "Wed: Agent", "Thu: Reviews", "Fri: Publish"]',
  "+      },",
];

/** True once the task has a diff or a checkpoint. */
export const hasEdits = () => branchDiff() !== "" || checkpoints.length > 0;

/** A new task starts from `main`: nothing changed yet, and no checkpoints. */
export function resetTaskEdits() {
  freshTask = true;
  headlineChanged = false;
  checkpoints.length = 0;
  try {
    sessionStorage.removeItem(HEADLINE_KEY); // so a reloaded landing page frame shows its own headline again
  } catch {
    // Storage blocked: nothing was stored.
  }
}

/** `GET /api/branch-diff`: what "Launch week" changes, plus the headline once the assistant has edited it. */
export function branchDiff(): string {
  if (freshTask && !headlineChanged) return "";
  const headline = headlineChanged
    ? [`-      "headline": "${OLD_HEADLINE}",`, `+      "headline": "${NEW_HEADLINE}",`]
    : [`       "headline": "${OLD_HEADLINE}",`];
  return [
    `diff --git a/${EN_JSON} b/${EN_JSON}`,
    "index 3f2a1c4..9b7d0e2 100644",
    `--- a/${EN_JSON}`,
    `+++ b/${EN_JSON}`,
    freshTask ? "@@ -68,5 +68,5 @@" : "@@ -68,5 +68,12 @@",
    '     "hero": {',
    ...headline,
    ...(freshTask ? [] : LAUNCH_BLOCK),
    '       "secondary": "See how it works"',
    "     }",
    "   }",
    "",
  ].join("\n");
}

const checkpoints: Checkpoint[] = [
  { sha: "c0ffee1", summary: "Add the launch week block", author: "You", ts: Math.floor(Date.now() / 1000) - 900, published: false },
];
export const checkpointLog = () => ({ checkpoints: [...checkpoints].reverse(), root: ".", head: checkpoints.at(-1)?.sha ?? null });

export const listChats = () => ({ chats: [...chats].reverse(), running: chats.find((c) => c.running)?.id ?? null });
/** A chat the daemon has never seen is a 404, which is how the app knows it is a draft. */
export const chatHistory = (id: string) =>
  logs.has(id) ? { chunks: logs.get(id)!, provider: "claude", model: null, running: chats.find((c) => c.id === id)?.running ?? false } : null;

export function createChat(provider: string): ChatSummary {
  const chat: ChatSummary = { id: crypto.randomUUID(), provider, kind: "chat", title: null, updatedAt: Date.now(), live: true, running: false };
  chats.push(chat);
  logs.set(chat.id, []);
  return chat;
}

const sleep = (ms: number) => new Promise<void>((resolve) => setTimeout(resolve, ms));
const SESSION = "demo";

function send(chatId: string, chunk: UiChunk) {
  logs.get(chatId)?.push(chunk);
  hooks?.chunk(chatId, chunk);
}
async function say(chatId: string, text: string) {
  for (const word of text.match(/\S+\s*/g) ?? []) {
    send(chatId, { type: "text_delta", session_id: SESSION, text: word });
    await sleep(28);
  }
}
const step = (id: string, kind: string, title: string, path: string, rawInput: Record<string, unknown> = {}) =>
  ({ toolCallId: id, kind, title, status: "in_progress", locations: [{ path }], rawInput: { path, ...rawInput } });

async function tool(chatId: string, call: Record<string, unknown>, output = "ok", ms = 550) {
  send(chatId, { type: "tool_call", session_id: SESSION, tool_call: call });
  await sleep(ms);
  send(chatId, { type: "tool_call_update", session_id: SESSION, tool_call: { toolCallId: call.toolCallId, status: "completed", rawOutput: output } });
}

function checkpoint(chatId: string, summary: string, files: string[]) {
  const sha = Math.random().toString(16).slice(2, 9);
  const ts = Math.floor(Date.now() / 1000);
  checkpoints.push({ sha, summary, author: "Assistant", ts, published: false });
  send(chatId, { type: "checkpoint", sha, summary, files });
  hooks?.event({ type: "checkpoint.created", projectId: DEMO_PROJECT.id, sha, summary, author: "Assistant", ts });
}

type Plan = (chatId: string) => Promise<void>;

const headlinePlan: Plan = async (id) => {
  send(id, { type: "thought_delta", session_id: SESSION, text: "The hero headline lives in the home page strings. I'll tighten it." });
  await sleep(500);
  await tool(id, step("read-1", "read", "Read en.json", EN_JSON));
  await say(id, `The headline is "${OLD_HEADLINE}" — accurate, but it takes a breath to say. Shorter and more direct: `);
  await tool(id, step("edit-1", "edit", "Edit en.json", EN_JSON, { oldText: OLD_HEADLINE, newText: NEW_HEADLINE }), "Edited", 700);
  headlineChanged = true;
  try {
    sessionStorage.setItem(HEADLINE_KEY, NEW_HEADLINE);
    // The embedded landing page (another frame of this tab) hears the storage event and applies it live.
  } catch {
    // Storage blocked: the page keeps its headline; the rest of the demo still works.
  }
  checkpoint(id, "Make the homepage headline punchier", [EN_JSON]);
  await say(id, `\n\nDone. The headline now reads "${NEW_HEADLINE}" — check the preview. I saved a checkpoint in History.`);
};

const blogPlan: Plan = async (id) => {
  send(id, { type: "thought_delta", session_id: SESSION, text: "A new post goes in the blog collection, as a Markdown file with front matter." });
  await sleep(500);
  const post = addBlogPost();
  await tool(id, step("read-2", "read", "Read introducing-orso.md", "src/content/blog/en/introducing-orso.md"));
  await say(id, "I used the existing post's front matter as the pattern. ");
  await tool(id, step("edit-2", "edit", `Write ${post.id}.md`, post.path), "Created", 800);
  checkpoint(id, "Add a post about our latest update", [post.path]);
  hooks?.event({ type: "content.refresh", projectId: DEMO_PROJECT.id } as DaemonEvent);
  await say(id, `\n\nI drafted "${post.title}" in Blog posts. Open the Content tab to read and edit it; nothing is published until you share the draft.`);
};

const typoPlan: Plan = async (id) => {
  send(id, { type: "thought_delta", session_id: SESSION, text: "Reading the About page copy for typos." });
  await sleep(500);
  await tool(id, step("read-3", "read", "Read about.astro", "src/pages/about.astro"));
  await tool(id, step("search-1", "search", "Search for common typos", "src/pages", { query: "teh|recieve|seperate|occured" }), "No matches", 700);
  await say(id, "I read the About page and searched the site for the usual misspellings. I found nothing to fix, so I left the files as they are.");
};

const generalPlan: Plan = async (id) => {
  send(id, { type: "thought_delta", session_id: SESSION, text: "This is a demo assistant with a few prepared requests." });
  await sleep(500);
  await say(id, "In this demo I only run a few prepared requests: try \"Make the homepage headline punchier\", \"Write a new blog post about our latest update\" or \"Fix typos on the About page\". In the real app I edit your site for any request, and save a checkpoint after each turn.");
};

function planFor(text: string): Plan {
  if (/headline|punch|hero|title/i.test(text)) return headlinePlan;
  if (/blog|post|write|article/i.test(text)) return blogPlan;
  if (/typo|about|proofread|spell/i.test(text)) return typoPlan;
  return generalPlan;
}

/** What the writer typed: the composer appends the page context on the lines after it. */
const clean = (text: string) => text.split("\n").find((line) => line.trim())?.trim() ?? text;

/** `POST /api/chat/{project}/{chat}/message`: runs one scripted turn in the background. */
export function sendMessage(chatId: string, text: string) {
  // The first message creates a chat the app only knew as a draft.
  let chat = chats.find((c) => c.id === chatId);
  if (!chat) {
    chat = { ...createChat("claude"), id: chatId };
    chats[chats.length - 1] = chat;
    logs.set(chatId, []);
  }
  const ask = clean(text);
  chat.running = true;
  chat.title ??= ask.length > 60 ? `${ask.slice(0, 57)}…` : ask;
  chat.updatedAt = Date.now();
  send(chatId, { type: "user_text", session_id: SESSION, text });
  void (async () => {
    try {
      await planFor(ask)(chatId);
    } finally {
      send(chatId, { type: "turn_end", session_id: SESSION, stop_reason: "end_turn" });
      chat.running = false;
      chat.updatedAt = Date.now();
      hooks?.event({ type: "chat.turn", projectId: DEMO_PROJECT.id, chatId });
    }
  })();
  return true;
}


import type { DaemonEvent, DevicePoll, DeviceStart, GithubStatus, RuntimeStatus, SetupProvider, SetupStatus } from "@/core/types";
import { INSTALL_GUIDES } from "@/modules/assistant";

/**
 * First-run setup, faked: a visit from the landing page starts with nothing installed, and the wizard's buttons work.
 * The terminal plays a short scripted install or sign-in, the site builder "downloads" with a
 * progress bar, and GitHub sign-in shows a code that is approved a few seconds later.
 * Nothing is installed and no network is reached.
 */

const NAMES: Record<string, string> = { opencode: "OpenCode", claude: "Claude Code", codex: "Codex", cursor: "Cursor" };
const VERSIONS: Record<string, string> = { opencode: "1.2.4", claude: "2.1.0", codex: "0.9.3", cursor: "1.4.0", node: "22.12.0" };
const USER = { login: "you", id: 1, name: "You", avatarUrl: "" };

const idle = (): RuntimeStatus => ({ phase: "notDownloaded", version: null, source: null, progress: null, message: null });
const ready = (id: string): RuntimeStatus => ({ phase: "ready", version: VERSIONS[id] ?? null, source: "managed", progress: null, message: null });

interface Assistant {
  installed: boolean;
  signedIn: boolean;
}

let assistants: Record<string, Assistant>;
let node: RuntimeStatus;
let githubUser: typeof USER | null;
let devicePolls: number;
let dismissed: boolean;

/** Back to a brand-new machine. */
export function resetSetup() {
  assistants = Object.fromEntries(Object.keys(NAMES).map((id) => [id, { installed: false, signedIn: false }]));
  node = idle();
  githubUser = null;
  devicePolls = 0;
  dismissed = false;
}
resetSetup();

let push: (event: DaemonEvent) => void = () => {};
/** Where node's download progress goes (the app's event socket). */
export function bindSetup(emit: (event: DaemonEvent) => void) {
  push = emit;
}

function provider(id: string): SetupProvider {
  const a = assistants[id]!;
  const chatReady = a.installed && a.signedIn;
  return {
    id,
    name: NAMES[id]!,
    available: a.installed,
    runtime: a.installed ? ready(id) : idle(),
    installed: a.installed,
    signedIn: a.installed ? a.signedIn : null,
    chatReady,
    freeModels: id === "opencode",
    reason: chatReady ? null : a.installed ? "Sign in to start chatting." : null,
  };
}

export const providers = () => Object.keys(NAMES).map(provider);

export function setupStatus(): SetupStatus {
  return {
    git: true,
    gh: false,
    githubSignedIn: githubUser != null,
    node: { ...node },
    providers: providers(),
    projectsDir: "/Users/you/Orso",
    setupDismissed: dismissed,
    assistantOrder: null,
  };
}

export const setupRuntimes = () => ({ node: { ...node }, git: null, providers: providers() });

/** Leaving setup (finished, skipped, or not shown for this visit): whatever was left out is set up anyway, so the rest of the demo works. */
export function dismissSetup() {
  dismissed = true;
  if (!Object.values(assistants).some((a) => a.installed && a.signedIn)) assistants.claude = { installed: true, signedIn: true };
  if (node.phase !== "ready") node = ready("node");
  githubUser ??= USER;
  return { dismissed: true as const };
}

/** The assistants that can chat, for `/api/chat/providers` (Claude Code when none is set up yet). */
export function chatProviders() {
  const ids = Object.keys(NAMES).filter((id) => assistants[id]!.installed && assistants[id]!.signedIn);
  return (ids.length ? ids : ["claude"]).map((id) => ({ id, command: [id], acp: [`${id}-acp`], displayName: NAMES[id] }));
}

const sleep = (ms: number) => new Promise<void>((resolve) => setTimeout(resolve, ms));

/** `POST /api/setup/runtimes/node/download`: a few seconds of progress events, then ready. */
export function downloadNode(): RuntimeStatus {
  if (node.phase === "downloading" || node.phase === "ready") return { ...node };
  node = { ...idle(), phase: "downloading", progress: 0 };
  void (async () => {
    for (const progress of [12, 31, 54, 72, 90, 100]) {
      await sleep(450);
      if (node.phase !== "downloading") return; // cancelled
      node = { ...node, progress };
      push({ type: "setup.runtime", runtime: "node", phase: "downloading", progress });
    }
    node = ready("node");
    push({ type: "setup.runtime", runtime: "node", phase: "ready", version: node.version, source: "managed", progress: null, message: null });
  })();
  return { ...node };
}

export function cancelNode(): RuntimeStatus {
  if (node.phase === "downloading") node = idle();
  return { ...node };
}

export function githubStatus(): GithubStatus {
  return { configured: true, deviceFlow: true, source: githubUser ? "oauth" : null, user: githubUser };
}

export function deviceStart(): DeviceStart {
  devicePolls = 0;
  // Not an https address, so the wizard shows no "Open GitHub" link out of the demo.
  return { userCode: "ORSO-2026", verificationUri: "github.com/login/device", expiresIn: 900, interval: 2 };
}

/** Approved on the second poll, as if the visitor entered the code on GitHub. */
export function devicePoll(): DevicePoll {
  devicePolls += 1;
  if (devicePolls < 2) return { status: "pending" };
  githubUser = USER;
  return { status: "signedIn", user: USER };
}

export function githubSignOut() {
  githubUser = null;
  return { signedOut: true as const };
}

/**
 * `POST /api/setup/terminal`: no real Terminal in a browser, so the command "finishes" a moment later and the wizard's polling sees it.
 * Knows only the assistant commands: the real daemon also allows the `gh` guide's, which the demo never shows (it offers GitHub sign-in).
 */
export function runInTerminal(command: string) {
  const script = terminalScript(command);
  if (!script) return { body: { error: { code: "BADREQ", message: "orso can't run that command for you" } }, status: 400 };
  void sleep(1500).then(script.done);
  return { body: { opened: true as const } };
}

/** What the built-in terminal prints for a setup command, and what the command changes. */
export function terminalScript(command: string): { lines: string[]; done: () => void } | null {
  for (const [id, guide] of Object.entries(INSTALL_GUIDES)) {
    const name = NAMES[id] ?? id;
    if (command === guide.install) {
      return {
        lines: [
          `Downloading ${name} ${VERSIONS[id]} for macOS (arm64)…`,
          "######################################################################## 100.0%",
          `Installed ${id} to ~/.local/bin/${id}`,
        ],
        done: () => (assistants[id]!.installed = true),
      };
    }
    if (command === guide.signIn) {
      return {
        lines: [`Opening your browser to sign in to ${name}…`, "Waiting for approval…", "\x1b[32m✓\x1b[0m Signed in as you@example.com"],
        done: () => {
          assistants[id]!.installed = true;
          assistants[id]!.signedIn = true;
        },
      };
    }
  }
  return null;
}

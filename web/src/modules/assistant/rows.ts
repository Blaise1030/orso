// Pure row model for assistant setup. No Vue and no daemon calls, so the state
// machine, ordering and copy are easy to test (and reusable by the setup UI).
//
// Copy rules: never show "agent", "CLI", "ACP", "SDK", "npx", "PATH" or
// "runtime" in prose. Keep the product words: assistant, site, install. The
// install guide (`install.ts`) shows the vendors' Terminal commands as-is.
//
// orso does not download the assistants: a row the user has not installed
// offers "Set up", which opens the install guide. Only the site builder (Node)
// keeps the download states.

import type { RuntimePhase, RuntimeSource, RuntimeStatus, SetupProvider } from "@/core/types";

/**
 * The default order: the recommendation first, then the plan-backed assistants.
 * The user can drag their own order in App settings → Assistants (`orderIds`).
 */
export const PROVIDER_ORDER = ["opencode", "codex", "claude", "cursor"] as const;

/** Fallback names when a daemon (or a test) does not send one. */
export const PROVIDER_NAMES: Record<string, string> = {
  opencode: "OpenCode",
  codex: "Codex",
  claude: "Claude",
  cursor: "Cursor",
  node: "Site builder",
};

/** What each row says about the account it needs (or what it is for). */
export const PROVIDER_DESCRIPTIONS: Record<string, string> = {
  opencode: "Free models after you sign in.",
  codex: "Uses your ChatGPT plan.",
  claude: "Uses your Claude plan.",
  cursor: "Uses your Cursor plan.",
  node: "Lets orso build and preview your site.",
};

/** The exact user-facing labels, kept together so tests can assert on them. */
export const LABELS = {
  download: "Download",
  setUp: "Set up",
  notInstalled: "Not installed",
  notReady: "Not ready",
  downloading: "Downloading",
  cancel: "Cancel",
  settingUp: "Setting up…",
  retry: "Retry",
  update: "Update",
  connect: "Connect",
  signIn: "Sign in",
  connected: "Connected",
  signInRequired: "Sign-in required",
  downloadFailed: "Download failed",
  updateAvailable: "Update available",
} as const;

export type RowTone = "success" | "warning" | "destructive" | "muted";

/** The one action a row offers; `none` while there is nothing to press. */
export type RowAction =
  /** Open the install guide (an assistant that is not installed yet). */
  | "setup"
  | "download"
  | "cancel"
  | "retry"
  | "update"
  | "connect"
  | "signIn"
  | "none";

export interface AssistantRow {
  id: string;
  name: string;
  /** Account requirement, or what the site builder is for. */
  description: string;
  recommended: boolean;
  phase: RuntimePhase;
  version: string | null;
  source: RuntimeSource | null;
  /** How the assistant was added (`local` / `registry`); null for built-ins. */
  agentSource: "local" | "registry" | null;
  /** True when Settings may call remove for this row. */
  removable: boolean;
  /** 0–100 while downloading, else null. */
  progress: number | null;
  message: string | null;
  /** The headline under the name: Connected, Sign-in required, Download failed, … */
  status: string;
  action: RowAction;
  actionLabel: string;
  tone: RowTone;
  signInRequired: boolean;
  chatReady: boolean;
  freeModels: boolean;
  provider: SetupProvider;
}

function agentSourceOf(provider: SetupProvider): "local" | "registry" | null {
  if (provider.source === "local" || provider.source === "registry") return provider.source;
  return null;
}

function descriptionFor(provider: SetupProvider): string {
  if (provider.source === "local") return "Local command.";
  if (provider.source === "registry") return "Third-party assistant.";
  return PROVIDER_DESCRIPTIONS[provider.id] ?? "";
}

const EMPTY_RUNTIME: RuntimeStatus = {
  phase: "notDownloaded",
  version: null,
  source: null,
  progress: null,
  message: null,
};

/** The runtime a provider reports; older daemons only send `available`/`installed`. */
export function runtimeOf(provider: SetupProvider): RuntimeStatus {
  if (provider.runtime) return provider.runtime;
  if (provider.installed || provider.available) {
    return { ...EMPTY_RUNTIME, phase: "ready", source: "system" };
  }
  return EMPTY_RUNTIME;
}

/** Round and clamp a download percentage so a bad event cannot render "140%". */
export function clampProgress(progress: number | null | undefined): number | null {
  if (progress == null || !Number.isFinite(progress)) return null;
  return Math.min(100, Math.max(0, Math.round(progress)));
}

/**
 * Rank a provider for display. Unknown ids keep their daemon order after the
 * known ones. The rank depends only on the id, never on its state: a row never
 * jumps while its download, sign-in or connect state changes.
 */
function rank(id: string): number {
  const index = (PROVIDER_ORDER as readonly string[]).indexOf(id);
  return index < 0 ? PROVIDER_ORDER.length : index;
}

/**
 * Every id exactly once, in the user's order: saved ids first (ones not offered
 * now dropped), then any assistant added since, in the default order. With no
 * saved order this is the default order, unknown ids after the known ones.
 */
export function orderIds(ids: readonly string[], saved?: readonly string[] | null): string[] {
  const byDefault = ids
    .map((id, index) => ({ id, index }))
    .sort((a, b) => rank(a.id) - rank(b.id) || a.index - b.index)
    .map(({ id }) => id);
  if (!saved?.length) return byDefault;
  const known = new Set(byDefault);
  const ordered = saved.filter((id) => known.delete(id));
  return [...ordered, ...byDefault.filter((id) => known.has(id))];
}

export function orderProviders(
  providers: readonly SetupProvider[],
  saved?: readonly string[] | null,
): SetupProvider[] {
  const byId = new Map(providers.map((p) => [p.id, p] as const));
  return orderIds(providers.map((p) => p.id), saved).map((id) => byId.get(id)!);
}

/** Derive one row's phase, labels and action. */
export function deriveRow(provider: SetupProvider): AssistantRow {
  const runtime = runtimeOf(provider);
  const phase = runtime.phase;
  const progress = phase === "downloading" ? clampProgress(runtime.progress) : null;
  const signedIn = provider.signedIn ?? null;
  const freeModels = provider.freeModels === true;
  const chatReady = provider.chatReady ?? (phase === "ready" || phase === "updateAvailable");
  // OpenCode free models need a working Console login (`signedIn === true`).
  // Other assistants only force sign-in when the daemon says signed out.
  const signInRequired =
    phase === "ready" &&
    (provider.id === "opencode" ? signedIn !== true : signedIn === false);

  const agentSource = agentSourceOf(provider);
  const base: RowBase = {
    id: provider.id,
    name: provider.name || PROVIDER_NAMES[provider.id] || provider.id,
    description: descriptionFor(provider),
    recommended: provider.id === "opencode",
    phase,
    version: runtime.version,
    source: runtime.source,
    agentSource,
    removable: agentSource !== null,
    progress,
    message: runtime.message,
    signInRequired,
    chatReady,
    freeModels,
    provider,
  };

  if (provider.id !== "node") {
    // The user installs assistants themselves; a leftover managed download state
    // (an older orso) reads as "not installed" until the CLI is found.
    if (phase !== "ready" && phase !== "updateAvailable") {
      return { ...base, status: "", action: "setup", actionLabel: LABELS.setUp, tone: "muted" };
    }
    // No in-app updates: an update-available copy is used as it is.
    return readyRow(provider, { ...base, phase: "ready" }, signInRequired, chatReady, freeModels, signedIn);
  }

  switch (phase) {
    case "notDownloaded":
      return { ...base, status: "", action: "download", actionLabel: LABELS.download, tone: "muted" };
    case "downloading":
      return {
        ...base,
        status: progress == null ? LABELS.downloading : `${progress}%`,
        action: "cancel",
        actionLabel: LABELS.cancel,
        tone: "muted",
      };
    case "finishing":
      return { ...base, status: LABELS.settingUp, action: "none", actionLabel: "", tone: "muted" };
    case "downloadError":
      return {
        ...base,
        status: LABELS.downloadFailed,
        action: "retry",
        actionLabel: LABELS.retry,
        tone: "destructive",
      };
    case "updateAvailable":
      return {
        ...base,
        status: LABELS.updateAvailable,
        action: "update",
        actionLabel: LABELS.update,
        tone: "warning",
      };
    case "ready":
      // The site builder is never signed in; when it is ready there is nothing to press.
      if (provider.id === "node") {
        return { ...base, status: LABELS.connected, action: "none", actionLabel: "", tone: "success" };
      }
      return readyRow(provider, base, signInRequired, chatReady, freeModels, signedIn);
  }
}

type RowBase = Omit<AssistantRow, "status" | "action" | "actionLabel" | "tone">;

/**
 * An installed assistant: signed out (the guide shows the CLI's sign-in command),
 * ready to chat, or installed and signed in but still failing its chat check
 * ("Not ready", never "Connected", so the badge and the action agree).
 */
function readyRow(
  _provider: SetupProvider,
  base: RowBase,
  signInRequired: boolean,
  chatReady: boolean,
  _freeModels: boolean,
  signedIn: boolean | null,
): AssistantRow {
  if (signInRequired || (!chatReady && signedIn !== true)) {
    return {
      ...base,
      status: LABELS.signInRequired,
      action: "signIn",
      actionLabel: LABELS.signIn,
      tone: "warning",
    };
  }
  if (chatReady) {
    return { ...base, status: LABELS.connected, action: "connect", actionLabel: LABELS.connect, tone: "success" };
  }
  return { ...base, status: LABELS.notReady, action: "setup", actionLabel: LABELS.setUp, tone: "warning" };
}

/** The assistant rows, in the user's order (the default order until they reorder). */
export function buildRows(
  providers: readonly SetupProvider[],
  saved?: readonly string[] | null,
): AssistantRow[] {
  return orderProviders(providers, saved).map(deriveRow);
}

/** The separate "Site builder" row for the Node download. */
export function siteBuilderRow(node: RuntimeStatus | null): AssistantRow {
  const ready = node?.phase === "ready" || node?.phase === "updateAvailable";
  return deriveRow({
    id: "node",
    name: PROVIDER_NAMES.node!,
    available: ready,
    runtime: node ?? undefined,
    installed: ready,
    signedIn: null,
    chatReady: ready,
    freeModels: false,
    reason: null,
  });
}

/** The onboarding "Site builder" card: Node and, on a Mac, orso's own git, shown as one. */
export interface SiteBuilderCard {
  /** One phase for both: ready only when every part is ready. */
  phase: RuntimePhase;
  /** 0–100 across the parts this download covers, while it runs; else null. */
  progress: number | null;
  /** The download size of what is still missing; null when nothing is (or no size is known). */
  downloadBytes: number | null;
  /** The first failed part's error, while one has failed. */
  message: string | null;
  /** Node's version and source, for the ready line. */
  version: string | null;
  source: RuntimeSource | null;
}

function isReady(runtime: RuntimeStatus): boolean {
  return runtime.phase === "ready" || runtime.phase === "updateAvailable";
}

/** How much of one part is done, 0–1. */
function doneFraction(runtime: RuntimeStatus): number {
  if (isReady(runtime) || runtime.phase === "finishing") return 1;
  if (runtime.phase === "downloading") return (clampProgress(runtime.progress) ?? 0) / 100;
  return 0;
}

/**
 * Combine Node and git into the one card onboarding shows. `git` is null where orso runs the
 * system git (Linux), and the card is Node's alone. `counted` names the parts this download
 * covers (each part seen missing while the card was open), so the bar neither starts part
 * full for a part that was already installed nor drops back when one part finishes first.
 */
export function siteBuilderCard(
  node: RuntimeStatus | null,
  git: RuntimeStatus | null,
  counted: readonly ("node" | "git")[],
): SiteBuilderCard {
  const parts = (
    [
      ["node", node],
      ["git", git],
    ] as const
  ).filter((entry): entry is readonly ["node" | "git", RuntimeStatus] => entry[1] != null);
  const runtimes = parts.map(([, runtime]) => runtime);
  const missing = runtimes.filter((runtime) => !isReady(runtime));
  const failed = runtimes.filter((runtime) => runtime.phase === "downloadError");

  let phase: RuntimePhase;
  if (failed.length) phase = "downloadError";
  else if (!missing.length) phase = runtimes.some((r) => r.phase === "updateAvailable") ? "updateAvailable" : "ready";
  else if (missing.some((r) => r.phase === "notDownloaded")) phase = "notDownloaded";
  else if (missing.every((r) => r.phase === "finishing")) phase = "finishing";
  else phase = "downloading";

  let progress: number | null = null;
  if (phase === "downloading" || phase === "finishing") {
    const inBar = parts.filter(([id, runtime]) => counted.includes(id) || !isReady(runtime)).map(([, r]) => r);
    // Weigh each part by its size; equally when a size is unknown.
    const sized = inBar.every((r) => (r.downloadBytes ?? 0) > 0);
    const weight = (r: RuntimeStatus) => (sized ? r.downloadBytes! : 1);
    const total = inBar.reduce((sum, r) => sum + weight(r), 0);
    const done = inBar.reduce((sum, r) => sum + weight(r) * doneFraction(r), 0);
    progress = clampProgress(total > 0 ? (done / total) * 100 : 0);
  }

  const sizes = missing.map((r) => r.downloadBytes ?? 0).filter((bytes) => bytes > 0);
  return {
    phase,
    progress,
    downloadBytes: sizes.length ? sizes.reduce((sum, bytes) => sum + bytes, 0) : null,
    message: failed.find((r) => r.message)?.message ?? null,
    version: node?.version ?? null,
    source: node?.source ?? null,
  };
}

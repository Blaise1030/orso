// Wire types for the orso daemon REST + WebSocket contract.
// This file (with api.ts / socket.ts) is the only daemon-aware layer.

export type ErrorCode =
  | "UNAUTH"
  | "SANDBOX"
  | "ENOENT"
  | "CONFLICT"
  | "AGENT_ERR"
  | "DEVSERVER_ERR"
  | "GIT_ERR"
  | "IO"
  | "BADREQ"
  | "GITHUB_ERR"
  | "CHANGE_REQUIRED"
  // orso's own git is still downloading (lowercase, as the managed-git spec names it).
  | "git_not_ready";

/** Codes the daemon documents; anything else maps to `UNKNOWN`. */
export const ERROR_CODES: readonly ErrorCode[] = [
  "UNAUTH",
  "SANDBOX",
  "ENOENT",
  "CONFLICT",
  "AGENT_ERR",
  "DEVSERVER_ERR",
  "GIT_ERR",
  "IO",
  "BADREQ",
  "GITHUB_ERR",
  "CHANGE_REQUIRED",
  "git_not_ready",
];

export type DevserverState = "starting" | "ready" | "crashed" | "needsSetup";

export interface Project {
  id: string;
  name: string;
  port: number;
  devserver: DevserverState;
  autoApprove: boolean;
  /** `owner/name` when opened from GitHub; null for template projects. */
  repo: string | null;
  /** Opened from a folder on this machine: removing it only forgets it, the folder stays. */
  local?: boolean;
}

/** `POST /api/projects/{id}/github`: the linked project, and whether its live branch was uploaded. */
export interface ConnectResult {
  project: Project;
  uploaded: boolean;
}

/** `GET /api/templates`: a starter a new project can be made from, in the gallery's order. */
export interface Template {
  id: string;
  name: string;
  description: string;
  /** Icon key the gallery maps to an icon, e.g. "astro". */
  framework: string;
}

/** `GET /api/checkpoints`: the history of the site `root` (`.` = whole repo), newest first. */
export interface CheckpointLog {
  checkpoints: Checkpoint[];
  root: string;
  /** The commit the project is at; with a site root it can be newer than every listed checkpoint. */
  head: string | null;
}

export interface Checkpoint {
  sha: string;
  summary: string;
  /** Commit author name. */
  author: string;
  /** Unix seconds. */
  ts: number;
  /** The author's GitHub picture, when their commit email names their account. */
  avatarUrl?: string;
  /** In the timeline: whether it is on `main` (it went out). Absent when that is unknown. */
  published?: boolean;
}

/** A commit that touched one content entry's file, newest first. */
export interface FileVersion {
  sha: string;
  summary: string;
  author: string;
  /** Unix seconds. */
  ts: number;
  /** The entry's path at that commit (it may have been renamed since). */
  path: string;
  published: boolean;
}

/** One content entry as it was at a commit. */
export interface ContentVersion {
  sha: string;
  path: string;
  source: string;
  fields: Record<string, unknown>;
  body: string;
  parseable: boolean;
}

/** Active content-change branch. */
export interface Change {
  branch: string;
  title: string;
  /** Unix seconds of the branch tip commit (list entries). */
  lastEdited?: number;
  /** Set after a successful Share preview. */
  prUrl?: string;
  /** PR state of the change's branch (list entries; only when shared and signed in). */
  prState?: PrState;
  /** A task PR with no local branch; selecting it fetches the branch first. */
  remote?: boolean;
}

/** `GET /api/changes`: the project's tasks and its live branch. */
export interface ChangeList {
  changes: Change[];
  /**
   * The repo's default branch, the live site: what the clone's `origin/HEAD` names (e.g.
   * `master`), else `main`.
   */
  defaultBranch: string;
  /** `main` is known to be protected on GitHub: publishing waits for an approval. */
  mainProtected?: boolean;
  /** GitHub was too slow or failed: PR states, remote tasks or `mainProtected` may be missing. Ask again. */
  prsPending?: boolean;
}

export type PrState = "draft" | "open" | "approved" | "changes_requested" | "merged" | "closed";
/** Check runs on the PR head: any failing → failing, else any pending → pending. */
export type ChecksState = "none" | "pending" | "passing" | "failing";

/** Where the signed-in reviewer stands on a change waiting for them. */
export type MyReviewState = "new" | "sent_back" | "greenlit";

/** One change in the Review inbox (`GET /api/projects/{id}/reviews`). */
export interface ReviewItem {
  number: number;
  title: string;
  author: string;
  url: string;
  /** ISO timestamp. */
  updatedAt: string;
  headSha: string;
  checks: ChecksState;
  myState: MyReviewState;
  /** The signed-in user opened it: viewable, but they can't greenlight it. */
  mine: boolean;
  /** Labels as GitHub shows them; `color` is hex without `#`. */
  labels?: ReviewLabel[];
  /** ISO timestamp. */
  createdAt?: string;
  /** Conversation comments. */
  comments?: number;
  checksPassed?: number;
  checksTotal?: number;
  state?: "open" | "closed" | "merged";
  draft?: boolean;
}

/** `GET /api/projects/{id}/reviews/{n}`. */
export interface ReviewDetail extends ReviewItem {
  description: string | null;
  open: boolean;
  draft: boolean;
  merged?: boolean;
  /** The reviewer may greenlight or send back; false carries a `reason`. */
  canDecide: boolean;
  reason: string | null;
}

export interface ReviewLabel {
  name: string;
  color: string;
}

/** One entry of a change's conversation (`kind` is the wire tag). */
export type TimelineItem =
  | {
      kind: "comment";
      id: number;
      author: string;
      avatarUrl?: string;
      at: string;
      body: string;
      url: string;
      /** Client only: the row's key while it was being sent, kept after it arrives. */
      clientId?: string;
      /** Client only: still on its way to GitHub, or it didn't get there. */
      pending?: "sending" | "failed";
      /** Client only: the images it is sending (data URLs), shown until GitHub has them. */
      images?: string[];
      /** Client only: it failed because the repository refused to store its images. */
      imagesRefused?: boolean;
    }
  | {
      kind: "review";
      author: string;
      avatarUrl?: string;
      at: string;
      verdict: "greenlit" | "sent_back" | "commented";
      body: string | null;
      /** The review on GitHub. */
      url?: string;
    }
  | { kind: "push"; at: string; commits: { sha: string; message: string; author: string }[] }
  | { kind: "state"; at: string; state: "closed" | "merged" };

export interface ReviewCheck {
  name: string;
  status: string;
  conclusion: string | null;
  url: string | null;
}

export interface ReviewReviewer {
  login: string;
  state: "requested" | "commented" | "greenlit" | "sent_back" | "dismissed";
}

/** `GET /api/projects/{id}/reviews/{n}/conversation`. */
export interface ReviewConversation {
  items: TimelineItem[];
  checks: ReviewCheck[];
  reviewers: ReviewReviewer[];
}

/**
 * `GET /api/projects/{id}/reviews/{n}/preview`: the change's deploy preview (`url`, once a
 * deployment of its head succeeded) and the live site to compare it with.
 */
export interface ReviewPreview {
  state: "deploying" | "ready" | "failed" | "none";
  /** The head commit this describes. */
  headSha: string;
  /** What the frame loads: the daemon's remote preview origin for the deployment (`?t=` is its first-load token); "" for none. */
  url: string;
  /** The deployment's own address, for a link to share. */
  deployUrl?: string;
  liveUrl?: string;
}

/** `pr` of `GET /api/changes/{branch}/status`. */
export interface PrStatus {
  number: number;
  url: string;
  state: PrState;
  checks: ChecksState;
  /** Deployed preview of the PR head, once the template's workflow published it. */
  previewUrl: string | null;
  /** GitHub can merge the PR as it stands; null while GitHub is still working it out. */
  mergeable: boolean | null;
  /** GitHub's finer-grained merge state (`clean`, `dirty`, `blocked`, `behind`, …). */
  mergeableState: string | null;
  /** The local branch tip is the PR head: there is nothing new to push. */
  upToDate: boolean;
  /** Who sent the change back and what they said; null unless `state` is `changes_requested`. */
  sentBack?: { reviewer: string; comment: string } | null;
}

/** Whether the deploy a publish set off has shipped; `not_set_up` when every deploy check was skipped. */
export type DeployState = "unknown" | "building" | "live" | "failed" | "not_set_up";

/** `state` of `GET /api/projects/{id}/deploy`. */
export interface DeployStatus {
  state: DeployState;
}

/** A merged pull request, with the commit whose deploy ships the change. */
export interface PublishedPr extends PrStatus {
  /** The merge commit on the site's main line; absent when GitHub didn't report one. */
  mergeSha?: string | null;
  /** Squash was asked for, but the repository doesn't allow it: merged with a merge commit. */
  squashUnavailable?: boolean;
}

/** Push needed newer commits from this change's remote copy combined in first. */
export interface PendingCombine {
  branch: string;
  sessionId: string;
}

/** Shown after sharing when the repo's `main` has no branch protection. */
export interface ProtectionHint {
  /** The repo's branch protection settings page on GitHub. */
  settingsUrl: string;
  /** The branch protection guide, served by the daemon. */
  docsUrl: string;
}

/** A draft that got the latest live site when the project opened; Undo sends `commit`, its new tip, back. */
export interface DraftUpdate {
  branch: string;
  title: string;
  commit: string;
}

/** Result of `POST /api/changes/update` (Get latest). */
export interface ChangesUpdate {
  /** Local `main` moved forward from GitHub. */
  mainUpdated: boolean;
  /** Local `main` has commits not on GitHub; it was left as is. */
  mainDiverged: boolean;
  /** Changes that now include latest `main`. */
  updated: Change[];
  /** Changes whose merge conflicts; left untouched. */
  conflicts: Change[];
  /** The current change, left as is because an agent is running. */
  skipped?: Change | null;
  /** Branch → resolution session. Older daemons may omit this field. */
  conflictSessions?: Record<string, string>;
  /** Conflicts the visual resolver cannot safely open. */
  conflictErrors?: Record<string, string>;
}

export type ConflictChoice = "yours" | "latest" | "both";

export interface ConflictFile {
  path: string;
  binary: boolean;
  oursDeleted?: boolean;
  theirsDeleted?: boolean;
  oursOid: string;
  theirsOid: string;
  baseOid: string | null;
  patch?: string;
}

export interface ConflictSession {
  id: string;
  projectId: string;
  branch: string;
  tip: string;
  incoming: string;
  base: string;
  choices: Record<string, ConflictChoice>;
  files: ConflictFile[];
  candidate?: ConflictCandidate;
}

export interface ConflictCandidate {
  tree: string;
  complete: boolean;
}

export type ConflictPreviewState =
  /** Served at the root of an origin of its own; see `core/previewOrigin.ts`. */
  | { status: "ready"; port: number; token: string | null }
  | { status: "unavailable"; reason: string }
  | { status: "invalid"; errors: string };

export interface ConflictPreviews {
  yours: ConflictPreviewState;
  latest: ConflictPreviewState;
  result: ConflictPreviewState;
}

/** Result of `POST /api/changes/{branch}/share`. */
export interface SharedChange {
  branch: string;
  title: string;
  /** Null when the push needs combining with newer commits from the remote copy. */
  prUrl: string | null;
  /** Set instead of `prUrl` when someone else moved this change first. */
  conflict?: PendingCombine;
  /** Null when `main` is protected, unknown (no admin rights) or the hint was dismissed. */
  protectionHint?: ProtectionHint | null;
}

/** Result of `POST /api/changes/{branch}/publish`: the merged PR, or a combine to finish. */
export type PublishResult = PublishedPr | null | { conflict: PendingCombine };

/** Result of `POST /api/changes/conflicts/{id}/finish`: whether the change, shared before, was
 *  pushed too. Finishing never publishes. */
export interface ConflictFinish {
  pushed: boolean;
}

export interface TreeEntry {
  name: string;
  path: string;
  kind: "file" | "dir";
  size: number | null;
}

export interface Tree {
  path: string;
  entries: TreeEntry[];
}

export interface FileContent {
  path: string;
  size: number;
  content: string | null;
  binary: boolean;
}

export interface Health {
  status: string;
  version: string;
}

// ---------------------------------------------------------------------------
// WebSocket events (`/ws/events`) — flat objects tagged by `type`.
// ---------------------------------------------------------------------------

export interface DevserverStatusEvent {
  type: "devserver.status";
  projectId: string;
  state: DevserverState;
  port?: number;
  message?: string;
}

export interface CheckpointCreatedEvent {
  type: "checkpoint.created";
  projectId: string;
  sha: string;
  summary: string;
  author: string;
  /** Unix seconds. */
  ts: number;
  avatarUrl?: string;
}

export interface FsChangeEvent {
  type: "fs.change";
  projectId: string;
  path: string;
  kind: string;
}

/** A chat conversation, from `GET /api/chat/{project}`. */
export interface ChatSummary {
  id: string;
  provider: string;
  /** Whether this chat is a conversation or a combine of a draft with the live site. */
  kind: "chat" | "sync";
  model?: string | null;
  title?: string | null;
  /** Unix milliseconds. */
  updatedAt: number;
  /** The ACP agent process is up (a turn may or may not be running). */
  live: boolean;
  /** A prompt is in flight. */
  running: boolean;
  /** The combine this sync chat is doing; absent or null for ordinary chats. */
  sync?: SyncState | null;
}

/** Where a sync chat is; mirrors the backend `SyncPhase`. */
export type SyncPhase = "working" | "checking" | "combined" | "ended" | "expired";

/** The combine a sync chat is doing: its conflict session, the two sides, and its phase. */
export interface SyncState {
  conflictSessionId: string;
  branch: string;
  tip: string;
  incoming: string;
  files: string[];
  phase: SyncPhase;
  /** Unix milliseconds. */
  startedAt: number;
  /** Unix milliseconds; present once the chat reached a terminal phase. */
  endedAt?: number;
  /** The one automatic repair after a failed build has been attempted. */
  repairAttempted: boolean;
}

/** One line of a chat transcript, as `GET /api/chat/{project}/{chat}` returns it. */
export type UiChunk =
  | { type: "text_delta"; session_id: string; text: string }
  | { type: "thought_delta"; session_id: string; text: string }
  | { type: "user_text"; session_id: string; text: string }
  | { type: "tool_call"; session_id: string; tool_call: Record<string, unknown> }
  | { type: "tool_call_update"; session_id: string; tool_call: Record<string, unknown> }
  | { type: "plan"; session_id: string; entries: unknown }
  | {
      type: "permission";
      session_id: string;
      request_id: string;
      tool_call: Record<string, unknown>;
      options: unknown;
    }
  | {
      /** The agent asks the person something (ACP form elicitation); answered with /answer. */
      type: "question";
      session_id: string;
      request_id: string;
      message: string;
      requested_schema: unknown;
    }
  | { type: "turn_end"; session_id: string; stop_reason: string }
  | { type: "unknown"; session_id: string; update: unknown }
  | { type: "error"; message: string }
  | {
      type: "checkpoint";
      sha?: string | null;
      summary?: string | null;
      files: string[];
      blocked?: string | null;
    }
  | { type: "sync_status"; phase: SyncPhase; text: string };

/** `GET /api/chat/{project}/{chat}`. */
export interface ChatHistory {
  chunks: UiChunk[];
  provider: string;
  model: string | null;
  running: boolean;
  /** Request ids of permission prompts and questions the agent is still blocked on. */
  pendingPermissions?: string[];
}

/** The agent asked permission mid-turn; refetch the chat to show the card. */
export interface ChatPermissionEvent {
  type: "chat.permission";
  projectId: string;
  chatId: string;
}

/** A chat turn ended; the chat list (titles, order, running) may have changed. */
export interface ChatTurnEvent {
  type: "chat.turn";
  projectId: string;
  chatId: string;
}

export interface CheckpointBlockedEvent {
  type: "checkpoint.blocked";
  projectId: string;
  reason: string;
}

/** Remount the preview iframe (agent ctl or turn-end). */
export interface PreviewReloadEvent {
  type: "preview.reload";
  projectId: string;
}

/**
 * An agent asked for a screenshot of the preview (`orso ctl screenshot`). Every open window hears
 * it; the first to answer `POST /api/projects/{projectId}/screenshots/{requestId}` wins.
 */
export interface PreviewCaptureEvent {
  type: "preview.capture";
  projectId: string;
  requestId: string;
  /** A path on the project's preview origin, with its query. */
  path: string;
  device: "desktop" | "tablet" | "mobile";
}

/**
 * An agent asked to use the preview (`orso ctl click|hover|type`). The window showing the
 * preview acts and answers `POST /api/projects/{projectId}/actions/{requestId}`.
 */
export interface PreviewActEvent {
  type: "preview.act";
  projectId: string;
  requestId: string;
  action: "click" | "hover" | "type";
  /** A CSS selector that must match one visible element. */
  selector: string;
  /** What to type; empty for click and hover. */
  text: string;
}

/** An agent opened a page of the site in the preview (`orso ctl navigate --path`). */
export interface PreviewNavigateEvent {
  type: "preview.navigate";
  projectId: string;
  /** A path on the project's preview, checked by the daemon. */
  path: string;
}

/** The dev server is about to reinstall the draft's packages (its deps changed). */
export interface PreviewDepsInstallingEvent {
  type: "preview.deps_installing";
  projectId: string;
}

/** Reload Content collections, entry lists, and the open entry (agent ctl or turn-end). */
export interface ContentRefreshEvent {
  type: "content.refresh";
  projectId: string;
}

/** A sync chat was opened or moved to a new phase. */
export interface SyncChangedEvent {
  type: "sync.changed";
  projectId: string;
  conflictSessionId: string;
  chatId: string;
  phase: SyncPhase;
}

/** An assistant (or the site builder) moved through its download lifecycle. */
export interface SetupRuntimeEvent {
  type: "setup.runtime";
  /** `node`, `git`, or a provider id such as `opencode`. */
  runtime: string;
  phase: RuntimePhase;
  version?: string | null;
  source?: RuntimeSource | null;
  /** 0–100 while downloading; null otherwise. */
  progress?: number | null;
  message?: string | null;
}

/** The Mac app's own update, from `GET /api/updates`. */
export interface UpdateStatus {
  /**
   * `ready`: downloaded and checked, a restart installs it. `manual`: the person has to download it.
   * `swap_failed`: the same, after Orso tried to install it and the old version came back.
   */
  state: "none" | "ready" | "manual" | "swap_failed";
  /** Without the "v"; set unless `state` is `none`. */
  version?: string;
  /** The release's page on GitHub. */
  notesUrl?: string;
  /** The person closed the notice for this version. */
  dismissed?: boolean;
  /** An agent was working when `GET /api/updates` answered; never in the event. */
  agentRunning?: boolean;
}

export interface UpdateChangedEvent extends UpdateStatus {
  type: "update.changed";
}

/** Emitted when this client's subscription fell behind and events were dropped. */
export interface EventsLaggedEvent {
  type: "events.lagged";
  missed: number;
}

export type DaemonEvent =
  | DevserverStatusEvent
  | CheckpointCreatedEvent
  | FsChangeEvent
  | CheckpointBlockedEvent
  | PreviewReloadEvent
  | PreviewCaptureEvent
  | PreviewActEvent
  | PreviewNavigateEvent
  | PreviewDepsInstallingEvent
  | ContentRefreshEvent
  | ChatTurnEvent
  | ChatPermissionEvent
  | SyncChangedEvent
  | SetupRuntimeEvent
  | UpdateChangedEvent
  | EventsLaggedEvent;

export type DaemonEventType = DaemonEvent["type"];

export type ConnectionStatus =
  /** First connect attempt in flight. */
  | "connecting"
  | "open"
  /** Lost a live connection; retrying. */
  | "reconnecting"
  /** Could not connect (never opened, or too many consecutive failures). */
  | "unreachable";

export interface GithubUser {
  login: string;
  id: number;
  name: string | null;
  avatarUrl: string;
}

export interface GithubStatus {
  /** Some way to sign in or be signed in exists: a client id, or a logged-in GitHub CLI. */
  configured: boolean;
  /** The daemon was started with a GitHub OAuth client id (in-app sign-in is offered). */
  deviceFlow: boolean;
  /** Where the account comes from: an in-app session or the machine's `gh` login. */
  source: "oauth" | "cli" | null;
  user: GithubUser | null;
  /** Where to choose the repositories orso's GitHub App can use; only for an in-app session. */
  manageAccessUrl?: string;
  /** Set while signed out after orso dropped a sign-in made with its old OAuth app. */
  notice?: "reauthRepoAccess";
}

/** Download lifecycle of an assistant (or the site builder), mirroring the daemon. */
export type RuntimePhase =
  | "notDownloaded"
  | "downloading"
  | "finishing"
  | "ready"
  | "downloadError"
  | "updateAvailable";

/** Where a ready copy came from: downloaded by orso, or already on the machine. */
export type RuntimeSource = "managed" | "system";

export interface RuntimeStatus {
  phase: RuntimePhase;
  version: string | null;
  source: RuntimeSource | null;
  /** 0–100 while downloading; null otherwise. */
  progress: number | null;
  /** A plain-language detail (error, "Setting up…"); null when there is none. */
  message: string | null;
  downloadBytes?: number;
  installedBytes?: number;
}

/** One assistant as `GET /api/setup/status` (and `/runtimes`) reports it. */
export interface SetupProvider {
  id: string;
  name: string;
  /** A runnable copy exists. Older daemons only report this; newer ones also send `runtime`. */
  available?: boolean;
  runtime?: RuntimeStatus;
  installed?: boolean;
  /** `true`, `false`, or `null` when the daemon could not tell. Never guessed. */
  signedIn?: boolean | null;
  /** Chat can start now: the download is ready and a model is reachable. */
  chatReady?: boolean;
  /** Works without an account (OpenCode). */
  freeModels?: boolean;
  /** Why chat is not ready, in plain language. */
  reason?: string | null;
  /** How the assistant was added; omitted for built-ins. */
  source?: "builtin" | "local" | "registry";
  /** Registry license/terms URL when the agent was added from the ACP Registry. */
  licenseUrl?: string | null;
}

/** One agent from `GET /api/setup/acp-registry`. */
export interface AcpRegistryAgent {
  id: string;
  name: string;
  description: string;
  version: string;
  license?: string | null;
  licenseUrl?: string | null;
  repository?: string | null;
  platforms: string[];
}

/** One row from `GET /api/chat/providers`. */
export interface ChatProviderInfo {
  id: string;
  command: string[];
  acp: string[];
  displayName?: string;
  source?: string;
  licenseUrl?: string;
  version?: string;
}

/** `GET /api/setup/status`: which prerequisites this machine has. */
export interface SetupStatus {
  git: boolean;
  gh: boolean;
  githubSignedIn: boolean;
  /** The site builder's download state. */
  node?: RuntimeStatus;
  providers: SetupProvider[];
  projectsDir: string;
  /** Daemon-backed dismiss flag (survives ephemeral UI origins). */
  setupDismissed?: boolean;
  /** The user's assistant order, first choice first; `null` (or absent) until they reorder. */
  assistantOrder?: string[] | null;
}

/** `GET /api/setup/runtimes`: the assistant and site-builder download snapshot. */
export interface SetupSnapshot {
  node?: RuntimeStatus;
  /** orso's own git (macOS); `null` when the daemon runs the system git (Linux). */
  git?: RuntimeStatus | null;
  providers: SetupProvider[];
}

/** `POST /api/setup/providers/{id}/sign-in` (and code/cancel) responses. */
export interface ProviderSignInState {
  state: "browser" | "code" | "connected" | "cancelled" | "failed";
  /** Where to finish signing in, when the flow needs a browser. */
  url?: string;
  /** The flow asked for a pasted code. */
  needsCode?: boolean;
  /** Plain-language detail for waiting states and failures. */
  message?: string;
}

/** `POST /api/setup/providers/{id}/verify`: a temp-session handshake succeeded. */
export interface ProviderVerifyResult {
  chatReady: boolean;
  reason?: string | null;
}

/** `GET /api/setup/runtimes`: the assistant and site-builder download snapshot. */
export interface SetupSnapshot {
  node?: RuntimeStatus;
  providers: SetupProvider[];
}

/** `POST /api/setup/providers/{id}/sign-in` (and code/cancel) responses. */
export interface ProviderSignInState {
  state: "browser" | "code" | "connected" | "cancelled" | "failed";
  /** Where to finish signing in, when the flow needs a browser. */
  url?: string;
  /** The flow asked for a pasted code. */
  needsCode?: boolean;
  /** Plain-language detail for waiting states and failures. */
  message?: string;
}

/** `POST /api/setup/providers/{id}/verify`: a temp-session handshake succeeded. */
export interface ProviderVerifyResult {
  chatReady: boolean;
  reason?: string | null;
}

export interface DeviceStart {
  userCode: string;
  verificationUri: string;
  expiresIn: number;
  /** Seconds between polls. */
  interval: number;
}

export type DevicePoll =
  | { status: "pending" }
  | { status: "slowDown"; interval: number }
  | { status: "signedIn"; user: GithubUser }
  | { status: "expired" }
  | { status: "denied" };

export interface GithubRepo {
  fullName: string;
  private: boolean;
  defaultBranch: string;
  canPush: boolean;
  pushedAt: string | null;
}

/** One media library (`media` in `orso.yml`): files in `input`, linked as `output/<name>`. */
export interface MediaConfig {
  /** Unique id referenced by a field's `options.media`. `"default"` for a single-object `media`. */
  name: string;
  /** Name shown in the sidebar. */
  label?: string;
  /** Folder relative to the repository root, e.g. `public/uploads`. */
  input: string;
  /** Public path or URL prefix without a trailing slash, e.g. `/uploads`. */
  output: string;
  /** Allowed type categories when `extensions` is unset. */
  categories?: string[];
  /** Allowed extensions (resolved from categories when the daemon sends them). */
  extensions?: string[];
  /** How uploads are named: `false` keeps the original, `safe` slugifies, `random` hashes. */
  rename?: false | true | "safe" | "random";
}

/** A file in a media library; `path` is relative to the library's `input` folder. */
export interface MediaFile {
  name: string;
  path: string;
  /** What an entry stores to link it: `output` + `/` + the encoded path. */
  url: string;
  size: number;
}
export interface MediaFolder { name: string; path: string }
/** One page of a media library folder: every subfolder and a page of its files, by name. */
export interface MediaListing {
  library: string;
  input: string;
  output: string;
  path: string;
  folders: MediaFolder[];
  files: MediaFile[];
  page: number;
  perPage: number;
  total: number;
}

/** One sidebar entry: a collection, a single file, or a group heading nesting other entries. */
export interface ContentNavNode {
  name: string;
  label?: string;
  type: "collection" | "file" | "group";
  /** Hugeicons name from the settings file, as Pages CMS writes it (`News01`). */
  icon?: string;
  /** A group's entries, in the order the settings file gives. */
  children?: ContentNavNode[];
}

export interface ContentCollection {
  name: string;
  label?: string;
  loader: { base?: string; pattern?: string };
  kind: "json" | "markdown" | "mdx" | "yaml" | "toml" | "datagrid" | "code" | "raw";
  singleton?: string | null;
  editable: boolean;
  /** False when the integration cannot edit this collection at all; `editable` also drops while the preview is down. */
  supportedForEditing?: boolean;
  /** True when the live preview can resolve a path. Omitted means false. */
  hasPreviewPath?: boolean;
  /** Filename template from `orso.json`. A string hides the name field. */
  filename?: string | { template: string; field?: boolean | "create" };
  /** Site-path template for Open preview. */
  preview?: string;
  /** Missing means every action is allowed. A file's rename defaults to false. */
  operations?: { create: boolean; rename: boolean; delete: boolean };
  /** From `orso.json` `create`: `label` is the new-entry button's text. */
  create?: { label?: string };
  /** The file is a top-level array of the field schema. */
  list?: boolean;
  /** Entry ids may include a folder path. */
  subfolders?: boolean;
  /** Pages-style format when it differs from kind. */
  format?: string;
  /** Translations stored as separate files: the languages, and which one is the default. */
  i18n?: ContentI18n;
  /** When true, Save shows a commit message box (`settings.commit.allowCustomMessage`). */
  allowCustomMessage?: boolean;
  /** Hidden on purpose by the site (`orso({ hide })`): left out of the app without a warning. */
  hidden?: boolean;
  reason: string | null;
  /** Field descriptors projected from the template schema. */
  fields?: FieldDescriptor;
  /** List columns / sort / search from `orso.json` `view`. */
  view?: ContentView;
}
/** Limited projection of a template schema node; `type` may also be an editor type such as image. */
export interface FieldDescriptor {
  type: "string" | "boolean" | "number" | "date" | "literal" | "enum" | "array" | "object" | "union" | "reference" | "image" | "code" | "uuid" | "file" | "color" | "unsupported";
  /** A file/image field's media library name, or `false` to hide browse/upload. */
  media?: string | false;
  required: boolean;
  /** `required: true` in `orso.yml`: an empty string counts as missing too (Pages CMS). */
  notEmpty?: boolean;
  /** Fields declared `hidden`: left out of the form, kept in the file on save. */
  hiddenKeys?: string[];
  label?: string;
  description?: string;
  pattern?: string;
  patternMessage?: string;
  /** A `code` field's language (`css`, `javascript`); unknown names show as plain text. */
  language?: string;
  /** A `string` edited in a multi-line box (`type: text` in orso.json). */
  multiline?: boolean;
  readonly?: boolean;
  default?: unknown;
  values?: unknown[];
  items?: FieldDescriptor;
  /** List limits (`list: {min, max}`): the form won't go past them and a save checks them. */
  minItems?: number;
  maxItems?: number;
  /** Collapsible list items: whether they start closed, and the template each closed card shows. */
  collapsed?: boolean;
  summary?: string;
  properties?: Record<string, FieldDescriptor>;
  discriminator?: string;
  variants?: FieldDescriptor[];
  collection?: string;
  reason?: string;
  /** One value per language when the collection uses `i18n.scheme: fields`. */
  localized?: boolean;
}
/** A collection's languages (`i18n` in `orso.yml`). */
export interface ContentI18n {
  default: string;
  locales: string[];
  /** `files`: one file per language. `fields`: language keys inside one file. */
  scheme?: "files" | "fields";
}
/** One language of an entry, and whether its file exists yet. */
export interface ContentTranslation { locale: string; exists: boolean }
export interface ContentEntryUpdate {
  project: string; collection: string; id: string; branch: string; hash: string;
  /** The language being saved; omitted for the default. */
  locale?: string;
  fields: Record<string, unknown>; items?: unknown[]; body?: string; unset?: string[];
  /** Custom commit message when the collection allows it. */
  message?: string;
}
export interface ContentEntryCreate {
  project: string; collection: string; slug: string; branch: string;
  /** The collection folder to create in (`a/b`); omitted is the collection's root. */
  folder?: string;
  fields: Record<string, unknown>; items?: unknown[]; body?: string;
  /** Custom commit message when the collection allows it. */
  message?: string;
}
export interface ContentEntryRename {
  project: string; collection: string; id: string; slug: string; branch: string; hash: string;
}
export interface ContentEntryDelete { project: string; collection: string; id: string; branch: string; hash: string }
/** A schema reference field in another entry that names the inspected entry. */
export interface ContentReference { collection: string; id: string; path: string; field: string }
/** A local Markdown link to the entry's public URL; reported, never rewritten. */
export interface ContentProseLink { collection: string; id: string; path: string; url: string; line: number }
/** Dry-run impact shown before a delete is confirmed. */
export interface ContentImpact { references: ContentReference[]; assets: string[]; proseLinks: ContentProseLink[] }
export interface ContentEntrySummary {
  collection: string;
  id: string;
  path: string;
  kind: "json" | "markdown" | "mdx" | "yaml" | "toml" | "datagrid" | "code" | "raw";
  /** Projected list-view field values (dotted paths as keys). */
  values?: Record<string, unknown>;
}
export interface ContentEntry extends ContentEntrySummary {
  source: string; fields: Record<string, unknown> | null; body: string; branch: string; hash: string;
  /** In a translated collection: this file's language and every language of the entry. */
  locale?: string; translations?: ContentTranslation[];
}
/** Create a missing translation of an entry as a copy of its default-language file. */
export interface ContentTranslationCreate { project: string; collection: string; id: string; locale: string; branch: string }
/** An image sent with a save; the entry names it with a `orso-image:<clientId>` token. */
export interface ContentImageUpload { clientId: string; alt: string; filename: string; file: Blob }
/** A saved entry; a save with images also says where each one went, by client ID. */
export interface SavedContentEntry extends ContentEntry {
  images?: Record<string, { path: string; link: string }>;
}
/** The project's root `DESIGN.md` frontmatter; unknown keys are kept as-is. */
export type DesignTokens = Record<string, unknown>;
/** `exists: false` carries a `starter` to offer instead of a file. */
export interface DesignDoc {
  exists: boolean; tokens: DesignTokens; body: string; hash?: string; branch: string;
  starter?: { tokens: DesignTokens; body: string };
}
/** The fields of the repo-root `orso.json`; each one falls back to its default when unset. */
/** `orso.json` defaults. `mergeMethod`: how Publish merges; `prLabels`: labels on the pull requests orso opens. */
export interface ContentViewDefault {
  sort?: string;
  order?: "asc" | "desc" | string;
  search?: string;
}

export interface ContentView {
  fields: string[];
  primary?: string;
  sort?: string[];
  search?: string[];
  default?: ContentViewDefault;
  /** `tree` lists the collection as folders; `list` (the default) is flat. */
  layout?: "list" | "tree";
  /** Tree layout: the file that stands for its folder (`index.md`), or `{ filename, hideDirs }`. */
  node?: string | ContentViewNode;
  /** Tree layout: folders before entries. */
  foldersFirst?: boolean;
}

/** Which folders a tree leaves out: those with a node file, those without, or all of them. */
export type HideDirs = "nodes" | "others" | "all";
export interface ContentViewNode { filename: string; hideDirs?: HideDirs }

/** One node in `orso.json` `content` (group | collection | file). */
export interface ContentNode {
  name: string;
  label?: string;
  /** Omitted means collection. */
  type?: "group" | "collection" | "file";
  path?: string;
  pattern?: string;
  kind?: string;
  singleton?: boolean;
  fields?: unknown;
  view?: ContentView;
  /** Site-relative Open preview template, e.g. `/help/{slug}/`. */
  preview?: string;
  /** Hugeicons name in PascalCase (`News01`); an unknown name shows the default icon. */
  icon?: string;
  /** `label` is the new-entry button's text. */
  create?: { label?: string };
  /** A group's entries, as Pages CMS spells it; `content` is orso's older name for the same list. */
  items?: ContentNode[];
  content?: ContentNode[];
  filename?: string | { template: string; field?: boolean | "create" };
  exclude?: string[];
  subfolders?: boolean;
  format?: string;
  delimiters?: string | [string, string];
  list?: boolean;
  operations?: { create?: boolean; rename?: boolean; delete?: boolean };
}

/** @deprecated Prefer ContentNode; kept for call sites that mean a leaf collection. */
export type ContentCollectionConfig = ContentNode;

export interface ProjectSettings {
  root: string; installDir: string; install: string; dev: string;
  mergeMethod: "squash" | "merge"; prLabels: string[];
  /** When false, saves drop keys the schema does not define. Omitted means keep them. */
  contentMerge?: boolean;
  /** When non-empty, CMS catalog comes from orso.json instead of the Astro manifest. */
  content?: ContentNode[];
  /** Reusable field defs referenced by field `component`. */
  components?: Record<string, unknown>;
}
/**
 * The project's settings file: `orso.yml`, or `orso.json` in a project that still uses it.
 * `source` is its text as written; `settings` the parsed value (unknown keys included);
 * `errors` is keyed by field, `_file` when it doesn't parse or isn't a map.
 */
export interface SettingsDoc {
  exists: boolean; file: string; source: string; settings: Record<string, unknown>; defaults: ProjectSettings; hash?: string; branch: string;
  errors: Record<string, string>;
  /** The site folder the daemon uses: the normalized `root`, or `.` when the file is missing or invalid. */
  siteRoot: string;
}

/** Body of `POST /api/projects/{id}/reviews/{n}/review-with-shots`. */
export interface ReviewWithShots {
  event: "COMMENT" | "APPROVE" | "REQUEST_CHANGES";
  body: string;
  headSha: string;
  items: {
    note: string;
    path: string;
    side: "change" | "live";
    viewport: string;
    /** The picked area on the whole page, in its CSS px: the review keeps it as a hidden pin. */
    area?: { x: number; y: number; width: number; height: number };
    /** Base64 without the `data:` prefix; absent for a note without a screenshot. */
    imageBase64?: string;
    mime?: string;
  }[];
}

/** A plugin catalog entry, snake_case exactly as the daemon relays it (`GET /api/plugins/catalog`). */
export interface PluginCatalogEntry {
  id: string;
  name: string;
  category: "email" | "hosting" | "analytics" | "design";
  summary: string;
  when_to_suggest: string;
  logo: string;
  /** Null: featured only, no Partner badge or disclosure. */
  partner: { referral_url: string | null; disclosure: string } | null;
  skill: { url: string; sha256: string };
  mcp?: {
    transport: "stdio" | "http";
    package?: string;
    url?: string;
    env: { name: string; label: string; secret: boolean }[];
  } | null;
  min_app_version: string;
}

export interface PluginCatalogView {
  source: "remote" | "cache" | "bundled";
  stale: boolean;
  entries: PluginCatalogEntry[];
}

export interface PluginInstallRecord {
  id: string;
  /** Unix seconds. */
  installedAt: number;
}

export interface ProjectPlugins {
  installed: PluginInstallRecord[];
  skillFolders: string[];
}

import type { DaemonConfig } from "./config";
import type { PreviewAccess } from "./previewOrigin";
import {
  ERROR_CODES,
  type ChatHistory,
  type ChatSummary,
  type ContentCollection,
  type ContentNavNode,
  type MediaConfig,
  type MediaFile,
  type MediaListing,
  type ContentEntrySummary,
  type ContentEntry,
  type ContentEntryUpdate,
  type ContentEntryCreate,
  type ContentTranslationCreate,
  type ContentImageUpload,
  type SavedContentEntry,
  type ContentEntryRename,
  type ContentEntryDelete,
  type ContentImpact,
  type ContentVersion,
  type DesignDoc,
  type DesignTokens,
  type SettingsDoc,
  type FileVersion,
  type Change,
  type ChangeList,
  type ChangesUpdate,
  type DraftUpdate,
  type ConflictCandidate,
  type ConflictChoice,
  type ConflictSession,
  type ConflictPreviews,
  type SharedChange,
  type SyncPhase,
  type PendingCombine,
  type PublishResult,
  type ConflictFinish,
  type PublishedPr,
  type DeployState,
  type DeployStatus,
  type PrStatus,
  type CheckpointLog,
  type ErrorCode,
  type DeviceStart,
  type DevicePoll,
  type FileContent,
  type ConnectResult,
  type GithubRepo,
  type GithubStatus,
  type Health,
  type Project,
  type Template,
  type ProviderSignInState,
  type ProviderVerifyResult,
  type ReviewDetail,
  type ReviewItem,
  type ReviewConversation,
  type ReviewPreview,
  type TimelineItem,
  type RuntimeStatus,
  type SetupProvider,
  type SetupSnapshot,
  type SetupStatus,
  type AcpRegistryAgent,
  type ChatProviderInfo,
  type Tree,
  type UpdateStatus,
  type ReviewWithShots,
  type PluginCatalogView,
  type PluginInstallRecord,
  type ProjectPlugins,
} from "./types";

/** What the UI says while orso's own git downloads (`git_not_ready`), wherever git is needed. */
export const GIT_WAITING = "Downloading Git…";

export interface ApiErrorDetail { path: (string | number)[]; message: string }

/** The daemon answered with an error (or something unparseable). */
export class ApiError extends Error {
  readonly code: ErrorCode | "UNKNOWN";
  readonly status: number;
  /** Machine-readable sub-code (e.g. `stale_content`), when the daemon gave one. */
  readonly reason?: string;
  /** Per-field validation problems, when the daemon gave them. */
  readonly details?: ApiErrorDetail[];

  constructor(
    code: ErrorCode | "UNKNOWN",
    message: string,
    status: number,
    extra: { reason?: string; details?: ApiErrorDetail[] } = {},
  ) {
    super(message);
    this.reason = extra.reason;
    this.details = extra.details;
    this.name = "ApiError";
    this.code = code;
    this.status = status;
  }

  get isUnauthorized(): boolean {
    return this.code === "UNAUTH" || this.status === 401;
  }

  /** GitHub needs (re-)sign-in: an expired session, or a call that needs this app's own sign-in. */
  get needsGithubSignIn(): boolean {
    return this.isUnauthorized || this.reason === "github_sign_in";
  }
}

/** The daemon could not be reached at all (fetch rejected). */
export class NetworkError extends Error {
  constructor(message: string, options?: { cause?: unknown }) {
    super(message, options);
    this.name = "NetworkError";
  }
}

function isErrorCode(v: unknown): v is ErrorCode {
  return typeof v === "string" && (ERROR_CODES as readonly string[]).includes(v);
}

/**
 * Map a failed response to an `ApiError`. Understands the daemon envelope
 * `{ error: { code, message } }`; anything else (proxy HTML, empty body) becomes
 * `UNKNOWN` with a status-derived message.
 */
export function mapErrorResponse(status: number, statusText: string, body: string): ApiError {
  try {
    const parsed: unknown = JSON.parse(body);
    if (typeof parsed === "object" && parsed !== null && "error" in parsed) {
      const err = (parsed as { error: unknown }).error;
      if (typeof err === "object" && err !== null) {
        const { code, message, reason, details } = err as {
          code?: unknown; message?: unknown; reason?: unknown; details?: unknown;
        };
        const text =
          code === "git_not_ready"
            ? GIT_WAITING
            : typeof message === "string" && message
              ? message
              : statusText;
        return new ApiError(isErrorCode(code) ? code : "UNKNOWN", text || `HTTP ${status}`, status, {
          reason: typeof reason === "string" ? reason : undefined,
          details: Array.isArray(details) ? (details as ApiErrorDetail[]) : undefined,
        });
      }
    }
  } catch {
    // not JSON
  }
  return new ApiError("UNKNOWN", statusText || `HTTP ${status}`, status);
}

export type FetchLike = (input: string, init?: RequestInit) => Promise<Response>;

type Query = Record<string, string | boolean | undefined>;

function queryString(q?: Query): string {
  if (!q) return "";
  const sp = new URLSearchParams();
  for (const [k, v] of Object.entries(q)) {
    if (v !== undefined) sp.set(k, String(v));
  }
  const s = sp.toString();
  return s ? `?${s}` : "";
}

export type Api = ReturnType<typeof createApi>;

/**
 * Typed REST client. `config` may be a getter so the origin/token can change at runtime
 * (e.g. user pastes a new daemon link) without rebuilding the client.
 */
export function createApi(
  config: DaemonConfig | (() => DaemonConfig),
  fetchImpl: FetchLike = (input, init) => fetch(input, init),
) {
  const cfg = typeof config === "function" ? config : () => config;

  type SendOpts = { query?: Query; body?: unknown; form?: FormData; blob?: Blob };

  function authHeaders(): Record<string, string> {
    const { token } = cfg();
    return token ? { Authorization: `Bearer ${token}` } : {};
  }

  async function send(method: string, path: string, opts: SendOpts = {}) {
    const { origin } = cfg();
    const headers = authHeaders();
    const init: RequestInit = { method, headers };
    // The browser sets the multipart Content-Type with its boundary.
    if (opts.form) init.body = opts.form;
    else if (opts.blob) {
      headers["Content-Type"] = opts.blob.type;
      init.body = opts.blob;
    } else if (opts.body !== undefined) {
      headers["Content-Type"] = "application/json";
      init.body = JSON.stringify(opts.body);
    }
    let res: Response;
    try {
      res = await fetchImpl(`${origin}${path}${queryString(opts.query)}`, init);
    } catch (cause) {
      throw new NetworkError(`cannot reach daemon at ${origin}`, { cause });
    }
    if (!res.ok) {
      throw mapErrorResponse(res.status, res.statusText, await res.text().catch(() => ""));
    }
    return res;
  }

  async function json<T>(method: string, path: string, opts?: SendOpts) {
    const res = await send(method, path, opts);
    try {
      return (await res.json()) as T;
    } catch {
      throw new ApiError("UNKNOWN", "daemon returned invalid JSON", res.status);
    }
  }

  /** Commands that answer 202/204 with no body. */
  async function empty(method: string, path: string, opts?: SendOpts) {
    await send(method, path, opts);
  }

  const enc = encodeURIComponent;

  /** JSON without images; with images, multipart: a JSON `entry` part plus one part per image named by its client ID. */
  function saveEntry(method: "POST" | "PUT", body: ContentEntryCreate | ContentEntryUpdate, images: ContentImageUpload[]) {
    if (!images.length) return json<SavedContentEntry>(method, "/api/content/entry", { body });
    const form = new FormData();
    const meta = images.map(({ clientId, alt, filename }) => ({ clientId, alt, filename }));
    form.append("entry", new Blob([JSON.stringify({ ...body, images: meta })], { type: "application/json" }));
    for (const image of images) form.append(image.clientId, image.file, image.filename);
    return json<SavedContentEntry>(method, "/api/content/entry", { form });
  }

  return {
    listContentCatalog: (project: string) =>
      json<{ collections: ContentCollection[]; nav?: ContentNavNode[]; media?: MediaConfig | null }>("GET", "/api/content/collections", { query: { project } }),
    listContentCollections: async (project: string): Promise<ContentCollection[]> =>
      (await json<{ collections: ContentCollection[]; nav?: ContentNavNode[] }>("GET", "/api/content/collections", { query: { project } })).collections,
    listContentEntries: async (project: string, collection: string): Promise<ContentEntrySummary[]> =>
      (await json<{entries: ContentEntrySummary[]}>("GET", "/api/content/entries", {query:{project,collection}})).entries,
    /** `locale` opens that language's file of a translated entry; omitted means the default. */
    contentEntry: (project: string, collection: string, id: string, locale?: string) =>
      json<ContentEntry>("GET", "/api/content/entry", {query:{project,collection,id,locale}}),
    /** Copy the default-language file to `locale` on the active change. */
    createContentTranslation: (body: ContentTranslationCreate) =>
      json<ContentEntry>("POST", "/api/content/entry/translation", { body }),
    resolveContentPreviewPath: (project: string, collection: string, id: string) =>
      json<{ path: string }>("POST", "/api/content/preview-path", { body: { project, collection, id } }),
    contentHistory: async (project: string, collection: string, id: string): Promise<FileVersion[]> =>
      (await json<{versions: FileVersion[]}>("GET", "/api/content/history", {query:{project,collection,id}})).versions,
    /** 404 when `sha` is no longer in the entry's history. */
    contentVersion: (project: string, collection: string, id: string, sha: string) =>
      json<ContentVersion>("GET", `/api/content/history/${enc(sha)}`, {query:{project,collection,id}}),
    updateContentEntry: (body: ContentEntryUpdate, images: ContentImageUpload[] = []) => saveEntry("PUT", body, images),
    /** Create an entry on the active change with complete starting fields. */
    createContentEntry: (body: ContentEntryCreate, images: ContentImageUpload[] = []) => saveEntry("POST", body, images),
    /** A project file's bytes, served read-only (the session cookie authenticates it, like Preview). */
    rawFileUrl: (project: string, path: string) =>
      `${cfg().origin}/api/file?project=${enc(project)}&path=${enc(path)}&raw=true`,
    contentImpact: (project: string, collection: string, id: string) =>
      json<ContentImpact>("POST", "/api/content/entry/impact", { body: { project, collection, id } }),
    renameContentEntry: (body: ContentEntryRename) =>
      json<{ entry: ContentEntry; entries: ContentEntrySummary[] }>("POST", "/api/content/entry/rename", { body }),
    deleteContentEntry: (body: ContentEntryDelete) =>
      json<{ entries: ContentEntrySummary[] }>("DELETE", "/api/content/entry", { body }),
    /** One page of the media library folder `path` (library-relative; the library itself when omitted). */
    listMedia: (project: string, library: string, opts: { path?: string; page?: number; perPage?: number } = {}) =>
      json<MediaListing>("GET", `/api/projects/${enc(project)}/media/${enc(library)}`, {
        query: { path: opts.path || undefined, page: opts.page?.toString(), perPage: opts.perPage?.toString() },
      }),
    /** Upload images into the library folder `path`, committed on the active change `branch`. */
    uploadMedia: (project: string, library: string, body: { branch: string; path?: string; files: File[] }) => {
      const form = new FormData();
      form.append("branch", body.branch);
      if (body.path) form.append("path", body.path);
      for (const file of body.files) form.append("file", file, file.name);
      return json<{ files: MediaFile[] }>("POST", `/api/projects/${enc(project)}/media/${enc(library)}`, { form });
    },
    /** Delete one library file on the active change `branch`. */
    deleteMedia: (project: string, library: string, body: { branch: string; path: string }) =>
      json<{ path: string }>("DELETE", `/api/projects/${enc(project)}/media/${enc(library)}`, { body }),
    pluginCatalog: () => json<PluginCatalogView>("GET", "/api/plugins/catalog"),
    projectPlugins: (projectId: string) => json<ProjectPlugins>("GET", `/api/projects/${enc(projectId)}/plugins`),
    installPlugin: (projectId: string, pluginId: string) =>
      json<PluginInstallRecord>("POST", `/api/projects/${enc(projectId)}/plugins/${enc(pluginId)}`),
    uninstallPlugin: (projectId: string, pluginId: string, removeSkill: boolean) =>
      empty("DELETE", `/api/projects/${enc(projectId)}/plugins/${enc(pluginId)}`, { query: { removeSkill } }),
    design: (project: string) => json<DesignDoc>("GET", "/api/design", { query: { project } }),
    /** Omit `hash` to create the file; the daemon refuses a stale hash or changed branch with 409. */
    saveDesign: (body: { project: string; branch: string; hash?: string; tokens: DesignTokens; body: string }) =>
      json<DesignDoc>("PUT", "/api/design", { body }),
    settings: (project: string) => json<SettingsDoc>("GET", "/api/settings", { query: { project } }),
    /** Omit `hash` to create the file; the daemon refuses a stale hash with 409 and invalid fields with 400. */
    /** `source` is the file's new text, written as typed; `settings` is the older value form. */
    saveSettings: (body: { project: string; branch: string; hash?: string; source?: string; settings?: Record<string, unknown>; file?: string }) =>
      json<SettingsDoc>("PUT", "/api/settings", { body }),
    health: () => json<Health>("GET", "/api/health"),

    listProjects: async (): Promise<Project[]> =>
      (await json<{ projects: Project[] }>("GET", "/api/projects")).projects,
    templates: () => json<{ templates: Template[] }>("GET", "/api/templates"),
    createProject: (name: string, template?: string) =>
      json<Project>("POST", "/api/projects", { body: { name, template } }),
    updateProject: (id: string, patch: { autoApprove?: boolean; name?: string }) =>
      json<Project>("PATCH", `/api/projects/${enc(id)}`, { body: patch }),
    deleteProject: (id: string) =>
      json<{ deleted: string }>("DELETE", `/api/projects/${enc(id)}`, {
        query: { confirm: true },
      }),
    cloneProject: (repo: string, name?: string) =>
      json<Project>("POST", "/api/github/clone", { body: name ? { repo, name } : { repo } }),
    /** Link a project to GitHub repo `owner/name`; uploads its live branch when GitHub has none. */
    connectProject: (id: string, repo: string) =>
      json<ConnectResult>("POST", `/api/projects/${enc(id)}/github`, { body: { repo } }),
    /** Open a git repository already on this machine, where it is (an existing project when it's open). */
    openLocalProject: (path: string) => json<Project>("POST", "/api/projects/open", { body: { path } }),
    /** The Mac app's native folder picker; `path` is null when cancelled. 404 outside the Mac app. */
    pickFolder: () => json<{ path: string | null }>("POST", "/api/projects/pick-folder"),
    /** The Mac app's own update; always `none` outside the Mac app. */
    updates: () => json<UpdateStatus>("GET", "/api/updates"),
    /** Hide the notice for this version, also after a relaunch. */
    dismissUpdate: (version: string) => empty("POST", "/api/updates/dismiss", { body: { version } }),
    /** Answers, then the app quits and reopens as the new version. 409 `not_ready` when it can't. */
    restartToUpdate: (force: boolean) => empty("POST", "/api/updates/restart", { body: { force } }),
    githubStatus: () => json<GithubStatus>("GET", "/api/github/status"),
    setupStatus: () => json<SetupStatus>("GET", "/api/setup/status"),
    /** Persist onboarding dismissal across desktop relaunches. */
    dismissSetup: () => json<{ dismissed: true }>("POST", "/api/setup/dismiss"),
    /** Open Terminal running a setup guide's command (the daemon allows only those). */
    runInTerminal: (command: string) =>
      json<{ opened: true }>("POST", "/api/setup/terminal", { body: { command } }),
    /** The project rail's tab order, kept by the daemon; null until the user reorders. */
    railOrder: async (): Promise<string[] | null> =>
      (await json<{ order: string[] | null }>("GET", "/api/setup/rail-order")).order,
    /** Save the rail's tab order app-wide (the desktop UI's localStorage doesn't survive relaunch). */
    saveRailOrder: (order: string[]) =>
      json<{ order: string[] }>("PUT", "/api/setup/rail-order", { body: { order } }),
    /** The keybinding overrides (action id → key string or null), kept by the daemon; null until one is saved. */
    keybindings: async (): Promise<Record<string, string | null> | null> =>
      (await json<{ overrides: Record<string, string | null> | null }>("GET", "/api/setup/keybindings")).overrides,
    /** Save the keybinding overrides app-wide (the desktop UI's localStorage doesn't survive relaunch). */
    saveKeybindings: (overrides: Record<string, string | null>) =>
      json<{ overrides: Record<string, string | null> }>("PUT", "/api/setup/keybindings", { body: { overrides } }),
    /** Experimental features turned on in App settings → Experimental, kept by the daemon. */
    features: async (): Promise<string[]> =>
      (await json<{ enabled: string[] }>("GET", "/api/setup/features")).enabled,
    /** Save them app-wide (the desktop UI's localStorage doesn't survive relaunch). */
    saveFeatures: (enabled: string[]) =>
      json<{ enabled: string[] }>("PUT", "/api/setup/features", { body: { enabled } }),
    /** First-run tours already finished or skipped (kept by the daemon, not this browser). */
    toursSeen: async (): Promise<string[]> =>
      (await json<{ seen: string[] }>("GET", "/api/setup/tours")).seen,
    /** `seen: false` puts it back, so it shows again. */
    markTourSeen: (tour: string, seen = true) => json<{ seen: string[] }>("POST", "/api/setup/tours", { body: { tour, seen } }),
    /** Save the assistant order app-wide (it lives with the daemon, not this browser). */
    saveAssistantOrder: (order: string[]) =>
      json<{ order: string[] }>("PUT", "/api/setup/assistant-order", { body: { order } }),
    /** The assistant + site-builder download snapshot. */
    setupRuntimes: () => json<SetupSnapshot>("GET", "/api/setup/runtimes"),
    downloadRuntime: (id: string) =>
      json<RuntimeStatus>("POST", `/api/setup/runtimes/${enc(id)}/download`),
    cancelRuntime: (id: string) =>
      json<RuntimeStatus>("POST", `/api/setup/runtimes/${enc(id)}/cancel`),
    retryRuntime: (id: string) =>
      json<RuntimeStatus>("POST", `/api/setup/runtimes/${enc(id)}/retry`),
    /** A temp-session handshake with the assistant, without opening a chat. */
    verifyProvider: (id: string) =>
      json<ProviderVerifyResult>("POST", `/api/setup/providers/${enc(id)}/verify`),
    signInProvider: (id: string) =>
      json<ProviderSignInState>("POST", `/api/setup/providers/${enc(id)}/sign-in`),
    submitProviderSignInCode: (id: string, code: string) =>
      json<ProviderSignInState>("POST", `/api/setup/providers/${enc(id)}/sign-in/code`, {
        body: { code },
      }),
    cancelProviderSignIn: (id: string) =>
      json<ProviderSignInState>("POST", `/api/setup/providers/${enc(id)}/cancel`),
    signOutProvider: (id: string) =>
      json<{ signedOut: true }>("POST", `/api/setup/providers/${enc(id)}/sign-out`),
    /** Cached ACP Registry agents available on this host. */
    acpRegistry: async (): Promise<AcpRegistryAgent[]> =>
      (await json<{ agents: AcpRegistryAgent[] }>("GET", "/api/setup/acp-registry")).agents,
    addAcpRegistryAgent: (id: string, acceptLicense: boolean) =>
      json<SetupProvider>("POST", `/api/setup/acp-registry/${enc(id)}/add`, {
        body: { acceptLicense },
      }),
    addLocalAgent: (body: { id: string; displayName: string; acp: string[] }) =>
      json<SetupProvider>("POST", "/api/setup/agents/local", { body }),
    removeAgent: (id: string) =>
      json<{ deleted: string }>("DELETE", `/api/setup/agents/${enc(id)}`),
    githubDeviceStart: () => json<DeviceStart>("POST", "/api/github/device"),
    githubDevicePoll: () => json<DevicePoll>("POST", "/api/github/device/poll"),
    githubSignOut: () => json<{ signedOut: true }>("POST", "/api/github/signout"),
    githubRepos: async (): Promise<GithubRepo[]> =>
      (await json<{ repos: GithubRepo[] }>("GET", "/api/github/repos")).repos,
    /** A new, empty repo under the signed-in account. */
    createGithubRepo: (name: string, isPrivate: boolean) =>
      json<GithubRepo>("POST", "/api/github/repos", { body: { name, private: isPrivate } }),
    dismissProtectionHint: (id: string) =>
      json<{ dismissed: true }>("POST", `/api/projects/${enc(id)}/protection-hint/dismiss`),
    /** Write starter `orso.json` + skills, then start the preview. */
    initProject: (id: string) => json<Project>("POST", `/api/projects/${enc(id)}/init`),
    restartDevserver: (id: string) =>
      json<unknown>("POST", `/api/projects/${enc(id)}/devserver/restart`),

    chatProviders: async (): Promise<ChatProviderInfo[]> =>
      (await json<{ providers: ChatProviderInfo[] }>("GET", "/api/chat/providers")).providers,
    /** The models an agent CLI offers; `id` is what its model flag takes. */
    agentModels: async (provider: string): Promise<{ id: string; name: string }[]> =>
      (
        await json<{ models: { id: string; name: string }[] }>(
          "GET",
          `/api/chat/providers/${enc(provider)}/models`,
        )
      ).models,
    /** Save a file for the agent; resolves to an absolute path on the daemon's machine. */
    attachChatFile: async (project: string, file: Blob): Promise<string> =>
      (await json<{ path: string }>("POST", `/api/chat/${enc(project)}/attachments`, { blob: file })).path,
    /**
     * Answer an agent's `preview.capture`: the PNG, or why there isn't one. Rejects with a 404
     * when the request is already answered (another window won) or has expired.
     */
    answerScreenshot: (project: string, requestId: string, answer: Blob | { error: string }) =>
      empty("POST", `/api/projects/${enc(project)}/screenshots/${enc(requestId)}`, answer instanceof Blob ? { blob: answer } : { body: answer }),
    /** Take an agent's `preview.act` before acting: rejects when another window took it first. */
    claimAction: (project: string, requestId: string) =>
      empty("POST", `/api/projects/${enc(project)}/actions/${enc(requestId)}/claim`),
    /** Answer an agent's `preview.act`: what was done, or why it couldn't be. */
    answerAction: (project: string, requestId: string, answer: { action: string; element: string } | { error: string }) =>
      empty("POST", `/api/projects/${enc(project)}/actions/${enc(requestId)}`, { body: answer }),
    /** A saved attachment by file name, for `<img>` (authenticated by the session cookie). */
    /** One review (comment, greenlight or send back) carrying queued screenshot comments. */
    reviewWithShots: (project: string, number: number, body: ReviewWithShots) =>
      send("POST", `/api/projects/${enc(project)}/reviews/${number}/review-with-shots`, { body }).then(() => undefined),
    /** A review image on the project's `orso-review-assets` branch, through the daemon. */
    reviewAssetUrl: (project: string, sha: string, path: string) =>
      `${cfg().origin}/api/projects/${enc(project)}/reviews/assets?path=${encodeURIComponent(path)}&sha=${encodeURIComponent(sha)}`,
    attachmentUrl: (project: string, name: string) =>
      `${cfg().origin}/api/chat/${enc(project)}/attachments/${enc(name)}`,
    listChats: (project: string) =>
      json<{ chats: ChatSummary[]; running: string | null }>("GET", `/api/chat/${enc(project)}`),
    createChat: (project: string, provider: string, model?: string | null) =>
      json<ChatSummary>("POST", `/api/chat/${enc(project)}`, {
        body: { provider, ...(model && { model }) },
      }),
    chatHistory: (project: string, chatId: string) =>
      json<ChatHistory>("GET", `/api/chat/${enc(project)}/${enc(chatId)}`),
    sendChatMessage: (project: string, chatId: string, text: string) =>
      empty("POST", `/api/chat/${enc(project)}/${enc(chatId)}/message`, { body: { text } }),
    approveChat: (project: string, chatId: string, requestId: string, allow: boolean) =>
      empty("POST", `/api/chat/${enc(project)}/${enc(chatId)}/approve`, { body: { requestId, allow } }),
    answerChatQuestion: (
      project: string,
      chatId: string,
      requestId: string,
      action: "accept" | "decline" | "cancel",
      content?: Record<string, unknown>,
    ) =>
      empty("POST", `/api/chat/${enc(project)}/${enc(chatId)}/answer`, {
        body: { requestId, action, content },
      }),
    stopChat: (project: string, chatId: string) =>
      empty("POST", `/api/chat/${enc(project)}/${enc(chatId)}/stop`),
    setChatModel: (project: string, chatId: string, model: string) =>
      json<unknown>("POST", `/api/chat/${enc(project)}/${enc(chatId)}/model`, { body: { modelId: model } }),
    deleteChat: (project: string, chatId: string) =>
      json<{ deleted: true }>("DELETE", `/api/chat/${enc(project)}/${enc(chatId)}`),
    createChange: (project: string, title: string, description?: string) =>
      json<Change>("POST", "/api/changes", {
        body: { project, title, ...(description?.trim() ? { description: description.trim() } : {}) },
      }),
    /** The project's tasks, and its default branch (the live site, `main` unless the repo's is another). */
    listChanges: (project: string): Promise<ChangeList> =>
      json<ChangeList>("GET", "/api/changes", { query: { project } }),
    activeChange: async (project: string): Promise<Change> =>
      json<Change>("GET", "/api/changes/active", { query: { project } }),
    /** `remote` picks up a task PR's branch from GitHub (fetch, then check out). */
    switchChange: (project: string, branch: string, opts?: { remote: boolean }) =>
      json<Change>("POST", `/api/changes/${enc(branch)}/switch`, {
        body: opts?.remote ? { project, remote: true } : { project },
      }),
    /** Name a draft. `ifNew` renames only one still called "New draft"; the answer is the name it has. */
    renameChange: (project: string, branch: string, title: string, opts?: { ifNew: boolean }) =>
      json<Change>("PATCH", `/api/changes/${enc(branch)}`, { body: { project, title, ...opts } }),
    /** Check out the default branch (the live site) without deleting local change branches. */
    leaveChange: (project: string) =>
      json<{ branch: string }>("POST", "/api/changes/leave", { body: { project } }),
    /** On opening a project: fast-forward the local live branch to GitHub's without a checkout (`reason` says why it didn't move), then bring it into the drafts that take it cleanly (`drafts`). */
    pullMain: (project: string) =>
      json<{ updated: boolean; reason?: string; drafts?: DraftUpdate[] }>("POST", "/api/changes/pull-main", { body: { project } }),
    /** Take back what `pullMain` did to `drafts` (branch → its `commit`); one that changed since is `kept`. */
    undoDraftUpdate: (project: string, drafts: Record<string, string>) =>
      json<{ undone: string[]; kept: string[] }>("POST", "/api/changes/undo-update", { body: { project, drafts } }),
    updateChanges: (project: string) =>
      json<ChangesUpdate>("POST", "/api/changes/update", { body: { project } }),
    /** Whether Get latest would change anything (remote `main`, or a draft behind it). */
    changesSyncNeeded: async (project: string): Promise<boolean> =>
      (await json<{ needed: boolean }>("GET", "/api/changes/sync", { query: { project } })).needed,
    listConflicts: async (project: string): Promise<ConflictSession[]> =>
      (await json<{ sessions: ConflictSession[] }>("GET", "/api/changes/conflicts", { query: { project } })).sessions,
    getConflict: (project: string, id: string) =>
      json<ConflictSession>("GET", `/api/changes/conflicts/${enc(id)}`, { query: { project } }),
    conflictPreviews: (project: string, id: string) =>
      json<ConflictPreviews>("GET", `/api/changes/conflicts/${enc(id)}/previews`, { query: { project } }),
    /** Whether a built side has the page at `path` (the app can't read the cross-origin frame). */
    conflictPreviewPage: (project: string, id: string, source: "yours" | "latest" | "result", path: string) =>
      json<{ found: boolean }>("GET", `/api/changes/conflicts/${enc(id)}/previews/page`, {
        query: { project, source, path },
      }),
    chooseConflict: (project: string, id: string, path: string, choice: ConflictChoice) =>
      json<ConflictCandidate>("POST", `/api/changes/conflicts/${enc(id)}/choice`, { body: { project, path, choice } }),
    finishConflict: (project: string, id: string) =>
      json<ConflictFinish>("POST", `/api/changes/conflicts/${enc(id)}/finish`, { body: { project } }),
    abandonConflict: (project: string, id: string) =>
      json<{ abandoned: true }>("POST", `/api/changes/conflicts/${enc(id)}/abandon`, { body: { project } }),
    /** Open the chat that combines this draft with the latest site. */
    startSyncChat: (project: string, sessionId: string, provider: string) =>
      json<{ chatId: string }>("POST", `/api/changes/conflicts/${enc(sessionId)}/sync`, { body: { project, provider } }),
    /** The live sync for this conflict session; 404 when there is none. */
    syncChatStatus: (project: string, sessionId: string) =>
      json<{ chatId: string; phase: SyncPhase }>("GET", `/api/changes/conflicts/${enc(sessionId)}/sync`, {
        query: { project },
      }),
    endSyncChat: (project: string, sessionId: string, chatId: string) =>
      empty("POST", `/api/changes/conflicts/${enc(sessionId)}/sync/${enc(chatId)}/end`, { body: { project } }),
    /**
     * `title` names the pull request it opens (none: named after the draft). Without
     * `allowWorkflows`, new workflow changes answer `workflow_changes` and nothing is pushed.
     */
    shareChange: (project: string, branch: string, title?: string, allowWorkflows?: boolean) =>
      json<SharedChange>("POST", `/api/changes/${enc(branch)}/share`, {
        body: { project, title, allowWorkflows },
      }),
    /** Delete a merged change's local branch and return to an up-to-date `main`. */
    cleanupChange: (project: string, branch: string) =>
      json<{ branch: string; mainUpdated?: boolean }>("POST", `/api/changes/${enc(branch)}/cleanup`, {
        body: { project },
      }),
    /**
     * Give up on a change: close its open pull request, delete its branch on GitHub and locally.
     * `branch` is the checked-out branch afterwards; `closedPr` the PR closed, if any.
     */
    deleteChange: (project: string, branch: string) =>
      json<{ branch: string; closedPr: number | null }>("DELETE", `/api/changes/${enc(branch)}`, {
        query: { project },
      }),
    /** Whether a change differs from `main` at all (local; GitHub opens no PR without edits). */
    changeHasEdits: async (project: string, branch: string): Promise<boolean> =>
      (
        await json<{ hasEdits: boolean }>("GET", `/api/changes/${enc(branch)}/edits`, {
          query: { project },
        })
      ).hasEdits,
    /** PR state / checks / preview URL of a change; null when it has no PR. */
    changeStatus: async (project: string, branch: string): Promise<PrStatus | null> =>
      (
        await json<{ pr: PrStatus | null }>("GET", `/api/changes/${enc(branch)}/status`, {
          query: { project },
        })
      ).pr,

    /** Production site URL for the live (`main`) tip, or null when unknown. */
    liveSiteUrl: async (project: string): Promise<string | null> =>
      (await json<{ url: string | null }>("GET", "/api/changes/live", { query: { project } })).url,

    /** Mark a change's draft PR ready for review; returns its fresh status. */
    markChangeReady: async (project: string, branch: string): Promise<PrStatus | null> =>
      (
        await json<{ pr: PrStatus | null }>("POST", `/api/changes/${enc(branch)}/ready`, {
          body: { project },
        })
      ).pr,

    /** Put a change waiting for a greenlight back to draft; returns its fresh status. */
    convertChangeToDraft: async (project: string, branch: string): Promise<PrStatus | null> =>
      (
        await json<{ pr: PrStatus | null }>("POST", `/api/changes/${enc(branch)}/draft`, {
          body: { project },
        })
      ).pr,

    /** Publish a change: push it, open + ready its PR if needed, then merge it on GitHub.
     *  A colliding remote copy comes back as a combine to finish first. `allowWorkflows` as in shareChange. */
    publishChange: async (project: string, branch: string, title?: string, allowWorkflows?: boolean): Promise<PublishResult> => {
      const { pr, conflict } = await json<{ pr: PublishedPr | null; conflict?: PendingCombine }>(
        "POST", `/api/changes/${enc(branch)}/publish`, { body: { project, title, allowWorkflows } },
      );
      return conflict ? { conflict } : pr;
    },

    /**
     * Where the newest successful GitHub deployment of `sha` lives (`live`), or, without one,
     * whether its deploy is still `building`, `failed`, or `unknown` (none, or GitHub can't say).
     */
    deployLink: (project: string, sha: string) =>
      json<{ url: string | null; state: DeployState }>("GET", `/api/projects/${enc(project)}/deploy-url`, {
        query: { sha },
      }),
    /** Whether the deploy of a published change's merge commit has shipped. */
    deployStatus: (project: string, sha: string): Promise<DeployStatus> =>
      json<DeployStatus>("GET", `/api/projects/${enc(project)}/deploy`, { query: { sha } }),

    /** What the checked-out branch changes against `origin/main` (or `main`), uncommitted and new files included. */
    branchDiff: (project: string) =>
      json<{ base: string | null; branch: string | null; diff: string }>("GET", "/api/branch-diff", { query: { project } }),
    listCheckpoints: (project: string) => json<CheckpointLog>("GET", "/api/checkpoints", { query: { project } }),
    checkpointDiff: async (project: string, sha: string): Promise<string> =>
      (await send("GET", `/api/checkpoints/${enc(sha)}/diff`, { query: { project } })).text(),
    /** Labelled changes waiting on the signed-in reviewer. */
    reviews: async (project: string): Promise<ReviewItem[]> =>
      (await json<{ reviews: ReviewItem[] }>("GET", `/api/projects/${enc(project)}/reviews`)).reviews,
    /** The most recently updated labelled closed or merged changes; `more` when the page was full. */
    closedReviews: (project: string) =>
      json<{ reviews: ReviewItem[]; more: boolean; labels?: string[] }>("GET", `/api/projects/${enc(project)}/reviews`, {
        query: { state: "closed" },
      }),
    review: (project: string, number: number) =>
      json<ReviewDetail>("GET", `/api/projects/${enc(project)}/reviews/${number}`),
    /** Unified diff of a teammate's change, fetched without a checkout. */
    /** The change's unified diff and the head it diffed (`X-Head-Sha`; null when absent). */
    reviewDiff: async (project: string, number: number): Promise<{ text: string; headSha: string | null }> => {
      const res = await send("GET", `/api/projects/${enc(project)}/reviews/${number}/diff`);
      return { text: await res.text(), headSha: res.headers.get("x-head-sha") };
    },
    /** Greenlight or send back; 409 `head_moved` when the change was updated since `headSha`. */
    decideReview: (
      project: string,
      number: number,
      body: { decision: "greenlight" | "send_back"; comment?: string; headSha: string },
    ) => send("POST", `/api/projects/${enc(project)}/reviews/${number}/decision`, { body }).then(() => undefined),
    /** Comments, reviews, pushes, checks and reviewers of a labelled change. */
    reviewConversation: (project: string, number: number) =>
      json<ReviewConversation>("GET", `/api/projects/${enc(project)}/reviews/${number}/conversation`),
    /** Comment on an open change as the signed-in user; the new timeline entry. */
    /** Posts a comment; `images` (base64, no `data:` prefix) are stored on the assets branch. */
    commentOnReview: (
      project: string,
      number: number,
      body: string,
      images: { base64: string; mime: string; name: string }[] = [],
    ) =>
      json<TimelineItem>("POST", `/api/projects/${enc(project)}/reviews/${number}/comments`, {
        body: images.length ? { body, images } : { body },
      }),
    /** The change's deploy preview and the live site; 404 when it is no longer waiting. */
    reviewPreview: (project: string, number: number) =>
      json<ReviewPreview>("GET", `/api/projects/${enc(project)}/reviews/${number}/preview`),
    restoreCheckpoint: (project: string, sha: string) =>
      json<{ restored: string }>("POST", `/api/checkpoints/${enc(sha)}/restore`, {
        body: { project },
      }),

    tree: (project: string, path = "") => json<Tree>("GET", "/api/tree", { query: { project, path } }),
    file: (project: string, path: string) =>
      json<FileContent>("GET", "/api/file", { query: { project, path } }),

    /**
     * Where the live preview is served: the root of an origin of its own, with that origin's
     * first-load token (see `core/previewOrigin.ts`). Behind daemon auth, so only the app learns
     * the token. The frame then authenticates with the origin's own `SameSite=Lax` cookie.
     *
     * KNOWN LIMITATION: when the page and the daemon are cross-site (hosted PWA at
     * `app.<domain>` driving a loopback daemon) the browser neither stores nor sends that cookie
     * in the frame, so requests inside it 401 after the first. `PreviewPanel` shows a notice
     * instead of a broken frame in that case (see `isCrossSite`).
     */
    previewAccess: (id: string) =>
      json<PreviewAccess>("GET", `/api/projects/${enc(id)}/preview`),
  };
}

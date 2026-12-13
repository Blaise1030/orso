//! Assistant setup: `GET /api/setup/status`, runtime downloads, provider
//! verification and sign-in.
//!
//! The wire shapes match `web/src/core/types.ts`: runtime phases are camelCase
//! (`notDownloaded`, `downloadError`, …) and every provider carries the flat
//! `runtime`, `installed`, `signedIn`, `chatReady`, `freeModels` and `reason`
//! fields the setup screen reads.

use std::collections::HashMap;
use std::ffi::{OsStr, OsString};
use std::os::unix::fs::PermissionsExt;
use std::path::{Path, PathBuf};
use std::sync::Mutex;
use std::time::{Duration, Instant};

use axum::body::Bytes;
use axum::extract::{Path as AxumPath, State};
use axum::http::StatusCode;
use axum::Json;
use serde::{Deserialize, Serialize};

use crate::assistant::providers;
use crate::assistant::runtime::login::{SignInReply, SignInState};
use crate::assistant::runtime::manager::RuntimePhaseKind;
use crate::assistant::runtime::{RuntimeId, RuntimePhase, RuntimeSnapshot};
use crate::error::ApiError;
use crate::state::AppState;

/// How long a probe (auth, version) stays fresh.
const PROBE_TTL: Duration = Duration::from_secs(30);
/// A signed-out answer expires fast: setup polls while the user runs the CLI's
/// own login in Terminal, and should notice it within a few seconds.
const SIGNED_OUT_PROBE_TTL: Duration = Duration::from_secs(3);
/// End-to-end budget for `initialize` + `session/new`.
const VERIFY_TIMEOUT: Duration = Duration::from_secs(25);

#[derive(Serialize)]
#[serde(rename_all = "camelCase")]
pub struct SetupStatus {
    git: bool,
    gh: bool,
    github_signed_in: bool,
    node: RuntimeStatus,
    providers: Vec<ProviderStatus>,
    projects_dir: PathBuf,
    /// True once the user skipped or finished onboarding on this machine.
    setup_dismissed: bool,
    /// The user's assistant order, first choice first; `null` until they reorder.
    assistant_order: Option<Vec<String>>,
}

#[derive(Serialize)]
#[serde(rename_all = "camelCase")]
pub struct SetupSnapshot {
    node: RuntimeStatus,
    /// Managed git; `null` when orso runs the system git (Linux).
    git: Option<RuntimeStatus>,
    providers: Vec<ProviderStatus>,
}

/// One runtime's wire state.
#[derive(Debug, Clone, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct RuntimeStatus {
    phase: String,
    version: Option<String>,
    source: Option<String>,
    progress: Option<u8>,
    message: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    download_bytes: Option<u64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    installed_bytes: Option<u64>,
}

impl RuntimeStatus {
    fn unsupported(message: impl Into<String>) -> Self {
        Self {
            phase: "notDownloaded".into(),
            version: None,
            source: None,
            progress: None,
            message: Some(message.into()),
            download_bytes: None,
            installed_bytes: None,
        }
    }

    fn ready_system() -> Self {
        Self {
            phase: "ready".into(),
            version: None,
            source: Some("system".into()),
            progress: None,
            message: None,
            download_bytes: None,
            installed_bytes: None,
        }
    }

    fn ready_user_agent(version: Option<String>) -> Self {
        Self {
            phase: "ready".into(),
            version,
            source: Some("system".into()),
            progress: None,
            message: None,
            download_bytes: None,
            installed_bytes: None,
        }
    }

    fn from_snapshot(snapshot: &RuntimeSnapshot) -> Self {
        let mut status = Self::from_phase(&snapshot.phase);
        status.download_bytes = snapshot.download_bytes;
        status.installed_bytes = snapshot.installed_bytes;
        status
    }

    fn from_phase(phase: &RuntimePhase) -> Self {
        Self {
            phase: match phase.kind {
                RuntimePhaseKind::NotDownloaded => "notDownloaded",
                RuntimePhaseKind::Downloading => "downloading",
                RuntimePhaseKind::Finishing => "finishing",
                RuntimePhaseKind::Ready => "ready",
                RuntimePhaseKind::DownloadError => "downloadError",
                RuntimePhaseKind::UpdateAvailable => "updateAvailable",
            }
            .into(),
            version: phase.version.clone(),
            source: phase.source.map(|source| {
                match source {
                    crate::assistant::runtime::RuntimeSource::Managed => "managed",
                    crate::assistant::runtime::RuntimeSource::System => "system",
                }
                .to_string()
            }),
            progress: phase.progress,
            message: phase.message.clone(),
            download_bytes: None,
            installed_bytes: None,
        }
    }

    fn is_ready(&self) -> bool {
        self.phase == "ready"
    }
}

/// One assistant as `/api/setup/status` and `/api/setup/runtimes` report it.
#[derive(Debug, Clone, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct ProviderStatus {
    id: String,
    name: String,
    /// A runnable copy exists (older daemons only sent this).
    available: bool,
    runtime: RuntimeStatus,
    installed: bool,
    /// `true`, `false`, or `null` when the CLI could not tell us.
    signed_in: Option<bool>,
    chat_ready: bool,
    free_models: bool,
    reason: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    source: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    license_url: Option<String>,
}

#[derive(Serialize)]
#[serde(rename_all = "camelCase")]
pub struct VerifyResult {
    chat_ready: bool,
    reason: Option<String>,
}

#[derive(Deserialize, Serialize)]
pub struct AssistantOrder {
    order: Vec<String>,
}

/// Longest order (and id) accepted; far beyond any real list of assistants.
const MAX_ORDER_LEN: usize = 64;

#[derive(Deserialize)]
struct CodeBody {
    code: String,
}

/// `GET /api/setup/status` → prerequisites plus the assistant snapshot.
pub async fn status(State(state): State<AppState>) -> Result<Json<SetupStatus>, ApiError> {
    let search = search_path(&state).await;
    let found = |program: &str| on_path(program, &search);
    let providers = provider_statuses(&state, &found).await?;
    let github = crate::http::github::status(State(state.clone())).await.0;
    // "git can run": with managed git, only once it is installed. An installed git keeps
    // running while its update downloads or after the update fails.
    let git = match git_status(&state) {
        Some(_) => managed_git_runs(&state),
        None => found("git") && !is_macos_git_stub(&search),
    };
    Ok(Json(SetupStatus {
        git,
        gh: found("gh"),
        github_signed_in: github.user.is_some(),
        node: node_status(&state),
        providers,
        projects_dir: state.config.projects_dir.clone(),
        setup_dismissed: crate::setup_prefs::is_dismissed(&crate::setup_prefs::prefs_dir()),
        assistant_order: crate::setup_prefs::assistant_order(&crate::setup_prefs::prefs_dir()),
    }))
}

/// `PUT /api/setup/assistant-order` `{ order }` → `{ order }`. The first ready
/// assistant in this order is the one new chats start with. Ids are kept as
/// sent (repeats dropped) so an assistant that is missing today keeps its place.
pub async fn save_assistant_order(body: Bytes) -> Result<Json<AssistantOrder>, ApiError> {
    let AssistantOrder { order } = serde_json::from_slice(&body)
        .map_err(|e| ApiError::badreq(format!("expected JSON body {{ order }}: {e}")))?;
    let order = clean_order(order)?;
    crate::setup_prefs::save_assistant_order(&crate::setup_prefs::prefs_dir(), &order)
        .map_err(|e| ApiError::io(format!("could not save the assistant order: {e}")))?;
    Ok(Json(AssistantOrder { order }))
}

/// `GET /api/setup/rail-order` → `{ order }`: the project rail's tab order, `null` until
/// the user reorders. Kept by the daemon because the desktop UI's origin (and so its
/// `localStorage`) changes on every launch.
pub async fn rail_order() -> Json<serde_json::Value> {
    let order = crate::setup_prefs::rail_order(&crate::setup_prefs::prefs_dir());
    Json(serde_json::json!({ "order": order }))
}

/// `PUT /api/setup/rail-order` `{ order }` → `{ order }`. Tab ids are kept as sent (repeats
/// dropped); the app drops ones it doesn't know and adds new tabs at the end.
pub async fn save_rail_order(body: Bytes) -> Result<Json<AssistantOrder>, ApiError> {
    let AssistantOrder { order } = serde_json::from_slice(&body)
        .map_err(|e| ApiError::badreq(format!("expected JSON body {{ order }}: {e}")))?;
    let order = clean_order(order)?;
    crate::setup_prefs::save_rail_order(&crate::setup_prefs::prefs_dir(), &order)
        .map_err(|e| ApiError::io(format!("could not save the tab order: {e}")))?;
    Ok(Json(AssistantOrder { order }))
}

/// Most overrides, and most bytes of body, `PUT /api/setup/keybindings` accepts: far beyond
/// the dozen or so actions there are, so only a wrong or hostile client reaches them.
const MAX_KEYBINDINGS: usize = 100;
const MAX_KEYBINDINGS_BYTES: usize = 8 * 1024;

#[derive(Deserialize, Serialize)]
pub struct KeybindingsBody {
    overrides: crate::setup_prefs::Keybindings,
}

/// `GET /api/setup/keybindings` → `{ overrides }`: the keybinding overrides, `null` until the
/// designer changes one. Kept by the daemon because the desktop UI's origin (and so its
/// `localStorage`) changes on every launch.
pub async fn keybindings() -> Json<serde_json::Value> {
    let overrides = crate::setup_prefs::keybindings(&crate::setup_prefs::prefs_dir());
    Json(serde_json::json!({ "overrides": overrides }))
}

/// `PUT /api/setup/keybindings` `{ overrides }` → `{ overrides }`. The map is action id → a key
/// string, or `null` for no key. 400 when it is anything else, holds more than 100 entries, or
/// the body is over 8 KB; the saved file is then left as it was. Which ids and keys the app can
/// use is the app's call: it drops what it doesn't know when it reads them.
pub async fn save_keybindings(body: Bytes) -> Result<Json<KeybindingsBody>, ApiError> {
    if body.len() > MAX_KEYBINDINGS_BYTES {
        return Err(ApiError::badreq("keybindings are over 8 KB"));
    }
    let KeybindingsBody { overrides } = serde_json::from_slice(&body).map_err(|e| {
        ApiError::badreq(format!(
            "expected JSON body {{ overrides }}, a map of action id to a key string or null: {e}"
        ))
    })?;
    if overrides.len() > MAX_KEYBINDINGS {
        return Err(ApiError::badreq("too many keybindings"));
    }
    crate::setup_prefs::save_keybindings(&crate::setup_prefs::prefs_dir(), &overrides)
        .map_err(|e| ApiError::io(format!("could not save the keybindings: {e}")))?;
    Ok(Json(KeybindingsBody { overrides }))
}

/// Most bytes of body `PUT /api/setup/features` accepts.
const MAX_FEATURES_BYTES: usize = 4 * 1024;

#[derive(Deserialize, Serialize)]
pub struct FeaturesBody {
    enabled: Vec<String>,
}

/// `GET /api/setup/features` → `{ enabled }`: ids of the experimental features turned on in
/// App settings → Experimental, empty until one is. Kept by the daemon because the desktop UI's
/// origin (and so its `localStorage`) changes on every launch.
pub async fn features() -> Json<FeaturesBody> {
    Json(FeaturesBody {
        enabled: crate::setup_prefs::features(&crate::setup_prefs::prefs_dir()),
    })
}

/// `PUT /api/setup/features` `{ enabled }` → `{ enabled }`, repeats dropped. 400 when it isn't a
/// list of 1-64 character ids, holds more than 64, or the body is over 4 KB; the saved file is
/// then left as it was. Which ids mean something is the app's call.
pub async fn save_features(body: Bytes) -> Result<Json<FeaturesBody>, ApiError> {
    if body.len() > MAX_FEATURES_BYTES {
        return Err(ApiError::badreq("the feature list is over 4 KB"));
    }
    let FeaturesBody { enabled } = serde_json::from_slice(&body).map_err(|e| {
        ApiError::badreq(format!(
            "expected JSON body {{ enabled }}, a list of ids: {e}"
        ))
    })?;
    let enabled = clean_order(enabled)?;
    crate::setup_prefs::save_features(&crate::setup_prefs::prefs_dir(), &enabled)
        .map_err(|e| ApiError::io(format!("could not save the experimental features: {e}")))?;
    Ok(Json(FeaturesBody { enabled }))
}

/// `GET /api/setup/tours` → `{ seen }`: ids of the first-run tours already finished or
/// skipped, kept by the daemon so a tour doesn't come back on every desktop launch.
pub async fn tours_seen() -> Json<serde_json::Value> {
    let seen = crate::setup_prefs::tours_seen(&crate::setup_prefs::prefs_dir());
    Json(serde_json::json!({ "seen": seen }))
}

#[derive(serde::Deserialize)]
pub struct TourSeen {
    tour: String,
}

/// `POST /api/setup/tours` `{ tour }` → `{ seen }`: mark one tour as seen.
pub async fn mark_tour_seen(body: Bytes) -> Result<Json<serde_json::Value>, ApiError> {
    let TourSeen { tour } = serde_json::from_slice(&body)
        .map_err(|e| ApiError::badreq(format!("expected JSON body {{ tour }}: {e}")))?;
    let dir = crate::setup_prefs::prefs_dir();
    let mut seen = crate::setup_prefs::tours_seen(&dir);
    seen.push(tour);
    let seen = clean_order(seen)?;
    crate::setup_prefs::save_tours_seen(&dir, &seen)
        .map_err(|e| ApiError::io(format!("could not save the tours seen: {e}")))?;
    Ok(Json(serde_json::json!({ "seen": seen })))
}

/// Drop repeats and refuse anything that is not a short list of short ids.
fn clean_order(order: Vec<String>) -> Result<Vec<String>, ApiError> {
    if order.len() > MAX_ORDER_LEN {
        return Err(ApiError::badreq("too many ids in the order"));
    }
    let mut seen = std::collections::HashSet::new();
    let mut out = Vec::with_capacity(order.len());
    for id in order {
        if id.is_empty() || id.len() > MAX_ORDER_LEN {
            return Err(ApiError::badreq("each id must be 1-64 characters"));
        }
        if seen.insert(id.clone()) {
            out.push(id);
        }
    }
    Ok(out)
}

/// `POST /api/setup/dismiss` → `{ dismissed: true }`. Hides onboarding across relaunches.
pub async fn dismiss() -> Result<Json<serde_json::Value>, ApiError> {
    crate::setup_prefs::dismiss(&crate::setup_prefs::prefs_dir())
        .map_err(|e| ApiError::io(format!("could not save setup dismissal: {e}")))?;
    Ok(Json(serde_json::json!({ "dismissed": true })))
}

#[derive(Deserialize)]
struct TerminalBody {
    command: String,
}

/// `POST /api/setup/terminal` `{ command }`: open Terminal running one of the setup
/// guides' commands ([`crate::terminal::ALLOWED`]). 400 for any other command, 501
/// off macOS.
pub async fn run_in_terminal(body: Bytes) -> Result<Json<serde_json::Value>, ApiError> {
    let TerminalBody { command } = serde_json::from_slice(&body)
        .map_err(|e| ApiError::badreq(format!("expected JSON body {{ command }}: {e}")))?;
    crate::terminal::run(&command).await?;
    Ok(Json(serde_json::json!({ "opened": true })))
}

/// `GET /api/setup/runtimes` → `{ node, git, providers }`.
pub async fn runtimes(State(state): State<AppState>) -> Result<Json<SetupSnapshot>, ApiError> {
    let search = search_path(&state).await;
    let found = |program: &str| on_path(program, &search);
    Ok(Json(SetupSnapshot {
        node: node_status(&state),
        git: git_status(&state),
        providers: provider_statuses(&state, &found).await?,
    }))
}

/// `POST /api/setup/runtimes/{id}/download` → the runtime's status (200 even on a
/// download error; the status carries the message).
pub async fn download(
    State(state): State<AppState>,
    AxumPath(id): AxumPath<String>,
) -> Result<(StatusCode, Json<RuntimeStatus>), ApiError> {
    let runtime = runtime_id(&id)?;
    let result = action(state.clone(), &id, |state, id| async move {
        state.runtimes.download(id).await
    })
    .await?;
    let (code, body) = result;
    // Claude and Codex need the pinned ACP adapter as well as the CLI.
    if matches!(runtime, RuntimeId::Claude | RuntimeId::Codex) && body.phase == "ready" {
        spawn_adapter_setup(&state, runtime);
    }
    Ok((code, body))
}

/// `POST /api/setup/runtimes/{id}/cancel`.
pub async fn cancel(
    State(state): State<AppState>,
    AxumPath(id): AxumPath<String>,
) -> Result<(StatusCode, Json<RuntimeStatus>), ApiError> {
    let id = runtime_id(&id)?;
    let _ = state.runtimes.cancel(id);
    if matches!(id, RuntimeId::Claude | RuntimeId::Codex) {
        state.runtimes.cancel_adapter(id);
    }
    state.setup_probes.clear(id.as_str());
    state.refresh_site_paths();
    Ok((StatusCode::OK, Json(snapshot_status(&state, id))))
}

/// `POST /api/setup/runtimes/{id}/retry`.
pub async fn retry(
    State(state): State<AppState>,
    AxumPath(id): AxumPath<String>,
) -> Result<(StatusCode, Json<RuntimeStatus>), ApiError> {
    action(state, &id, |state, id| async move {
        state.runtimes.retry(id).await
    })
    .await
}

async fn action<F, Fut>(
    state: AppState,
    id: &str,
    run: F,
) -> Result<(StatusCode, Json<RuntimeStatus>), ApiError>
where
    F: FnOnce(AppState, RuntimeId) -> Fut,
    Fut: std::future::Future<Output = crate::assistant::runtime::Result<RuntimeSnapshot>>,
{
    let id = runtime_id(id)?;
    if state.runtime_target.is_none() {
        return Ok((
            StatusCode::OK,
            Json(RuntimeStatus::unsupported(
                "This Mac is not supported by the managed downloads.",
            )),
        ));
    }
    match run(state.clone(), id).await {
        Ok(snapshot) => {
            state.setup_probes.clear(id.as_str());
            // Before answering, so npm and the dev server have the new install by the next click.
            state.refresh_site_paths();
            Ok((
                StatusCode::OK,
                Json(RuntimeStatus::from_snapshot(&snapshot)),
            ))
        }
        Err(crate::assistant::runtime::RuntimeError::Busy(_)) => Err(ApiError::conflict(
            "that download is already running; wait for it or cancel it",
        )),
        Err(_) => {
            state.setup_probes.clear(id.as_str());
            state.refresh_site_paths();
            // The manager keeps the failure in its status; return it so the row
            // can show Retry without treating the request itself as broken.
            Ok((StatusCode::OK, Json(snapshot_status(&state, id))))
        }
    }
}

fn runtime_id(id: &str) -> Result<RuntimeId, ApiError> {
    id.parse::<RuntimeId>()
        .map_err(|_| ApiError::enoent(format!("no such runtime: {id}")))
}

fn snapshot_status(state: &AppState, id: RuntimeId) -> RuntimeStatus {
    match state.runtimes.snapshot(id) {
        Ok(snapshot) => RuntimeStatus::from_snapshot(&snapshot),
        Err(error) => RuntimeStatus::unsupported(error.to_string()),
    }
}

fn node_status(state: &AppState) -> RuntimeStatus {
    if state.runtime_target.is_none() {
        return RuntimeStatus::unsupported("This Mac is not supported by the managed downloads.");
    }
    snapshot_status(state, RuntimeId::Node)
}

/// Whether an installed managed git can run: the daemon already runs one, or the runtime
/// store records an installed version (ready, update available, or a failed update).
fn managed_git_runs(state: &AppState) -> bool {
    matches!(
        crate::git::current_git_bin(),
        crate::git::GitBin::Managed(_)
    ) || state
        .runtimes
        .phase(RuntimeId::Git)
        .is_ok_and(|phase| phase.version.is_some())
}

/// Managed git's status, or `None` when orso runs the system git.
fn git_status(state: &AppState) -> Option<RuntimeStatus> {
    state
        .manages_git()
        .then(|| snapshot_status(state, RuntimeId::Git))
}

async fn provider_statuses(
    state: &AppState,
    found: &impl Fn(&str) -> bool,
) -> Result<Vec<ProviderStatus>, ApiError> {
    let providers = providers::load(state.config.agents_config.as_deref())?;
    let mut statuses = Vec::with_capacity(providers.len());
    for provider in providers {
        statuses.push(provider_status(state, &provider, found).await);
    }
    Ok(statuses)
}

async fn provider_status(
    state: &AppState,
    provider: &providers::Provider,
    found: &impl Fn(&str) -> bool,
) -> ProviderStatus {
    let id = provider.id.as_str();
    let user_agent = user_added_agent(provider);
    let program = provider.command.first().map(String::as_str).unwrap_or(id);
    let managed = state
        .resolver
        .resolve(id)
        .map(|resolved| resolved.managed)
        .unwrap_or(false);
    let available = found(program) || managed || user_agent;
    let runtime = if user_agent {
        RuntimeStatus::ready_user_agent(provider.version.clone())
    } else {
        provider_runtime(state, id, available)
    };
    let acp = crate::http::chat::acp_argv_for(state, id).ok().flatten();
    let free_models = id == "opencode";
    let native_acp = matches!(id, "opencode" | "cursor");
    let adapter_provider = match id {
        "claude" => Some(RuntimeId::Claude),
        "codex" => Some(RuntimeId::Codex),
        _ => None,
    };
    let explicit_override = crate::http::chat::has_explicit_acp(state, id) || user_agent;
    let adapter_state = adapter_provider.map(|runtime| state.runtimes.adapter_state(runtime));
    let adapter_ready = adapter_provider.is_none()
        || explicit_override
        || adapter_state
            .as_ref()
            .is_some_and(crate::assistant::runtime::AdapterState::is_ready);

    // Once the managed provider and Node are ready, install the pinned adapter
    // in the background. The next poll reports chatReady.
    if let Some(runtime_id) = adapter_provider {
        if !explicit_override
            && (runtime.is_ready() || available)
            && matches!(
                adapter_state,
                Some(crate::assistant::runtime::AdapterState::Missing)
            )
            && !state.runtimes.adapter_needs_node(runtime_id)
        {
            spawn_adapter_setup(state, runtime_id);
        }
    }

    let runnable = acp.is_some()
        && (user_agent || explicit_override || ((available || managed) && runtime.is_ready()))
        && (user_agent || native_acp || adapter_ready);

    let signed_in = if available || managed {
        probe_signed_in(state, id).await
    } else {
        None
    };
    // OpenCode free models need a working Console login (`signed_in == true`).
    // Other assistants treat an unknown probe as OK so a flaky status command
    // does not block an already-working CLI.
    let chat_ready = if id == "opencode" {
        runnable && signed_in == Some(true)
    } else {
        runnable && signed_in != Some(false)
    };
    let installed = available || managed || runtime.is_ready();
    let reason = if chat_ready {
        None
    } else if state.runtime_target.is_none() {
        Some("Assistants aren't available on this Mac.".into())
    } else if !runtime.is_ready() && !available {
        Some(format!("Install {} to start chatting.", display(id)))
    } else if !native_acp && !adapter_ready {
        crate::http::chat::acp_unavailable_reason(state, id).or_else(|| {
            Some(format!(
                "Chat with {} isn't ready yet. Check its setup and try again.",
                display(id)
            ))
        })
    } else if acp.is_none() {
        crate::http::chat::acp_unavailable_reason(state, id)
            .or_else(|| Some(format!("Chat isn't set up for {} yet.", display(id))))
    } else if signed_in == Some(false) {
        Some(if free_models {
            format!("Sign in to {} to use free models.", display(id))
        } else {
            format!("Sign in to use your {} plan.", display(id))
        })
    } else {
        Some(format!("{} isn't ready yet.", display(id)))
    };

    let name = provider
        .display_name
        .clone()
        .unwrap_or_else(|| providers::display_name(id).to_string());
    let source = match provider.source {
        providers::ProviderSource::Builtin => None,
        other => Some(other.as_wire().to_string()),
    };
    ProviderStatus {
        id: id.to_string(),
        name,
        available,
        runtime,
        installed,
        signed_in,
        chat_ready,
        free_models,
        reason,
        source,
        license_url: provider.license_url.clone(),
    }
}

/// Install an adapter without blocking the status request.
fn spawn_adapter_setup(state: &AppState, runtime: RuntimeId) {
    let runtimes = state.runtimes.clone();
    tokio::spawn(async move {
        let _ = runtimes.ensure_adapter(runtime).await;
    });
}

/// Local / registry agents with a non-empty ACP argv are chat-selectable without
/// a managed runtime download.
fn user_added_agent(provider: &providers::Provider) -> bool {
    !provider.acp.is_empty()
        && matches!(
            provider.source,
            providers::ProviderSource::Local | providers::ProviderSource::Registry
        )
}

fn provider_runtime(state: &AppState, provider_id: &str, system_available: bool) -> RuntimeStatus {
    let Some(runtime) = RuntimeId::from_provider(provider_id) else {
        return RuntimeStatus::unsupported("this provider is configured outside the daemon");
    };
    if state.runtime_target.is_none() {
        return RuntimeStatus::unsupported("This Mac is not supported by the managed downloads.");
    }
    let status = snapshot_status(state, runtime);
    if !status.is_ready() && system_available && status.phase == "notDownloaded" {
        return RuntimeStatus::ready_system();
    }
    status
}

async fn probe_signed_in(state: &AppState, provider_id: &str) -> Option<bool> {
    if let Some(value) = state.setup_probes.get(provider_id) {
        return value;
    }
    let value = state.logins.signed_in(provider_id).await;
    state.setup_probes.put(provider_id, value);
    value
}

/// `POST /api/setup/providers/{id}/verify` → start the resolved ACP command and
/// complete `initialize` + `session/new` in a temp directory.
pub async fn verify(
    State(state): State<AppState>,
    AxumPath(provider): AxumPath<String>,
) -> Result<Json<VerifyResult>, ApiError> {
    // The adapter is part of "installed": make sure it is in place before
    // starting the ACP handshake.
    if let Some(runtime) = RuntimeId::from_provider(&provider) {
        if matches!(runtime, RuntimeId::Claude | RuntimeId::Codex)
            && !crate::http::chat::has_explicit_acp(&state, &provider)
        {
            if let Err(error) = state.runtimes.ensure_adapter(runtime).await {
                return Ok(Json(VerifyResult {
                    chat_ready: false,
                    reason: Some(error.to_string()),
                }));
            }
            state.setup_probes.clear(&provider);
        }
    }
    let Some(argv) = crate::http::chat::acp_argv_for(&state, &provider)? else {
        return Ok(Json(VerifyResult {
            chat_ready: false,
            reason: crate::http::chat::acp_unavailable_reason(&state, &provider)
                .or_else(|| Some(format!("Chat isn't set up for {} yet.", display(&provider)))),
        }));
    };
    let Some((command, args)) = argv.split_first() else {
        return Ok(Json(VerifyResult {
            chat_ready: false,
            reason: Some("Chat isn't set up yet.".into()),
        }));
    };
    let dir = std::env::temp_dir().join(format!("orso-verify-{}", crate::config::random_token()));
    tokio::fs::create_dir_all(&dir).await?;
    let env = crate::http::chat::agent_env(&state, "");
    let env: Vec<(&str, &str)> = env
        .iter()
        .map(|(key, value)| (key.as_str(), value.as_str()))
        .collect();
    let result = tokio::time::timeout(VERIFY_TIMEOUT, async {
        let client = crate::chat::acp::AcpClient::spawn_with_env(command, args, &dir, &env).await?;
        let initialized = client.initialize().await?;
        let _ = client.session_new(&dir).await?;
        client.shutdown().await?;
        Ok::<_, crate::error::BoxError>(initialized)
    })
    .await;
    let _ = tokio::fs::remove_dir_all(&dir).await;
    match result {
        Ok(Ok(_)) => {
            state.setup_probes.remember_verified(&provider);
            Ok(Json(VerifyResult {
                chat_ready: true,
                reason: None,
            }))
        }
        Ok(Err(error)) => Ok(Json(VerifyResult {
            chat_ready: false,
            reason: Some(format!(
                "{} did not finish checking in: {error}",
                display(&provider)
            )),
        })),
        Err(_) => Ok(Json(VerifyResult {
            chat_ready: false,
            reason: Some(format!(
                "{} took too long to check in. Try again.",
                display(&provider)
            )),
        })),
    }
}

/// `POST /api/setup/providers/{id}/sign-in` → start or poll the provider's login.
pub async fn sign_in(
    State(state): State<AppState>,
    AxumPath(provider): AxumPath<String>,
) -> Json<SignInReply> {
    Json(state.logins.start(&provider).await)
}

/// `GET /api/setup/providers/{id}/sign-in` → current flow state.
pub async fn sign_in_current(
    State(state): State<AppState>,
    AxumPath(provider): AxumPath<String>,
) -> Json<SignInReply> {
    let reply = state.logins.current(&provider).unwrap_or(SignInReply {
        state: SignInState::Cancelled,
        url: None,
        needs_code: false,
        message: Some("No sign-in is in progress.".into()),
    });
    // A cached "signed out" probe would otherwise outlive the finished login.
    if reply.state == SignInState::Connected {
        state.setup_probes.clear(&provider);
    }
    Json(reply)
}

/// `POST /api/setup/providers/{id}/sign-in/code` `{ code }`.
pub async fn sign_in_code(
    State(state): State<AppState>,
    AxumPath(provider): AxumPath<String>,
    body: Bytes,
) -> Result<Json<SignInReply>, ApiError> {
    let CodeBody { code } = serde_json::from_slice(&body)
        .map_err(|e| ApiError::badreq(format!("expected JSON body {{ code }}: {e}")))?;
    let reply = state.logins.submit_code(&provider, &code).await;
    state.setup_probes.clear(&provider);
    Ok(Json(reply))
}

/// `POST /api/setup/providers/{id}/cancel`.
pub async fn cancel_sign_in(
    State(state): State<AppState>,
    AxumPath(provider): AxumPath<String>,
) -> Json<SignInReply> {
    let reply = state.logins.cancel(&provider);
    state.setup_probes.clear(&provider);
    Json(reply)
}

/// `POST /api/setup/providers/{id}/sign-out`.
pub async fn sign_out(
    State(state): State<AppState>,
    AxumPath(provider): AxumPath<String>,
) -> Json<SignInReply> {
    let reply = state.logins.sign_out(&provider).await;
    state.setup_probes.clear(&provider);
    Json(reply)
}

#[derive(Deserialize)]
#[serde(rename_all = "camelCase")]
struct AcceptLicenseBody {
    accept_license: bool,
}

#[derive(Deserialize)]
#[serde(rename_all = "camelCase")]
struct LocalAgentBody {
    id: String,
    display_name: String,
    acp: Vec<String>,
}

fn agents_path(state: &AppState) -> Result<&Path, ApiError> {
    state
        .config
        .agents_config
        .as_deref()
        .ok_or_else(|| ApiError::agent("agents.json path is not configured"))
}

fn registry_platform(target: crate::assistant::runtime::RuntimeTarget) -> &'static str {
    match target {
        crate::assistant::runtime::RuntimeTarget::DarwinArm64 => "darwin-aarch64",
        crate::assistant::runtime::RuntimeTarget::DarwinX64 => "darwin-x86_64",
    }
}

fn accepted_now() -> String {
    // RFC 3339-ish UTC without chrono: YYYY-MM-DDTHH:MM:SSZ via gmtime.
    let secs = std::time::SystemTime::now()
        .duration_since(std::time::UNIX_EPOCH)
        .unwrap_or_default()
        .as_secs() as i64;
    let days = secs.div_euclid(86_400);
    let tod = secs.rem_euclid(86_400) as u32;
    let hour = tod / 3600;
    let min = (tod % 3600) / 60;
    let sec = tod % 60;
    // Civil date from Unix day count (Howard Hinnant algorithm).
    let z = days + 719_468;
    let era = z.div_euclid(146_097);
    let doe = (z - era * 146_097) as u32;
    let yoe = (doe - doe / 1460 + doe / 36524 - doe / 146_096) / 365;
    let y = yoe as i64 + era * 400;
    let doy = doe - (365 * yoe + yoe / 4 - yoe / 100);
    let mp = (5 * doy + 2) / 153;
    let d = doy - (153 * mp + 2) / 5 + 1;
    let m = if mp < 10 { mp + 3 } else { mp - 9 };
    let y = if m <= 2 { y + 1 } else { y };
    format!("{y:04}-{m:02}-{d:02}T{hour:02}:{min:02}:{sec:02}Z")
}

/// `GET /api/setup/acp-registry` → `{ agents: [...] }` for this host platform.
pub async fn acp_registry_list(
    State(state): State<AppState>,
) -> Result<Json<serde_json::Value>, ApiError> {
    let reg = crate::assistant::runtime::AcpRegistry::from_runtime_dir(&state.config.runtime_dir);
    let platform = state
        .runtime_target
        .map(registry_platform)
        .unwrap_or("darwin-aarch64");
    let agents = reg.list_for_platform(platform)?;
    Ok(Json(serde_json::json!({ "agents": agents })))
}

/// `POST /api/setup/acp-registry/{id}/add` `{ acceptLicense }` → provider status.
pub async fn acp_registry_add(
    State(state): State<AppState>,
    AxumPath(id): AxumPath<String>,
    body: Bytes,
) -> Result<Json<ProviderStatus>, ApiError> {
    let AcceptLicenseBody { accept_license } =
        serde_json::from_slice(&body).unwrap_or(AcceptLicenseBody {
            accept_license: false,
        });
    let path = agents_path(&state)?;
    let reg = crate::assistant::runtime::AcpRegistry::from_runtime_dir(&state.config.runtime_dir);
    let installed = reg.install(&id, accept_license)?;
    let entry = providers::Provider {
        id: installed.id.clone(),
        command: vec![installed.acp[0].clone()],
        acp: installed.acp.clone(),
        display_name: Some(installed.display_name.clone()),
        source: providers::ProviderSource::Registry,
        registry_id: Some(installed.id.clone()),
        version: Some(installed.version.clone()),
        license: installed.license.clone(),
        license_url: installed.license_url.clone(),
        repository: installed.repository.clone(),
        accepted_license_at: Some(accepted_now()),
    };
    let saved = providers::upsert(path, entry)?;
    Ok(Json(
        provider_status(&state, &saved, &(|_: &str| false)).await,
    ))
}

/// `POST /api/setup/agents/local` `{ id, displayName, acp }` → provider status.
pub async fn add_local_agent(
    State(state): State<AppState>,
    body: Bytes,
) -> Result<Json<ProviderStatus>, ApiError> {
    let LocalAgentBody {
        id,
        display_name,
        acp,
    } = serde_json::from_slice(&body)
        .map_err(|e| ApiError::badreq(format!("expected {{ id, displayName, acp }}: {e}")))?;
    let path = agents_path(&state)?;
    let saved = providers::upsert_local(path, &id, &display_name, acp)?;
    Ok(Json(
        provider_status(&state, &saved, &(|_: &str| false)).await,
    ))
}

/// `DELETE /api/setup/agents/{id}` → `{ deleted }`.
pub async fn remove_agent(
    State(state): State<AppState>,
    AxumPath(id): AxumPath<String>,
) -> Result<Json<serde_json::Value>, ApiError> {
    let path = agents_path(&state)?;
    providers::remove_user(path, &id)?;
    Ok(Json(serde_json::json!({ "deleted": id })))
}

fn display(provider_id: &str) -> &str {
    match provider_id {
        "opencode" => "OpenCode",
        "claude" => "Claude",
        "codex" => "Codex",
        "cursor" => "Cursor",
        other => other,
    }
}

async fn search_path(state: &AppState) -> OsString {
    match state.config.search_path.clone() {
        Some(path) => path,
        None => default_search_path().await,
    }
}

/// The login shell's `PATH` (where agents are found; an app opened from the Finder only
/// has launchd's minimal one), then the daemon's own.
async fn default_search_path() -> OsString {
    let login = crate::shell::login_path().await.unwrap_or_default();
    let own = std::env::var_os("PATH").unwrap_or_default();
    let dirs: Vec<PathBuf> = std::env::split_paths(&login)
        .chain(std::env::split_paths(&own))
        .collect();
    std::env::join_paths(dirs).unwrap_or(own)
}

/// macOS ships `/usr/bin/git` even without git: it only offers to install the Command Line
/// Tools. It is real once those tools or Xcode are installed.
fn is_macos_git_stub(search: &OsStr) -> bool {
    let first = std::env::split_paths(search)
        .map(|dir| dir.join("git"))
        .find(|p| is_executable(p));
    cfg!(target_os = "macos")
        && first.is_some_and(|p| p == Path::new("/usr/bin/git"))
        && ![
            "/Library/Developer/CommandLineTools/usr/bin/git",
            "/Applications/Xcode.app/Contents/Developer/usr/bin/git",
        ]
        .iter()
        .any(|p| is_executable(Path::new(p)))
}

/// Whether `program` names an executable file: as given when it contains a `/`, else in one of
/// the `PATH`-style `search` directories.
fn on_path(program: &str, search: &OsStr) -> bool {
    let program = Path::new(program);
    if program.components().count() > 1 {
        return is_executable(program);
    }
    std::env::split_paths(search).any(|dir| is_executable(&dir.join(program)))
}

fn is_executable(path: &Path) -> bool {
    path.metadata()
        .is_ok_and(|m| m.is_file() && m.permissions().mode() & 0o111 != 0)
}

/// Short-lived cache for provider auth probes, so `/api/setup/status` polling is cheap.
#[derive(Default)]
pub struct SetupProbes {
    entries: Mutex<HashMap<String, CachedProbe>>,
}

#[derive(Clone, Copy)]
struct CachedProbe {
    at: Instant,
    signed_in: Option<bool>,
}

impl SetupProbes {
    pub fn get(&self, provider_id: &str) -> Option<Option<bool>> {
        let entries = self.lock();
        let entry = entries.get(provider_id)?;
        let ttl = if entry.signed_in == Some(true) {
            PROBE_TTL
        } else {
            SIGNED_OUT_PROBE_TTL
        };
        (entry.at.elapsed() < ttl).then_some(entry.signed_in)
    }

    pub fn put(&self, provider_id: &str, signed_in: Option<bool>) {
        self.lock().insert(
            provider_id.to_string(),
            CachedProbe {
                at: Instant::now(),
                signed_in,
            },
        );
    }

    /// A successful ACP handshake is the strongest signal we have; remember it.
    pub fn remember_verified(&self, provider_id: &str) {
        if provider_id != "opencode" {
            self.put(provider_id, Some(true));
        }
    }

    pub fn clear(&self, provider_id: &str) {
        self.lock().remove(provider_id);
    }

    fn lock(&self) -> std::sync::MutexGuard<'_, HashMap<String, CachedProbe>> {
        self.entries
            .lock()
            .unwrap_or_else(|error| error.into_inner())
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn clean_order_drops_repeats_and_keeps_order() {
        let order = ["claude", "opencode", "claude", "codex"]
            .map(String::from)
            .to_vec();
        assert_eq!(
            clean_order(order).unwrap(),
            ["claude", "opencode", "codex"].map(String::from).to_vec()
        );
    }

    #[test]
    fn clean_order_refuses_bad_ids() {
        assert!(clean_order(vec![String::new()]).is_err());
        assert!(clean_order(vec!["x".repeat(65)]).is_err());
        assert!(clean_order(vec!["a".into(); 65]).is_err());
    }

    #[test]
    fn local_add_rejects_empty_acp() {
        let dir = tempfile::tempdir().unwrap();
        let path = dir.path().join("agents.json");
        let err = providers::upsert_local(&path, "dsh", "DSH", vec![]).unwrap_err();
        assert!(err.message.contains("acp"), "{}", err.message);
    }

    #[test]
    fn delete_builtin_is_rejected() {
        let dir = tempfile::tempdir().unwrap();
        let path = dir.path().join("agents.json");
        let err = providers::remove_user(&path, "claude").unwrap_err();
        assert!(err.message.contains("built-in"), "{}", err.message);
    }

    #[test]
    fn registry_add_without_license_ack_fails() {
        let dir = tempfile::tempdir().unwrap();
        let fixture = include_str!("../../assistant/runtime/testdata/acp-registry-fixture.json");
        let reg =
            crate::assistant::runtime::AcpRegistry::from_index_json_for_test(dir.path(), fixture);
        let err = reg.install("npx-agent", false).unwrap_err();
        assert!(err.message.contains("acceptLicense"), "{}", err.message);
    }

    #[test]
    fn user_added_local_agent_is_recognized() {
        let provider = providers::Provider {
            id: "dsh".into(),
            command: vec!["dsh".into()],
            acp: vec!["dsh".into(), "acp".into()],
            display_name: Some("DSH".into()),
            source: providers::ProviderSource::Local,
            registry_id: None,
            version: None,
            license: None,
            license_url: None,
            repository: None,
            accepted_license_at: None,
        };
        assert!(user_added_agent(&provider));
        assert!(!user_added_agent(&providers::default_providers()[0]));
    }
}

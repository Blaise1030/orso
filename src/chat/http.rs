//! `/api/chat/*`: one ACP agent per chat, tabsh-shaped `UiChunk` SSE.
//!
//! Chat ids are `^[A-Za-z0-9_-]{1,64}$`. `turn` is an ordinary id. The stream
//! replays recorded chunks and stays open; it does not send an AI SDK `[DONE]`
//! trailer. ACP argv comes from the provider registry (`agents.json` or the
//! built-in defaults), with the test/env override first.

use std::collections::VecDeque;
use std::convert::Infallible;
use std::path::PathBuf;
use std::time::Duration;

use axum::body::Bytes;
use axum::extract::rejection::QueryRejection;
use axum::extract::{Path, Query, State};
use axum::http::{header, HeaderMap, StatusCode};
use axum::response::sse::{Event, KeepAlive, Sse};
use axum::response::{IntoResponse, Response};
use axum::Json;
use futures_util::stream::Stream;
use serde::Deserialize;
use serde_json::{json, Value};
use tokio::sync::broadcast;

use crate::assistant::providers;
use crate::chat::chunk::{sse_frame, UiChunk, WiredChunk};
use crate::chat::history::{self, RecordKind, SessionRecord, SyncPhase};
use crate::chat::manager::ChatError;
use crate::chat::models;
use crate::chat::transcript;
use crate::config::random_token;
use crate::error::ApiError;
use crate::projects::STATE_DIR;
use crate::state::AppState;

const TITLE_MAX: usize = 72;

pub(crate) fn state_dir(state: &AppState) -> PathBuf {
    state.config.projects_dir.join(STATE_DIR)
}

fn chat_error(err: ChatError) -> ApiError {
    match err {
        ChatError::Invalid(message) => ApiError::badreq(message),
        ChatError::NotLive => ApiError::conflict("no live chat for this session"),
        ChatError::Failed(message) => ApiError::agent(message),
    }
}

fn require_chat_id(id: &str) -> Result<(), ApiError> {
    if transcript::valid_chat_id(id) {
        Ok(())
    } else {
        Err(ApiError::badreq(format!("invalid chat id: {id}")))
    }
}

fn require_record(state: &AppState, project: &str, chat: &str) -> Result<SessionRecord, ApiError> {
    history::get(&state_dir(state), project, chat)
        .ok_or_else(|| ApiError::enoent(format!("no such chat: {chat}")))
}

fn summary(state: &AppState, project: &str, record: &SessionRecord) -> Value {
    json!({
        "id": record.id,
        "provider": record.provider,
        "model": record.model,
        "title": record.title,
        "updatedAt": record.updated_at,
        "kind": record.kind,
        "sync": record.sync,
        "live": state.chats.is_live(project, &record.id),
        "running": state.chats.is_running(project, &record.id),
    })
}

fn chunk_event(chunk: &UiChunk) -> Event {
    sse_data_event(&sse_frame(chunk))
}

fn wired_chunk_event(wired: &WiredChunk) -> Event {
    Event::default().data(wired.sse_data.as_ref())
}

fn sse_data_event(framed: &str) -> Event {
    let data = framed
        .strip_prefix("data: ")
        .unwrap_or(framed)
        .trim_end_matches('\n');
    Event::default().data(data)
}

fn truncate_title(text: &str) -> String {
    let line = text.trim().lines().next().unwrap_or("").trim();
    if line.chars().count() <= TITLE_MAX {
        return line.to_string();
    }
    let mut out: String = line.chars().take(TITLE_MAX - 1).collect();
    out.push('…');
    out
}

fn parse_json<T: for<'de> Deserialize<'de>>(body: &Bytes, what: &str) -> Result<T, ApiError> {
    serde_json::from_slice(body).map_err(|e| ApiError::badreq(format!("expected {what}: {e}")))
}

async fn project_cwd(state: &AppState, project: &str) -> Result<PathBuf, ApiError> {
    crate::http::project_dir(state, project).await
}

/// The working directory a chat's agent gets. A sync chat lives in its merge
/// worktree; the project checkout is never a fallback, or the assistant would
/// edit the writer's draft while `advance` verifies a different tree.
fn agent_cwd(project_dir: PathBuf, record: &SessionRecord) -> Result<PathBuf, ApiError> {
    if record.kind != RecordKind::Sync {
        return Ok(project_dir);
    }
    record
        .cwd
        .as_deref()
        .filter(|site| site.is_dir())
        .map(std::path::Path::to_path_buf)
        .ok_or_else(|| ApiError::conflict(crate::changes::sync_chat::UNEXPECTED))
}

fn known_provider(state: &AppState, id: &str) -> Result<bool, ApiError> {
    Ok(acp_argv_for(state, id)?.is_some())
}

/// ACP argv for `provider_id`: the test/env override first, then explicit
/// `agents.json` entries, then the managed runtime, then a system CLI. Claude
/// and Codex only fall back to `npx` when an override asks for it: an adapter
/// that is not installed leaves chat unready rather than running an unpinned
/// package.
pub(crate) fn acp_argv_for(
    state: &AppState,
    provider_id: &str,
) -> Result<Option<Vec<String>>, ApiError> {
    if let Some(argv) = providers::acp_argv(provider_id) {
        return Ok(Some(argv));
    }
    if let Some(acp) = state.resolver.acp(provider_id) {
        let unpinned_adapter = matches!(provider_id, "claude" | "codex")
            && acp.source == crate::assistant::runtime::AcpSource::System;
        if !unpinned_adapter {
            return Ok(Some(acp.argv));
        }
    }
    if crate::assistant::runtime::RuntimeId::from_provider(provider_id).is_some() {
        // A built-in provider with no managed copy and no explicit override is
        // not chat-ready; never silently run an unpinned npx adapter.
        return Ok(None);
    }
    Ok(providers::load(state.config.agents_config.as_deref())?
        .into_iter()
        .find(|p| p.id == provider_id)
        .map(|p| p.acp)
        .filter(|argv| !argv.is_empty()))
}

/// Whether an explicit `agents.json`/environment override supplies this
/// provider's ACP command.
pub(crate) fn has_explicit_acp(state: &AppState, provider_id: &str) -> bool {
    providers::acp_argv(provider_id).is_some()
        || matches!(
            state.resolver.acp(provider_id).map(|acp| acp.source),
            Some(crate::assistant::runtime::AcpSource::Env)
                | Some(crate::assistant::runtime::AcpSource::AgentsConfig)
        )
}

/// A plain reason for a missing ACP command, including the state of the
/// managed Claude/Codex adapter. `None` means an ACP command was found.
pub(crate) fn acp_unavailable_reason(state: &AppState, provider_id: &str) -> Option<String> {
    if acp_argv_for(state, provider_id).ok().flatten().is_some() {
        return None;
    }
    let name = providers::display_name(provider_id);
    let Some(runtime) = crate::assistant::runtime::RuntimeId::from_provider(provider_id) else {
        return Some(format!("Chat isn't set up for {name} yet."));
    };
    if has_explicit_acp(state, provider_id) {
        return Some(format!("Chat isn't set up for {name} yet."));
    }
    if !matches!(
        runtime,
        crate::assistant::runtime::RuntimeId::Claude | crate::assistant::runtime::RuntimeId::Codex
    ) {
        return Some(format!("Chat isn't set up for {name} yet."));
    }
    // The adapter runs on the managed Node and can drive either a managed or a
    // user-installed CLI, so a resolvable provider is enough to finish setup.
    if state.resolver.resolve(provider_id).is_err() {
        return Some(format!("Download {name} to finish setting up chat."));
    }
    Some(match state.runtimes.adapter_state(runtime) {
        crate::assistant::runtime::AdapterState::Installing => {
            format!("Getting chat with {name} ready…")
        }
        crate::assistant::runtime::AdapterState::Failed { message } => message,
        crate::assistant::runtime::AdapterState::Missing
            if state.runtimes.adapter_needs_node(runtime) =>
        {
            format!("Set up the site builder to finish chat with {name}.")
        }
        crate::assistant::runtime::AdapterState::Missing => {
            format!("Getting chat with {name} ready…")
        }
        crate::assistant::runtime::AdapterState::Ready { .. }
        | crate::assistant::runtime::AdapterState::NotNeeded => {
            format!("Chat with {name} is not ready yet.")
        }
    })
}

/// Spawn the chat's ACP process with `session/new` (not a terminal `AgentSession`).
pub(crate) async fn ensure_agent(
    state: &AppState,
    project: &str,
    chat: &str,
    cwd: &std::path::Path,
    record: &SessionRecord,
) -> Result<(), ApiError> {
    let git = crate::git::current_git_bin();
    start_agent(state, project, chat, cwd, record, &git).await
}

/// [`ensure_agent`] with the git orso runs read once by the caller.
async fn start_agent(
    state: &AppState,
    project: &str,
    chat: &str,
    cwd: &std::path::Path,
    record: &SessionRecord,
    git: &crate::git::GitBin,
) -> Result<(), ApiError> {
    // The assistant's git is managed git; while it downloads there is none to hand over.
    let real_git = real_git(git)?;
    let argv = acp_argv_for(state, &record.provider)?.ok_or_else(|| {
        let reason = acp_unavailable_reason(state, &record.provider)
            .unwrap_or_else(|| format!("Chat isn't set up for {} yet.", record.provider));
        ApiError::badreq(reason)
    })?;
    let env = agent_env_with(state, project, &real_git);
    let env: Vec<(&str, &str)> = env
        .iter()
        .map(|(key, value)| (key.as_str(), value.as_str()))
        .collect();
    state
        .chats
        .start(project, chat, cwd, &argv, &env)
        .await
        .map_err(chat_error)?;
    if let Some(model) = record.model.clone() {
        state
            .chats
            .set_model(project, chat, &model)
            .await
            .map_err(chat_error)?;
    }
    Ok(())
}

/// The agent-facing environment a chat process gets: `orso ctl` reaches the
/// daemon with the chat's hook token (added by [`ChatManager::start`]), the git
/// shim runs the git orso runs (`ORSO_REAL_GIT`: the managed git launcher on a
/// Mac), `PATH` puts the git shim, managed Node and the managed runtime bins
/// (managed git's launcher folder among them) before the login shell and daemon
/// paths, and the Claude/Codex adapters are pointed at the managed binaries.
///
/// While managed git downloads no chat starts ([`ensure_agent`]); the setup
/// check's probe, which runs no git, then gets the system git.
pub fn agent_env(state: &AppState, project: &str) -> Vec<(String, String)> {
    let real_git = real_git(&crate::git::current_git_bin())
        .unwrap_or_else(|_| crate::git_shim::resolve_system_git());
    agent_env_with(state, project, &real_git)
}

/// [`agent_env`] with the git the shim execs (`ORSO_REAL_GIT`) already chosen.
fn agent_env_with(
    state: &AppState,
    project: &str,
    real_git: &std::ffi::OsStr,
) -> Vec<(String, String)> {
    let mut env: Vec<(String, String)> = vec![
        (
            "ORSO_URL".into(),
            format!("http://127.0.0.1:{}", state.config.port),
        ),
        ("ORSO_PROJECT".into(), project.to_string()),
        (
            "ORSO_HOOK_EXE".into(),
            state.config.hook_exe_path().to_string_lossy().into_owned(),
        ),
        (
            "ORSO_REAL_GIT".into(),
            real_git.to_string_lossy().into_owned(),
        ),
    ];
    // Always set PATH, even when the git shim is unavailable: a Finder-launched
    // app otherwise has launchd's minimal PATH for chat subprocesses.
    let path = state.resolver.child_path(None);
    if !path.is_empty() {
        env.push(("PATH".into(), path.to_string_lossy().into_owned()));
    }
    for (provider, key) in [
        ("claude", "CLAUDE_CODE_EXECUTABLE"),
        ("codex", "CODEX_PATH"),
    ] {
        // Point the adapter at the CLI the user installed (or an older managed copy), so
        // chats run that unmodified binary and its own sign-in, not a bundled copy.
        if let Ok(resolved) = state.resolver.resolve(provider) {
            env.push((
                key.into(),
                resolved.executable.to_string_lossy().into_owned(),
            ));
        }
    }
    env
}

/// The git the shim execs for the assistant: the managed git launcher when orso runs its own
/// git, the system git otherwise (Linux), and `git_not_ready` while managed git downloads.
fn real_git(git: &crate::git::GitBin) -> Result<std::ffi::OsString, ApiError> {
    match git {
        crate::git::GitBin::Managed(launcher) => Ok(launcher.clone().into_os_string()),
        crate::git::GitBin::System => Ok(crate::git_shim::resolve_system_git()),
        crate::git::GitBin::NotReady => git.program().map(PathBuf::into_os_string),
    }
}

fn touch(state: &AppState, project: &str, chat: &str, title_from: Option<&str>) {
    let _ = history::update(&state_dir(state), project, chat, |record| {
        if record.title.is_none() {
            if let Some(text) = title_from.map(truncate_title).filter(|t| !t.is_empty()) {
                record.title = Some(text);
            }
        }
        record.updated_at = history::now_ms();
    });
}

#[derive(Deserialize)]
struct CreateBody {
    provider: String,
    #[serde(default)]
    model: Option<String>,
}

/// `GET /api/chat/{project}` → `{ chats: [{ id, provider, model, title, updatedAt, kind, sync, live, running }] }`.
pub async fn list_chats(
    State(state): State<AppState>,
    Path(project): Path<String>,
) -> Result<Json<Value>, ApiError> {
    project_cwd(&state, &project).await?;
    let records = history::list(&state_dir(&state), &project);
    let running = records
        .iter()
        .find(|record| state.chats.is_running(&project, &record.id))
        .map(|record| record.id.clone());
    let chats: Vec<Value> = records
        .iter()
        .map(|record| summary(&state, &project, record))
        .collect();
    Ok(Json(json!({ "chats": chats, "running": running })))
}

/// `POST /api/chat/{project}` `{ provider, model? }` → the new chat record.
pub async fn create_chat(
    State(state): State<AppState>,
    Path(project): Path<String>,
    body: Bytes,
) -> Result<(StatusCode, Json<Value>), ApiError> {
    project_cwd(&state, &project).await?;
    let req: CreateBody = parse_json(&body, "JSON body {provider, model?}")?;
    let provider = req.provider.trim();
    if !transcript::valid_chat_id(provider) {
        return Err(ApiError::badreq(format!("invalid provider: {provider}")));
    }
    if !known_provider(&state, provider)? {
        return Err(ApiError::badreq(format!("unknown provider: {provider}")));
    }
    let model = req
        .model
        .map(|m| m.trim().to_string())
        .filter(|m| !m.is_empty());
    let now = history::now_ms();
    let record = SessionRecord {
        id: random_token()[..16].to_string(),
        provider: provider.to_string(),
        model,
        agent_session_id: None,
        title: None,
        created_at: now,
        updated_at: now,
        kind: RecordKind::Chat,
        cwd: None,
        sync: None,
    };
    history::insert(&state_dir(&state), &project, record.clone())?;
    Ok((
        StatusCode::CREATED,
        Json(summary(&state, &project, &record)),
    ))
}

/// `GET /api/chat/{project}/{chat}` → `{ chunks, provider, model, running }`.
pub async fn get_chat(
    State(state): State<AppState>,
    Path((project, chat)): Path<(String, String)>,
) -> Result<Json<Value>, ApiError> {
    project_cwd(&state, &project).await?;
    require_chat_id(&chat)?;
    let record = require_record(&state, &project, &chat)?;
    Ok(Json(json!({
        "chunks": state.chats.history(&project, &chat),
        "provider": record.provider,
        "model": record.model,
        "running": state.chats.is_running(&project, &chat),
        "pendingPermissions": state.chats.pending_permissions(&project, &chat),
    })))
}

/// `DELETE /api/chat/{project}/{chat}` drops the record, the transcript, and the agent.
pub async fn delete_chat(
    State(state): State<AppState>,
    Path((project, chat)): Path<(String, String)>,
) -> Result<Json<Value>, ApiError> {
    project_cwd(&state, &project).await?;
    require_chat_id(&chat)?;
    // A running sync must not lose its record while its worktree is still on
    // disk: end it first so the normal ending cleans both up.
    let active_sync = history::get(&state_dir(&state), &project, &chat).is_some_and(|record| {
        record.kind == RecordKind::Sync
            && record
                .sync
                .as_ref()
                .is_some_and(|st| !st.phase.is_terminal())
    });
    if active_sync {
        crate::changes::sync_chat::end(
            &state,
            &project,
            &chat,
            SyncPhase::Ended,
            crate::changes::sync_chat::ENDED,
        )
        .await?;
    }
    if !history::remove(&state_dir(&state), &project, &chat)? {
        return Err(ApiError::enoent(format!("no such chat: {chat}")));
    }
    state.chats.forget(&project, &chat);
    if let Some(path) = transcript::path(&state_dir(&state), &project, &chat) {
        match tokio::fs::remove_file(&path).await {
            Ok(()) => {}
            Err(e) if e.kind() == std::io::ErrorKind::NotFound => {}
            Err(e) => {
                eprintln!("orso: cannot remove transcript {}: {e}", path.display());
            }
        }
    }
    Ok(Json(json!({ "deleted": chat })))
}

/// `POST /api/chat/{project}/{chat}/start` — 202 after a new handshake, 204 if already live.
pub async fn start_chat(
    State(state): State<AppState>,
    Path((project, chat)): Path<(String, String)>,
) -> Result<StatusCode, ApiError> {
    let project_dir = project_cwd(&state, &project).await?;
    require_chat_id(&chat)?;
    let record = require_record(&state, &project, &chat)?;
    if state.chats.is_live(&project, &chat) {
        return Ok(StatusCode::NO_CONTENT);
    }
    crate::http::checkpoints::require_change(&state, &project).await?;
    let cwd = agent_cwd(project_dir, &record)?;
    ensure_agent(&state, &project, &chat, &cwd, &record).await?;
    Ok(StatusCode::ACCEPTED)
}

#[derive(Deserialize)]
struct MessageBody {
    text: String,
}

/// `POST /api/chat/{project}/{chat}/message` `{ text }` — starts the agent when it is down.
pub async fn post_message(
    State(state): State<AppState>,
    Path((project, chat)): Path<(String, String)>,
    body: Bytes,
) -> Result<StatusCode, ApiError> {
    let project_dir = project_cwd(&state, &project).await?;
    require_chat_id(&chat)?;
    let req: MessageBody = parse_json(&body, "JSON body {text}")?;
    if req.text.trim().is_empty() {
        return Err(ApiError::badreq("text is required"));
    }
    let record = require_record(&state, &project, &chat)?;
    // `checking` covers verification and the build; a message must not race it
    // or land the draft twice, so the composer is locked for that phase only.
    if record.kind == RecordKind::Sync
        && record
            .sync
            .as_ref()
            .is_some_and(|st| st.phase == SyncPhase::Checking)
    {
        return Err(ApiError::conflict("Checking the site still works."));
    }
    crate::http::checkpoints::require_change(&state, &project).await?;
    if let Some(p) = state.projects.get(&project).await {
        state.chats.set_auto_approve(&project, p.auto_approve);
    }
    if !state.chats.is_live(&project, &chat) {
        // A resumed sync must keep editing its worktree, not the writer's draft.
        let cwd = agent_cwd(project_dir, &record)?;
        ensure_agent(&state, &project, &chat, &cwd, &record).await?;
    }
    state
        .chats
        .send_message(&project, &chat, &req.text)
        .await
        .map_err(chat_error)?;
    touch(&state, &project, &chat, Some(&req.text));
    if record.kind == RecordKind::Sync {
        crate::changes::sync_chat::watch_turn(&state, &project, &chat);
    }
    Ok(StatusCode::ACCEPTED)
}

/// `POST /api/chat/{project}/{chat}/stop` cancels the current turn.
pub async fn stop_chat(
    State(state): State<AppState>,
    Path((project, chat)): Path<(String, String)>,
) -> Result<StatusCode, ApiError> {
    project_cwd(&state, &project).await?;
    require_chat_id(&chat)?;
    require_record(&state, &project, &chat)?;
    state
        .chats
        .cancel(&project, &chat)
        .await
        .map_err(chat_error)?;
    Ok(StatusCode::NO_CONTENT)
}

#[derive(Deserialize)]
struct ApproveBody {
    #[serde(rename = "requestId")]
    request_id: String,
    allow: bool,
}

/// `POST /api/chat/{project}/{chat}/approve` `{ requestId, allow }`.
pub async fn approve_chat(
    State(state): State<AppState>,
    Path((project, chat)): Path<(String, String)>,
    body: Bytes,
) -> Result<StatusCode, ApiError> {
    project_cwd(&state, &project).await?;
    require_chat_id(&chat)?;
    require_record(&state, &project, &chat)?;
    let req: ApproveBody = parse_json(&body, "JSON body {requestId, allow}")?;
    state
        .chats
        .answer(&project, &chat, &req.request_id, req.allow)
        .await
        .map_err(chat_error)?;
    Ok(StatusCode::NO_CONTENT)
}

/// The transcript chunk for a turn-end checkpoint, or `None` when the turn
/// changed nothing (no commit, no block).
pub fn checkpoint_chunk(outcome: &crate::http::checkpoints::TurnOutcome) -> Option<UiChunk> {
    use crate::http::checkpoints::TurnOutcome;
    match outcome {
        TurnOutcome::Committed { checkpoint, files } => Some(UiChunk::Checkpoint {
            sha: Some(checkpoint.sha.clone()),
            summary: Some(checkpoint.summary.clone()),
            files: files.clone(),
            blocked: None,
        }),
        TurnOutcome::Blocked(reason) => Some(UiChunk::Checkpoint {
            sha: None,
            summary: None,
            files: Vec::new(),
            blocked: Some(reason.clone()),
        }),
        TurnOutcome::Unchanged => None,
    }
}

fn models_body(state: &AppState, project: &str, chat: &str) -> Value {
    match state.chats.models(project, chat) {
        Some(cfg) => json!({ "current": cfg.current, "options": cfg.options }),
        None => json!({ "current": null, "options": [] }),
    }
}

/// `GET /api/chat/{project}/{chat}/models` — empty when the agent is not live.
pub async fn list_models(
    State(state): State<AppState>,
    Path((project, chat)): Path<(String, String)>,
) -> Result<Json<Value>, ApiError> {
    project_cwd(&state, &project).await?;
    require_chat_id(&chat)?;
    require_record(&state, &project, &chat)?;
    Ok(Json(models_body(&state, &project, &chat)))
}

#[derive(Deserialize)]
struct ModelBody {
    #[serde(rename = "modelId")]
    model_id: String,
}

/// `POST /api/chat/{project}/{chat}/model` `{ modelId }`.
pub async fn set_model(
    State(state): State<AppState>,
    Path((project, chat)): Path<(String, String)>,
    body: Bytes,
) -> Result<Json<Value>, ApiError> {
    project_cwd(&state, &project).await?;
    require_chat_id(&chat)?;
    require_record(&state, &project, &chat)?;
    let req: ModelBody = parse_json(&body, "JSON body {modelId}")?;
    state
        .chats
        .set_model(&project, &chat, &req.model_id)
        .await
        .map_err(chat_error)?;
    let _ = history::update(&state_dir(&state), &project, &chat, |record| {
        record.model = Some(req.model_id.clone());
        record.updated_at = history::now_ms();
    });
    Ok(Json(models_body(&state, &project, &chat)))
}

struct StreamState {
    st: AppState,
    project: String,
    chat: String,
    replay: VecDeque<UiChunk>,
    rx: Option<broadcast::Receiver<WiredChunk>>,
    seen: usize,
}

/// Whether a chat with no live subscription is already final: its record is
/// gone, or it is a sync that reached a terminal phase. Such a stream must end
/// rather than poll forever; the final status chunk was broadcast before the
/// agent was forgotten. A `working`/`checking` sync (a restart, or an agent that
/// starts on the next message) is not final and keeps waiting.
fn stream_is_final(state: &AppState, project: &str, chat: &str) -> bool {
    match history::get(&state_dir(state), project, chat) {
        None => true,
        Some(record) => record
            .sync
            .as_ref()
            .is_some_and(|st| st.phase.is_terminal()),
    }
}

#[derive(Debug, Default, Deserialize)]
pub struct StreamQuery {
    /// Skip this many leading replay chunks (reconnect cursor). Omitted = 0.
    after: Option<usize>,
}

/// `GET /api/chat/{project}/{chat}/stream` — replay, then live chunks, until the client leaves.
pub async fn stream_chat(
    State(state): State<AppState>,
    Path((project, chat)): Path<(String, String)>,
    q: Result<Query<StreamQuery>, QueryRejection>,
) -> Result<Sse<impl Stream<Item = Result<Event, Infallible>>>, ApiError> {
    let after = crate::http::query_or_badreq(q)?.after.unwrap_or(0);
    project_cwd(&state, &project).await?;
    require_chat_id(&chat)?;
    require_record(&state, &project, &chat)?;
    let (full_replay, rx) = match state.chats.subscribe(&project, &chat) {
        Some(sub) => (sub.replay, Some(sub.rx)),
        None => (state.chats.history(&project, &chat), None),
    };
    let skip = after.min(full_replay.len());
    let replay: VecDeque<UiChunk> = full_replay.into_iter().skip(skip).collect();
    let stream_state = StreamState {
        st: state,
        project,
        chat,
        replay,
        rx,
        seen: skip,
    };
    let stream = futures_util::stream::unfold(stream_state, |mut state| async move {
        loop {
            if let Some(chunk) = state.replay.pop_front() {
                state.seen += 1;
                return Some((Ok(chunk_event(&chunk)), state));
            }
            match &mut state.rx {
                Some(rx) => match rx.recv().await {
                    Ok(wired) => {
                        state.seen += 1;
                        return Some((Ok(wired_chunk_event(&wired)), state));
                    }
                    // R9: a lagged subscriber has missed chunks. End the
                    // stream; the client reconnects and replays history.
                    Err(broadcast::error::RecvError::Lagged(_))
                    | Err(broadcast::error::RecvError::Closed) => return None,
                },
                None => {
                    // Nothing is live: wait for an agent to start, unless this
                    // chat can never produce another chunk.
                    if stream_is_final(&state.st, &state.project, &state.chat) {
                        return None;
                    }
                    // Register before re-checking so a Live publish between the
                    // checks cannot be missed.
                    let wake = state.st.chats.stream_notify(&state.project, &state.chat);
                    let notified = wake.notified();
                    if let Some(sub) = state.st.chats.subscribe(&state.project, &state.chat) {
                        state.replay = sub.replay.into_iter().skip(state.seen).collect();
                        state.rx = Some(sub.rx);
                        continue;
                    }
                    if stream_is_final(&state.st, &state.project, &state.chat) {
                        return None;
                    }
                    tokio::select! {
                        _ = notified => {}
                        // Safety: a missed notify must not hang the stream forever.
                        _ = tokio::time::sleep(Duration::from_secs(15)) => {}
                    }
                    if let Some(sub) = state.st.chats.subscribe(&state.project, &state.chat) {
                        state.replay = sub.replay.into_iter().skip(state.seen).collect();
                        state.rx = Some(sub.rx);
                    }
                }
            }
        }
    });
    Ok(Sse::new(stream).keep_alive(KeepAlive::default()))
}

/// `GET /api/chat/providers` → `{ providers: [{ id, command, acp }] }`.
pub async fn list_providers(State(state): State<AppState>) -> Result<Json<Value>, ApiError> {
    let providers = providers::load(state.config.agents_config.as_deref())?;
    Ok(Json(json!({ "providers": providers })))
}

/// `GET /api/chat/providers/{provider}/models` → `{ models: [{ id, name }] }`;
/// empty when the CLI cannot list them.
pub async fn list_provider_models(
    State(state): State<AppState>,
    Path(provider_id): Path<String>,
) -> Result<Json<Value>, ApiError> {
    let provider = providers::load(state.config.agents_config.as_deref())?
        .into_iter()
        .find(|p| p.id == provider_id)
        .ok_or_else(|| ApiError::badreq(format!("unknown provider: {provider_id}")))?;
    Ok(Json(json!({ "models": models::list(&provider).await })))
}

/// Largest file a chat accepts as an attachment.
pub const MAX_ATTACHMENT_BYTES: usize = 20 * 1024 * 1024;

/// What a chat may attach, with the extension each is saved under.
const ATTACHMENT_TYPES: &[(&str, &str)] = &[
    ("image/png", "png"),
    ("image/jpeg", "jpg"),
    ("image/gif", "gif"),
    ("image/webp", "webp"),
    ("application/pdf", "pdf"),
    ("text/plain", "txt"),
    ("text/markdown", "md"),
    ("text/csv", "csv"),
    ("application/json", "json"),
];

/// `POST /api/chat/{project}/attachments` with an image or document body → `{ path }`,
/// an absolute path the agent can read. Kept in the daemon's state dir so checkpoints
/// don't commit it.
pub async fn attach(
    State(state): State<AppState>,
    Path(project): Path<String>,
    headers: HeaderMap,
    body: Bytes,
) -> Result<Json<Value>, ApiError> {
    state
        .projects
        .get(&project)
        .await
        .ok_or_else(|| ApiError::enoent(format!("no such project: {project}")))?;
    let mime = headers
        .get(header::CONTENT_TYPE)
        .and_then(|v| v.to_str().ok())
        .unwrap_or("");
    let Some(&(_, ext)) = ATTACHMENT_TYPES.iter().find(|(m, _)| *m == mime) else {
        return Err(ApiError::badreq(format!(
            "unsupported attachment type: {mime:?}"
        )));
    };
    let dir = state_dir(&state).join(&project).join("attachments");
    tokio::fs::create_dir_all(&dir).await?;
    let path = dir.join(format!("{}.{ext}", &random_token()[..16]));
    tokio::fs::write(&path, &body).await?;
    Ok(Json(json!({ "path": path })))
}

/// `GET /api/chat/{project}/attachments/{name}` → the saved file, so the chat can show it.
/// Only names [`attach`] generates resolve, which keeps the lookup inside the attachments dir.
pub async fn attachment(
    State(state): State<AppState>,
    Path((project, name)): Path<(String, String)>,
) -> Result<Response, ApiError> {
    state
        .projects
        .get(&project)
        .await
        .ok_or_else(|| ApiError::enoent(format!("no such project: {project}")))?;
    let mime = name
        .split_once('.')
        .filter(|(stem, _)| stem.len() == 16 && stem.bytes().all(|b| b.is_ascii_hexdigit()))
        .and_then(|(_, ext)| ATTACHMENT_TYPES.iter().find(|(_, e)| *e == ext))
        .map(|(m, _)| *m)
        .ok_or_else(|| ApiError::badreq(format!("invalid attachment name: {name}")))?;
    let path = state_dir(&state)
        .join(&project)
        .join("attachments")
        .join(&name);
    let bytes = match tokio::fs::read(&path).await {
        Ok(b) => b,
        Err(e) if e.kind() == std::io::ErrorKind::NotFound => {
            return Err(ApiError::enoent(format!("no such attachment: {name}")))
        }
        Err(e) => return Err(e.into()),
    };
    Ok((
        [
            (header::CONTENT_TYPE, mime),
            (header::X_CONTENT_TYPE_OPTIONS, "nosniff"),
            (
                header::CACHE_CONTROL,
                "private, max-age=31536000, immutable",
            ),
        ],
        bytes,
    )
        .into_response())
}

#[cfg(test)]
mod tests {
    use std::collections::HashMap;

    use super::*;
    use crate::config::Config;
    use crate::git::{test_override, GitBin};

    fn state(root: &std::path::Path) -> AppState {
        AppState::with_scaffold_install(
            Config {
                projects_dir: root.join("projects"),
                ..Default::default()
            },
            false,
        )
    }

    /// F4.1: a chat runs the managed git through its launcher, not the first `git` on `PATH`.
    #[test]
    fn a_chats_real_git_is_the_managed_git_launcher() {
        let tmp = tempfile::tempdir().unwrap();
        let state = state(tmp.path());
        // The git is process-wide: a launcher that works keeps other tests' git running.
        let fake = crate::git::fake::FakeGit::new();
        let _git = test_override(GitBin::Managed(fake.launcher.clone()));

        let env: HashMap<String, String> = agent_env(&state, "site").into_iter().collect();

        assert_eq!(
            env.get("ORSO_REAL_GIT").map(PathBuf::from),
            Some(fake.launcher)
        );
    }

    /// F4.1, when a chat starts: the agent process itself gets the managed git launcher.
    #[tokio::test]
    async fn a_started_chat_runs_with_the_managed_git_launcher_as_its_real_git() {
        let tmp = tempfile::tempdir().unwrap();
        let state = state(tmp.path());
        let seen = tmp.path().join("real-git");
        let (cmd, args) = crate::chat::acp::fake_agent();
        // Write down the agent's ORSO_REAL_GIT, then become the fake agent.
        let argv = [
            vec![
                "/bin/sh".to_string(),
                "-c".to_string(),
                format!(
                    "printf %s \"$ORSO_REAL_GIT\" > '{}'; exec \"$0\" \"$@\"",
                    seen.display()
                ),
                cmd,
            ],
            args,
        ]
        .concat();
        crate::providers::set_test_acp_argv("fake-real-git", argv);
        let record: SessionRecord = serde_json::from_value(json!({
            "id": "chat-1",
            "provider": "fake-real-git",
            "createdAt": 0,
            "updatedAt": 0,
        }))
        .unwrap();
        let git = GitBin::Managed(PathBuf::from("/runtimes/git/2.56.1/orso-bin/git"));

        start_agent(&state, "site", "chat-1", tmp.path(), &record, &git)
            .await
            .unwrap();
        state.chats.shutdown().await;

        assert_eq!(
            std::fs::read_to_string(&seen).unwrap(),
            "/runtimes/git/2.56.1/orso-bin/git"
        );
    }

    /// F4.1: while managed git downloads there is no managed git to hand the assistant, so a
    /// chat doesn't start (rather than starting on the first `git` on `PATH`).
    #[tokio::test]
    async fn a_chat_does_not_start_while_managed_git_downloads() {
        let tmp = tempfile::tempdir().unwrap();
        let state = state(tmp.path());
        let (cmd, args) = crate::chat::acp::fake_agent();
        crate::providers::set_test_acp_argv("fake-git-wait", [vec![cmd], args].concat());
        let record: SessionRecord = serde_json::from_value(json!({
            "id": "chat-1",
            "provider": "fake-git-wait",
            "createdAt": 0,
            "updatedAt": 0,
        }))
        .unwrap();

        let result = start_agent(
            &state,
            "site",
            "chat-1",
            tmp.path(),
            &record,
            &GitBin::NotReady,
        )
        .await;

        assert_eq!(
            result.err().map(|error| error.code),
            Some(crate::error::ErrorCode::GitNotReady)
        );
        assert!(!state.chats.is_live("site", "chat-1"));
        state.chats.shutdown().await;
    }
}

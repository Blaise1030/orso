//! `POST /api/changes`, `GET /api/changes`, `GET /api/changes/active`,
//! `POST /api/changes/{branch}/switch`, `POST /api/changes/{branch}/share`,
//! `GET /api/changes/{branch}/status`, `GET /api/changes/live`, `GET /api/docs/branch-protection`,
//! `POST /api/changes/update`, `POST /api/changes/{branch}/cleanup`, `DELETE /api/changes/{branch}`,
//! `POST /api/changes/{branch}/ready`, `POST /api/changes/{branch}/draft`,
//! `POST /api/changes/{branch}/publish`.

use axum::body::Bytes;
use axum::extract::rejection::QueryRejection;
use axum::extract::{Path, Query, State};
use axum::http::{header, StatusCode};
use axum::response::IntoResponse;
use axum::Json;
use serde::Deserialize;
use serde_json::{json, Value};

use crate::changes::conflict_preview::{PreviewState, Source};
use crate::changes::conflicts::{self, Choice};
use crate::changes::sync_chat;
use crate::changes::{self, PrMerge};
use crate::chat::history::{self, SyncPhase};
use crate::error::ApiError;
use crate::github::{self, pr_body, pr_title, BranchProtection, DeployState, PrRef, PrState};
use crate::http::chat::state_dir;
use crate::http::{project_dir, query_or_badreq};
use crate::state::AppState;

/// Upper bound on each change's PR-state lookup in `GET /api/changes` (they run concurrently),
/// so a slow GitHub can't hold up the changes menu.
const PR_STATE_TIMEOUT: std::time::Duration = std::time::Duration::from_secs(4);

#[derive(Deserialize)]
struct CreateRequest {
    project: String,
    title: String,
    /// What the change is for; becomes the body of its GitHub page.
    #[serde(default)]
    description: Option<String>,
}

#[derive(Deserialize)]
struct SwitchRequest {
    project: String,
    /// Pick up a task PR whose branch is on GitHub only: fetch it first.
    #[serde(default)]
    remote: bool,
}

/// The task PRs the Tasks list offers as remote rows: any head branch but the project's default
/// branch `live`, once each.
fn pickable(pulls: Vec<github::TaskPull>, live: &str) -> Vec<github::TaskPull> {
    let mut seen = std::collections::HashSet::new();
    pulls
        .into_iter()
        .filter(|p| !changes::is_default_branch(&p.branch, live))
        .filter(|p| seen.insert(p.branch.clone()))
        .collect()
}

/// Open task PRs of a GitHub project, within [`PR_STATE_TIMEOUT`]. Errors when the project is
/// not on GitHub, nobody is signed in, or GitHub fails or is too slow.
async fn task_pulls(
    state: &AppState,
    project: &crate::projects::Project,
) -> Result<Vec<github::TaskPull>, ApiError> {
    let Some(repo) = project.repo.as_deref() else {
        return Err(ApiError::badreq("this project is not on GitHub"));
    };
    if state.github.token().await.is_none() {
        return Err(ApiError::badreq("sign in to GitHub to pick up a task"));
    }
    let labels = crate::settings::pr_labels(&project.dir);
    let live = changes::default_branch(&project.dir).await;
    match tokio::time::timeout(
        PR_STATE_TIMEOUT,
        state.github.open_task_pulls(repo, &labels, &live),
    )
    .await
    {
        Ok(pulls) => pulls.map(|pulls| pickable(pulls, &live)),
        Err(_) => Err(ApiError::github("GitHub didn't answer in time")),
    }
}

fn change_json(c: &changes::Change) -> Value {
    let mut v = json!({ "branch": c.branch, "title": c.title });
    if let Some(ts) = c.last_edited {
        v["lastEdited"] = json!(ts);
    }
    v
}

/// `POST /api/changes` `{ project, title, description? }` → `{ branch, title }` (201).
pub async fn create(
    State(state): State<AppState>,
    body: Bytes,
) -> Result<(StatusCode, Json<Value>), ApiError> {
    let req: CreateRequest = serde_json::from_slice(&body).map_err(|e| {
        ApiError::badreq(format!(
            "expected JSON body {{\"project\": string, \"title\": string}}: {e}"
        ))
    })?;
    let dir = project_dir(&state, &req.project).await?;
    save_edits(&state, &req.project, &dir, true).await?;
    let change = changes::create(&dir, &req.title).await?;
    if let Some(text) = req.description.as_deref() {
        changes::set_description(&dir, &change.branch, text).await?;
    }
    // Same as switch: a new change checks out a different tree; restart so preview matches.
    let _ = state.devservers.start(&req.project).await;
    Ok((StatusCode::CREATED, Json(change_json(&change))))
}

/// Checkpoint leftover edits onto the change they were made on, so moving to another change
/// doesn't stop on them. Edits on `main` are left alone when `carry_main` (a new change takes
/// them) and on GitHub projects (never committed to `main`). Not while an agent is live: it
/// may be mid-edit.
async fn save_edits(
    state: &AppState,
    project_id: &str,
    dir: &std::path::Path,
    carry_main: bool,
) -> Result<(), ApiError> {
    if state.chats.any_running(project_id) || !changes::is_dirty(dir).await? {
        return Ok(());
    }
    let on_change = changes::active(dir).await?.is_some();
    let local_only = state
        .projects
        .get(project_id)
        .await
        .is_some_and(|p| p.repo.is_none());
    if !on_change && (carry_main || !local_only) {
        return Ok(());
    }
    if let Some(cp) = crate::git::checkpoint(dir, "Saved edits").await? {
        state.events.emit(
            "checkpoint.created",
            json!({
                "projectId": project_id,
                "sha": cp.sha,
                "summary": cp.summary,
                "author": cp.author,
                "ts": cp.ts,
                "avatarUrl": cp.avatar_url,
            }),
        );
    }
    Ok(())
}

#[derive(Deserialize)]
pub struct ProjectQuery {
    project: String,
}

/// `GET /api/changes?project=` →
/// `{ changes: [{ branch, title, lastEdited, prState?, remote? }, ...], defaultBranch }`. `defaultBranch` is the project's live branch ([`changes::default_branch`]:
/// what the clone's `origin/HEAD` names, else `main`).
/// `prState` (draft/open/approved/merged/closed) is best effort: only for a GitHub project
/// while signed in, and left out when GitHub can't be reached. After the local tasks, a
/// `remote: true` row (draft or open) for each open task PR whose head branch (never the default)
/// isn't one of the local tasks; also best effort, within [`PR_STATE_TIMEOUT`]. When GitHub answers, a
/// picked-up non-`content/*` branch with no open task PR is unmarked and left out.
pub async fn list(
    State(state): State<AppState>,
    q: Result<Query<ProjectQuery>, QueryRejection>,
) -> Result<Json<Value>, ApiError> {
    let q = query_or_badreq(q)?;
    let project = state
        .projects
        .get(&q.project)
        .await
        .ok_or_else(|| ApiError::enoent(format!("no such project: {}", q.project)))?;
    let mut changes = changes::list(&project.dir).await?;
    let mut items: Vec<Value> = changes.iter().map(change_json).collect();
    if let Some(repo) = project.repo.as_deref() {
        if state.github.token().await.is_some() {
            let branches: Vec<String> = changes.iter().map(|c| c.branch.clone()).collect();
            let (mut states, pulls) = tokio::join!(
                state.github.pr_states(repo, &branches, PR_STATE_TIMEOUT),
                task_pulls(&state, &project),
            );
            // GitHub answered: a picked-up branch with no open task PR any more (closed, merged
            // or unlabelled) is no longer a task. Unanswered, every local task stays.
            if let Ok(pulls) = &pulls {
                let mut i = 0;
                while i < changes.len() {
                    let branch = &changes[i].branch;
                    let gone = !branch.starts_with(github::TASK_BRANCH_PREFIX)
                        && !pulls.iter().any(|p| &p.branch == branch);
                    if gone {
                        // Best effort (F1.8): the row goes either way; the next list
                        // tries the marker again.
                        if let Err(e) = changes::unmark_task(&project.dir, branch).await {
                            eprintln!("orso: cannot unmark task branch {branch}: {}", e.message);
                        }
                        changes.remove(i);
                        items.remove(i);
                        states.remove(i);
                    } else {
                        i += 1;
                    }
                }
            }
            for ((item, change), pr) in items.iter_mut().zip(&changes).zip(states) {
                // A PR for other commits belongs to an earlier change that had this name.
                if let Some(pr) = pr {
                    if changes::pr_matches(&project.dir, &change.branch, &pr.head_sha).await {
                        item["prState"] = json!(pr.state);
                    }
                }
            }
            // Best effort: without an answer the list is the local tasks alone. A task PR whose
            // branch is local but not a task (never picked up, or unmarked) is still offered.
            for pull in pulls.unwrap_or_default() {
                if changes.iter().any(|c| c.branch == pull.branch) {
                    continue;
                }
                items.push(json!({
                    "branch": pull.branch,
                    "title": pull.title,
                    "remote": true,
                    "prState": if pull.draft { "draft" } else { "open" },
                }));
            }
        }
    }
    let default_branch = changes::default_branch(&project.dir).await;
    Ok(Json(
        json!({ "changes": items, "defaultBranch": default_branch }),
    ))
}

/// `GET /api/changes/active?project=` → `{ branch, title }` or 404 when on `main`.
pub async fn active(
    State(state): State<AppState>,
    q: Result<Query<ProjectQuery>, QueryRejection>,
) -> Result<Json<Value>, ApiError> {
    let q = query_or_badreq(q)?;
    let dir = project_dir(&state, &q.project).await?;
    match changes::active(&dir).await? {
        Some(c) => Ok(Json(change_json(&c))),
        None => Err(ApiError::enoent("no active change")),
    }
}

/// `POST /api/changes/{branch}/switch` `{ project, remote? }` → `{ branch, title }`.
/// `branch` is percent-encoded when it contains `/` (e.g. `content%2Flaunch-week`).
/// With `remote: true` it picks up an open task PR's branch from GitHub (see [`pick_up`]).
pub async fn switch(
    State(state): State<AppState>,
    Path(branch): Path<String>,
    body: Bytes,
) -> Result<Json<Value>, ApiError> {
    let req: SwitchRequest = serde_json::from_slice(&body).map_err(|e| {
        ApiError::badreq(format!(
            "expected JSON body {{\"project\": string, \"remote\"?: bool}}: {e}"
        ))
    })?;
    if req.remote {
        return pick_up(state, req.project, branch).await;
    }
    let dir = project_dir(&state, &req.project).await?;
    save_edits(&state, &req.project, &dir, false).await?;
    let change = changes::switch(&dir, &branch).await?;
    // Checkout replaces files under a still-running Vite/Astro process; remounting the
    // iframe alone can keep serving the previous draft. Restart (no reinstall unless
    // deps are already stale). Switch already succeeded — a preview failure must not
    // report the draft switch as failed.
    let _ = state.devservers.start(&req.project).await;
    Ok(Json(change_json(&change)))
}

/// The remote half of `switch`: `branch` must be a valid name and the head of an open task PR
/// in the project's repo. Anything else, including GitHub failing, timing out or nobody being
/// signed in, is refused with 400 before any save or git call. Then fetch it, check it out
/// (clean tree required) and give it the PR's title.
async fn pick_up(
    state: AppState,
    project_id: String,
    branch: String,
) -> Result<Json<Value>, ApiError> {
    let project = state
        .projects
        .get(&project_id)
        .await
        .ok_or_else(|| ApiError::enoent(format!("no such project: {project_id}")))?;
    let live = changes::default_branch(&project.dir).await;
    let parsed = crate::domain::ChangeBranch::parse(branch.as_str());
    if parsed.is_err() || parsed.is_ok_and(|b| b.is_default(&live)) {
        return Err(ApiError::badreq(format!("not a task branch: {branch}")));
    }
    let pulls = task_pulls(&state, &project).await.map_err(|e| {
        ApiError::badreq(format!(
            "Couldn't check that {branch} is an open task: {}",
            e.message
        ))
    })?;
    let Some(pull) = pulls.into_iter().find(|p| p.branch == branch) else {
        return Err(ApiError::badreq(format!(
            "{branch} is not the branch of an open task pull request"
        )));
    };
    let dir = project.dir.clone();
    // A new branch, or a local one becoming a task now, is titled after its PR.
    let retitle = !changes::has_local_branch(&dir, &branch).await
        || !changes::is_task_branch(&dir, &branch).await;
    save_edits(&state, &project_id, &dir, false).await?;
    let env = state.github.git_env().await?;
    let mut change = changes::pick_up(&dir, &branch, &env).await?;
    if retitle {
        changes::set_title(&dir, &branch, &pull.title).await?;
        change = changes::get(&dir, &branch).await?;
    }
    let _ = state.devservers.start(&project_id).await;
    Ok(Json(change_json(&change)))
}

/// `POST /api/changes/leave` `{ project }` → `{ branch }`: the default branch (`main` unless the
/// clone's `origin/HEAD` names another). Checks it out and keeps every local change branch.
pub async fn leave(State(state): State<AppState>, body: Bytes) -> Result<Json<Value>, ApiError> {
    let req: SwitchRequest = serde_json::from_slice(&body).map_err(|e| {
        ApiError::badreq(format!("expected JSON body {{\"project\": string}}: {e}"))
    })?;
    let dir = project_dir(&state, &req.project).await?;
    save_edits(&state, &req.project, &dir, false).await?;
    changes::leave_to_main(&dir).await?;
    let _ = state.devservers.start(&req.project).await;
    Ok(Json(
        json!({ "branch": changes::default_branch(&dir).await }),
    ))
}

#[derive(Deserialize)]
struct ShareRequest {
    project: String,
}

/// Where the daemon serves `docs/branch-protection.md` (bundled into the binary).
pub const PROTECTION_DOCS_PATH: &str = "/api/docs/branch-protection";

/// `GET /api/docs/branch-protection` → the branch protection guide as plain text.
pub async fn branch_protection_doc() -> impl IntoResponse {
    (
        [(header::CONTENT_TYPE, "text/plain; charset=utf-8")],
        include_str!("../../docs/branch-protection.md"),
    )
}

/// The "protect main" hint for a share response: `{ settingsUrl, docsUrl }` only when
/// `main` is known to be unprotected and the hint is not dismissed for `project`, else null.
/// The dismissal is read now (not from a snapshot taken before the push); once dismissed,
/// GitHub is not asked at all.
async fn protection_hint_for(state: &AppState, project: &str, repo: &str, live: &str) -> Value {
    if state.projects.protection_hint_dismissed(project).await {
        return Value::Null;
    }
    match state.github.main_protection(repo, live).await {
        BranchProtection::Unprotected => json!({
            "settingsUrl": state.github.branch_settings_url(repo),
            "docsUrl": PROTECTION_DOCS_PATH,
        }),
        BranchProtection::Protected | BranchProtection::Unknown => Value::Null,
    }
}

/// `POST /api/changes/{branch}/share` `{ project }` → `{ branch, title, prUrl, protectionHint }`.
/// Pushes the branch and opens (or reuses) a draft PR titled after the change.
/// `protectionHint` is `{ settingsUrl, docsUrl }` when `main` is unprotected (see
/// `docs/branch-protection.md`), else null.
pub async fn share(
    State(state): State<AppState>,
    Path(branch): Path<String>,
    body: Bytes,
) -> Result<Json<Value>, ApiError> {
    let req: ShareRequest = serde_json::from_slice(&body).map_err(|e| {
        ApiError::badreq(format!("expected JSON body {{\"project\": string}}: {e}"))
    })?;
    let project = state
        .projects
        .get(&req.project)
        .await
        .ok_or_else(|| ApiError::enoent(format!("no such project: {}", req.project)))?;
    let repo = project.repo.clone().ok_or_else(|| {
        ApiError::badreq("this project has no GitHub remote — open a repository first")
    })?;
    let change = changes::get(&project.dir, &branch).await?;
    if let Some(conflict) = push_after_combining(&state, &project, &branch).await? {
        return Ok(Json(json!({
            "branch": change.branch,
            "title": change.title,
            "prUrl": null,
            "conflict": { "branch": branch, "sessionId": conflict.id },
        })));
    }
    let live = changes::default_branch(&project.dir).await;
    let pr = match state.github.find_pr(&repo, &branch).await? {
        Some(existing) => existing,
        None => {
            let title = pr_title(&change.title);
            let description = changes::description(&project.dir, &branch).await;
            let body = pr_body(&change.title, description.as_deref());
            let labels = crate::settings::pr_labels(&project.dir);
            state
                .github
                .create_draft_pr(&repo, &branch, &live, &title, &body, &labels)
                .await?
        }
    };

    let hint = protection_hint_for(&state, &req.project, &repo, &live).await;

    Ok(Json(json!({
        "branch": change.branch,
        "title": change.title,
        "prUrl": pr.html_url,
        "protectionHint": hint,
    })))
}

#[derive(Deserialize)]
struct UpdateRequest {
    project: String,
}

/// `POST /api/changes/update` `{ project }` →
/// `{ mainUpdated, mainDiverged, updated: [{ branch, title }], conflicts: [{ branch, title }] }`.
/// Get latest: pull `main`, merge it into every open change; conflicting changes are left as-is.
/// While that project's agent is running a turn the checkout is left alone (`skipped`) — git must
/// not rewrite files under the CLI — and caught up by [`finish_pending_update`] once it is idle.
pub async fn update(State(state): State<AppState>, body: Bytes) -> Result<Json<Value>, ApiError> {
    let req: UpdateRequest = serde_json::from_slice(&body).map_err(|e| {
        ApiError::badreq(format!("expected JSON body {{\"project\": string}}: {e}"))
    })?;
    let leave_checkout = state.chats.any_running(&req.project);
    Ok(Json(
        run_update(&state, &req.project, leave_checkout).await?,
    ))
}

/// Finish a Get latest that skipped the checked-out change, now that nothing is editing it
/// (turn end). Emits `changes.updated` with the result or the error.
pub async fn finish_pending_update(state: AppState, project_id: String) {
    let pending = state.pending_latest.lock().unwrap().remove(&project_id);
    if !pending {
        return;
    }
    let payload = match run_update(&state, &project_id, false).await {
        Ok(result) => json!({ "projectId": project_id, "result": result }),
        Err(e) => json!({ "projectId": project_id, "error": e.message }),
    };
    state.events.emit("changes.updated", payload);
}

async fn run_update(
    state: &AppState,
    project_id: &str,
    leave_checkout: bool,
) -> Result<Value, ApiError> {
    let project = state
        .projects
        .get(project_id)
        .await
        .ok_or_else(|| ApiError::enoent(format!("no such project: {project_id}")))?;
    if !leave_checkout {
        save_edits(state, project_id, &project.dir, false).await?;
    }
    let _update_guard = state.conflict_updates.lock().await;
    if !state.conflicts.list(project_id).await.is_empty() {
        return Err(ApiError::conflict(
            "Finish or abandon the open conflict before running Get latest again",
        ));
    }
    // GitHub projects fetch with the signed-in user's credentials (private repos).
    let env = if project.repo.is_some() {
        state.github.git_env().await?
    } else {
        Vec::new()
    };
    let result = if leave_checkout {
        changes::get_latest_leaving_checkout(&project.dir, &env).await?
    } else {
        changes::get_latest(&project.dir, &env).await?
    };
    {
        let mut pending = state.pending_latest.lock().unwrap();
        if result.skipped.is_some() {
            pending.insert(project_id.to_string());
        } else {
            pending.remove(project_id);
        }
    }
    let mut value = serde_json::to_value(&result).map_err(|e| ApiError::io(e.to_string()))?;
    let live = changes::default_branch(&project.dir).await;
    let incoming_ref = if result.main_diverged {
        format!("refs/remotes/origin/{live}")
    } else {
        format!("refs/heads/{live}")
    };
    let incoming = conflicts::text(&project.dir, &["rev-parse", "--verify", &incoming_ref]).await?;
    let mut sessions = serde_json::Map::new();
    let mut errors = serde_json::Map::new();
    for change in &result.conflicts {
        match state
            .conflicts
            .start(&project.dir, project_id, &change.branch, &incoming)
            .await
        {
            Ok(session) => {
                sessions.insert(change.branch.clone(), json!(session.id));
            }
            Err(error) => {
                errors.insert(change.branch.clone(), json!(error.to_string()));
            }
        }
    }
    value["conflictSessions"] = Value::Object(sessions);
    value["conflictErrors"] = Value::Object(errors);
    Ok(value)
}

async fn project_session(
    state: &AppState,
    project: &str,
    id: &str,
) -> Result<changes::conflict_sessions::ConflictSession, ApiError> {
    let session = state.conflicts.get(id).await?;
    let dir = project_dir(state, project).await?;
    if session.project_id != project || session.dir != dir {
        return Err(ApiError::enoent("conflict session not found"));
    }
    Ok(session)
}

/// Active conflict sessions survive page reloads while the daemon is running.
pub async fn list_conflicts(
    State(state): State<AppState>,
    q: Result<Query<ProjectQuery>, QueryRejection>,
) -> Result<Json<Value>, ApiError> {
    let q = query_or_badreq(q)?;
    project_dir(&state, &q.project).await?;
    Ok(Json(
        json!({ "sessions": state.conflicts.list(&q.project).await }),
    ))
}

pub async fn get_conflict(
    State(state): State<AppState>,
    Path(id): Path<String>,
    q: Result<Query<ProjectQuery>, QueryRejection>,
) -> Result<Json<Value>, ApiError> {
    let q = query_or_badreq(q)?;
    let session = project_session(&state, &q.project, &id).await?;
    let mut value = serde_json::to_value(&session).map_err(|e| ApiError::io(e.to_string()))?;
    let mut files = Vec::new();
    for file in &session.files {
        let patch = conflicts::text(
            &session.dir,
            &[
                "diff",
                "--no-ext-diff",
                &session.tip,
                &session.incoming,
                "--",
                &file.path,
            ],
        )
        .await?;
        let mut f = serde_json::to_value(file).map_err(|e| ApiError::io(e.to_string()))?;
        f["patch"] = json!(patch);
        files.push(f);
    }
    value["files"] = json!(files);
    value["candidate"] = serde_json::to_value(
        conflicts::candidate_tree(
            &session.dir,
            &session.merged_tree,
            &session.files,
            &session.choices,
        )
        .await?,
    )
    .map_err(|e| ApiError::io(e.to_string()))?;
    Ok(Json(value))
}

pub async fn conflict_previews(
    State(state): State<AppState>,
    Path(id): Path<String>,
    q: Result<Query<ProjectQuery>, QueryRejection>,
) -> Result<Json<Value>, ApiError> {
    let q = query_or_badreq(q)?;
    let session = project_session(&state, &q.project, &id).await?;
    let candidate = conflicts::candidate_tree(
        &session.dir,
        &session.merged_tree,
        &session.files,
        &session.choices,
    )
    .await?;
    let yours = state
        .conflict_previews
        .prepare(&session.dir, &id, Source::Yours, &session.tip)
        .await;
    let latest = state
        .conflict_previews
        .prepare(&session.dir, &id, Source::Latest, &session.incoming)
        .await;
    let result = if candidate.complete {
        let commit = conflicts::preview_commit(&session.dir, &candidate.tree, &session.tip).await?;
        state
            .conflict_previews
            .prepare(&session.dir, &id, Source::Result, &commit)
            .await
    } else {
        state
            .conflict_previews
            .remove_source(&id, Source::Result)
            .await;
        PreviewState::Unavailable {
            reason: "Choose a version for every part to see the result".into(),
        }
    };
    Ok(Json(
        json!({ "yours": yours, "latest": latest, "result": result }),
    ))
}

#[derive(Deserialize)]
pub struct PreviewPageQuery {
    project: String,
    source: String,
    path: String,
}

/// `GET /api/changes/conflicts/{id}/previews/page?project=&source=&path=` → `{ found }`: whether
/// a built side has that page. The app frames sides cross-origin and without scripts, so it
/// cannot tell a page from the origin's "missing" page itself.
pub async fn conflict_preview_page(
    State(state): State<AppState>,
    Path(id): Path<String>,
    q: Result<Query<PreviewPageQuery>, QueryRejection>,
) -> Result<Json<Value>, ApiError> {
    let q = query_or_badreq(q)?;
    project_session(&state, &q.project, &id).await?;
    let source = Source::parse(&q.source).ok_or_else(|| ApiError::badreq("unknown source"))?;
    let found = state.conflict_previews.has_page(&id, source, &q.path).await;
    Ok(Json(json!({ "found": found })))
}

#[derive(Deserialize)]
struct ChoiceRequest {
    project: String,
    path: String,
    choice: Choice,
}

pub async fn choose_conflict(
    State(state): State<AppState>,
    Path(id): Path<String>,
    body: Bytes,
) -> Result<Json<conflicts::Candidate>, ApiError> {
    let req: ChoiceRequest = serde_json::from_slice(&body)
        .map_err(|e| ApiError::badreq(format!("invalid conflict choice: {e}")))?;
    project_session(&state, &req.project, &id).await?;
    not_combining(&state, &id).await?;
    let candidate = state.conflicts.choose(&id, &req.path, req.choice).await?;
    state
        .conflict_previews
        .remove_source(&id, Source::Result)
        .await;
    Ok(Json(candidate))
}

pub async fn finish_conflict(
    State(state): State<AppState>,
    Path(id): Path<String>,
    body: Bytes,
) -> Result<Json<Value>, ApiError> {
    let req: UpdateRequest = serde_json::from_slice(&body)
        .map_err(|e| ApiError::badreq(format!("invalid project: {e}")))?;
    project_session(&state, &req.project, &id).await?;
    not_combining(&state, &id).await?;
    let identity = state.github.identity().await;
    let commit = state
        .conflicts
        .finish_validated(&id, &identity, &state.conflict_previews)
        .await?;
    state.conflict_previews.remove_session(&id).await;
    Ok(Json(json!({ "commit": commit })))
}

/// Manual choices, finishing and abandoning would race the live combine on the
/// same session.
async fn not_combining(state: &AppState, id: &str) -> Result<(), ApiError> {
    if sync_chat::active_for_session(state, id).is_some() {
        return Err(ApiError::conflict("Combining is in progress."));
    }
    Ok(())
}

#[derive(Deserialize)]
struct SyncRequest {
    project: String,
    provider: String,
}

/// `POST /api/changes/conflicts/{id}/sync` `{ project, provider }` → `{ chatId }`.
/// Opens the chat that combines this change with the latest site.
pub async fn start_sync(
    State(state): State<AppState>,
    Path(id): Path<String>,
    body: Bytes,
) -> Result<Json<Value>, ApiError> {
    let req: SyncRequest = serde_json::from_slice(&body).map_err(|e| {
        ApiError::badreq(format!(
            "expected JSON body {{\"project\": string, \"provider\": string}}: {e}"
        ))
    })?;
    let chat = sync_chat::start(&state, &req.project, &id, &req.provider).await?;
    Ok(Json(json!({ "chatId": chat })))
}

#[derive(Deserialize)]
struct EndSyncRequest {
    project: String,
}

/// `POST /api/changes/conflicts/{id}/sync/{chat}/end` `{ project }` → 204.
/// Only the project owning the chat may end it, and only for the session it
/// records; a chat id from another project or session is not found.
pub async fn end_sync(
    State(state): State<AppState>,
    Path((id, chat)): Path<(String, String)>,
    body: Bytes,
) -> Result<StatusCode, ApiError> {
    let req: EndSyncRequest = serde_json::from_slice(&body).map_err(|e| {
        ApiError::badreq(format!("expected JSON body {{\"project\": string}}: {e}"))
    })?;
    project_dir(&state, &req.project).await?;
    let owned = history::get(&state_dir(&state), &req.project, &chat).is_some_and(|record| {
        record
            .sync
            .as_ref()
            .is_some_and(|st| st.conflict_session_id == id)
    });
    if !owned {
        return Err(ApiError::enoent("no sync in progress"));
    }
    sync_chat::end(
        &state,
        &req.project,
        &chat,
        SyncPhase::Ended,
        sync_chat::ENDED,
    )
    .await?;
    Ok(StatusCode::NO_CONTENT)
}

/// `GET /api/changes/conflicts/{id}/sync?project=` → `{ chatId, phase }` for the
/// live sync of this session. 404 when this project has none; another project's
/// live sync is never disclosed.
pub async fn sync_status(
    State(state): State<AppState>,
    Path(id): Path<String>,
    q: Result<Query<ProjectQuery>, QueryRejection>,
) -> Result<Json<Value>, ApiError> {
    let q = query_or_badreq(q)?;
    project_dir(&state, &q.project).await?;
    let record = sync_chat::active_for_session(&state, &id)
        .filter(|record| history::get(&state_dir(&state), &q.project, &record.id).is_some())
        .ok_or_else(|| ApiError::enoent("no sync in progress"))?;
    let phase = record
        .sync
        .as_ref()
        .map(|st| st.phase)
        .ok_or_else(|| ApiError::enoent("no sync in progress"))?;
    let phase = serde_json::to_value(phase).map_err(|e| ApiError::io(e.to_string()))?;
    Ok(Json(json!({ "chatId": record.id, "phase": phase })))
}

pub async fn abandon_conflict(
    State(state): State<AppState>,
    Path(id): Path<String>,
    body: Bytes,
) -> Result<Json<Value>, ApiError> {
    let req: UpdateRequest = serde_json::from_slice(&body)
        .map_err(|e| ApiError::badreq(format!("invalid project: {e}")))?;
    project_session(&state, &req.project, &id).await?;
    not_combining(&state, &id).await?;
    state.conflicts.abandon(&id).await?;
    state.conflict_previews.remove_session(&id).await;
    Ok(Json(json!({ "abandoned": true })))
}

/// `POST /api/changes/{branch}/cleanup` `{ project }` → `{ branch, mainUpdated }`, `branch`
/// being the default branch (`main` unless the clone's `origin/HEAD` names another).
/// Deletes a merged change's local branch and returns to an up-to-date `main`. Merged means
/// its merged PR's head is the branch tip, or `main` already contains the branch's commits.
/// `mainUpdated` is false when GitHub couldn't be reached to update `main`.
pub async fn cleanup(
    State(state): State<AppState>,
    Path(branch): Path<String>,
    body: Bytes,
) -> Result<Json<Value>, ApiError> {
    let req: SwitchRequest = serde_json::from_slice(&body).map_err(|e| {
        ApiError::badreq(format!("expected JSON body {{\"project\": string}}: {e}"))
    })?;
    let project = state
        .projects
        .get(&req.project)
        .await
        .ok_or_else(|| ApiError::enoent(format!("no such project: {}", req.project)))?;
    // Fail fast on what git can tell before asking GitHub.
    changes::check_cleanup(&project.dir, &branch).await?;
    // Ask GitHub with either sign-in (the GitHub CLI too): after a squash merge, `main` never
    // contains the branch tip, so only the merged pull request proves the change is published.
    let signed_in = project.repo.is_some() && state.github.status().await.user.is_some();
    let (pr, env) = match project.repo.as_deref() {
        Some(repo) if signed_in => {
            let pr =
                match tokio::time::timeout(PR_STATE_TIMEOUT, state.github.pr_ref(repo, &branch))
                    .await
                {
                    Ok(Ok(Some(PrRef {
                        state: PrState::Merged,
                        head_sha,
                    }))) => PrMerge::Merged { head_sha },
                    Ok(Ok(_)) => PrMerge::NotMerged,
                    Ok(Err(e)) => PrMerge::Unknown(e),
                    Err(_) => PrMerge::Unknown(ApiError::github(
                        "GitHub didn't answer in time to confirm the merge — try again",
                    )),
                };
            (pr, state.github.git_env().await.unwrap_or_default())
        }
        Some(_) => (
            PrMerge::NotMerged,
            state.github.git_env().await.unwrap_or_default(),
        ),
        None => (PrMerge::NotMerged, Vec::new()),
    };
    let done = changes::cleanup(&project.dir, &branch, pr, &env).await?;
    // Cleanup checks out main; same Vite-stale problem as switch.
    let _ = state.devservers.start(&req.project).await;
    Ok(Json(json!({
        "branch": changes::default_branch(&project.dir).await,
        "mainUpdated": done.main_updated,
    })))
}

/// `DELETE /api/changes/{branch}?project=` → `{ branch, closedPr }`: give up on a change.
/// Closes its open pull request and deletes its branch on GitHub, then deletes the local
/// branch (moving to `main` first when it is checked out). `branch` is the checked-out branch
/// afterwards; `closedPr` the number of the pull request closed, if any.
///
/// GitHub goes first so a refusal there (no permission, signed out) leaves the change intact
/// rather than half deleted. A change that was never pushed needs no GitHub at all.
pub async fn discard(
    State(state): State<AppState>,
    Path(branch): Path<String>,
    q: Result<Query<ProjectQuery>, QueryRejection>,
) -> Result<Json<Value>, ApiError> {
    let q = query_or_badreq(q)?;
    let project = state
        .projects
        .get(&q.project)
        .await
        .ok_or_else(|| ApiError::enoent(format!("no such project: {}", q.project)))?;
    changes::check_discard(&project.dir, &branch).await?;
    let checked_out = changes::is_checked_out(&project.dir, &branch).await?;
    if checked_out && state.chats.any_running(&q.project) {
        return Err(ApiError::conflict(
            "The assistant is working on this change — stop it before deleting the change",
        ));
    }

    let mut closed_pr = None;
    if let Some(repo) = project.repo.as_deref() {
        let signed_in = state.github.status().await.user.is_some();
        if signed_in {
            closed_pr = state.github.close_pr(repo, &branch).await?;
        }
        if signed_in || changes::was_pushed(&project.dir, &branch).await {
            let env = state.github.git_env().await.unwrap_or_default();
            changes::delete_remote(&project.dir, &branch, &env).await?;
        }
    }

    if checked_out {
        // Leftover edits go down with the change rather than blocking the move to `main`.
        save_edits(&state, &q.project, &project.dir, false).await?;
    }
    let left = changes::discard(&project.dir, &branch).await?;
    if left {
        let _ = state.devservers.start(&q.project).await;
    }
    let active = if left {
        None
    } else {
        changes::active(&project.dir).await?
    };
    let now = match active {
        Some(c) => c.branch,
        None => changes::default_branch(&project.dir).await,
    };
    Ok(Json(json!({ "branch": now, "closedPr": closed_pr })))
}

/// `GET /api/changes/{branch}/edits?project=` → `{ hasEdits }`: whether the change differs
/// from `main` at all. Local only (no GitHub call), so the app can ask after every save; a
/// change without edits has nothing GitHub would open a pull request for.
pub async fn edits(
    State(state): State<AppState>,
    Path(branch): Path<String>,
    q: Result<Query<ProjectQuery>, QueryRejection>,
) -> Result<Json<Value>, ApiError> {
    let q = query_or_badreq(q)?;
    let project = state
        .projects
        .get(&q.project)
        .await
        .ok_or_else(|| ApiError::enoent(format!("no such project: {}", q.project)))?;
    // Only this project's own changes.
    changes::get(&project.dir, &branch).await?;
    let has_edits = changes::has_edits(&project.dir, &branch).await;
    Ok(Json(json!({ "hasEdits": has_edits })))
}

/// `GET /api/branch-diff?project=` → `{ base, branch, diff }`: what the checked-out branch
/// changes against `origin/<default>` (or `<default>`; `main` unless the clone's `origin/HEAD`
/// names another), including uncommitted and new files.
pub async fn branch_diff(
    State(state): State<AppState>,
    q: Result<Query<ProjectQuery>, QueryRejection>,
) -> Result<Json<crate::git::BranchDiff>, ApiError> {
    let q = query_or_badreq(q)?;
    let dir = project_dir(&state, &q.project).await?;
    Ok(Json(crate::git::branch_diff(&dir).await?))
}

/// `GET /api/changes/{branch}/status?project=` → `{ pr: { number, url, state, checks,
/// previewUrl } | null }`. `null` when the project has no GitHub remote or the branch no PR.
pub async fn status(
    State(state): State<AppState>,
    Path(branch): Path<String>,
    q: Result<Query<ProjectQuery>, QueryRejection>,
) -> Result<Json<Value>, ApiError> {
    let q = query_or_badreq(q)?;
    let project = state
        .projects
        .get(&q.project)
        .await
        .ok_or_else(|| ApiError::enoent(format!("no such project: {}", q.project)))?;
    let Some(repo) = project.repo else {
        return Ok(Json(json!({ "pr": null })));
    };
    let mut pr = state.github.pr_status(&repo, &branch).await?;
    if let Some(pr) = pr.as_mut() {
        pr.up_to_date = changes::tip_is(&project.dir, &branch, &pr.head_sha).await;
    }
    // A PR for other commits belongs to an earlier change that had this name.
    let pr = match pr {
        Some(pr) if changes::pr_matches(&project.dir, &branch, &pr.head_sha).await => Some(pr),
        _ => None,
    };
    Ok(Json(json!({ "pr": pr })))
}

/// Query of `GET /api/projects/{id}/deploy`.
#[derive(Deserialize)]
pub struct DeployQuery {
    /// The commit the publish merged; the deploy that ships it runs on this.
    pub sha: String,
}

/// `GET /api/projects/{id}/deploy?sha=` → `{ state }`. Whether the deploy of `sha` has
/// shipped: `building`, `live`, `failed`, or `unknown`. `unknown` for a project without a
/// GitHub repo, and never an error for a GitHub that can't be read — a publish must not look
/// failed because its deploy status couldn't be checked.
pub async fn deploy(
    State(state): State<AppState>,
    Path(id): Path<String>,
    q: Result<Query<DeployQuery>, QueryRejection>,
) -> Result<Json<Value>, ApiError> {
    let q = query_or_badreq(q)?;
    if !is_full_sha(&q.sha) {
        return Err(ApiError::badreq("expected a full commit sha"));
    }
    let project = state
        .projects
        .get(&id)
        .await
        .ok_or_else(|| ApiError::enoent(format!("no such project: {id}")))?;
    let deployed = match project.repo {
        Some(repo) => state.github.deploy_state(&repo, &q.sha).await,
        None => DeployState::Unknown,
    };
    Ok(Json(json!({ "state": deployed })))
}

/// `GET /api/projects/{id}/deploy-url?sha=` → `{ url, state }`: where the newest successful
/// GitHub deployment of `sha` lives (a published checkpoint's site, or a pushed commit's
/// preview), and the deploy's state. With a `url` the state is `live`; without one it is the
/// state of the deploy running on `sha` (`building`, `failed`, or `unknown` when there is none
/// or GitHub can't say), so a change published before its site deployed shows as building
/// rather than as having no site. Never an error: the link is a convenience.
pub async fn deploy_url(
    State(state): State<AppState>,
    Path(id): Path<String>,
    q: Result<Query<DeployQuery>, QueryRejection>,
) -> Result<Json<Value>, ApiError> {
    let q = query_or_badreq(q)?;
    if !is_full_sha(&q.sha) {
        return Err(ApiError::badreq("expected a full commit sha"));
    }
    let project = state
        .projects
        .get(&id)
        .await
        .ok_or_else(|| ApiError::enoent(format!("no such project: {id}")))?;
    let Some(repo) = project.repo else {
        return Ok(Json(json!({ "url": null, "state": DeployState::Unknown })));
    };
    let url = state.github.preview_url(&repo, &q.sha).await.ok().flatten();
    let deployed = if url.is_some() {
        DeployState::Live
    } else {
        state.github.deploy_state(&repo, &q.sha).await
    };
    Ok(Json(json!({ "url": url, "state": deployed })))
}

/// GitHub commit shas are 40 hex characters; anything else can't name a deploy.
fn is_full_sha(sha: &str) -> bool {
    sha.len() == 40 && sha.bytes().all(|b| b.is_ascii_hexdigit())
}

/// `GET /api/changes/live?project=` → `{ url }`. Successful deployment of GitHub's `main`
/// tip, or `null` when the project has no GitHub remote / no production deployment yet.
/// Failures from GitHub become `null` so the header link simply stays hidden.
pub async fn live(
    State(state): State<AppState>,
    q: Result<Query<ProjectQuery>, QueryRejection>,
) -> Result<Json<Value>, ApiError> {
    let q = query_or_badreq(q)?;
    let project = state
        .projects
        .get(&q.project)
        .await
        .ok_or_else(|| ApiError::enoent(format!("no such project: {}", q.project)))?;
    let Some(repo) = project.repo.as_deref() else {
        return Ok(Json(json!({ "url": null })));
    };
    let worker = github::project_worker_name(&project.dir);
    let url = state
        .github
        .live_url(
            repo,
            &changes::default_branch(&project.dir).await,
            worker.as_deref(),
        )
        .await
        .unwrap_or_default();
    Ok(Json(json!({ "url": url })))
}

/// `GET /api/changes/sync?project=` → `{ needed }`. False when Get latest would do nothing:
/// GitHub's `main` is already contained in local `main`, and every draft contains it.
/// Unreadable or unreachable GitHub reports true, so the Sync button is never wrongly disabled.
pub async fn sync(
    State(state): State<AppState>,
    q: Result<Query<ProjectQuery>, QueryRejection>,
) -> Result<Json<Value>, ApiError> {
    let q = query_or_badreq(q)?;
    let project = state
        .projects
        .get(&q.project)
        .await
        .ok_or_else(|| ApiError::enoent(format!("no such project: {}", q.project)))?;
    let remote_main = match project.repo.as_deref() {
        Some(repo) => match state
            .github
            .main_head(repo, &changes::default_branch(&project.dir).await)
            .await
        {
            Ok(sha) => Some(sha),
            Err(_) => return Ok(Json(json!({ "needed": true }))),
        },
        None => None,
    };
    let needed = changes::needs_latest(&project.dir, remote_main.as_deref()).await;
    Ok(Json(json!({ "needed": needed })))
}

/// `POST /api/changes/{branch}/ready` `{ project }` → `{ pr: { number, url, state, checks,
/// previewUrl } }`. Marks the change's draft pull request ready for review, then returns its
/// status (open, even if GitHub's re-read still lags).
pub async fn ready(
    State(state): State<AppState>,
    Path(branch): Path<String>,
    body: Bytes,
) -> Result<Json<Value>, ApiError> {
    let req: ShareRequest = serde_json::from_slice(&body).map_err(|e| {
        ApiError::badreq(format!("expected JSON body {{\"project\": string}}: {e}"))
    })?;
    let project = state
        .projects
        .get(&req.project)
        .await
        .ok_or_else(|| ApiError::enoent(format!("no such project: {}", req.project)))?;
    // Only this project's own changes: never another (e.g. a teammate's) branch's PR.
    changes::get(&project.dir, &branch).await?;
    let repo = project.repo.ok_or_else(|| {
        ApiError::badreq("this project has no GitHub remote — open a repository first")
    })?;
    let mut pr = state.github.mark_ready_for_review(&repo, &branch).await?;
    pr.up_to_date = changes::tip_is(&project.dir, &branch, &pr.head_sha).await;
    Ok(Json(json!({ "pr": pr })))
}

/// `POST /api/changes/{branch}/draft` `{ project }` → `{ pr: { number, url, state, checks,
/// previewUrl } }`. Puts a change waiting for a greenlight back to draft, then returns its
/// status (draft, even if GitHub's re-read still lags).
pub async fn draft(
    State(state): State<AppState>,
    Path(branch): Path<String>,
    body: Bytes,
) -> Result<Json<Value>, ApiError> {
    let req: ShareRequest = serde_json::from_slice(&body).map_err(|e| {
        ApiError::badreq(format!("expected JSON body {{\"project\": string}}: {e}"))
    })?;
    let project = state
        .projects
        .get(&req.project)
        .await
        .ok_or_else(|| ApiError::enoent(format!("no such project: {}", req.project)))?;
    changes::get(&project.dir, &branch).await?;
    let repo = project.repo.ok_or_else(|| {
        ApiError::badreq("this project has no GitHub remote — open a repository first")
    })?;
    let mut pr = state.github.convert_to_draft(&repo, &branch).await?;
    pr.up_to_date = changes::tip_is(&project.dir, &branch, &pr.head_sha).await;
    Ok(Json(json!({ "pr": pr })))
}

/// `POST /api/changes/{branch}/publish` `{ project }` → `{ pr: { number, url, state } }`.
/// Publishes the change: pushes it, shares it (opening a pull request if it has none), marks
/// it ready, then merges it on GitHub. Anyone on the team may publish — approvals and
/// CODEOWNERS are not checked. Local cleanup afterwards stays with the existing Clean up
/// button ([`cleanup`]); publishing does not delete the change.
pub async fn publish(
    State(state): State<AppState>,
    Path(branch): Path<String>,
    body: Bytes,
) -> Result<Json<Value>, ApiError> {
    let req: ShareRequest = serde_json::from_slice(&body).map_err(|e| {
        ApiError::badreq(format!("expected JSON body {{\"project\": string}}: {e}"))
    })?;
    let project = state
        .projects
        .get(&req.project)
        .await
        .ok_or_else(|| ApiError::enoent(format!("no such project: {}", req.project)))?;
    // Only this project's own changes: never another (e.g. a teammate's) branch's PR.
    let change = changes::get(&project.dir, &branch).await?;
    let repo = project.repo.clone().ok_or_else(|| {
        ApiError::badreq("this project has no GitHub remote — open a repository first")
    })?;
    // Publish the change's latest commits, not an older shared copy.
    if let Some(conflict) = push_after_combining(&state, &project, &branch)
        .await
        .map_err(|e| publish_step_error(e, true))?
    {
        return Ok(Json(json!({
            "pr": null,
            "conflict": { "branch": branch, "sessionId": conflict.id },
        })));
    }
    let shared = match state
        .github
        .find_pr(&repo, &branch)
        .await
        .map_err(|e| publish_step_error(e, false))?
    {
        Some(existing) => existing,
        None => {
            let title = pr_title(&change.title);
            let description = changes::description(&project.dir, &branch).await;
            let body = pr_body(&change.title, description.as_deref());
            let labels = crate::settings::pr_labels(&project.dir);
            let live = changes::default_branch(&project.dir).await;
            state
                .github
                .create_draft_pr(&repo, &branch, &live, &title, &body, &labels)
                .await
                .map_err(|e| publish_step_error(e, false))?
        }
    };
    // A draft cannot be merged; this is the same step the ready route takes.
    if shared.draft {
        state
            .github
            .mark_ready_for_review(&repo, &branch)
            .await
            .map_err(|e| publish_step_error(e, false))?;
    }
    let method = crate::settings::merge_method(&project.dir);
    let pr = state
        .github
        .merge_pr(&repo, &branch, method)
        .await
        .map_err(|e| publish_step_error(e, false))?;
    // Modules that keep per-change data (review images) tidy it up on this event.
    state.events.emit(
        crate::events::CHANGE_MERGED,
        json!({ "projectId": project.id, "repo": repo, "pr": pr.number }),
    );
    Ok(Json(json!({ "pr": pr })))
}

/// Push a change after combining newer commits from its remote copy. A collision opens a
/// conflict session for the writer's assistant instead of failing the push.
async fn push_after_combining(
    state: &AppState,
    project: &crate::projects::Project,
    branch: &str,
) -> Result<Option<changes::conflict_sessions::ConflictSession>, ApiError> {
    let env = state.github.git_env().await?;
    // Serialise with Get latest and other pushes on the same repo.
    let _guard = state.conflict_updates.lock().await;
    // Only this change's own combine blocks it; another change's open combine
    // touches a different branch.
    if state
        .conflicts
        .list(&project.id)
        .await
        .iter()
        .any(|s| s.branch == branch)
    {
        return Err(ApiError::conflict(
            "Couldn't publish. This change has a combine to finish first.",
        ));
    }
    let author = state.github.identity().await;
    match changes::integrate_remote(&project.dir, branch, &env, &author).await? {
        changes::Integration::Ready => {
            changes::push(&project.dir, branch, &env).await?;
            Ok(None)
        }
        changes::Integration::Conflict { incoming } => Ok(Some(
            state
                .conflicts
                .start(&project.dir, &project.id, branch, &incoming)
                .await?,
        )),
    }
}

/// Writer-plain copy for a failed publish step: git/GitHub details never reach the
/// Publish button. Already-plain publish messages pass through unchanged.
fn publish_step_error(e: ApiError, push_failed: bool) -> ApiError {
    if e.message.starts_with("Couldn't publish")
        || e.message.starts_with("Ask an owner")
        || e.message == "A reviewer sent this change back."
    {
        return e;
    }
    if push_failed {
        ApiError::conflict("Couldn't publish. Get latest, then try again.")
    } else {
        ApiError::github("Couldn't publish. Try again in a moment.")
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn publish_step_errors_hide_git_and_github_details() {
        let push = publish_step_error(ApiError::git("git push failed: rejected"), true);
        assert_eq!(
            push.message,
            "Couldn't publish. Get latest, then try again."
        );
        let ready = publish_step_error(
            ApiError::github("GitHub could not mark the pull request ready for review"),
            false,
        );
        assert_eq!(ready.message, "Couldn't publish. Try again in a moment.");
        assert!(!ready.message.contains("pull request"));
    }

    #[test]
    fn publish_step_errors_keep_the_sent_back_copy() {
        let e = publish_step_error(
            ApiError::conflict("A reviewer sent this change back."),
            false,
        );
        assert_eq!(e.message, "A reviewer sent this change back.");
        assert_eq!(e.http_status(), 409);
    }

    #[test]
    fn publish_step_errors_keep_plain_publish_copy() {
        let owner = publish_step_error(
            ApiError::sandbox("Ask an owner to add you to this site, then try again."),
            false,
        );
        assert_eq!(
            owner.message,
            "Ask an owner to add you to this site, then try again."
        );
        let already = publish_step_error(
            ApiError::conflict("Couldn't publish. Get latest, then try again."),
            true,
        );
        assert_eq!(
            already.message,
            "Couldn't publish. Get latest, then try again."
        );
    }

    use std::sync::atomic::{AtomicUsize, Ordering};
    use std::sync::Arc;

    use crate::config::{Config, GithubConfig};

    /// State signed in to a mock GitHub whose `main` is unprotected; counts lookups.
    async fn state_with_unprotected_main(dir: &std::path::Path) -> (AppState, Arc<AtomicUsize>) {
        use axum::routing::get;
        use axum::Router;

        let hits = Arc::new(AtomicUsize::new(0));
        let h = hits.clone();
        let routes = Router::new()
            .route(
                "/repos/acme/site/branches/main/protection",
                get(move || {
                    h.fetch_add(1, Ordering::SeqCst);
                    async {
                        (
                            StatusCode::NOT_FOUND,
                            Json(json!({ "message": "Branch not protected" })),
                        )
                    }
                }),
            )
            .route(
                "/repos/acme/site/rules/branches/main",
                get(|| async { Json(json!([])) }),
            );
        let listener = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap();
        let base = format!("http://{}", listener.local_addr().unwrap());
        tokio::spawn(async move { axum::serve(listener, routes).await.ok() });

        let state_dir = dir.join(crate::projects::STATE_DIR);
        std::fs::create_dir_all(&state_dir).unwrap();
        std::fs::write(
            state_dir.join("github.json"),
            json!({
                "token": "tok",
                "user": { "login": "ada", "id": 42, "name": null, "avatarUrl": "" }
            })
            .to_string(),
        )
        .unwrap();
        let config = Config {
            projects_dir: dir.to_path_buf(),
            no_auth: true,
            github: GithubConfig {
                api_url: base.clone(),
                web_url: base,
                gh_path: std::path::PathBuf::new(),
                ..GithubConfig::default()
            },
            ..Default::default()
        };
        (AppState::with_scaffold_install(config, false), hits)
    }

    #[tokio::test]
    async fn protection_hint_links_settings_and_the_bundled_docs() {
        let tmp = tempfile::tempdir().unwrap();
        let (state, hits) = state_with_unprotected_main(tmp.path()).await;
        let p = state.projects.create("Site").await.unwrap();

        let hint = protection_hint_for(&state, &p.id, "acme/site", "main").await;
        let base = state.config.github.web_url.clone();
        assert_eq!(
            hint,
            json!({
                "settingsUrl": format!("{base}/acme/site/settings/branches"),
                "docsUrl": PROTECTION_DOCS_PATH,
            })
        );
        assert_eq!(hits.load(Ordering::SeqCst), 1);
    }

    #[tokio::test]
    async fn protection_hint_reads_the_dismissal_at_lookup_time() {
        let tmp = tempfile::tempdir().unwrap();
        let (state, hits) = state_with_unprotected_main(tmp.path()).await;
        let p = state.projects.create("Site").await.unwrap();
        // Dismissed after the share started (e.g. during the push): no hint, no lookup.
        let snapshot = state.projects.get(&p.id).await.unwrap();
        assert!(!snapshot.protection_hint_dismissed);
        state.projects.dismiss_protection_hint(&p.id).await.unwrap();

        assert_eq!(
            protection_hint_for(&state, &p.id, "acme/site", "main").await,
            Value::Null
        );
        assert_eq!(hits.load(Ordering::SeqCst), 0);
    }
}

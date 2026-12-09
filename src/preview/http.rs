//! `POST /api/projects/{id}/devserver/restart` — manual restart, e.g. after the crash
//! budget was exhausted. Resets the budget and answers with the project (`starting`).
//!
//! `GET /api/projects/{id}/preview` — where to frame the project's preview:
//! `{ port, token }` of its own origin (see [`crate::preview`]).
//!
//! `GET`/`POST /api/projects/{id}/pins`, `PATCH`/`DELETE /api/projects/{id}/pins/{pin}` — the canvas comment
//! pins (see [`crate::preview::pins`]).

use std::path::PathBuf;

use axum::body::Bytes;
use axum::extract::{Path, State};
use axum::http::{header, HeaderMap, StatusCode};
use axum::Json;
use serde_json::{json, Value};

use crate::error::ApiError;
use crate::preview::pins::{self, NewPin, Pin};
use crate::preview::PreviewAccess;
use crate::projects::{ProjectInfo, STATE_DIR};
use crate::state::AppState;

pub async fn restart(
    State(state): State<AppState>,
    Path(id): Path<String>,
) -> Result<Json<ProjectInfo>, ApiError> {
    if state.projects.get(&id).await.is_none() {
        return Err(ApiError::enoent(format!("no such project: {id}")));
    }
    state.devservers.start(&id).await?;
    let project = state
        .projects
        .get(&id)
        .await
        .ok_or_else(|| ApiError::enoent(format!("no such project: {id}")))?;
    Ok(Json(ProjectInfo::from(&project)))
}

/// The project's preview origin, opened on first use. Behind daemon auth, so only the app
/// learns the origin's token.
pub async fn preview(
    State(state): State<AppState>,
    Path(id): Path<String>,
) -> Result<Json<PreviewAccess>, ApiError> {
    Ok(Json(state.preview_origins.ensure(&id).await?))
}

/// `POST /api/projects/{id}/screenshots/{request}`: an app window's answer to a `preview.capture`
/// event, the PNG (`image/png`) or `{ "error": message }` (`application/json`). 404 for a request
/// that is not waiting (unknown, expired, or another project's). See [`crate::preview::screenshots`].
pub async fn answer_screenshot(
    State(state): State<AppState>,
    Path((id, request)): Path<(String, String)>,
    headers: HeaderMap,
    body: Bytes,
) -> Result<Json<Value>, ApiError> {
    crate::http::project_dir(&state, &id).await?;
    let content_type = headers
        .get(header::CONTENT_TYPE)
        .and_then(|v| v.to_str().ok())
        .unwrap_or("")
        .split(';')
        .next()
        .unwrap_or("")
        .trim();
    crate::preview::screenshots::answer(&state, &id, &request, content_type, &body).await?;
    Ok(Json(json!({ "ok": true })))
}

/// `GET /api/projects/{id}/pins` → `{ pins: [Pin] }`, in the order they were made.
pub async fn list_pins(
    State(state): State<AppState>,
    Path(id): Path<String>,
) -> Result<Json<Value>, ApiError> {
    crate::http::project_dir(&state, &id).await?;
    let dir = pins_dir(&state);
    let pins = tokio::task::spawn_blocking(move || pins::list(&dir, &id))
        .await
        .map_err(|e| ApiError::io(format!("reading the pins failed: {e}")))?;
    Ok(Json(json!({ "pins": pins })))
}

/// `POST /api/projects/{id}/pins` → the saved pin (201), numbered with the project's next number.
pub async fn create_pin(
    State(state): State<AppState>,
    Path(id): Path<String>,
    body: Bytes,
) -> Result<(StatusCode, Json<Pin>), ApiError> {
    crate::http::project_dir(&state, &id).await?;
    let new: NewPin = serde_json::from_slice(&body)
        .map_err(|e| ApiError::badreq(format!("expected a pin as JSON: {e}")))?;
    let new = validate(new)?;
    let dir = pins_dir(&state);
    let pin = tokio::task::spawn_blocking(move || pins::create(&dir, &id, new))
        .await
        .map_err(|e| ApiError::io(format!("saving the pin failed: {e}")))?
        .map_err(|e| ApiError::io(format!("saving the pin failed: {e}")))?;
    Ok((StatusCode::CREATED, Json(pin)))
}

/// `DELETE /api/projects/{id}/pins/{pin}` → `{ deleted: <number> }`. Only the pin goes: its chat
/// stays in history, and its number is not handed out again.
pub async fn delete_pin(
    State(state): State<AppState>,
    Path((id, number)): Path<(String, u64)>,
) -> Result<Json<Value>, ApiError> {
    crate::http::project_dir(&state, &id).await?;
    let dir = pins_dir(&state);
    let removed = tokio::task::spawn_blocking(move || pins::delete(&dir, &id, number))
        .await
        .map_err(|e| ApiError::io(format!("deleting the pin failed: {e}")))?
        .map_err(|e| ApiError::io(format!("deleting the pin failed: {e}")))?;
    if !removed {
        return Err(ApiError::enoent(format!("no such pin: {number}")));
    }
    Ok(Json(json!({ "deleted": number })))
}

/// `PATCH /api/projects/{id}/pins/{pin}` with `{ "resolved": bool }` → the updated pin. The only
/// thing a pin lets you change: its chat, number and note stay as they were.
pub async fn patch_pin(
    State(state): State<AppState>,
    Path((id, number)): Path<(String, u64)>,
    body: Bytes,
) -> Result<Json<Pin>, ApiError> {
    crate::http::project_dir(&state, &id).await?;
    #[derive(serde::Deserialize)]
    #[serde(deny_unknown_fields)]
    struct Patch {
        resolved: bool,
    }
    let patch: Patch = serde_json::from_slice(&body)
        .map_err(|e| ApiError::badreq(format!("expected {{\"resolved\": true|false}}: {e}")))?;
    let dir = pins_dir(&state);
    let pin =
        tokio::task::spawn_blocking(move || pins::set_resolved(&dir, &id, number, patch.resolved))
            .await
            .map_err(|e| ApiError::io(format!("updating the pin failed: {e}")))?
            .map_err(|e| ApiError::io(format!("updating the pin failed: {e}")))?;
    pin.map(Json)
        .ok_or_else(|| ApiError::enoent(format!("no such pin: {number}")))
}

fn pins_dir(state: &AppState) -> PathBuf {
    state.config.projects_dir.join(STATE_DIR)
}

const DEVICES: [&str; 3] = ["desktop", "tablet", "mobile"];
const TEXT_MAX: usize = 4096;
const FILE_MAX: usize = 1024;
/// Page px; far beyond any real page, so nothing absurd is stored.
const POINT_MAX: f64 = 10_000_000.0;

fn is_relative_file(file: &str) -> bool {
    !file.is_empty()
        && file.len() <= FILE_MAX
        && !file.starts_with('/')
        && !file.contains('\\')
        && !file.chars().any(char::is_control)
        && !file.split('/').any(|part| part == "..")
}

/// `12:5`: digits, a colon, digits.
fn is_loc(loc: &str) -> bool {
    let mut parts = loc.split(':');
    let digits = |p: Option<&str>| {
        p.is_some_and(|p| !p.is_empty() && p.len() <= 9 && p.bytes().all(|b| b.is_ascii_digit()))
    };
    digits(parts.next()) && digits(parts.next()) && parts.next().is_none()
}

fn is_token(id: &str) -> bool {
    !id.is_empty()
        && id.len() <= 64
        && id
            .bytes()
            .all(|b| b.is_ascii_alphanumeric() || b == b'_' || b == b'-')
}

/// Reject a pin the canvas could not have made, and trim what's left.
fn validate(mut pin: NewPin) -> Result<NewPin, ApiError> {
    pin.note = pin.note.trim().to_string();
    if pin.note.is_empty() {
        return Err(ApiError::badreq("a pin needs a note"));
    }
    if pin.note.len() > TEXT_MAX || pin.selector.len() > TEXT_MAX || pin.path.len() > TEXT_MAX {
        return Err(ApiError::badreq("pin text is too long"));
    }
    if !pin.path.starts_with('/') {
        return Err(ApiError::badreq("path must start with /"));
    }
    if pin.selector.trim().is_empty() {
        return Err(ApiError::badreq("a pin needs a selector"));
    }
    if !DEVICES.contains(&pin.device.as_str()) {
        return Err(ApiError::badreq(format!("unknown device: {}", pin.device)));
    }
    if !is_token(&pin.session_id) {
        return Err(ApiError::badreq("invalid sessionId"));
    }
    let finite = [pin.fx, pin.fy, pin.x, pin.y].iter().all(|n| n.is_finite());
    if !finite {
        return Err(ApiError::badreq("fx, fy, x and y must be numbers"));
    }
    if pin.x.abs() > POINT_MAX || pin.y.abs() > POINT_MAX {
        return Err(ApiError::badreq("x and y are out of range"));
    }
    if pin.path.chars().any(char::is_control) || pin.selector.chars().any(char::is_control) {
        return Err(ApiError::badreq(
            "path and selector can't hold control characters",
        ));
    }
    // Source locations come from the page, so they're shaped here: a project-relative file and
    // `line:col`, nothing a later "open this file" could be steered out of the project by.
    if let Some(file) = &pin.file {
        if !is_relative_file(file) {
            return Err(ApiError::badreq(
                "file must be a relative path inside the project",
            ));
        }
    }
    if let Some(loc) = &pin.loc {
        if !is_loc(loc) {
            return Err(ApiError::badreq("loc must look like line:col"));
        }
    }
    pin.fx = pin.fx.clamp(0.0, 1.0);
    pin.fy = pin.fy.clamp(0.0, 1.0);
    Ok(pin)
}

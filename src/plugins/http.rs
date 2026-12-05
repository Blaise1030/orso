//! `/api/plugins/*`: the partner-plugin catalog.

use axum::extract::{Path, Query, State};
use axum::http::StatusCode;
use axum::Json;
use serde::Deserialize;

use super::install::{self, InstallRecord, InstalledView};
use crate::error::ApiError;
use crate::http::query_or_badreq;
use crate::plugins::CatalogView;
use crate::state::AppState;

/// `GET /api/plugins/catalog` → `{ source, stale, entries }`. Never fails: the worst case is
/// the bundled catalog.
pub async fn catalog(State(state): State<AppState>) -> Json<CatalogView> {
    Json(state.plugins.view().await)
}

/// `GET /api/projects/{id}/plugins` → `{ installed, skillFolders }`.
pub async fn installed(
    State(state): State<AppState>,
    Path(id): Path<String>,
) -> Result<Json<InstalledView>, ApiError> {
    install::installed(&state, &id).await.map(Json)
}

/// `POST /api/projects/{id}/plugins/{plugin}` → the install record.
pub async fn install(
    State(state): State<AppState>,
    Path((id, plugin)): Path<(String, String)>,
) -> Result<Json<InstallRecord>, ApiError> {
    install::check_id(&plugin)?;
    install::install(&state, &id, &plugin).await.map(Json)
}

#[derive(Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct UninstallQuery {
    remove_skill: Option<bool>,
}

/// `DELETE /api/projects/{id}/plugins/{plugin}?removeSkill=` → 204.
pub async fn uninstall(
    State(state): State<AppState>,
    Path((id, plugin)): Path<(String, String)>,
    q: Result<Query<UninstallQuery>, axum::extract::rejection::QueryRejection>,
) -> Result<StatusCode, ApiError> {
    install::check_id(&plugin)?;
    let q = query_or_badreq(q)?;
    install::uninstall(&state, &id, &plugin, q.remove_skill.unwrap_or(false)).await?;
    Ok(StatusCode::NO_CONTENT)
}

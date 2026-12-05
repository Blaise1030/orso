//! `/api/plugins/*`: the partner-plugin catalog.

use axum::extract::State;
use axum::Json;

use crate::plugins::CatalogView;
use crate::state::AppState;

/// `GET /api/plugins/catalog` → `{ source, stale, entries }`. Never fails: the worst case is
/// the bundled catalog.
pub async fn catalog(State(state): State<AppState>) -> Json<CatalogView> {
    Json(state.plugins.view().await)
}

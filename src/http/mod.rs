//! HTTP layer: router, middleware wiring.

// Changes routes live with their module (src/changes/http.rs).
pub use crate::changes::http as changes;
// Chat routes live with their module (src/chat/http.rs).
pub use crate::chat::http as chat;
// Checkpoints routes live with their module (src/checkpoints/http.rs).
pub use crate::checkpoints::http as checkpoints;
// Content routes live with their module (src/content/http/).
pub use crate::content::http as content;
pub mod ctl;
// Design routes live with their module (src/design/http.rs).
pub use crate::design::http as design;
// Devserver routes live with their module (src/preview/http.rs).
pub use crate::preview::http as devserver;
pub mod error;
pub mod events;
// Files routes live with their module (src/files/http.rs).
pub use crate::files::http as files;
// Github routes live with their module (src/github/http.rs).
pub use crate::github::http as github;
pub use crate::plugins::http as plugins;
pub mod health;
pub use crate::content::http::history;
// Projects routes live with their module (src/projects/http.rs).
pub use crate::projects::http as projects;
// Review routes live with their module (src/review/http.rs).
pub use crate::review::http as reviews;
// Settings and setup routes live with their module (src/settings/http/).
pub use crate::settings::http as settings;
pub use crate::settings::http::setup;
// Terminal routes live with their module (src/terminal/http.rs).
pub use crate::terminal::http as terminal;

use std::path::PathBuf;

use axum::extract::rejection::QueryRejection;
use axum::extract::{DefaultBodyLimit, Query};
use axum::http::{header, HeaderName, HeaderValue, Method};
use axum::routing::{any, delete, get, patch, post, put};
use axum::{middleware, Router};
use tower_http::cors::CorsLayer;

use crate::auth;
use crate::error::ApiError;
use crate::preview;
use crate::state::AppState;

pub fn router(state: AppState) -> Router {
    let mut app = Router::new()
        .route("/api/health", get(health::health))
        .route("/api/content/collections", get(content::collections))
        .route("/api/content/preview-path", post(content::preview_path))
        .route("/api/content/entries", get(content::entries))
        .route("/api/content/entry/rename", post(content::rename))
        .route("/api/content/entry/impact", post(content::impact))
        .route(
            "/api/content/entry/translation",
            post(content::create_translation),
        )
        .route("/api/design", get(design::get).put(design::put))
        .route("/api/settings", get(settings::get).put(settings::put))
        .route("/api/content/history", get(history::list))
        .route("/api/content/history/{sha}", get(history::version))
        .route(
            "/api/content/entry",
            get(content::entry)
                .post(content::create)
                .put(content::update)
                .delete(content::delete)
                .layer(DefaultBodyLimit::max(
                    crate::content::images::MAX_SAVE_BYTES,
                )),
        )
        .route("/api/projects", get(projects::list).post(projects::create))
        .route("/api/github/clone", post(projects::clone))
        .route("/api/github/status", get(github::status))
        .route("/api/github/device", post(github::device_start))
        .route("/api/github/device/poll", post(github::device_poll))
        .route("/api/github/signout", post(github::sign_out))
        .route("/api/github/repos", get(github::repos))
        .route("/api/plugins/catalog", get(plugins::catalog))
        .route(
            "/api/projects/{id}/media/{library}",
            get(content::media::list)
                .post(content::media::upload)
                .delete(content::media::delete)
                .layer(DefaultBodyLimit::max(
                    crate::content::images::MAX_SAVE_BYTES,
                )),
        )
        .route("/api/projects/{id}/plugins", get(plugins::installed))
        .route(
            "/api/projects/{id}/plugins/{plugin}",
            post(plugins::install).delete(plugins::uninstall),
        )
        .route("/api/setup/status", get(setup::status))
        .route("/api/setup/dismiss", post(setup::dismiss))
        .route("/api/setup/terminal", post(setup::run_in_terminal))
        .route(
            "/api/setup/assistant-order",
            put(setup::save_assistant_order),
        )
        .route(
            "/api/setup/rail-order",
            get(setup::rail_order).put(setup::save_rail_order),
        )
        .route(
            "/api/setup/keybindings",
            get(setup::keybindings).put(setup::save_keybindings),
        )
        .route(
            "/api/setup/features",
            get(setup::features).put(setup::save_features),
        )
        .route(
            "/api/setup/tours",
            get(setup::tours_seen).post(setup::mark_tour_seen),
        )
        .route("/api/setup/runtimes", get(setup::runtimes))
        .route("/api/setup/runtimes/{id}/download", post(setup::download))
        .route("/api/setup/runtimes/{id}/cancel", post(setup::cancel))
        .route("/api/setup/runtimes/{id}/retry", post(setup::retry))
        .route("/api/setup/providers/{id}/verify", post(setup::verify))
        .route(
            "/api/setup/providers/{id}/sign-in",
            get(setup::sign_in_current).post(setup::sign_in),
        )
        .route(
            "/api/setup/providers/{id}/sign-in/code",
            post(setup::sign_in_code),
        )
        .route(
            "/api/setup/providers/{id}/cancel",
            post(setup::cancel_sign_in),
        )
        .route("/api/setup/providers/{id}/sign-out", post(setup::sign_out))
        .route("/api/setup/acp-registry", get(setup::acp_registry_list))
        .route(
            "/api/setup/acp-registry/{id}/add",
            post(setup::acp_registry_add),
        )
        .route("/api/setup/agents/local", post(setup::add_local_agent))
        .route("/api/setup/agents/{id}", delete(setup::remove_agent))
        .route(
            "/api/projects/{id}",
            delete(projects::remove).patch(projects::update),
        )
        .route(
            "/api/projects/{id}/protection-hint/dismiss",
            post(projects::dismiss_protection_hint),
        )
        .route("/api/projects/{id}/init", post(projects::init))
        .route("/api/projects/{id}/deploy", get(changes::deploy))
        .route("/api/projects/{id}/deploy-url", get(changes::deploy_url))
        .route("/api/projects/{id}/reviews", get(reviews::list))
        .route("/api/projects/{id}/reviews/assets", get(reviews::asset))
        .route("/api/projects/{id}/reviews/{n}", get(reviews::detail))
        .route("/api/projects/{id}/reviews/{n}/diff", get(reviews::diff))
        .route(
            "/api/projects/{id}/reviews/{n}/preview",
            get(reviews::preview),
        )
        .route(
            "/api/projects/{id}/reviews/{n}/conversation",
            get(reviews::conversation),
        )
        .route(
            "/api/projects/{id}/reviews/{n}/comments",
            post(reviews::comment).layer(DefaultBodyLimit::max(
                crate::review::shots::MAX_COMMENT_BODY_BYTES,
            )),
        )
        .route(
            "/api/projects/{id}/reviews/{n}/decision",
            post(reviews::decide),
        )
        .route(
            "/api/projects/{id}/reviews/{n}/review-with-shots",
            post(reviews::review_with_shots)
                .layer(DefaultBodyLimit::max(crate::review::shots::MAX_BODY_BYTES)),
        )
        .route(
            "/api/projects/{id}/devserver/restart",
            post(devserver::restart),
        )
        .route("/api/projects/{id}/preview", get(devserver::preview))
        .route(
            "/api/projects/{id}/screenshots/{request}",
            post(devserver::answer_screenshot).layer(DefaultBodyLimit::max(
                crate::preview::screenshots::MAX_PNG_BYTES,
            )),
        )
        .route(
            "/api/projects/{id}/pins",
            get(devserver::list_pins).post(devserver::create_pin),
        )
        .route(
            "/api/projects/{id}/pins/{pin}",
            patch(devserver::patch_pin).delete(devserver::delete_pin),
        )
        // Previews live on origins of their own now; old links redirect there.
        .route("/preview/{id}", any(preview::redirect_legacy))
        .route("/preview/{id}/", any(preview::redirect_legacy))
        .route("/preview/{id}/{*rest}", any(preview::redirect_legacy))
        .route("/api/chat/providers", get(chat::list_providers))
        .route(
            "/api/chat/providers/{provider}/models",
            get(chat::list_provider_models),
        )
        .route(
            "/api/chat/{project}",
            get(chat::list_chats).post(chat::create_chat),
        )
        .route(
            "/api/chat/{project}/{chat}",
            get(chat::get_chat).delete(chat::delete_chat),
        )
        .route("/api/chat/{project}/{chat}/start", post(chat::start_chat))
        .route("/api/chat/{project}/{chat}/stream", get(chat::stream_chat))
        .route(
            "/api/chat/{project}/{chat}/message",
            post(chat::post_message),
        )
        .route("/api/chat/{project}/{chat}/stop", post(chat::stop_chat))
        .route(
            "/api/chat/{project}/{chat}/approve",
            post(chat::approve_chat),
        )
        .route("/api/chat/{project}/{chat}/models", get(chat::list_models))
        .route("/api/chat/{project}/{chat}/model", post(chat::set_model))
        .route(
            "/api/chat/{project}/attachments",
            post(chat::attach).layer(DefaultBodyLimit::max(chat::MAX_ATTACHMENT_BYTES)),
        )
        .route(
            "/api/chat/{project}/attachments/{name}",
            get(chat::attachment),
        )
        .route("/api/ctl/preview-status", post(ctl::preview_status))
        .route("/api/ctl/restart-preview", post(ctl::restart_preview))
        .route("/api/ctl/change-status", post(ctl::change_status))
        .route("/api/ctl/refresh-preview", post(ctl::refresh_preview))
        .route("/api/ctl/refresh-content", post(ctl::refresh_content))
        .route("/api/ctl/screenshot", post(ctl::screenshot))
        .route("/ws/events", get(events::ws))
        .route("/ws/terminal", get(terminal::ws))
        .route("/api/checkpoints", get(checkpoints::list))
        .route("/api/checkpoints/{sha}/diff", get(checkpoints::diff))
        .route("/api/checkpoints/{sha}/restore", post(checkpoints::restore))
        .route("/api/changes", get(changes::list).post(changes::create))
        .route("/api/changes/active", get(changes::active))
        .route("/api/changes/leave", post(changes::leave))
        .route("/api/changes/update", post(changes::update))
        .route("/api/changes/conflicts", get(changes::list_conflicts))
        .route("/api/changes/conflicts/{id}", get(changes::get_conflict))
        .route(
            "/api/changes/conflicts/{id}/previews",
            get(changes::conflict_previews),
        )
        .route(
            "/api/changes/conflicts/{id}/previews/page",
            get(changes::conflict_preview_page),
        )
        .route(
            "/api/changes/conflicts/{id}/choice",
            post(changes::choose_conflict),
        )
        .route(
            "/api/changes/conflicts/{id}/finish",
            post(changes::finish_conflict),
        )
        .route(
            "/api/changes/conflicts/{id}/abandon",
            post(changes::abandon_conflict),
        )
        .route(
            "/api/changes/conflicts/{id}/sync",
            get(changes::sync_status).post(changes::start_sync),
        )
        .route(
            "/api/changes/conflicts/{id}/sync/{chat}/end",
            post(changes::end_sync),
        )
        .route("/api/changes/{branch}", delete(changes::discard))
        .route("/api/changes/{branch}/switch", post(changes::switch))
        .route("/api/changes/{branch}/share", post(changes::share))
        .route("/api/changes/{branch}/status", get(changes::status))
        .route("/api/changes/{branch}/edits", get(changes::edits))
        .route("/api/branch-diff", get(changes::branch_diff))
        .route("/api/changes/sync", get(changes::sync))
        .route("/api/changes/live", get(changes::live))
        .route(
            "/api/docs/branch-protection",
            get(changes::branch_protection_doc),
        )
        .route("/api/changes/{branch}/cleanup", post(changes::cleanup))
        .route("/api/changes/{branch}/ready", post(changes::ready))
        .route("/api/changes/{branch}/draft", post(changes::draft))
        .route("/api/changes/{branch}/publish", post(changes::publish))
        .route("/api/tree", get(files::tree))
        .route("/api/file", get(files::file))
        .fallback(static_fallback)
        .method_not_allowed_fallback(error::method_not_allowed)
        // Applied bottom-up: host check runs first, then auth.
        .layer(middleware::from_fn_with_state(
            state.clone(),
            auth::require_auth,
        ))
        .layer(middleware::from_fn_with_state(
            state.clone(),
            auth::check_host,
        ));

    // CORS: only `--origin`.
    if let Some(origin) = state
        .config
        .origin
        .as_deref()
        .and_then(|o| HeaderValue::from_str(o.trim_end_matches('/')).ok())
    {
        app = app.layer(
            CorsLayer::new()
                .allow_origin(origin)
                .allow_methods([
                    Method::GET,
                    Method::POST,
                    Method::PUT,
                    Method::PATCH,
                    Method::DELETE,
                    Method::OPTIONS,
                ])
                .allow_headers([header::AUTHORIZATION, header::CONTENT_TYPE])
                // The review diff's head commit, read by the hosted UI.
                .expose_headers([HeaderName::from_static(reviews::HEAD_SHA_HEADER)])
                .allow_credentials(true),
        );
    }
    app.with_state(state)
}

/// Everything the router does not name is the app shell.
async fn static_fallback(req: axum::extract::Request) -> axum::response::Response {
    let (parts, _) = req.into_parts();
    crate::static_files::serve(parts.method, parts.uri, parts.headers).await
}

/// Directory of a registered project, or `ENOENT`.
pub(crate) async fn project_dir(state: &AppState, id: &str) -> Result<PathBuf, ApiError> {
    state
        .projects
        .get(id)
        .await
        .map(|p| p.dir)
        .ok_or_else(|| ApiError::enoent(format!("no such project: {id}")))
}

/// Query-string rejections become the uniform error envelope.
pub(crate) fn query_or_badreq<T>(q: Result<Query<T>, QueryRejection>) -> Result<T, ApiError> {
    q.map(|Query(v)| v)
        .map_err(|e| ApiError::badreq(format!("invalid query: {e}")))
}

#[cfg(test)]
mod tests {
    use super::*;
    use axum::body::Body;
    use axum::http::Request;
    use tower::ServiceExt;

    #[tokio::test]
    async fn the_hosted_origin_can_read_the_review_head_header() {
        let tmp = tempfile::tempdir().unwrap();
        let state = AppState::with_scaffold_install(
            crate::config::Config {
                origin: Some("https://app.orso.test".into()),
                projects_dir: tmp.path().to_path_buf(),
                no_auth: true,
                ..Default::default()
            },
            false,
        );
        let res = router(state)
            .oneshot(
                Request::get("/api/projects")
                    .header(header::ORIGIN, "https://app.orso.test")
                    .header(header::HOST, "127.0.0.1")
                    .body(Body::empty())
                    .unwrap(),
            )
            .await
            .unwrap();
        let exposed = res
            .headers()
            .get(header::ACCESS_CONTROL_EXPOSE_HEADERS)
            .and_then(|v| v.to_str().ok())
            .unwrap_or_default();
        assert!(exposed.contains("x-head-sha"), "exposed: {exposed:?}");
    }
}

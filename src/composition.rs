//! Composition root: the only place that wires infrastructure adapters
//! into application use-cases and hands the result to the interfaces layer.
//!
//! `AppState` remains the daemon's runtime registry during the strangler
//! migration; this module is where new code should obtain its ports.

use std::sync::Arc;

use crate::application::UseCases;
use crate::infrastructure::{GitAdapter, ProjectAdapter};
use crate::state::AppState;

/// Build the application use-case bundle from the wired adapters.
pub fn use_cases(state: &AppState) -> UseCases {
    UseCases {
        git: Arc::new(GitAdapter),
        projects: Arc::new(ProjectAdapter(state.projects.clone())),
    }
}

/// Start the in-process event subscribers: modules reacting to another module's events
/// (docs/conventions/architecture.md, "How modules work together"). Called once at daemon start.
pub fn start_subscribers(state: &AppState) {
    crate::review::http::clean_assets_on_merge(state);
}

/// Build the HTTP router (interfaces layer) for a fully wired state.
pub fn build_router(state: AppState) -> axum::Router {
    crate::interfaces::http::router(state)
}

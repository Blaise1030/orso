//! Composition root: the only place that wires infrastructure adapters
//! into application use-cases and hands the result to the interfaces layer.
//!
//! `AppState` remains the daemon's runtime registry during the strangler
//! migration; this module is where new code should obtain its ports.

use std::path::PathBuf;
use std::sync::Arc;

use serde_json::json;
use tokio::sync::broadcast;

use crate::application::UseCases;
use crate::assistant::runtime::descriptors::GIT_LAUNCHER;
use crate::assistant::runtime::manager::RuntimePhaseKind;
use crate::assistant::runtime::{RuntimeId, RuntimePhase};
use crate::events;
use crate::git::{self, GitBin};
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
    follow_git_ready(state);
}

/// When managed git becomes ready or is updated: run git from the new install, give npm and
/// the dev server its `PATH`, then publish [`events::GIT_READY`]. Catches up first, so a
/// download that finished before this subscriber started still counts.
fn follow_git_ready(state: &AppState) {
    if tokio::runtime::Handle::try_current().is_err() {
        return;
    }
    let mut rx = state.runtimes.subscribe();
    let state = state.clone();
    tokio::spawn(async move {
        if let Ok(phase) = state.runtimes.phase(RuntimeId::Git) {
            use_installed_git(&state, &phase);
        }
        loop {
            match rx.recv().await {
                Ok(event) if event.runtime == RuntimeId::Git => {
                    use_installed_git(&state, &event.phase);
                }
                Ok(_) => {}
                Err(broadcast::error::RecvError::Lagged(_)) => {
                    if let Ok(phase) = state.runtimes.phase(RuntimeId::Git) {
                        use_installed_git(&state, &phase);
                    }
                }
                Err(broadcast::error::RecvError::Closed) => break,
            }
        }
    });
}

/// Switch to the installed git when `phase` says one is installed and it isn't the one in use.
/// Does nothing while startup leaves git to the system (Linux, or a lock without git).
fn use_installed_git(state: &AppState, phase: &RuntimePhase) {
    if git::current_git_bin() == GitBin::System {
        return;
    }
    let Some(launcher) = installed_launcher(state, phase) else {
        return;
    };
    let bin = GitBin::Managed(launcher);
    if git::current_git_bin() == bin {
        return;
    }
    git::set_git_bin(bin);
    state.refresh_site_paths();
    state
        .events
        .emit(events::GIT_READY, json!({ "version": phase.version }));
}

/// The launcher of the installed git `phase` describes, if it describes one.
fn installed_launcher(state: &AppState, phase: &RuntimePhase) -> Option<PathBuf> {
    if !matches!(
        phase.kind,
        RuntimePhaseKind::Ready | RuntimePhaseKind::UpdateAvailable
    ) {
        return None;
    }
    let version = phase.version.as_deref()?;
    Some(
        state
            .runtimes
            .store()
            .join(RuntimeId::Git.as_str())
            .join(version)
            .join(GIT_LAUNCHER),
    )
}

/// Build the HTTP router (interfaces layer) for a fully wired state.
pub fn build_router(state: AppState) -> axum::Router {
    crate::interfaces::http::router(state)
}

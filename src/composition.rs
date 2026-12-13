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
use crate::assistant::runtime::{RuntimeId, RuntimePhase, RuntimePhaseKind, GIT_LAUNCHER};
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
/// (docs/conventions/architecture.md, "How modules work together"). Called once at daemon start;
/// the daemon stops them with [`Subscribers::shutdown`] before it exits.
pub fn start_subscribers(state: &AppState) -> Subscribers {
    crate::review::http::clean_assets_on_merge(state);
    follow_git_ready(state);
    follow_node_installs(state);
    // Background work turned away while managed git downloaded runs once it is ready.
    let github = state.github.clone();
    let identities = state
        .projects
        .clone()
        .rescan_when_git_ready(&state.events, move || {
            let github = github.clone();
            async move {
                let identity = github.identity().await;
                // What `serve` notes at start; this is the identity the projects now carry.
                github.note_applied(&identity).await;
                identity
            }
        });
    let previews = state.conflict_previews.rerun_when_git_ready(&state.events);
    Subscribers {
        git_ready: vec![identities, previews],
    }
}

/// The subscribers [`start_subscribers`] started that run git.
pub struct Subscribers {
    git_ready: Vec<git::ReadyTask>,
}

/// How long shutdown waits for the work that waited on git: well inside the 10 s the desktop
/// app gives the daemon to stop before it kills it (`STOP_GRACE` in `src-tauri/src/main.rs`).
const GIT_WORK_GRACE: std::time::Duration = std::time::Duration::from_secs(5);

impl Subscribers {
    /// Starts no more of the work that waited on git, and waits for the runs in progress, so a
    /// git they started doesn't outlive the daemon. Gives up after [`GIT_WORK_GRACE`].
    pub async fn shutdown(self) {
        git::stop_all(self.git_ready, GIT_WORK_GRACE).await;
    }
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

/// When a managed Node install or update finishes, whoever started it: give npm and the dev
/// server a `PATH` with its `bin`. Catches up first, like [`follow_git_ready`]. Listens on the
/// runtime manager's channel, as that does: no module event says a download finished.
fn follow_node_installs(state: &AppState) {
    if tokio::runtime::Handle::try_current().is_err() {
        return;
    }
    let mut rx = state.runtimes.subscribe();
    let state = state.clone();
    tokio::spawn(async move {
        state.refresh_site_paths();
        loop {
            match rx.recv().await {
                Ok(event)
                    if event.runtime == RuntimeId::Node
                        && event.phase.kind == RuntimePhaseKind::Ready =>
                {
                    state.refresh_site_paths();
                }
                Ok(_) => {}
                // Missed events may include a finished install; refreshing again is harmless.
                Err(broadcast::error::RecvError::Lagged(_)) => state.refresh_site_paths(),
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

/// What daemon startup does about git.
#[derive(Debug, PartialEq, Eq)]
pub(crate) enum GitStartup {
    /// Run the system git: no managed target (Linux), or the lock pins no git.
    System,
    /// Run the installed managed git's launcher.
    Installed(PathBuf),
    /// Managed git is missing: download it, and answer `git_not_ready` until it is in.
    Download,
}

pub(crate) fn git_startup(state: &AppState) -> GitStartup {
    if !state.manages_git() {
        return GitStartup::System;
    }
    match state.runtimes.phase(RuntimeId::Git) {
        Ok(phase) => match installed_launcher(state, &phase) {
            Some(launcher) => GitStartup::Installed(launcher),
            None => GitStartup::Download,
        },
        Err(_) => GitStartup::System,
    }
}

/// Daemon start: decide which git runs and, on a Mac without managed git, start downloading
/// it with no user action. The "git is ready" subscriber ([`start_subscribers`]) takes over
/// when the download finishes.
pub fn start_managed_git(state: &AppState) {
    match git_startup(state) {
        GitStartup::System => git::set_git_bin(GitBin::System),
        GitStartup::Installed(launcher) => git::set_git_bin(GitBin::Managed(launcher)),
        GitStartup::Download => {
            git::set_git_bin(GitBin::NotReady);
            let runtimes = state.runtimes.clone();
            tokio::spawn(async move {
                if let Err(error) = runtimes.download(RuntimeId::Git).await {
                    eprintln!("orso: cannot download git: {error}");
                }
            });
        }
    }
}

/// Build the HTTP router (interfaces layer) for a fully wired state.
pub fn build_router(state: AppState) -> axum::Router {
    crate::interfaces::http::router(state)
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::assistant::runtime::RuntimeTarget;
    use crate::config::Config;

    const GIT_LOCK: &str = r#"{"schemaVersion":1,"runtimes":{"git":{"version":"2.56.1",
      "artifacts":{"darwin-arm64":{"asset":"git.tar.gz","url":"https://example.test/git.tar.gz",
      "assetSha256":"aa","downloadBytes":1,"executable":"bin/git","stripComponents":0}}}}}"#;

    /// A daemon state whose runtime lock pins git, with `target` as its managed target.
    fn state(dir: &std::path::Path, target: Option<RuntimeTarget>) -> AppState {
        let lock = dir.join("agent-runtime.lock.json");
        std::fs::write(&lock, GIT_LOCK).unwrap();
        let mut state = AppState::with_scaffold_install(
            Config {
                projects_dir: dir.join("projects"),
                runtime_dir: dir.join("runtimes"),
                runtime_lock: Some(lock),
                ..Default::default()
            },
            false,
        );
        state.runtime_target = target;
        state
    }

    fn install_git(dir: &std::path::Path, version: &str) {
        let root = dir.join("runtimes/git").join(version);
        std::fs::create_dir_all(&root).unwrap();
        crate::assistant::runtime::descriptors::write_manifest(
            &root,
            &crate::assistant::runtime::InstallManifest {
                schema_version: 1,
                runtime: RuntimeId::Git,
                version: version.into(),
                target: "darwin-arm64".into(),
                source_url: "https://example.test/git.tar.gz".into(),
                installed_at: 0,
                executable: "bin/git".into(),
                files: Default::default(),
            },
        )
        .unwrap();
    }

    #[test]
    fn on_a_mac_without_managed_git_startup_downloads_it() {
        let dir = tempfile::tempdir().unwrap();
        let state = state(dir.path(), Some(RuntimeTarget::DarwinArm64));

        assert_eq!(git_startup(&state), GitStartup::Download);
    }

    #[test]
    fn on_a_mac_with_managed_git_installed_startup_runs_its_launcher() {
        let dir = tempfile::tempdir().unwrap();
        install_git(dir.path(), "2.56.1");
        let state = state(dir.path(), Some(RuntimeTarget::DarwinArm64));

        assert_eq!(
            git_startup(&state),
            GitStartup::Installed(dir.path().join("runtimes/git/2.56.1/orso-bin/git"))
        );
    }

    #[test]
    fn an_older_managed_git_still_runs_while_its_update_waits() {
        let dir = tempfile::tempdir().unwrap();
        install_git(dir.path(), "2.50.0");
        let state = state(dir.path(), Some(RuntimeTarget::DarwinArm64));

        assert_eq!(
            git_startup(&state),
            GitStartup::Installed(dir.path().join("runtimes/git/2.50.0/orso-bin/git"))
        );
    }

    #[tokio::test]
    async fn without_a_managed_target_startup_keeps_the_system_git_and_downloads_nothing() {
        let dir = tempfile::tempdir().unwrap();
        // The lock's git URL points at a listener that records any download attempt.
        let listener = std::net::TcpListener::bind("127.0.0.1:0").unwrap();
        let lock = dir.path().join("agent-runtime.lock.json");
        std::fs::write(
            &lock,
            GIT_LOCK.replace(
                "https://example.test/git.tar.gz",
                &format!("http://{}/git.tar.gz", listener.local_addr().unwrap()),
            ),
        )
        .unwrap();
        let mut state = AppState::with_scaffold_install(
            Config {
                projects_dir: dir.path().join("projects"),
                runtime_dir: dir.path().join("runtimes"),
                runtime_lock: Some(lock),
                ..Default::default()
            },
            false,
        );
        state.runtime_target = None;
        // Start from a git that works, so other tests running git meanwhile are unaffected.
        let fake = git::fake::FakeGit::new();
        let _git = git::test_override(GitBin::Managed(fake.launcher.clone()));

        start_managed_git(&state);

        assert_eq!(git::current_git_bin(), GitBin::System);
        tokio::time::sleep(std::time::Duration::from_millis(300)).await;
        listener.set_nonblocking(true).unwrap();
        assert_eq!(
            listener.accept().map(|_| ()).map_err(|e| e.kind()),
            Err(std::io::ErrorKind::WouldBlock),
            "startup tried to download git"
        );
        assert_eq!(
            state.runtimes.phase(RuntimeId::Git).unwrap().kind,
            RuntimePhaseKind::NotDownloaded
        );
    }
}

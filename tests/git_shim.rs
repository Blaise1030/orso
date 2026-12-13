//! The `orso git-shim` hard block: agents may not switch drafts; only the app may.

// One PTY at a time across async tests — a std Mutex is intentional.
#![allow(clippy::await_holding_lock)]

use std::path::{Path, PathBuf};
use std::process::{Command, Output};

use orso::config::Config;

const BLOCKED_MSG: &str = "orso: switching drafts is only allowed from the app\n";

fn orso() -> &'static str {
    env!("CARGO_BIN_EXE_orso")
}

fn fake_git() -> PathBuf {
    Path::new(env!("CARGO_MANIFEST_DIR")).join("tests/fixtures/fake_git.sh")
}

/// Run `orso git-shim -- <args>` with `ORSO_REAL_GIT` pointed at the fake git, logging the
/// fake's argv to `log`.
fn run_shim(log: &Path, args: &[&str], allow: bool) -> Output {
    let mut cmd = Command::new(orso());
    cmd.arg("git-shim").arg("--").args(args);
    cmd.env("ORSO_REAL_GIT", fake_git());
    cmd.env("FAKE_GIT_LOG", log);
    if allow {
        cmd.env("ORSO_ALLOW_CHECKOUT", "1");
    }
    cmd.output().unwrap()
}

/// The fake git's recorded argv (one per line), empty when it was never invoked.
fn logged(log: &Path) -> Vec<String> {
    std::fs::read_to_string(log)
        .unwrap_or_default()
        .lines()
        .map(str::to_string)
        .collect()
}

#[test]
fn checkout_is_blocked_without_the_allow_env() {
    let tmp = tempfile::tempdir().unwrap();
    let log = tmp.path().join("git.log");
    let out = run_shim(&log, &["checkout", "content/other"], false);
    assert_eq!(out.status.code(), Some(1));
    assert_eq!(String::from_utf8_lossy(&out.stderr), BLOCKED_MSG);
    assert!(out.stdout.is_empty());
    assert!(!log.exists(), "the real git must not run");
}

#[test]
fn head_moving_forms_are_blocked() {
    let tmp = tempfile::tempdir().unwrap();
    let log = tmp.path().join("git.log");
    for args in [
        &["checkout", "content/other"][..],
        &["checkout", "-"][..],
        &["checkout", "-b", "content/x"][..],
        &["checkout", "-B", "content/x"][..],
        &["checkout", "--orphan", "content/x"][..],
        &["checkout", "--detach"][..],
        &["checkout", "--detach", "main"][..],
        &["switch", "content/x"][..],
        &["switch", "-c", "content/x"][..],
        &["switch", "--detach"][..],
        &["switch", "-"][..],
    ] {
        let out = run_shim(&log, args, false);
        assert_eq!(
            out.status.code(),
            Some(1),
            "args {args:?} should be blocked"
        );
        assert_eq!(
            String::from_utf8_lossy(&out.stderr),
            BLOCKED_MSG,
            "{args:?}"
        );
    }
    assert!(!log.exists(), "no blocked form may run the real git");
}

#[test]
fn non_checkout_commands_pass_through() {
    let tmp = tempfile::tempdir().unwrap();
    let log = tmp.path().join("git.log");
    for (args, expected) in [
        (&["status"][..], vec!["status"]),
        (&["add", "-A"][..], vec!["add", "-A"]),
        (&["commit", "-m", "hi"][..], vec!["commit", "-m", "hi"]),
        (
            &["fetch", "origin", "main"][..],
            vec!["fetch", "origin", "main"],
        ),
        (&["merge", "origin/main"][..], vec!["merge", "origin/main"]),
        // `push` is not here: the shim denies it (the app shares changes, the agent doesn't).
    ] {
        std::fs::remove_file(&log).ok();
        let out = run_shim(&log, args, false);
        assert_eq!(out.status.code(), Some(0), "args {args:?}");
        assert!(out.stderr.is_empty(), "args {args:?}");
        assert_eq!(logged(&log), expected, "args {args:?}");
        assert_eq!(
            String::from_utf8_lossy(&out.stdout),
            format!("{}\n", expected.join("\n")),
            "stdout must pass through for {args:?}"
        );
    }
}

#[test]
fn path_only_checkout_does_not_move_head_and_passes_through() {
    let tmp = tempfile::tempdir().unwrap();
    let log = tmp.path().join("git.log");
    for (args, expected) in [
        (
            &["checkout", "--", "content/file.md"][..],
            vec!["checkout", "--", "content/file.md"],
        ),
        (
            &["checkout", "main", "--", "file.md"][..],
            vec!["checkout", "main", "--", "file.md"],
        ),
        (
            &["checkout", "origin/main", "--", "file.md"][..],
            vec!["checkout", "origin/main", "--", "file.md"],
        ),
        (
            &["checkout", "-p", "--", "content/file.md"][..],
            vec!["checkout", "-p", "--", "content/file.md"],
        ),
        (
            &["checkout", "--ours", "--", "content/file.md"][..],
            vec!["checkout", "--ours", "--", "content/file.md"],
        ),
    ] {
        std::fs::remove_file(&log).ok();
        let out = run_shim(&log, args, false);
        assert_eq!(out.status.code(), Some(0), "args {args:?} must be allowed");
        assert_eq!(logged(&log), expected, "args {args:?}");
    }
}

#[test]
fn checkout_is_allowed_with_the_allow_env() {
    let tmp = tempfile::tempdir().unwrap();
    let log = tmp.path().join("git.log");
    let out = run_shim(&log, &["checkout", "content/other"], true);
    assert_eq!(out.status.code(), Some(0));
    assert_eq!(logged(&log), vec!["checkout", "content/other"]);
}

#[test]
fn exit_code_and_stdout_pass_through_faithfully() {
    let tmp = tempfile::tempdir().unwrap();
    let log = tmp.path().join("git.log");
    let mut cmd = Command::new(orso());
    cmd.arg("git-shim").arg("--").args(["status"]);
    cmd.env("ORSO_REAL_GIT", fake_git());
    cmd.env("FAKE_GIT_LOG", &log);
    cmd.env("FAKE_GIT_EXIT", "3");
    let out = cmd.output().unwrap();
    assert_eq!(out.status.code(), Some(3));
    assert_eq!(String::from_utf8_lossy(&out.stdout), "status\n");
    assert_eq!(logged(&log), vec!["status"]);
}

#[test]
fn switch_without_arguments_is_not_head_moving() {
    // A bare `git switch` errors without moving HEAD; it must not be blocked.
    let tmp = tempfile::tempdir().unwrap();
    let log = tmp.path().join("git.log");
    let out = run_shim(&log, &["switch"], false);
    assert_eq!(out.status.code(), Some(0));
    assert_eq!(logged(&log), vec!["switch"]);
}

/// Chat agents get `ORSO_REAL_GIT` (an absolute path) and the daemon's `git` launcher
/// first on `PATH`.
#[test]
fn chat_agent_env_sets_real_git_and_prepends_the_shim() {
    use orso::state::AppState;

    let tmp = tempfile::tempdir().unwrap();
    let projects = tmp.path().join("projects");
    std::fs::create_dir_all(&projects).unwrap();
    let config = Config {
        projects_dir: projects.clone(),
        hook_exe: Some(PathBuf::from(orso())),
        ..Default::default()
    };
    let st = AppState::with_scaffold_install(config, false);
    let env: std::collections::HashMap<String, String> =
        orso::http::chat::agent_env(&st, "p1").into_iter().collect();

    let real_git = env.get("ORSO_REAL_GIT").expect("ORSO_REAL_GIT");
    assert!(real_git.contains('/') || real_git == "git", "{real_git}");

    let path = env.get("PATH").expect("PATH");
    let shim_dir = projects.join(".orso").join("bin");
    assert!(
        path.starts_with(&format!("{}:", shim_dir.display())),
        "shim dir should lead PATH: {path}"
    );
    let launcher = shim_dir.join("git");
    assert!(
        launcher.is_file(),
        "launcher missing: {}",
        launcher.display()
    );
    assert_eq!(env.get("ORSO_PROJECT").map(String::as_str), Some("p1"));
}

// --- Managed git (#295): the assistant's git runs the managed git the daemon installed ------

mod managed {
    use std::os::unix::fs::PermissionsExt;
    use std::path::{Path, PathBuf};
    use std::process::Command;

    use flate2::write::GzEncoder;
    use flate2::Compression;
    use orso::config::Config;
    use orso::runtime::{RuntimeId, RuntimeTarget};
    use orso::state::AppState;
    use serde_json::json;
    use sha2::{Digest, Sha256};

    pub const GIT_VERSION: &str = "2.56.1";

    /// Tests that set the process-wide git run one at a time.
    pub static PROCESS_GIT: tokio::sync::Mutex<()> = tokio::sync::Mutex::const_new(());

    /// The system git, as an absolute path, so the fake never finds itself on `PATH`.
    pub fn system_git() -> PathBuf {
        std::env::var_os("PATH")
            .into_iter()
            .flat_map(|path| std::env::split_paths(&path).collect::<Vec<_>>())
            .map(|dir| dir.join("git"))
            .find(|candidate| {
                candidate
                    .metadata()
                    .is_ok_and(|m| m.is_file() && m.permissions().mode() & 0o111 != 0)
            })
            .expect("a system git on PATH")
    }

    /// `bin/git` of the fake archive: logs `pwd -P`, `GIT_EXEC_PATH` (set only by the launcher)
    /// and its arguments, then runs the system git without the launcher's three variables.
    fn fake_git_script(log: &Path) -> String {
        format!(
            "#!/bin/sh\n\
             if [ \"$1\" = \"--version\" ]; then echo \"git version {GIT_VERSION}\"; exit 0; fi\n\
             printf '%s\\t%s\\t%s\\n' \"$(pwd -P)\" \"${{GIT_EXEC_PATH:-}}\" \"$*\" >> '{log}'\n\
             unset GIT_EXEC_PATH GIT_TEMPLATE_DIR GIT_CONFIG_SYSTEM\n\
             exec '{git}' \"$@\"\n",
            log = log.display(),
            git = system_git().display(),
        )
    }

    /// A dugite-native-shaped archive holding the fake `bin/git`.
    fn git_archive(script: &str) -> Vec<u8> {
        let mut gz = GzEncoder::new(Vec::new(), Compression::fast());
        {
            let mut tar = tar::Builder::new(&mut gz);
            for (name, data, mode) in [
                ("./bin/git", script.as_bytes(), 0o755),
                (
                    "./etc/gitconfig",
                    b"[include]\n  path=/etc/gitconfig\n",
                    0o644,
                ),
            ] {
                let mut header = tar::Header::new_gnu();
                header.set_size(data.len() as u64);
                header.set_mode(mode);
                header.set_cksum();
                tar.append_data(&mut header, name, data).unwrap();
            }
            tar.into_inner().unwrap();
        }
        gz.finish().unwrap()
    }

    /// Serves `bytes` at any path.
    async fn serve(bytes: Vec<u8>) -> String {
        let listener = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap();
        let addr = listener.local_addr().unwrap();
        let app = axum::Router::new().fallback(move || {
            let bytes = bytes.clone();
            async move { bytes }
        });
        tokio::spawn(async move { axum::serve(listener, app).await.unwrap() });
        format!("http://{addr}")
    }

    /// A daemon on a Mac (through the test seam) whose managed git is installed from a fake
    /// archive, with startup having picked the installed launcher.
    pub struct ManagedGit {
        pub tmp: tempfile::TempDir,
        pub projects: PathBuf,
        pub log: PathBuf,
        pub launcher: PathBuf,
        pub state: AppState,
        _lock: tokio::sync::MutexGuard<'static, ()>,
    }

    impl ManagedGit {
        pub async fn installed(
            install: bool,
            devserver: orso::devserver::DevServerOptions,
        ) -> Self {
            let lock_guard = PROCESS_GIT.lock().await;
            let tmp = tempfile::tempdir().unwrap();
            let root = std::fs::canonicalize(tmp.path()).unwrap();
            let projects = root.join("projects");
            std::fs::create_dir_all(&projects).unwrap();
            let runtime_dir = root.join("runtimes");
            let log = root.join("fake-git.log");
            let bytes = git_archive(&fake_git_script(&log));
            let base = serve(bytes.clone()).await;
            let artifact = json!({
                "asset": "fake-git.tar.gz",
                "url": format!("{base}/fake-git.tar.gz"),
                "assetSha256": format!("{:x}", Sha256::digest(&bytes)),
                "downloadBytes": bytes.len(),
                "installedBytes": bytes.len() * 4,
                "executable": "bin/git",
                "stripComponents": 0,
                "format": "tar.gz",
            });
            let lock = root.join("agent-runtime.lock.json");
            std::fs::write(
                &lock,
                json!({
                    "schemaVersion": 1,
                    "runtimes": { "git": {
                        "version": GIT_VERSION,
                        "artifacts": { "darwin-arm64": artifact, "darwin-x64": artifact },
                    }}
                })
                .to_string(),
            )
            .unwrap();
            let config = Config {
                projects_dir: projects.clone(),
                hook_exe: Some(PathBuf::from(super::orso())),
                runtime_dir: runtime_dir.clone(),
                runtime_lock: Some(lock),
                runtime_target: Some(RuntimeTarget::DarwinArm64),
                runtime_base_url: None,
                ..Default::default()
            };
            // Install before the daemon under test starts, as when git is already on the Mac.
            let installer = AppState::with_scaffold_install(config.clone(), false);
            installer.runtimes.download(RuntimeId::Git).await.unwrap();
            let state = AppState::with_options(config, install, devserver);
            orso::composition::start_managed_git(&state);
            let launcher = runtime_dir
                .join("git")
                .join(GIT_VERSION)
                .join("orso-bin/git");
            assert_eq!(
                orso::git::current_git_bin(),
                orso::git::GitBin::Managed(launcher.clone()),
                "startup must pick the installed launcher"
            );
            Self {
                tmp,
                projects,
                log,
                launcher,
                state,
                _lock: lock_guard,
            }
        }

        /// The folder holding the launcher: what goes on `PATH` for managed git.
        pub fn launcher_dir(&self) -> PathBuf {
            self.launcher.parent().unwrap().to_path_buf()
        }

        /// The fake git's calls whose working folder was `repo`: `(GIT_EXEC_PATH, args)`.
        pub fn calls_in(&self, repo: &Path) -> Vec<(String, String)> {
            std::fs::read_to_string(&self.log)
                .unwrap_or_default()
                .lines()
                .filter_map(|line| {
                    let mut parts = line.splitn(3, '\t');
                    let (dir, exec_path, args) = (parts.next()?, parts.next()?, parts.next()?);
                    (Path::new(dir) == repo).then(|| (exec_path.to_string(), args.to_string()))
                })
                .collect()
        }
    }

    impl Drop for ManagedGit {
        fn drop(&mut self) {
            orso::git::set_git_bin(orso::git::GitBin::System);
        }
    }

    /// A committed repo with its own author, made with the system git.
    pub fn repo(dir: &Path) -> PathBuf {
        std::fs::create_dir_all(dir).unwrap();
        for args in [
            &["init", "-q", "-b", "main"][..],
            &["config", "user.name", "Test"][..],
            &["config", "user.email", "test@example.com"][..],
            &["config", "commit.gpgsign", "false"][..],
            &["config", "core.hooksPath", "/dev/null"][..],
        ] {
            let out = Command::new(system_git())
                .args(args)
                .current_dir(dir)
                .output()
                .unwrap();
            assert!(out.status.success(), "git {args:?}: {out:?}");
        }
        std::fs::canonicalize(dir).unwrap()
    }

    /// The position of `dir` in a `PATH` value.
    pub fn position(path: &str, dir: &Path) -> Option<usize> {
        std::env::split_paths(path).position(|entry| entry == dir)
    }
}

/// F4.3, end to end: the assistant's `git status` and `git commit`, run through the real shim
/// launcher with the environment a chat gets, run the managed git and succeed.
#[tokio::test]
async fn the_assistants_git_status_and_commit_run_the_managed_git() {
    let git =
        managed::ManagedGit::installed(false, orso::devserver::DevServerOptions::disabled()).await;
    let env = orso::http::chat::agent_env(&git.state, "site");
    let shim = git.projects.join(".orso/bin/git");
    let repo = managed::repo(&git.tmp.path().join("work"));
    std::fs::write(repo.join("index.md"), "hello from the assistant\n").unwrap();

    let assistant_git = |args: &[&str]| {
        let out = Command::new(&shim)
            .args(args)
            .envs(env.iter().map(|(k, v)| (k.as_str(), v.as_str())))
            .current_dir(&repo)
            .output()
            .unwrap();
        assert!(
            out.status.success(),
            "the assistant's `git {}` failed: {}",
            args.join(" "),
            String::from_utf8_lossy(&out.stderr)
        );
        String::from_utf8_lossy(&out.stdout).into_owned()
    };
    assistant_git(&["add", "-A"]);
    let status = assistant_git(&["status", "--porcelain"]);
    assert_eq!(status, "A  index.md\n");
    assistant_git(&["commit", "-q", "-m", "Edit by the assistant"]);

    let exec_path = git
        .launcher_dir()
        .parent()
        .unwrap()
        .join("libexec/git-core")
        .to_string_lossy()
        .into_owned();
    let calls = git.calls_in(&repo);
    for args in ["status --porcelain", "commit -q -m Edit by the assistant"] {
        assert!(
            calls.contains(&(exec_path.clone(), args.to_string())),
            "`git {args}` did not run the managed git through its launcher: {calls:?}"
        );
    }
    let subject = Command::new(managed::system_git())
        .args(["log", "-1", "--format=%s"])
        .current_dir(&repo)
        .output()
        .unwrap();
    assert_eq!(
        String::from_utf8_lossy(&subject.stdout),
        "Edit by the assistant\n"
    );
}

/// F4.3: the shim execs the git it is handed (the managed git launcher), never the first `git`
/// on `PATH`.
#[tokio::test]
async fn the_shim_execs_the_managed_git_launcher_not_the_first_git_on_path() {
    let git =
        managed::ManagedGit::installed(false, orso::devserver::DevServerOptions::disabled()).await;
    let tripwire_dir = git.tmp.path().join("tripwire");
    std::fs::create_dir_all(&tripwire_dir).unwrap();
    let tripwire_log = git.tmp.path().join("tripwire.log");
    let tripwire = tripwire_dir.join("git");
    std::fs::write(
        &tripwire,
        format!(
            "#!/bin/sh\necho \"$*\" >> '{}'\nexit 0\n",
            tripwire_log.display()
        ),
    )
    .unwrap();
    std::fs::set_permissions(
        &tripwire,
        <std::fs::Permissions as std::os::unix::fs::PermissionsExt>::from_mode(0o755),
    )
    .unwrap();
    let repo = managed::repo(&git.tmp.path().join("work"));
    let path = std::env::join_paths(
        std::iter::once(tripwire_dir)
            .chain(std::env::split_paths(&std::env::var_os("PATH").unwrap())),
    )
    .unwrap();

    let out = Command::new(orso())
        .args(["git-shim", "--", "status", "--porcelain"])
        .env("ORSO_REAL_GIT", &git.launcher)
        .env("PATH", path)
        .current_dir(&repo)
        .output()
        .unwrap();

    assert!(out.status.success(), "{out:?}");
    assert!(
        git.calls_in(&repo)
            .iter()
            .any(|(_, args)| args == "status --porcelain"),
        "the managed git did not run: {:?}",
        git.calls_in(&repo)
    );
    assert!(
        !tripwire_log.exists(),
        "the first git on PATH ran: {:?}",
        std::fs::read_to_string(&tripwire_log)
    );
}

/// F4.2: a chat finds the shim first, and managed git's launcher folder before `/usr/bin`.
#[tokio::test]
async fn a_chats_path_has_the_shim_first_then_managed_git_before_usr_bin() {
    let git =
        managed::ManagedGit::installed(false, orso::devserver::DevServerOptions::disabled()).await;

    let env: std::collections::HashMap<String, String> =
        orso::http::chat::agent_env(&git.state, "site")
            .into_iter()
            .collect();

    let path = env.get("PATH").expect("PATH");
    assert_eq!(
        managed::position(path, &git.projects.join(".orso/bin")),
        Some(0),
        "{path}"
    );
    let launcher = managed::position(path, &git.launcher_dir()).expect("no managed git");
    let system = managed::position(path, Path::new("/usr/bin")).expect("no /usr/bin");
    assert!(launcher < system, "managed git after /usr/bin: {path}");
}

/// F4.2: `npm install` and the dev server find managed git's launcher folder before `/usr/bin`.
#[tokio::test]
async fn npm_install_and_the_dev_server_find_managed_git_before_usr_bin() {
    let seen = tempfile::tempdir().unwrap();
    let devserver_path = seen.path().join("devserver-path");
    let devserver = orso::devserver::DevServerOptions::custom({
        let devserver_path = devserver_path.clone();
        move |_| {
            let mut command = tokio::process::Command::new("/bin/sh");
            command.arg("-c").arg(format!(
                "printf %s \"$PATH\" > '{}'; sleep 30",
                devserver_path.display()
            ));
            command
        }
    });
    let git = managed::ManagedGit::installed(true, devserver).await;
    // A site whose install command writes down the `PATH` it was given. orso runs any install
    // command (`npm install` by default) the same way, with the same `PATH`, and sets the dev
    // server's `PATH` on whatever command its launcher builds. The test's own `PATH` has no
    // managed git, so inheriting it can't pass this test.
    let install_path = seen.path().join("install-path");
    let source = managed::repo(&git.tmp.path().join("source"));
    std::fs::write(source.join("package.json"), "{}\n").unwrap();
    std::fs::write(
        source.join("orso.yml"),
        format!(
            "install: printf %s \"$PATH\" > '{}'\n",
            install_path.display()
        ),
    )
    .unwrap();
    let commit = Command::new(managed::system_git())
        .args(["add", "-A"])
        .current_dir(&source)
        .status()
        .unwrap()
        .success()
        && Command::new(managed::system_git())
            .args(["commit", "-q", "-m", "site"])
            .current_dir(&source)
            .status()
            .unwrap()
            .success();
    assert!(commit);

    let info = git
        .state
        .projects
        .create_from(
            "Site",
            orso::projects::Source::Clone {
                repo: "test/site".into(),
                url: source.to_string_lossy().into_owned(),
                env: Vec::new(),
            },
            &orso::git::Identity::orso(),
        )
        .await
        .unwrap();
    git.state.devservers.start(&info.id).await.unwrap();
    let devserver_seen = tokio::time::timeout(std::time::Duration::from_secs(10), async {
        loop {
            match std::fs::read_to_string(&devserver_path) {
                Ok(path) if !path.is_empty() => return path,
                _ => tokio::time::sleep(std::time::Duration::from_millis(20)).await,
            }
        }
    })
    .await
    .expect("the dev server never started");
    git.state.devservers.shutdown().await;

    let install_seen = std::fs::read_to_string(&install_path).expect("install never ran");
    for (what, path) in [
        ("npm install", install_seen),
        ("dev server", devserver_seen),
    ] {
        let launcher = managed::position(&path, &git.launcher_dir())
            .unwrap_or_else(|| panic!("{what}: no managed git: {path}"));
        let system = managed::position(&path, Path::new("/usr/bin"))
            .unwrap_or_else(|| panic!("{what}: no /usr/bin: {path}"));
        assert!(
            launcher < system,
            "{what}: managed git after /usr/bin: {path}"
        );
    }
}

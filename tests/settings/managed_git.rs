//! Managed git, slice 1 (#293): the daemon downloads its own git when it starts, answers
//! `git_not_ready` while it can't run git, then runs git through the launcher the install writes.
//!
//! Uses the test seam (`ORSO_RUNTIME_LOCK`, `ORSO_RUNTIME_TARGET`) with a fake git archive, so it
//! runs on any OS. The fake git logs `pwd -P`, `GIT_EXEC_PATH` and its arguments, then runs the
//! system git, so each check reads only the log lines for its own temporary repo.

use std::collections::BTreeMap;
use std::ffi::OsString;
use std::net::SocketAddr;
use std::os::unix::fs::PermissionsExt;
use std::path::{Path, PathBuf};
use std::sync::atomic::{AtomicUsize, Ordering};
use std::sync::Arc;
use std::time::Duration;

use axum::body::Body;
use axum::extract::State as AxumState;
use axum::http::{header, Request, StatusCode};
use axum::response::Response;
use axum::routing::get;
use axum::Router;
use flate2::write::GzEncoder;
use flate2::Compression;
use futures_util::StreamExt;
use http_body_util::BodyExt;
use orso::config::Config;
use orso::runtime::descriptors::{write_manifest, InstallFile, InstallManifest};
use orso::runtime::{RuntimeId, RuntimePhaseKind, RuntimeTarget};
use orso::state::AppState;
use serde_json::{json, Value};
use sha2::{Digest, Sha256};
use tar::{Builder, Header};
use tokio::io::{AsyncBufReadExt, BufReader};
use tokio::sync::watch;
use tokio_tungstenite::tungstenite::client::IntoClientRequest;
use tokio_tungstenite::tungstenite::Message;
use tower::ServiceExt;

const TOKEN: &str = "abc123";
const GIT_VERSION: &str = "2.56.1";
const ARCHIVE: &str = "fake-git.tar.gz";

fn sha(bytes: &[u8]) -> String {
    let mut hasher = Sha256::new();
    hasher.update(bytes);
    format!("{:x}", hasher.finalize())
}

/// The system git, as an absolute path, so the fake never finds itself on `PATH`.
fn system_git() -> PathBuf {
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

/// `bin/git` of the fake archive: logs `pwd -P`, `GIT_EXEC_PATH` and its arguments, drops the
/// three variables the launcher sets (they point into this fake tree), then runs the system git.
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

/// A dugite-native-shaped archive: `./bin/git`, `./etc/gitconfig`, a template, and links the
/// installer must not unpack as links.
fn git_archive(script: &str) -> Vec<u8> {
    let mut gz = GzEncoder::new(Vec::new(), Compression::fast());
    {
        let mut tar = Builder::new(&mut gz);
        for (name, data, mode) in [
            ("./bin/git", script.as_bytes().to_vec(), 0o755),
            (
                "./etc/gitconfig",
                b"[include]\n  path=/etc/gitconfig\n".to_vec(),
                0o644,
            ),
            (
                "./share/git-core/templates/description",
                b"Unnamed repository\n".to_vec(),
                0o644,
            ),
        ] {
            let mut header = Header::new_gnu();
            header.set_size(data.len() as u64);
            header.set_mode(mode);
            header.set_cksum();
            tar.append_data(&mut header, name, data.as_slice()).unwrap();
        }
        for (name, target) in [
            ("./libexec/git-core/git-add", "git"),
            ("./libexec/git-core/git-upload-pack", "git"),
        ] {
            let mut header = Header::new_gnu();
            header.set_entry_type(tar::EntryType::Symlink);
            header.set_size(0);
            header.set_mode(0o777);
            tar.append_link(&mut header, name, target).unwrap();
        }
        tar.into_inner().unwrap();
    }
    gz.finish().unwrap()
}

/// A runtime lock that pins only git, at `url`, for both macOS targets.
fn git_lock(bytes: &[u8], url: &str) -> Value {
    let artifact = json!({
        "asset": ARCHIVE,
        "url": url,
        "assetSha256": sha(bytes),
        "downloadBytes": bytes.len(),
        "installedBytes": bytes.len() * 4,
        "executable": "bin/git",
        "stripComponents": 0,
        "format": "tar.gz",
    });
    json!({
        "schemaVersion": 1,
        "runtimes": {
            "git": {
                "version": GIT_VERSION,
                "artifacts": { "darwin-arm64": artifact, "darwin-x64": artifact },
            }
        }
    })
}

/// Serves the archive, but holds every response until the test opens the gate.
#[derive(Clone)]
struct GatedArchive {
    bytes: Arc<Vec<u8>>,
    open: watch::Receiver<bool>,
    hits: Arc<AtomicUsize>,
}

async fn gated(AxumState(stub): AxumState<GatedArchive>) -> Response {
    stub.hits.fetch_add(1, Ordering::SeqCst);
    let mut open = stub.open.clone();
    let _ = open.wait_for(|open| *open).await;
    Response::new(Body::from(stub.bytes.as_ref().clone()))
}

async fn serve_archive(stub: GatedArchive) -> String {
    let app = Router::new().fallback(get(gated)).with_state(stub);
    let listener = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap();
    let addr: SocketAddr = listener.local_addr().unwrap();
    tokio::spawn(async move {
        let _ = axum::serve(listener, app).await;
    });
    format!("http://{addr}")
}

/// Serves `bytes` at any path, at once.
async fn serve_now(bytes: Vec<u8>) -> String {
    let (open_tx, open) = watch::channel(true);
    std::mem::forget(open_tx);
    serve_archive(GatedArchive {
        bytes: Arc::new(bytes),
        open,
        hits: Arc::default(),
    })
    .await
}

/// A committed repo registered as project `site`, the way the registry stores it.
fn seed_project(projects: &Path) -> PathBuf {
    let repo = projects.join("site");
    std::fs::create_dir_all(&repo).unwrap();
    let git = |args: &[&str]| {
        let out = std::process::Command::new(system_git())
            .args([
                "-c",
                "commit.gpgsign=false",
                "-c",
                "core.hooksPath=/dev/null",
            ])
            .args(args)
            .current_dir(&repo)
            .output()
            .unwrap();
        assert!(out.status.success(), "git {args:?}: {out:?}");
    };
    git(&["init", "-q", "-b", "main"]);
    git(&["config", "user.name", "Test"]);
    git(&["config", "user.email", "test@example.com"]);
    std::fs::write(repo.join("index.md"), "hello\n").unwrap();
    git(&["add", "-A"]);
    git(&["commit", "-q", "-m", "first page"]);
    let state = projects.join(".orso");
    std::fs::create_dir_all(&state).unwrap();
    std::fs::write(
        state.join("projects.json"),
        json!([{ "id": "site", "name": "Site", "port": 0 }]).to_string(),
    )
    .unwrap();
    std::fs::canonicalize(repo).unwrap()
}

/// Log lines the fake git wrote while its working folder was `repo`: `(GIT_EXEC_PATH, args)`.
fn calls_in(log: &Path, repo: &Path) -> Vec<(String, String)> {
    std::fs::read_to_string(log)
        .unwrap_or_default()
        .lines()
        .filter_map(|line| {
            let mut parts = line.splitn(3, '\t');
            let pwd = parts.next()?;
            let exec_path = parts.next()?;
            let args = parts.next()?;
            (Path::new(pwd) == repo).then(|| (exec_path.to_string(), args.to_string()))
        })
        .collect()
}

async fn wait_for_events(
    ws: &mut tokio_tungstenite::WebSocketStream<
        tokio_tungstenite::MaybeTlsStream<tokio::net::TcpStream>,
    >,
    mut done: impl FnMut(&Value) -> bool,
) {
    let wait = async {
        while let Some(message) = ws.next().await {
            if let Ok(Message::Text(text)) = message {
                let event: Value = serde_json::from_str(text.as_str()).unwrap();
                if done(&event) {
                    return;
                }
            }
        }
        panic!("the event stream closed");
    };
    tokio::time::timeout(Duration::from_secs(60), wait)
        .await
        .expect("timed out waiting for git to become ready");
}

#[tokio::test]
async fn daemon_downloads_git_then_runs_it_through_the_launcher() {
    let tmp = tempfile::tempdir().unwrap();
    let projects = tmp.path().join("projects");
    let runtime_dir = tmp.path().join("runtimes");
    std::fs::create_dir_all(&runtime_dir).unwrap();
    let log = tmp.path().join("fake-git.log");
    let repo = seed_project(&projects);

    let bytes = git_archive(&fake_git_script(&log));
    let (gate, open) = watch::channel(false);
    let hits = Arc::new(AtomicUsize::new(0));
    let base = serve_archive(GatedArchive {
        bytes: Arc::new(bytes.clone()),
        open,
        hits: hits.clone(),
    })
    .await;
    let lock = tmp.path().join("agent-runtime.lock.json");
    std::fs::write(
        &lock,
        git_lock(&bytes, &format!("{base}/{ARCHIVE}")).to_string(),
    )
    .unwrap();
    // A tripwire git first on the daemon's search path records any git run from `PATH`.
    let tripwire_log = tmp.path().join("tripwire-git.log");
    let tripwire = tmp.path().join("tripwire");
    std::fs::create_dir_all(&tripwire).unwrap();
    std::fs::write(tripwire.join("git"), fake_git_script(&tripwire_log)).unwrap();
    std::fs::set_permissions(tripwire.join("git"), std::fs::Permissions::from_mode(0o755)).unwrap();
    let mut search_path = vec![tripwire];
    search_path.extend(std::env::split_paths(
        &std::env::var_os("PATH").unwrap_or_default(),
    ));

    // 1. Start the daemon with git missing.
    let mut child = tokio::process::Command::new(env!("CARGO_BIN_EXE_orso"))
        .args(["serve", "--port", "0", "--token", TOKEN, "--projects-dir"])
        .arg(&projects)
        .arg("--agents-config")
        .arg(tmp.path().join("agents.json"))
        .env("ORSO_RUNTIME_DIR", &runtime_dir)
        .env("ORSO_RUNTIME_LOCK", &lock)
        .env("ORSO_RUNTIME_TARGET", "darwin-arm64")
        .env("PATH", std::env::join_paths(&search_path).unwrap())
        .env_remove("ORSO_RUNTIME_BASE")
        .stdout(std::process::Stdio::piped())
        .kill_on_drop(true)
        .spawn()
        .unwrap();
    let mut lines = BufReader::new(child.stdout.take().unwrap()).lines();
    let ready = tokio::time::timeout(Duration::from_secs(120), async {
        while let Some(line) = lines.next_line().await.unwrap() {
            if let Some(rest) = line.strip_prefix("orso ready: http://") {
                return rest.split('/').next().unwrap().to_string();
            }
        }
        panic!("orso exited before it was ready");
    })
    .await
    .expect("orso ready");
    let port = ready.rsplit(':').next().unwrap();
    let origin = format!("127.0.0.1:{port}");

    let mut request = format!("ws://{origin}/ws/events")
        .into_client_request()
        .unwrap();
    request
        .headers_mut()
        .insert("authorization", format!("Bearer {TOKEN}").parse().unwrap());
    let (mut ws, _) = tokio_tungstenite::connect_async(request).await.unwrap();

    // The download started on its own: the archive server has been asked for it.
    tokio::time::timeout(Duration::from_secs(30), async {
        while hits.load(Ordering::SeqCst) == 0 {
            tokio::time::sleep(Duration::from_millis(20)).await;
        }
    })
    .await
    .expect("the daemon never asked for the git archive");

    // 2. An action that needs git answers `git_not_ready`, and runs no git.
    let client = reqwest::Client::new();
    let checkpoints = || {
        client
            .get(format!("http://{origin}/api/checkpoints?project=site"))
            .bearer_auth(TOKEN)
            .send()
    };
    let res = checkpoints().await.unwrap();
    let status = res.status();
    let body: Value = res.json().await.unwrap();
    // Only the action's own git counts: startup cleanups outside `git.rs` (`worktree prune`)
    // still run plain `git` until slice 2 moves them onto the process-wide git.
    let action_git: Vec<_> = [calls_in(&tripwire_log, &repo), calls_in(&log, &repo)]
        .concat()
        .into_iter()
        .filter(|(_, args)| {
            args.split_whitespace()
                .any(|a| a == "log" || a == "rev-parse")
        })
        .collect();
    assert_eq!(
        (status, body["error"]["code"].clone(), action_git),
        (
            StatusCode::SERVICE_UNAVAILABLE,
            Value::from("git_not_ready"),
            vec![]
        ),
        "{body}"
    );

    // 3. Wait for the `setup.runtime` event saying git is ready, and for `git.ready`.
    gate.send(true).unwrap();
    let (mut runtime_ready, mut git_ready) = (false, false);
    wait_for_events(&mut ws, |event| {
        if event["type"] == "setup.runtime" && event["runtime"] == "git" {
            runtime_ready |= event["phase"] == "ready";
        }
        git_ready |= event["type"] == "git.ready";
        runtime_ready && git_ready
    })
    .await;

    // 4. The same action succeeds, and the fake git's log shows the launcher ran it.
    let res = checkpoints().await.unwrap();
    assert_eq!(res.status(), StatusCode::OK);
    let body: Value = res.json().await.unwrap();
    assert_eq!(body["checkpoints"][0]["summary"], "first page", "{body}");
    let exec_path = std::fs::canonicalize(&runtime_dir)
        .unwrap()
        .join("git")
        .join(GIT_VERSION)
        .join("libexec/git-core");
    let calls = calls_in(&log, &repo);
    assert!(
        calls.iter().any(|(path, args)| Path::new(path) == exec_path
            && args.split_whitespace().any(|a| a == "log")),
        "no launcher-run `git log` for {} in {calls:?}",
        repo.display()
    );

    let _ = child.kill().await;
}

// --- The "git is ready" subscriber ------------------------------------------------------

/// Tests in this binary that set the process-wide git run one at a time.
static PROCESS_GIT: tokio::sync::Mutex<()> = tokio::sync::Mutex::const_new(());

/// Puts the process back on the system git when a test that changed it ends, even by panic.
struct RestoreSystemGit;

impl Drop for RestoreSystemGit {
    fn drop(&mut self) {
        orso::git::set_git_bin(orso::git::GitBin::System);
    }
}

#[tokio::test]
async fn while_git_downloads_every_git_helper_answers_git_not_ready() {
    let _git = PROCESS_GIT.lock().await;
    let tmp = tempfile::tempdir().unwrap();
    let repo = seed_project(&tmp.path().join("projects"));
    std::fs::write(repo.join("index.md"), "edited\n").unwrap();
    let _restore = RestoreSystemGit;
    orso::git::set_git_bin(orso::git::GitBin::NotReady);

    let paths = [PathBuf::from("index.md")];
    let results = [
        (
            "set_identity",
            orso::git::set_identity(&repo, &orso::git::Identity::orso())
                .await
                .err(),
        ),
        ("changed_paths", orso::git::changed_paths(&repo).await.err()),
        ("checkpoint", orso::git::checkpoint(&repo, "x").await.err()),
        (
            "checkpoint_paths",
            orso::git::checkpoint_paths(&repo, "x", &paths).await.err(),
        ),
        (
            "commit_paths",
            orso::git::commit_paths(&repo, "x", &paths).await.err(),
        ),
        ("log", orso::git::log(&repo, "").await.err()),
        ("diff", orso::git::diff(&repo, "abcd", "").await.err()),
        (
            "range_diff",
            orso::git::range_diff(&repo, "HEAD", "HEAD", "").await.err(),
        ),
        ("branch_diff", orso::git::branch_diff(&repo).await.err()),
        (
            "file_log",
            orso::git::file_log(&repo, "index.md").await.err(),
        ),
        (
            "file_at",
            orso::git::file_at(&repo, "abcd", "index.md").await.err(),
        ),
        ("restore", orso::git::restore(&repo, "abcd").await.err()),
    ];
    orso::git::set_git_bin(orso::git::GitBin::System);

    let codes: Vec<(&str, Option<&str>)> = results
        .iter()
        .map(|(name, error)| (*name, error.as_ref().map(|e| e.code.as_str())))
        .collect();
    assert!(
        codes.iter().all(|(_, code)| *code == Some("git_not_ready")),
        "{codes:?}"
    );
    // Nothing ran: the edit is still uncommitted.
    assert_eq!(
        std::fs::read_to_string(repo.join("index.md")).unwrap(),
        "edited\n"
    );
}

#[tokio::test]
async fn when_git_is_ready_orso_runs_the_launcher_and_site_tools_find_it_first() {
    let _git = PROCESS_GIT.lock().await;
    let tmp = tempfile::tempdir().unwrap();
    let projects = tmp.path().join("projects");
    let runtime_dir = tmp.path().join("runtimes");
    let site = seed_project(&projects);
    std::fs::write(site.join("orso.yml"), "{}\n").unwrap();
    let bytes = git_archive(&fake_git_script(&tmp.path().join("fake-git.log")));
    let base = serve_now(bytes.clone()).await;
    let lock = tmp.path().join("agent-runtime.lock.json");
    std::fs::write(
        &lock,
        git_lock(&bytes, &format!("{base}/{ARCHIVE}")).to_string(),
    )
    .unwrap();
    // A dev server that writes down the `PATH` it was given.
    let seen_path = tmp.path().join("devserver-path");
    let devserver = orso::devserver::DevServerOptions::custom({
        let seen_path = seen_path.clone();
        move |_| {
            let mut command = tokio::process::Command::new("/bin/sh");
            command.arg("-c").arg(format!(
                "printf %s \"$PATH\" > '{}'; sleep 30",
                seen_path.display()
            ));
            command
        }
    });
    let config = Config {
        projects_dir: projects.clone(),
        runtime_dir: runtime_dir.clone(),
        runtime_lock: Some(lock),
        runtime_target: Some(RuntimeTarget::DarwinArm64),
        runtime_base_url: None,
        ..Default::default()
    };
    let state = AppState::with_options(config, false, devserver);
    let _restore = RestoreSystemGit;
    orso::git::set_git_bin(orso::git::GitBin::NotReady);
    let mut events = state.events.subscribe();
    orso::composition::start_subscribers(&state);

    state.runtimes.download(RuntimeId::Git).await.unwrap();

    let ready: Value = tokio::time::timeout(Duration::from_secs(10), async {
        loop {
            let event: Value = serde_json::from_str(&events.recv().await.unwrap()).unwrap();
            if event["type"] == "git.ready" {
                return event;
            }
        }
    })
    .await
    .expect("no git.ready event");
    assert_eq!(ready["version"], GIT_VERSION);
    let launcher = runtime_dir
        .join("git")
        .join(GIT_VERSION)
        .join("orso-bin/git");
    assert_eq!(
        orso::git::current_git_bin(),
        orso::git::GitBin::Managed(launcher.clone())
    );
    state.devservers.start("site").await.unwrap();
    let path = tokio::time::timeout(Duration::from_secs(10), async {
        loop {
            match std::fs::read_to_string(&seen_path) {
                Ok(path) if !path.is_empty() => return path,
                _ => tokio::time::sleep(Duration::from_millis(20)).await,
            }
        }
    })
    .await
    .expect("the dev server never started");
    assert!(
        std::env::split_paths(&path).any(|dir| dir == launcher.parent().unwrap()),
        "the dev server's PATH has no managed git: {path}"
    );
    state.devservers.shutdown().await;
}

const NODE_VERSION: &str = "26.13.0";
const NODE_ROOT: &str = "node-v26.13.0-darwin-arm64";

/// A Node-shaped archive (one `node-v…` folder, as nodejs.org ships it) whose `bin/node` only
/// answers `--version`.
fn node_archive() -> Vec<u8> {
    let mut gz = GzEncoder::new(Vec::new(), Compression::fast());
    {
        let mut tar = Builder::new(&mut gz);
        let node = format!("#!/bin/sh\necho v{NODE_VERSION}\n");
        let mut header = Header::new_gnu();
        header.set_size(node.len() as u64);
        header.set_mode(0o755);
        header.set_cksum();
        tar.append_data(
            &mut header,
            format!("{NODE_ROOT}/bin/node"),
            node.as_bytes(),
        )
        .unwrap();
        tar.into_inner().unwrap();
    }
    gz.finish().unwrap()
}

/// Adds Node [`NODE_VERSION`], served from `base`, to `lock`.
fn pin_node(lock: &mut Value, bytes: &[u8], base: &str) {
    let artifact = json!({
        "asset": "fake-node.tar.gz",
        "url": format!("{base}/fake-node.tar.gz"),
        "assetSha256": sha(bytes),
        "downloadBytes": bytes.len(),
        "installedBytes": bytes.len() * 4,
        "executable": "bin/node",
        "root": NODE_ROOT,
        "stripComponents": 1,
        "format": "tar.gz",
    });
    lock["runtimes"]["node"] = json!({
        "version": NODE_VERSION,
        "artifacts": { "darwin-arm64": artifact, "darwin-x64": artifact },
    });
}

/// An already installed managed Node `version`, as an earlier orso left it.
fn install_old_node(runtime_dir: &Path, version: &str) -> PathBuf {
    let root = runtime_dir.join("node").join(version);
    let node = root.join("bin/node");
    std::fs::create_dir_all(node.parent().unwrap()).unwrap();
    let script = format!("#!/bin/sh\necho v{version}\n");
    std::fs::write(&node, &script).unwrap();
    std::fs::set_permissions(&node, std::fs::Permissions::from_mode(0o755)).unwrap();
    let manifest = InstallManifest {
        schema_version: 1,
        runtime: RuntimeId::Node,
        version: version.into(),
        target: "darwin-arm64".into(),
        source_url: "https://example.test/node".into(),
        installed_at: 0,
        executable: "bin/node".into(),
        files: BTreeMap::from([(
            "bin/node".into(),
            InstallFile {
                sha256: sha(script.as_bytes()),
                size: script.len() as u64,
                mode: 0o755,
            },
        )]),
    };
    write_manifest(&root, &manifest).unwrap();
    root.join("bin")
}

/// Dev-server options whose "dev server" writes the `PATH` it was given to `seen_path`.
fn path_recording_devserver(seen_path: &Path) -> orso::devserver::DevServerOptions {
    let seen_path = seen_path.to_path_buf();
    orso::devserver::DevServerOptions::custom(move |_| {
        let mut command = tokio::process::Command::new("/bin/sh");
        command.arg("-c").arg(format!(
            "printf %s \"$PATH\" > '{}'; sleep 30",
            seen_path.display()
        ));
        command
    })
}

/// Starts project `site`'s dev server and returns the `PATH` it got, then stops it.
async fn devserver_path(state: &AppState, seen_path: &Path) -> String {
    let _ = std::fs::remove_file(seen_path);
    state.devservers.start("site").await.unwrap();
    let path = tokio::time::timeout(Duration::from_secs(10), async {
        loop {
            match std::fs::read_to_string(seen_path) {
                Ok(path) if !path.is_empty() => return path,
                _ => tokio::time::sleep(Duration::from_millis(20)).await,
            }
        }
    })
    .await
    .expect("the dev server never started");
    state.devservers.stop("site").await;
    path
}

/// The dev server's `PATH` once it holds `dir`, or the last one seen after 10 seconds: the
/// refresh may land just after a download returns.
async fn devserver_path_with(state: &AppState, seen_path: &Path, dir: &Path) -> String {
    let deadline = tokio::time::Instant::now() + Duration::from_secs(10);
    loop {
        let path = devserver_path(state, seen_path).await;
        if has_dir(&path, dir) || tokio::time::Instant::now() > deadline {
            return path;
        }
        tokio::time::sleep(Duration::from_millis(50)).await;
    }
}

fn has_dir(path: &str, dir: &Path) -> bool {
    std::env::split_paths(path).any(|entry| entry == dir)
}

/// A bare repo with a Node site whose install step writes the `PATH` it was given to `seen`.
fn path_recording_repo(root: &Path, seen: &Path) -> PathBuf {
    let src = root.join("starter-src");
    std::fs::create_dir_all(&src).unwrap();
    std::fs::write(src.join("package.json"), "{}\n").unwrap();
    std::fs::write(
        src.join("orso.json"),
        json!({ "install": format!("printf %s \"$PATH\" > '{}'", seen.display()) }).to_string(),
    )
    .unwrap();
    let git = |dir: &Path, args: &[&str]| {
        let out = std::process::Command::new(system_git())
            .args([
                "-c",
                "commit.gpgsign=false",
                "-c",
                "core.hooksPath=/dev/null",
            ])
            .args(["-c", "user.name=Test", "-c", "user.email=test@example.com"])
            .args(args)
            .current_dir(dir)
            .output()
            .unwrap();
        assert!(out.status.success(), "git {args:?}: {out:?}");
    };
    git(&src, &["init", "-q", "-b", "main"]);
    git(&src, &["add", "-A"]);
    git(&src, &["commit", "-q", "-m", "starter"]);
    git(
        root,
        &["clone", "-q", "--bare", "starter-src", "starter.git"],
    );
    root.join("starter.git")
}

/// #318: on a Mac with no developer tools, git finishes downloading before Node. The site
/// tools' `PATH` was set when git became ready and never again, so `npm` was missing until a
/// restart. Node is installed here through the runtime manager, not the setup HTTP handler.
#[tokio::test]
async fn when_node_installs_after_git_is_ready_site_tools_find_managed_node() {
    let _git = PROCESS_GIT.lock().await;
    let tmp = tempfile::tempdir().unwrap();
    let projects = tmp.path().join("projects");
    let runtime_dir = tmp.path().join("runtimes");
    let site = seed_project(&projects);
    std::fs::write(site.join("orso.yml"), "{}\n").unwrap();
    let git_bytes = git_archive(&fake_git_script(&tmp.path().join("fake-git.log")));
    let git_base = serve_now(git_bytes.clone()).await;
    let node_bytes = node_archive();
    let node_base = serve_now(node_bytes.clone()).await;
    let mut lock = git_lock(&git_bytes, &format!("{git_base}/{ARCHIVE}"));
    pin_node(&mut lock, &node_bytes, &node_base);
    let lock_path = tmp.path().join("agent-runtime.lock.json");
    std::fs::write(&lock_path, lock.to_string()).unwrap();
    let seen_path = tmp.path().join("devserver-path");
    let install_seen = tmp.path().join("install-path");
    let starter = path_recording_repo(tmp.path(), &install_seen);
    let config = Config {
        projects_dir: projects.clone(),
        runtime_dir: runtime_dir.clone(),
        runtime_lock: Some(lock_path),
        runtime_target: Some(RuntimeTarget::DarwinArm64),
        runtime_base_url: None,
        ..Default::default()
    };
    let state = AppState::with_options(config, true, path_recording_devserver(&seen_path));
    let _restore = RestoreSystemGit;
    orso::git::set_git_bin(orso::git::GitBin::NotReady);
    let mut events = state.events.subscribe();
    orso::composition::start_subscribers(&state);

    // Git first: its ready subscriber sets the site tools' `PATH` while Node is still missing.
    state.runtimes.download(RuntimeId::Git).await.unwrap();
    tokio::time::timeout(Duration::from_secs(10), async {
        loop {
            let event: Value = serde_json::from_str(&events.recv().await.unwrap()).unwrap();
            if event["type"] == "git.ready" {
                return;
            }
        }
    })
    .await
    .expect("no git.ready event");
    let launcher_dir = runtime_dir.join("git").join(GIT_VERSION).join("orso-bin");
    let node_bin = runtime_dir.join("node").join(NODE_VERSION).join("bin");
    let before = devserver_path_with(&state, &seen_path, &launcher_dir).await;
    assert!(
        has_dir(&before, &launcher_dir) && !has_dir(&before, &node_bin),
        "after git.ready the dev server should have managed git and no Node yet: {before}"
    );

    // Then Node, through the runtime manager rather than `POST /api/setup/runtimes/node/download`.
    state.runtimes.download(RuntimeId::Node).await.unwrap();

    let after = devserver_path_with(&state, &seen_path, &node_bin).await;
    assert!(
        has_dir(&after, &node_bin),
        "the dev server's PATH has no managed Node after Node installed: {after}"
    );
    // The same refresh gives `npm install` its `PATH`: create a project that installs.
    state
        .projects
        .create_from(
            "Starter",
            orso::projects::Source::Clone {
                repo: "starter".into(),
                url: starter.display().to_string(),
                env: Vec::new(),
            },
            &orso::git::Identity::orso(),
        )
        .await
        .unwrap();
    let installed_with = std::fs::read_to_string(&install_seen).expect("the install never ran");
    assert!(
        has_dir(&installed_with, &node_bin),
        "npm install's PATH has no managed Node after Node installed: {installed_with}"
    );
    state.devservers.shutdown().await;
}

/// #318: a Node update downloaded outside the setup HTTP handler moves the site tools from
/// the old Node's `bin` to the new one without a restart.
#[tokio::test]
async fn when_node_updates_site_tools_move_to_the_new_node() {
    let _git = PROCESS_GIT.lock().await;
    let tmp = tempfile::tempdir().unwrap();
    let projects = tmp.path().join("projects");
    let runtime_dir = tmp.path().join("runtimes");
    let site = seed_project(&projects);
    std::fs::write(site.join("orso.yml"), "{}\n").unwrap();
    let old_bin = install_old_node(&runtime_dir, "26.12.0");
    let node_bytes = node_archive();
    let node_base = serve_now(node_bytes.clone()).await;
    let mut lock = json!({ "schemaVersion": 1, "runtimes": {} });
    pin_node(&mut lock, &node_bytes, &node_base);
    let lock_path = tmp.path().join("agent-runtime.lock.json");
    std::fs::write(&lock_path, lock.to_string()).unwrap();
    let seen_path = tmp.path().join("devserver-path");
    let config = Config {
        projects_dir: projects.clone(),
        runtime_dir: runtime_dir.clone(),
        runtime_lock: Some(lock_path),
        runtime_target: Some(RuntimeTarget::DarwinArm64),
        runtime_base_url: None,
        ..Default::default()
    };
    let state = AppState::with_options(config, false, path_recording_devserver(&seen_path));
    orso::composition::start_subscribers(&state);
    let before = devserver_path(&state, &seen_path).await;
    assert!(
        has_dir(&before, &old_bin),
        "the old Node isn't in use: {before}"
    );

    state.runtimes.download(RuntimeId::Node).await.unwrap();

    let new_bin = runtime_dir.join("node").join(NODE_VERSION).join("bin");
    let after = devserver_path_with(&state, &seen_path, &new_bin).await;
    assert!(
        has_dir(&after, &new_bin) && !has_dir(&after, &old_bin),
        "the dev server should run the new Node only: {after}"
    );
    state.devservers.shutdown().await;
}

/// #318: when the app downloads Node through `POST /api/setup/runtimes/node/download`, the site
/// tools have managed Node by the time the request answers, so the next click can create the
/// starter. No subscriber runs here: the handler does it itself.
#[tokio::test]
async fn the_node_download_request_answers_after_site_tools_have_managed_node() {
    let tmp = tempfile::tempdir().unwrap();
    let projects = tmp.path().join("projects");
    let runtime_dir = tmp.path().join("runtimes");
    let site = seed_project(&projects);
    std::fs::write(site.join("orso.yml"), "{}\n").unwrap();
    let node_bytes = node_archive();
    let node_base = serve_now(node_bytes.clone()).await;
    let mut lock = json!({ "schemaVersion": 1, "runtimes": {} });
    pin_node(&mut lock, &node_bytes, &node_base);
    let lock_path = tmp.path().join("agent-runtime.lock.json");
    std::fs::write(&lock_path, lock.to_string()).unwrap();
    let seen_path = tmp.path().join("devserver-path");
    let config = Config {
        projects_dir: projects.clone(),
        token: Some(TOKEN.into()),
        runtime_dir: runtime_dir.clone(),
        runtime_lock: Some(lock_path),
        runtime_target: Some(RuntimeTarget::DarwinArm64),
        runtime_base_url: None,
        ..Default::default()
    };
    let state = AppState::with_options(config, false, path_recording_devserver(&seen_path));

    let req = Request::builder()
        .method("POST")
        .uri("/api/setup/runtimes/node/download")
        .header(header::HOST, "localhost")
        .header(header::AUTHORIZATION, format!("Bearer {TOKEN}"))
        .body(Body::empty())
        .unwrap();
    let res = orso::http::router(state.clone())
        .oneshot(req)
        .await
        .unwrap();
    assert_eq!(res.status(), StatusCode::OK);

    let node_bin = runtime_dir.join("node").join(NODE_VERSION).join("bin");
    let path = devserver_path(&state, &seen_path).await;
    assert!(
        has_dir(&path, &node_bin),
        "the dev server's PATH has no managed Node when the download request answers: {path}"
    );
    state.devservers.shutdown().await;
}

// --- Contract: `git` in `GET /api/setup/runtimes` and `SetupStatus.git` ---------------------

fn contract_config(root: &Path, lock: Option<&Path>, search_path: OsString) -> Config {
    Config {
        projects_dir: root.join("projects"),
        token: Some(TOKEN.into()),
        search_path: Some(search_path),
        runtime_dir: root.join("runtimes"),
        runtime_base_url: None,
        runtime_lock: lock.map(Path::to_path_buf),
        runtime_target: Some(RuntimeTarget::DarwinArm64),
        ..Default::default()
    }
}

/// A directory holding an executable `git`, as the system git check looks for.
fn search_path_with_git(root: &Path) -> OsString {
    let bin = root.join("bin");
    std::fs::create_dir_all(&bin).unwrap();
    let git = bin.join("git");
    std::fs::write(&git, "#!/bin/sh\nexit 0\n").unwrap();
    std::fs::set_permissions(&git, std::fs::Permissions::from_mode(0o755)).unwrap();
    bin.into_os_string()
}

/// Puts an installed managed git (with its `orso-install.json`) into the runtime store.
fn install_git(runtime_dir: &Path, version: &str) {
    let root = runtime_dir.join("git").join(version);
    let script = format!("#!/bin/sh\necho \"git version {version}\"\n");
    for relative in ["bin/git", "orso-bin/git"] {
        let path = root.join(relative);
        std::fs::create_dir_all(path.parent().unwrap()).unwrap();
        std::fs::write(&path, &script).unwrap();
        std::fs::set_permissions(&path, std::fs::Permissions::from_mode(0o755)).unwrap();
    }
    let file = InstallFile {
        sha256: sha(script.as_bytes()),
        size: script.len() as u64,
        mode: 0o755,
    };
    let manifest = InstallManifest {
        schema_version: 1,
        runtime: RuntimeId::Git,
        version: version.into(),
        target: "darwin-arm64".into(),
        source_url: "https://example.test/git.tar.gz".into(),
        installed_at: 0,
        executable: "bin/git".into(),
        files: BTreeMap::from([
            ("bin/git".into(), file.clone()),
            ("orso-bin/git".into(), file),
        ]),
    };
    write_manifest(&root, &manifest).unwrap();
}

async fn get_json(state: AppState, uri: &str) -> Value {
    let req = Request::builder()
        .uri(uri)
        .header(header::HOST, "localhost")
        .header(header::AUTHORIZATION, format!("Bearer {TOKEN}"))
        .body(Body::empty())
        .unwrap();
    let res = orso::http::router(state).oneshot(req).await.unwrap();
    assert_eq!(res.status(), StatusCode::OK);
    let bytes = res.into_body().collect().await.unwrap().to_bytes();
    serde_json::from_slice(&bytes).unwrap()
}

fn write_git_lock(root: &Path) -> PathBuf {
    let bytes = git_archive("#!/bin/sh\n");
    let lock = root.join("agent-runtime.lock.json");
    std::fs::write(
        &lock,
        git_lock(&bytes, "https://example.test/fake-git.tar.gz").to_string(),
    )
    .unwrap();
    lock
}

#[tokio::test]
async fn runtimes_snapshot_reports_managed_git_and_its_download_size() {
    let tmp = tempfile::tempdir().unwrap();
    let lock = write_git_lock(tmp.path());
    let pinned: Value = serde_json::from_str(&std::fs::read_to_string(&lock).unwrap()).unwrap();
    let bytes = pinned["runtimes"]["git"]["artifacts"]["darwin-arm64"]["downloadBytes"].clone();
    let state = AppState::new(contract_config(
        tmp.path(),
        Some(&lock),
        search_path_with_git(tmp.path()),
    ));

    let body = get_json(state, "/api/setup/runtimes").await;

    assert_eq!(body["git"]["phase"], "notDownloaded", "{body}");
    assert_eq!(body["git"]["downloadBytes"], bytes);
    // git is not an assistant.
    assert!(body["providers"]
        .as_array()
        .unwrap()
        .iter()
        .all(|p| p["id"] != "git"));
}

#[tokio::test]
async fn setup_status_git_waits_for_managed_git_even_with_a_system_git() {
    let _git = PROCESS_GIT.lock().await;
    let tmp = tempfile::tempdir().unwrap();
    let lock = write_git_lock(tmp.path());
    let config = contract_config(tmp.path(), Some(&lock), search_path_with_git(tmp.path()));

    let missing = get_json(AppState::new(config.clone()), "/api/setup/status").await;
    assert_eq!(missing["git"], false, "{missing}");

    install_git(&tmp.path().join("runtimes"), GIT_VERSION);
    let installed = get_json(AppState::new(config.clone()), "/api/setup/status").await;
    assert_eq!(installed["git"], true, "{installed}");
    let runtimes = get_json(AppState::new(config), "/api/setup/runtimes").await;
    assert_eq!(runtimes["git"]["phase"], "ready", "{runtimes}");
    assert_eq!(runtimes["git"]["version"], GIT_VERSION);
}

#[tokio::test]
async fn setup_status_git_stays_true_while_an_older_git_runs_during_an_update() {
    let _git = PROCESS_GIT.lock().await;
    let _restore = RestoreSystemGit;
    let tmp = tempfile::tempdir().unwrap();
    let bytes = git_archive("#!/bin/sh\n");
    let (gate, open) = watch::channel(false);
    let base = serve_archive(GatedArchive {
        bytes: Arc::new(bytes.clone()),
        open,
        hits: Arc::default(),
    })
    .await;
    let lock = tmp.path().join("agent-runtime.lock.json");
    let mut pinned = git_lock(&bytes, &format!("{base}/{ARCHIVE}"));
    // The update's archive fails its checksum, so the update ends in a download error.
    for target in ["darwin-arm64", "darwin-x64"] {
        pinned["runtimes"]["git"]["artifacts"][target]["assetSha256"] = json!("00".repeat(32));
    }
    std::fs::write(&lock, pinned.to_string()).unwrap();
    install_git(&tmp.path().join("runtimes"), "2.50.0");
    let config = contract_config(tmp.path(), Some(&lock), search_path_with_git(tmp.path()));
    let state = AppState::new(config);
    orso::composition::start_managed_git(&state);

    let update = tokio::spawn({
        let runtimes = state.runtimes.clone();
        async move { runtimes.download(RuntimeId::Git).await }
    });
    tokio::time::timeout(Duration::from_secs(10), async {
        while state.runtimes.phase(RuntimeId::Git).unwrap().kind != RuntimePhaseKind::Downloading {
            tokio::time::sleep(Duration::from_millis(10)).await;
        }
    })
    .await
    .expect("the update never started");
    let downloading = get_json(state.clone(), "/api/setup/status").await["git"].clone();
    gate.send(true).unwrap();
    assert!(
        update.await.unwrap().is_err(),
        "the bad archive was accepted"
    );
    let failed = get_json(state.clone(), "/api/setup/status").await["git"].clone();

    assert_eq!((downloading, failed), (json!(true), json!(true)));
}

#[tokio::test]
async fn on_linux_the_snapshot_has_no_git_and_status_finds_the_system_one() {
    let tmp = tempfile::tempdir().unwrap();
    // The built-in lock (it pins git for macOS) and no managed-runtime target: Linux.
    let config = contract_config(tmp.path(), None, search_path_with_git(tmp.path()));
    let linux = || {
        let mut state = AppState::new(config.clone());
        state.runtime_target = None;
        state
    };

    let runtimes = get_json(linux(), "/api/setup/runtimes").await;
    assert!(runtimes["git"].is_null(), "{runtimes}");
    let status = get_json(linux(), "/api/setup/status").await;
    assert_eq!(status["git"], true, "{status}");
}

#[tokio::test]
async fn with_a_lock_that_pins_no_git_status_finds_the_system_one() {
    let tmp = tempfile::tempdir().unwrap();
    let lock = tmp.path().join("agent-runtime.lock.json");
    std::fs::write(&lock, r#"{"schemaVersion":1,"runtimes":{}}"#).unwrap();
    let config = contract_config(tmp.path(), Some(&lock), search_path_with_git(tmp.path()));

    let runtimes = get_json(AppState::new(config.clone()), "/api/setup/runtimes").await;
    assert!(runtimes["git"].is_null(), "{runtimes}");
    let status = get_json(AppState::new(config), "/api/setup/status").await;
    assert_eq!(status["git"], true, "{status}");
}

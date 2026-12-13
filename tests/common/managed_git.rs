//! A daemon that runs managed git, for the end-to-end tests of slice 2 (#294).
//!
//! Starts the real `orso` binary with the test seam (`ORSO_RUNTIME_LOCK`, `ORSO_RUNTIME_TARGET`):
//! the lock pins a fake git archive served from this process. The fake git logs `pwd -P` and its
//! arguments, then runs the system git. A tripwire `git` first on the daemon's `PATH` logs any
//! git started from `PATH` instead. Each test reads only the log lines for its own repo.
#![allow(dead_code)]

use std::net::SocketAddr;
use std::os::unix::fs::PermissionsExt;
use std::path::{Path, PathBuf};
use std::time::Duration;

use axum::body::Body;
use axum::extract::State as AxumState;
use axum::response::Response;
use axum::routing::get;
use axum::Router;
use flate2::write::GzEncoder;
use flate2::Compression;
use futures_util::StreamExt;
use serde_json::{json, Value};
use sha2::{Digest, Sha256};
use tar::{Builder, Header};
use tokio::io::{AsyncBufReadExt, BufReader};
use tokio::sync::watch;
use tokio_tungstenite::tungstenite::client::IntoClientRequest;
use tokio_tungstenite::tungstenite::Message;

pub const TOKEN: &str = "abc123";
pub const GIT_VERSION: &str = "2.56.1";
const ARCHIVE: &str = "fake-git.tar.gz";

/// The system git, as an absolute path, so neither fake finds itself on `PATH`.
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

/// Runs the system git in `dir` (test setup, never through the daemon); returns stdout.
pub fn git(dir: &Path, args: &[&str]) -> String {
    let out = std::process::Command::new(system_git())
        .args([
            "-c",
            "commit.gpgsign=false",
            "-c",
            "core.hooksPath=/dev/null",
        ])
        .args(args)
        .current_dir(dir)
        .output()
        .unwrap();
    assert!(
        out.status.success(),
        "git {args:?}: {}",
        String::from_utf8_lossy(&out.stderr)
    );
    String::from_utf8_lossy(&out.stdout).trim().to_string()
}

/// A git that logs `pwd -P` and its arguments to `log`, drops the variables the launcher sets
/// (they point into the fake tree), then runs the system git.
pub fn logging_git(log: &Path) -> String {
    format!(
        "#!/bin/sh\n\
         if [ \"$1\" = \"--version\" ]; then echo \"git version {GIT_VERSION}\"; exit 0; fi\n\
         printf '%s\\t%s\\n' \"$(pwd -P)\" \"$*\" >> '{log}'\n\
         unset GIT_EXEC_PATH GIT_TEMPLATE_DIR GIT_CONFIG_SYSTEM\n\
         exec '{git}' \"$@\"\n",
        log = log.display(),
        git = system_git().display(),
    )
}

fn sha(bytes: &[u8]) -> String {
    format!("{:x}", Sha256::digest(bytes))
}

/// A dugite-native-shaped archive whose `bin/git` is `script`.
fn git_archive(script: &str) -> Vec<u8> {
    let mut gz = GzEncoder::new(Vec::new(), Compression::fast());
    {
        let mut tar = Builder::new(&mut gz);
        for (name, data, mode) in [
            ("./bin/git", script.as_bytes().to_vec(), 0o755),
            ("./etc/gitconfig", b"".to_vec(), 0o644),
        ] {
            let mut header = Header::new_gnu();
            header.set_size(data.len() as u64);
            header.set_mode(mode);
            header.set_cksum();
            tar.append_data(&mut header, name, data.as_slice()).unwrap();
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

#[derive(Clone)]
struct Gated {
    bytes: std::sync::Arc<Vec<u8>>,
    open: watch::Receiver<bool>,
}

async fn gated(AxumState(stub): AxumState<Gated>) -> Response {
    let mut open = stub.open.clone();
    let _ = open.wait_for(|open| *open).await;
    Response::new(Body::from(stub.bytes.as_ref().clone()))
}

/// Serves `bytes` at any path once the gate opens.
async fn serve_gated(bytes: Vec<u8>, open: watch::Receiver<bool>) -> String {
    let app = Router::new().fallback(get(gated)).with_state(Gated {
        bytes: std::sync::Arc::new(bytes),
        open,
    });
    let listener = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap();
    let addr: SocketAddr = listener.local_addr().unwrap();
    tokio::spawn(async move {
        let _ = axum::serve(listener, app).await;
    });
    format!("http://{addr}")
}

/// A git repo for project `site` under `projects`, registered the way the registry stores it,
/// cloned from a bare `remote.git` beside it (so a sync has an `origin` to fetch).
pub fn seed_site(root: &Path) -> PathBuf {
    let src = root.join("src");
    std::fs::create_dir_all(&src).unwrap();
    git(&src, &["init", "-q", "-b", "main"]);
    git(&src, &["config", "user.name", "Grace"]);
    git(&src, &["config", "user.email", "grace@example.com"]);
    std::fs::write(src.join("index.html"), "<h1>Hello</h1>\n").unwrap();
    std::fs::write(
        src.join("package.json"),
        r#"{"scripts":{"build":"mkdir -p dist && cp index.html dist/index.html"}}"#,
    )
    .unwrap();
    git(&src, &["add", "-A"]);
    git(&src, &["commit", "-q", "-m", "first page"]);
    git(root, &["clone", "-q", "--bare", "src", "remote.git"]);
    let projects = root.join("projects");
    std::fs::create_dir_all(&projects).unwrap();
    git(&projects, &["clone", "-q", "../remote.git", "site"]);
    let site = projects.join("site");
    git(&site, &["config", "user.name", "Ada"]);
    git(&site, &["config", "user.email", "ada@example.com"]);
    let state = projects.join(".orso");
    std::fs::create_dir_all(&state).unwrap();
    std::fs::write(
        state.join("projects.json"),
        json!([{ "id": "site", "name": "Site", "port": 0 }]).to_string(),
    )
    .unwrap();
    std::fs::canonicalize(site).unwrap()
}

/// Commits `index.html` = `text` on the remote's `main`, as another person would.
pub fn push_to_remote_main(root: &Path, text: &str) {
    let other = root.join("other");
    if !other.exists() {
        git(root, &["clone", "-q", "remote.git", "other"]);
        git(&other, &["config", "user.name", "Grace"]);
        git(&other, &["config", "user.email", "grace@example.com"]);
    }
    std::fs::write(other.join("index.html"), text).unwrap();
    git(&other, &["commit", "-q", "-am", "their page"]);
    git(&other, &["push", "-q", "origin", "main"]);
}

/// A change branch `content/clash` in `site` whose `index.html` is `text`, left checked out.
pub fn change_with_page(site: &Path, text: &str) {
    git(site, &["checkout", "-q", "-b", "content/clash"]);
    std::fs::write(site.join("index.html"), text).unwrap();
    git(site, &["commit", "-q", "-am", "my page"]);
}

pub struct Daemon {
    child: tokio::process::Child,
    pub origin: String,
    /// The fake managed git's log.
    pub git_log: PathBuf,
    /// The tripwire `git` (first on the daemon's `PATH`)'s log.
    pub tripwire_log: PathBuf,
}

impl Daemon {
    /// Starts `orso serve` on `root/projects` with git missing, lets the fake git download, and
    /// returns once the daemon says git is ready (`git.ready`).
    pub async fn start_with_managed_git(root: &Path) -> Daemon {
        Self::start_with_git_script(root, logging_git).await
    }

    /// [`Self::start_with_managed_git`], with `script(log)` as the managed git's `bin/git`.
    /// Answer `--version` the way [`logging_git`] does; the launcher sets `GIT_EXEC_PATH`,
    /// `GIT_TEMPLATE_DIR` and `GIT_CONFIG_SYSTEM` into the fake tree.
    pub async fn start_with_git_script(
        root: &Path,
        script: impl FnOnce(&Path) -> String,
    ) -> Daemon {
        let runtime_dir = root.join("runtimes");
        std::fs::create_dir_all(&runtime_dir).unwrap();
        let git_log = root.join("managed-git.log");
        let tripwire_log = root.join("tripwire-git.log");
        let bytes = git_archive(&script(&git_log));
        let (gate, open) = watch::channel(false);
        let base = serve_gated(bytes.clone(), open).await;
        let lock = root.join("agent-runtime.lock.json");
        std::fs::write(
            &lock,
            git_lock(&bytes, &format!("{base}/{ARCHIVE}")).to_string(),
        )
        .unwrap();
        let tripwire = root.join("tripwire");
        std::fs::create_dir_all(&tripwire).unwrap();
        std::fs::write(tripwire.join("git"), logging_git(&tripwire_log)).unwrap();
        std::fs::set_permissions(tripwire.join("git"), std::fs::Permissions::from_mode(0o755))
            .unwrap();
        let mut search_path = vec![tripwire];
        search_path.extend(std::env::split_paths(
            &std::env::var_os("PATH").unwrap_or_default(),
        ));

        let mut child = tokio::process::Command::new(env!("CARGO_BIN_EXE_orso"))
            .args(["serve", "--port", "0", "--token", TOKEN, "--projects-dir"])
            .arg(root.join("projects"))
            .arg("--agents-config")
            .arg(root.join("agents.json"))
            .env("ORSO_RUNTIME_DIR", &runtime_dir)
            .env("ORSO_RUNTIME_LOCK", &lock)
            .env("ORSO_RUNTIME_TARGET", "darwin-arm64")
            .env("PATH", std::env::join_paths(&search_path).unwrap())
            .env("HOME", root)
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
        gate.send(true).unwrap();
        let wait = async {
            while let Some(message) = ws.next().await {
                if let Ok(Message::Text(text)) = message {
                    let event: Value = serde_json::from_str(text.as_str()).unwrap();
                    if event["type"] == "git.ready" {
                        return;
                    }
                }
            }
            panic!("the event stream closed");
        };
        tokio::time::timeout(Duration::from_secs(60), wait)
            .await
            .expect("timed out waiting for git.ready");
        Daemon {
            child,
            origin,
            git_log,
            tripwire_log,
        }
    }

    /// `method uri` with `body`, as the app would send it.
    pub async fn call(&self, method: &str, uri: &str, body: Option<Value>) -> (u16, Value) {
        let client = reqwest::Client::new();
        let url = format!("http://{}{uri}", self.origin);
        let mut request = match method {
            "POST" => client.post(url),
            _ => client.get(url),
        }
        .bearer_auth(TOKEN);
        if let Some(body) = body {
            request = request.json(&body);
        }
        let res = request.send().await.unwrap();
        let status = res.status().as_u16();
        let body = res.json().await.unwrap_or(Value::Null);
        (status, body)
    }

    /// The argument lists the managed git ran with `repo` as its working folder.
    pub fn managed_calls_in(&self, repo: &Path) -> Vec<String> {
        calls_in(&self.git_log, repo)
    }

    /// Every git the tripwire saw, in any folder: `pwd<TAB>args` lines.
    pub fn tripwire_calls(&self) -> Vec<String> {
        std::fs::read_to_string(&self.tripwire_log)
            .unwrap_or_default()
            .lines()
            .map(str::to_string)
            .collect()
    }

    pub async fn stop(mut self) {
        let _ = self.child.kill().await;
    }

    /// Stops the daemon the way the app and the e2e fixture do (SIGTERM), and waits for it to
    /// exit.
    pub async fn terminate(mut self) -> std::process::ExitStatus {
        let pid = self.child.id().expect("orso is running").to_string();
        let sent = std::process::Command::new("kill")
            .args(["-TERM", &pid])
            .status()
            .unwrap();
        assert!(sent.success(), "kill -TERM {pid}");
        tokio::time::timeout(Duration::from_secs(30), self.child.wait())
            .await
            .expect("orso did not exit within 30s of SIGTERM")
            .unwrap()
    }
}

fn calls_in(log: &Path, repo: &Path) -> Vec<String> {
    std::fs::read_to_string(log)
        .unwrap_or_default()
        .lines()
        .filter_map(|line| line.split_once('\t'))
        .filter(|(pwd, _)| Path::new(pwd) == repo)
        .map(|(_, args)| format!(" {args} "))
        .collect()
}

/// Whether some call in `calls` ran git subcommand `name` (a whole word of its arguments).
pub fn ran(calls: &[String], name: &str) -> bool {
    calls
        .iter()
        .any(|args| args.split_whitespace().any(|a| a == name))
}

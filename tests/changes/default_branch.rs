//! The live site is the repo's default branch, read from `origin/HEAD` (set by `git clone`), not
//! always `main`: a clone of a repo whose default branch is `master` creates tasks from
//! `origin/master`, treats `master` as the live site, diffs, syncs, cleans up, reviews and opens
//! pull requests against it. A repo without `origin/HEAD` keeps using `main`.

use std::path::{Path, PathBuf};
use std::process::Command;
use std::sync::{Arc, Mutex};

use axum::body::Body;
use axum::http::{header, Method, Request, StatusCode};
use http_body_util::BodyExt;
use orso::changes;
use orso::config::{Config, GithubConfig};
use orso::error::ErrorCode;
use orso::git::{self, Identity};
use orso::http;
use orso::projects::Source;
use orso::state::AppState;
use serde_json::{json, Value};
use tower::ServiceExt;

fn git_cli(dir: &Path, args: &[&str]) -> String {
    let out = Command::new("git")
        .args([
            "-c",
            "user.name=Ada",
            "-c",
            "user.email=ada@example.com",
            "-c",
            "commit.gpgsign=false",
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

fn commit_file(dir: &Path, name: &str, content: &str) {
    std::fs::write(dir.join(name), content).unwrap();
    git_cli(dir, &["add", "-A"]);
    git_cli(dir, &["commit", "-m", &format!("edit {name}")]);
}

fn seed_repo(dir: &Path, branch: &str) {
    std::fs::create_dir_all(dir).unwrap();
    git_cli(dir, &["init", "-q", "-b", branch]);
    commit_file(dir, "README.md", "hello\n");
}

fn current_branch(dir: &Path) -> String {
    git_cli(dir, &["branch", "--show-current"])
}

fn rev(dir: &Path, r: &str) -> String {
    git_cli(dir, &["rev-parse", r])
}

fn is_ancestor(dir: &Path, a: &str, b: &str) -> bool {
    Command::new("git")
        .args(["merge-base", "--is-ancestor", a, b])
        .current_dir(dir)
        .status()
        .unwrap()
        .success()
}

fn ref_exists(dir: &Path, name: &str) -> bool {
    Command::new("git")
        .args(["rev-parse", "--verify", "--quiet", name])
        .current_dir(dir)
        .output()
        .unwrap()
        .status
        .success()
}

/// `tmp/work` cloned from the bare `tmp/remote.git` whose default branch is `master`.
fn master_clone(tmp: &Path) -> PathBuf {
    seed_repo(&tmp.join("src"), "master");
    git_cli(tmp, &["clone", "-q", "--bare", "src", "remote.git"]);
    git_cli(tmp, &["clone", "-q", "remote.git", "work"]);
    let work = tmp.join("work");
    git_cli(&work, &["config", "user.name", "Ada"]);
    git_cli(&work, &["config", "user.email", "ada@example.com"]);
    work
}

/// A teammate lands `name` on the remote `master`; returns the new remote tip.
fn push_to_remote_master(tmp: &Path, name: &str) -> String {
    let push = tmp.join("teammate");
    if !push.exists() {
        git_cli(tmp, &["clone", "-q", "remote.git", "teammate"]);
    }
    git_cli(&push, &["pull", "-q", "--ff-only", "origin", "master"]);
    commit_file(&push, name, &format!("{name}\n"));
    git_cli(&push, &["push", "-q", "origin", "master"]);
    rev(&tmp.join("remote.git"), "refs/heads/master")
}

// ---------- the resolver ----------

#[tokio::test]
async fn default_branch_is_what_origin_head_names() {
    let tmp = tempfile::tempdir().unwrap();
    let work = master_clone(tmp.path());
    assert_eq!(git::default_branch(&work).await, "master");
    assert_eq!(changes::default_branch(&work).await, "master");
}

#[tokio::test]
async fn default_branch_is_main_without_origin_head() {
    let tmp = tempfile::tempdir().unwrap();
    let local = tmp.path().join("local");
    seed_repo(&local, "main");
    assert_eq!(git::default_branch(&local).await, "main");

    // An `origin` added after the project was made has no `origin/HEAD`.
    seed_repo(&tmp.path().join("other"), "master");
    git_cli(&local, &["remote", "add", "origin", "../other"]);
    git_cli(&local, &["fetch", "-q", "origin"]);
    // Git 2.48+ records `origin/HEAD` on a full fetch (`remote.origin.followRemoteHEAD`); older
    // git, and fetches of one branch, don't.
    let _ = Command::new("git")
        .args(["remote", "set-head", "origin", "--delete"])
        .current_dir(&local)
        .output();
    assert!(!ref_exists(&local, "refs/remotes/origin/HEAD"));
    assert_eq!(git::default_branch(&local).await, "main");
}

// ---------- tasks ----------

#[tokio::test]
async fn a_task_starts_from_the_latest_origin_master() {
    let tmp = tempfile::tempdir().unwrap();
    let work = master_clone(tmp.path());
    let remote_tip = push_to_remote_master(tmp.path(), "news.md");

    let change = changes::create(&work, "New post: Hello").await.unwrap();

    assert_eq!(change.branch, "content/hello");
    assert_eq!(current_branch(&work), "content/hello");
    assert_eq!(rev(&work, "HEAD"), remote_tip);
    assert!(work.join("news.md").exists());
    assert!(!ref_exists(&work, "refs/heads/main"));
}

#[tokio::test]
async fn edits_on_master_move_into_a_new_task() {
    let tmp = tempfile::tempdir().unwrap();
    let work = master_clone(tmp.path());
    std::fs::write(work.join("README.md"), "edited on the live site\n").unwrap();

    let change = changes::create(&work, "New post: Carry").await.unwrap();

    assert_eq!(current_branch(&work), change.branch);
    assert_eq!(
        std::fs::read_to_string(work.join("README.md")).unwrap(),
        "edited on the live site\n"
    );
}

#[tokio::test]
async fn master_is_the_live_site_and_never_a_task() {
    let tmp = tempfile::tempdir().unwrap();
    let work = master_clone(tmp.path());

    assert_eq!(changes::active(&work).await.unwrap(), None);
    for name in ["master", "Master", "MASTER"] {
        assert!(!changes::is_task_branch(&work, name).await, "{name}");
        let err = changes::pick_up(&work, name, &[]).await.unwrap_err();
        assert_eq!(err.code, ErrorCode::Badreq, "{name}: {err:?}");
    }
    // A GitHub project can't be edited on its live branch.
    let err = changes::require_change(&work, Some("acme/site"))
        .await
        .unwrap_err();
    assert_eq!(err.code, ErrorCode::ChangeRequired, "{err:?}");

    let change = changes::create(&work, "New post: Draft").await.unwrap();
    changes::require_change(&work, Some("acme/site"))
        .await
        .unwrap();
    assert_eq!(
        changes::active(&work).await.unwrap().unwrap().branch,
        change.branch
    );
}

#[tokio::test]
async fn a_task_merged_into_master_leaves_the_list() {
    let tmp = tempfile::tempdir().unwrap();
    let work = master_clone(tmp.path());
    let open = changes::create(&work, "New post: Open").await.unwrap();
    commit_file(&work, "open.md", "open\n");
    changes::leave_to_main(&work).await.unwrap();
    let merged = changes::create(&work, "New post: Merged").await.unwrap();
    commit_file(&work, "merged.md", "merged\n");
    changes::leave_to_main(&work).await.unwrap();
    git_cli(&work, &["merge", "-q", "--no-edit", &merged.branch]);

    let listed: Vec<String> = changes::list(&work)
        .await
        .unwrap()
        .into_iter()
        .map(|c| c.branch)
        .collect();
    assert_eq!(listed, vec![open.branch]);
}

#[tokio::test]
async fn leaving_a_task_checks_out_master() {
    let tmp = tempfile::tempdir().unwrap();
    let work = master_clone(tmp.path());
    let change = changes::create(&work, "New post: Leave").await.unwrap();
    commit_file(&work, "leave.md", "leave\n");

    changes::leave_to_main(&work).await.unwrap();

    assert_eq!(current_branch(&work), "master");
    assert!(ref_exists(&work, &format!("refs/heads/{}", change.branch)));
}

#[tokio::test]
async fn discarding_the_checked_out_task_lands_on_master() {
    let tmp = tempfile::tempdir().unwrap();
    let work = master_clone(tmp.path());
    let change = changes::create(&work, "New post: Gone").await.unwrap();
    commit_file(&work, "gone.md", "gone\n");

    assert!(changes::discard(&work, &change.branch).await.unwrap());

    assert_eq!(current_branch(&work), "master");
}

// ---------- diff, edits, sync ----------

#[tokio::test]
async fn branch_diff_compares_against_origin_master() {
    let tmp = tempfile::tempdir().unwrap();
    let work = master_clone(tmp.path());
    changes::create(&work, "New post: Diff").await.unwrap();
    commit_file(&work, "mine.md", "mine\n");
    // Later work on master is not part of this task's changes.
    push_to_remote_master(tmp.path(), "theirs.md");
    git_cli(&work, &["fetch", "-q", "origin"]);

    let out = git::branch_diff(&work).await.unwrap();

    assert_eq!(out.base.as_deref(), Some("origin/master"));
    assert!(out.diff.contains("b/mine.md"), "{}", out.diff);
    assert!(!out.diff.contains("theirs.md"), "{}", out.diff);
}

#[tokio::test]
async fn has_edits_compares_against_origin_master() {
    let tmp = tempfile::tempdir().unwrap();
    let work = master_clone(tmp.path());
    let change = changes::create(&work, "New post: Edits").await.unwrap();
    assert!(!changes::has_edits(&work, &change.branch).await);

    commit_file(&work, "edit.md", "edit\n");

    assert!(changes::has_edits(&work, &change.branch).await);
}

#[tokio::test]
async fn get_latest_brings_master_into_master_and_every_task() {
    let tmp = tempfile::tempdir().unwrap();
    let work = master_clone(tmp.path());
    let change = changes::create(&work, "New post: Sync").await.unwrap();
    commit_file(&work, "mine.md", "mine\n");
    let remote_tip = push_to_remote_master(tmp.path(), "news.md");
    assert!(changes::needs_latest(&work, Some(&remote_tip)).await);

    let update = changes::get_latest(&work, &[]).await.unwrap();

    assert!(update.main_updated, "{update:?}");
    assert!(!update.main_diverged);
    assert_eq!(update.updated.len(), 1, "{update:?}");
    assert_eq!(rev(&work, "refs/heads/master"), remote_tip);
    assert!(is_ancestor(&work, &remote_tip, &change.branch));
    assert_eq!(
        git_cli(&work, &["log", "-1", "--format=%s", &change.branch]),
        "Get latest from master"
    );
    assert!(!changes::needs_latest(&work, Some(&remote_tip)).await);
}

#[tokio::test]
async fn cleanup_of_a_merged_task_returns_to_the_updated_master() {
    let tmp = tempfile::tempdir().unwrap();
    let work = master_clone(tmp.path());
    let change = changes::create(&work, "New post: Ship").await.unwrap();
    commit_file(&work, "ship.md", "ship\n");
    changes::push(&work, &change.branch, &[]).await.unwrap();
    // Merged on GitHub: the remote master takes the branch.
    let push = tmp.path().join("teammate");
    git_cli(tmp.path(), &["clone", "-q", "remote.git", "teammate"]);
    git_cli(
        &push,
        &[
            "merge",
            "-q",
            "--no-ff",
            "--no-edit",
            &format!("origin/{}", change.branch),
        ],
    );
    git_cli(&push, &["push", "-q", "origin", "master"]);
    let remote_tip = rev(&tmp.path().join("remote.git"), "refs/heads/master");

    let done = changes::cleanup(&work, &change.branch, changes::PrMerge::NotMerged, &[])
        .await
        .unwrap();

    assert!(done.main_updated);
    assert_eq!(current_branch(&work), "master");
    assert_eq!(rev(&work, "HEAD"), remote_tip);
    assert!(!ref_exists(&work, &format!("refs/heads/{}", change.branch)));
}

// ---------- review ----------

#[tokio::test]
async fn reviewing_a_change_fetches_and_diffs_against_origin_master() {
    let tmp = tempfile::tempdir().unwrap();
    let work = master_clone(tmp.path());
    // A teammate's pull request #7, and master moving on after it branched.
    let push = tmp.path().join("teammate");
    git_cli(tmp.path(), &["clone", "-q", "remote.git", "teammate"]);
    git_cli(&push, &["checkout", "-q", "-b", "content/theirs"]);
    commit_file(&push, "theirs.md", "theirs\n");
    git_cli(&push, &["push", "-q", "origin", "HEAD:refs/pull/7/head"]);
    let master_tip = push_to_remote_master(tmp.path(), "later.md");

    let head = orso::review::fetch_head(&work, 7, &[]).await.unwrap();
    let diff = orso::review::diff(&work, &head).await.unwrap();

    assert_eq!(rev(&work, "refs/remotes/origin/master"), master_tip);
    assert!(diff.contains("theirs.md"), "{diff}");
    assert!(!diff.contains("later.md"), "{diff}");
}

// ---------- a repo without origin keeps `main` ----------

#[tokio::test]
async fn a_repo_without_origin_still_uses_main() {
    let tmp = tempfile::tempdir().unwrap();
    let dir = tmp.path().join("site");
    seed_repo(&dir, "main");

    let change = changes::create(&dir, "New post: Local").await.unwrap();
    commit_file(&dir, "local.md", "local\n");
    let out = git::branch_diff(&dir).await.unwrap();
    assert_eq!(out.base.as_deref(), Some("main"));
    assert!(!changes::is_task_branch(&dir, "main").await);
    changes::leave_to_main(&dir).await.unwrap();
    assert_eq!(current_branch(&dir), "main");
    assert_eq!(
        changes::list(&dir)
            .await
            .unwrap()
            .into_iter()
            .map(|c| c.branch)
            .collect::<Vec<_>>(),
        vec![change.branch]
    );
}

// ---------- routes ----------

/// A fake GitHub that records every request (`METHOD path`, and the body of the created PR).
#[derive(Clone, Default)]
struct Seen {
    requests: Arc<Mutex<Vec<String>>>,
    created: Arc<Mutex<Option<Value>>>,
}

async fn fake_github() -> (String, Seen) {
    let seen = Seen::default();
    let s = seen.clone();
    let app = axum::Router::new().fallback(move |req: Request<Body>| {
        let s = s.clone();
        async move {
            let (parts, body) = req.into_parts();
            let path = parts.uri.path().to_string();
            s.requests
                .lock()
                .unwrap()
                .push(format!("{} {path}", parts.method));
            let bytes = body.collect().await.unwrap().to_bytes();
            match (parts.method, path.as_str()) {
                (Method::GET, "/repos/acme/site/pulls") => (StatusCode::OK, axum::Json(json!([]))),
                (Method::POST, "/repos/acme/site/pulls") => {
                    *s.created.lock().unwrap() = serde_json::from_slice(&bytes).ok();
                    (
                        StatusCode::CREATED,
                        axum::Json(json!({
                            "number": 1,
                            "html_url": "https://github.com/acme/site/pull/1",
                            "title": "Launch",
                            "draft": true,
                        })),
                    )
                }
                (Method::GET, "/repos/acme/site/branches/master") => (
                    StatusCode::OK,
                    axum::Json(json!({ "name": "master", "commit": { "sha": "0".repeat(40) } })),
                ),
                _ => (
                    StatusCode::NOT_FOUND,
                    axum::Json(json!({ "message": "Not Found" })),
                ),
            }
        }
    });
    let listener = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap();
    let addr = listener.local_addr().unwrap();
    tokio::spawn(async move { axum::serve(listener, app).await.unwrap() });
    (format!("http://{addr}"), seen)
}

struct Project {
    app: axum::Router,
    id: String,
    dir: PathBuf,
    seen: Seen,
    _tmp: tempfile::TempDir,
}

/// A signed-in daemon with `acme/site` cloned from a local bare repo whose default branch is
/// `master`.
async fn master_project() -> Project {
    let tmp = tempfile::tempdir().unwrap();
    let projects = tmp.path().join("projects");
    let git_root = tmp.path().join("git");
    std::fs::create_dir_all(git_root.join("acme")).unwrap();
    seed_repo(&git_root.join("src"), "master");
    git_cli(
        &git_root,
        &["clone", "-q", "--bare", "src", "acme/site.git"],
    );
    let remote = git_root.join("acme/site.git");
    let session = projects.join(".orso");
    std::fs::create_dir_all(&session).unwrap();
    std::fs::write(
        session.join("github.json"),
        json!({ "token": "tok", "user": { "login": "ada", "id": 42, "name": "Ada", "avatarUrl": "" } })
            .to_string(),
    )
    .unwrap();
    let (base, seen) = fake_github().await;
    let cfg = Config {
        projects_dir: projects.clone(),
        no_auth: true,
        github: GithubConfig {
            client_id: Some("cid".into()),
            api_url: base.clone(),
            web_url: base,
            git_url: format!("file://{}", git_root.display()),
            gh_path: tmp.path().join("no-gh"),
            git_global_config: None,
            get_cache_ttl: std::time::Duration::ZERO,
        },
        ..Default::default()
    };
    let state = AppState::with_scaffold_install(cfg, false);
    let info = state
        .projects
        .create_from(
            "site",
            Source::Clone {
                repo: "acme/site".into(),
                url: format!("file://{}", remote.display()),
                env: vec![],
            },
            &Identity::orso(),
        )
        .await
        .unwrap();
    let dir = projects.join(&info.id);
    git_cli(&dir, &["config", "user.name", "Ada"]);
    git_cli(&dir, &["config", "user.email", "ada@example.com"]);
    Project {
        app: http::router(state),
        id: info.id,
        dir,
        seen,
        _tmp: tmp,
    }
}

async fn call(
    app: &axum::Router,
    method: &str,
    uri: &str,
    body: Option<Value>,
) -> (StatusCode, Value) {
    let mut r = Request::builder()
        .method(method)
        .uri(uri)
        .header(header::HOST, "localhost");
    if body.is_some() {
        r = r.header(header::CONTENT_TYPE, "application/json");
    }
    let r = r
        .body(body.map_or_else(Body::empty, |b| Body::from(b.to_string())))
        .unwrap();
    let res = app.clone().oneshot(r).await.unwrap();
    let status = res.status();
    let bytes = res.into_body().collect().await.unwrap().to_bytes();
    (
        status,
        serde_json::from_slice(&bytes).unwrap_or(Value::Null),
    )
}

#[tokio::test]
async fn routes_name_master_as_the_live_branch() {
    let p = master_project().await;
    assert_eq!(current_branch(&p.dir), "master");

    let (s, body) = call(
        &p.app,
        "GET",
        &format!("/api/changes?project={}", p.id),
        None,
    )
    .await;
    assert_eq!(s, StatusCode::OK, "{body}");
    assert_eq!(body["defaultBranch"], "master");

    let (s, body) = call(
        &p.app,
        "POST",
        "/api/changes",
        Some(json!({ "project": p.id, "title": "New post: Launch" })),
    )
    .await;
    assert_eq!(s, StatusCode::CREATED, "{body}");
    commit_file(&p.dir, "launch.md", "launch\n");

    let (s, body) = call(
        &p.app,
        "GET",
        &format!("/api/branch-diff?project={}", p.id),
        None,
    )
    .await;
    assert_eq!(s, StatusCode::OK, "{body}");
    assert_eq!(body["base"], "origin/master");

    // Sharing opens the pull request into master and checks master's protection.
    let (s, body) = call(
        &p.app,
        "POST",
        "/api/changes/content%2Flaunch/share",
        Some(json!({ "project": p.id })),
    )
    .await;
    assert_eq!(s, StatusCode::OK, "{body}");
    let created = p.seen.created.lock().unwrap().clone().expect("PR created");
    assert_eq!(created["base"], "master");
    assert_eq!(created["head"], "content/launch");
    let requests = p.seen.requests.lock().unwrap().clone();
    assert!(
        requests.contains(&"GET /repos/acme/site/branches/master/protection".to_string()),
        "{requests:?}"
    );
    assert!(
        requests.contains(&"GET /repos/acme/site/rules/branches/master".to_string()),
        "{requests:?}"
    );

    // Get latest's "anything new?" asks GitHub for master's tip.
    let (s, body) = call(
        &p.app,
        "GET",
        &format!("/api/changes/sync?project={}", p.id),
        None,
    )
    .await;
    assert_eq!(s, StatusCode::OK, "{body}");
    let requests = p.seen.requests.lock().unwrap().clone();
    assert!(
        requests.contains(&"GET /repos/acme/site/branches/master".to_string()),
        "{requests:?}"
    );
    assert!(
        !requests.iter().any(|r| r.contains("/branches/main")),
        "{requests:?}"
    );

    let (s, body) = call(
        &p.app,
        "POST",
        "/api/changes/leave",
        Some(json!({ "project": p.id })),
    )
    .await;
    assert_eq!(s, StatusCode::OK, "{body}");
    assert_eq!(body, json!({ "branch": "master" }));
    assert_eq!(current_branch(&p.dir), "master");
}

#[tokio::test]
async fn a_template_project_lists_main_as_the_live_branch() {
    let tmp = tempfile::tempdir().unwrap();
    let projects = tmp.path().join("projects");
    std::fs::create_dir_all(&projects).unwrap();
    let cfg = Config {
        projects_dir: projects.clone(),
        no_auth: true,
        ..Default::default()
    };
    let state = AppState::with_scaffold_install(cfg, false);
    let info = state.projects.create("Site").await.unwrap();
    let app = http::router(state);

    let (s, body) = call(
        &app,
        "GET",
        &format!("/api/changes?project={}", info.id),
        None,
    )
    .await;
    assert_eq!(s, StatusCode::OK, "{body}");
    assert_eq!(body["defaultBranch"], "main");

    let (s, body) = call(
        &app,
        "POST",
        "/api/changes/leave",
        Some(json!({ "project": info.id })),
    )
    .await;
    assert_eq!(s, StatusCode::OK, "{body}");
    assert_eq!(body, json!({ "branch": "main" }));
}

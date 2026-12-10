//! Remote tasks: open task PRs whose branch isn't local are listed by `GET /api/changes` as
//! remote rows, and `POST /api/changes/{branch}/switch` with `remote: true` picks one up
//! (`changes::pick_up`: fetch, tracking branch, checkout).

use std::path::{Path, PathBuf};
use std::process::Command;
use std::sync::atomic::{AtomicUsize, Ordering};
use std::sync::{Arc, Mutex};

use axum::body::Body;
use axum::http::{header, Request, StatusCode};
use http_body_util::BodyExt;
use orso::changes;
use orso::config::{Config, GithubConfig};
use orso::error::ErrorCode;
use orso::git::Identity;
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

fn seed_repo(dir: &Path) {
    std::fs::create_dir_all(dir).unwrap();
    git_cli(dir, &["init", "-b", "main"]);
    std::fs::write(dir.join("README.md"), "hello\n").unwrap();
    git_cli(dir, &["add", "-A"]);
    git_cli(dir, &["commit", "-m", "init"]);
}

fn commit_file(dir: &Path, name: &str, content: &str) {
    std::fs::write(dir.join(name), content).unwrap();
    git_cli(dir, &["add", name]);
    git_cli(dir, &["commit", "-m", &format!("edit {name}")]);
}

fn current_branch(dir: &Path) -> String {
    git_cli(dir, &["branch", "--show-current"])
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

/// A teammate pushes `branch` (one commit on `main` adding `file`) to the bare `remote`.
fn push_teammate_branch(tmp: &Path, remote: &Path, branch: &str, file: &str) -> String {
    let work = tmp.join(format!("teammate-{}", branch.replace('/', "-")));
    git_cli(
        tmp,
        &[
            "clone",
            "-q",
            remote.to_str().unwrap(),
            work.to_str().unwrap(),
        ],
    );
    commit_file(&work, file, &format!("{branch}\n"));
    git_cli(
        &work,
        &["push", "-q", "origin", &format!("HEAD:refs/heads/{branch}")],
    );
    git_cli(&work, &["rev-parse", "HEAD"])
}

/// `tmp/work` cloned from the bare `tmp/remote.git`, with `content/fix-typo` on the remote only.
fn work_and_remote(tmp: &Path) -> (PathBuf, PathBuf) {
    let src = tmp.join("src");
    seed_repo(&src);
    git_cli(
        tmp,
        &["clone", "--bare", src.to_str().unwrap(), "remote.git"],
    );
    let remote = tmp.join("remote.git");
    push_teammate_branch(tmp, &remote, "content/fix-typo", "typo.md");
    git_cli(tmp, &["clone", "-q", "remote.git", "work"]);
    let work = tmp.join("work");
    git_cli(&work, &["config", "user.name", "Ada"]);
    git_cli(&work, &["config", "user.email", "ada@example.com"]);
    // The clone saw the branch; a teammate's newer branch wouldn't be there yet.
    git_cli(
        &work,
        &["update-ref", "-d", "refs/remotes/origin/content/fix-typo"],
    );
    (work, remote)
}

// ---------- changes::pick_up ----------

#[tokio::test]
async fn pick_up_checks_out_a_tracking_branch_and_lists_it_as_local() {
    let tmp = tempfile::tempdir().unwrap();
    let (work, _) = work_and_remote(tmp.path());

    let change = changes::pick_up(&work, "content/fix-typo", &[])
        .await
        .unwrap();
    assert_eq!(change.branch, "content/fix-typo");
    assert_eq!(current_branch(&work), "content/fix-typo");
    assert_eq!(
        git_cli(
            &work,
            &["rev-parse", "--abbrev-ref", "content/fix-typo@{upstream}"]
        ),
        "origin/content/fix-typo"
    );
    assert!(
        work.join("typo.md").exists(),
        "the teammate's commit is checked out"
    );
    // F2.5: from now on it is an ordinary local task.
    let listed = changes::list(&work).await.unwrap();
    assert_eq!(
        listed.iter().map(|c| c.branch.as_str()).collect::<Vec<_>>(),
        vec!["content/fix-typo"]
    );
    assert_eq!(
        changes::active(&work).await.unwrap().unwrap().branch,
        "content/fix-typo"
    );
}

#[tokio::test]
async fn pick_up_fetches_with_the_given_env() {
    let tmp = tempfile::tempdir().unwrap();
    let (work, remote) = work_and_remote(tmp.path());
    // origin points nowhere; only the env (as `git_env` gives it) leads git to the real remote.
    git_cli(
        &work,
        &[
            "remote",
            "set-url",
            "origin",
            "file:///nonexistent/acme/site.git",
        ],
    );
    let err = changes::pick_up(&work, "content/fix-typo", &[])
        .await
        .unwrap_err();
    assert_ne!(err.code, ErrorCode::Badreq, "{err:?}");
    assert_eq!(current_branch(&work), "main");

    let env = vec![
        ("GIT_CONFIG_COUNT".to_string(), "1".to_string()),
        (
            "GIT_CONFIG_KEY_0".to_string(),
            format!("url.file://{}.insteadOf", remote.display()),
        ),
        (
            "GIT_CONFIG_VALUE_0".to_string(),
            "file:///nonexistent/acme/site.git".to_string(),
        ),
    ];
    changes::pick_up(&work, "content/fix-typo", &env)
        .await
        .unwrap();
    assert_eq!(current_branch(&work), "content/fix-typo");
}

#[tokio::test]
async fn pick_up_of_a_missing_remote_branch_names_it_and_leaves_head() {
    let tmp = tempfile::tempdir().unwrap();
    let (work, _) = work_and_remote(tmp.path());
    let start = changes::create(&work, "New post: Mine").await.unwrap();

    let err = changes::pick_up(&work, "content/gone", &[])
        .await
        .unwrap_err();
    assert!(err.message.contains("content/gone"), "{}", err.message);
    assert_eq!(current_branch(&work), start.branch);
    assert!(!ref_exists(&work, "refs/heads/content/gone"));
}

#[tokio::test]
async fn pick_up_refuses_a_dirty_tree_before_fetching() {
    let tmp = tempfile::tempdir().unwrap();
    let (work, _) = work_and_remote(tmp.path());
    std::fs::write(work.join("README.md"), "unsaved\n").unwrap();

    let err = changes::pick_up(&work, "content/fix-typo", &[])
        .await
        .unwrap_err();
    assert_eq!(err.code, ErrorCode::Conflict, "{err:?}");
    assert_eq!(current_branch(&work), "main");
    assert!(!ref_exists(&work, "refs/remotes/origin/content/fix-typo"));
}

#[tokio::test]
async fn pick_up_refuses_a_non_task_branch() {
    let tmp = tempfile::tempdir().unwrap();
    let (work, _) = work_and_remote(tmp.path());
    for branch in ["main", "content/../main"] {
        let err = changes::pick_up(&work, branch, &[]).await.unwrap_err();
        assert_eq!(err.code, ErrorCode::Badreq, "{branch}: {err:?}");
    }
    assert_eq!(current_branch(&work), "main");
}

// ---------- routes, against a fake GitHub ----------

/// What the fake GitHub's `GET /repos/acme/site/pulls` answers.
#[derive(Clone)]
enum Pulls {
    /// These open PRs; a `head=acme:<ref>` query gets the ones on that ref.
    List(Vec<Value>),
    Fail,
    Hang,
}

#[derive(Clone)]
struct FakeGithub {
    base: String,
    pulls: Arc<Mutex<Pulls>>,
    hits: Arc<AtomicUsize>,
}

impl FakeGithub {
    fn set(&self, p: Pulls) {
        *self.pulls.lock().unwrap() = p;
    }
    fn hits(&self) -> usize {
        self.hits.load(Ordering::SeqCst)
    }
}

async fn fake_github() -> FakeGithub {
    use axum::extract::Query;
    use axum::routing::get;
    use std::collections::HashMap;

    let pulls = Arc::new(Mutex::new(Pulls::List(Vec::new())));
    let hits = Arc::new(AtomicUsize::new(0));
    let (p, h) = (pulls.clone(), hits.clone());
    let app = axum::Router::new()
        .route(
            "/repos/acme/site/pulls/{n}/reviews",
            get(|| async { axum::Json(json!([])) }),
        )
        .route(
            "/repos/acme/site/pulls",
            get(move |Query(q): Query<HashMap<String, String>>| {
                let (p, h) = (p.clone(), h.clone());
                async move {
                    h.fetch_add(1, Ordering::SeqCst);
                    let current = p.lock().unwrap().clone();
                    match current {
                        Pulls::Fail => (
                            StatusCode::INTERNAL_SERVER_ERROR,
                            axum::Json(json!({ "message": "boom" })),
                        ),
                        Pulls::Hang => {
                            tokio::time::sleep(std::time::Duration::from_secs(30)).await;
                            (StatusCode::OK, axum::Json(json!([])))
                        }
                        Pulls::List(all) => {
                            let page: usize =
                                q.get("page").and_then(|v| v.parse().ok()).unwrap_or(1);
                            let items: Vec<Value> = match q.get("head") {
                                _ if page > 1 => Vec::new(),
                                Some(head) => all
                                    .into_iter()
                                    .filter(|pr| {
                                        format!("acme:{}", pr["head"]["ref"].as_str().unwrap_or(""))
                                            == *head
                                    })
                                    .collect(),
                                None => all,
                            };
                            (StatusCode::OK, axum::Json(Value::Array(items)))
                        }
                    }
                }
            }),
        );
    let listener = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap();
    let addr = listener.local_addr().unwrap();
    tokio::spawn(async move { axum::serve(listener, app).await.unwrap() });
    FakeGithub {
        base: format!("http://{addr}"),
        pulls,
        hits,
    }
}

/// An open PR labelled `orso` on `branch` in `acme/site`, by `author`.
fn task_pr(number: u64, title: &str, branch: &str, author: &str, sha: &str) -> Value {
    json!({
        "number": number,
        "title": title,
        "html_url": format!("https://github.com/acme/site/pull/{number}"),
        "draft": false,
        "state": "open",
        "labels": [{ "name": "orso" }],
        "user": { "login": author },
        "head": { "ref": branch, "sha": sha, "repo": { "full_name": "acme/site" } },
    })
}

struct GithubProject {
    app: axum::Router,
    state: AppState,
    id: String,
    dir: PathBuf,
    remote: PathBuf,
    gh: FakeGithub,
    _tmp: tempfile::TempDir,
}

/// A signed-in (as ada) daemon with `acme/site` cloned from a local bare repo, on a pushed local
/// change `content/launch`; a teammate's `content/fix-typo` is on the remote only.
async fn github_project() -> GithubProject {
    github_project_with_git_url(None).await
}

/// [`github_project`], with the daemon's GitHub git URL set to `git_url` (default: the local
/// `file://` root the project is cloned from).
async fn github_project_with_git_url(git_url: Option<String>) -> GithubProject {
    let tmp = tempfile::tempdir().unwrap();
    let projects = tmp.path().join("projects");
    let git_root = tmp.path().join("git");
    std::fs::create_dir_all(git_root.join("acme")).unwrap();
    let src = git_root.join("src");
    seed_repo(&src);
    git_cli(
        &git_root,
        &["clone", "--bare", src.to_str().unwrap(), "acme/site.git"],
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
    let gh = fake_github().await;
    let cfg = Config {
        projects_dir: projects.clone(),
        no_auth: true,
        github: GithubConfig {
            client_id: Some("cid".into()),
            api_url: gh.base.clone(),
            web_url: gh.base.clone(),
            git_url: git_url.unwrap_or_else(|| format!("file://{}", git_root.display())),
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
    let change = changes::create(&dir, "New post: Launch").await.unwrap();
    commit_file(&dir, "launch.md", "launch\n");
    changes::push(&dir, &change.branch, &[]).await.unwrap();
    push_teammate_branch(tmp.path(), &remote, "content/fix-typo", "typo.md");
    GithubProject {
        app: http::router(state.clone()),
        state,
        id: info.id,
        dir,
        remote,
        gh,
        _tmp: tmp,
    }
}

async fn get_json(app: &axum::Router, uri: &str) -> (StatusCode, Value) {
    let r = Request::builder()
        .uri(uri)
        .header(header::HOST, "localhost")
        .body(Body::empty())
        .unwrap();
    let res = app.clone().oneshot(r).await.unwrap();
    let status = res.status();
    let bytes = res.into_body().collect().await.unwrap().to_bytes();
    (
        status,
        serde_json::from_slice(&bytes).unwrap_or(Value::Null),
    )
}

async fn post(app: &axum::Router, uri: &str, body: Value) -> (StatusCode, Value) {
    let r = Request::builder()
        .method("POST")
        .uri(uri)
        .header(header::HOST, "localhost")
        .header(header::CONTENT_TYPE, "application/json")
        .body(Body::from(body.to_string()))
        .unwrap();
    let res = app.clone().oneshot(r).await.unwrap();
    let status = res.status();
    let bytes = res.into_body().collect().await.unwrap().to_bytes();
    (
        status,
        serde_json::from_slice(&bytes).unwrap_or(Value::Null),
    )
}

fn branches(v: &Value) -> Vec<String> {
    v["changes"]
        .as_array()
        .unwrap()
        .iter()
        .map(|c| c["branch"].as_str().unwrap().to_string())
        .collect()
}

const FIX: &str = "/api/changes/content%2Ffix-typo/switch";

#[tokio::test]
async fn list_adds_a_remote_row_for_each_task_pr_with_no_local_branch() {
    let p = github_project().await;
    let launch_tip = git_cli(&p.dir, &["rev-parse", "content/launch"]);
    let mut draft = task_pr(3, "Draft notes", "content/draft-notes", "bob", "d");
    draft["draft"] = json!(true);
    p.gh.set(Pulls::List(vec![
        // Another user's PR, its branch on origin only.
        task_pr(1, "Fix the typo", "content/fix-typo", "bob", "f"),
        // The local change's own PR: it stays the local row, with its state.
        task_pr(2, "Launch", "content/launch", "ada", &launch_tip),
        draft,
        // A labelled PR on any other branch is a remote row too.
        task_pr(4, "Feature", "feature/x", "bob", "x"),
    ]));

    let (s, v) = get_json(&p.app, &format!("/api/changes?project={}", p.id)).await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(
        branches(&v),
        vec![
            "content/launch",
            "content/fix-typo",
            "content/draft-notes",
            "feature/x"
        ],
        "{v}"
    );
    let rows = v["changes"].as_array().unwrap();
    assert_eq!(rows[0]["prState"], "open", "{v}");
    assert!(rows[0].get("remote").is_none(), "{v}");
    assert_eq!(
        rows[1],
        json!({ "branch": "content/fix-typo", "title": "Fix the typo", "remote": true, "prState": "open" })
    );
    assert_eq!(rows[2]["remote"], true, "{v}");
    assert_eq!(rows[2]["prState"], "draft", "{v}");
}

#[tokio::test]
async fn list_without_github_answers_lists_local_tasks_only_and_no_error() {
    let p = github_project().await;
    let uri = format!("/api/changes?project={}", p.id);

    p.gh.set(Pulls::Fail);
    let (s, v) = get_json(&p.app, &uri).await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(branches(&v), vec!["content/launch"], "{v}");

    p.gh.set(Pulls::Hang);
    let started = std::time::Instant::now();
    let (s, v) = get_json(&p.app, &uri).await;
    assert!(
        started.elapsed() < std::time::Duration::from_secs(6),
        "{:?}",
        started.elapsed()
    );
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(branches(&v), vec!["content/launch"], "{v}");

    // Signed out: GitHub is not asked at all.
    p.gh.set(Pulls::List(vec![task_pr(
        1,
        "Fix the typo",
        "content/fix-typo",
        "bob",
        "f",
    )]));
    p.state.github.sign_out().await;
    let before = p.gh.hits();
    let (s, v) = get_json(&p.app, &uri).await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(branches(&v), vec!["content/launch"], "{v}");
    assert_eq!(p.gh.hits(), before);
}

#[tokio::test]
async fn list_of_a_project_not_on_github_has_no_remote_rows() {
    let tmp = tempfile::tempdir().unwrap();
    let projects = tmp.path().join("projects");
    std::fs::create_dir_all(&projects).unwrap();
    let st = AppState::with_scaffold_install(
        Config {
            projects_dir: projects.clone(),
            no_auth: true,
            ..Default::default()
        },
        false,
    );
    let info = st.projects.create("Site").await.unwrap();
    let dir = projects.join(&info.id);
    let change = changes::create(&dir, "New post: Local").await.unwrap();
    commit_file(&dir, "local.md", "local\n");
    let app = http::router(st);
    let (s, v) = get_json(&app, &format!("/api/changes?project={}", info.id)).await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(branches(&v), vec![change.branch], "{v}");
}

#[tokio::test]
async fn switch_remote_picks_up_the_head_of_an_open_task_pr() {
    let p = github_project().await;
    p.gh.set(Pulls::List(vec![task_pr(
        1,
        "Fix the typo",
        "content/fix-typo",
        "bob",
        "f",
    )]));

    let (s, v) = post(&p.app, FIX, json!({ "project": p.id, "remote": true })).await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(
        v,
        json!({ "branch": "content/fix-typo", "title": "Fix the typo" })
    );
    assert_eq!(current_branch(&p.dir), "content/fix-typo");
    assert_eq!(
        git_cli(
            &p.dir,
            &["rev-parse", "--abbrev-ref", "content/fix-typo@{upstream}"]
        ),
        "origin/content/fix-typo"
    );
    // The header and the list now show it as a local task, under its PR's title.
    let (_, v) = get_json(&p.app, &format!("/api/changes/active?project={}", p.id)).await;
    assert_eq!(v["title"], "Fix the typo", "{v}");
    let (_, v) = get_json(&p.app, &format!("/api/changes?project={}", p.id)).await;
    let row = v["changes"]
        .as_array()
        .unwrap()
        .iter()
        .find(|c| c["branch"] == "content/fix-typo")
        .cloned()
        .unwrap();
    assert!(row.get("remote").is_none(), "{v}");
    assert_eq!(branches(&v).len(), 2, "{v}");
}

/// A git host that records the `Authorization` header of each request and serves nothing.
async fn recording_git_host() -> (String, Arc<Mutex<Vec<String>>>) {
    let seen = Arc::new(Mutex::new(Vec::new()));
    let s = seen.clone();
    let app = axum::Router::new().fallback(move |headers: axum::http::HeaderMap| {
        let s = s.clone();
        async move {
            let auth = headers
                .get(header::AUTHORIZATION)
                .and_then(|v| v.to_str().ok())
                .unwrap_or("")
                .to_string();
            s.lock().unwrap().push(auth);
            StatusCode::NOT_FOUND
        }
    });
    let listener = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap();
    let addr = listener.local_addr().unwrap();
    tokio::spawn(async move { axum::serve(listener, app).await.unwrap() });
    (format!("http://{addr}"), seen)
}

/// F2.3 and F2.4 at the route: the fetch carries the signed-in token, and a failed fetch names
/// the branch and leaves the active task as it was.
#[tokio::test]
async fn switch_remote_fetches_with_the_signed_in_token() {
    let (host, seen) = recording_git_host().await;
    let p = github_project_with_git_url(Some(host.clone())).await;
    git_cli(
        &p.dir,
        &[
            "remote",
            "set-url",
            "origin",
            &format!("{host}/acme/site.git"),
        ],
    );
    p.gh.set(Pulls::List(vec![task_pr(
        1,
        "Fix the typo",
        "content/fix-typo",
        "bob",
        "f",
    )]));

    let (s, v) = post(&p.app, FIX, json!({ "project": p.id, "remote": true })).await;
    assert_ne!(s, StatusCode::OK, "{v}");
    let message = v["error"]["message"].as_str().unwrap_or_default();
    assert!(message.contains("content/fix-typo"), "{v}");
    assert_eq!(current_branch(&p.dir), "content/launch");
    assert!(!ref_exists(&p.dir, "refs/heads/content/fix-typo"));

    use base64::Engine;
    let expected = format!(
        "basic {}",
        base64::engine::general_purpose::STANDARD.encode("x-access-token:tok")
    );
    let seen = seen.lock().unwrap().clone();
    assert!(!seen.is_empty(), "git never reached the host");
    assert!(
        seen.iter().all(|a| a.eq_ignore_ascii_case(&expected)),
        "{seen:?}"
    );
}

/// F2.6: refused with 400, before any save or git call.
#[tokio::test]
async fn switch_remote_refuses_anything_but_an_open_task_pr_head() {
    let p = github_project().await;
    // Unsaved edits on the change: a save would checkpoint them.
    std::fs::write(p.dir.join("launch.md"), "unsaved\n").unwrap();
    let launch_tip = git_cli(&p.dir, &["rev-parse", "content/launch"]);
    let body = json!({ "project": p.id, "remote": true });
    let untouched = |why: &str| {
        assert_eq!(current_branch(&p.dir), "content/launch", "{why}");
        assert_eq!(
            git_cli(&p.dir, &["rev-parse", "content/launch"]),
            launch_tip,
            "{why}: saved"
        );
        assert!(!ref_exists(&p.dir, "refs/heads/content/fix-typo"), "{why}");
        assert!(
            !ref_exists(&p.dir, "refs/remotes/origin/content/fix-typo"),
            "{why}: fetched"
        );
    };

    // Not a valid branch name.
    p.gh.set(Pulls::List(vec![task_pr(
        1,
        "Bad",
        "content/a..b",
        "bob",
        "f",
    )]));
    let (s, v) = post(&p.app, "/api/changes/content%2Fa..b/switch", body.clone()).await;
    assert_eq!(s, StatusCode::BAD_REQUEST, "{v}");
    untouched("invalid name");

    // No open task PR has it as head.
    p.gh.set(Pulls::List(vec![task_pr(
        2,
        "Other",
        "content/other",
        "bob",
        "o",
    )]));
    let (s, v) = post(&p.app, FIX, body.clone()).await;
    assert_eq!(s, StatusCode::BAD_REQUEST, "{v}");
    untouched("not a task PR head");

    // A fork's PR on that branch name.
    let mut fork = task_pr(3, "Fork", "content/fix-typo", "eve", "f");
    fork["head"]["repo"] = json!({ "full_name": "eve/site" });
    p.gh.set(Pulls::List(vec![fork]));
    let (s, v) = post(&p.app, FIX, body.clone()).await;
    assert_eq!(s, StatusCode::BAD_REQUEST, "{v}");
    untouched("fork");

    // GitHub fails, or doesn't answer: fail closed.
    p.gh.set(Pulls::Fail);
    let (s, v) = post(&p.app, FIX, body.clone()).await;
    assert_eq!(s, StatusCode::BAD_REQUEST, "{v}");
    untouched("GitHub error");
    p.gh.set(Pulls::Hang);
    let started = std::time::Instant::now();
    let (s, v) = post(&p.app, FIX, body.clone()).await;
    assert!(started.elapsed() < std::time::Duration::from_secs(6));
    assert_eq!(s, StatusCode::BAD_REQUEST, "{v}");
    untouched("GitHub timeout");

    // Signed out.
    p.gh.set(Pulls::List(vec![task_pr(
        1,
        "Fix the typo",
        "content/fix-typo",
        "bob",
        "f",
    )]));
    p.state.github.sign_out().await;
    let (s, v) = post(&p.app, FIX, body).await;
    assert_eq!(s, StatusCode::BAD_REQUEST, "{v}");
    untouched("signed out");
    let _ = &p.remote;
}

// ---------- any branch (S2): task branches beyond content/* ----------

/// Whether `branch` carries the picked-up marker in `dir`'s git config.
fn marked(dir: &Path, branch: &str) -> bool {
    Command::new("git")
        .args(["config", "--get", &format!("branch.{branch}.orsoTask")])
        .current_dir(dir)
        .output()
        .unwrap()
        .status
        .success()
}

/// [`work_and_remote`], plus a teammate's `feature/x` on the remote only. Returns its tip.
fn work_with_feature(tmp: &Path) -> (PathBuf, PathBuf, String) {
    let (work, remote) = work_and_remote(tmp);
    let tip = push_teammate_branch(tmp, &remote, "feature/x", "feature.md");
    (work, remote, tip)
}

/// F3.6, F3.7: `content/*` and picked-up (marked) branches are tasks; `main` and a developer's
/// own branch never are.
#[tokio::test]
async fn is_task_branch_is_content_or_a_marked_branch_never_main() {
    let tmp = tempfile::tempdir().unwrap();
    let (work, _) = work_and_remote(tmp.path());
    git_cli(&work, &["branch", "fix/foo"]);
    git_cli(&work, &["branch", "feature/y"]);
    git_cli(&work, &["config", "branch.feature/y.orsoTask", "true"]);
    git_cli(&work, &["config", "branch.main.orsoTask", "true"]);

    assert!(changes::is_task_branch(&work, "content/fix-typo").await);
    assert!(changes::is_task_branch(&work, "feature/y").await);
    assert!(!changes::is_task_branch(&work, "fix/foo").await);
    assert!(!changes::is_task_branch(&work, "main").await);
    assert!(!changes::is_task_branch(&work, "").await);
}

/// F3.1, F3.7: a non-`content/*` head is fetched, tracked, checked out and marked as a task;
/// `main` is refused.
#[tokio::test]
async fn pick_up_of_a_non_content_branch_marks_it_as_the_active_task() {
    let tmp = tempfile::tempdir().unwrap();
    let (work, _, _) = work_with_feature(tmp.path());

    let change = changes::pick_up(&work, "feature/x", &[]).await.unwrap();
    assert_eq!(change.branch, "feature/x");
    assert_eq!(current_branch(&work), "feature/x");
    assert_eq!(
        git_cli(
            &work,
            &["rev-parse", "--abbrev-ref", "feature/x@{upstream}"]
        ),
        "origin/feature/x"
    );
    assert!(marked(&work, "feature/x"));
    assert_eq!(
        changes::active(&work).await.unwrap().unwrap().branch,
        "feature/x"
    );

    let err = changes::pick_up(&work, "main", &[]).await.unwrap_err();
    assert_eq!(err.code, ErrorCode::Badreq, "{err:?}");
    assert!(!marked(&work, "main"));
}

/// F3.2: `active` reads the marker only, so no GitHub is needed.
#[tokio::test]
async fn active_on_a_marked_branch_is_the_task_without_github() {
    let tmp = tempfile::tempdir().unwrap();
    let (work, _) = work_and_remote(tmp.path());
    git_cli(&work, &["checkout", "-q", "-b", "feature/y"]);
    assert!(changes::active(&work).await.unwrap().is_none());
    git_cli(&work, &["config", "branch.feature/y.orsoTask", "true"]);
    git_cli(
        &work,
        &["config", "branch.feature/y.description", "Feature Y"],
    );
    let active = changes::active(&work).await.unwrap().unwrap();
    assert_eq!(
        (active.branch.as_str(), active.title.as_str()),
        ("feature/y", "Feature Y")
    );
}

/// F3.3, F3.5, F3.6: the list shows marked branches with work of their own, never an unmarked
/// one, and unmarks a marked branch whose tip is in `main`.
#[tokio::test]
async fn list_shows_marked_branches_and_unmarks_one_whose_tip_is_in_main() {
    let tmp = tempfile::tempdir().unwrap();
    let (work, _) = work_and_remote(tmp.path());
    // A developer's own branch, with work, never picked up.
    git_cli(&work, &["checkout", "-q", "-b", "fix/foo"]);
    commit_file(&work, "foo.md", "foo\n");
    // A picked-up branch with work.
    git_cli(&work, &["checkout", "-q", "-b", "feature/y", "main"]);
    commit_file(&work, "y.md", "y\n");
    git_cli(&work, &["config", "branch.feature/y.orsoTask", "true"]);
    // A picked-up branch whose work is in main already: its own commit, merged since.
    git_cli(&work, &["checkout", "-q", "-b", "feature/done", "main"]);
    commit_file(&work, "done.md", "done\n");
    git_cli(&work, &["config", "branch.feature/done.orsoTask", "true"]);
    git_cli(&work, &["checkout", "-q", "main"]);
    git_cli(
        &work,
        &[
            "merge",
            "-q",
            "--no-ff",
            "-m",
            "Merge feature/done",
            "feature/done",
        ],
    );

    let listed = changes::list(&work).await.unwrap();
    assert_eq!(
        listed.iter().map(|c| c.branch.as_str()).collect::<Vec<_>>(),
        vec!["feature/y"]
    );
    assert!(marked(&work, "feature/y"));
    assert!(
        !marked(&work, "feature/done"),
        "tip in main: no longer a task"
    );
    assert!(!changes::is_task_branch(&work, "feature/done").await);
}

/// F3.4: a marked branch is pushed; an unmarked non-`content/*` one is refused.
#[tokio::test]
async fn push_sends_a_marked_branch_and_refuses_an_unmarked_one() {
    let tmp = tempfile::tempdir().unwrap();
    let (work, remote, _) = work_with_feature(tmp.path());
    changes::pick_up(&work, "feature/x", &[]).await.unwrap();
    commit_file(&work, "more.md", "more\n");
    changes::push(&work, "feature/x", &[]).await.unwrap();
    assert_eq!(
        git_cli(&remote, &["rev-parse", "refs/heads/feature/x"]),
        git_cli(&work, &["rev-parse", "feature/x"])
    );

    git_cli(&work, &["checkout", "-q", "-b", "fix/foo", "main"]);
    let err = changes::push(&work, "fix/foo", &[]).await.unwrap_err();
    assert_eq!(err.code, ErrorCode::Badreq, "{err:?}");
    assert!(!ref_exists(&remote, "refs/heads/fix/foo"));
}

/// F3.8: Update from main leaves a picked-up `feature/x` alone (no merge, no conflict to
/// resolve), and Delete and Clean up refuse it.
#[tokio::test]
async fn get_latest_and_delete_leave_a_marked_branch_alone() {
    let tmp = tempfile::tempdir().unwrap();
    let (work, remote, tip) = work_with_feature(tmp.path());
    changes::pick_up(&work, "feature/x", &[]).await.unwrap();
    // main moves on, colliding with feature/x's file.
    let mate = tmp.path().join("mate-main");
    git_cli(
        tmp.path(),
        &[
            "clone",
            "-q",
            remote.to_str().unwrap(),
            mate.to_str().unwrap(),
        ],
    );
    commit_file(&mate, "feature.md", "main's version\n");
    git_cli(&mate, &["push", "-q", "origin", "HEAD:main"]);

    let update = changes::get_latest(&work, &[]).await.unwrap();
    assert!(update.conflicts.is_empty(), "{:?}", update.conflicts);
    assert!(update.updated.iter().all(|c| c.branch != "feature/x"));
    assert_eq!(git_cli(&work, &["rev-parse", "feature/x"]), tip);

    let err = changes::check_discard(&work, "feature/x")
        .await
        .unwrap_err();
    assert_eq!(err.code, ErrorCode::Badreq, "{err:?}");
    assert!(changes::check_cleanup(&work, "feature/x").await.is_err());
}

/// Write `prLabels` into the project's `orso.yml`.
fn set_pr_labels(dir: &Path, labels: &[&str]) {
    let list = labels.join(", ");
    std::fs::write(dir.join("orso.yml"), format!("prLabels: [{list}]\n")).unwrap();
}

/// A PR like [`task_pr`] with these `labels`.
fn labelled_pr(number: u64, branch: &str, labels: &[&str]) -> Value {
    let mut pr = task_pr(number, &format!("PR {number}"), branch, "bob", "s");
    pr["labels"] = json!(labels
        .iter()
        .map(|l| json!({ "name": l }))
        .collect::<Vec<_>>());
    pr
}

/// F1.2: remote rows come from the project's labels, any letter case, on any branch.
#[tokio::test]
async fn list_offers_prs_with_the_projects_labels_on_any_branch() {
    let p = github_project().await;
    set_pr_labels(&p.dir, &["content", "review"]);
    p.gh.set(Pulls::List(vec![
        labelled_pr(1, "feature/a", &["Content"]),
        labelled_pr(2, "feature/b", &["REVIEW"]),
        labelled_pr(3, "feature/c", &["orso"]),
        labelled_pr(4, "main", &["content"]),
    ]));
    let (s, v) = get_json(&p.app, &format!("/api/changes?project={}", p.id)).await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(
        branches(&v),
        vec!["content/launch", "feature/a", "feature/b"],
        "{v}"
    );
}

/// F1.3: with labelling off, only `content/*` heads are task PRs.
#[tokio::test]
async fn list_with_no_labels_offers_content_heads_only() {
    let p = github_project().await;
    set_pr_labels(&p.dir, &[]);
    p.gh.set(Pulls::List(vec![
        labelled_pr(1, "feature/a", &["orso"]),
        labelled_pr(2, "content/fix-typo", &[]),
    ]));
    let (s, v) = get_json(&p.app, &format!("/api/changes?project={}", p.id)).await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(
        branches(&v),
        vec!["content/launch", "content/fix-typo"],
        "{v}"
    );
}

const FEATURE: &str = "/api/changes/feature%2Fx/switch";

/// F3.1, F3.2, F3.3: picked up through the route, `feature/x` is the active task under its PR's
/// title, stays so without GitHub, and is a local row afterwards.
#[tokio::test]
async fn switch_remote_picks_up_a_labelled_pr_on_any_branch() {
    let p = github_project().await;
    push_teammate_branch(p._tmp.path(), &p.remote, "feature/x", "feature.md");
    p.gh.set(Pulls::List(vec![task_pr(
        7,
        "Feature X",
        "feature/x",
        "bob",
        "x",
    )]));

    let (s, v) = post(&p.app, FEATURE, json!({ "project": p.id, "remote": true })).await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(v, json!({ "branch": "feature/x", "title": "Feature X" }));
    assert_eq!(current_branch(&p.dir), "feature/x");

    let active = format!("/api/changes/active?project={}", p.id);
    let (s, v) = get_json(&p.app, &active).await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(v["title"], "Feature X", "{v}");
    p.gh.set(Pulls::Fail);
    let (s, v) = get_json(&p.app, &active).await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(v["branch"], "feature/x", "{v}");

    p.gh.set(Pulls::List(vec![task_pr(
        7,
        "Feature X",
        "feature/x",
        "bob",
        "x",
    )]));
    let (_, v) = get_json(&p.app, &format!("/api/changes?project={}", p.id)).await;
    let row = v["changes"]
        .as_array()
        .unwrap()
        .iter()
        .find(|c| c["branch"] == "feature/x")
        .cloned()
        .unwrap_or_else(|| panic!("feature/x not listed: {v}"));
    assert!(row.get("remote").is_none(), "{v}");
}

/// F3.6, F3.7: a developer's own branch is neither listed nor switchable, and a PR with head
/// `main` is neither listed nor picked up.
#[tokio::test]
async fn switch_refuses_an_unmarked_branch_and_main() {
    let p = github_project().await;
    git_cli(&p.dir, &["checkout", "-q", "-b", "fix/foo"]);
    commit_file(&p.dir, "foo.md", "foo\n");
    git_cli(&p.dir, &["checkout", "-q", "content/launch"]);
    p.gh.set(Pulls::List(vec![task_pr(5, "Main", "main", "bob", "m")]));

    let (s, v) = get_json(&p.app, &format!("/api/changes?project={}", p.id)).await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(branches(&v), vec!["content/launch"], "{v}");

    let (s, v) = post(
        &p.app,
        "/api/changes/fix%2Ffoo/switch",
        json!({ "project": p.id }),
    )
    .await;
    assert_eq!(s, StatusCode::BAD_REQUEST, "{v}");
    let (s, v) = post(
        &p.app,
        "/api/changes/main/switch",
        json!({ "project": p.id, "remote": true }),
    )
    .await;
    assert_eq!(s, StatusCode::BAD_REQUEST, "{v}");
    assert_eq!(current_branch(&p.dir), "content/launch");
    assert!(!marked(&p.dir, "fix/foo"));
    assert!(!marked(&p.dir, "main"));
}

/// F3.5: once GitHub answers without an open task PR for `feature/x` (closed, merged or
/// unlabelled), the list drops it and unmarks it; a failing GitHub changes nothing.
#[tokio::test]
async fn list_unmarks_a_picked_up_branch_whose_pr_is_no_longer_a_task() {
    let p = github_project().await;
    push_teammate_branch(p._tmp.path(), &p.remote, "feature/x", "feature.md");
    p.gh.set(Pulls::List(vec![task_pr(
        7,
        "Feature X",
        "feature/x",
        "bob",
        "x",
    )]));
    let (s, v) = post(&p.app, FEATURE, json!({ "project": p.id, "remote": true })).await;
    assert_eq!(s, StatusCode::OK, "{v}");
    let list = format!("/api/changes?project={}", p.id);

    p.gh.set(Pulls::Fail);
    let (_, v) = get_json(&p.app, &list).await;
    assert!(branches(&v).contains(&"feature/x".to_string()), "{v}");
    assert!(marked(&p.dir, "feature/x"));

    let mut closed = task_pr(7, "Feature X", "feature/x", "bob", "x");
    closed["state"] = json!("closed");
    let mut merged = closed.clone();
    merged["merged_at"] = json!("2026-01-01T00:00:00Z");
    let unlabelled = labelled_pr(7, "feature/x", &[]);
    for (why, pr) in [
        ("closed", closed),
        ("merged", merged),
        ("unlabelled", unlabelled),
    ] {
        git_cli(&p.dir, &["config", "branch.feature/x.orsoTask", "true"]);
        p.gh.set(Pulls::List(vec![pr]));
        let (s, v) = get_json(&p.app, &list).await;
        assert_eq!(s, StatusCode::OK, "{why}: {v}");
        assert_eq!(branches(&v), vec!["content/launch"], "{why}: {v}");
        assert!(!marked(&p.dir, "feature/x"), "{why}");
        let (s, _) = get_json(&p.app, &format!("/api/changes/active?project={}", p.id)).await;
        assert_eq!(s, StatusCode::NOT_FOUND, "{why}: no longer the active task");
    }
}

/// F2.6 on any branch: a non-`content/*` head whose PR has none of the project's labels is
/// not a task PR, so it is refused and nothing is fetched or marked.
#[tokio::test]
async fn switch_remote_refuses_a_branch_whose_pr_lacks_the_projects_labels() {
    let p = github_project().await;
    push_teammate_branch(p._tmp.path(), &p.remote, "feature/z", "z.md");
    p.gh.set(Pulls::List(vec![labelled_pr(9, "feature/z", &["wip"])]));
    let (s, v) = post(
        &p.app,
        "/api/changes/feature%2Fz/switch",
        json!({ "project": p.id, "remote": true }),
    )
    .await;
    assert_eq!(s, StatusCode::BAD_REQUEST, "{v}");
    assert_eq!(current_branch(&p.dir), "content/launch");
    assert!(!ref_exists(&p.dir, "refs/heads/feature/z"));
    assert!(!ref_exists(&p.dir, "refs/remotes/origin/feature/z"));
    assert!(!marked(&p.dir, "feature/z"));
}

/// F3.8: sharing a picked-up `feature/x` that collides with its remote copy never opens a
/// conflict session, so there is nothing to resolve; the branch is left as it was.
#[tokio::test]
async fn share_never_opens_a_conflict_to_resolve_on_a_picked_up_branch() {
    let p = github_project().await;
    push_teammate_branch(p._tmp.path(), &p.remote, "feature/x", "feature.md");
    p.gh.set(Pulls::List(vec![task_pr(
        7,
        "Feature X",
        "feature/x",
        "bob",
        "x",
    )]));
    let (s, v) = post(&p.app, FEATURE, json!({ "project": p.id, "remote": true })).await;
    assert_eq!(s, StatusCode::OK, "{v}");
    commit_file(&p.dir, "feature.md", "mine\n");
    let local = git_cli(&p.dir, &["rev-parse", "feature/x"]);
    // A teammate pushes a colliding edit to the same file.
    let mate = p._tmp.path().join("mate-feature");
    git_cli(
        p._tmp.path(),
        &[
            "clone",
            "-q",
            "--branch",
            "feature/x",
            p.remote.to_str().unwrap(),
            mate.to_str().unwrap(),
        ],
    );
    commit_file(&mate, "feature.md", "theirs\n");
    git_cli(&mate, &["push", "-q", "origin", "HEAD:feature/x"]);

    let (s, v) = post(
        &p.app,
        "/api/changes/feature%2Fx/share",
        json!({ "project": p.id }),
    )
    .await;
    assert!(v.get("conflict").is_none(), "{s}: {v}");
    let (_, v) = get_json(&p.app, &format!("/api/changes/conflicts?project={}", p.id)).await;
    assert_eq!(v["sessions"], json!([]), "{v}");
    assert_eq!(git_cli(&p.dir, &["rev-parse", "feature/x"]), local);
}

/// F1.2, F3.3: an open task PR whose branch is local but not (or no longer) a task is still
/// offered, as a remote row; picking it marks it and it becomes a local task row.
#[tokio::test]
async fn list_offers_a_task_pr_whose_local_branch_is_not_a_task() {
    let p = github_project().await;
    git_cli(&p.dir, &["checkout", "-q", "-b", "fix/foo"]);
    commit_file(&p.dir, "foo.md", "foo\n");
    git_cli(&p.dir, &["checkout", "-q", "content/launch"]);
    p.gh.set(Pulls::List(vec![task_pr(
        8, "Fix foo", "fix/foo", "ada", "f",
    )]));
    let list = format!("/api/changes?project={}", p.id);

    let (s, v) = get_json(&p.app, &list).await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(branches(&v), vec!["content/launch", "fix/foo"], "{v}");
    assert_eq!(v["changes"][1]["remote"], true, "{v}");

    let (s, v) = post(
        &p.app,
        "/api/changes/fix%2Ffoo/switch",
        json!({ "project": p.id, "remote": true }),
    )
    .await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(v, json!({ "branch": "fix/foo", "title": "Fix foo" }));
    assert_eq!(current_branch(&p.dir), "fix/foo");
    let (_, v) = get_json(&p.app, &list).await;
    let mut listed = branches(&v);
    listed.sort();
    assert_eq!(listed, vec!["content/launch", "fix/foo"], "{v}");
    assert!(
        v["changes"]
            .as_array()
            .unwrap()
            .iter()
            .all(|c| c.get("remote").is_none()),
        "{v}"
    );
}

/// F3.5 under load: two lists at once both answer and leave every marker cleared, writing git
/// config under the repo lock (no "could not lock config file").
#[tokio::test]
async fn two_lists_at_once_both_clear_the_markers() {
    let p = github_project().await;
    push_teammate_branch(p._tmp.path(), &p.remote, "feature/x", "feature.md");
    p.gh.set(Pulls::List(vec![task_pr(
        7,
        "Feature X",
        "feature/x",
        "bob",
        "x",
    )]));
    let (s, v) = post(&p.app, FEATURE, json!({ "project": p.id, "remote": true })).await;
    assert_eq!(s, StatusCode::OK, "{v}");
    let list = format!("/api/changes?project={}", p.id);
    let all = ["feature/x", "feature/p", "feature/q", "feature/r"];
    for n in 0..5 {
        for b in all {
            if b != "feature/x" {
                git_cli(&p.dir, &["branch", "-f", b, "feature/x"]);
            }
            git_cli(&p.dir, &["config", &format!("branch.{b}.orsoTask"), "true"]);
        }
        p.gh.set(Pulls::List(vec![]));
        let (a, b) = tokio::join!(get_json(&p.app, &list), get_json(&p.app, &list));
        assert_eq!(a.0, StatusCode::OK, "round {n}: {}", a.1);
        assert_eq!(b.0, StatusCode::OK, "round {n}: {}", b.1);
        for b in all {
            assert!(!marked(&p.dir, b), "round {n}: {b} still marked");
        }
    }
}

/// F3.4: sharing a picked-up `feature/x` pushes to it and reuses its PR.
#[tokio::test]
async fn share_pushes_a_picked_up_branch_to_its_existing_pr() {
    let p = github_project().await;
    push_teammate_branch(p._tmp.path(), &p.remote, "feature/x", "feature.md");
    p.gh.set(Pulls::List(vec![task_pr(
        7,
        "Feature X",
        "feature/x",
        "bob",
        "x",
    )]));
    let (s, v) = post(&p.app, FEATURE, json!({ "project": p.id, "remote": true })).await;
    assert_eq!(s, StatusCode::OK, "{v}");

    let (s, v) = post(
        &p.app,
        "/api/changes/feature%2Fx/share",
        json!({ "project": p.id }),
    )
    .await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(v["prUrl"], "https://github.com/acme/site/pull/7", "{v}");
    assert_eq!(
        git_cli(&p.remote, &["rev-parse", "refs/heads/feature/x"]),
        git_cli(&p.dir, &["rev-parse", "feature/x"])
    );
}

/// Hold `dir`'s git config lock, as another git process would, so config writes fail.
fn lock_git_config(dir: &Path) -> PathBuf {
    let lock = dir.join(".git/config.lock");
    std::fs::write(&lock, "").unwrap();
    lock
}

/// F1.8: clearing a marker is best effort. With git config locked, the list still returns its
/// rows; a branch whose tip is in `main` is still left out, and unmarked on a later list.
#[tokio::test]
async fn list_returns_its_rows_when_a_marker_cannot_be_cleared() {
    let tmp = tempfile::tempdir().unwrap();
    let (work, _) = work_and_remote(tmp.path());
    git_cli(&work, &["checkout", "-q", "-b", "feature/y"]);
    commit_file(&work, "y.md", "y\n");
    git_cli(&work, &["config", "branch.feature/y.orsoTask", "true"]);
    // Picked up, with no work of its own: its tip is in main.
    git_cli(&work, &["branch", "feature/done", "main"]);
    git_cli(&work, &["config", "branch.feature/done.orsoTask", "true"]);

    let lock = lock_git_config(&work);
    let listed = changes::list(&work).await.unwrap();
    assert_eq!(
        listed.iter().map(|c| c.branch.as_str()).collect::<Vec<_>>(),
        vec!["feature/y"]
    );
    assert!(marked(&work, "feature/done"), "the write failed");

    std::fs::remove_file(lock).unwrap();
    changes::list(&work).await.unwrap();
    assert!(!marked(&work, "feature/done"));
}

/// F1.8: when GitHub says a picked-up branch's PR is gone but its marker can't be cleared,
/// `GET /api/changes` still answers with the other rows.
#[tokio::test]
async fn list_route_returns_its_rows_when_a_marker_cannot_be_cleared() {
    let p = github_project().await;
    push_teammate_branch(p._tmp.path(), &p.remote, "feature/x", "feature.md");
    p.gh.set(Pulls::List(vec![task_pr(
        7,
        "Feature X",
        "feature/x",
        "bob",
        "x",
    )]));
    let (s, v) = post(&p.app, FEATURE, json!({ "project": p.id, "remote": true })).await;
    assert_eq!(s, StatusCode::OK, "{v}");

    let mut closed = task_pr(7, "Feature X", "feature/x", "bob", "x");
    closed["state"] = json!("closed");
    p.gh.set(Pulls::List(vec![
        closed,
        task_pr(8, "Fix typo", "content/fix-typo", "bob", "t"),
    ]));
    let lock = lock_git_config(&p.dir);
    let (s, v) = get_json(&p.app, &format!("/api/changes?project={}", p.id)).await;
    std::fs::remove_file(lock).unwrap();
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(
        branches(&v),
        vec!["content/launch", "content/fix-typo"],
        "{v}"
    );
}

/// F3.7 on a case-insensitive filesystem: `Main` or `MAIN` would land on local `main`, so no
/// letter case of `main` is a task, picked up, or offered as a remote row.
#[tokio::test]
async fn main_in_any_letter_case_is_never_a_task() {
    let tmp = tempfile::tempdir().unwrap();
    let (work, _) = work_and_remote(tmp.path());
    git_cli(&work, &["config", "branch.Main.orsoTask", "true"]);
    assert!(!changes::is_task_branch(&work, "Main").await);
    assert!(!changes::is_task_branch(&work, "MAIN").await);
    let err = changes::pick_up(&work, "Main", &[]).await.unwrap_err();
    assert_eq!(err.code, ErrorCode::Badreq, "{err:?}");

    let p = github_project().await;
    p.gh.set(Pulls::List(vec![
        task_pr(5, "Main", "Main", "bob", "m"),
        task_pr(6, "MAIN", "MAIN", "bob", "n"),
    ]));
    let (s, v) = get_json(&p.app, &format!("/api/changes?project={}", p.id)).await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(branches(&v), vec!["content/launch"], "{v}");
    let (s, v) = post(
        &p.app,
        "/api/changes/Main/switch",
        json!({ "project": p.id, "remote": true }),
    )
    .await;
    assert_eq!(s, StatusCode::BAD_REQUEST, "{v}");
    assert_eq!(current_branch(&p.dir), "content/launch");
    assert!(!marked(&p.dir, "Main"));
}

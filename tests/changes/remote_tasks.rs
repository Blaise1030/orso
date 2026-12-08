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
    for branch in ["main", "fix/ci", "content/../main"] {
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
        // Remote rows are content/* heads only in this slice.
        task_pr(4, "Feature", "feature/x", "bob", "x"),
    ]));

    let (s, v) = get_json(&p.app, &format!("/api/changes?project={}", p.id)).await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(
        branches(&v),
        vec!["content/launch", "content/fix-typo", "content/draft-notes"],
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

    // No open task PR has it as head (closed, unlabelled on a task branch? listed only if open).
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

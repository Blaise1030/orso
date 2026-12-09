//! `GET`/`PUT /api/setup/keybindings`: the designer's keybinding overrides, kept by the
//! daemon because the desktop UI's origin (and its local storage) changes on every launch.
//!
//! The preference file lives in the per-user prefs folder, which `ORSO_RUNTIME_DIR` moves.
//! Every test here shares one throwaway folder for the whole process, so they take a lock and
//! start from an empty one.

use std::path::{Path, PathBuf};
use std::sync::OnceLock;

use axum::body::Body;
use axum::http::{header, Method, Request, StatusCode};
use http_body_util::BodyExt;
use orso::config::Config;
use orso::http;
use orso::state::AppState;
use serde_json::{json, Value};
use tokio::sync::{Mutex, MutexGuard};
use tower::ServiceExt;

const TOKEN: &str = "abc123";

static LOCK: Mutex<()> = Mutex::const_new(());
static PREFS: OnceLock<tempfile::TempDir> = OnceLock::new();

/// An empty prefs folder, held by this test alone until the guard drops.
async fn empty_prefs() -> (MutexGuard<'static, ()>, PathBuf) {
    let guard = LOCK.lock().await;
    let root = PREFS.get_or_init(|| {
        let dir = tempfile::tempdir().unwrap();
        // `prefs_dir()` is the parent of the runtime dir.
        std::env::set_var("ORSO_RUNTIME_DIR", dir.path().join("runtimes"));
        dir
    });
    for entry in std::fs::read_dir(root.path()).unwrap() {
        let path = entry.unwrap().path();
        if path.is_file() {
            std::fs::remove_file(path).unwrap();
        }
    }
    (guard, root.path().join("keybindings.json"))
}

fn app(projects: &Path) -> axum::Router {
    http::router(AppState::new(Config {
        projects_dir: projects.to_path_buf(),
        token: Some(TOKEN.into()),
        ..Default::default()
    }))
}

async fn call(method: Method, body: Option<Vec<u8>>) -> (StatusCode, Value) {
    let projects = tempfile::tempdir().unwrap();
    let mut req = Request::builder()
        .method(method)
        .uri("/api/setup/keybindings")
        .header(header::HOST, "localhost")
        .header(header::AUTHORIZATION, format!("Bearer {TOKEN}"));
    let body = match body {
        Some(bytes) => {
            req = req.header(header::CONTENT_TYPE, "application/json");
            Body::from(bytes)
        }
        None => Body::empty(),
    };
    let res = app(projects.path())
        .oneshot(req.body(body).unwrap())
        .await
        .unwrap();
    let status = res.status();
    let bytes = res.into_body().collect().await.unwrap().to_bytes();
    (
        status,
        serde_json::from_slice(&bytes).unwrap_or(Value::Null),
    )
}

async fn put(body: Value) -> (StatusCode, Value) {
    call(Method::PUT, Some(body.to_string().into_bytes())).await
}

#[tokio::test]
async fn reads_null_until_overrides_are_saved() {
    let (_guard, _file) = empty_prefs().await;

    let (status, body) = call(Method::GET, None).await;

    assert_eq!(status, StatusCode::OK);
    assert_eq!(body, json!({ "overrides": null }));
}

#[tokio::test]
async fn saved_overrides_read_back_with_null_as_no_key() {
    let (_guard, _file) = empty_prefs().await;
    let overrides = json!({ "newTask": "Mod+Shift+K", "chat": null });

    let (status, body) = put(json!({ "overrides": overrides })).await;
    assert_eq!(status, StatusCode::OK);
    assert_eq!(body, json!({ "overrides": overrides }));

    let (status, body) = call(Method::GET, None).await;
    assert_eq!(status, StatusCode::OK);
    assert_eq!(body, json!({ "overrides": overrides }));
}

#[tokio::test]
async fn an_empty_map_is_saved_so_reset_all_survives_a_relaunch() {
    let (_guard, _file) = empty_prefs().await;
    put(json!({ "overrides": { "newTask": "Mod+Shift+K" } })).await;

    let (status, _) = put(json!({ "overrides": {} })).await;
    assert_eq!(status, StatusCode::OK);

    let (_, body) = call(Method::GET, None).await;
    assert_eq!(body, json!({ "overrides": {} }));
}

#[tokio::test]
async fn overrides_that_are_not_a_map_of_key_strings_or_null_are_refused_and_the_file_kept() {
    let (_guard, file) = empty_prefs().await;
    let saved = json!({ "overrides": { "newTask": "Mod+Shift+K" } });
    put(saved.clone()).await;
    let before = std::fs::read(&file).unwrap();

    let bad = [
        json!({ "overrides": ["Mod+K"] }),
        json!({ "overrides": "Mod+K" }),
        json!({ "overrides": null }),
        json!({ "overrides": { "newTask": 7 } }),
        json!({ "overrides": { "newTask": true } }),
        json!({ "overrides": { "newTask": ["Mod+K"] } }),
        json!({ "overrides": { "newTask": { "key": "Mod+K" } } }),
        json!({ "newTask": "Mod+K" }),
        json!([]),
    ];
    for body in bad {
        let (status, reply) = put(body.clone()).await;
        assert_eq!(status, StatusCode::BAD_REQUEST, "{body}");
        assert_eq!(reply["error"]["code"], "BADREQ", "{body}");
    }
    let (status, _) = call(Method::PUT, Some(b"{not json".to_vec())).await;
    assert_eq!(status, StatusCode::BAD_REQUEST);

    assert_eq!(std::fs::read(&file).unwrap(), before);
}

#[tokio::test]
async fn more_than_100_entries_are_refused_and_100_are_kept() {
    let (_guard, file) = empty_prefs().await;
    let map = |n: usize| -> Value {
        (0..n)
            .map(|i| (format!("a{i}"), json!("Mod+K")))
            .collect::<serde_json::Map<_, _>>()
            .into()
    };

    let (status, reply) = put(json!({ "overrides": map(101) })).await;
    assert_eq!(status, StatusCode::BAD_REQUEST);
    assert_eq!(reply["error"]["code"], "BADREQ");
    assert!(!file.exists());

    let (status, _) = put(json!({ "overrides": map(100) })).await;
    assert_eq!(status, StatusCode::OK);
    let (_, body) = call(Method::GET, None).await;
    assert_eq!(body["overrides"].as_object().unwrap().len(), 100);
}

#[tokio::test]
async fn a_body_over_8_kb_is_refused_and_the_file_kept() {
    let (_guard, file) = empty_prefs().await;
    put(json!({ "overrides": { "newTask": "Mod+Shift+K" } })).await;
    let before = std::fs::read(&file).unwrap();

    // One entry, so only the size can be wrong.
    let (status, reply) = put(json!({ "overrides": { "newTask": "K".repeat(8 * 1024) } })).await;

    assert_eq!(status, StatusCode::BAD_REQUEST);
    assert_eq!(reply["error"]["code"], "BADREQ");
    assert_eq!(std::fs::read(&file).unwrap(), before);
}

#[tokio::test]
async fn a_body_just_under_8_kb_is_saved() {
    let (_guard, _file) = empty_prefs().await;
    // Four entries (so not the entry count), about 7.9 KB of body in all.
    let long = "K".repeat(1_950);
    let overrides = json!({ "a": long, "b": long, "c": long, "d": long });
    let size = json!({ "overrides": overrides }).to_string().len();
    assert!((7_000..8 * 1024).contains(&size), "{size}");

    let (status, _) = put(json!({ "overrides": overrides })).await;

    assert_eq!(status, StatusCode::OK);
    let (_, body) = call(Method::GET, None).await;
    assert_eq!(body, json!({ "overrides": overrides }));
}

#[tokio::test]
async fn a_file_that_is_not_a_map_reads_as_no_overrides() {
    let (_guard, file) = empty_prefs().await;
    std::fs::write(&file, b"[\"Mod+K\"]").unwrap();

    let (status, body) = call(Method::GET, None).await;

    assert_eq!(status, StatusCode::OK);
    assert_eq!(body, json!({ "overrides": null }));
}

#[tokio::test]
async fn saving_requires_the_token_too() {
    let (_guard, file) = empty_prefs().await;
    let projects = tempfile::tempdir().unwrap();
    let req = Request::builder()
        .method(Method::PUT)
        .uri("/api/setup/keybindings")
        .header(header::HOST, "localhost")
        .header(header::CONTENT_TYPE, "application/json")
        .body(Body::from(
            json!({ "overrides": { "newTask": "Mod+K" } }).to_string(),
        ))
        .unwrap();

    let res = app(projects.path()).oneshot(req).await.unwrap();

    assert_eq!(res.status(), StatusCode::UNAUTHORIZED);
    assert!(!file.exists());
}

#[tokio::test]
async fn requires_the_token() {
    let (_guard, _file) = empty_prefs().await;
    let projects = tempfile::tempdir().unwrap();
    let req = Request::builder()
        .uri("/api/setup/keybindings")
        .header(header::HOST, "localhost")
        .body(Body::empty())
        .unwrap();

    let res = app(projects.path()).oneshot(req).await.unwrap();

    assert_eq!(res.status(), StatusCode::UNAUTHORIZED);
}

//! `GET`/`PUT /api/setup/features`: the experimental features the designer turned on
//! (App settings → Experimental), kept by the daemon because the desktop UI's origin (and
//! its local storage) changes on every launch.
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
    (guard, root.path().join("features.json"))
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
        .uri("/api/setup/features")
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
async fn nothing_is_turned_on_until_saved() {
    let (_guard, _file) = empty_prefs().await;

    let (status, body) = call(Method::GET, None).await;

    assert_eq!(status, StatusCode::OK);
    assert_eq!(body, json!({ "enabled": [] }));
}

#[tokio::test]
async fn turned_on_features_read_back_without_repeats() {
    let (_guard, _file) = empty_prefs().await;

    let (status, body) = put(json!({ "enabled": ["plugins", "plugins"] })).await;
    assert_eq!(status, StatusCode::OK);
    assert_eq!(body, json!({ "enabled": ["plugins"] }));

    let (status, body) = call(Method::GET, None).await;
    assert_eq!(status, StatusCode::OK);
    assert_eq!(body, json!({ "enabled": ["plugins"] }));
}

#[tokio::test]
async fn an_empty_list_turns_everything_off_again() {
    let (_guard, _file) = empty_prefs().await;
    put(json!({ "enabled": ["plugins"] })).await;

    let (status, _) = put(json!({ "enabled": [] })).await;
    assert_eq!(status, StatusCode::OK);

    let (_, body) = call(Method::GET, None).await;
    assert_eq!(body, json!({ "enabled": [] }));
}

#[tokio::test]
async fn a_list_that_is_not_short_feature_ids_is_refused_and_the_file_kept() {
    let (_guard, file) = empty_prefs().await;
    put(json!({ "enabled": ["plugins"] })).await;
    let before = std::fs::read(&file).unwrap();

    let bad = [
        json!({ "enabled": "plugins" }),
        json!({ "enabled": null }),
        json!({ "enabled": [7] }),
        json!({ "enabled": [""] }),
        json!({ "enabled": ["x".repeat(65)] }),
        json!({ "enabled": (0..65).map(|i| format!("f{i}")).collect::<Vec<_>>() }),
        // 64 valid ids of 64 characters: only the body, over 4 KB, is too big.
        json!({ "enabled": (0..64).map(|i| format!("{i:0>64}")).collect::<Vec<_>>() }),
        json!({ "plugins": true }),
        json!([]),
    ];
    for body in bad {
        let (status, reply) = put(body.clone()).await;
        assert_eq!(status, StatusCode::BAD_REQUEST, "{body}");
        assert_eq!(reply["error"]["code"], "BADREQ", "{body}");
    }
    assert_eq!(std::fs::read(&file).unwrap(), before);
}

#[tokio::test]
async fn needs_the_daemon_token() {
    let (_guard, _file) = empty_prefs().await;
    let projects = tempfile::tempdir().unwrap();
    let res = app(projects.path())
        .oneshot(
            Request::builder()
                .uri("/api/setup/features")
                .header(header::HOST, "localhost")
                .body(Body::empty())
                .unwrap(),
        )
        .await
        .unwrap();
    assert_eq!(res.status(), StatusCode::UNAUTHORIZED);
}

#[tokio::test]
async fn an_unreadable_file_reads_as_nothing_turned_on() {
    let (_guard, file) = empty_prefs().await;
    std::fs::write(&file, "{not json").unwrap();

    let (status, body) = call(Method::GET, None).await;

    assert_eq!(status, StatusCode::OK);
    assert_eq!(body, json!({ "enabled": [] }));
}

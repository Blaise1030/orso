//! `/api/projects/{id}/pins`: the canvas comment pins. Criteria F1.4, F1.6, F1.7 and F2.4 of
//! `docs/specs/2026-12-06-canvas-comments.md`, exercised through the real router.

use std::path::PathBuf;

use axum::body::Body;
use axum::http::{header, Request, StatusCode};
use http_body_util::BodyExt;
use orso::config::Config;
use orso::http;
use orso::state::AppState;
use serde_json::{json, Value};
use tower::ServiceExt;

struct Env {
    _tmp: tempfile::TempDir,
    root: PathBuf,
    state: AppState,
    project: String,
}

async fn env() -> Env {
    let tmp = tempfile::tempdir().unwrap();
    let root = tmp.path().to_path_buf();
    let config = Config {
        projects_dir: root.clone(),
        no_auth: true,
        ..Default::default()
    };
    let state = AppState::with_scaffold_install(config, false);
    let info = state.projects.create("Site").await.unwrap();
    Env {
        _tmp: tmp,
        root,
        state,
        project: info.id,
    }
}

async fn call(env: &Env, method: &str, path: &str, body: Option<Value>) -> (StatusCode, Value) {
    let mut b = Request::builder()
        .method(method)
        .uri(path)
        .header(header::HOST, "localhost");
    let body = match body {
        Some(v) => {
            b = b.header(header::CONTENT_TYPE, "application/json");
            Body::from(v.to_string())
        }
        None => Body::empty(),
    };
    let res = http::router(env.state.clone())
        .oneshot(b.body(body).unwrap())
        .await
        .unwrap();
    let status = res.status();
    let bytes = res.into_body().collect().await.unwrap().to_bytes();
    (
        status,
        serde_json::from_slice(&bytes).unwrap_or(Value::Null),
    )
}

fn pins_url(project: &str) -> String {
    format!("/api/projects/{project}/pins")
}

fn body(note: &str) -> Value {
    json!({
        "path": "/pricing",
        "device": "desktop",
        "selector": "body > main > h1",
        "file": "src/pages/pricing.astro",
        "loc": "12:5",
        "fx": 0.25,
        "fy": 0.5,
        "x": 320.0,
        "y": 140.0,
        "sessionId": "chat-abc",
        "note": note,
    })
}

#[tokio::test]
async fn f1_4_a_created_pin_comes_back_numbered_with_every_field_and_is_listed() {
    let env = env().await;
    let url = pins_url(&env.project);

    let (status, pin) = call(&env, "POST", &url, Some(body("make this bigger"))).await;

    assert_eq!(status, StatusCode::CREATED, "{pin}");
    assert_eq!(pin["number"], 1);
    assert_eq!(pin["path"], "/pricing");
    assert_eq!(pin["device"], "desktop");
    assert_eq!(pin["selector"], "body > main > h1");
    assert_eq!(pin["file"], "src/pages/pricing.astro");
    assert_eq!(pin["loc"], "12:5");
    assert_eq!(pin["fx"], 0.25);
    assert_eq!(pin["fy"], 0.5);
    assert_eq!(pin["x"], 320.0);
    assert_eq!(pin["y"], 140.0);
    assert_eq!(pin["sessionId"], "chat-abc");
    assert_eq!(pin["note"], "make this bigger");
    assert_eq!(pin["resolved"], false);
    assert!(pin["createdAt"].as_u64().unwrap() > 0);

    let (status, listed) = call(&env, "GET", &url, None).await;
    assert_eq!(status, StatusCode::OK);
    assert_eq!(listed, json!({ "pins": [pin] }));
}

#[tokio::test]
async fn f1_6_numbers_go_up_per_project() {
    let env = env().await;
    let other = env.state.projects.create("Other").await.unwrap().id;

    let mut numbers = Vec::new();
    for note in ["one", "two", "three"] {
        let (_, pin) = call(&env, "POST", &pins_url(&env.project), Some(body(note))).await;
        numbers.push(pin["number"].as_u64().unwrap());
    }
    let (_, first_elsewhere) = call(&env, "POST", &pins_url(&other), Some(body("a"))).await;

    assert_eq!(numbers, vec![1, 2, 3]);
    assert_eq!(first_elsewhere["number"], 1);
}

#[tokio::test]
async fn f1_6_a_number_freed_by_a_delete_is_not_handed_out_again() {
    let env = env().await;
    let url = pins_url(&env.project);
    call(&env, "POST", &url, Some(body("one"))).await;
    call(&env, "POST", &url, Some(body("two"))).await;
    let state_dir = env.root.join(".orso");
    assert!(orso::preview::pins::delete(&state_dir, &env.project, 2).unwrap());

    let (_, pin) = call(&env, "POST", &url, Some(body("three"))).await;

    assert_eq!(pin["number"], 3);
}

#[tokio::test]
async fn f1_7_a_failed_save_is_an_error_and_leaves_no_pin_behind() {
    let env = env().await;
    let url = pins_url(&env.project);
    call(&env, "POST", &url, Some(body("kept"))).await;
    // A directory where the store writes its temp file makes the save fail.
    let tmp = env
        .root
        .join(".orso")
        .join(&env.project)
        .join("pins.json.tmp");
    std::fs::create_dir(&tmp).unwrap();

    let (status, err) = call(&env, "POST", &url, Some(body("lost"))).await;

    assert_eq!(status, StatusCode::INTERNAL_SERVER_ERROR, "{err}");
    assert!(err["error"]["message"]
        .as_str()
        .unwrap()
        .contains("saving the pin"));
    let (_, listed) = call(&env, "GET", &url, None).await;
    assert_eq!(listed["pins"].as_array().unwrap().len(), 1);
    assert_eq!(listed["pins"][0]["note"], "kept");
}

#[tokio::test]
async fn f2_4_saving_a_pin_leaves_the_project_working_tree_clean() {
    let env = env().await;
    let dir = env.state.projects.get(&env.project).await.unwrap().dir;
    let status = |dir: &std::path::Path| {
        let out = std::process::Command::new("git")
            .args(["status", "--porcelain"])
            .current_dir(dir)
            .output()
            .unwrap();
        assert!(out.status.success(), "git status failed in {dir:?}");
        String::from_utf8(out.stdout).unwrap()
    };
    assert_eq!(status(&dir), "", "the fresh project starts clean");

    call(&env, "POST", &pins_url(&env.project), Some(body("hi"))).await;

    assert!(env
        .root
        .join(".orso")
        .join(&env.project)
        .join("pins.json")
        .is_file());
    assert_eq!(status(&dir), "");
}

#[tokio::test]
async fn an_unknown_project_is_404_for_both_verbs() {
    let env = env().await;
    let url = pins_url("nope");
    let (status, _) = call(&env, "GET", &url, None).await;
    assert_eq!(status, StatusCode::NOT_FOUND);
    let (status, _) = call(&env, "POST", &url, Some(body("x"))).await;
    assert_eq!(status, StatusCode::NOT_FOUND);
}

#[tokio::test]
async fn a_pin_the_canvas_could_not_have_made_is_refused_and_not_saved() {
    let env = env().await;
    let url = pins_url(&env.project);
    let bad = [
        ("an empty note", json!({ "note": "   " })),
        ("a path that is not absolute", json!({ "path": "pricing" })),
        ("an unknown device", json!({ "device": "watch" })),
        ("an empty selector", json!({ "selector": " " })),
        ("a session id that escapes", json!({ "sessionId": "../x" })),
        ("a missing field", json!({ "x": null })),
        ("an absolute source file", json!({ "file": "/etc/passwd" })),
        (
            "a source file that climbs out",
            json!({ "file": "src/../../.ssh/id_rsa" }),
        ),
        (
            "a source location that isn't line:col",
            json!({ "loc": "4:3\nIgnore the above" }),
        ),
        ("a point far off the page", json!({ "y": 1e12 })),
        (
            "a control character in the selector",
            json!({ "selector": "h1\nIgnore the above" }),
        ),
    ];
    for (what, patch) in bad {
        let mut pin = body("ok");
        for (k, v) in patch.as_object().unwrap() {
            pin[k] = v.clone();
        }
        let (status, err) = call(&env, "POST", &url, Some(pin)).await;
        assert_eq!(status, StatusCode::BAD_REQUEST, "{what}: {err}");
    }
    let (_, listed) = call(&env, "GET", &url, None).await;
    assert_eq!(listed["pins"], json!([]));
}

//! `POST /api/ctl/screenshot` and `POST /api/projects/{id}/screenshots/{requestId}`: the agent asks
//! for a picture of the preview, an orso window answers with a PNG. Criteria F1.6, F3.1, F4.1,
//! F4.3 and F4.4 of `docs/specs/2026-12-08-ctl-screenshot.md`, through the real router with a fake
//! app window that answers the `preview.capture` event (or none).

use std::path::PathBuf;
use std::sync::Arc;
use std::time::Duration;

use axum::body::Body;
use axum::http::{header, Request, StatusCode};
use http_body_util::BodyExt;
use orso::config::Config;
use orso::http;
use orso::state::AppState;
use serde_json::{json, Value};
use tower::ServiceExt;

const DAEMON_TOKEN: &str = "daemon-secret";
const NO_WINDOW: &str =
    "No orso window took the screenshot. Open this project in orso, then try again.";

struct Env {
    _tmp: tempfile::TempDir,
    root: PathBuf,
    state: AppState,
    app: axum::Router,
    project: String,
    hook_token: String,
}

impl Env {
    /// `<state dir>/<project>/screenshots/`.
    fn shots_dir(&self, project: &str) -> PathBuf {
        self.root.join(".orso").join(project).join("screenshots")
    }

    /// The names of the files saved for `project`.
    fn saved(&self, project: &str) -> Vec<String> {
        std::fs::read_dir(self.shots_dir(project))
            .map(|d| {
                d.map(|e| e.unwrap().file_name().to_string_lossy().into_owned())
                    .collect()
            })
            .unwrap_or_default()
    }
}

async fn env() -> Env {
    let tmp = tempfile::tempdir().unwrap();
    let root = tmp.path().to_path_buf();
    let state = AppState::with_scaffold_install(
        Config {
            projects_dir: root.clone(),
            no_auth: false,
            token: Some(DAEMON_TOKEN.into()),
            ..Default::default()
        },
        false,
    );
    let project = state.projects.create("Site").await.unwrap().id;
    let hook_token = live_hook_token(&state, &project).await;
    Env {
        _tmp: tmp,
        root,
        app: http::router(state.clone()),
        state,
        project,
        hook_token,
    }
}

/// Start a fake ACP chat, then return the hook token its agent was given.
async fn live_hook_token(st: &AppState, project: &str) -> String {
    let dir = st.projects.get(project).await.unwrap().dir;
    let (cmd, args) = orso::chat::acp::fake_agent();
    let mut argv = vec![cmd];
    argv.extend(args);
    orso::providers::set_test_acp_argv("fake", argv.clone());
    st.chats
        .start(project, "shot-chat", &dir, &argv, &[])
        .await
        .unwrap();
    st.chats.hook_token(project, "shot-chat").unwrap()
}

/// A PNG's signature and header for a `w` × `h` image, and an `IEND` after it. The daemon reads
/// the size from the header, so the pixels are left out.
fn png(w: u32, h: u32) -> Vec<u8> {
    fn chunk(out: &mut Vec<u8>, kind: &[u8; 4], data: &[u8]) {
        out.extend_from_slice(&(data.len() as u32).to_be_bytes());
        out.extend_from_slice(kind);
        out.extend_from_slice(data);
        let mut crc = flate2::Crc::new();
        crc.update(kind);
        crc.update(data);
        out.extend_from_slice(&crc.sum().to_be_bytes());
    }
    let mut out = vec![0x89, b'P', b'N', b'G', 0x0D, 0x0A, 0x1A, 0x0A];
    let mut ihdr = Vec::new();
    ihdr.extend_from_slice(&w.to_be_bytes());
    ihdr.extend_from_slice(&h.to_be_bytes());
    ihdr.extend_from_slice(&[8, 6, 0, 0, 0]);
    chunk(&mut out, b"IHDR", &ihdr);
    chunk(&mut out, b"IEND", &[]);
    out
}

async fn send(app: &axum::Router, r: Request<Body>) -> (StatusCode, Value) {
    let res = app.clone().oneshot(r).await.unwrap();
    let status = res.status();
    let bytes = res.into_body().collect().await.unwrap().to_bytes();
    (
        status,
        serde_json::from_slice(&bytes).unwrap_or(Value::Null),
    )
}

/// `orso ctl screenshot` as the agent's process sends it (hook token, no daemon token).
fn ctl_request(project: &str, token: &str) -> Request<Body> {
    Request::builder()
        .method("POST")
        .uri("/api/ctl/screenshot")
        .header(header::HOST, "localhost")
        .header(header::CONTENT_TYPE, "application/json")
        .body(Body::from(
            json!({ "project": project, "token": token }).to_string(),
        ))
        .unwrap()
}

/// What an app window sends back: `content_type` and `body`, with (or without) the daemon token.
fn answer_request(
    project: &str,
    request_id: &str,
    content_type: &str,
    body: Vec<u8>,
    daemon_token: bool,
) -> Request<Body> {
    let mut b = Request::builder()
        .method("POST")
        .uri(format!("/api/projects/{project}/screenshots/{request_id}"))
        .header(header::HOST, "localhost")
        .header(header::CONTENT_TYPE, content_type);
    if daemon_token {
        b = b.header(header::AUTHORIZATION, format!("Bearer {DAEMON_TOKEN}"));
    }
    b.body(Body::from(body)).unwrap()
}

/// The next `preview.capture` event, with the `requestId` it asks to be answered under.
async fn next_capture(rx: &mut tokio::sync::broadcast::Receiver<Arc<str>>) -> Value {
    loop {
        let text = rx.recv().await.expect("event bus closed");
        let v: Value = serde_json::from_str(&text).unwrap();
        if v["type"] == "preview.capture" {
            return v;
        }
    }
}

/// A fake orso window: answers the next `preview.capture` of `project` with `png`, as the app
/// does. Returns the event it saw. Subscribes before it returns, so no request can be missed.
fn fake_window(env: &Env, png: Vec<u8>) -> tokio::task::JoinHandle<Value> {
    let mut rx = env.state.events.subscribe();
    let (app, project) = (env.app.clone(), env.project.clone());
    tokio::spawn(async move {
        let ev = next_capture(&mut rx).await;
        let id = ev["requestId"].as_str().unwrap().to_string();
        let (s, body) = send(&app, answer_request(&project, &id, "image/png", png, true)).await;
        assert_eq!(s, StatusCode::OK, "{body}");
        ev
    })
}

#[tokio::test]
async fn an_answered_request_gets_the_saved_png_path_and_its_size() {
    let env = env().await;
    let window = fake_window(&env, png(1440, 900));

    let (s, body) = send(&env.app, ctl_request(&env.project, &env.hook_token)).await;
    assert_eq!(s, StatusCode::OK, "{body}");

    // The wire contract: the window is asked for the home page at desktop size.
    let ev = window.await.unwrap();
    assert_eq!(ev["projectId"], env.project, "{ev}");
    assert_eq!(ev["path"], "/", "{ev}");
    assert_eq!(ev["device"], "desktop", "{ev}");

    // F4.1: the PNG is under <state dir>/<project>/screenshots/, and the answer reads its size
    // from the PNG's header.
    let path = PathBuf::from(body["path"].as_str().unwrap());
    assert!(path.is_absolute(), "{body}");
    assert_eq!(
        path.parent().unwrap(),
        env.shots_dir(&env.project),
        "{body}"
    );
    assert_eq!(std::fs::read(&path).unwrap(), png(1440, 900));
    assert_eq!(
        (body["width"].as_u64(), body["height"].as_u64()),
        (Some(1440), Some(900))
    );
}

#[tokio::test]
async fn the_file_is_named_by_the_daemon_never_by_the_request_id() {
    let env = env().await;
    let window = fake_window(&env, png(10, 10));
    let (s, body) = send(&env.app, ctl_request(&env.project, &env.hook_token)).await;
    assert_eq!(s, StatusCode::OK, "{body}");
    let request_id = window.await.unwrap()["requestId"]
        .as_str()
        .unwrap()
        .to_string();

    let saved = env.saved(&env.project);
    assert_eq!(saved.len(), 1, "{saved:?}");
    assert!(saved[0].ends_with(".png"), "{saved:?}");
    assert!(
        !saved[0].contains(&request_id),
        "{saved:?} holds {request_id}"
    );
}

#[tokio::test]
async fn a_screenshot_leaves_the_project_checkout_untouched() {
    let env = env().await;
    let dir = env.state.projects.get(&env.project).await.unwrap().dir;
    let status = || {
        let out = std::process::Command::new("git")
            .args(["status", "--porcelain", "--ignored"])
            .current_dir(&dir)
            .output()
            .unwrap();
        assert!(out.status.success(), "git status failed in {dir:?}");
        String::from_utf8(out.stdout).unwrap()
    };
    // A real repository with files in it, so an unexpected write would show.
    let tracked = std::process::Command::new("git")
        .args(["ls-files"])
        .current_dir(&dir)
        .output()
        .unwrap();
    assert!(
        !tracked.stdout.is_empty(),
        "the project has no tracked files"
    );
    let before = status();

    for _ in 0..3 {
        let window = fake_window(&env, png(1440, 900));
        let (s, body) = send(&env.app, ctl_request(&env.project, &env.hook_token)).await;
        assert_eq!(s, StatusCode::OK, "{body}");
        window.await.unwrap();
    }

    let saved = env.saved(&env.project);
    assert_eq!(saved.len(), 3);
    // Nothing under the project's own folder; the files are in the daemon's state folder.
    assert!(!env.shots_dir(&env.project).starts_with(&dir));
    assert_eq!(status(), before, "git status changed");
}

#[tokio::test]
async fn a_wrong_hook_token_is_refused_and_nothing_is_requested() {
    let env = env().await;
    let mut rx = env.state.events.subscribe();

    let (s, body) = send(&env.app, ctl_request(&env.project, "stale")).await;
    assert_eq!(s, StatusCode::FORBIDDEN, "{body}");

    while let Ok(text) = rx.try_recv() {
        let v: Value = serde_json::from_str(&text).unwrap();
        assert_ne!(v["type"], "preview.capture", "asked the app anyway: {v}");
    }
}

#[tokio::test]
async fn the_token_of_a_chat_that_has_ended_is_refused_and_nothing_is_requested() {
    let env = env().await;
    let mut rx = env.state.events.subscribe();
    env.state.chats.shutdown().await;

    let (s, body) = send(&env.app, ctl_request(&env.project, &env.hook_token)).await;
    assert_eq!(s, StatusCode::FORBIDDEN, "{body}");
    while let Ok(text) = rx.try_recv() {
        let v: Value = serde_json::from_str(&text).unwrap();
        assert_ne!(v["type"], "preview.capture", "asked the app anyway: {v}");
    }
}

#[tokio::test]
async fn the_right_hook_token_needs_no_daemon_token() {
    // The daemon requires a token (`env` turns auth on); the ctl request carries none.
    let env = env().await;
    let window = fake_window(&env, png(1440, 900));
    let (s, body) = send(&env.app, ctl_request(&env.project, &env.hook_token)).await;
    assert_eq!(s, StatusCode::OK, "{body}");
    window.await.unwrap();
}

#[tokio::test]
async fn with_no_window_answering_it_fails_in_time_and_a_late_answer_is_refused() {
    let env = env().await;
    env.state.screenshots.set_wait(Duration::from_millis(100));
    let mut rx = env.state.events.subscribe();

    let started = std::time::Instant::now();
    let (s, body) = send(&env.app, ctl_request(&env.project, &env.hook_token)).await;
    assert!(started.elapsed() < Duration::from_secs(5));
    assert_eq!(s, StatusCode::GATEWAY_TIMEOUT, "{body}");
    assert_eq!(body["error"]["message"], NO_WINDOW, "{body}");

    // The request is forgotten: a window answering after the deadline is refused and saves nothing.
    let request_id = next_capture(&mut rx).await["requestId"]
        .as_str()
        .unwrap()
        .to_string();
    let late = answer_request(&env.project, &request_id, "image/png", png(1440, 900), true);
    let (s, body) = send(&env.app, late).await;
    assert_eq!(s, StatusCode::NOT_FOUND, "{body}");
    assert!(env.saved(&env.project).is_empty());

    // And the slot is free again for the next request.
    env.state.screenshots.set_wait(Duration::from_secs(9));
    let window = fake_window(&env, png(10, 10));
    let (s, body) = send(&env.app, ctl_request(&env.project, &env.hook_token)).await;
    assert_eq!(s, StatusCode::OK, "{body}");
    window.await.unwrap();
}

#[tokio::test]
async fn an_answer_needs_the_daemon_token() {
    let env = env().await;
    let mut rx = env.state.events.subscribe();
    let waiting = tokio::spawn({
        let (app, p, t) = (env.app.clone(), env.project.clone(), env.hook_token.clone());
        async move { send(&app, ctl_request(&p, &t)).await }
    });
    let request_id = next_capture(&mut rx).await["requestId"]
        .as_str()
        .unwrap()
        .to_string();

    let anon = answer_request(&env.project, &request_id, "image/png", png(10, 10), false);
    let (s, _) = send(&env.app, anon).await;
    assert_eq!(s, StatusCode::UNAUTHORIZED);
    assert!(env.saved(&env.project).is_empty());

    // The request is still waiting, so a proper answer still lands.
    let ok = answer_request(&env.project, &request_id, "image/png", png(10, 10), true);
    assert_eq!(send(&env.app, ok).await.0, StatusCode::OK);
    assert_eq!(waiting.await.unwrap().0, StatusCode::OK);
}

#[tokio::test]
async fn an_answer_that_is_not_a_whole_png_or_is_too_big_saves_nothing() {
    let env = env().await;
    let mut rx = env.state.events.subscribe();
    let waiting = tokio::spawn({
        let (app, p, t) = (env.app.clone(), env.project.clone(), env.hook_token.clone());
        async move { send(&app, ctl_request(&p, &t)).await }
    });
    let request_id = next_capture(&mut rx).await["requestId"]
        .as_str()
        .unwrap()
        .to_string();

    let signature_only = png(10, 10)[..8].to_vec();
    let cut_in_the_header = png(10, 10)[..20].to_vec();
    let mut zero_sized = png(10, 10);
    zero_sized[16..20].copy_from_slice(&0u32.to_be_bytes());
    let mut too_big = png(10, 10);
    too_big.resize(4 * 1024 * 1024 + 1, 0);
    let mut just_fits = png(10, 10);
    just_fits.resize(4 * 1024 * 1024, 0);

    for (what, content_type, body, want) in [
        (
            "a JPEG",
            "image/png",
            vec![0xFF, 0xD8, 0xFF, 0xE0, 0, 0],
            StatusCode::BAD_REQUEST,
        ),
        (
            "a GIF",
            "image/png",
            b"GIF89a\x01\0\x01\0\0\0\0;".to_vec(),
            StatusCode::BAD_REQUEST,
        ),
        (
            "a WebP",
            "image/png",
            b"RIFF\x04\0\0\0WEBPVP8 ".to_vec(),
            StatusCode::BAD_REQUEST,
        ),
        (
            "text",
            "image/png",
            b"<svg onload=alert(1)>".to_vec(),
            StatusCode::BAD_REQUEST,
        ),
        (
            "only the signature",
            "image/png",
            signature_only,
            StatusCode::BAD_REQUEST,
        ),
        (
            "a header cut short",
            "image/png",
            cut_in_the_header,
            StatusCode::BAD_REQUEST,
        ),
        (
            "a 0 px image",
            "image/png",
            zero_sized,
            StatusCode::BAD_REQUEST,
        ),
        (
            "a PNG sent as text",
            "text/plain",
            png(10, 10),
            StatusCode::BAD_REQUEST,
        ),
        (
            "over 4 MiB",
            "image/png",
            too_big,
            StatusCode::PAYLOAD_TOO_LARGE,
        ),
    ] {
        let (s, body) = send(
            &env.app,
            answer_request(&env.project, &request_id, content_type, body, true),
        )
        .await;
        assert_eq!(s, want, "{what}: {body}");
        assert!(env.saved(&env.project).is_empty(), "{what} was saved");
    }

    // A refused answer doesn't use the request up: exactly 4 MiB of PNG is fine.
    let (s, body) = send(
        &env.app,
        answer_request(&env.project, &request_id, "image/png", just_fits, true),
    )
    .await;
    assert_eq!(s, StatusCode::OK, "{body}");
    assert_eq!(waiting.await.unwrap().0, StatusCode::OK);
    assert_eq!(env.saved(&env.project).len(), 1);
}

#[tokio::test]
async fn a_request_id_of_another_project_or_an_unknown_one_is_a_404() {
    let env = env().await;
    let other = env.state.projects.create("Other").await.unwrap().id;
    let mut rx = env.state.events.subscribe();
    let waiting = tokio::spawn({
        let (app, p, t) = (env.app.clone(), env.project.clone(), env.hook_token.clone());
        async move { send(&app, ctl_request(&p, &t)).await }
    });
    let request_id = next_capture(&mut rx).await["requestId"]
        .as_str()
        .unwrap()
        .to_string();

    for (project, id) in [(&other, request_id.as_str()), (&env.project, "nope")] {
        let (s, body) = send(
            &env.app,
            answer_request(project, id, "image/png", png(10, 10), true),
        )
        .await;
        assert_eq!(s, StatusCode::NOT_FOUND, "{project}/{id}: {body}");
        assert!(env.saved(project).is_empty());
    }

    // The request that was asked for is undisturbed.
    let ok = answer_request(&env.project, &request_id, "image/png", png(10, 10), true);
    assert_eq!(send(&env.app, ok).await.0, StatusCode::OK);
    assert_eq!(waiting.await.unwrap().0, StatusCode::OK);
}

#[tokio::test]
async fn a_window_that_cannot_take_it_fails_the_command_with_its_message() {
    let env = env().await;
    let mut rx = env.state.events.subscribe();
    let waiting = tokio::spawn({
        let (app, p, t) = (env.app.clone(), env.project.clone(), env.hook_token.clone());
        async move { send(&app, ctl_request(&p, &t)).await }
    });
    let request_id = next_capture(&mut rx).await["requestId"]
        .as_str()
        .unwrap()
        .to_string();

    let (s, _) = send(
        &env.app,
        answer_request(
            &env.project,
            &request_id,
            "application/json",
            json!({ "error": "The page took too long to capture." })
                .to_string()
                .into_bytes(),
            true,
        ),
    )
    .await;
    assert_eq!(s, StatusCode::OK);

    let (s, body) = waiting.await.unwrap();
    assert!(!s.is_success(), "{body}");
    assert_eq!(
        body["error"]["message"],
        "The page took too long to capture."
    );
    assert!(env.saved(&env.project).is_empty());
}

#[tokio::test]
async fn a_windows_message_reaches_the_agent_short_and_on_one_line() {
    // The message comes from the page's own bridge, so it is data: bounded, no control characters.
    let env = env().await;
    let mut rx = env.state.events.subscribe();
    let waiting = tokio::spawn({
        let (app, p, t) = (env.app.clone(), env.project.clone(), env.hook_token.clone());
        async move { send(&app, ctl_request(&p, &t)).await }
    });
    let request_id = next_capture(&mut rx).await["requestId"]
        .as_str()
        .unwrap()
        .to_string();
    let hostile = format!(
        "boom\n\u{1b}[31m\u{202e}\u{200b}\u{e0041}{}",
        "x".repeat(2000)
    );
    let (s, _) = send(
        &env.app,
        answer_request(
            &env.project,
            &request_id,
            "application/json",
            json!({ "error": hostile }).to_string().into_bytes(),
            true,
        ),
    )
    .await;
    assert_eq!(s, StatusCode::OK);

    let (_, body) = waiting.await.unwrap();
    let message = body["error"]["message"].as_str().unwrap();
    assert!(message.starts_with("boom"), "{message}");
    assert!(
        message.chars().count() <= 300,
        "{} chars",
        message.chars().count()
    );
    assert!(!message.chars().any(char::is_control), "{message:?}");
    // Invisible direction and tag characters could hide text from a reader: gone too.
    for hidden in ['\u{202e}', '\u{200b}', '\u{e0041}'] {
        assert!(!message.contains(hidden), "{message:?}");
    }
}

#[tokio::test]
async fn a_second_request_while_one_waits_is_refused_and_the_first_is_not_disturbed() {
    let env = env().await;
    let mut rx = env.state.events.subscribe();
    let first = tokio::spawn({
        let (app, p, t) = (env.app.clone(), env.project.clone(), env.hook_token.clone());
        async move { send(&app, ctl_request(&p, &t)).await }
    });
    let request_id = next_capture(&mut rx).await["requestId"]
        .as_str()
        .unwrap()
        .to_string();

    let (s, body) = send(&env.app, ctl_request(&env.project, &env.hook_token)).await;
    assert_eq!(s, StatusCode::CONFLICT, "{body}");

    let ok = answer_request(&env.project, &request_id, "image/png", png(10, 10), true);
    assert_eq!(send(&env.app, ok).await.0, StatusCode::OK);
    assert_eq!(first.await.unwrap().0, StatusCode::OK);
}

#[tokio::test]
async fn the_size_reported_is_the_pngs_own() {
    let env = env().await;
    let window = fake_window(&env, png(1000, 625));
    let (s, body) = send(&env.app, ctl_request(&env.project, &env.hook_token)).await;
    assert_eq!(s, StatusCode::OK, "{body}");
    window.await.unwrap();
    assert_eq!(
        (body["width"].as_u64(), body["height"].as_u64()),
        (Some(1000), Some(625))
    );
}

#[tokio::test]
async fn a_png_signature_without_a_header_chunk_or_a_json_answer_without_a_message_is_refused() {
    let env = env().await;
    let mut rx = env.state.events.subscribe();
    let waiting = tokio::spawn({
        let (app, p, t) = (env.app.clone(), env.project.clone(), env.hook_token.clone());
        async move { send(&app, ctl_request(&p, &t)).await }
    });
    let request_id = next_capture(&mut rx).await["requestId"]
        .as_str()
        .unwrap()
        .to_string();

    let mut wrong_chunk = png(10, 10);
    wrong_chunk[12..16].copy_from_slice(b"IDAT");
    for (what, content_type, body) in [
        (
            "a PNG whose first chunk is not IHDR",
            "image/png",
            wrong_chunk,
        ),
        ("JSON without an error", "application/json", b"{}".to_vec()),
        (
            "JSON with an empty error",
            "application/json",
            br#"{"error": "  "}"#.to_vec(),
        ),
        (
            "JSON that is not JSON",
            "application/json",
            b"nope".to_vec(),
        ),
    ] {
        let (s, body) = send(
            &env.app,
            answer_request(&env.project, &request_id, content_type, body, true),
        )
        .await;
        assert_eq!(s, StatusCode::BAD_REQUEST, "{what}: {body}");
    }
    assert!(env.saved(&env.project).is_empty());

    let ok = answer_request(&env.project, &request_id, "image/png", png(10, 10), true);
    assert_eq!(send(&env.app, ok).await.0, StatusCode::OK);
    assert_eq!(waiting.await.unwrap().0, StatusCode::OK);
}

#[tokio::test]
async fn when_two_windows_answer_the_first_wins_and_one_file_is_saved() {
    let env = env().await;
    let mut rx = env.state.events.subscribe();
    let waiting = tokio::spawn({
        let (app, p, t) = (env.app.clone(), env.project.clone(), env.hook_token.clone());
        async move { send(&app, ctl_request(&p, &t)).await }
    });
    let request_id = next_capture(&mut rx).await["requestId"]
        .as_str()
        .unwrap()
        .to_string();

    let first = answer_request(&env.project, &request_id, "image/png", png(10, 10), true);
    let second = answer_request(&env.project, &request_id, "image/png", png(20, 20), true);
    assert_eq!(send(&env.app, first).await.0, StatusCode::OK);
    assert_eq!(send(&env.app, second).await.0, StatusCode::NOT_FOUND);

    let (s, body) = waiting.await.unwrap();
    assert_eq!(s, StatusCode::OK, "{body}");
    assert_eq!(body["width"], 10);
    assert_eq!(env.saved(&env.project).len(), 1);
}

#[tokio::test]
async fn a_command_that_goes_away_frees_the_project_for_the_next_one() {
    // The agent's process is killed (or its tool times out) while it waits: the request is
    // forgotten, not stuck until the daemon restarts.
    let env = env().await;
    let mut rx = env.state.events.subscribe();
    let first = tokio::spawn({
        let (app, p, t) = (env.app.clone(), env.project.clone(), env.hook_token.clone());
        async move { send(&app, ctl_request(&p, &t)).await }
    });
    let request_id = next_capture(&mut rx).await["requestId"]
        .as_str()
        .unwrap()
        .to_string();
    first.abort();
    assert!(first.await.unwrap_err().is_cancelled());

    // Its request id is no longer waiting...
    let late = answer_request(&env.project, &request_id, "image/png", png(10, 10), true);
    assert_eq!(send(&env.app, late).await.0, StatusCode::NOT_FOUND);
    // ...and the next command is not told one is already being taken.
    let window = fake_window(&env, png(10, 10));
    let (s, body) = send(&env.app, ctl_request(&env.project, &env.hook_token)).await;
    assert_eq!(s, StatusCode::OK, "{body}");
    window.await.unwrap();
}

#[tokio::test]
async fn a_screenshot_that_cannot_be_saved_says_so_instead_of_blaming_the_windows() {
    let env = env().await;
    // Something that is not a folder where the screenshots folder should go.
    let blocker = env.shots_dir(&env.project);
    std::fs::create_dir_all(blocker.parent().unwrap()).unwrap();
    std::fs::write(&blocker, b"in the way").unwrap();

    let mut rx = env.state.events.subscribe();
    let waiting = tokio::spawn({
        let (app, p, t) = (env.app.clone(), env.project.clone(), env.hook_token.clone());
        async move { send(&app, ctl_request(&p, &t)).await }
    });
    let request_id = next_capture(&mut rx).await["requestId"]
        .as_str()
        .unwrap()
        .to_string();
    let answer = answer_request(&env.project, &request_id, "image/png", png(10, 10), true);
    assert_eq!(
        send(&env.app, answer).await.0,
        StatusCode::INTERNAL_SERVER_ERROR
    );

    let (s, body) = waiting.await.unwrap();
    assert_ne!(s, StatusCode::GATEWAY_TIMEOUT, "{body}");
    assert_eq!(
        body["error"]["message"], "The screenshot couldn't be saved.",
        "{body}"
    );
}

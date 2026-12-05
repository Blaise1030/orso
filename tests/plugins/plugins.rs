//! `GET /api/plugins/catalog`: verified remote, cache, stale fallbacks and the bundled copy,
//! against a fake catalog server on 127.0.0.1.

use std::path::Path;
use std::sync::atomic::{AtomicUsize, Ordering};
use std::sync::{Arc, Mutex};

use axum::body::Body;
use axum::extract::State;
use axum::http::{Request, StatusCode};
use axum::routing::get;
use axum::Router;
use base64::{engine::general_purpose::STANDARD, Engine};
use ed25519_dalek::{Signer, SigningKey};
use http_body_util::BodyExt;
use orso::config::Config;
use orso::http;
use orso::state::AppState;
use serde_json::{json, Value};
use tower::ServiceExt;

#[derive(Clone)]
struct Fake {
    requests: Arc<AtomicUsize>,
    status: Arc<Mutex<u16>>,
    body: Arc<Mutex<String>>,
    sig: Arc<Mutex<String>>,
}

fn key(seed: u8) -> SigningKey {
    SigningKey::from_bytes(&[seed; 32])
}

fn pub_b64(k: &SigningKey) -> String {
    STANDARD.encode(k.verifying_key().to_bytes())
}

fn sign(k: &SigningKey, body: &str) -> String {
    STANDARD.encode(k.sign(body.as_bytes()).to_bytes())
}

fn catalog_body(id: &str) -> String {
    json!({
        "schema": 1,
        "generated_at": "2026-01-01T00:00:00.000Z",
        "entries": [{
            "id": id, "name": "Acme", "category": "email",
            "summary": "s", "when_to_suggest": "w", "logo": "https://x.example/l.svg",
            "skill": { "url": "https://x.example/SKILL.md", "sha256": "ab" },
            "min_app_version": "0.0.1"
        }]
    })
    .to_string()
}

async fn fake_server(body: &str, sig: &str, status: u16) -> (String, Fake) {
    let fake = Fake {
        requests: Arc::new(AtomicUsize::new(0)),
        status: Arc::new(Mutex::new(status)),
        body: Arc::new(Mutex::new(body.to_string())),
        sig: Arc::new(Mutex::new(sig.to_string())),
    };
    async fn serve(State(f): State<Fake>, which: bool) -> (StatusCode, String) {
        f.requests.fetch_add(1, Ordering::SeqCst);
        let status = StatusCode::from_u16(*f.status.lock().unwrap()).unwrap();
        let text = if which {
            f.body.lock().unwrap().clone()
        } else {
            f.sig.lock().unwrap().clone()
        };
        (status, text)
    }
    let app = Router::new()
        .route(
            "/v1/catalog",
            get(|s: State<Fake>| async move { serve(s, true).await }),
        )
        .route(
            "/v1/catalog.sig",
            get(|s: State<Fake>| async move { serve(s, false).await }),
        )
        .with_state(fake.clone());
    let listener = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap();
    let addr = listener.local_addr().unwrap();
    tokio::spawn(async move { axum::serve(listener, app).await.unwrap() });
    (format!("http://{addr}/v1/catalog"), fake)
}

fn app(runtime: &Path, url: Option<String>, public_key: Option<String>) -> Router {
    http::router(AppState::with_scaffold_install(
        Config {
            runtime_dir: runtime.to_path_buf(),
            projects_dir: runtime.join("projects"),
            plugins_catalog_url: url,
            plugins_public_key: public_key,
            no_auth: true,
            ..Default::default()
        },
        false,
    ))
}

fn write_cache(runtime: &Path, fetched_at: u64, body: &str, sig: &str) {
    let path = runtime.join("plugins/catalog-cache.json");
    std::fs::create_dir_all(path.parent().unwrap()).unwrap();
    std::fs::write(
        path,
        json!({ "fetched_at": fetched_at, "body": body, "sig": sig }).to_string(),
    )
    .unwrap();
}

fn now() -> u64 {
    std::time::SystemTime::now()
        .duration_since(std::time::UNIX_EPOCH)
        .unwrap()
        .as_secs()
}

async fn get_catalog(app: &Router) -> (StatusCode, Value) {
    let req = Request::builder()
        .uri("/api/plugins/catalog")
        .header("host", "localhost")
        .body(Body::empty())
        .unwrap();
    let res = app.clone().oneshot(req).await.unwrap();
    let status = res.status();
    let bytes = res.into_body().collect().await.unwrap().to_bytes();
    (
        status,
        serde_json::from_slice(&bytes).unwrap_or(Value::Null),
    )
}

#[tokio::test]
async fn no_url_serves_bundled() {
    let tmp = tempfile::tempdir().unwrap();
    let k = key(1);
    let body = catalog_body("acme");
    let (_url, fake) = fake_server(&body, &sign(&k, &body), 200).await;
    let app = app(tmp.path(), None, Some(pub_b64(&k)));
    let (s, v) = get_catalog(&app).await;
    assert_eq!(s, StatusCode::OK);
    assert_eq!(v["source"], "bundled");
    assert_eq!(v["stale"], false);
    assert_eq!(v["entries"], json!([]));
    assert_eq!(fake.requests.load(Ordering::SeqCst), 0);
}

#[tokio::test]
async fn placeholder_key_serves_bundled_without_fetching() {
    let tmp = tempfile::tempdir().unwrap();
    let k = key(1);
    let body = catalog_body("acme");
    let (url, fake) = fake_server(&body, &sign(&k, &body), 200).await;
    let app = app(tmp.path(), Some(url), None);
    let (s, v) = get_catalog(&app).await;
    assert_eq!(s, StatusCode::OK);
    assert_eq!(v["source"], "bundled");
    assert_eq!(v["stale"], false);
    assert_eq!(fake.requests.load(Ordering::SeqCst), 0);
}

#[tokio::test]
async fn verified_remote_is_served_and_cached() {
    let tmp = tempfile::tempdir().unwrap();
    let k = key(1);
    let body = catalog_body("acme");
    let (url, fake) = fake_server(&body, &sign(&k, &body), 200).await;
    let app = app(tmp.path(), Some(url), Some(pub_b64(&k)));
    let (_, v) = get_catalog(&app).await;
    assert_eq!(v["source"], "remote");
    assert_eq!(v["stale"], false);
    assert_eq!(v["entries"].as_array().unwrap().len(), 1);
    assert_eq!(v["entries"][0]["id"], "acme");
    let count = fake.requests.load(Ordering::SeqCst);
    assert_eq!(count, 2);
    let (_, v) = get_catalog(&app).await;
    assert_eq!(v["source"], "cache");
    assert_eq!(v["stale"], false);
    assert_eq!(fake.requests.load(Ordering::SeqCst), count);
}

#[tokio::test]
async fn bad_signature_falls_back() {
    let tmp = tempfile::tempdir().unwrap();
    let body = catalog_body("acme");
    let (url, _fake) = fake_server(&body, &sign(&key(2), &body), 200).await;
    let app = app(tmp.path(), Some(url), Some(pub_b64(&key(1))));
    let (s, v) = get_catalog(&app).await;
    assert_eq!(s, StatusCode::OK);
    assert_eq!(v["source"], "bundled");
    assert_eq!(v["stale"], true);
    assert_eq!(v["entries"], json!([]));
}

#[tokio::test]
async fn fetch_failure_uses_stale_verified_cache() {
    let tmp = tempfile::tempdir().unwrap();
    let k = key(1);
    let body = catalog_body("cached");
    write_cache(tmp.path(), now() - 2 * 86_400, &body, &sign(&k, &body));
    let (url, fake) = fake_server("", "", 500).await;
    let app = app(tmp.path(), Some(url), Some(pub_b64(&k)));
    let (_, v) = get_catalog(&app).await;
    assert_eq!(v["source"], "cache");
    assert_eq!(v["stale"], true);
    assert_eq!(v["entries"][0]["id"], "cached");
    assert!(fake.requests.load(Ordering::SeqCst) >= 1);
}

#[tokio::test]
async fn tampered_cache_is_ignored() {
    let tmp = tempfile::tempdir().unwrap();
    let k = key(1);
    let body = catalog_body("cached");
    let sig = sign(&k, &body);
    write_cache(tmp.path(), now(), &catalog_body("evil"), &sig);
    let (url, _fake) = fake_server("", "", 500).await;
    let app = app(tmp.path(), Some(url), Some(pub_b64(&k)));
    let (_, v) = get_catalog(&app).await;
    assert_eq!(v["source"], "bundled");
    assert_eq!(v["stale"], true);
    assert_eq!(v["entries"], json!([]));
}

#[tokio::test]
async fn fresh_cache_skips_network() {
    let tmp = tempfile::tempdir().unwrap();
    let k = key(1);
    let body = catalog_body("cached");
    write_cache(tmp.path(), now(), &body, &sign(&k, &body));
    let (url, fake) = fake_server("", "", 500).await;
    let app = app(tmp.path(), Some(url), Some(pub_b64(&k)));
    let (_, v) = get_catalog(&app).await;
    assert_eq!(v["source"], "cache");
    assert_eq!(v["stale"], false);
    assert_eq!(v["entries"][0]["id"], "cached");
    assert_eq!(fake.requests.load(Ordering::SeqCst), 0);
}

#[tokio::test]
async fn future_dated_cache_is_refreshed() {
    let tmp = tempfile::tempdir().unwrap();
    let k = key(1);
    let old = catalog_body("cached");
    write_cache(tmp.path(), now() + 2 * 86_400, &old, &sign(&k, &old));
    let body = catalog_body("fresh");
    let (url, fake) = fake_server(&body, &sign(&k, &body), 200).await;
    let app = app(tmp.path(), Some(url), Some(pub_b64(&k)));
    let (_, v) = get_catalog(&app).await;
    assert_eq!(v["source"], "remote");
    assert_eq!(v["entries"][0]["id"], "fresh");
    assert!(fake.requests.load(Ordering::SeqCst) >= 1);
}

#[tokio::test]
async fn failed_refresh_backs_off() {
    let tmp = tempfile::tempdir().unwrap();
    let k = key(1);
    let (url, fake) = fake_server("", "", 500).await;
    let app = app(tmp.path(), Some(url), Some(pub_b64(&k)));
    let (_, first) = get_catalog(&app).await;
    assert_eq!(first["source"], "bundled");
    assert_eq!(first["stale"], true);
    let count = fake.requests.load(Ordering::SeqCst);
    assert!(count >= 1);
    let (_, second) = get_catalog(&app).await;
    assert_eq!(second, first);
    assert_eq!(fake.requests.load(Ordering::SeqCst), count);
}

#[tokio::test]
async fn concurrent_requests_refresh_once() {
    let tmp = tempfile::tempdir().unwrap();
    let k = key(1);
    let body = catalog_body("acme");
    let (url, fake) = fake_server(&body, &sign(&k, &body), 200).await;
    let app = app(tmp.path(), Some(url), Some(pub_b64(&k)));
    let results = futures_util::future::join_all((0..5).map(|_| get_catalog(&app))).await;
    assert!(results.iter().all(|(s, _)| *s == StatusCode::OK));
    assert_eq!(fake.requests.load(Ordering::SeqCst), 2);
}

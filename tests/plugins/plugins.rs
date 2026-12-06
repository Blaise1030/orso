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
    skill: Arc<Mutex<Vec<u8>>>,
    skill_requests: Arc<AtomicUsize>,
    skill_status: Arc<Mutex<u16>>,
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
        skill: Arc::new(Mutex::new(Vec::new())),
        skill_requests: Arc::new(AtomicUsize::new(0)),
        skill_status: Arc::new(Mutex::new(200)),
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
        .route(
            "/v1/skills/resend/skill.tgz",
            get(|State(f): State<Fake>| async move {
                f.skill_requests.fetch_add(1, Ordering::SeqCst);
                let status = StatusCode::from_u16(*f.skill_status.lock().unwrap()).unwrap();
                (status, f.skill.lock().unwrap().clone())
            }),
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

/// The ids of the entries in a catalog view.
fn ids(v: &Value) -> Vec<&str> {
    v["entries"]
        .as_array()
        .unwrap()
        .iter()
        .map(|e| e["id"].as_str().unwrap())
        .collect()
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
    assert_eq!(ids(&v), ["contact-form"]);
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
    assert_eq!(ids(&v), ["contact-form"]);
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
    assert_eq!(ids(&v), ["contact-form"]);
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

// --- install, uninstall and the project's install list ---

use flate2::write::GzEncoder;
use flate2::Compression;
use sha2::{Digest, Sha256};

fn tgz(entries: &[(&str, &[u8])], symlink: Option<(&str, &str)>) -> Vec<u8> {
    let mut b = tar::Builder::new(Vec::new());
    for (path, data) in entries {
        let mut h = tar::Header::new_gnu();
        h.set_size(data.len() as u64);
        h.set_mode(0o644);
        b.append_data(&mut h, path, *data).unwrap();
    }
    if let Some((path, target)) = symlink {
        let mut h = tar::Header::new_gnu();
        h.set_entry_type(tar::EntryType::Symlink);
        h.set_size(0);
        b.append_link(&mut h, path, target).unwrap();
    }
    let mut gz = GzEncoder::new(Vec::new(), Compression::fast());
    std::io::Write::write_all(&mut gz, &b.into_inner().unwrap()).unwrap();
    gz.finish().unwrap()
}

fn sha_hex(bytes: &[u8]) -> String {
    Sha256::digest(bytes)
        .iter()
        .map(|b| format!("{b:02x}"))
        .collect()
}

struct Env {
    _tmp: tempfile::TempDir,
    app: Router,
    fake: Fake,
    id: String,
    dir: std::path::PathBuf,
}

impl Env {
    fn skills(&self) -> std::path::PathBuf {
        self.dir.join(".agents/skills/resend")
    }
    fn installs(&self, tmp: &Path) -> std::path::PathBuf {
        tmp.join(format!("rt/plugins/projects/{}/installs.json", self.id))
    }
}

/// A project plus a signed catalog offering `resend`, whose skill tarball is `tarball`.
/// `sha` overrides the hash the catalog declares.
async fn env(tarball: Vec<u8>, sha: Option<String>) -> Env {
    let tmp = tempfile::tempdir().unwrap();
    let k = key(1);
    let (url, fake) = fake_server("", "", 200).await;
    let skill_url = url.replace("/v1/catalog", "/v1/skills/resend/skill.tgz");
    let body = json!({
        "schema": 1,
        "generated_at": "2026-01-01T00:00:00.000Z",
        "entries": [{
            "id": "resend", "name": "Resend", "category": "email",
            "summary": "s", "when_to_suggest": "w", "logo": "https://x.example/l.svg",
            "skill": { "url": skill_url, "sha256": sha.unwrap_or_else(|| sha_hex(&tarball)) },
            "min_app_version": "0.0.1"
        }]
    })
    .to_string();
    *fake.sig.lock().unwrap() = sign(&k, &body);
    *fake.body.lock().unwrap() = body;
    *fake.skill.lock().unwrap() = tarball;
    let state = AppState::with_scaffold_install(
        Config {
            runtime_dir: tmp.path().join("rt"),
            projects_dir: tmp.path().join("projects"),
            plugins_catalog_url: Some(url),
            plugins_public_key: Some(pub_b64(&k)),
            no_auth: true,
            ..Default::default()
        },
        false,
    );
    let info = state.projects.create("Site").await.unwrap();
    let dir = tmp.path().join("projects").join(&info.id);
    Env {
        app: http::router(state),
        _tmp: tmp,
        fake,
        id: info.id,
        dir,
    }
}

async fn call(app: &Router, method: &str, uri: &str) -> (StatusCode, Value) {
    let req = Request::builder()
        .method(method)
        .uri(uri)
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

fn good() -> Vec<u8> {
    tgz(&[("SKILL.md", b"# resend"), ("refs/a.md", b"a")], None)
}

fn downloads(e: &Env) -> usize {
    e.fake.skill_requests.load(Ordering::SeqCst)
}

#[tokio::test]
async fn install_writes_skill_and_record() {
    let e = env(good(), None).await;
    let uri = format!("/api/projects/{}/plugins/resend", e.id);
    let (s, v) = call(&e.app, "POST", &uri).await;
    assert_eq!(s, StatusCode::OK);
    assert_eq!(v["id"], "resend");
    assert!(v["installedAt"].as_u64().unwrap() > 0);
    assert_eq!(
        std::fs::read_to_string(e.skills().join("SKILL.md")).unwrap(),
        "# resend"
    );
    let (s, v) = call(&e.app, "GET", &format!("/api/projects/{}/plugins", e.id)).await;
    assert_eq!(s, StatusCode::OK);
    assert_eq!(v["installed"][0]["id"], "resend");
    assert_eq!(v["skillFolders"], json!(["resend"]));
}

#[tokio::test]
async fn install_is_idempotent() {
    let e = env(good(), None).await;
    let uri = format!("/api/projects/{}/plugins/resend", e.id);
    let (_, first) = call(&e.app, "POST", &uri).await;
    let (s, second) = call(&e.app, "POST", &uri).await;
    assert_eq!(s, StatusCode::OK);
    assert_eq!(first["installedAt"], second["installedAt"]);
    assert_eq!(downloads(&e), 1);
}

#[tokio::test]
async fn existing_folder_is_kept() {
    let e = env(good(), None).await;
    std::fs::create_dir_all(e.skills()).unwrap();
    std::fs::write(e.skills().join("SKILL.md"), "mine").unwrap();
    let (s, _) = call(
        &e.app,
        "POST",
        &format!("/api/projects/{}/plugins/resend", e.id),
    )
    .await;
    assert_eq!(s, StatusCode::OK);
    assert_eq!(
        std::fs::read_to_string(e.skills().join("SKILL.md")).unwrap(),
        "mine"
    );
    assert_eq!(downloads(&e), 0);
    let (_, v) = call(&e.app, "GET", &format!("/api/projects/{}/plugins", e.id)).await;
    assert_eq!(v["installed"][0]["id"], "resend");
}

#[tokio::test]
async fn hash_mismatch_writes_nothing() {
    let e = env(good(), Some("0".repeat(64))).await;
    let (s, v) = call(
        &e.app,
        "POST",
        &format!("/api/projects/{}/plugins/resend", e.id),
    )
    .await;
    assert_eq!(s, StatusCode::BAD_REQUEST);
    assert_eq!(v["error"]["code"], "BADREQ");
    assert_eq!(v["error"]["reason"], "skill_hash_mismatch");
    assert!(!e.dir.join(".agents/skills/resend").exists());
    assert!(!e.installs(e._tmp.path()).exists());
    let (_, v) = call(&e.app, "GET", &format!("/api/projects/{}/plugins", e.id)).await;
    assert_eq!(v["installed"], json!([]));
}

#[tokio::test]
async fn unsafe_tarball_writes_nothing() {
    let evil = tgz(&[("SKILL.md", b"x")], Some(("link", "/etc/passwd")));
    let e = env(evil, None).await;
    let (s, v) = call(
        &e.app,
        "POST",
        &format!("/api/projects/{}/plugins/resend", e.id),
    )
    .await;
    assert_eq!(s, StatusCode::BAD_REQUEST);
    assert_eq!(v["error"]["reason"], "unsafe_skill");
    assert!(!e.dir.join(".agents/skills/resend").exists());
    // No `.resend.partial-*` temp dir left beside it either.
    let skills = e.dir.join(".agents/skills");
    for entry in std::fs::read_dir(skills).unwrap() {
        let name = entry.unwrap().file_name().to_string_lossy().into_owned();
        assert!(!name.contains("resend"), "{name}");
    }
    assert!(!e.installs(e._tmp.path()).exists());
}

#[tokio::test]
async fn failed_download_is_a_gateway_error_and_writes_nothing() {
    let e = env(good(), None).await;
    *e.fake.skill_status.lock().unwrap() = 500;
    let (s, v) = call(
        &e.app,
        "POST",
        &format!("/api/projects/{}/plugins/resend", e.id),
    )
    .await;
    assert_eq!(s, StatusCode::BAD_GATEWAY);
    assert_eq!(v["error"]["code"], "AGENT_ERR");
    assert_eq!(v["error"]["reason"], "skill_download_failed");
    assert!(!e.skills().exists());
    assert!(!e.installs(e._tmp.path()).exists());
}

#[tokio::test]
async fn unknown_plugin_404() {
    let e = env(good(), None).await;
    let (s, v) = call(
        &e.app,
        "POST",
        &format!("/api/projects/{}/plugins/nope", e.id),
    )
    .await;
    assert_eq!(s, StatusCode::NOT_FOUND);
    assert_eq!(v["error"]["code"], "ENOENT");
}

#[tokio::test]
async fn bad_plugin_id_400() {
    let e = env(good(), None).await;
    for (m, q) in [("POST", ""), ("DELETE", "?removeSkill=true")] {
        let (s, v) = call(
            &e.app,
            m,
            &format!("/api/projects/{}/plugins/Bad%21{q}", e.id),
        )
        .await;
        assert_eq!(s, StatusCode::BAD_REQUEST, "{m}");
        assert_eq!(v["error"]["code"], "BADREQ");
    }
}

#[tokio::test]
async fn uninstall_keeps_skill_by_default() {
    let e = env(good(), None).await;
    let uri = format!("/api/projects/{}/plugins/resend", e.id);
    call(&e.app, "POST", &uri).await;
    let (s, _) = call(&e.app, "DELETE", &uri).await;
    assert_eq!(s, StatusCode::NO_CONTENT);
    let (_, v) = call(&e.app, "GET", &format!("/api/projects/{}/plugins", e.id)).await;
    assert_eq!(v["installed"], json!([]));
    assert!(e.skills().join("SKILL.md").exists());
}

#[tokio::test]
async fn uninstall_remove_skill() {
    let e = env(good(), None).await;
    let uri = format!("/api/projects/{}/plugins/resend", e.id);
    call(&e.app, "POST", &uri).await;
    let (s, _) = call(&e.app, "DELETE", &format!("{uri}?removeSkill=true")).await;
    assert_eq!(s, StatusCode::NO_CONTENT);
    assert!(!e.skills().exists());
}

#[tokio::test]
async fn unknown_project_404() {
    let e = env(good(), None).await;
    let (s, v) = call(&e.app, "GET", "/api/projects/nope/plugins").await;
    assert_eq!(s, StatusCode::NOT_FOUND);
    assert_eq!(v["error"]["code"], "ENOENT");
}

#[tokio::test]
async fn rejected_install_leaves_a_project_without_agents_untouched() {
    let evil = tgz(&[("SKILL.md", b"x")], Some(("link", "/etc/passwd")));
    let e = env(evil, None).await;
    let _ = std::fs::remove_dir_all(e.dir.join(".agents"));
    let (s, v) = call(
        &e.app,
        "POST",
        &format!("/api/projects/{}/plugins/resend", e.id),
    )
    .await;
    assert_eq!(s, StatusCode::BAD_REQUEST);
    assert_eq!(v["error"]["reason"], "unsafe_skill");
    assert!(!e.dir.join(".agents").exists());
    assert!(!e.installs(e._tmp.path()).exists());
}

#[tokio::test]
async fn install_into_a_deleted_project_folder_is_404_and_writes_nothing() {
    let e = env(good(), None).await;
    let parent = e.dir.parent().unwrap().to_path_buf();
    std::fs::remove_dir_all(&e.dir).unwrap();
    let (s, v) = call(
        &e.app,
        "POST",
        &format!("/api/projects/{}/plugins/resend", e.id),
    )
    .await;
    assert_eq!(s, StatusCode::NOT_FOUND);
    assert_eq!(v["error"]["code"], "ENOENT");
    assert!(!e.dir.exists());
    let names: Vec<_> = std::fs::read_dir(&parent)
        .map(|d| d.map(|x| x.unwrap().file_name()).collect())
        .unwrap_or_default();
    // Only the project registry may live beside the (deleted) project; no `.partial-*` temp dir.
    assert!(
        names.iter().all(|n| n.to_string_lossy() == ".orso"),
        "{names:?}"
    );
    assert_eq!(downloads(&e), 0);
}

/// The bundled Contact form plugin installs with no catalog URL and no network: its tarball is
/// compiled into the app and still checked against the catalog hash.
#[tokio::test]
async fn bundled_contact_form_installs_offline() {
    let tmp = tempfile::tempdir().unwrap();
    let state = AppState::with_scaffold_install(
        Config {
            runtime_dir: tmp.path().join("rt"),
            projects_dir: tmp.path().join("projects"),
            no_auth: true,
            ..Default::default()
        },
        false,
    );
    let info = state.projects.create("Site").await.unwrap();
    let app = http::router(state);
    let uri = format!("/api/projects/{}/plugins/contact-form", info.id);
    let (s, v) = call(&app, "POST", &uri).await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(v["id"], "contact-form");
    let skill = tmp
        .path()
        .join("projects")
        .join(&info.id)
        .join(".agents/skills/contact-form/SKILL.md");
    let text = std::fs::read_to_string(skill).unwrap();
    assert!(text.starts_with("---\nname: contact-form\n"));
    assert!(text.contains("api.web3forms.com/submit"));
}

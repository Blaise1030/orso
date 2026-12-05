//! Translations stored as separate files (`i18n: {scheme: files}`) over HTTP: listing,
//! reading and saving one locale, and creating a missing translation from the default.

#[path = "../common/mod.rs"]
mod common;

use std::path::{Path, PathBuf};
use std::process::Command;

use axum::body::Body;
use axum::http::{header, Request, StatusCode};
use http_body_util::BodyExt;
use orso::changes;
use orso::config::Config;
use orso::http;
use orso::state::AppState;
use serde_json::{json, Value};
use tower::ServiceExt;

const ABOUT_EN: &str = "---\ntitle: About us\n---\nWe make sites.\n";
const ABOUT_FR: &str = "---\ntitle: À propos\n---\nNous faisons des sites.\n";

fn git_cli(dir: &Path, args: &[&str]) -> String {
    let out = Command::new("git")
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

fn write_file(path: &Path, contents: &str) {
    std::fs::create_dir_all(path.parent().unwrap()).unwrap();
    std::fs::write(path, contents).unwrap();
}

struct Env {
    _tmp: tempfile::TempDir,
    app: axum::Router,
    id: String,
    dir: PathBuf,
    branch: String,
}

fn pages_yml(path: &str) -> String {
    format!(
        "i18n:\n  default: en\n  locales: [en, fr, de]\ncontent:\n  - name: pages\n    path: content/pages\n    pattern: \"*.md\"\n    kind: markdown\n    i18n:\n      scheme: files\n      path: {path}\n    fields:\n      - name: title\n        type: string\n"
    )
}

/// A project whose `orso.yml` is `yml`, seeded with `files`, on a change branch.
async fn env(yml: &str, files: &[(&str, &str)]) -> Env {
    let tmp = tempfile::tempdir().unwrap();
    let state = AppState::with_scaffold_install(
        Config {
            port: 0,
            origin: None,
            projects_dir: tmp.path().to_path_buf(),
            no_auth: true,
            token: None,
            agents_config: None,
            ..Default::default()
        },
        false,
    );
    let info = state.projects.create("Site").await.unwrap();
    let dir = tmp.path().join(&info.id);
    write_file(&dir.join("astro.config.mjs"), "export default {}\n");
    write_file(&dir.join("orso.yml"), yml);
    for (rel, text) in files {
        write_file(&dir.join(rel), text);
    }
    git_cli(&dir, &["add", "-A"]);
    git_cli(&dir, &["commit", "-m", "seed", "--allow-empty"]);
    changes::create(&dir, "Translate").await.unwrap();
    let branch = git_cli(&dir, &["branch", "--show-current"]);
    Env {
        app: http::router(state),
        _tmp: tmp,
        id: info.id,
        dir,
        branch,
    }
}

async fn suffix_env() -> Env {
    env(
        &pages_yml("{type: filename, position: suffix}"),
        &[
            ("content/pages/about.md", ABOUT_EN),
            ("content/pages/about.fr.md", ABOUT_FR),
        ],
    )
    .await
}

async fn call(
    app: &axum::Router,
    method: &str,
    uri: &str,
    body: Option<Value>,
) -> (StatusCode, Value) {
    let mut b = Request::builder()
        .method(method)
        .uri(uri)
        .header(header::HOST, "localhost");
    let body = match body {
        Some(v) => {
            b = b.header(header::CONTENT_TYPE, "application/json");
            Body::from(v.to_string())
        }
        None => Body::empty(),
    };
    let res = app.clone().oneshot(b.body(body).unwrap()).await.unwrap();
    let status = res.status();
    let bytes = res.into_body().collect().await.unwrap().to_bytes();
    (
        status,
        serde_json::from_slice(&bytes).unwrap_or(Value::Null),
    )
}

async fn read(e: &Env, id: &str, locale: Option<&str>) -> (StatusCode, Value) {
    let locale = locale.map(|l| format!("&locale={l}")).unwrap_or_default();
    call(
        &e.app,
        "GET",
        &format!(
            "/api/content/entry?project={}&collection=pages&id={id}{locale}",
            e.id
        ),
        None,
    )
    .await
}

fn translations(entry: &Value) -> Vec<(String, bool)> {
    entry["translations"]
        .as_array()
        .unwrap_or(&vec![])
        .iter()
        .map(|t| {
            (
                t["locale"].as_str().unwrap().to_string(),
                t["exists"].as_bool().unwrap(),
            )
        })
        .collect()
}

#[tokio::test]
async fn catalog_lists_only_default_files_and_reports_locales() {
    let e = suffix_env().await;
    let (s, v) = call(
        &e.app,
        "GET",
        &format!("/api/content/collections?project={}", e.id),
        None,
    )
    .await;
    assert_eq!(s, StatusCode::OK, "{v}");
    let pages = &v["collections"][0];
    assert_eq!(
        pages["i18n"],
        json!({"default": "en", "locales": ["en", "fr", "de"]})
    );

    let (s, v) = call(
        &e.app,
        "GET",
        &format!("/api/content/entries?project={}&collection=pages", e.id),
        None,
    )
    .await;
    assert_eq!(s, StatusCode::OK, "{v}");
    let ids: Vec<&str> = v["entries"]
        .as_array()
        .unwrap()
        .iter()
        .map(|x| x["id"].as_str().unwrap())
        .collect();
    assert_eq!(ids, ["about"]);
}

#[tokio::test]
async fn reading_an_entry_names_its_locale_and_which_translations_exist() {
    let e = suffix_env().await;
    let (s, en) = read(&e, "about", None).await;
    assert_eq!(s, StatusCode::OK, "{en}");
    assert_eq!(en["locale"], "en");
    assert_eq!(en["path"], "content/pages/about.md");
    assert_eq!(
        translations(&en),
        [
            ("en".into(), true),
            ("fr".into(), true),
            ("de".into(), false)
        ]
    );

    let (s, fr) = read(&e, "about", Some("fr")).await;
    assert_eq!(s, StatusCode::OK, "{fr}");
    assert_eq!(fr["locale"], "fr");
    assert_eq!(fr["id"], "about");
    assert_eq!(fr["path"], "content/pages/about.fr.md");
    assert_eq!(fr["fields"]["title"], "À propos");

    let (s, _) = read(&e, "about", Some("de")).await;
    assert_eq!(s, StatusCode::NOT_FOUND);
    let (s, _) = read(&e, "about", Some("xx")).await;
    assert_eq!(s, StatusCode::BAD_REQUEST);
}

#[tokio::test]
async fn saving_a_translation_writes_only_its_file() {
    let e = suffix_env().await;
    let (_, fr) = read(&e, "about", Some("fr")).await;
    let (s, v) = call(
        &e.app,
        "PUT",
        "/api/content/entry",
        Some(json!({
            "project": e.id, "collection": "pages", "id": "about", "locale": "fr",
            "branch": e.branch, "hash": fr["hash"], "fields": {"title": "À propos de nous"}
        })),
    )
    .await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(v["locale"], "fr");
    let fr_text = std::fs::read_to_string(e.dir.join("content/pages/about.fr.md")).unwrap();
    assert!(fr_text.contains("À propos de nous"), "{fr_text}");
    assert_eq!(
        std::fs::read_to_string(e.dir.join("content/pages/about.md")).unwrap(),
        ABOUT_EN
    );
}

#[tokio::test]
async fn creating_a_translation_copies_the_default_and_checkpoints_it() {
    let e = suffix_env().await;
    let before = git_cli(&e.dir, &["rev-parse", "HEAD"]);
    let (s, v) = call(
        &e.app,
        "POST",
        "/api/content/entry/translation",
        Some(json!({"project": e.id, "collection": "pages", "id": "about", "locale": "de", "branch": e.branch})),
    )
    .await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(v["locale"], "de");
    assert_eq!(v["path"], "content/pages/about.de.md");
    assert_eq!(v["fields"]["title"], "About us");
    assert_eq!(
        translations(&v),
        [
            ("en".into(), true),
            ("fr".into(), true),
            ("de".into(), true)
        ]
    );
    assert_eq!(
        std::fs::read_to_string(e.dir.join("content/pages/about.de.md")).unwrap(),
        ABOUT_EN
    );
    assert_ne!(git_cli(&e.dir, &["rev-parse", "HEAD"]), before);
    assert_eq!(git_cli(&e.dir, &["status", "--porcelain"]), "");

    // An existing translation, an unknown locale and the default are refused.
    for (locale, status) in [
        ("fr", StatusCode::CONFLICT),
        ("de", StatusCode::CONFLICT),
        ("en", StatusCode::BAD_REQUEST),
        ("xx", StatusCode::BAD_REQUEST),
    ] {
        let (s, v) = call(
            &e.app,
            "POST",
            "/api/content/entry/translation",
            Some(json!({"project": e.id, "collection": "pages", "id": "about", "locale": locale, "branch": e.branch})),
        )
        .await;
        assert_eq!(s, status, "{locale}: {v}");
    }
    assert_eq!(
        std::fs::read_to_string(e.dir.join("content/pages/about.fr.md")).unwrap(),
        ABOUT_FR
    );
}

#[tokio::test]
async fn creating_a_translation_needs_a_change() {
    let e = suffix_env().await;
    git_cli(&e.dir, &["checkout", "-q", "main"]);
    let (s, v) = call(
        &e.app,
        "POST",
        "/api/content/entry/translation",
        Some(json!({"project": e.id, "collection": "pages", "id": "about", "locale": "de", "branch": "main"})),
    )
    .await;
    assert_eq!(v["error"]["code"], "CHANGE_REQUIRED", "{s} {v}");
    assert!(!e.dir.join("content/pages/about.de.md").exists());
}

#[tokio::test]
async fn folder_translations_round_trip() {
    let e = env(
        &pages_yml("{type: folder, position: collection}"),
        &[
            ("content/pages/about.md", ABOUT_EN),
            ("content/pages/fr/about.md", ABOUT_FR),
        ],
    )
    .await;
    let (s, en) = read(&e, "about", None).await;
    assert_eq!(s, StatusCode::OK, "{en}");
    assert_eq!(
        translations(&en),
        [
            ("en".into(), true),
            ("fr".into(), true),
            ("de".into(), false)
        ]
    );
    let (s, v) = call(
        &e.app,
        "POST",
        "/api/content/entry/translation",
        Some(json!({"project": e.id, "collection": "pages", "id": "about", "locale": "de", "branch": e.branch})),
    )
    .await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(v["path"], "content/pages/de/about.md");
    assert_eq!(
        std::fs::read_to_string(e.dir.join("content/pages/de/about.md")).unwrap(),
        ABOUT_EN
    );
}

#[tokio::test]
async fn new_entries_cannot_take_a_name_that_reads_as_a_translation() {
    let e = env(
        &pages_yml("{type: filename, separator: \"-\"}"),
        &[("content/pages/about.md", ABOUT_EN)],
    )
    .await;
    let (s, v) = call(
        &e.app,
        "POST",
        "/api/content/entry",
        Some(json!({"project": e.id, "collection": "pages", "slug": "news-fr", "branch": e.branch, "fields": {"title": "News"}, "body": ""})),
    )
    .await;
    assert_eq!(s, StatusCode::BAD_REQUEST, "{v}");
    assert!(
        v["error"]["message"]
            .as_str()
            .unwrap()
            .contains("translation"),
        "{v}"
    );
    assert!(!e.dir.join("content/pages/news-fr.md").exists());
}

#[tokio::test]
async fn invalid_i18n_settings_are_reported() {
    let e = env(
        &pages_yml("{type: zip}"),
        &[("content/pages/about.md", ABOUT_EN)],
    )
    .await;
    let (s, v) = call(
        &e.app,
        "GET",
        &format!("/api/content/collections?project={}", e.id),
        None,
    )
    .await;
    assert_eq!(s, StatusCode::BAD_REQUEST, "{v}");
    assert!(
        v["error"]["message"]
            .as_str()
            .unwrap()
            .contains("i18n.path.type"),
        "{v}"
    );
}

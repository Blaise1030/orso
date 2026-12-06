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
/// Valid for the fake dev server's fixture blog schema.
const POST: &str =
    "---\ntitle: About us\ndescription: Who we are\npubDate: \"2026-01-01\"\n---\nWe make sites.\n";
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
    /// `pages`, or `blog` with a dev server: the fake one only knows the fixture blog schema.
    collection: &'static str,
}

fn pages_yml(path: &str) -> String {
    format!(
        "i18n:\n  default: en\n  locales: [en, fr, de]\ncontent:\n  - name: pages\n    path: content/pages\n    pattern: \"*.md\"\n    kind: markdown\n    i18n:\n      scheme: files\n      path: {path}\n    fields:\n      - name: title\n        type: string\n"
    )
}

/// A project whose `orso.yml` is `yml`, seeded with `files`, on a change branch.
async fn env(yml: &str, files: &[(&str, &str)]) -> Env {
    env_with(yml, files, false).await
}

/// [`env`] with a running (fake) dev server, which rename needs to check the entries it rewrites.
async fn env_with(yml: &str, files: &[(&str, &str)], preview: bool) -> Env {
    let tmp = tempfile::tempdir().unwrap();
    let config = Config {
        port: 0,
        origin: None,
        projects_dir: tmp.path().to_path_buf(),
        no_auth: true,
        token: None,
        agents_config: None,
        ..Default::default()
    };
    let collection = if preview { "blog" } else { "pages" };
    let yml = yml.replace("name: pages", &format!("name: {collection}"));
    let state = if preview {
        AppState::with_options(config, false, common::fake_devserver())
    } else {
        AppState::with_scaffold_install(config, false)
    };
    let info = state.projects.create("Site").await.unwrap();
    let dir = tmp.path().join(&info.id);
    write_file(&dir.join("astro.config.mjs"), "export default {}\n");
    write_file(&dir.join("orso.yml"), &yml);
    for (rel, text) in files {
        write_file(&dir.join(rel), text);
    }
    git_cli(&dir, &["add", "-A"]);
    git_cli(&dir, &["commit", "-m", "seed", "--allow-empty"]);
    if preview {
        common::start_fake(&state, &info.id).await;
    }
    changes::create(&dir, "Translate").await.unwrap();
    let branch = git_cli(&dir, &["branch", "--show-current"]);
    Env {
        app: http::router(state),
        _tmp: tmp,
        id: info.id,
        dir,
        branch,
        collection,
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
            "/api/content/entry?project={}&collection={}&id={id}{locale}",
            e.id, e.collection
        ),
        None,
    )
    .await
}

async fn entry_ids(e: &Env) -> Vec<String> {
    let (s, v) = call(
        &e.app,
        "GET",
        &format!(
            "/api/content/entries?project={}&collection={}",
            e.id, e.collection
        ),
        None,
    )
    .await;
    assert_eq!(s, StatusCode::OK, "{v}");
    v["entries"]
        .as_array()
        .unwrap()
        .iter()
        .map(|x| x["id"].as_str().unwrap().to_string())
        .collect()
}

async fn rename(e: &Env, id: &str, slug: &str) -> (StatusCode, Value) {
    let (_, entry) = read(e, id, None).await;
    call(
        &e.app,
        "POST",
        "/api/content/entry/rename",
        Some(json!({"project": e.id, "collection": e.collection, "id": id, "slug": slug, "branch": e.branch, "hash": entry["hash"]})),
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
        json!({"default": "en", "locales": ["en", "fr", "de"], "scheme": "files"})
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
    assert_eq!(s, StatusCode::CONFLICT, "{v}");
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
    assert_eq!(entry_ids(&e).await, ["about"]);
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

#[tokio::test]
async fn explicit_default_entries_can_be_renamed_and_deleted() {
    let e = env_with(
        &pages_yml("{type: filename, default: explicit}"),
        &[
            ("content/pages/about.en.md", POST),
            ("content/pages/about.fr.md", POST),
        ],
        true,
    )
    .await;
    assert_eq!(entry_ids(&e).await, ["about"]);
    let (s, v) = call(
        &e.app,
        "POST",
        "/api/content/entry/impact",
        Some(json!({"project": e.id, "collection": e.collection, "id": "about"})),
    )
    .await;
    assert_eq!(s, StatusCode::OK, "{v}");

    let (s, v) = rename(&e, "about", "info").await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(
        std::fs::read_to_string(e.dir.join("content/pages/info.en.md")).unwrap(),
        POST
    );
    assert!(!e.dir.join("content/pages/about.en.md").exists());

    let (_, info) = read(&e, "info", None).await;
    let (s, v) = call(
        &e.app,
        "DELETE",
        "/api/content/entry",
        Some(json!({"project": e.id, "collection": e.collection, "id": "info", "branch": e.branch, "hash": info["hash"]})),
    )
    .await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert!(!e.dir.join("content/pages/info.en.md").exists());
}

#[tokio::test]
async fn renaming_cannot_take_a_name_that_reads_as_a_translation() {
    let e = env_with(
        &pages_yml("{type: filename, separator: \"-\"}"),
        &[("content/pages/about.md", POST)],
        true,
    )
    .await;
    let (s, v) = rename(&e, "about", "news-fr").await;
    assert_eq!(s, StatusCode::BAD_REQUEST, "{v}");
    assert!(
        v["error"]["message"]
            .as_str()
            .unwrap()
            .contains("translation"),
        "{v}"
    );
    assert!(e.dir.join("content/pages/about.md").exists());
    assert!(!e.dir.join("content/pages/news-fr.md").exists());
}

#[tokio::test]
async fn a_collection_uses_its_own_languages_over_the_root() {
    let yml = pages_yml("{type: filename}").replace(
        "      scheme: files\n",
        "      scheme: files\n      locales: [es, fr, it]\n      default: es\n",
    );
    let e = env(
        &yml,
        &[
            ("content/pages/about.md", ABOUT_EN),
            ("content/pages/about.fr.md", ABOUT_FR),
        ],
    )
    .await;
    let (s, v) = call(
        &e.app,
        "GET",
        &format!("/api/content/collections?project={}", e.id),
        None,
    )
    .await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(
        v["collections"][0]["i18n"],
        json!({"default": "es", "locales": ["es", "fr", "it"], "scheme": "files"})
    );
    assert_eq!(entry_ids(&e).await, ["about"]);
    let (s, about) = read(&e, "about", None).await;
    assert_eq!(s, StatusCode::OK, "{about}");
    assert_eq!(about["locale"], "es");
    assert_eq!(
        translations(&about),
        [
            ("es".into(), true),
            ("fr".into(), true),
            ("it".into(), false)
        ]
    );
    // The root's languages are not this collection's.
    let (s, _) = read(&e, "about", Some("de")).await;
    assert_eq!(s, StatusCode::BAD_REQUEST);
    let (s, v) = call(
        &e.app,
        "POST",
        "/api/content/entry/translation",
        Some(json!({"project": e.id, "collection": "pages", "id": "about", "locale": "it", "branch": e.branch})),
    )
    .await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(
        std::fs::read_to_string(e.dir.join("content/pages/about.it.md")).unwrap(),
        ABOUT_EN
    );
}

#[tokio::test]
async fn a_template_into_version_control_metadata_is_refused() {
    let e = env(
        &pages_yml("{type: folder, position: custom, template: \".git/{locale}\"}"),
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
            .contains("i18n.path.template"),
        "{v}"
    );
    assert!(!e.dir.join(".git/fr").exists());
}

fn fields_yml() -> String {
    "i18n:\n  default: en\n  locales: [en, fr]\ncontent:\n  - name: products\n    path: content/products\n    pattern: \"*.md\"\n    kind: markdown\n    i18n:\n      scheme: fields\n    fields:\n      - name: title\n        type: string\n        localized: true\n      - name: price\n        type: number\n"
        .into()
}

const MUG: &str = "---\ntitle:\n  en: Red mug\nprice: 12\n---\nA sturdy mug.\n";

#[tokio::test]
async fn fields_scheme_catalog_reports_scheme_and_refuses_create_translation() {
    let e = env(&fields_yml(), &[("content/products/mug.md", MUG)]).await;
    let (s, v) = call(
        &e.app,
        "GET",
        &format!("/api/content/collections?project={}", e.id),
        None,
    )
    .await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(
        v["collections"][0]["i18n"],
        json!({"default": "en", "locales": ["en", "fr"], "scheme": "fields"})
    );

    let (s, v) = call(
        &e.app,
        "POST",
        "/api/content/entry/translation",
        Some(json!({
            "project": e.id,
            "collection": "products",
            "id": "mug",
            "locale": "fr",
            "branch": e.branch
        })),
    )
    .await;
    assert_eq!(s, StatusCode::BAD_REQUEST, "{v}");
    assert!(
        v["error"]["message"].as_str().unwrap().contains("one file"),
        "{v}"
    );
}

#[tokio::test]
async fn fields_scheme_save_refuses_a_required_locale_gap() {
    let e = env(&fields_yml(), &[("content/products/mug.md", MUG)]).await;
    let (s, entry) = call(
        &e.app,
        "GET",
        &format!(
            "/api/content/entry?project={}&collection=products&id=mug",
            e.id
        ),
        None,
    )
    .await;
    assert_eq!(s, StatusCode::OK, "{entry}");
    let (s, v) = call(
        &e.app,
        "PUT",
        "/api/content/entry",
        Some(json!({
            "project": e.id,
            "collection": "products",
            "id": "mug",
            "branch": e.branch,
            "hash": entry["hash"],
            "fields": { "title": { "en": "Red mug" }, "price": 12 }
        })),
    )
    .await;
    assert_eq!(s, StatusCode::UNPROCESSABLE_ENTITY, "{v}");
    let details = v["error"]["details"].as_array().unwrap();
    assert!(details.iter().any(|d| d["path"] == json!(["title"])), "{v}");
}

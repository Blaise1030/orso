#![allow(dead_code)]

use std::path::Path;
use std::time::{Duration, Instant};

use orso::devserver::DevServerOptions;
use orso::projects::DevserverStatus;
use orso::state::AppState;
use serde_json::{json, Value};
use tokio::process::Command;

const READY_POLL: Duration = Duration::from_millis(10);
const READY_TIMEOUT: Duration = Duration::from_secs(5);

/// Supervise `packages/astro/test/fixtures/fake-devserver.mjs`: the real `POST /__orso`
/// endpoint with the fixture `blog`/`helpDocs` schemas. Needs `npm --prefix packages/astro ci`.
pub fn fake_devserver() -> DevServerOptions {
    let script = Path::new(env!("CARGO_MANIFEST_DIR"))
        .join("packages/astro/test/fixtures/fake-devserver.mjs");
    DevServerOptions::custom(move |spec| {
        let mut command = Command::new("node");
        command.arg(&script).arg(spec.port.to_string());
        command
    })
}

/// Wait until the project's dev server reports ready; panics with the crash reason otherwise.
pub async fn wait_ready(state: &AppState, id: &str) {
    let start = Instant::now();
    loop {
        let status = state.projects.get(id).await.unwrap().devserver;
        if status == DevserverStatus::Ready {
            return;
        }
        assert!(
            start.elapsed() < READY_TIMEOUT,
            "dev server for {id} not ready ({status:?}): {:?}",
            state.devservers.crash_message(id)
        );
        tokio::time::sleep(READY_POLL).await;
    }
}

pub async fn start_fake(state: &AppState, id: &str) {
    // The starter template ships no settings file, and without one the preview waits for setup.
    let dir = state.projects.get(id).await.unwrap().dir;
    if !orso::settings::has_settings_file(&dir) {
        std::fs::write(dir.join("orso.yml"), "{}\n").unwrap();
        for args in [
            &["add", "orso.yml"][..],
            &["commit", "-qm", "Add orso settings"][..],
        ] {
            let ok = std::process::Command::new("git")
                .args([
                    "-c",
                    "user.name=orso",
                    "-c",
                    "user.email=orso@localhost",
                    "-c",
                    "commit.gpgsign=false",
                ])
                .args(args)
                .current_dir(&dir)
                .status()
                .unwrap()
                .success();
            assert!(ok, "git {args:?}");
        }
    }
    state.devservers.start(id).await.unwrap();
    wait_ready(state, id).await;
}

pub async fn stop_fake(state: &AppState, id: &str) {
    state.devservers.stop(id).await;
}

/// One collection entry of `.astro/orso-content.json`.
pub fn manifest_collection(
    name: &str,
    base: &str,
    pattern: &str,
    kind: &str,
    fields: Value,
) -> Value {
    json!({
        "name": name,
        "loader": { "base": base, "pattern": pattern },
        "kind": kind,
        "singleton": null,
        "supportedForEditing": true,
        "reason": null,
        "fields": fields,
    })
}

/// Writes the content manifest the orso Astro integration would emit for fixture
/// `blog` and `helpDocs` collections (used by content HTTP tests with the fake
/// dev server — not the starter's real `posts` model). `site_prefix` is `""` or a
/// site root like `"site/"`.
pub fn write_content_manifest(project: &Path, site_prefix: &str) {
    let string = json!({ "type": "string", "required": true });
    let blog = json!({
        "type": "object",
        "required": true,
        "properties": {
            "title": string,
            "description": string,
            "pubDate": { "type": "date", "required": true },
            "coverImage": { "type": "image", "required": false },
            "coverAlt": { "type": "string", "required": false },
            "tags": { "type": "array", "items": string, "required": false, "default": [] },
            "relatedPosts": {
                "type": "array",
                "items": { "type": "reference", "collection": "blog", "required": true },
                "required": false,
                "default": [],
            },
        },
    });
    let help_docs = json!({
        "type": "object",
        "required": true,
        "properties": {
            "title": string,
            "description": string,
            "section": string,
            "order": { "type": "number", "required": true },
        },
    });
    let manifest = json!({
        "version": 1,
        "collections": [
            manifest_collection("blog", "src/content/blog/en", "*.md", "markdown", blog),
            manifest_collection("helpDocs", "src/content/helpDocs/en", "*.md", "markdown", help_docs),
        ],
    });
    let dir = project.join(format!("{site_prefix}.astro"));
    std::fs::create_dir_all(&dir).unwrap();
    std::fs::write(
        dir.join("orso-content.json"),
        serde_json::to_vec_pretty(&manifest).unwrap(),
    )
    .unwrap();
}

/// Seeds sample `blog` / `helpDocs` files for the fake-devserver fixture and commits them
/// when the project is already a git repo (so HTTP content tests start from a clean tree).
pub fn seed_fixture_content(project: &Path, site_prefix: &str) {
    let blog = project.join(format!("{site_prefix}src/content/blog/en"));
    let help = project.join(format!("{site_prefix}src/content/helpDocs/en"));
    std::fs::create_dir_all(&blog).unwrap();
    std::fs::create_dir_all(&help).unwrap();
    if !blog.join("welcome.md").exists() {
        std::fs::write(
            blog.join("welcome.md"),
            "---\ntitle: Welcome\ndescription: Fixture\npubDate: \"2026-01-01\"\n---\nBody\n",
        )
        .unwrap();
    }
    if !help.join("getting-started.md").exists() {
        std::fs::write(
            help.join("getting-started.md"),
            "---\ntitle: Getting started\ndescription: Fixture\nsection: basics\norder: 1\n---\nBody\n",
        )
        .unwrap();
    }

    if !project.join(".git").is_dir() {
        return;
    }
    let status = std::process::Command::new("git")
        .args(["status", "--porcelain"])
        .current_dir(project)
        .output()
        .unwrap();
    if status.stdout.is_empty() {
        return;
    }
    assert!(std::process::Command::new("git")
        .args(["add", "-A"])
        .current_dir(project)
        .status()
        .unwrap()
        .success());
    assert!(std::process::Command::new("git")
        .args([
            "-c",
            "user.name=orso",
            "-c",
            "user.email=orso@local",
            "commit",
            "-m",
            "fixture content collections",
        ])
        .current_dir(project)
        .status()
        .unwrap()
        .success());
}

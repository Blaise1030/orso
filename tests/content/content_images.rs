//! Task 9: transactional image save through multipart create/update.

#[path = "../common/mod.rs"]
mod common;

use std::os::unix::fs::PermissionsExt;
use std::path::{Path, PathBuf};
use std::process::Command;

use axum::body::Body;
use axum::http::{header, Request, StatusCode};
use http_body_util::BodyExt;
use orso::config::Config;
use orso::content::images::{self, ImageFormat, MAX_IMAGE_BYTES};
use orso::state::AppState;
use orso::{changes, http};
use serde_json::{json, Value};
use tower::ServiceExt;

const WELCOME: &str = "src/content/blog/en/welcome.md";
const PNG: &[u8] = include_bytes!("../fixtures/images/pixel.png");
const JPEG: &[u8] = include_bytes!("../fixtures/images/pixel.jpg");
const WEBP: &[u8] = include_bytes!("../fixtures/images/pixel.webp");
const WEBP_LOSSLESS: &[u8] = include_bytes!("../fixtures/images/pixel-lossless.webp");
const GIF: &[u8] = include_bytes!("../fixtures/images/pixel.gif");
const SVG: &[u8] = br#"<svg xmlns="http://www.w3.org/2000/svg" width="4" height="3"><script>alert(1)</script></svg>"#;
const PDF: &[u8] = b"%PDF-1.1\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF\n";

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

struct Env {
    tmp: tempfile::TempDir,
    state: AppState,
    app: axum::Router,
    id: String,
    dir: PathBuf,
}

fn state(tmp: &tempfile::TempDir) -> AppState {
    AppState::with_options(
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
        common::fake_devserver(),
    )
}

async fn env() -> Env {
    let tmp = tempfile::tempdir().unwrap();
    let state = state(&tmp);
    let info = state.projects.create("Site").await.unwrap();
    let dir = tmp.path().join(&info.id);
    common::write_content_manifest(&dir, "");
    common::seed_fixture_content(&dir, "");
    common::start_fake(&state, &info.id).await;
    changes::create(&dir, "Add images").await.unwrap();
    Env {
        app: http::router(state.clone()),
        tmp,
        state,
        id: info.id,
        dir,
    }
}

async fn send(app: &axum::Router, req: Request<Body>) -> (StatusCode, Value) {
    let res = app.clone().oneshot(req).await.unwrap();
    let status = res.status();
    let bytes = res.into_body().collect().await.unwrap().to_bytes();
    (
        status,
        serde_json::from_slice(&bytes).unwrap_or(Value::Null),
    )
}

/// Same project, but the whole template moved into `site/` with `orso.json`
/// pointing at it.
async fn env_under_subfolder_root() -> Env {
    let tmp = tempfile::tempdir().unwrap();
    let state = state(&tmp);
    let info = state.projects.create("Site").await.unwrap();
    let dir = tmp.path().join(&info.id);
    let site = dir.join("site");
    std::fs::create_dir(&site).unwrap();
    let names: Vec<_> = std::fs::read_dir(&dir)
        .unwrap()
        .map(|e| e.unwrap().file_name())
        .filter(|n| n != ".git" && n != "site")
        .collect();
    for name in names {
        std::fs::rename(dir.join(&name), site.join(&name)).unwrap();
    }
    std::fs::write(dir.join("orso.json"), r#"{"root":"site"}"#).unwrap();
    common::write_content_manifest(&dir, "site/");
    common::seed_fixture_content(&dir, "site/");
    common::start_fake(&state, &info.id).await;
    changes::create(&dir, "Add images").await.unwrap();
    Env {
        app: http::router(state.clone()),
        tmp,
        state,
        id: info.id,
        dir,
    }
}

async fn read(e: &Env, collection: &str, id: &str) -> Value {
    let req = Request::builder()
        .uri(format!(
            "/api/content/entry?project={}&collection={collection}&id={id}",
            e.id
        ))
        .header(header::HOST, "localhost")
        .body(Body::empty())
        .unwrap();
    let (s, v) = send(&e.app, req).await;
    assert_eq!(s, StatusCode::OK, "{v}");
    v
}

struct Part<'a> {
    client_id: &'a str,
    filename: &'a str,
    /// What the browser claims; the daemon must ignore it.
    mime: &'a str,
    bytes: &'a [u8],
}

const BOUNDARY: &str = "orso-test-boundary-7MA4YWxk";

fn multipart(entry: &Value, parts: &[Part]) -> Vec<u8> {
    let mut out = Vec::new();
    out.extend(format!("--{BOUNDARY}\r\nContent-Disposition: form-data; name=\"entry\"\r\nContent-Type: application/json\r\n\r\n").bytes());
    out.extend(entry.to_string().bytes());
    out.extend(b"\r\n");
    for p in parts {
        out.extend(
            format!(
                "--{BOUNDARY}\r\nContent-Disposition: form-data; name=\"{}\"; filename=\"{}\"\r\nContent-Type: {}\r\n\r\n",
                p.client_id, p.filename, p.mime
            )
            .bytes(),
        );
        out.extend(p.bytes);
        out.extend(b"\r\n");
    }
    out.extend(format!("--{BOUNDARY}--\r\n").bytes());
    out
}

async fn save(e: &Env, method: &str, entry: Value, parts: &[Part<'_>]) -> (StatusCode, Value) {
    let req = Request::builder()
        .method(method)
        .uri("/api/content/entry")
        .header(header::HOST, "localhost")
        .header(
            header::CONTENT_TYPE,
            format!("multipart/form-data; boundary={BOUNDARY}"),
        )
        .body(Body::from(multipart(&entry, parts)))
        .unwrap();
    send(&e.app, req).await
}

/// An update of `welcome` carrying image metadata.
fn update(e: &Env, opened: &Value, fields: Value, body: Option<&str>, images: Value) -> Value {
    let mut v = json!({
        "project": e.id, "collection": "blog", "id": "welcome",
        "branch": opened["branch"], "hash": opened["hash"], "fields": fields, "images": images,
    });
    if let Some(body) = body {
        v["body"] = json!(body);
    }
    v
}

fn image(client_id: &str, alt: &str, filename: &str) -> Value {
    json!({"clientId": client_id, "alt": alt, "filename": filename})
}

fn png_part<'a>(client_id: &'a str, filename: &'a str, bytes: &'a [u8]) -> Part<'a> {
    Part {
        client_id,
        filename,
        mime: "image/png",
        bytes,
    }
}

fn head(dir: &Path) -> String {
    git_cli(dir, &["rev-parse", "HEAD"])
}

fn staging_is_empty(dir: &Path) -> bool {
    let staging = dir.join(".git/orso-staging");
    !staging.exists() || std::fs::read_dir(staging).unwrap().next().is_none()
}

/// A structurally valid PNG padded with a private ancillary chunk to exactly `len` bytes.
fn padded_png(len: usize) -> Vec<u8> {
    let iend = PNG.len() - 12;
    let pad = len - PNG.len() - 12;
    let mut out = PNG[..iend].to_vec();
    out.extend((pad as u32).to_be_bytes());
    out.extend(b"zzZz");
    out.resize(out.len() + pad, 0);
    out.extend([0, 0, 0, 0]); // CRC of private chunks is not inspected
    out.extend(&PNG[iend..]);
    assert_eq!(out.len(), len);
    out
}

/// Everything the failed save must have left as it was.
struct Snapshot {
    entry: Vec<u8>,
    head: String,
}

fn snapshot(e: &Env) -> Snapshot {
    Snapshot {
        entry: std::fs::read(e.dir.join(WELCOME)).unwrap(),
        head: head(&e.dir),
    }
}

fn assert_untouched(e: &Env, before: &Snapshot) {
    assert_eq!(std::fs::read(e.dir.join(WELCOME)).unwrap(), before.entry);
    assert_eq!(head(&e.dir), before.head);
    assert!(
        !e.dir.join("src/assets/blog/welcome").exists(),
        "no asset may remain after a failed save"
    );
    assert!(staging_is_empty(&e.dir), "staging must be cleaned up");
}

#[test]
fn byte_inspection_accepts_real_images_up_to_ten_mib() {
    assert_eq!(images::validate_upload(PNG).unwrap(), ImageFormat::Png);
    assert_eq!(images::validate_upload(JPEG).unwrap(), ImageFormat::Jpeg);
    assert_eq!(images::validate_upload(WEBP).unwrap(), ImageFormat::Webp);
    assert_eq!(
        images::validate_upload(WEBP_LOSSLESS).unwrap(),
        ImageFormat::Webp
    );
    assert_eq!(images::validate_upload(GIF).unwrap(), ImageFormat::Gif);
    assert_eq!(MAX_IMAGE_BYTES, 10 * 1024 * 1024);
    let max = padded_png(MAX_IMAGE_BYTES);
    assert_eq!(images::validate_upload(&max).unwrap(), ImageFormat::Png);
}

#[test]
fn byte_inspection_rejects_svg_arbitrary_truncated_and_oversized_bytes() {
    let reason = |bytes: &[u8]| images::validate_upload(bytes).unwrap_err().reason;
    assert_eq!(reason(SVG), Some("unsupported_image"));
    assert_eq!(
        reason(b"hello, I am not an image"),
        Some("unsupported_image")
    );
    assert_eq!(reason(b""), Some("unsupported_image"));
    // Right signature, broken structure.
    assert_eq!(reason(&PNG[..20]), Some("unsupported_image"));
    assert_eq!(reason(&JPEG[..JPEG.len() - 40]), Some("unsupported_image"));
    assert_eq!(reason(&GIF[..GIF.len() - 1]), Some("unsupported_image"));
    assert_eq!(reason(&WEBP[..30]), Some("unsupported_image"));
    let mut corrupt_ihdr = PNG.to_vec();
    corrupt_ihdr[20] ^= 0xff; // width byte; IHDR CRC no longer matches
    assert_eq!(reason(&corrupt_ihdr), Some("unsupported_image"));
    assert_eq!(
        reason(&padded_png(MAX_IMAGE_BYTES + 1)),
        Some("image_too_large")
    );
}

#[test]
fn asset_names_are_sanitized_and_use_the_detected_extension() {
    assert_eq!(
        images::asset_name("My Photo (1).JPEG", ImageFormat::Png),
        "my-photo-1.png"
    );
    assert_eq!(
        images::asset_name("../../etc/passwd", ImageFormat::Gif),
        "passwd.gif"
    );
    assert_eq!(images::asset_name("", ImageFormat::Webp), "image.webp");
    assert_eq!(
        images::asset_name("日本.png", ImageFormat::Jpeg),
        "image.jpg"
    );
}

#[test]
fn media_names_keep_the_original_name_with_an_extension_that_matches_the_bytes() {
    assert_eq!(
        images::media_name("My Photo (1).PNG", Some(ImageFormat::Png)),
        "My Photo (1).PNG"
    );
    assert_eq!(
        images::media_name("pic.jpeg", Some(ImageFormat::Jpeg)),
        "pic.jpeg"
    );
    assert_eq!(
        images::media_name("pic.JPG", Some(ImageFormat::Jpeg)),
        "pic.JPG"
    );
    // Named .gif, actually a WebP: the bytes decide the extension.
    assert_eq!(
        images::media_name("photo.gif", Some(ImageFormat::Webp)),
        "photo.webp"
    );
    assert_eq!(
        images::media_name("photo", Some(ImageFormat::Gif)),
        "photo.gif"
    );
    // Only the last path part is kept; hidden or empty names fall back to a safe one.
    assert_eq!(
        images::media_name("../../etc/passwd.png", Some(ImageFormat::Png)),
        "passwd.png"
    );
    assert_eq!(
        images::media_name("C:\\x\\y.png", Some(ImageFormat::Png)),
        "y.png"
    );
    assert_eq!(
        images::media_name(".hidden.png", Some(ImageFormat::Png)),
        "hidden.png"
    );
    assert_eq!(images::media_name("", Some(ImageFormat::Png)), "image.png");
    assert_eq!(
        images::media_name("a\nb.png", Some(ImageFormat::Png)),
        "ab.png"
    );
    assert_eq!(
        images::media_name("Report 2026.pdf", None),
        "Report 2026.pdf"
    );
    assert_eq!(images::media_name("notes", None), "notes.bin");
}

/// Set `media` in the project's settings file (`orso.yml` or `orso.json`), keeping the rest.
fn set_media(dir: &Path, media: Value) {
    let file = orso::settings::settings_file(dir);
    let path = dir.join(file);
    let text = std::fs::read_to_string(&path).unwrap_or_default();
    let mut settings = orso::settings::parse_source(file, &text).unwrap();
    settings["media"] = media;
    let text = orso::settings::render_source(file, &settings).unwrap();
    std::fs::write(&path, text).unwrap();
}

async fn catalog(e: &Env) -> Value {
    let req = Request::builder()
        .uri(format!("/api/content/collections?project={}", e.id))
        .header(header::HOST, "localhost")
        .body(Body::empty())
        .unwrap();
    let (s, v) = send(&e.app, req).await;
    assert_eq!(s, StatusCode::OK, "{v}");
    v
}

#[tokio::test]
async fn catalog_names_the_media_library_only_when_configured() {
    let e = env().await;
    assert!(catalog(&e).await.get("media").is_none());
    set_media(&e.dir, json!("/public/uploads/"));
    let media = &catalog(&e).await["media"];
    assert_eq!(media["input"], "public/uploads");
    assert_eq!(media["output"], "/public/uploads");
    assert_eq!(media["name"], "default");
}

#[tokio::test]
async fn media_uploads_go_to_input_and_the_entry_stores_output_urls() {
    let e = env().await;
    set_media(
        &e.dir,
        json!({"input": "public/uploads", "output": "/uploads"}),
    );
    let library = e.dir.join("public/uploads");
    std::fs::create_dir_all(&library).unwrap();
    std::fs::write(library.join("photo.png"), b"existing").unwrap();
    let opened = read(&e, "blog", "welcome").await;
    let body = format!(
        "{}\n![One](orso-image:a)\n![Two](orso-image:b)\n",
        opened["body"].as_str().unwrap()
    );
    let entry = update(
        &e,
        &opened,
        json!({"coverImage": "orso-image:cover", "coverAlt": "Cover"}),
        Some(&body),
        json!([
            image("a", "One", "Photo.png"),
            image("b", "Two", "My Photo.png"),
            image("cover", "Cover", "cover.png")
        ]),
    );
    let (s, v) = save(
        &e,
        "PUT",
        entry,
        &[
            png_part("a", "Photo.png", PNG),
            png_part("b", "My Photo.png", PNG),
            png_part("cover", "cover.png", PNG),
        ],
    )
    .await;
    assert_eq!(s, StatusCode::OK, "{v}");
    // The library's existing file is kept; a same-named upload (any case) gets `-2`.
    assert_eq!(
        std::fs::read(library.join("photo.png")).unwrap(),
        b"existing"
    );
    assert_eq!(std::fs::read(library.join("Photo-2.png")).unwrap(), PNG);
    assert_eq!(std::fs::read(library.join("My Photo.png")).unwrap(), PNG);
    assert_eq!(std::fs::read(library.join("cover.png")).unwrap(), PNG);
    assert!(!e.dir.join("src/assets/blog/welcome").exists());
    assert_eq!(
        v["images"]["a"],
        json!({"path": "public/uploads/Photo-2.png", "link": "/uploads/Photo-2.png"})
    );
    let body = v["body"].as_str().unwrap();
    assert!(body.contains("![One](/uploads/Photo-2.png)"), "{body}");
    assert!(body.contains("![Two](/uploads/My%20Photo.png)"), "{body}");
    assert_eq!(v["fields"]["coverImage"], "/uploads/cover.png");

    let committed = git_cli(&e.dir, &["show", "--format=", "--name-only", "HEAD"]);
    let mut committed: Vec<_> = committed.lines().collect();
    committed.sort();
    assert_eq!(
        committed,
        vec![
            "public/uploads/My Photo.png",
            "public/uploads/Photo-2.png",
            "public/uploads/cover.png",
            WELCOME
        ]
    );
    assert!(staging_is_empty(&e.dir));
}

#[tokio::test]
async fn media_shorthand_and_full_url_output() {
    let e = env().await;
    set_media(&e.dir, json!("/public/img/"));
    let opened = read(&e, "blog", "welcome").await;
    let body = "![One](orso-image:a)\n";
    let entry = update(
        &e,
        &opened,
        json!({}),
        Some(body),
        json!([image("a", "One", "a.png")]),
    );
    let (s, v) = save(&e, "PUT", entry, &[png_part("a", "a.png", PNG)]).await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(std::fs::read(e.dir.join("public/img/a.png")).unwrap(), PNG);
    assert!(v["body"]
        .as_str()
        .unwrap()
        .contains("![One](/public/img/a.png)"));

    set_media(
        &e.dir,
        json!({"input": "public/img", "output": "https://cdn.example.com/img/"}),
    );
    let opened = read(&e, "blog", "welcome").await;
    let entry = update(
        &e,
        &opened,
        json!({}),
        Some("![Two](orso-image:b)\n"),
        json!([image("b", "Two", "a.png")]),
    );
    let (s, v) = save(&e, "PUT", entry, &[png_part("b", "a.png", PNG)]).await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert!(v["body"]
        .as_str()
        .unwrap()
        .contains("![Two](https://cdn.example.com/img/a-2.png)"));
}

#[tokio::test]
async fn media_input_is_relative_to_the_repository_root_even_with_root_set() {
    let e = env_under_subfolder_root().await;
    set_media(
        &e.dir,
        json!({"input": "public/uploads", "output": "/uploads"}),
    );
    let opened = read(&e, "blog", "welcome").await;
    let entry = update(
        &e,
        &opened,
        json!({}),
        Some("![A pixel](orso-image:img-1)\n"),
        json!([image("img-1", "A pixel", "pixel.png")]),
    );
    let (s, v) = save(&e, "PUT", entry, &[png_part("img-1", "pixel.png", PNG)]).await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(
        std::fs::read(e.dir.join("public/uploads/pixel.png")).unwrap(),
        PNG
    );
    assert!(!e.dir.join("site/public/uploads").exists());
    assert_eq!(
        v["images"]["img-1"],
        json!({"path": "public/uploads/pixel.png", "link": "/uploads/pixel.png"})
    );
}

#[tokio::test]
async fn media_folder_that_is_a_symlink_is_refused() {
    let e = env().await;
    set_media(
        &e.dir,
        json!({"input": "public/uploads", "output": "/uploads"}),
    );
    let outside = e.tmp.path().join("outside");
    std::fs::create_dir_all(&outside).unwrap();
    std::fs::create_dir_all(e.dir.join("public")).unwrap();
    std::os::unix::fs::symlink(&outside, e.dir.join("public/uploads")).unwrap();
    let opened = read(&e, "blog", "welcome").await;
    let entry = update(
        &e,
        &opened,
        json!({}),
        Some("![A](orso-image:a)\n"),
        json!([image("a", "A", "a.png")]),
    );
    let (s, v) = save(&e, "PUT", entry, &[png_part("a", "a.png", PNG)]).await;
    assert_ne!(s, StatusCode::OK, "{v}");
    assert!(std::fs::read_dir(&outside).unwrap().next().is_none());
}

#[tokio::test]
async fn markdown_image_saves_entry_and_asset_in_one_scoped_checkpoint() {
    let e = env().await;
    // An unrelated edit must not be committed with the content mutation.
    std::fs::write(e.dir.join("README.md"), "unrelated\n").unwrap();
    let opened = read(&e, "blog", "welcome").await;
    let body = format!(
        "{}\n![A \\[red\\] pixel](orso-image:img-1)\n",
        opened["body"].as_str().unwrap()
    );
    let entry = update(
        &e,
        &opened,
        json!({}),
        Some(&body),
        json!([image("img-1", "A [red] pixel", "My Photo.png")]),
    );
    let (s, v) = save(&e, "PUT", entry, &[png_part("img-1", "My Photo.png", PNG)]).await;
    assert_eq!(s, StatusCode::OK, "{v}");

    let asset = "src/assets/blog/welcome/my-photo.png";
    assert_eq!(std::fs::read(e.dir.join(asset)).unwrap(), PNG);
    assert_eq!(
        v["images"]["img-1"],
        json!({"path": asset, "link": "../../../assets/blog/welcome/my-photo.png"})
    );
    let link = "![A \\[red\\] pixel](../../../assets/blog/welcome/my-photo.png)";
    assert!(v["body"].as_str().unwrap().contains(link), "{}", v["body"]);
    let source = std::fs::read_to_string(e.dir.join(WELCOME)).unwrap();
    assert!(source.contains(link));
    assert!(!source.contains("orso-image:"));

    let committed = git_cli(&e.dir, &["show", "--format=", "--name-only", "HEAD"]);
    let mut committed: Vec<_> = committed.lines().collect();
    committed.sort();
    assert_eq!(committed, vec![asset, WELCOME]);
    assert!(git_cli(&e.dir, &["status", "--porcelain"]).contains("README.md"));
    assert!(staging_is_empty(&e.dir));
}

#[tokio::test]
async fn assets_under_subfolder_root() {
    let e = env_under_subfolder_root().await;
    let opened = read(&e, "blog", "welcome").await;
    let body = format!(
        "{}\n![A pixel](orso-image:img-1)\n",
        opened["body"].as_str().unwrap()
    );
    let entry = update(
        &e,
        &opened,
        json!({}),
        Some(&body),
        json!([image("img-1", "A pixel", "My Photo.png")]),
    );
    let (s, v) = save(&e, "PUT", entry, &[png_part("img-1", "My Photo.png", PNG)]).await;
    assert_eq!(s, StatusCode::OK, "{v}");
    let asset = "site/src/assets/blog/welcome/my-photo.png";
    assert_eq!(std::fs::read(e.dir.join(asset)).unwrap(), PNG);
    assert_eq!(
        v["images"]["img-1"],
        json!({"path": asset, "link": "../../../assets/blog/welcome/my-photo.png"})
    );
    let committed = git_cli(&e.dir, &["show", "--format=", "--name-only", "HEAD"]);
    let mut committed: Vec<_> = committed.lines().collect();
    committed.sort();
    assert_eq!(
        committed,
        vec![asset, "site/src/content/blog/en/welcome.md"]
    );
}

#[tokio::test]
async fn frontmatter_image_field_gets_relative_path_with_alt_companion() {
    let e = env().await;
    let opened = read(&e, "blog", "welcome").await;
    let entry = update(
        &e,
        &opened,
        json!({"coverImage": "orso-image:cover", "coverAlt": "Team photo"}),
        None,
        json!([image("cover", "Team photo", "cover.jpg")]),
    );
    let (s, v) = save(
        &e,
        "PUT",
        entry,
        &[Part {
            client_id: "cover",
            filename: "cover.jpg",
            mime: "image/jpeg",
            bytes: JPEG,
        }],
    )
    .await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(
        v["fields"]["coverImage"],
        "../../../assets/blog/welcome/cover.jpg"
    );
    assert_eq!(v["fields"]["coverAlt"], "Team photo");
    assert_eq!(
        std::fs::read(e.dir.join("src/assets/blog/welcome/cover.jpg")).unwrap(),
        JPEG
    );
}

#[tokio::test]
async fn collisions_get_deterministic_unique_names_and_extension_follows_bytes() {
    let e = env().await;
    let assets = e.dir.join("src/assets/blog/welcome");
    std::fs::create_dir_all(&assets).unwrap();
    std::fs::write(assets.join("photo.png"), b"existing").unwrap();
    let opened = read(&e, "blog", "welcome").await;
    let body = "![One](orso-image:a)\n![Two](orso-image:b)\n![Three](orso-image:c)\n";
    let entry = update(
        &e,
        &opened,
        json!({}),
        Some(body),
        json!([
            image("a", "One", "Photo.PNG"),
            image("b", "Two", "photo.png"),
            image("c", "Three", "photo.gif")
        ]),
    );
    let (s, v) = save(
        &e,
        "PUT",
        entry,
        &[
            png_part("a", "Photo.PNG", PNG),
            png_part("b", "photo.png", PNG),
            // Named .gif, labelled PNG, actually a WebP.
            png_part("c", "photo.gif", WEBP),
        ],
    )
    .await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(
        std::fs::read(assets.join("photo.png")).unwrap(),
        b"existing"
    );
    assert_eq!(std::fs::read(assets.join("photo-2.png")).unwrap(), PNG);
    assert_eq!(std::fs::read(assets.join("photo-3.png")).unwrap(), PNG);
    assert_eq!(std::fs::read(assets.join("photo.webp")).unwrap(), WEBP);
    let body = v["body"].as_str().unwrap();
    assert!(body.contains("![One](../../../assets/blog/welcome/photo-2.png)"));
    assert!(body.contains("![Two](../../../assets/blog/welcome/photo-3.png)"));
    assert!(body.contains("![Three](../../../assets/blog/welcome/photo.webp)"));
}

#[tokio::test]
async fn create_with_image_places_it_under_the_new_slug() {
    let e = env().await;
    let entry = json!({
        "project": e.id, "collection": "blog", "slug": "launch", "branch": read(&e, "blog", "welcome").await["branch"],
        "fields": {"title":"Launch","description":"New","pubDate":"2026-10-12","coverImage":"orso-image:hero","coverAlt":"Hero"},
        "body": "Hello\n\n![Chart](orso-image:chart)\n",
        "images": [image("hero", "Hero", "hero.gif"), image("chart", "Chart", "chart.png")],
    });
    // A body larger than Axum's 2 MB default must fit.
    let big = padded_png(3 * 1024 * 1024);
    let (s, v) = save(
        &e,
        "POST",
        entry,
        &[
            Part {
                client_id: "hero",
                filename: "hero.gif",
                mime: "image/gif",
                bytes: GIF,
            },
            png_part("chart", "chart.png", &big),
        ],
    )
    .await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(
        v["fields"]["coverImage"],
        "../../../assets/blog/launch/hero.gif"
    );
    assert!(v["body"]
        .as_str()
        .unwrap()
        .contains("![Chart](../../../assets/blog/launch/chart.png)"));
    assert_eq!(
        std::fs::read(e.dir.join("src/assets/blog/launch/chart.png")).unwrap(),
        big
    );
    let committed = git_cli(&e.dir, &["show", "--format=", "--name-only", "HEAD"]);
    assert_eq!(committed.lines().count(), 3, "{committed}");
}

#[tokio::test]
async fn mislabeled_svg_or_arbitrary_bytes_roll_back_everything() {
    let e = env().await;
    let before = snapshot(&e);
    let opened = read(&e, "blog", "welcome").await;
    for bytes in [SVG, b"GIF89a but not really".as_slice(), &PNG[..30]] {
        let body = "![Good](orso-image:good)\n![Bad](orso-image:bad)\n";
        let entry = update(
            &e,
            &opened,
            json!({}),
            Some(body),
            json!([
                image("good", "Good", "good.png"),
                image("bad", "Bad", "bad.png")
            ]),
        );
        let (s, v) = save(
            &e,
            "PUT",
            entry,
            &[
                png_part("good", "good.png", PNG),
                png_part("bad", "bad.png", bytes),
            ],
        )
        .await;
        assert_eq!(s, StatusCode::BAD_REQUEST, "{v}");
        assert_eq!(v["error"]["reason"], "unsupported_image", "{v}");
        assert!(
            v["error"]["message"].as_str().unwrap().contains("bad.png"),
            "{v}"
        );
        assert_untouched(&e, &before);
    }
}

#[tokio::test]
async fn image_save_without_a_ready_preview_stages_nothing() {
    let e = env().await;
    let before = snapshot(&e);
    let opened = read(&e, "blog", "welcome").await;
    common::stop_fake(&e.state, &e.id).await;
    let entry = update(
        &e,
        &opened,
        json!({}),
        Some("![Pixel](orso-image:img-1)\n"),
        json!([image("img-1", "Pixel", "pixel.png")]),
    );
    let (s, v) = save(&e, "PUT", entry, &[png_part("img-1", "pixel.png", PNG)]).await;
    assert_eq!(s, StatusCode::BAD_GATEWAY, "{v}");
    assert_eq!(v["error"]["code"], "DEVSERVER_ERR", "{v}");
    assert_untouched(&e, &before);
}

#[tokio::test]
async fn oversized_image_is_rejected_with_a_clear_reason() {
    let e = env().await;
    let before = snapshot(&e);
    let opened = read(&e, "blog", "welcome").await;
    let big = padded_png(MAX_IMAGE_BYTES + 1);
    let entry = update(
        &e,
        &opened,
        json!({}),
        Some("![Big](orso-image:big)\n"),
        json!([image("big", "Big", "big.png")]),
    );
    let (s, v) = save(&e, "PUT", entry, &[png_part("big", "big.png", &big)]).await;
    assert_eq!(s, StatusCode::BAD_REQUEST, "{v}");
    assert_eq!(v["error"]["reason"], "image_too_large", "{v}");
    assert!(
        v["error"]["message"].as_str().unwrap().contains("10 MiB"),
        "{v}"
    );
    assert_untouched(&e, &before);
}

#[tokio::test]
async fn blank_alt_unknown_and_unused_images_are_rejected() {
    let e = env().await;
    let before = snapshot(&e);
    let opened = read(&e, "blog", "welcome").await;
    let cases = [
        // Blank alt text.
        (
            Some("![x](orso-image:a)\n"),
            json!([image("a", "  ", "a.png")]),
            "missing_alt",
        ),
        // The body names an image that was not uploaded.
        (
            Some("![x](orso-image:zzz)\n"),
            json!([image("a", "A", "a.png")]),
            "invalid_image",
        ),
        // An uploaded image the entry never uses would become an orphan asset.
        (
            Some("No image\n"),
            json!([image("a", "A", "a.png")]),
            "invalid_image",
        ),
        // Metadata without a part.
        (
            Some("![x](orso-image:a)\n![y](orso-image:b)\n"),
            json!([image("a", "A", "a.png"), image("b", "B", "b.png")]),
            "invalid_image",
        ),
    ];
    for (body, images, reason) in cases {
        let entry = update(&e, &opened, json!({}), body, images);
        let (s, v) = save(&e, "PUT", entry, &[png_part("a", "a.png", PNG)]).await;
        assert_eq!(s, StatusCode::BAD_REQUEST, "{v}");
        assert_eq!(v["error"]["reason"], reason, "{v}");
        assert_untouched(&e, &before);
    }
}

#[tokio::test]
async fn schema_validation_failure_rolls_back_staged_assets() {
    let e = env().await;
    let before = snapshot(&e);
    let opened = read(&e, "blog", "welcome").await;
    // coverImage without coverAlt fails the blog schema's refinement.
    let entry = update(
        &e,
        &opened,
        json!({"coverImage": "orso-image:cover"}),
        None,
        json!([image("cover", "Cover", "cover.png")]),
    );
    let (s, v) = save(&e, "PUT", entry, &[png_part("cover", "cover.png", PNG)]).await;
    assert_eq!(s, StatusCode::UNPROCESSABLE_ENTITY, "{v}");
    assert_eq!(v["error"]["reason"], "invalid_schema", "{v}");
    assert_untouched(&e, &before);
    assert!(!e.dir.join("src/assets").exists());
}

#[tokio::test]
async fn io_failure_after_placing_assets_rolls_them_back() {
    let e = env().await;
    let before = snapshot(&e);
    let opened = read(&e, "blog", "welcome").await;
    let entry_dir = e.dir.join("src/content/blog/en");
    // The entry's temporary file cannot be created; the assets are already placed.
    std::fs::set_permissions(&entry_dir, std::fs::Permissions::from_mode(0o555)).unwrap();
    let entry = update(
        &e,
        &opened,
        json!({}),
        Some("![A](orso-image:a)\n"),
        json!([image("a", "A", "a.png")]),
    );
    let (s, v) = save(&e, "PUT", entry, &[png_part("a", "a.png", PNG)]).await;
    std::fs::set_permissions(&entry_dir, std::fs::Permissions::from_mode(0o755)).unwrap();
    assert_eq!(s, StatusCode::INTERNAL_SERVER_ERROR, "{v}");
    assert_untouched(&e, &before);
    assert!(
        !e.dir.join("src/assets").exists(),
        "created directories are removed too"
    );
}

async fn assert_symlink_refused(e: &Env, link: &str) {
    let outside = tempfile::tempdir().unwrap();
    let before = snapshot(e);
    let path = e.dir.join(link);
    std::fs::create_dir_all(path.parent().unwrap()).unwrap();
    std::os::unix::fs::symlink(outside.path(), &path).unwrap();
    let opened = read(e, "blog", "welcome").await;
    let entry = update(
        e,
        &opened,
        json!({}),
        Some("![A](orso-image:a)\n"),
        json!([image("a", "A", "a.png")]),
    );
    let (s, v) = save(e, "PUT", entry, &[png_part("a", "a.png", PNG)]).await;
    assert_eq!(s, StatusCode::FORBIDDEN, "{v}");
    assert_eq!(v["error"]["reason"], "unsafe_path", "{v}");
    assert_eq!(std::fs::read(e.dir.join(WELCOME)).unwrap(), before.entry);
    assert_eq!(head(&e.dir), before.head);
    assert_eq!(
        std::fs::read_dir(outside.path()).unwrap().count(),
        0,
        "nothing written outside"
    );
    assert!(staging_is_empty(&e.dir));
}

#[tokio::test]
async fn symlinked_collection_asset_directory_is_refused() {
    let e = env().await;
    assert_symlink_refused(&e, "src/assets/blog").await;
}

#[tokio::test]
async fn symlinked_slug_asset_directory_is_refused() {
    let e = env().await;
    assert_symlink_refused(&e, "src/assets/blog/welcome").await;
}

#[tokio::test]
async fn orphan_staging_and_temp_files_are_cleaned_on_the_next_operation() {
    let e = env().await;
    let crashed = e.dir.join(".git/orso-staging/crashed-op");
    std::fs::create_dir_all(&crashed).unwrap();
    std::fs::write(crashed.join("0"), PNG).unwrap();
    let entry_tmp = e
        .dir
        .join("src/content/blog/en/.welcome.md.99999-0.orso-tmp");
    std::fs::write(&entry_tmp, "half").unwrap();
    let assets = e.dir.join("src/assets/blog/welcome");
    std::fs::create_dir_all(&assets).unwrap();
    let asset_tmp = assets.join(".photo.png.99999-1.orso-tmp");
    std::fs::write(&asset_tmp, "half").unwrap();
    // A file the writer owns that merely looks similar stays.
    let keep = assets.join("notes.orso-tmp.png");
    std::fs::write(&keep, "keep").unwrap();
    // A delete whose set-aside asset folder could not be removed leaves it behind.
    let trash = e.dir.join("src/assets/blog/.old-post.99999-0.orso-trash");
    std::fs::create_dir_all(trash.join("nested")).unwrap();
    std::fs::write(trash.join("nested/photo.png"), PNG).unwrap();
    let keep_dir = e.dir.join("src/assets/blog/kept.orso-trash");
    std::fs::create_dir_all(&keep_dir).unwrap();

    // The next content operation is an ordinary JSON save without images.
    let opened = read(&e, "blog", "welcome").await;
    let req = Request::builder()
        .method("PUT")
        .uri("/api/content/entry")
        .header(header::HOST, "localhost")
        .header(header::CONTENT_TYPE, "application/json")
        .body(Body::from(
            json!({"project":e.id,"collection":"blog","id":"welcome","branch":opened["branch"],"hash":opened["hash"],"fields":{"title":"Renamed title"}})
                .to_string(),
        ))
        .unwrap();
    let (s, v) = send(&e.app, req).await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert!(
        v.get("images").is_none(),
        "JSON saves keep the plain entry shape"
    );
    assert!(staging_is_empty(&e.dir));
    assert!(!entry_tmp.exists());
    assert!(!asset_tmp.exists());
    assert!(keep.exists());
    assert!(!trash.exists());
    assert!(keep_dir.exists());
    let _ = &e.tmp;
}

// ---- Media library routes (`/api/projects/{id}/media/{library}`) --------------------------

fn uploads_library(e: &Env) -> PathBuf {
    set_media(
        &e.dir,
        json!({"input": "public/uploads", "output": "/uploads"}),
    );
    let library = e.dir.join("public/uploads");
    std::fs::create_dir_all(&library).unwrap();
    library
}

fn branch(e: &Env) -> String {
    git_cli(&e.dir, &["branch", "--show-current"])
}

async fn list_media(e: &Env, library: &str, query: &str) -> (StatusCode, Value) {
    let req = Request::builder()
        .uri(format!("/api/projects/{}/media/{library}?{query}", e.id))
        .header(header::HOST, "localhost")
        .body(Body::empty())
        .unwrap();
    send(&e.app, req).await
}

/// `POST` the library with a `branch` part, an optional `path` part and one `file` part each.
async fn upload_media(
    e: &Env,
    branch: &str,
    folder: Option<&str>,
    files: &[(&str, &[u8])],
) -> (StatusCode, Value) {
    upload_media_named(e, "default", branch, folder, files).await
}

async fn upload_media_named(
    e: &Env,
    library: &str,
    branch: &str,
    folder: Option<&str>,
    files: &[(&str, &[u8])],
) -> (StatusCode, Value) {
    let mut out = Vec::new();
    let mut text = |name: &str, value: &str| {
        out.extend(
            format!("--{BOUNDARY}\r\nContent-Disposition: form-data; name=\"{name}\"\r\n\r\n{value}\r\n")
                .bytes(),
        );
    };
    text("branch", branch);
    if let Some(folder) = folder {
        text("path", folder);
    }
    for (filename, bytes) in files {
        out.extend(
            format!(
                "--{BOUNDARY}\r\nContent-Disposition: form-data; name=\"file\"; filename=\"{filename}\"\r\nContent-Type: application/octet-stream\r\n\r\n"
            )
            .bytes(),
        );
        out.extend(*bytes);
        out.extend(b"\r\n");
    }
    out.extend(format!("--{BOUNDARY}--\r\n").bytes());
    let req = Request::builder()
        .method("POST")
        .uri(format!("/api/projects/{}/media/{library}", e.id))
        .header(header::HOST, "localhost")
        .header(
            header::CONTENT_TYPE,
            format!("multipart/form-data; boundary={BOUNDARY}"),
        )
        .body(Body::from(out))
        .unwrap();
    send(&e.app, req).await
}

async fn delete_media(e: &Env, body: Value) -> (StatusCode, Value) {
    let req = Request::builder()
        .method("DELETE")
        .uri(format!("/api/projects/{}/media/default", e.id))
        .header(header::HOST, "localhost")
        .header(header::CONTENT_TYPE, "application/json")
        .body(Body::from(body.to_string()))
        .unwrap();
    send(&e.app, req).await
}

fn names(listing: &Value, key: &str) -> Vec<String> {
    listing[key]
        .as_array()
        .unwrap()
        .iter()
        .map(|f| f["name"].as_str().unwrap().to_string())
        .collect()
}

#[tokio::test]
async fn media_list_pages_the_files_inside_the_library_only() {
    let e = env().await;
    let library = uploads_library(&e);
    for name in ["c.png", "a.png", "B b.png", ".hidden.png"] {
        std::fs::write(library.join(name), PNG).unwrap();
    }
    std::fs::create_dir(library.join("sub")).unwrap();
    std::fs::write(library.join("sub/d.png"), PNG).unwrap();
    // A symlink could point anywhere; it is neither listed nor followed.
    std::os::unix::fs::symlink(
        e.dir.join(orso::settings::settings_file(&e.dir)),
        library.join("settings.png"),
    )
    .unwrap();
    std::os::unix::fs::symlink(e.dir.join("src"), library.join("elsewhere")).unwrap();

    let (s, v) = list_media(&e, "default", "page=1&perPage=2").await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(names(&v, "files"), ["B b.png", "a.png"]);
    assert_eq!(v["total"], 3);
    assert_eq!(v["page"], 1);
    assert_eq!(v["perPage"], 2);
    assert_eq!(v["input"], "public/uploads");
    assert_eq!(v["output"], "/uploads");
    assert_eq!(
        v["files"][0],
        json!({"name": "B b.png", "path": "B b.png", "url": "/uploads/B%20b.png", "size": PNG.len()})
    );
    assert_eq!(v["folders"], json!([{"name": "sub", "path": "sub"}]));

    let (_, v) = list_media(&e, "default", "page=2&perPage=2").await;
    assert_eq!(names(&v, "files"), ["c.png"]);

    let (s, v) = list_media(&e, "default", "path=sub").await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(
        v["files"],
        json!([{"name": "d.png", "path": "sub/d.png", "url": "/uploads/sub/d.png", "size": PNG.len()}])
    );
    assert_eq!(v["path"], "sub");
}

#[tokio::test]
async fn media_list_refuses_paths_that_leave_the_library() {
    let e = env().await;
    let library = uploads_library(&e);
    std::os::unix::fs::symlink(e.dir.join("src"), library.join("elsewhere")).unwrap();
    for path in ["..", "../../src", "/etc", "sub/../..", "elsewhere", ".git"] {
        let (s, v) = list_media(&e, "default", &format!("path={path}")).await;
        assert_eq!(s, StatusCode::FORBIDDEN, "{path}: {v}");
        assert_eq!(v["error"]["reason"], "unsafe_path", "{path}: {v}");
    }
}

#[tokio::test]
async fn media_list_needs_a_configured_library() {
    let e = env().await;
    let (s, v) = list_media(&e, "default", "").await;
    assert_eq!(s, StatusCode::NOT_FOUND, "{v}");
    assert_eq!(v["error"]["reason"], "no_media_library");
    uploads_library(&e);
    let (s, v) = list_media(&e, "docs", "").await;
    assert_eq!(s, StatusCode::NOT_FOUND, "{v}");
    assert_eq!(v["error"]["reason"], "no_media_library");
    // An empty or not-yet-created folder lists nothing.
    std::fs::remove_dir(e.dir.join("public/uploads")).unwrap();
    let (s, v) = list_media(&e, "default", "").await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(v["files"], json!([]));
    assert_eq!(v["total"], 0);
}

#[tokio::test]
async fn media_upload_commits_files_under_their_own_names_on_the_change() {
    let e = env().await;
    let library = uploads_library(&e);
    std::fs::write(library.join("team.png"), b"existing").unwrap();
    let (s, v) = upload_media(
        &e,
        &branch(&e),
        None,
        &[("team.png", PNG), ("Cover Photo.png", PNG)],
    )
    .await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(names(&v, "files"), ["team-2.png", "Cover Photo.png"]);
    assert_eq!(v["files"][1]["url"], "/uploads/Cover%20Photo.png");
    assert_eq!(
        std::fs::read(library.join("team.png")).unwrap(),
        b"existing"
    );
    assert_eq!(std::fs::read(library.join("team-2.png")).unwrap(), PNG);
    let committed = git_cli(&e.dir, &["show", "--format=", "--name-only", "HEAD"]);
    let mut committed: Vec<_> = committed.lines().collect();
    committed.sort();
    assert_eq!(
        committed,
        [
            "public/uploads/Cover Photo.png",
            "public/uploads/team-2.png"
        ]
    );

    let (s, v) = upload_media(&e, &branch(&e), Some("sub"), &[("x.png", PNG)]).await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(v["files"][0]["path"], "sub/x.png");
    assert!(library.join("sub/x.png").exists());
    assert_eq!(
        git_cli(&e.dir, &["show", "--format=", "--name-only", "HEAD"]),
        "public/uploads/sub/x.png"
    );
}

#[tokio::test]
async fn media_upload_refuses_non_images_traversal_and_no_change() {
    let e = env().await;
    let library = uploads_library(&e);
    let before = head(&e.dir);
    let (s, v) = upload_media(&e, &branch(&e), None, &[("a.png", PNG), ("x.png", SVG)]).await;
    assert_eq!(s, StatusCode::BAD_REQUEST, "{v}");
    // SVG bytes under a .png name fail the library's byte check as unsupported_media.
    assert_eq!(v["error"]["reason"], "unsupported_media", "{v}");
    std::os::unix::fs::symlink(e.dir.join("src"), library.join("elsewhere")).unwrap();
    for folder in ["../../src", "elsewhere", ".git", "/tmp"] {
        let (s, v) = upload_media(&e, &branch(&e), Some(folder), &[("a.png", PNG)]).await;
        assert_eq!(s, StatusCode::FORBIDDEN, "{folder}: {v}");
        assert_eq!(v["error"]["reason"], "unsafe_path", "{folder}: {v}");
    }
    assert!(!e.dir.join("src/a.png").exists());
    assert!(!library.join(".git").exists());
    std::fs::remove_file(library.join("elsewhere")).unwrap();
    let (s, v) = upload_media(&e, "main", None, &[("a.png", PNG)]).await;
    assert_eq!(s, StatusCode::CONFLICT, "{v}");
    assert_eq!(v["error"]["reason"], "branch_changed");
    assert_eq!(std::fs::read_dir(&library).unwrap().count(), 0);
    assert_eq!(head(&e.dir), before);
}

#[tokio::test]
async fn media_upload_keeps_only_the_file_name_of_what_the_browser_sends() {
    let e = env().await;
    let library = uploads_library(&e);
    let (s, v) = upload_media(
        &e,
        &branch(&e),
        None,
        &[
            ("../../src/evil.png", PNG),
            ("/etc/abs.png", PNG),
            (".hidden.png", PNG),
        ],
    )
    .await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(names(&v, "files"), ["evil.png", "abs.png", "hidden.png"]);
    let mut listed: Vec<_> = std::fs::read_dir(&library)
        .unwrap()
        .map(|e| e.unwrap().file_name().into_string().unwrap())
        .collect();
    listed.sort();
    assert_eq!(listed, ["abs.png", "evil.png", "hidden.png"]);
    assert!(!e.dir.join("src/evil.png").exists());
}

#[tokio::test]
async fn media_delete_removes_and_commits_a_library_file() {
    let e = env().await;
    let library = uploads_library(&e);
    std::fs::write(library.join("a.png"), PNG).unwrap();
    std::fs::write(library.join("b.png"), PNG).unwrap();
    git_cli(&e.dir, &["add", "public/uploads"]);
    git_cli(
        &e.dir,
        &[
            "-c",
            "user.name=T",
            "-c",
            "user.email=t@example.com",
            "commit",
            "-qm",
            "seed",
        ],
    );
    let before = head(&e.dir);
    let (s, v) = delete_media(&e, json!({"branch": "main", "path": "a.png"})).await;
    assert_eq!(s, StatusCode::CONFLICT, "{v}");
    assert_eq!(v["error"]["reason"], "branch_changed");
    assert!(library.join("a.png").exists());
    assert_eq!(head(&e.dir), before);

    let (s, v) = delete_media(&e, json!({"branch": branch(&e), "path": "a.png"})).await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(v, json!({"path": "a.png"}));
    assert!(!library.join("a.png").exists());
    assert!(library.join("b.png").exists());
    assert_eq!(
        git_cli(&e.dir, &["show", "--format=", "--name-status", "HEAD"]),
        "D\tpublic/uploads/a.png"
    );
    assert_eq!(git_cli(&e.dir, &["status", "--porcelain", "public"]), "");
}

/// Commit `public/uploads` as it is on disk, so its files can be deleted (and restored).
fn commit_library(e: &Env) {
    git_cli(&e.dir, &["add", "public/uploads"]);
    git_cli(
        &e.dir,
        &[
            "-c",
            "user.name=T",
            "-c",
            "user.email=t@example.com",
            "commit",
            "-qm",
            "seed",
        ],
    );
}

#[tokio::test]
async fn media_delete_refuses_files_history_could_not_restore() {
    let e = env().await;
    let library = uploads_library(&e);
    std::fs::write(library.join("kept.png"), PNG).unwrap();
    commit_library(&e);
    // Never committed, and committed but edited since: deleting either would lose bytes for good.
    std::fs::write(library.join("loose.png"), PNG).unwrap();
    std::fs::write(library.join("kept.png"), b"edited").unwrap();
    let before = head(&e.dir);
    for path in ["loose.png", "kept.png"] {
        let (s, v) = delete_media(&e, json!({"branch": branch(&e), "path": path})).await;
        assert_eq!(s, StatusCode::CONFLICT, "{path}: {v}");
        assert_eq!(v["error"]["reason"], "uncommitted_media", "{path}: {v}");
    }
    assert_eq!(std::fs::read(library.join("loose.png")).unwrap(), PNG);
    assert_eq!(std::fs::read(library.join("kept.png")).unwrap(), b"edited");
    assert_eq!(head(&e.dir), before);
}

#[tokio::test]
async fn media_delete_reads_a_file_name_literally_not_as_a_pattern() {
    let e = env().await;
    let library = uploads_library(&e);
    std::fs::write(library.join("[ab].png"), PNG).unwrap();
    std::fs::write(library.join("a.png"), PNG).unwrap();
    commit_library(&e);
    // A sibling the name would match as a glob has edits; the named file itself has none.
    std::fs::write(library.join("a.png"), b"edited").unwrap();
    let (s, v) = delete_media(&e, json!({"branch": branch(&e), "path": "[ab].png"})).await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert!(!library.join("[ab].png").exists());
    assert_eq!(std::fs::read(library.join("a.png")).unwrap(), b"edited");
}

#[tokio::test]
async fn media_upload_removes_what_it_wrote_when_the_commit_fails() {
    let e = env().await;
    let library = uploads_library(&e);
    let before = head(&e.dir);
    let lock = e.dir.join(".git/index.lock");
    std::fs::write(&lock, b"").unwrap();
    let (s, v) = upload_media(&e, &branch(&e), Some("new/deeper"), &[("a.png", PNG)]).await;
    std::fs::remove_file(&lock).unwrap();
    assert!(s.is_server_error(), "{s}: {v}");
    assert!(
        v["error"]["message"]
            .as_str()
            .unwrap()
            .starts_with("cannot lock project index"),
        "{v}"
    );
    assert!(
        !library.join("new").exists(),
        "created folders are removed too"
    );
    assert_eq!(head(&e.dir), before);
}

#[tokio::test]
async fn media_upload_never_names_a_file_hidden() {
    let e = env().await;
    let library = uploads_library(&e);
    let (s, v) = upload_media(
        &e,
        &branch(&e),
        None,
        &[(". .png", PNG), (". .env.png", PNG)],
    )
    .await;
    assert_eq!(s, StatusCode::OK, "{v}");
    for f in v["files"].as_array().unwrap() {
        let name = f["name"].as_str().unwrap();
        assert!(!name.starts_with('.'), "{name}");
        assert!(library.join(name).exists(), "{name}");
    }
    let (_, listed) = list_media(&e, "default", "").await;
    assert_eq!(listed["total"], 2, "{listed}");
}

#[tokio::test]
async fn media_delete_puts_the_file_back_when_the_commit_fails() {
    let e = env().await;
    let library = uploads_library(&e);
    std::fs::write(library.join("a.png"), PNG).unwrap();
    commit_library(&e);
    let before = head(&e.dir);
    // A held Git index lock makes the checkpoint fail after the file was set aside.
    let lock = e.dir.join(".git/index.lock");
    std::fs::write(&lock, b"").unwrap();
    let (s, v) = delete_media(&e, json!({"branch": branch(&e), "path": "a.png"})).await;
    std::fs::remove_file(&lock).unwrap();
    assert!(s.is_server_error(), "{s}: {v}");
    // The commit itself failed (its scoped index lock), so the file was set aside and put back.
    assert!(
        v["error"]["message"]
            .as_str()
            .unwrap()
            .starts_with("cannot lock project index"),
        "{v}"
    );
    assert_eq!(std::fs::read(library.join("a.png")).unwrap(), PNG);
    assert!(staging_is_empty(&e.dir));
    assert_eq!(head(&e.dir), before);
}

#[tokio::test]
async fn media_writes_need_a_change() {
    let e = env().await;
    git_cli(&e.dir, &["checkout", "-q", "main"]);
    let library = uploads_library(&e);
    std::fs::write(library.join("a.png"), PNG).unwrap();
    commit_library(&e);
    let before = head(&e.dir);
    let (s, v) = upload_media(&e, "main", None, &[("b.png", PNG)]).await;
    assert_eq!(s, StatusCode::CONFLICT, "{v}");
    assert_eq!(v["error"]["code"], "CHANGE_REQUIRED");
    let (s, v) = delete_media(&e, json!({"branch": "main", "path": "a.png"})).await;
    assert_eq!(s, StatusCode::CONFLICT, "{v}");
    assert_eq!(v["error"]["code"], "CHANGE_REQUIRED");
    assert!(!library.join("b.png").exists());
    assert_eq!(head(&e.dir), before);
}

#[tokio::test]
async fn media_writes_refuse_another_library() {
    let e = env().await;
    uploads_library(&e);
    let req = Request::builder()
        .method("DELETE")
        .uri(format!("/api/projects/{}/media/docs", e.id))
        .header(header::HOST, "localhost")
        .header(header::CONTENT_TYPE, "application/json")
        .body(Body::from(
            json!({"branch": branch(&e), "path": "a.png"}).to_string(),
        ))
        .unwrap();
    let (s, v) = send(&e.app, req).await;
    assert_eq!(s, StatusCode::NOT_FOUND, "{v}");
    assert_eq!(v["error"]["reason"], "no_media_library");
}

#[tokio::test]
async fn media_named_library_accepts_allowed_types_and_keeps_names() {
    let e = env().await;
    set_media(
        &e.dir,
        json!([
            {
                "name": "images",
                "input": "public/images",
                "output": "/images",
                "categories": ["image"],
                "rename": "safe"
            },
            {
                "name": "docs",
                "input": "public/docs",
                "output": "/docs",
                "categories": ["document"],
                "rename": false
            }
        ]),
    );
    std::fs::create_dir_all(e.dir.join("public/docs")).unwrap();
    std::fs::create_dir_all(e.dir.join("public/images")).unwrap();
    let media = &catalog(&e).await["media"];
    assert!(media.is_array(), "{media}");
    assert_eq!(media[0]["name"], "images");
    assert_eq!(media[1]["name"], "docs");

    let (s, v) =
        upload_media_named(&e, "docs", &branch(&e), None, &[("Launch Deck.pdf", PDF)]).await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(names(&v, "files"), ["Launch Deck.pdf"]);
    assert_eq!(
        std::fs::read(e.dir.join("public/docs/Launch Deck.pdf")).unwrap(),
        PDF
    );

    // `rename: safe` on images: stored as a slug, not the original filename.
    let (s, v) =
        upload_media_named(&e, "images", &branch(&e), None, &[("Launch Deck.png", PNG)]).await;
    assert_eq!(s, StatusCode::OK, "{v}");
    assert_eq!(names(&v, "files"), ["launch-deck.png"]);
    assert!(e.dir.join("public/images/launch-deck.png").exists(), "{v}");
    assert!(!e.dir.join("public/images/Launch Deck.png").exists());

    let (s, v) = upload_media_named(&e, "docs", &branch(&e), None, &[("photo.png", PNG)]).await;
    assert_eq!(s, StatusCode::BAD_REQUEST, "{v}");
    assert_eq!(v["error"]["reason"], "unsupported_media");
    assert!(!e.dir.join("public/docs/photo.png").exists());

    // Extension allowed, bytes wrong: refused and nothing written.
    let (s, v) =
        upload_media_named(&e, "docs", &branch(&e), None, &[("lie.pdf", b"not a pdf")]).await;
    assert_eq!(s, StatusCode::BAD_REQUEST, "{v}");
    assert_eq!(v["error"]["reason"], "unsupported_media");
    assert!(!e.dir.join("public/docs/lie.pdf").exists());
}

#[tokio::test]
async fn media_delete_needs_a_configured_library() {
    let e = env().await;
    let (s, v) = delete_media(&e, json!({"branch": branch(&e), "path": "a.png"})).await;
    assert_eq!(s, StatusCode::NOT_FOUND, "{v}");
    assert_eq!(v["error"]["reason"], "no_media_library");
}

#[tokio::test]
async fn media_delete_refuses_anything_outside_the_library() {
    let e = env().await;
    let library = uploads_library(&e);
    std::fs::create_dir(library.join("sub")).unwrap();
    std::os::unix::fs::symlink(
        e.dir.join(orso::settings::settings_file(&e.dir)),
        library.join("settings.png"),
    )
    .unwrap();
    std::os::unix::fs::symlink(e.dir.join("src/content/blog/en"), library.join("elsewhere"))
        .unwrap();
    let before = head(&e.dir);
    std::fs::write(library.join(".hidden.png"), PNG).unwrap();
    std::fs::write(library.join("a.png"), PNG).unwrap();
    for path in [
        "../../orso.yml",
        "/etc/hosts",
        "settings.png",
        "sub",
        "",
        ".hidden.png",
        "sub/../a.png",
        "elsewhere/welcome.md",
    ] {
        let (s, v) = delete_media(&e, json!({"branch": branch(&e), "path": path})).await;
        assert_eq!(s, StatusCode::FORBIDDEN, "{path}: {v}");
        assert_eq!(v["error"]["reason"], "unsafe_path", "{path}: {v}");
    }
    let (s, v) = delete_media(&e, json!({"branch": branch(&e), "path": "gone.png"})).await;
    assert_eq!(s, StatusCode::NOT_FOUND, "{v}");
    assert_eq!(v["error"]["code"], "ENOENT");
    assert!(library.join(".hidden.png").exists());
    assert!(e.dir.join(WELCOME).exists());
    assert!(library.join("a.png").exists());
    assert!(e.dir.join(orso::settings::settings_file(&e.dir)).exists());
    assert!(library.join("settings.png").symlink_metadata().is_ok());
    assert_eq!(head(&e.dir), before);
}

#[path = "../common/mod.rs"]
mod common;

use orso::content::catalog::{list_catalog, list_collections, list_entries, read_entry};
use serde_json::{json, Value};
use std::path::Path;

fn write(path: &Path, contents: &str) {
    std::fs::create_dir_all(path.parent().unwrap()).unwrap();
    std::fs::write(path, contents).unwrap();
}
/// Writes `<site>/.astro/orso-content.json` with the given collections.
fn manifest(site: &Path, collections: Vec<Value>) {
    write(
        &site.join(".astro/orso-content.json"),
        &json!({ "version": 1, "collections": collections }).to_string(),
    );
}
fn git_init(root: &Path) {
    std::process::Command::new("git")
        .args(["init", "-b", "main"])
        .current_dir(root)
        .output()
        .unwrap();
}
fn blog_fields() -> Value {
    json!({
        "type": "object",
        "properties": {
            "title": { "type": "string", "required": true },
            "pubDate": { "type": "date", "required": true },
            "coverImage": { "type": "image", "required": false },
        },
    })
}

#[tokio::test]
async fn manifest_catalog_and_raw_entries() {
    use sha2::{Digest, Sha256};
    let temp = tempfile::tempdir().unwrap();
    let root = temp.path();
    manifest(
        root,
        vec![
            common::manifest_collection(
                "blog",
                "src/content/blog/en",
                "*.md",
                "markdown",
                blog_fields(),
            ),
            common::manifest_collection(
                "helpDocs",
                "src/content/helpDocs/en",
                "*.md",
                "markdown",
                json!({ "type": "object", "properties": {} }),
            ),
        ],
    );
    let source = "---\r\ntitle: 'Quoted' # comment\r\ntags: [one, two]\r\n---\r\n\r\nBody\r\n";
    write(&root.join("src/content/blog/en/post.md"), source);
    write(
        &root.join("src/content/helpDocs/en/getting-started.md"),
        "---\ntitle: Start\n---\nBody\n",
    );
    git_init(root);

    let collections = list_collections(root).await.unwrap();
    assert_eq!(
        collections
            .iter()
            .map(|c| c.name.as_str())
            .collect::<Vec<_>>(),
        ["blog", "helpDocs"]
    );
    assert!(collections.iter().all(|c| c.editable && c.reason.is_none()));
    assert_eq!(collections[0].loader["base"], "src/content/blog/en");
    let json = serde_json::to_value(&collections).unwrap();
    assert_eq!(json[0]["supportedForEditing"], true);
    assert_eq!(
        json[0]["fields"]["properties"]["pubDate"],
        json!({ "type": "date", "required": true })
    );
    assert_eq!(
        json[0]["fields"]["properties"]["coverImage"],
        json!({ "type": "image", "required": false })
    );

    let entries = list_entries(root, "blog").await.unwrap();
    assert_eq!(entries.len(), 1);
    assert_eq!(entries[0].path, "src/content/blog/en/post.md");
    let entry = read_entry(root, "blog", "post").await.unwrap();
    assert_eq!(entry.branch, "main");
    assert_eq!(entry.fields["title"], "Quoted");
    assert_eq!(entry.fields["tags"], json!(["one", "two"]));
    assert_eq!(entry.body, "\r\nBody\r\n");
    assert_eq!(entry.source, source);
    assert_eq!(
        entry.hash,
        format!("{:x}", Sha256::digest(source.as_bytes()))
    );
    let help = read_entry(root, "helpDocs", "getting-started")
        .await
        .unwrap();
    assert_eq!(help.path, "src/content/helpDocs/en/getting-started.md");
    assert!(read_entry(root, "blog", "../site").await.is_err());
}

#[tokio::test]
async fn catalog_under_subfolder_root() {
    let temp = tempfile::tempdir().unwrap();
    let root = temp.path();
    let site = root.join("site");
    write(&site.join("astro.config.mjs"), "export default {}");
    write(&root.join("orso.json"), r#"{"root":"site"}"#);
    common::write_content_manifest(root, "site/");
    let source = "---\ntitle: Welcome\n---\nBody\n";
    write(&site.join("src/content/blog/en/welcome.md"), source);
    git_init(root);

    let collections = list_collections(root).await.unwrap();
    assert!(collections.iter().all(|c| c.editable), "{collections:?}");
    assert_eq!(collections[0].loader["base"], "site/src/content/blog/en");
    assert_eq!(
        collections[1].loader["base"],
        "site/src/content/helpDocs/en"
    );
    let entries = list_entries(root, "blog").await.unwrap();
    assert_eq!(entries.len(), 1);
    assert_eq!(entries[0].path, "site/src/content/blog/en/welcome.md");
    let entry = read_entry(root, "blog", "welcome").await.unwrap();
    assert_eq!(entry.path, "site/src/content/blog/en/welcome.md");
    assert_eq!(entry.source, source);
}

#[tokio::test]
async fn has_preview_path_defaults_false_and_passes_through_true() {
    let temp = tempfile::tempdir().unwrap();
    let blog = common::manifest_collection(
        "blog",
        "src/content/blog/en",
        "*.md",
        "markdown",
        blog_fields(),
    );
    let mut help = common::manifest_collection(
        "helpDocs",
        "src/content/helpDocs/en",
        "*.md",
        "markdown",
        json!({ "type": "object", "properties": {} }),
    );
    help["hasPreviewPath"] = json!(true);
    manifest(temp.path(), vec![blog, help]);

    let collections = list_collections(temp.path()).await.unwrap();
    assert!(!collections[0].has_preview_path);
    assert!(collections[1].has_preview_path);
    let json = serde_json::to_value(&collections).unwrap();
    assert_eq!(json[0]["hasPreviewPath"], false);
    assert_eq!(json[1]["hasPreviewPath"], true);
}

#[tokio::test]
async fn hidden_defaults_false_and_a_hidden_collection_is_never_editable() {
    let temp = tempfile::tempdir().unwrap();
    let blog = common::manifest_collection(
        "blog",
        "src/content/blog/en",
        "*.md",
        "markdown",
        blog_fields(),
    );
    // Even a manifest that still calls it supported cannot make a hidden collection editable.
    let mut translations = common::manifest_collection(
        "blogI18n",
        "src/content/blog/zh",
        "*.md",
        "markdown",
        blog_fields(),
    );
    translations["hidden"] = json!(true);
    translations["reason"] = json!("Collection is hidden from orso");
    manifest(temp.path(), vec![blog, translations]);

    let collections = list_collections(temp.path()).await.unwrap();
    assert!(!collections[0].hidden);
    assert!(collections[0].editable);
    assert!(collections[1].hidden);
    assert!(!collections[1].editable);
    assert_eq!(
        collections[1].reason.as_deref(),
        Some("Collection is hidden from orso")
    );
    let json = serde_json::to_value(&collections).unwrap();
    assert_eq!(json[0]["hidden"], false);
    assert_eq!(json[1]["hidden"], true);
}

#[tokio::test]
async fn missing_manifest_lists_nothing() {
    let temp = tempfile::tempdir().unwrap();
    write(
        &temp.path().join("src/content/blog/en/other.md"),
        "---\ntitle: Other\n---\nBody\n",
    );
    assert!(list_collections(temp.path()).await.unwrap().is_empty());
    assert!(list_entries(temp.path(), "blog").await.is_err());
    assert!(read_entry(temp.path(), "blog", "other").await.is_err());
}

#[tokio::test]
async fn invalid_manifests_list_nothing() {
    let blog = common::manifest_collection(
        "blog",
        "src/content/blog/en",
        "*.md",
        "markdown",
        blog_fields(),
    );
    for contents in [
        "{not json".to_string(),
        json!({ "version": 2, "collections": [blog] }).to_string(),
        json!({ "collections": [blog] }).to_string(),
        json!({ "version": 1 }).to_string(),
    ] {
        let temp = tempfile::tempdir().unwrap();
        write(&temp.path().join(".astro/orso-content.json"), &contents);
        assert!(
            list_collections(temp.path()).await.unwrap().is_empty(),
            "{contents}"
        );
    }
}

#[tokio::test]
async fn unsupported_loader_is_visible_with_its_reason() {
    let temp = tempfile::tempdir().unwrap();
    let mut remote = common::manifest_collection("remote", "", "", "json", Value::Null);
    remote["loader"] = Value::Null;
    remote["supportedForEditing"] = json!(false);
    remote["reason"] = json!("Collection does not use orsoGlob");
    manifest(temp.path(), vec![remote]);

    let collections = list_collections(temp.path()).await.unwrap();
    assert_eq!(collections.len(), 1);
    assert_eq!(collections[0].name, "remote");
    assert!(!collections[0].editable);
    assert!(!collections[0].supported_for_editing);
    assert_eq!(
        collections[0].reason.as_deref(),
        Some("Collection does not use orsoGlob")
    );
    assert!(list_entries(temp.path(), "remote")
        .await
        .unwrap()
        .is_empty());
}

#[tokio::test]
async fn unsupported_pattern_without_reason_gets_the_default_reason() {
    let temp = tempfile::tempdir().unwrap();
    write(
        &temp.path().join("posts/custom.txt"),
        "---\ntitle: Custom\n---\nBody",
    );
    manifest(
        temp.path(),
        vec![common::manifest_collection(
            "custom",
            "posts",
            "*.txt",
            "markdown",
            json!({ "type": "object", "properties": {} }),
        )],
    );
    let collections = list_collections(temp.path()).await.unwrap();
    assert!(!collections[0].editable);
    assert_eq!(
        collections[0].reason.as_deref(),
        Some("Unsupported collection loader or schema; content is read-only")
    );
}

#[tokio::test]
async fn required_unsupported_schema_is_read_only() {
    let temp = tempfile::tempdir().unwrap();
    manifest(
        temp.path(),
        vec![common::manifest_collection(
            "blog",
            "posts",
            "*.md",
            "markdown",
            json!({
                "type": "object",
                "properties": {
                    "special": { "type": "unsupported", "required": true, "reason": "Unknown transform" },
                },
            }),
        )],
    );
    let collections = list_collections(temp.path()).await.unwrap();
    assert!(!collections[0].editable);
    assert_eq!(
        collections[0].fields["properties"]["special"],
        json!({ "type": "unsupported", "required": true, "reason": "Unknown transform" })
    );
    assert!(collections[0].reason.as_deref().unwrap().contains("schema"));
}

#[tokio::test]
async fn catalog_cache_follows_the_manifest_and_root() {
    let temp = tempfile::tempdir().unwrap();
    let root = temp.path();
    let fields = json!({ "type": "object", "properties": {} });
    let collection =
        |name: &str| common::manifest_collection(name, "posts", "*.md", "markdown", fields.clone());
    manifest(root, vec![collection("a")]);
    assert_eq!(list_collections(root).await.unwrap()[0].name, "a");
    assert_eq!(list_collections(root).await.unwrap()[0].name, "a");

    manifest(root, vec![collection("bb")]);
    let collections = list_collections(root).await.unwrap();
    assert_eq!(collections[0].name, "bb");
    assert_eq!(collections[0].loader["base"], "posts");

    let site = root.join("site");
    write(&site.join("astro.config.mjs"), "export default {}");
    manifest(&site, vec![collection("bb")]);
    write(&root.join("orso.json"), r#"{"root":"site"}"#);
    assert_eq!(
        list_collections(root).await.unwrap()[0].loader["base"],
        "site/posts"
    );

    std::fs::remove_file(site.join(".astro/orso-content.json")).unwrap();
    assert!(list_collections(root).await.unwrap().is_empty());
}

#[tokio::test]
async fn escaping_symlinks_are_not_readable() {
    let temp = tempfile::tempdir().unwrap();
    let outside = tempfile::tempdir().unwrap();
    std::fs::write(outside.path().join("secret.md"), "secret").unwrap();
    common::write_content_manifest(temp.path(), "");
    std::fs::create_dir_all(temp.path().join("src/content/blog/en")).unwrap();
    std::os::unix::fs::symlink(
        outside.path().join("secret.md"),
        temp.path().join("src/content/blog/en/secret.md"),
    )
    .unwrap();
    assert!(list_collections(temp.path())
        .await
        .unwrap()
        .iter()
        .any(|c| c.name == "blog"));
    assert!(list_entries(temp.path(), "blog").await.unwrap().is_empty());
    assert!(read_entry(temp.path(), "blog", "secret").await.is_err());
}

#[tokio::test]
async fn escaping_manifest_symlink_is_ignored() {
    let temp = tempfile::tempdir().unwrap();
    let outside = tempfile::tempdir().unwrap();
    common::write_content_manifest(outside.path(), "");
    std::fs::create_dir_all(temp.path().join(".astro")).unwrap();
    std::os::unix::fs::symlink(
        outside.path().join(".astro/orso-content.json"),
        temp.path().join(".astro/orso-content.json"),
    )
    .unwrap();
    assert!(list_collections(temp.path()).await.unwrap().is_empty());
}

#[tokio::test]
async fn content_routes_require_project_and_share_auth_boundary() {
    use axum::{body::Body, http::Request};
    use tower::ServiceExt;
    let temp = tempfile::tempdir().unwrap();
    let state = orso::state::AppState::new(orso::config::Config {
        projects_dir: temp.path().into(),
        no_auth: true,
        ..Default::default()
    });
    let app = orso::http::router(state);
    for endpoint in ["collections", "entries", "entry"] {
        let response = app
            .clone()
            .oneshot(
                Request::builder()
                    .uri(format!("/api/content/{endpoint}?project=unknown"))
                    .header("Host", "localhost:7800")
                    .body(Body::empty())
                    .unwrap(),
            )
            .await
            .unwrap();
        assert_eq!(response.status(), 404);
    }
    let state = orso::state::AppState::new(orso::config::Config {
        projects_dir: temp.path().into(),
        token: Some("token".into()),
        no_auth: false,
        ..Default::default()
    });
    let response = orso::http::router(state)
        .oneshot(
            Request::builder()
                .uri("/api/content/collections?project=p")
                .header("Host", "localhost:7800")
                .body(Body::empty())
                .unwrap(),
        )
        .await
        .unwrap();
    assert_eq!(response.status(), 401);
}

#[tokio::test]
async fn collections_from_orso_json_content() {
    let temp = tempfile::tempdir().unwrap();
    let root = temp.path();
    write(&root.join("astro.config.mjs"), "export default {}");
    write(
        &root.join("orso.json"),
        r#"{
          "content": [{
            "name": "posts",
            "path": "src/content/posts",
            "pattern": "*.md",
            "kind": "markdown",
            "fields": [{ "name": "title", "type": "string", "required": true }]
          }]
        }"#,
    );
    git_init(root);
    let collections = list_collections(root).await.unwrap();
    assert_eq!(
        collections
            .iter()
            .map(|c| c.name.as_str())
            .collect::<Vec<_>>(),
        ["posts"]
    );
    assert_eq!(collections[0].loader["base"], "src/content/posts");
    assert_eq!(collections[0].loader["pattern"], "*.md");
    assert!(collections[0].editable);
    assert_eq!(
        collections[0].fields["properties"]["title"]["type"],
        "string"
    );
    assert_eq!(
        collections[0].fields["properties"]["title"]["required"],
        true
    );
}

#[tokio::test]
async fn settings_collection_preview_sets_has_preview_path() {
    let temp = tempfile::tempdir().unwrap();
    let root = temp.path();
    write(&root.join("astro.config.mjs"), "export default {}");
    write(
        &root.join("orso.json"),
        r#"{
          "content": [{
            "name": "helpDocs",
            "path": "src/content/help",
            "pattern": "*.md",
            "kind": "markdown",
            "preview": "/help/{slug}/"
          }]
        }"#,
    );
    git_init(root);
    let collections = list_collections(root).await.unwrap();
    assert_eq!(collections.len(), 1);
    assert!(collections[0].has_preview_path);
    let json = serde_json::to_value(&collections).unwrap();
    assert_eq!(json[0]["hasPreviewPath"], true);
}

#[tokio::test]
async fn omitted_required_defaults_true_in_descriptor() {
    let temp = tempfile::tempdir().unwrap();
    let root = temp.path();
    write(&root.join("astro.config.mjs"), "export default {}");
    write(
        &root.join("orso.json"),
        r#"{"content":[{"name":"posts","path":"src/content/posts","pattern":"*.md","kind":"markdown","fields":[{"name":"date","type":"date"}]}]}"#,
    );
    git_init(root);
    let collections = list_collections(root).await.unwrap();
    assert_eq!(
        collections[0].fields["properties"]["date"]["required"],
        true
    );
}

#[tokio::test]
async fn collections_prefer_content_over_manifest() {
    let temp = tempfile::tempdir().unwrap();
    let root = temp.path();
    write(&root.join("astro.config.mjs"), "export default {}");
    write(
        &root.join("orso.json"),
        r#"{"content":[{"name":"from-json","path":"src/content/posts","pattern":"*.md","kind":"markdown"}]}"#,
    );
    manifest(
        root,
        vec![common::manifest_collection(
            "from-manifest",
            "src/content/blog",
            "*.md",
            "markdown",
            json!({ "type": "object", "properties": {} }),
        )],
    );
    git_init(root);
    let names: Vec<_> = list_collections(root)
        .await
        .unwrap()
        .into_iter()
        .map(|c| c.name)
        .collect();
    assert_eq!(names, vec!["from-json"]);
}

#[tokio::test]
async fn empty_content_array_uses_manifest() {
    let temp = tempfile::tempdir().unwrap();
    let root = temp.path();
    write(&root.join("astro.config.mjs"), "export default {}");
    write(&root.join("orso.json"), r#"{"content":[]}"#);
    manifest(
        root,
        vec![common::manifest_collection(
            "blog",
            "src/content/blog",
            "*.md",
            "markdown",
            json!({ "type": "object", "properties": {} }),
        )],
    );
    git_init(root);
    let (collections, nav) = list_catalog(root).await.unwrap();
    let names: Vec<_> = collections.into_iter().map(|c| c.name).collect();
    assert_eq!(names, vec!["blog"]);
    assert_eq!(nav.len(), 1);
    assert_eq!(nav[0].name, "blog");
    assert_eq!(nav[0].node_type, "collection");
}

#[tokio::test]
async fn invalid_content_does_not_fall_back_to_manifest() {
    let temp = tempfile::tempdir().unwrap();
    let root = temp.path();
    write(&root.join("astro.config.mjs"), "export default {}");
    write(
        &root.join("orso.json"),
        r#"{"content":[{"name":"posts","path":"src/content/posts","pattern":"**/*.md","kind":"markdown"}]}"#,
    );
    manifest(
        root,
        vec![common::manifest_collection(
            "from-manifest",
            "src/content/blog",
            "*.md",
            "markdown",
            json!({ "type": "object", "properties": {} }),
        )],
    );
    git_init(root);
    let err = list_collections(root).await.unwrap_err();
    assert_eq!(err.reason, Some("invalid_settings"));
    assert!(err.message.to_lowercase().contains("content"), "{err:?}");
}

#[tokio::test]
async fn yaml_kind_is_supported() {
    let temp = tempfile::tempdir().unwrap();
    let root = temp.path();
    write(&root.join("astro.config.mjs"), "export default {}");
    write(
        &root.join("orso.json"),
        r#"{"content":[{"name":"authors","path":"src/data","pattern":"*.yml","kind":"yaml"}]}"#,
    );
    git_init(root);
    let collections = list_collections(root).await.unwrap();
    assert_eq!(collections.len(), 1);
    let json = serde_json::to_value(&collections[0]).unwrap();
    assert_eq!(json["supportedForEditing"], true);
    assert!(collections[0].editable);
}

#[tokio::test]
async fn summary_values_from_markdown_frontmatter() {
    let temp = tempfile::tempdir().unwrap();
    let root = temp.path();
    write(&root.join("astro.config.mjs"), "export default {}");
    write(
        &root.join("orso.json"),
        r#"{
          "content": [{
            "name": "posts",
            "path": "src/content/posts",
            "pattern": "*.md",
            "kind": "markdown",
            "view": { "fields": ["title", "date"] }
          }]
        }"#,
    );
    write(
        &root.join("src/content/posts/hello.md"),
        "---\ntitle: Hello\ndate: 2026-01-02\n---\nBody\n",
    );
    git_init(root);
    let entries = list_entries(root, "posts").await.unwrap();
    assert_eq!(entries.len(), 1);
    let values = serde_json::to_value(&entries[0].values).unwrap();
    assert_eq!(values["title"], "Hello");
    assert_eq!(values["date"], "2026-01-02");
}

#[tokio::test]
async fn summary_values_dotted_path() {
    let temp = tempfile::tempdir().unwrap();
    let root = temp.path();
    write(&root.join("astro.config.mjs"), "export default {}");
    write(
        &root.join("orso.json"),
        r#"{
          "content": [{
            "name": "posts",
            "path": "src/content/posts",
            "pattern": "*.md",
            "kind": "markdown",
            "view": { "fields": ["author.name"] }
          }]
        }"#,
    );
    write(
        &root.join("src/content/posts/hello.md"),
        "---\nauthor:\n  name: Ada\n---\nBody\n",
    );
    git_init(root);
    let entries = list_entries(root, "posts").await.unwrap();
    assert_eq!(entries[0].values.get("author.name"), Some(&json!("Ada")));
}

#[tokio::test]
async fn summary_values_empty_on_bad_file() {
    let temp = tempfile::tempdir().unwrap();
    let root = temp.path();
    write(&root.join("astro.config.mjs"), "export default {}");
    write(
        &root.join("orso.json"),
        r#"{
          "content": [{
            "name": "data",
            "path": "src/data",
            "pattern": "*.json",
            "kind": "json",
            "view": { "fields": ["title"] }
          }]
        }"#,
    );
    write(&root.join("src/data/good.json"), r#"{"title":"ok"}"#);
    write(&root.join("src/data/bad.json"), "{not json");
    git_init(root);
    let mut entries = list_entries(root, "data").await.unwrap();
    entries.sort_by(|a, b| a.id.cmp(&b.id));
    assert_eq!(entries.len(), 2);
    let bad = entries.iter().find(|e| e.id == "bad").unwrap();
    let good = entries.iter().find(|e| e.id == "good").unwrap();
    assert!(bad.values.is_empty());
    assert_eq!(good.values.get("title"), Some(&json!("ok")));
}

#[tokio::test]
async fn yaml_build_entry_fields() {
    let temp = tempfile::tempdir().unwrap();
    let root = temp.path();
    write(&root.join("astro.config.mjs"), "export default {}");
    write(
        &root.join("orso.json"),
        r#"{"content":[{"name":"authors","path":"src/data","pattern":"*.yml","kind":"yaml"}]}"#,
    );
    write(&root.join("src/data/ada.yml"), "key: value\n");
    git_init(root);
    let entry = read_entry(root, "authors", "ada").await.unwrap();
    assert_eq!(entry.fields["key"], "value");
    assert_eq!(entry.body, "");
}

#[tokio::test]
async fn descriptor_resolves_component_ref() {
    let temp = tempfile::tempdir().unwrap();
    let root = temp.path();
    write(&root.join("astro.config.mjs"), "export default {}");
    write(
        &root.join("orso.json"),
        r#"{
          "components": {
            "seo": {
              "type": "object",
              "fields": [
                { "name": "title", "type": "string" },
                { "name": "description", "type": "text" }
              ]
            }
          },
          "content": [{
            "name": "posts",
            "path": "src/content/posts",
            "pattern": "*.md",
            "kind": "markdown",
            "fields": [
              { "name": "seo", "component": "seo", "label": "Meta" },
              { "name": "lockedSeo", "component": "seo", "readonly": true }
            ]
          }]
        }"#,
    );
    git_init(root);
    let collections = list_collections(root).await.unwrap();
    let seo = &collections[0].fields["properties"]["seo"];
    assert_eq!(seo["type"], "object");
    assert_eq!(seo["properties"]["title"]["type"], "string");
    assert_eq!(seo["properties"]["description"]["type"], "string");
    assert_eq!(seo["label"], "Meta");
    assert_eq!(seo.get("readonly"), None);
    // `readonly` where the component is used applies to it, as on any other field.
    assert_eq!(
        collections[0].fields["properties"]["lockedSeo"]["readonly"],
        true
    );
}

#[tokio::test]
async fn descriptor_nests_object_fields() {
    let temp = tempfile::tempdir().unwrap();
    let root = temp.path();
    write(&root.join("astro.config.mjs"), "export default {}");
    write(
        &root.join("orso.json"),
        r#"{
          "content": [{
            "name": "posts",
            "path": "src/content/posts",
            "pattern": "*.md",
            "kind": "markdown",
            "fields": [{
              "name": "author",
              "type": "object",
              "fields": [
                { "name": "name", "type": "string" },
                { "name": "email", "type": "string" }
              ]
            }]
          }]
        }"#,
    );
    git_init(root);
    let collections = list_collections(root).await.unwrap();
    let author = &collections[0].fields["properties"]["author"];
    assert_eq!(author["type"], "object");
    assert_eq!(author["properties"]["name"]["type"], "string");
    assert_eq!(author["properties"]["email"]["type"], "string");
}

#[tokio::test]
async fn descriptor_omits_hidden_fields() {
    let temp = tempfile::tempdir().unwrap();
    let root = temp.path();
    write(&root.join("astro.config.mjs"), "export default {}");
    write(
        &root.join("orso.json"),
        r#"{
          "content": [{
            "name": "posts",
            "path": "src/content/posts",
            "pattern": "*.md",
            "kind": "markdown",
            "fields": [
              { "name": "title", "type": "string" },
              { "name": "internal", "type": "string", "hidden": true }
            ]
          }]
        }"#,
    );
    git_init(root);
    let collections = list_collections(root).await.unwrap();
    let props = collections[0].fields["properties"].as_object().unwrap();
    assert!(props.contains_key("title"));
    assert!(!props.contains_key("internal"));
}

#[tokio::test]
async fn catalog_nav_nests_groups_and_lists_their_collections() {
    let temp = tempfile::tempdir().unwrap();
    let root = temp.path();
    write(&root.join("astro.config.mjs"), "export default {}");
    write(
        &root.join("orso.yml"),
        "content:\n  - name: docs\n    label: Docs\n    type: group\n    items:\n      - name: guides\n        path: src/content/guides\n      - name: api\n        type: group\n        content:\n          - name: endpoints\n            path: src/content/endpoints\n  - name: posts\n    path: src/content/posts\n",
    );
    git_init(root);
    let (collections, nav) = list_catalog(root).await.unwrap();
    let names: Vec<_> = collections.iter().map(|c| c.name.as_str()).collect();
    assert_eq!(names, vec!["guides", "endpoints", "posts"]);
    let tree = serde_json::to_value(&nav).unwrap();
    assert_eq!(
        tree,
        json!([
            { "name": "docs", "label": "Docs", "type": "group", "children": [
                { "name": "guides", "type": "collection" },
                { "name": "api", "type": "group", "children": [
                    { "name": "endpoints", "type": "collection" },
                ] },
            ] },
            { "name": "posts", "type": "collection" },
        ])
    );
}

#[tokio::test]
async fn catalog_carries_icons_and_create_labels() {
    let temp = tempfile::tempdir().unwrap();
    let root = temp.path();
    write(&root.join("astro.config.mjs"), "export default {}");
    write(
        &root.join("orso.yml"),
        "content:\n  - name: news\n    path: src/content/news\n    icon: News01\n    create:\n      label: Add a newsletter\n  - name: media\n    type: group\n    icon: Image01\n    items:\n      - name: photos\n        path: src/content/photos\n",
    );
    git_init(root);
    let (collections, nav) = list_catalog(root).await.unwrap();
    let wire = serde_json::to_value(&collections).unwrap();
    assert_eq!(wire[0]["create"], json!({ "label": "Add a newsletter" }));
    assert!(wire[1].get("create").is_none(), "{}", wire[1]);
    assert_eq!(
        serde_json::to_value(&nav).unwrap(),
        json!([
            { "name": "news", "type": "collection", "icon": "News01" },
            { "name": "media", "type": "group", "icon": "Image01", "children": [
                { "name": "photos", "type": "collection" },
            ] },
        ])
    );
}

#[tokio::test]
async fn catalog_rejects_a_group_with_a_path() {
    let temp = tempfile::tempdir().unwrap();
    let root = temp.path();
    write(&root.join("astro.config.mjs"), "export default {}");
    write(
        &root.join("orso.yml"),
        "content:\n  - name: blog\n    type: group\n    path: src/content\n    items:\n      - name: posts\n        path: src/content/posts\n",
    );
    git_init(root);
    let err = list_collections(root).await.unwrap_err();
    assert!(
        err.message.contains("group must not have a path"),
        "{}",
        err.message
    );
    assert!(err.message.starts_with("orso.yml: "), "{}", err.message);
}

#[tokio::test]
async fn catalog_file_is_singleton() {
    let temp = tempfile::tempdir().unwrap();
    let root = temp.path();
    write(&root.join("astro.config.mjs"), "export default {}");
    write(
        &root.join("orso.json"),
        r#"{"content":[{"name":"about","type":"file","path":"src/data/about.json","kind":"json"}]}"#,
    );
    git_init(root);
    let c = &list_collections(root).await.unwrap()[0];
    assert_eq!(c.singleton.as_deref(), Some("about"));
    assert_eq!(c.loader["base"], "src/data");
    assert_eq!(c.loader["pattern"], "about.json");
}

#[tokio::test]
async fn catalog_nav_is_one_flat_list_in_order() {
    let temp = tempfile::tempdir().unwrap();
    let root = temp.path();
    write(&root.join("astro.config.mjs"), "export default {}");
    write(
        &root.join("orso.yml"),
        "content:\n  - name: posts\n    label: Posts\n    path: src/content/posts\n    pattern: '*.md'\n  - name: about\n    type: file\n    path: src/data/about.json\n",
    );
    git_init(root);
    let (_collections, nav) = list_catalog(root).await.unwrap();
    let names: Vec<_> = nav
        .iter()
        .map(|n| (n.name.as_str(), n.node_type.as_str()))
        .collect();
    assert_eq!(names, vec![("posts", "collection"), ("about", "file")]);
    assert_eq!(nav[0].label.as_deref(), Some("Posts"));
    assert!(nav.iter().all(|n| n.children.is_none()));
}

#[tokio::test]
async fn unknown_field_type_stays_editable() {
    let temp = tempfile::tempdir().unwrap();
    let root = temp.path();
    write(&root.join("astro.config.mjs"), "export default {}");
    write(
        &root.join("orso.json"),
        r#"{"content":[{"name":"posts","path":"src/content/posts","pattern":"*.md","kind":"markdown","fields":[{"name":"title","type":"string"},{"name":"weird","type":"widget"}]}]}"#,
    );
    git_init(root);
    let c = &list_collections(root).await.unwrap()[0];
    assert_eq!(c.fields["properties"]["weird"]["type"], "unsupported");
    assert!(
        c.editable,
        "unknown optional/unsupported fields must not lock the collection"
    );
}

#[tokio::test]
async fn descriptor_missing_component_errors() {
    let temp = tempfile::tempdir().unwrap();
    let root = temp.path();
    write(&root.join("astro.config.mjs"), "export default {}");
    write(
        &root.join("orso.json"),
        r#"{
          "content": [{
            "name": "posts",
            "path": "src/content/posts",
            "pattern": "*.md",
            "kind": "markdown",
            "fields": [{ "name": "seo", "component": "missing" }]
          }]
        }"#,
    );
    git_init(root);
    let err = list_collections(root).await.unwrap_err();
    assert_eq!(err.reason, Some("invalid_settings"));
}

/// Field descriptors for a `posts` collection whose `fields` are the given orso.json list.
async fn post_fields(fields: Value) -> Value {
    let temp = tempfile::tempdir().unwrap();
    let root = temp.path();
    write(&root.join("astro.config.mjs"), "export default {}");
    let settings = json!({ "content": [{
        "name": "posts", "path": "src/content/posts", "pattern": "*.md", "kind": "markdown",
        "fields": fields
    }] });
    write(&root.join("orso.json"), &settings.to_string());
    git_init(root);
    list_collections(root).await.unwrap()[0].fields["properties"].clone()
}

#[tokio::test]
async fn text_field_is_a_multiline_string() {
    let props = post_fields(json!([
        { "name": "summary", "type": "text" },
        { "name": "title", "type": "string" }
    ]))
    .await;
    assert_eq!(props["summary"]["type"], "string");
    assert_eq!(props["summary"]["multiline"], true);
    assert_eq!(props["title"].get("multiline"), None);
}

#[tokio::test]
async fn code_field_language_from_language_or_options_format() {
    let props = post_fields(json!([
        { "name": "css", "type": "code", "language": "css" },
        { "name": "script", "type": "code", "options": { "format": "javascript" } },
        { "name": "both", "type": "code", "language": "html", "options": { "format": "css" } },
        { "name": "plain", "type": "code" }
    ]))
    .await;
    assert_eq!(props["css"]["type"], "code");
    assert_eq!(props["css"]["language"], "css");
    assert_eq!(props["script"]["language"], "javascript");
    // The flat orso key wins over the Pages CMS spelling when both are set.
    assert_eq!(props["both"]["language"], "html");
    assert_eq!(props["plain"].get("language"), None);
}

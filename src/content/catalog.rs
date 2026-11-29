//! Project-scoped read-only content inventory. Collection metadata comes from
//! `orso.json` `content` when set, otherwise `.astro/orso-content.json`.
use crate::settings::{flatten_content, ContentCollectionConfig, ContentNode, ProjectSettings};
use crate::{error::ApiError, fs};
use serde::{Deserialize, Serialize};
use serde_json::{json, Map, Value};
use sha2::{Digest, Sha256};
use std::collections::HashMap;
use std::path::{Path, PathBuf};
use std::sync::{LazyLock, Mutex};
use std::time::SystemTime;

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct ContentNavNode {
    pub name: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub label: Option<String>,
    #[serde(rename = "type")]
    pub node_type: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub children: Option<Vec<ContentNavNode>>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ContentCollection {
    pub name: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub label: Option<String>,
    #[serde(default)]
    pub loader: Value,
    pub kind: String,
    #[serde(default)]
    pub singleton: Option<String>,
    #[serde(default)]
    pub editable: bool,
    #[serde(default, rename = "supportedForEditing")]
    pub supported_for_editing: bool,
    #[serde(default)]
    pub reason: Option<String>,
    /// Hidden on purpose by `orso({ hide })`: never edited, and the app leaves it out
    /// without the warning an unsupported collection gets.
    #[serde(default)]
    pub hidden: bool,
    /// Manifest flag only; the `previewPath` function stays on the running preview.
    #[serde(default, rename = "hasPreviewPath")]
    pub has_preview_path: bool,
    #[serde(default)]
    pub fields: Value,
    /// List-view config from `orso.json` (or absent for manifest collections).
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub view: Option<Value>,
    /// Site-path template from `orso.json`; used to resolve Open preview without the Astro endpoint.
    #[serde(default, skip_serializing)]
    pub preview: Option<String>,
    /// True when this collection was defined in `orso.json` `content`.
    #[serde(default, skip_serializing)]
    pub from_settings: bool,
}
#[derive(Debug, Clone, Serialize)]
pub struct ContentEntrySummary {
    pub collection: String,
    pub id: String,
    pub path: String,
    pub kind: String,
    /// Projected field values for list `view` (dotted paths as keys).
    #[serde(default, skip_serializing_if = "Map::is_empty")]
    pub values: Map<String, Value>,
}
#[derive(Debug, Clone, Serialize)]
pub struct ContentEntry {
    pub collection: String,
    pub id: String,
    pub path: String,
    pub kind: String,
    pub source: String,
    pub fields: Value,
    pub body: String,
    pub branch: String,
    pub hash: String,
}
/// Written by the orso Astro integration during `astro dev` and `astro sync`.
const MANIFEST: &str = ".astro/orso-content.json";
#[derive(Deserialize)]
struct Manifest {
    version: u32,
    collections: Vec<ContentCollection>,
}
/// Collections from the site's manifest; empty when it is missing, unreadable or invalid.
async fn manifest(site: &Path, prefix: &str) -> Vec<ContentCollection> {
    let Ok(Some(text)) = fs::read_file(site, MANIFEST).await.map(|f| f.content) else {
        return vec![];
    };
    let Ok(manifest) = serde_json::from_str::<Manifest>(&text) else {
        return vec![];
    };
    if manifest.version != 1 {
        return vec![];
    }
    let mut collections = manifest.collections;
    // Bases are relative to the Astro root; make them repo-relative
    // so every caller keeps resolving against the project root.
    for c in &mut collections {
        if let Some(base) = c.loader.get("base").and_then(Value::as_str) {
            let base = format!("{prefix}{base}");
            if let Some(loader) = c.loader.as_object_mut() {
                loader.insert("base".into(), Value::String(base));
            }
        }
    }
    collections
}
pub(crate) fn supported(c: &ContentCollection) -> bool {
    let Some(base) = c.loader.get("base").and_then(Value::as_str) else {
        return false;
    };
    let Some(pattern) = c.loader.get("pattern").and_then(Value::as_str) else {
        return false;
    };
    let path = Path::new(base);
    !base.contains('\0')
        && !path.is_absolute()
        && !path
            .components()
            .any(|v| matches!(v, std::path::Component::ParentDir))
        && match (c.kind.as_str(), pattern) {
            ("json", p) => p == "*.json" || (!p.contains('*') && p.ends_with(".json")),
            ("markdown", p) => p == "*.md",
            ("mdx", p) => p == "*.mdx",
            ("yaml", p) => {
                p == "*.yml"
                    || p == "*.yaml"
                    || (!p.contains('*') && (p.ends_with(".yml") || p.ends_with(".yaml")))
            }
            _ => false,
        }
}

const KNOWN_FIELD_TYPES: &[&str] = &[
    "string", "boolean", "number", "date", "literal", "enum", "array", "object", "union",
    "reference", "image", "select", "text", "rich-text", "unsupported",
];

/// Flat `[{name,type,...}]` from `orso.json` → FieldDescriptor object tree for the editor.
pub(crate) fn fields_to_descriptor(
    fields: &Value,
    components: &Map<String, Value>,
) -> Result<Value, String> {
    fields_to_descriptor_inner(fields, components, &mut Vec::new())
}

fn fields_to_descriptor_inner(
    fields: &Value,
    components: &Map<String, Value>,
    stack: &mut Vec<String>,
) -> Result<Value, String> {
    let mut properties = Map::new();
    let Some(arr) = fields.as_array() else {
        return Ok(json!({ "type": "object", "required": true, "properties": {} }));
    };
    for field in arr {
        let Some(obj) = field.as_object() else {
            continue;
        };
        let Some(name) = obj.get("name").and_then(Value::as_str) else {
            continue;
        };
        if name == "body" {
            continue;
        }
        if obj.get("hidden").and_then(Value::as_bool) == Some(true) {
            continue;
        }
        let desc = field_authoring_to_descriptor_inner(obj, components, stack)?;
        properties.insert(name.into(), desc);
    }
    Ok(json!({ "type": "object", "required": true, "properties": Value::Object(properties) }))
}

fn field_authoring_to_descriptor_inner(
    obj: &Map<String, Value>,
    components: &Map<String, Value>,
    stack: &mut Vec<String>,
) -> Result<Value, String> {
    if let Some(comp) = obj.get("component").and_then(Value::as_str) {
        if stack.iter().any(|s| s == comp) {
            return Err(format!("component cycle involving {comp:?}"));
        }
        let def = components.get(comp).ok_or_else(|| {
            format!("unknown component {comp:?}")
        })?;
        let Some(def_obj) = def.as_object() else {
            return Err(format!("component {comp:?} must be an object"));
        };
        stack.push(comp.to_string());
        let mut desc = field_authoring_to_descriptor_inner(def_obj, components, stack)?;
        stack.pop();
        if let Some(label) = obj.get("label") {
            if let Some(m) = desc.as_object_mut() {
                m.insert("label".into(), label.clone());
            }
        }
        let required = obj.get("required").and_then(Value::as_bool).unwrap_or(true);
        if let Some(m) = desc.as_object_mut() {
            m.insert("required".into(), Value::Bool(required));
        }
        return Ok(desc);
    }

    let raw_type = obj.get("type").and_then(Value::as_str).unwrap_or("string");
    let required = obj.get("required").and_then(Value::as_bool).unwrap_or(true);

    if !KNOWN_FIELD_TYPES.contains(&raw_type) {
        // Keep the collection editable; the entry form shows this field read-only.
        return Ok(json!({
            "type": "unsupported",
            "required": false,
            "reason": format!("unknown field type {raw_type:?}")
        }));
    }

    let mapped = match raw_type {
        "select" => "enum",
        "text" | "rich-text" => "string",
        other => other,
    };

    let mut desc = Map::new();
    desc.insert("type".into(), Value::String(mapped.into()));
    desc.insert("required".into(), Value::Bool(required));
    if let Some(label) = obj.get("label") {
        desc.insert("label".into(), label.clone());
    }
    if let Some(values) = obj.get("values") {
        desc.insert("values".into(), values.clone());
    }
    if let Some(items) = obj.get("items") {
        if let Some(items_obj) = items.as_object() {
            desc.insert(
                "items".into(),
                field_authoring_to_descriptor_inner(items_obj, components, stack)?,
            );
        } else {
            desc.insert("items".into(), items.clone());
        }
    }
    if let Some(nested_fields) = obj.get("fields") {
        let nested = fields_to_descriptor_inner(nested_fields, components, stack)?;
        if let Some(props) = nested.get("properties") {
            desc.insert("properties".into(), props.clone());
        }
    } else if let Some(properties_nested) = obj.get("properties") {
        desc.insert("properties".into(), properties_nested.clone());
    }
    if let Some(collection) = obj.get("collection") {
        desc.insert("collection".into(), collection.clone());
    }
    Ok(Value::Object(desc))
}

fn default_pattern(kind: &str) -> &'static str {
    match kind {
        "mdx" => "*.mdx",
        "json" => "*.json",
        "yaml" => "*.yml",
        _ => "*.md",
    }
}

fn infer_kind(pattern_or_path: &str) -> String {
    if pattern_or_path.ends_with(".mdx") {
        "mdx".into()
    } else if pattern_or_path.ends_with(".json") {
        "json".into()
    } else if pattern_or_path.ends_with(".yml") || pattern_or_path.ends_with(".yaml") {
        "yaml".into()
    } else {
        "markdown".into()
    }
}

fn collection_from_config(
    cfg: &ContentCollectionConfig,
    prefix: &str,
    components: &Map<String, Value>,
) -> Result<ContentCollection, String> {
    let path = cfg.path.as_deref().unwrap_or("");
    let kind = cfg.kind.clone().unwrap_or_else(|| {
        if cfg.node_type == "file" {
            infer_kind(path)
        } else {
            infer_kind(cfg.pattern.as_deref().unwrap_or(""))
        }
    });
    let default_pattern = default_pattern(&kind).to_string();
    let (base_rel, pattern) = if cfg.node_type == "file" {
        let p = Path::new(path);
        let parent = p
            .parent()
            .map(|d| d.to_string_lossy().into_owned())
            .filter(|s| !s.is_empty())
            .unwrap_or_else(|| ".".into());
        let file = p
            .file_name()
            .and_then(|s| s.to_str())
            .unwrap_or(path)
            .to_string();
        (parent, file)
    } else {
        (
            path.trim_start_matches("./").to_string(),
            cfg.pattern.clone().unwrap_or(default_pattern),
        )
    };
    let base = format!("{prefix}{}", base_rel.trim_start_matches("./"));
    let fields = match &cfg.fields {
        Some(f) => fields_to_descriptor(f, components)?,
        None => json!({ "type": "object", "required": true, "properties": {} }),
    };
    let singleton = if cfg.node_type == "file" {
        Some(file_singleton_id(path, &cfg.name))
    } else {
        match cfg.singleton {
            Some(true) => Some(cfg.name.clone()),
            _ => None,
        }
    };
    let view = cfg
        .view
        .as_ref()
        .and_then(|v| serde_json::to_value(v).ok());
    let preview = cfg.preview.clone().filter(|s| !s.is_empty());
    Ok(ContentCollection {
        name: cfg.name.clone(),
        label: cfg.label.clone(),
        loader: json!({ "base": base, "pattern": pattern }),
        kind,
        singleton,
        editable: false,
        supported_for_editing: true,
        reason: None,
        hidden: false,
        has_preview_path: preview.is_some(),
        fields,
        view,
        preview,
        from_settings: true,
    })
}

fn file_singleton_id(path: &str, fallback: &str) -> String {
    Path::new(path)
        .file_stem()
        .and_then(|s| s.to_str())
        .filter(|s| !s.is_empty())
        .unwrap_or(fallback)
        .to_string()
}

fn collections_from_settings(
    settings: &ProjectSettings,
    prefix: &str,
) -> Result<Vec<ContentCollection>, String> {
    flatten_content(&settings.content)
        .into_iter()
        .map(|c: &ContentNode| collection_from_config(c, prefix, &settings.components))
        .collect()
}
fn required_unsupported(field: &Value) -> bool {
    if field.get("required").and_then(Value::as_bool) == Some(false) {
        return false;
    }
    field.get("type").and_then(Value::as_str) == Some("unsupported")
        || field
            .get("properties")
            .and_then(Value::as_object)
            .is_some_and(|p| p.values().any(required_unsupported))
        || field.get("items").is_some_and(required_unsupported)
        || field
            .get("variants")
            .and_then(Value::as_array)
            .is_some_and(|v| v.iter().any(required_unsupported))
}
/// Apply editability, keeping the manifest's read-only reason when it gives one.
fn finish(mut collections: Vec<ContentCollection>) -> Vec<ContentCollection> {
    for c in &mut collections {
        c.editable = !c.hidden
            && c.supported_for_editing
            && supported(c)
            && !c.fields.is_null()
            && !required_unsupported(&c.fields);
        c.reason = if c.editable {
            None
        } else {
            Some(c.reason.take().unwrap_or_else(|| {
                "Unsupported collection loader or schema; content is read-only".into()
            }))
        };
    }
    collections
}
/// Site prefix plus the manifest's mtime and length; the length catches rewrites within
/// the filesystem's mtime granularity.
type CatalogKey = (String, Option<(SystemTime, u64)>);
type CatalogCache = HashMap<PathBuf, (CatalogKey, (Vec<ContentCollection>, Vec<ContentNavNode>))>;
static CATALOG: LazyLock<Mutex<CatalogCache>> = LazyLock::new(Default::default);
/// Load project settings for the catalog. A present non-empty `content` that fails validation
/// surfaces as an error (never silently falls back to the Astro manifest).
fn settings_for_catalog(project_root: &Path) -> Result<crate::settings::ProjectSettings, ApiError> {
    use crate::settings::{self, SETTINGS_FILE};
    let path = project_root.join(SETTINGS_FILE);
    let text = match std::fs::read_to_string(&path) {
        Ok(text) => text,
        Err(e) if e.kind() == std::io::ErrorKind::NotFound => {
            return Ok(settings::ProjectSettings::defaults());
        }
        Err(e) => {
            return Err(ApiError::badreq(format!("{SETTINGS_FILE}: could not be read: {e}"))
                .with_reason("invalid_settings"));
        }
    };
    let raw: Value = match serde_json::from_str(&text) {
        Ok(v) => v,
        Err(e) => {
            return Err(ApiError::badreq(format!("{SETTINGS_FILE}: invalid JSON: {e}"))
                .with_reason("invalid_settings"));
        }
    };
    let Some(map) = raw.as_object() else {
        return Err(ApiError::badreq(format!("{SETTINGS_FILE}: must be a JSON object"))
            .with_reason("invalid_settings"));
    };
    let has_content = map
        .get("content")
        .and_then(Value::as_array)
        .is_some_and(|a| !a.is_empty());
    match settings::validate(project_root, map) {
        Ok(s) => Ok(s),
        Err(errors) if has_content || errors.contains_key("content") => Err(ApiError::badreq(
            settings::describe(&errors),
        )
        .with_reason("invalid_settings")),
        Err(_) => Ok(settings::ProjectSettings::defaults()),
    }
}

fn nav_from_settings(nodes: &[ContentNode]) -> Vec<ContentNavNode> {
    nodes
        .iter()
        .map(|n| {
            let children = if n.node_type == "group" {
                Some(nav_from_settings(n.content.as_deref().unwrap_or(&[])))
            } else {
                None
            };
            ContentNavNode {
                name: n.name.clone(),
                label: n.label.clone(),
                node_type: n.node_type.clone(),
                children,
            }
        })
        .collect()
}

fn nav_from_collections(collections: &[ContentCollection]) -> Vec<ContentNavNode> {
    collections
        .iter()
        .map(|c| ContentNavNode {
            name: c.name.clone(),
            label: c.label.clone(),
            node_type: if c.singleton.is_some() {
                "file".into()
            } else {
                "collection".into()
            },
            children: None,
        })
        .collect()
}

/// Collections plus sidebar nav. Prefer this over [`list_collections`] when the UI needs groups.
pub async fn list_catalog(
    project_root: &Path,
) -> Result<(Vec<ContentCollection>, Vec<ContentNavNode>), ApiError> {
    let settings = settings_for_catalog(project_root)?;
    let prefix = settings.site_prefix();
    let site = settings.site_dir(project_root);
    let from_settings = !settings.content.is_empty();
    let stamp_path = if from_settings {
        project_root.join(crate::settings::SETTINGS_FILE)
    } else {
        site.join(MANIFEST)
    };
    let stamp = std::fs::symlink_metadata(&stamp_path)
        .and_then(|m| Ok((m.modified()?, m.len())))
        .ok();
    let key = (format!("{prefix}:settings={from_settings}"), stamp);
    let cached = CATALOG
        .lock()
        .unwrap_or_else(|p| p.into_inner())
        .get(project_root)
        .filter(|(k, _)| *k == key)
        .map(|(_, (collections, nav))| (collections.clone(), nav.clone()));
    if let Some(pair) = cached {
        return Ok(pair);
    }
    let (collections, nav) = if from_settings {
        let built = collections_from_settings(&settings, &prefix).map_err(|message| {
            ApiError::badreq(format!("orso.json: {message}")).with_reason("invalid_settings")
        })?;
        let collections = finish(built);
        let nav = nav_from_settings(&settings.content);
        (collections, nav)
    } else {
        let collections = finish(manifest(&site, &prefix).await);
        let nav = nav_from_collections(&collections);
        (collections, nav)
    };
    CATALOG
        .lock()
        .unwrap_or_else(|p| p.into_inner())
        .insert(
            project_root.to_path_buf(),
            (key, (collections.clone(), nav.clone())),
        );
    Ok((collections, nav))
}

/// The catalog with field descriptors from `orso.json` `content` when non-empty, else the
/// Astro integration manifest. Cached per project until the settings/manifest stamp changes.
pub async fn list_collections(project_root: &Path) -> Result<Vec<ContentCollection>, ApiError> {
    Ok(list_catalog(project_root).await?.0)
}
pub(crate) async fn collection(root: &Path, name: &str) -> Result<ContentCollection, ApiError> {
    list_collections(root)
        .await?
        .into_iter()
        .find(|c| c.name == name)
        .ok_or_else(|| ApiError::enoent("no such content collection"))
}
/// Paths to project for list summaries from a collection's `view`.
fn view_paths(c: &ContentCollection) -> Vec<String> {
    let Some(view) = c.view.as_ref() else {
        return Vec::new();
    };
    let mut paths = Vec::new();
    if let Some(fields) = view.get("fields").and_then(Value::as_array) {
        for f in fields {
            if let Some(s) = f.as_str() {
                paths.push(s.to_string());
            }
        }
    }
    for key in ["primary", "sort", "search"] {
        match view.get(key) {
            Some(Value::String(s)) => paths.push(s.clone()),
            Some(Value::Array(items)) => {
                for item in items {
                    if let Some(s) = item.as_str() {
                        paths.push(s.to_string());
                    }
                }
            }
            _ => {}
        }
    }
    if let Some(default) = view.get("default") {
        if let Some(s) = default.get("sort").and_then(Value::as_str) {
            paths.push(s.to_string());
        }
        if let Some(s) = default.get("search").and_then(Value::as_str) {
            paths.push(s.to_string());
        }
    }
    paths.sort();
    paths.dedup();
    paths
}

pub(crate) fn project_values(fields: &Value, paths: &[String]) -> Map<String, Value> {
    let mut out = Map::new();
    for path in paths {
        if let Some(v) = lookup_path(fields, path) {
            out.insert(path.clone(), v);
        }
    }
    out
}

fn lookup_path(root: &Value, path: &str) -> Option<Value> {
    let mut cur = root;
    for part in path.split('.') {
        cur = cur.as_object()?.get(part)?;
    }
    Some(cur.clone())
}

type EntryCacheKey = (String, Option<(SystemTime, u64)>);
type EntryCache = HashMap<PathBuf, (EntryCacheKey, Map<String, Value>)>;
static ENTRY_VALUES: LazyLock<Mutex<EntryCache>> = LazyLock::new(Default::default);

/// Drop cached list projections for `rel` (repo-relative) or the whole project when `rel` is None.
pub fn invalidate_entry_values(project_root: &Path, rel: Option<&str>) {
    let mut cache = ENTRY_VALUES.lock().unwrap_or_else(|p| p.into_inner());
    if let Some(rel) = rel {
        cache.remove(&project_root.join(rel));
    } else {
        cache.retain(|k, _| !k.starts_with(project_root));
    }
}

fn cached_values(
    project_root: &Path,
    rel: &str,
    kind: &str,
    paths: &[String],
) -> Map<String, Value> {
    if paths.is_empty() {
        return Map::new();
    }
    let abs = project_root.join(rel);
    let stamp = std::fs::symlink_metadata(&abs)
        .and_then(|m| Ok((m.modified()?, m.len())))
        .ok();
    let key = (kind.to_string(), stamp);
    {
        let cache = ENTRY_VALUES.lock().unwrap_or_else(|p| p.into_inner());
        if let Some((k, values)) = cache.get(&abs) {
            if *k == key {
                return values.clone();
            }
        }
    }
    let Ok(bytes) = std::fs::read(&abs) else {
        return Map::new();
    };
    let Ok(source) = String::from_utf8(bytes) else {
        return Map::new();
    };
    let entry = build_entry(
        String::new(),
        String::new(),
        rel.to_string(),
        kind,
        source,
        String::new(),
    );
    // Invalid / empty parse → empty values (still list the row).
    let values = if entry.fields.is_null()
        || (kind == "json" && entry.fields.as_object().is_none())
        || (kind == "yaml" && entry.fields.as_object().is_none())
    {
        Map::new()
    } else {
        project_values(&entry.fields, paths)
    };
    ENTRY_VALUES
        .lock()
        .unwrap_or_else(|p| p.into_inner())
        .insert(abs, (key, values.clone()));
    values
}

pub(crate) async fn entries(
    root: &Path,
    c: &ContentCollection,
) -> Result<Vec<ContentEntrySummary>, ApiError> {
    if !supported(c) {
        return Ok(vec![]);
    }
    let base = c.loader["base"].as_str().unwrap();
    let pattern = c.loader["pattern"].as_str().unwrap();
    let paths = view_paths(c);
    let tree = match fs::tree(root, base).await {
        Ok(v) => v,
        Err(e) if e.code == crate::error::ErrorCode::Enoent => return Ok(vec![]),
        Err(e) => return Err(e),
    };
    Ok(tree
        .into_iter()
        .filter(|e| {
            e.kind == fs::EntryKind::File
                && if let Some(suffix) = pattern.strip_prefix('*') {
                    e.name.ends_with(suffix)
                } else {
                    e.name == pattern
                }
        })
        .map(|e| {
            let values = cached_values(root, &e.path, &c.kind, &paths);
            ContentEntrySummary {
                collection: c.name.clone(),
                id: Path::new(&e.name)
                    .file_stem()
                    .unwrap()
                    .to_string_lossy()
                    .into_owned(),
                path: e.path,
                kind: c.kind.clone(),
                values,
            }
        })
        .collect())
}
pub async fn list_entries(root: &Path, name: &str) -> Result<Vec<ContentEntrySummary>, ApiError> {
    entries(root, &collection(root, name).await?).await
}
pub async fn read_entry(
    project_root: &Path,
    collection_name: &str,
    id: &str,
) -> Result<ContentEntry, ApiError> {
    let c = collection(project_root, collection_name).await?;
    let e = entries(project_root, &c)
        .await?
        .into_iter()
        .find(|e| e.id == id)
        .ok_or_else(|| ApiError::enoent("no such content entry"))?;
    let source = fs::read_file(project_root, &e.path)
        .await?
        .content
        .ok_or_else(|| ApiError::badreq("content entry is not UTF-8"))?;
    let branch = current_branch(project_root).await?;
    Ok(build_entry(
        e.collection,
        e.id,
        e.path,
        &c.kind,
        source,
        branch,
    ))
}
/// The checked-out branch name (empty when detached).
pub(crate) async fn current_branch(project_root: &Path) -> Result<String, ApiError> {
    let output = tokio::process::Command::new("git")
        .args(["branch", "--show-current"])
        .current_dir(project_root)
        .output()
        .await?;
    Ok(String::from_utf8_lossy(&output.stdout).trim().to_string())
}
pub(crate) fn hash(source: &str) -> String {
    format!("{:x}", Sha256::digest(source.as_bytes()))
}
pub(crate) fn build_entry(
    collection: String,
    id: String,
    path: String,
    kind: &str,
    source: String,
    branch: String,
) -> ContentEntry {
    let (fields, body) = match kind {
        "json" => (
            serde_json::from_str(&source).unwrap_or(Value::Null),
            String::new(),
        ),
        "yaml" => (
            serde_yaml::from_str(&source).unwrap_or(Value::Null),
            String::new(),
        ),
        _ => parse_frontmatter(&source),
    };
    ContentEntry {
        collection,
        id,
        path,
        kind: kind.to_string(),
        hash: hash(&source),
        source,
        fields,
        body,
        branch,
    }
}
fn parse_frontmatter(source: &str) -> (Value, String) {
    let mut offset = 0;
    let mut lines = source.split_inclusive('\n');
    let Some(first) = lines.next() else {
        return (Value::Null, source.into());
    };
    if first.trim_end() != "---" {
        return (Value::Null, source.into());
    }
    offset += first.len();
    let start = offset;
    for line in lines {
        if line.trim_end() == "---" {
            return (
                serde_yaml::from_str::<Value>(&source[start..offset]).unwrap_or(Value::Null),
                source[offset + line.len()..].into(),
            );
        }
        offset += line.len();
    }
    (Value::Null, source.into())
}

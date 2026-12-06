//! Content-related project settings (`content`, `components`, `contentMerge`, `i18n`, `media`).
//!
//! Owned by the content module per docs/conventions/architecture.md. `settings` still
//! loads and saves the file; this module parses and validates its content section.
//! Per-node `commit` uses [`crate::settings::CommitSettings`].

use crate::settings::FieldErrors;
use serde::{Deserialize, Serialize};
use serde_json::{Map, Value};
use std::collections::BTreeMap;

#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct ContentViewDefault {
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub sort: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub order: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub search: Option<String>,
}

#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct ContentView {
    /// List columns; a tree layout may leave them out.
    #[serde(default)]
    pub fields: Vec<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub primary: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub sort: Option<Vec<String>>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub search: Option<Vec<String>>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub default: Option<ContentViewDefault>,
    /// `list` (the default) or `tree`.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub layout: Option<String>,
    /// Tree layout: the file standing for its folder, as a name or `{ filename, hideDirs }`.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub node: Option<Value>,
    /// Tree layout: folders before entries.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub folders_first: Option<bool>,
}

fn default_collection_type() -> String {
    "collection".into()
}

/// One entry in the settings `content` tree: a collection, a single file, or a group that nests
/// other entries under a sidebar heading.
#[derive(Debug, Clone, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct ContentNode {
    pub name: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub label: Option<String>,
    /// `collection` | `file` | `group`. Omitted → `collection`.
    #[serde(
        rename = "type",
        default = "default_collection_type",
        skip_serializing_if = "is_default_collection_type"
    )]
    pub node_type: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub path: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub pattern: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub kind: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub singleton: Option<bool>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub fields: Option<Value>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub view: Option<ContentView>,
    /// Site-path template for Open preview (e.g. `/help/{slug}/`).
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub preview: Option<String>,
    /// Template string, or `{ template, field }`.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub filename: Option<Value>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub exclude: Option<Vec<String>>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub subfolders: Option<bool>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub format: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub delimiters: Option<Value>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub list: Option<bool>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub operations: Option<ContentOperations>,
    /// Translations: `{scheme: files|fields, …}` (see `crate::content::i18n`).
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub i18n: Option<Value>,
    /// Hugeicons name in PascalCase (`News01`), as Pages CMS writes it. Passed through as is: the
    /// app shows the default icon for a name Hugeicons does not have.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub icon: Option<String>,
    /// New-entry options; `label` is the create button's text.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub create: Option<ContentCreate>,
    /// Per-node commit templates / allowCustomMessage (overrides `settings.commit`).
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub commit: Option<crate::settings::CommitSettings>,
    /// A group's entries, as Pages CMS spells it.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub items: Option<Vec<ContentNode>>,
    /// A group's entries, as orso spelled it first. A group sets `items` or `content`, never both,
    /// and keeps the one it was written with.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub content: Option<Vec<ContentNode>>,
}

impl ContentNode {
    pub fn is_group(&self) -> bool {
        self.node_type == "group"
    }

    /// A group's entries, from `items` or `content`; empty for a collection or file.
    pub fn children(&self) -> &[ContentNode] {
        self.items
            .as_deref()
            .or(self.content.as_deref())
            .unwrap_or(&[])
    }
}

/// Per-entry create / rename / delete switches. Missing keys use the type's default.
#[derive(Debug, Clone, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct ContentOperations {
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub create: Option<bool>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub rename: Option<bool>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub delete: Option<bool>,
}

/// A collection's `create` options.
#[derive(Debug, Clone, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct ContentCreate {
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub label: Option<String>,
}

fn is_default_collection_type(t: &str) -> bool {
    t == "collection"
}

/// Back-compat alias for collection/file-shaped nodes.
pub type ContentCollectionConfig = ContentNode;

/// Editable entries (collections and files), depth-first in the order the file gives. Groups are
/// sidebar headings only, so they are left out and their entries take their place.
pub fn flatten_content(nodes: &[ContentNode]) -> Vec<&ContentNode> {
    let mut out = Vec::new();
    for node in nodes {
        if node.is_group() {
            out.extend(flatten_content(node.children()));
        } else {
            out.push(node);
        }
    }
    out
}

/// One media library (`media` in `orso.yml`, as in Pages CMS): uploads are written to `input`,
/// a folder relative to the repository root (even when `root` is set), and entries store
/// `output` + `/` + the file name. `media: uploads` is short for one library named `default`
/// with `{ input: uploads, output: /uploads }`.
#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct MediaConfig {
    /// Unique id referenced by a field's `options.media`. `"default"` for the single-object form.
    pub name: String,
    /// Name shown in the sidebar; omitted when unset.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub label: Option<String>,
    /// Repository-relative folder, without leading or trailing slashes.
    pub input: String,
    /// Public path or URL prefix, without a trailing slash (`""` for the site root).
    pub output: String,
    /// Allowed type categories (`image`, `document`, …). Ignored when `extensions` is set.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub categories: Vec<String>,
    /// Allowed extensions; when set, overrides `categories`.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub extensions: Option<Vec<String>>,
    /// How uploaded files are named. Default keeps the original name.
    #[serde(default, skip_serializing_if = "media_rename_is_keep")]
    pub rename: crate::content::file_types::MediaRename,
}

fn media_rename_is_keep(r: &crate::content::file_types::MediaRename) -> bool {
    *r == crate::content::file_types::MediaRename::Keep
}

impl MediaConfig {
    /// Extensions this library accepts (explicit list, categories, or images by default).
    pub fn allowed_extensions(&self) -> Result<Vec<String>, String> {
        crate::content::file_types::allowed_extensions(&self.categories, self.extensions.as_deref())
    }
}

pub(crate) fn media_of(
    raw: &Map<String, Value>,
    errors: &mut FieldErrors,
) -> Option<Vec<MediaConfig>> {
    match raw.get("media")? {
        Value::String(input) => Some(vec![media_library_from_parts(
            "default",
            None,
            input,
            None,
            &[],
            None,
            crate::content::file_types::MediaRename::Keep,
            "media",
            errors,
        )?]),
        Value::Object(obj) => Some(vec![parse_media_object(obj, "default", "media", errors)?]),
        Value::Array(items) if items.is_empty() => {
            errors.insert("media".into(), "list at least one media library".into());
            None
        }
        Value::Array(items) => {
            let mut libraries = Vec::with_capacity(items.len());
            let mut names = std::collections::HashSet::new();
            for (i, item) in items.iter().enumerate() {
                let path = format!("media[{i}]");
                let Some(obj) = item.as_object() else {
                    errors.insert(path, "each media library must be an object".into());
                    continue;
                };
                let Some(name) = obj.get("name").and_then(Value::as_str).map(str::trim) else {
                    errors.insert(path, "needs a unique name".into());
                    continue;
                };
                if name.is_empty()
                    || !name
                        .chars()
                        .all(|c| c.is_ascii_alphanumeric() || c == '_' || c == '-')
                {
                    errors.insert(
                        path,
                        "name must be letters, numbers, dashes or underscores".into(),
                    );
                    continue;
                }
                if !names.insert(name.to_string()) {
                    errors.insert(path, format!("duplicate media library name {name:?}"));
                    continue;
                }
                if let Some(lib) = parse_media_object(obj, name, &path, errors) {
                    libraries.push(lib);
                }
            }
            if libraries.is_empty() {
                None
            } else {
                Some(libraries)
            }
        }
        _ => {
            errors.insert(
                "media".into(),
                "must be a folder name, { input, output }, or a list of named libraries".into(),
            );
            None
        }
    }
}

fn parse_media_object(
    obj: &Map<String, Value>,
    default_name: &str,
    path: &str,
    errors: &mut FieldErrors,
) -> Option<MediaConfig> {
    let name = obj
        .get("name")
        .and_then(Value::as_str)
        .map(str::trim)
        .filter(|s| !s.is_empty())
        .unwrap_or(default_name);
    let label = obj
        .get("label")
        .and_then(Value::as_str)
        .map(|s| s.to_string());
    let input = obj.get("input").and_then(Value::as_str);
    let output = obj.get("output").and_then(Value::as_str);
    let (Some(input), Some(output)) = (input, output) else {
        errors.insert(
            path.into(),
            "needs input (a folder) and output (its public path), both strings".into(),
        );
        return None;
    };
    let categories = match obj.get("categories") {
        None => Vec::new(),
        Some(Value::Array(items)) => items
            .iter()
            .filter_map(|v| v.as_str().map(|s| s.to_string()))
            .collect(),
        Some(_) => {
            errors.insert(
                format!("{path}.categories"),
                "must be a list of strings".into(),
            );
            return None;
        }
    };
    if let Err(msg) = crate::content::file_types::extensions_for_categories(&categories) {
        if !categories.is_empty() {
            errors.insert(format!("{path}.categories"), msg);
            return None;
        }
    }
    let extensions = match obj.get("extensions") {
        None => None,
        Some(Value::Array(items)) => {
            let exts: Vec<String> = items
                .iter()
                .filter_map(|v| {
                    v.as_str()
                        .map(|s| s.trim_start_matches('.').to_ascii_lowercase())
                })
                .filter(|s| !s.is_empty())
                .collect();
            Some(exts)
        }
        Some(_) => {
            errors.insert(
                format!("{path}.extensions"),
                "must be a list of strings".into(),
            );
            return None;
        }
    };
    let rename = match obj.get("rename") {
        None => crate::content::file_types::MediaRename::Keep,
        Some(v) => match crate::content::file_types::MediaRename::from_value(v) {
            Ok(r) => r,
            Err(msg) => {
                errors.insert(format!("{path}.rename"), msg);
                return None;
            }
        },
    };
    media_library_from_parts(
        name,
        label,
        input,
        Some(output),
        &categories,
        extensions,
        rename,
        path,
        errors,
    )
}

fn normalize_media_input(input: &str, path: &str, errors: &mut FieldErrors) -> Option<String> {
    let input = input.trim_matches('/');
    if input.is_empty()
        || input.contains(['\\', '\0'])
        || input
            .split('/')
            .any(|part| matches!(part, "" | "." | "..") || part.eq_ignore_ascii_case(".git"))
    {
        errors.insert(
            path.into(),
            "input must be a folder inside the repository, like public/uploads".into(),
        );
        return None;
    }
    Some(input.to_string())
}

#[allow(clippy::too_many_arguments)] // parser packs every library field into MediaConfig once
fn media_library_from_parts(
    name: &str,
    label: Option<String>,
    input: &str,
    output: Option<&str>,
    categories: &[String],
    extensions: Option<Vec<String>>,
    rename: crate::content::file_types::MediaRename,
    path: &str,
    errors: &mut FieldErrors,
) -> Option<MediaConfig> {
    let input = normalize_media_input(input, path, errors)?;
    let output = match output {
        Some(output) => output.trim_end_matches('/').to_string(),
        None => format!("/{input}"),
    };
    Some(MediaConfig {
        name: name.to_string(),
        label,
        input,
        output,
        categories: categories.to_vec(),
        extensions,
        rename,
    })
}

pub fn content_merge_default() -> bool {
    true
}

/// Parsed content-owned keys from a settings document.
pub struct ContentSection {
    pub content: Vec<ContentNode>,
    pub components: Map<String, Value>,
    pub content_merge: bool,
    pub i18n: Option<crate::content::i18n::RootI18n>,
    pub media: Option<Vec<MediaConfig>>,
}

/// Parse the content-owned keys of a settings document into typed values.
pub fn parse_section(raw: &Map<String, Value>, errors: &mut FieldErrors) -> ContentSection {
    let components = components_of(raw, errors);
    let content = content_of(raw, &components, errors);
    let content_merge = content_merge_of(raw, errors);
    let i18n = i18n_of(raw, &content, errors);
    let media = media_of(raw, errors);
    ContentSection {
        content,
        components,
        content_merge,
        i18n,
        media,
    }
}

pub(crate) fn i18n_of(
    raw: &Map<String, Value>,
    content: &[ContentNode],
    errors: &mut FieldErrors,
) -> Option<crate::content::i18n::RootI18n> {
    use crate::content::i18n;
    let root = match raw.get("i18n") {
        None => None,
        Some(value) => match i18n::root_config(value) {
            Ok(root) => Some(root),
            Err(message) => {
                errors.insert("i18n".into(), message);
                return None;
            }
        },
    };
    for node in flatten_content(content) {
        if let Some(value) = &node.i18n {
            // Keep the first problem under `content`, which may be from `content_of`.
            if node.node_type == "file" {
                errors.entry("content".into()).or_insert_with(|| {
                    format!("{:?}: i18n is only supported on collections", node.name)
                });
            } else if let Err(message) = i18n::collection_config(root.as_ref(), value) {
                errors
                    .entry("content".into())
                    .or_insert_with(|| format!("{:?} {message}", node.name));
            }
        }
    }
    root
}

pub(crate) fn content_merge_of(raw: &Map<String, Value>, errors: &mut FieldErrors) -> bool {
    let direct = raw.get("contentMerge");
    let nested = raw
        .get("settings")
        .and_then(Value::as_object)
        .and_then(|s| s.get("content"))
        .and_then(Value::as_object)
        .and_then(|c| c.get("merge"));
    match (direct, nested) {
        (None, None) => true,
        (Some(Value::Bool(value)), None) | (None, Some(Value::Bool(value))) => *value,
        (Some(Value::Bool(a)), Some(Value::Bool(b))) if a == b => *a,
        (Some(Value::Bool(_)), Some(Value::Bool(_))) => {
            errors.insert(
                "contentMerge".into(),
                "contentMerge and settings.content.merge disagree".into(),
            );
            true
        }
        _ => {
            errors.insert(
                "contentMerge".into(),
                "must be a boolean (or settings.content.merge)".into(),
            );
            true
        }
    }
}

pub(crate) const CONTENT_KINDS: &[&str] = &[
    "markdown", "mdx", "json", "yaml", "toml", "datagrid", "code", "raw",
];
pub(crate) const CONTENT_NODE_TYPES: &[&str] = &["collection", "file", "group"];
/// The keys a group lists its entries under: Pages CMS's `items`, or orso's `content`.
const GROUP_KEYS: [&str; 2] = ["items", "content"];
/// Keys that describe a collection's or file's entries; a group, which has none, must not set them.
/// Kept in step with `contentNodeSchema` (web) and `schemas/orso.schema.json`.
pub(crate) const COLLECTION_ONLY_KEYS: [&str; 15] = [
    "kind",
    "pattern",
    "format",
    "delimiters",
    "subfolders",
    "exclude",
    "filename",
    "list",
    "operations",
    "preview",
    "singleton",
    "view",
    "create",
    "i18n",
    "commit",
];

pub(crate) fn components_of(
    raw: &Map<String, Value>,
    errors: &mut FieldErrors,
) -> Map<String, Value> {
    let Some(value) = raw.get("components") else {
        return Map::new();
    };
    let Some(obj) = value.as_object() else {
        errors.insert(
            "components".into(),
            "must be an object of field definitions".into(),
        );
        return Map::new();
    };
    for (name, def) in obj {
        if !def.is_object() {
            errors.insert(
                "components".into(),
                format!("{name:?} must be an object field definition"),
            );
            return Map::new();
        }
    }
    obj.clone()
}

/// Parse and validate `content` from raw `orso.json`. On error, inserts `"content"` into `errors`
/// and returns an empty vec (caller must check `errors`).
pub(crate) fn content_of(
    raw: &Map<String, Value>,
    components: &Map<String, Value>,
    errors: &mut FieldErrors,
) -> Vec<ContentNode> {
    let Some(value) = raw.get("content") else {
        return Vec::new();
    };
    let Some(items) = value.as_array() else {
        errors.insert("content".into(), "must be an array of collections".into());
        return Vec::new();
    };
    if items.is_empty() {
        return Vec::new();
    }
    let mut names = BTreeMap::<String, ()>::new();
    parse_content_nodes(items, &mut names, components, errors)
}

fn parse_content_nodes(
    items: &[Value],
    names: &mut BTreeMap<String, ()>,
    components: &Map<String, Value>,
    errors: &mut FieldErrors,
) -> Vec<ContentNode> {
    let mut out = Vec::with_capacity(items.len());
    for (i, item) in items.iter().enumerate() {
        let Some(obj) = item.as_object() else {
            errors.insert("content".into(), format!("entry {i} must be an object"));
            return Vec::new();
        };
        let name = match obj.get("name").and_then(Value::as_str) {
            Some(s) if !s.is_empty() => s.to_string(),
            _ => {
                errors.insert("content".into(), format!("entry {i} needs a name"));
                return Vec::new();
            }
        };
        if names.insert(name.clone(), ()).is_some() {
            errors.insert("content".into(), format!("duplicate name {name:?}"));
            return Vec::new();
        }
        let node_type = obj
            .get("type")
            .and_then(Value::as_str)
            .unwrap_or("collection");
        if !CONTENT_NODE_TYPES.contains(&node_type) {
            errors.insert(
                "content".into(),
                format!(
                    "{name:?} type must be one of {}",
                    CONTENT_NODE_TYPES.join(", ")
                ),
            );
            return Vec::new();
        }
        let has_path = obj
            .get("path")
            .and_then(Value::as_str)
            .filter(|s| !s.is_empty())
            .is_some();
        if node_type == "group" {
            match parse_group(&name, obj, names, components, errors) {
                Some(group) => out.push(group),
                None => return Vec::new(),
            }
            continue;
        }
        if GROUP_KEYS.iter().any(|key| obj.contains_key(*key)) {
            errors.insert(
                "content".into(),
                format!("{name:?} only a group can nest entries; set type: group"),
            );
            return Vec::new();
        }
        if !has_path {
            errors.insert("content".into(), format!("{name:?} needs a path"));
            return Vec::new();
        }
        let kind = obj.get("kind").and_then(Value::as_str);
        if let Some(kind) = kind {
            if !CONTENT_KINDS.contains(&kind) {
                errors.insert(
                    "content".into(),
                    format!("{name:?} kind must be one of {}", CONTENT_KINDS.join(", ")),
                );
                return Vec::new();
            }
        }
        if let Err(message) = node_extras(&name, node_type, obj, kind) {
            errors.insert("content".into(), message);
            return Vec::new();
        }
        if let Some(fields) = obj.get("fields") {
            if let Err(msg) = validate_fields_array(&name, fields, components, &mut Vec::new()) {
                errors.insert("content".into(), msg);
                return Vec::new();
            }
            if let Err(msg) = crate::content::shape::check_localized_fields(fields) {
                errors.insert("content".into(), format!("{name:?}: {msg}"));
                return Vec::new();
            }
            if crate::content::shape::fields_mark_localized(fields) {
                let scheme = obj
                    .get("i18n")
                    .and_then(Value::as_object)
                    .and_then(|i| i.get("scheme"))
                    .and_then(Value::as_str);
                if scheme != Some("fields") {
                    errors.insert(
                        "content".into(),
                        format!(
                            "{name:?}: localized fields need i18n.scheme: fields (one file per entry)"
                        ),
                    );
                    return Vec::new();
                }
            }
        }
        if let Some(commit) = obj.get("commit") {
            if let Err(msg) = crate::settings::parse_commit_settings(commit) {
                errors.insert("content".into(), format!("{name:?} commit: {msg}"));
                return Vec::new();
            }
        }
        match serde_json::from_value::<ContentNode>(Value::Object(obj.clone())) {
            Ok(cfg) => out.push(cfg),
            Err(e) => {
                errors.insert("content".into(), format!("{name:?}: {e}"));
                return Vec::new();
            }
        }
    }
    out
}

/// A group: a sidebar heading with no path or fields, nesting entries under `items` or `content`.
/// Its entries share `names` with the rest of the tree. `None` once an error is recorded.
fn parse_group(
    name: &str,
    obj: &Map<String, Value>,
    names: &mut BTreeMap<String, ()>,
    components: &Map<String, Value>,
    errors: &mut FieldErrors,
) -> Option<ContentNode> {
    fn fail(errors: &mut FieldErrors, message: String) -> Option<ContentNode> {
        errors.insert("content".into(), message);
        None
    }
    // Present at all, even empty or null: the schemas reject the key, so the daemon does too.
    if obj.contains_key("path") {
        return fail(errors, format!("{name:?} group must not have a path"));
    }
    if obj.contains_key("fields") {
        return fail(errors, format!("{name:?} group must not have fields"));
    }
    if let Some(key) = COLLECTION_ONLY_KEYS
        .iter()
        .find(|key| obj.contains_key(**key))
    {
        return fail(
            errors,
            format!("{name:?} group must not have {key}: a group is only a sidebar heading"),
        );
    }
    if let Err(message) = node_display(name, obj) {
        return fail(errors, message);
    }
    let present: Vec<&str> = GROUP_KEYS
        .into_iter()
        .filter(|key| obj.contains_key(*key))
        .collect();
    if present.len() > 1 {
        return fail(
            errors,
            format!("{name:?} group lists its entries under items or content, not both"),
        );
    }
    let children = match present.first().map(|key| (*key, &obj[*key])) {
        None => Vec::new(),
        Some((_, Value::Array(items))) => {
            let children = parse_content_nodes(items, names, components, errors);
            if errors.contains_key("content") {
                return None;
            }
            children
        }
        Some((key, _)) => return fail(errors, format!("{name:?} group {key} must be a list")),
    };
    let mut head = obj.clone();
    for key in GROUP_KEYS {
        head.remove(key);
    }
    match serde_json::from_value::<ContentNode>(Value::Object(head)) {
        Ok(mut group) => {
            if present.first() == Some(&"content") {
                group.content = Some(children);
            } else {
                group.items = Some(children);
            }
            Some(group)
        }
        Err(e) => fail(errors, format!("{name:?}: {e}")),
    }
}

/// `icon` and `create`, which every entry (groups included) may set.
fn node_display(name: &str, obj: &Map<String, Value>) -> Result<(), String> {
    match obj.get("icon") {
        None => {}
        Some(Value::String(icon)) if !icon.is_empty() => {}
        Some(_) => return Err(format!("{name:?} icon must be a Hugeicons name")),
    }
    match obj.get("create") {
        None => {}
        Some(Value::Object(create)) => match create.get("label") {
            None => {}
            Some(Value::String(label)) if !label.is_empty() => {}
            Some(_) => return Err(format!("{name:?} create.label must be text")),
        },
        Some(_) => return Err(format!("{name:?} create must be an object")),
    }
    Ok(())
}

fn node_extras(
    name: &str,
    node_type: &str,
    obj: &Map<String, Value>,
    kind: Option<&str>,
) -> Result<(), String> {
    let subfolders = match obj.get("subfolders") {
        // A tree layout lists nested entries unless told not to.
        None => {
            obj.get("view")
                .and_then(|v| v.get("layout"))
                .and_then(Value::as_str)
                == Some("tree")
        }
        Some(Value::Bool(value)) => *value,
        Some(_) => return Err(format!("{name:?} subfolders must be a boolean")),
    };
    let format = match obj.get("format") {
        None => None,
        Some(Value::String(value)) => Some(value.as_str()),
        Some(_) => return Err(format!("{name:?} format must be a string")),
    };
    let effective = if let Some(format) = format {
        Some(
            crate::content::shape::kind_for_format(format, kind)
                .map_err(|message| format!("{name:?} {message}"))?,
        )
    } else {
        kind.map(str::to_string)
    };
    if let Some(pattern) = obj.get("pattern").and_then(Value::as_str) {
        let kind = effective
            .clone()
            .unwrap_or_else(|| crate::content::shape::infer_kind(pattern));
        if !crate::content::shape::pattern_ok(&kind, pattern, subfolders) {
            return Err(format!(
                "{name:?} pattern {pattern:?} is not supported for kind {kind:?}"
            ));
        }
    }
    if let Some(filename) = obj.get("filename") {
        crate::content::shape::filename_spec(filename)
            .map_err(|message| format!("{name:?} {message}"))?;
    }
    match obj.get("exclude") {
        None => {}
        Some(Value::Array(items))
            if items.iter().all(|item| {
                item.as_str()
                    .is_some_and(|s| !s.is_empty() && !s.contains('\0') && !s.contains(".."))
            }) => {}
        Some(_) => return Err(format!("{name:?} exclude must be a list of file names")),
    }
    crate::content::shape::delimiters_of(obj.get("delimiters"))
        .map_err(|message| format!("{name:?} {message}"))?;
    let list = match obj.get("list") {
        None => false,
        Some(Value::Bool(value)) => *value,
        Some(_) => return Err(format!("{name:?} list must be a boolean")),
    };
    if list || format == Some("datagrid") {
        let kind = effective.as_deref().unwrap_or(kind.unwrap_or(""));
        if !crate::content::shape::list_format_ok(kind, format) {
            return Err(format!(
                "{name:?} list is only supported for JSON, YAML, and datagrid files"
            ));
        }
    }
    match obj.get("operations") {
        None => {}
        Some(Value::Object(ops)) => {
            for key in ["create", "rename", "delete"] {
                if let Some(value) = ops.get(key) {
                    if !value.is_boolean() {
                        return Err(format!("{name:?} operations.{key} must be a boolean"));
                    }
                }
            }
        }
        Some(_) => return Err(format!("{name:?} operations must be an object")),
    }
    match obj.get("preview") {
        None => {}
        Some(Value::String(value))
            if !value.is_empty() && !value.contains('\n') && !value.contains("..") => {}
        Some(_) => return Err(format!("{name:?} preview must be a site path template")),
    }
    if let Some(view) = obj.get("view") {
        view_layout(view).map_err(|message| format!("{name:?} {message}"))?;
    }
    let _ = node_type;
    node_display(name, obj)
}

/// The tree-layout keys of a `view`: `layout`, `node` and `foldersFirst`.
fn view_layout(view: &Value) -> Result<(), String> {
    match view.get("layout") {
        None => {}
        Some(Value::String(layout)) if layout == "list" || layout == "tree" => {}
        Some(_) => return Err("view.layout must be list or tree".into()),
    }
    let plain_file = |name: &str| {
        !name.is_empty() && !name.contains(['/', '\\', '\0']) && name != "." && name != ".."
    };
    match view.get("node") {
        None => {}
        Some(Value::String(file)) if plain_file(file) => {}
        Some(Value::Object(node)) => {
            match node.get("filename") {
                Some(Value::String(file)) if plain_file(file) => {}
                _ => return Err("view.node.filename must be a file name such as index.md".into()),
            }
            match node.get("hideDirs") {
                None => {}
                Some(Value::String(hide))
                    if ["nodes", "others", "all"].contains(&hide.as_str()) => {}
                Some(_) => return Err("view.node.hideDirs must be nodes, others or all".into()),
            }
        }
        Some(_) => {
            return Err(
                "view.node must be a file name such as index.md, or { filename, hideDirs }".into(),
            )
        }
    }
    match view.get("foldersFirst") {
        None | Some(Value::Bool(_)) => Ok(()),
        Some(_) => Err("view.foldersFirst must be true or false".into()),
    }
}

/// `list: true | {min, max, default, collapsible}`, `min`/`max`/`collapsible` on an array, and
/// `options: {values, multiple, …}`: the shapes the editor reads (see `content::catalog`).
fn list_and_options_ok(f: &Map<String, Value>) -> Result<(), String> {
    let limits = match f.get("list") {
        None | Some(Value::Bool(_)) => {
            (f.get("type").and_then(Value::as_str) == Some("array")).then_some(f)
        }
        Some(Value::Object(list)) => Some(list),
        Some(_) => return Err("list must be true, false or an object".into()),
    };
    if let Some(limits) = limits {
        let count = |key: &str| match limits.get(key) {
            None => Ok(None),
            Some(v) => v
                .as_u64()
                .map(Some)
                .ok_or_else(|| format!("{key} must be a whole number, 0 or more")),
        };
        if let (Some(min), Some(max)) = (count("min")?, count("max")?) {
            if min > max {
                return Err("min must not be more than max".into());
            }
        }
        match limits.get("collapsible") {
            None | Some(Value::Bool(_)) => {}
            Some(Value::Object(c)) => {
                if c.get("collapsed").is_some_and(|v| !v.is_boolean()) {
                    return Err("collapsible.collapsed must be a boolean".into());
                }
                if c.get("summary").is_some_and(|v| !v.is_string()) {
                    return Err("collapsible.summary must be a string".into());
                }
            }
            Some(_) => return Err("collapsible must be a boolean or an object".into()),
        }
    }
    let options = match f.get("options") {
        None => None,
        Some(Value::Object(options)) => Some(options),
        Some(_) => return Err("options must be an object".into()),
    };
    for map in [Some(f), options].into_iter().flatten() {
        if map.get("values").is_some_and(|v| !v.is_array()) {
            return Err("values must be a list".into());
        }
        if map.get("multiple").is_some_and(|v| !v.is_boolean()) {
            return Err("multiple must be a boolean".into());
        }
    }
    Ok(())
}

fn validate_fields_array(
    owner: &str,
    fields: &Value,
    components: &Map<String, Value>,
    stack: &mut Vec<String>,
) -> Result<(), String> {
    let Some(arr) = fields.as_array() else {
        return Err(format!("{owner:?} fields must be an array"));
    };
    for field in arr {
        let Some(f) = field.as_object() else {
            return Err(format!("{owner:?} fields entries must be objects"));
        };
        let fname = f.get("name").and_then(Value::as_str).unwrap_or("");
        let has_type = f.get("type").and_then(Value::as_str).is_some();
        let has_component = f.get("component").and_then(Value::as_str).is_some();
        if has_type && has_component {
            return Err(format!(
                "{owner:?}: field {fname:?} must not set both type and component"
            ));
        }
        if !has_type && !has_component {
            return Err(format!(
                "{owner:?}: field {fname:?} needs a type or component"
            ));
        }
        list_and_options_ok(f).map_err(|m| format!("{owner:?}: field {fname:?} {m}"))?;
        let ftype = f.get("type").and_then(Value::as_str).unwrap_or("");
        if ftype == "rich-text" && fname != "body" {
            return Err(format!(
                "{owner:?}: rich-text is only allowed on the body field"
            ));
        }
        // Saves check `pattern` with the `regex` crate, so a pattern it can't compile (lookaround,
        // backreferences) would refuse every save of that field; refuse the config instead.
        let regex = match f.get("pattern") {
            Some(Value::String(p)) => Some(p.as_str()),
            Some(Value::Object(p)) => p.get("regex").and_then(Value::as_str),
            _ => None,
        };
        if let Some(regex) = regex.filter(|r| !r.is_empty()) {
            if regex::Regex::new(regex).is_err() {
                return Err(format!(
                    "{owner:?}: field {fname:?} pattern {regex:?} is not a regular expression orso can check (lookaround and backreferences are not supported)"
                ));
            }
        }
        if let Some(comp) = f.get("component").and_then(Value::as_str) {
            if stack.iter().any(|s| s == comp) {
                return Err(format!("{owner:?}: component cycle involving {comp:?}"));
            }
            let def = components
                .get(comp)
                .ok_or_else(|| format!("{owner:?}: unknown component {comp:?}"))?;
            let Some(def_obj) = def.as_object() else {
                return Err(format!("component {comp:?} must be an object"));
            };
            stack.push(comp.to_string());
            if let Some(nested) = def_obj.get("fields") {
                validate_fields_array(owner, nested, components, stack)?;
            }
            stack.pop();
        }
        if let Some(nested) = f.get("fields") {
            validate_fields_array(owner, nested, components, stack)?;
        }
        // An array's `items` is one more field (Repeatable writes nested fields there).
        if let Some(items) = f
            .get("items")
            .filter(|i| i.get("type").is_some() || i.get("component").is_some())
        {
            // Named after its list, so a problem names the field the author wrote.
            let mut items = items.clone();
            if let (Some(item), false) = (items.as_object_mut(), fname.is_empty()) {
                item.entry("name")
                    .or_insert_with(|| Value::String(fname.to_string()));
            }
            validate_fields_array(owner, &Value::Array(vec![items]), components, stack)?;
        }
        if let Some(blocks) = f.get("blocks").and_then(Value::as_array) {
            for block in blocks {
                let Some(block) = block.as_object() else {
                    return Err(format!("{owner:?} blocks must be objects"));
                };
                if block
                    .get("name")
                    .and_then(Value::as_str)
                    .filter(|s| !s.is_empty())
                    .is_none()
                {
                    return Err(format!("{owner:?} each block needs a name"));
                }
                if let Some(nested) = block.get("fields") {
                    validate_fields_array(owner, nested, components, stack)?;
                }
            }
        }
    }
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::settings::{
        load, validate, FieldErrors, ProjectSettings, SETTINGS_JSON, SETTINGS_YAML,
    };
    use serde_json::{json, Value};
    use std::fs;
    use std::path::Path;

    fn write_settings(dir: &Path, content: &str) {
        fs::write(dir.join(SETTINGS_JSON), content).unwrap();
    }

    fn write_astro(dir: &Path, name: &str) {
        fs::create_dir_all(dir).unwrap();
        fs::write(dir.join(name), "export default {};\n").unwrap();
    }

    #[test]
    fn content_omitted_defaults_empty() {
        let tmp = tempfile::tempdir().unwrap();
        write_astro(tmp.path(), "astro.config.mjs");
        write_settings(tmp.path(), "{}");
        let settings = load(tmp.path()).unwrap();
        assert!(settings.content.is_empty());
    }

    #[test]
    fn content_parses_blog_shape() {
        let tmp = tempfile::tempdir().unwrap();
        write_astro(tmp.path(), "astro.config.mjs");
        write_settings(
            tmp.path(),
            r#"{
              "content": [{
                "name": "posts",
                "label": "Posts",
                "path": "src/content/posts",
                "pattern": "*.md",
                "kind": "markdown",
                "singleton": false,
                "fields": [
                  { "name": "title", "type": "string", "required": true },
                  { "name": "date", "type": "date" },
                  { "name": "body", "type": "rich-text" }
                ],
                "view": {
                  "fields": ["title", "date"],
                  "primary": "title",
                  "sort": ["date", "title"],
                  "default": { "sort": "date", "order": "desc" }
                }
              }]
            }"#,
        );
        let settings = load(tmp.path()).unwrap();
        assert_eq!(settings.content.len(), 1);
        let c = &settings.content[0];
        assert_eq!(c.name, "posts");
        assert_eq!(c.label.as_deref(), Some("Posts"));
        assert_eq!(c.path.as_deref(), Some("src/content/posts"));
        assert_eq!(c.pattern.as_deref(), Some("*.md"));
        assert_eq!(c.kind.as_deref(), Some("markdown"));
        assert_eq!(c.singleton, Some(false));
        let fields = c.fields.as_ref().unwrap().as_array().unwrap();
        assert_eq!(fields.len(), 3);
        let view = c.view.as_ref().unwrap();
        assert_eq!(view.fields, vec!["title", "date"]);
        assert_eq!(view.primary.as_deref(), Some("title"));
        assert_eq!(
            view.sort.as_ref().unwrap(),
            &vec!["date".to_string(), "title".to_string()]
        );
        let default = view.default.as_ref().unwrap();
        assert_eq!(default.sort.as_deref(), Some("date"));
        assert_eq!(default.order.as_deref(), Some("desc"));
    }

    #[test]
    fn content_rejects_duplicate_names() {
        let raw = serde_json::json!({
            "content": [
                { "name": "posts", "path": "a" },
                { "name": "posts", "path": "b" }
            ]
        });
        let Value::Object(map) = raw else { panic!() };
        let tmp = tempfile::tempdir().unwrap();
        write_astro(tmp.path(), "astro.config.mjs");
        let err = validate(tmp.path(), &map).unwrap_err();
        assert!(err.contains_key("content"), "{err:?}");
    }

    #[test]
    fn content_reads_a_tree_view_without_columns() {
        let tmp = tempfile::tempdir().unwrap();
        write_astro(tmp.path(), "astro.config.mjs");
        write_settings(
            tmp.path(),
            r#"{"content": [
              {"name": "docs", "path": "docs",
               "view": {"layout": "tree", "node": "index.md", "foldersFirst": true}},
              {"name": "wiki", "path": "wiki",
               "view": {"layout": "tree", "node": {"filename": "_index.md", "hideDirs": "nodes"}}}
            ]}"#,
        );
        let settings = load(tmp.path()).unwrap();
        let docs = settings.content[0].view.as_ref().unwrap();
        assert!(docs.fields.is_empty());
        assert_eq!(docs.layout.as_deref(), Some("tree"));
        assert_eq!(docs.node, Some(serde_json::json!("index.md")));
        assert_eq!(docs.folders_first, Some(true));
        let wiki = settings.content[1].view.as_ref().unwrap();
        assert_eq!(wiki.node.as_ref().unwrap()["hideDirs"], "nodes");
    }

    #[test]
    fn content_rejects_a_filename_template_with_unusable_segments() {
        // The same node with a usable value is accepted, so each refusal below is the value's.
        let good = serde_json::json!({
            "content": [{ "name": "docs", "path": "docs", "filename": serde_json::json!("/{year}/{primary}.md") }]
        });
        let Value::Object(map) = good else { panic!() };
        let tmp = tempfile::tempdir().unwrap();
        write_astro(tmp.path(), "astro.config.mjs");
        assert!(validate(tmp.path(), &map).is_ok());
        for filename in [
            serde_json::json!("//{primary}.md"),
            serde_json::json!("../{primary}.md"),
            serde_json::json!({"template": "a//{primary}.md", "field": "create"}),
        ] {
            let raw = serde_json::json!({
                "content": [{ "name": "docs", "path": "docs", "filename": filename }]
            });
            let Value::Object(map) = raw else { panic!() };
            let tmp = tempfile::tempdir().unwrap();
            write_astro(tmp.path(), "astro.config.mjs");
            let err = validate(tmp.path(), &map).unwrap_err();
            assert!(err.contains_key("content"), "{filename}: {err:?}");
        }
    }

    #[test]
    fn content_rejects_an_unknown_layout_or_hide_dirs() {
        // The same node with a usable value is accepted, so each refusal below is the value's.
        let good = serde_json::json!({
            "content": [{ "name": "docs", "path": "docs", "view": serde_json::json!({"layout": "tree", "node": {"filename": "index.md", "hideDirs": "all"}}) }]
        });
        let Value::Object(map) = good else { panic!() };
        let tmp = tempfile::tempdir().unwrap();
        write_astro(tmp.path(), "astro.config.mjs");
        assert!(validate(tmp.path(), &map).is_ok());
        for view in [
            serde_json::json!({"layout": "grid"}),
            serde_json::json!({"layout": "tree", "node": ""}),
            serde_json::json!({"layout": "tree", "node": "a/index.md"}),
            serde_json::json!({"layout": "tree", "node": {"filename": "index.md", "hideDirs": "some"}}),
            serde_json::json!({"layout": "tree", "node": {"hideDirs": "all"}}),
            serde_json::json!({"layout": "tree", "foldersFirst": "yes"}),
        ] {
            let raw = serde_json::json!({
                "content": [{ "name": "docs", "path": "docs", "view": view }]
            });
            let Value::Object(map) = raw else { panic!() };
            let tmp = tempfile::tempdir().unwrap();
            write_astro(tmp.path(), "astro.config.mjs");
            let err = validate(tmp.path(), &map).unwrap_err();
            assert!(err.contains_key("content"), "{view}: {err:?}");
        }
    }

    #[test]
    fn content_rejects_rich_text_unless_body() {
        let raw = serde_json::json!({
            "content": [{
                "name": "posts",
                "path": "src/content/posts",
                "fields": [{ "name": "summary", "type": "rich-text" }]
            }]
        });
        let Value::Object(map) = raw else { panic!() };
        let tmp = tempfile::tempdir().unwrap();
        write_astro(tmp.path(), "astro.config.mjs");
        let err = validate(tmp.path(), &map).unwrap_err();
        assert!(err.contains_key("content"), "{err:?}");
    }

    #[test]
    fn content_preserves_unknown_top_level_keys_on_save() {
        let tmp = tempfile::tempdir().unwrap();
        write_astro(tmp.path(), "astro.config.mjs");
        write_settings(
            tmp.path(),
            r#"{"content":[{"name":"posts","path":"src/content/posts"}],"customFlag":true}"#,
        );
        let settings = load(tmp.path()).unwrap();
        assert_eq!(settings.content.len(), 1);
        let text = fs::read_to_string(tmp.path().join(SETTINGS_JSON)).unwrap();
        assert!(text.contains("customFlag"), "{text}");
    }

    #[test]
    fn content_allows_globstar_when_subfolders() {
        let raw = serde_json::json!({
            "content": [{
                "name": "posts",
                "path": "src/content/posts",
                "pattern": "**/*.md",
                "kind": "markdown",
                "subfolders": true,
                "filename": "{year}-{primary}.md",
                "preview": "/blog/{slug}/",
                "exclude": ["README.md"]
            }]
        });
        let Value::Object(map) = raw else { panic!() };
        let tmp = tempfile::tempdir().unwrap();
        write_astro(tmp.path(), "astro.config.mjs");
        let settings = validate(tmp.path(), &map).unwrap();
        assert!(settings.content[0].subfolders == Some(true));
        assert!(settings.content_merge);
    }

    #[test]
    fn content_merge_false_is_read() {
        let raw = serde_json::json!({ "contentMerge": false });
        let Value::Object(map) = raw else { panic!() };
        let tmp = tempfile::tempdir().unwrap();
        write_astro(tmp.path(), "astro.config.mjs");
        let settings = validate(tmp.path(), &map).unwrap();
        assert!(!settings.content_merge);
    }

    fn media_from(raw: Value) -> Result<Option<Vec<MediaConfig>>, FieldErrors> {
        let Value::Object(map) = raw else { panic!() };
        let tmp = tempfile::tempdir().unwrap();
        write_astro(tmp.path(), "astro.config.mjs");
        validate(tmp.path(), &map).map(|s| s.media)
    }

    fn one(media: MediaConfig) -> Vec<MediaConfig> {
        vec![media]
    }

    fn default_lib(input: &str, output: &str) -> MediaConfig {
        MediaConfig {
            name: "default".into(),
            label: None,
            input: input.into(),
            output: output.into(),
            categories: vec![],
            extensions: None,
            rename: crate::content::file_types::MediaRename::Keep,
        }
    }

    #[test]
    fn media_is_absent_by_default() {
        assert_eq!(media_from(json!({})).unwrap(), None);
        assert_eq!(ProjectSettings::defaults().media, None);
    }

    #[test]
    fn media_object_is_read() {
        let media =
            media_from(json!({ "media": { "input": "public/uploads", "output": "/uploads" } }))
                .unwrap()
                .unwrap();
        assert_eq!(media, one(default_lib("public/uploads", "/uploads")));
    }

    #[test]
    fn media_string_is_shorthand_for_input_and_output() {
        let media = media_from(json!({ "media": "uploads" })).unwrap().unwrap();
        assert_eq!(media, one(default_lib("uploads", "/uploads")));
        let media = media_from(json!({ "media": "/public/media/" }))
            .unwrap()
            .unwrap();
        assert_eq!(media[0].input, "public/media");
        assert_eq!(media[0].output, "/public/media");
    }

    #[test]
    fn media_paths_are_normalised() {
        let media =
            media_from(json!({ "media": { "input": "/public/uploads/", "output": "/uploads/" } }))
                .unwrap()
                .unwrap();
        assert_eq!(media[0].input, "public/uploads");
        assert_eq!(media[0].output, "/uploads");
        // `output` may be a full URL; a bare `/` serves from the site root.
        let media = media_from(
            json!({ "media": { "input": "public", "output": "https://cdn.example.com/img/" } }),
        )
        .unwrap()
        .unwrap();
        assert_eq!(media[0].output, "https://cdn.example.com/img");
        let media = media_from(json!({ "media": { "input": "public", "output": "/" } }))
            .unwrap()
            .unwrap();
        assert_eq!(media[0].output, "");
    }

    #[test]
    fn media_errors_are_reported_under_media() {
        for raw in [
            json!({ "media": 3 }),
            json!({ "media": "" }),
            json!({ "media": "/" }),
            json!({ "media": "../outside" }),
            json!({ "media": { "output": "/uploads" } }),
            json!({ "media": { "input": "public/uploads" } }),
            json!({ "media": { "input": "public/../../x", "output": "/x" } }),
            json!({ "media": { "input": 1, "output": "/uploads" } }),
            json!({ "media": { "input": "public/uploads", "output": false } }),
            json!({ "media": [{ "input": "a", "output": "/a" }] }),
            // Uploads never go into git's own folder.
            json!({ "media": ".git/hooks" }),
            json!({ "media": { "input": "public/.GIT", "output": "/x" } }),
        ] {
            let err = media_from(raw.clone()).unwrap_err();
            assert!(err.keys().any(|k| k.starts_with("media")), "{raw}: {err:?}");
        }
    }

    #[test]
    fn media_is_read_from_orso_yml() {
        let tmp = tempfile::tempdir().unwrap();
        write_astro(tmp.path(), "astro.config.mjs");
        fs::write(
            tmp.path().join(SETTINGS_YAML),
            "media:\n  input: public/uploads\n  output: /uploads\n",
        )
        .unwrap();
        assert_eq!(
            crate::settings::media(tmp.path()),
            Some(default_lib("public/uploads", "/uploads"))
        );
    }

    #[test]
    fn media_list_reads_named_libraries_with_categories_and_rename() {
        let media = media_from(json!({
            "media": [
                {
                    "name": "images",
                    "label": "Images",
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
            ]
        }))
        .unwrap()
        .unwrap();
        assert_eq!(media.len(), 2);
        assert_eq!(media[0].name, "images");
        assert_eq!(media[0].label.as_deref(), Some("Images"));
        assert_eq!(
            media[0].rename,
            crate::content::file_types::MediaRename::Safe
        );
        assert_eq!(media[1].name, "docs");
        assert_eq!(media[1].categories, vec!["document".to_string()]);
        assert_eq!(
            media[1].rename,
            crate::content::file_types::MediaRename::Keep
        );

        let with_random = media_from(json!({
            "media": [{
                "name": "rand",
                "input": "public/r",
                "output": "/r",
                "rename": "random"
            }]
        }))
        .unwrap()
        .unwrap();
        assert_eq!(
            with_random[0].rename,
            crate::content::file_types::MediaRename::Random
        );
    }

    #[test]
    fn media_library_selection_is_first_by_default_by_name_or_false() {
        let tmp = tempfile::tempdir().unwrap();
        write_astro(tmp.path(), "astro.config.mjs");
        fs::write(
            tmp.path().join(SETTINGS_YAML),
            "media:\n  - name: images\n    input: public/images\n    output: /images\n  - name: docs\n    input: public/docs\n    output: /docs\n",
        )
        .unwrap();
        assert_eq!(crate::settings::media(tmp.path()).unwrap().name, "images");
        assert_eq!(
            crate::settings::media_named(tmp.path(), "docs")
                .unwrap()
                .input,
            "public/docs"
        );
        assert!(crate::settings::media_named(tmp.path(), "missing").is_none());
        assert_eq!(
            crate::settings::media_for_field(tmp.path(), None)
                .unwrap()
                .name,
            "images"
        );
        assert_eq!(
            crate::settings::media_for_field(tmp.path(), Some(&json!("docs")))
                .unwrap()
                .name,
            "docs"
        );
        assert!(crate::settings::media_for_field(tmp.path(), Some(&json!(false))).is_none());
    }

    #[test]
    fn media_extensions_override_categories_on_the_library() {
        let media = media_from(json!({
            "media": {
                "input": "public/files",
                "output": "/files",
                "categories": ["image"],
                "extensions": ["pdf", "PDF"]
            }
        }))
        .unwrap()
        .unwrap();
        assert_eq!(
            media[0].allowed_extensions().unwrap(),
            vec!["pdf".to_string()]
        );
    }

    #[test]
    fn content_rejects_globstar_pattern() {
        let raw = serde_json::json!({
            "content": [{
                "name": "posts",
                "path": "src/content/posts",
                "pattern": "**/*.md",
                "kind": "markdown"
            }]
        });
        let Value::Object(map) = raw else { panic!() };
        let tmp = tempfile::tempdir().unwrap();
        write_astro(tmp.path(), "astro.config.mjs");
        let err = validate(tmp.path(), &map).unwrap_err();
        assert!(err.contains_key("content"), "{err:?}");
    }

    #[test]
    fn content_collection_and_file_parse() {
        let tmp = tempfile::tempdir().unwrap();
        write_astro(tmp.path(), "astro.config.mjs");
        write_settings(
            tmp.path(),
            r#"{
              "components": {
                "seo": {
                  "type": "object",
                  "label": "SEO",
                  "fields": [
                    { "name": "title", "type": "string" },
                    { "name": "description", "type": "text" }
                  ]
                }
              },
              "content": [
                  {
                    "name": "posts",
                    "label": "Posts",
                    "type": "collection",
                    "path": "src/content/posts",
                    "pattern": "*.md",
                    "kind": "markdown",
                    "fields": [
                      { "name": "title", "type": "string", "required": true },
                      { "name": "seo", "component": "seo" },
                      { "name": "body", "type": "rich-text" }
                    ],
                    "view": {
                      "fields": ["title", "date"],
                      "primary": "title",
                      "sort": ["date"],
                      "search": ["title"],
                      "default": { "sort": "date", "order": "desc" }
                    }
                  },
                  {
                    "name": "about",
                    "type": "file",
                    "path": "src/data/about.json",
                    "kind": "json",
                    "fields": [{ "name": "title", "type": "string" }]
                  }
                ]
            }"#,
        );
        let settings = load(tmp.path()).unwrap();
        let children = &settings.content;
        assert_eq!(children.len(), 2);
        assert_eq!(children[0].name, "posts");
        assert_eq!(children[0].node_type, "collection");
        assert_eq!(children[0].path.as_deref(), Some("src/content/posts"));
        assert_eq!(children[1].name, "about");
        assert_eq!(children[1].node_type, "file");
        assert_eq!(children[1].path.as_deref(), Some("src/data/about.json"));
        assert!(settings.components.contains_key("seo"));
    }

    #[test]
    fn content_omitted_type_is_collection() {
        let tmp = tempfile::tempdir().unwrap();
        write_astro(tmp.path(), "astro.config.mjs");
        write_settings(
            tmp.path(),
            r#"{"content":[{"name":"posts","path":"src/content/posts"}]}"#,
        );
        let settings = load(tmp.path()).unwrap();
        assert_eq!(settings.content[0].node_type, "collection");
        assert_eq!(
            settings.content[0].path.as_deref(),
            Some("src/content/posts")
        );
    }

    fn validate_content(content: Value) -> Result<ProjectSettings, FieldErrors> {
        let tmp = tempfile::tempdir().unwrap();
        write_astro(tmp.path(), "astro.config.mjs");
        let Value::Object(map) = json!({ "content": content }) else {
            panic!()
        };
        validate(tmp.path(), &map)
    }

    #[test]
    fn field_pattern_the_daemon_cannot_compile_is_refused() {
        for pattern in [
            json!("^(?!admin)[a-z]+$"),
            json!({ "regex": "(a)\\1", "message": "m" }),
        ] {
            let errors = validate_content(json!([{ "name": "posts", "path": "src/content/posts",
                "fields": [{ "name": "seo", "type": "object", "fields": [
                    { "name": "slug", "type": "string", "pattern": pattern }
                ] }] }]))
            .unwrap_err();
            let message = errors.get("content").unwrap();
            assert!(message.contains("\"slug\" pattern"), "{message}");
            assert!(message.contains("lookaround"), "{message}");
        }
        validate_content(json!([{ "name": "posts", "path": "src/content/posts",
            "fields": [{ "name": "sku", "type": "string",
                "pattern": { "regex": "^[A-Z]{2}-\\d{3}$", "message": "m" } }] }]))
        .unwrap();
    }

    #[test]
    fn array_items_are_checked_like_other_fields() {
        let errors = validate_content(json!([{ "name": "posts", "path": "src/content/posts",
            "fields": [{ "name": "faq", "type": "array", "items": { "type": "object", "fields": [
                { "name": "slug", "type": "string", "pattern": "^(?!admin)[a-z]+$" }
            ] } }] }]))
        .unwrap_err();
        let message = errors.get("content").unwrap();
        assert!(message.contains("\"slug\" pattern"), "{message}");
        // An item with no name of its own is named after its list.
        let errors = validate_content(json!([{ "name": "posts", "path": "src/content/posts",
            "fields": [{ "name": "tags", "type": "array", "items": { "type": "string", "pattern": "(?!x)" } }] }]))
        .unwrap_err();
        let message = errors.get("content").unwrap();
        assert!(message.contains("\"tags\" pattern"), "{message}");
        validate_content(json!([{ "name": "posts", "path": "src/content/posts",
            "fields": [{ "name": "tags", "type": "array", "items": { "type": "string" } }] }]))
        .unwrap();
    }

    #[test]
    fn content_group_nests_items_or_content() {
        for key in ["items", "content"] {
            let settings = validate_content(json!([
                { "name": "docs", "label": "Docs", "type": "group",
                  key: [{ "name": "guides", "path": "src/content/guides" }] },
                { "name": "posts", "path": "src/content/posts" },
            ]))
            .unwrap();
            let group = &settings.content[0];
            assert_eq!(group.node_type, "group");
            assert_eq!(group.label.as_deref(), Some("Docs"));
            let children = group.children();
            assert_eq!(children.len(), 1, "{key}");
            assert_eq!(children[0].name, "guides");
            let leaves: Vec<_> = flatten_content(&settings.content)
                .iter()
                .map(|n| n.name.as_str())
                .collect();
            assert_eq!(leaves, vec!["guides", "posts"]);
        }
    }

    #[test]
    fn content_group_keeps_the_key_it_was_written_with() {
        for key in ["items", "content"] {
            let settings = validate_content(json!([
                { "name": "docs", "type": "group", key: [{ "name": "guides", "path": "a" }] },
            ]))
            .unwrap();
            let saved = serde_json::to_value(&settings.content[0]).unwrap();
            assert!(saved.get(key).is_some(), "{key}: {saved}");
            let other = if key == "items" { "content" } else { "items" };
            assert!(saved.get(other).is_none(), "{key}: {saved}");
        }
    }

    #[test]
    fn content_groups_nest_inside_groups() {
        let settings = validate_content(json!([
            { "name": "docs", "type": "group", "items": [
                { "name": "api", "type": "group", "content": [
                    { "name": "endpoints", "path": "src/content/endpoints" },
                ] },
                { "name": "guides", "path": "src/content/guides" },
            ] },
        ]))
        .unwrap();
        let leaves: Vec<_> = flatten_content(&settings.content)
            .iter()
            .map(|n| n.name.as_str())
            .collect();
        assert_eq!(leaves, vec!["endpoints", "guides"]);
    }

    #[test]
    fn content_names_are_unique_across_groups() {
        let err = validate_content(json!([
            { "name": "posts", "path": "a" },
            { "name": "docs", "type": "group", "items": [{ "name": "posts", "path": "b" }] },
        ]))
        .unwrap_err();
        assert!(
            err["content"].contains("duplicate name \"posts\""),
            "{err:?}"
        );
        let err = validate_content(json!([
            { "name": "docs", "type": "group", "items": [{ "name": "docs", "path": "b" }] },
        ]))
        .unwrap_err();
        assert!(
            err["content"].contains("duplicate name \"docs\""),
            "{err:?}"
        );
    }

    #[test]
    fn content_group_rejects_path_fields_and_both_keys() {
        for (node, message) in [
            (
                json!({ "name": "docs", "type": "group", "path": "a", "items": [] }),
                "\"docs\" group must not have a path",
            ),
            (
                json!({ "name": "docs", "type": "group", "fields": [], "items": [] }),
                "\"docs\" group must not have fields",
            ),
            (
                json!({ "name": "docs", "type": "group", "items": [], "content": [] }),
                "\"docs\" group lists its entries under items or content, not both",
            ),
            (
                json!({ "name": "docs", "type": "group", "items": "x" }),
                "\"docs\" group items must be a list",
            ),
            (
                json!({ "name": "posts", "path": "a", "items": [{ "name": "x", "path": "b" }] }),
                "\"posts\" only a group can nest entries; set type: group",
            ),
        ] {
            let err = validate_content(json!([node])).unwrap_err();
            assert_eq!(err["content"], message);
        }
    }

    #[test]
    fn content_group_rejects_path_and_fields_keys_even_when_empty() {
        for (node, message) in [
            (
                json!({ "name": "docs", "type": "group", "path": "", "items": [] }),
                "\"docs\" group must not have a path",
            ),
            (
                json!({ "name": "docs", "type": "group", "path": null, "items": [] }),
                "\"docs\" group must not have a path",
            ),
            (
                json!({ "name": "docs", "type": "group", "fields": null, "items": [] }),
                "\"docs\" group must not have fields",
            ),
        ] {
            let err = validate_content(json!([node])).unwrap_err();
            assert_eq!(err["content"], message);
        }
    }

    #[test]
    fn content_group_rejects_collection_only_keys() {
        for key in [
            "kind",
            "pattern",
            "format",
            "delimiters",
            "subfolders",
            "exclude",
            "filename",
            "list",
            "operations",
            "preview",
            "singleton",
            "view",
        ] {
            let mut node = json!({ "name": "docs", "type": "group", "items": [] });
            node[key] = json!("x");
            let err = validate_content(json!([node])).unwrap_err();
            assert_eq!(
                err["content"],
                format!("\"docs\" group must not have {key}: a group is only a sidebar heading"),
            );
        }
    }

    #[test]
    fn content_group_rejects_i18n_and_checks_translated_collections_inside_it() {
        let err = validate_content(json!([
            { "name": "docs", "type": "group", "i18n": true, "items": [] },
        ]))
        .unwrap_err();
        assert_eq!(
            err["content"],
            "\"docs\" group must not have i18n: a group is only a sidebar heading",
        );
        let nested = validate_content(json!([
            { "name": "docs", "type": "group", "items": [
                { "name": "guides", "path": "src/content/guides", "i18n": { "locales": ["en", "fr"], "path": { "type": "zip" } } },
            ] },
        ]))
        .unwrap_err();
        let flat = validate_content(json!([
            { "name": "guides", "path": "src/content/guides", "i18n": { "locales": ["en", "fr"], "path": { "type": "zip" } } },
        ]))
        .unwrap_err();
        assert_eq!(nested["content"], flat["content"]);
        assert!(nested["content"].starts_with("\"guides\""), "{nested:?}");
        assert!(nested["content"].contains("i18n.path.type"), "{nested:?}");
    }

    #[test]
    fn content_reports_the_first_bad_translated_collection() {
        let err = validate_content(json!([
            { "name": "a", "path": "src/content/a", "i18n": { "locales": ["en", "fr"], "path": { "type": "zip" } } },
            { "name": "b", "path": "src/content/b", "i18n": { "locales": ["en"], "scheme": "other" } },
        ]))
        .unwrap_err();
        assert!(err["content"].starts_with("\"a\""), "{err:?}");
    }

    #[test]
    fn content_group_keeps_unknown_keys() {
        let settings = validate_content(json!([
            { "name": "docs", "type": "group", "icon": "book", "items": [] },
        ]))
        .unwrap();
        assert_eq!(settings.content[0].name, "docs");
    }

    #[test]
    fn content_group_child_errors_name_the_child() {
        let err = validate_content(json!([
            { "name": "docs", "type": "group", "items": [{ "name": "guides" }] },
        ]))
        .unwrap_err();
        assert_eq!(err["content"], "\"guides\" needs a path");
    }

    #[test]
    fn content_keeps_icons_and_create_labels() {
        let settings = validate_content(json!([
            { "name": "news", "path": "src/content/news", "icon": "News01",
              "create": { "label": "Add a newsletter" } },
            { "name": "about", "type": "file", "path": "src/data/about.json", "icon": "Unknown" },
            { "name": "media", "type": "group", "icon": "Image01", "items": [
                { "name": "photos", "path": "src/content/photos", "icon": "Camera01" },
            ] },
        ]))
        .unwrap();
        let news = &settings.content[0];
        assert_eq!(news.icon.as_deref(), Some("News01"));
        assert_eq!(
            news.create.as_ref().and_then(|c| c.label.as_deref()),
            Some("Add a newsletter")
        );
        // The daemon passes any name through; the app falls back to the default icon.
        assert_eq!(settings.content[1].icon.as_deref(), Some("Unknown"));
        assert_eq!(settings.content[2].icon.as_deref(), Some("Image01"));
        assert_eq!(
            settings.content[2].children()[0].icon.as_deref(),
            Some("Camera01")
        );
        let saved = serde_json::to_value(news).unwrap();
        assert_eq!(saved["icon"], "News01");
        assert_eq!(saved["create"], json!({ "label": "Add a newsletter" }));
        let plain = serde_json::to_value(&settings.content[2].children()[0]).unwrap();
        assert!(plain.get("create").is_none(), "{plain}");
    }

    #[test]
    fn content_rejects_bad_icons_and_create_labels() {
        for (node, message) in [
            (
                json!({ "name": "news", "path": "a", "icon": 3 }),
                "\"news\" icon must be a Hugeicons name",
            ),
            (
                json!({ "name": "news", "path": "a", "icon": "" }),
                "\"news\" icon must be a Hugeicons name",
            ),
            (
                json!({ "name": "news", "path": "a", "create": "Add" }),
                "\"news\" create must be an object",
            ),
            (
                json!({ "name": "news", "path": "a", "create": { "label": 1 } }),
                "\"news\" create.label must be text",
            ),
            (
                json!({ "name": "news", "path": "a", "create": { "label": "" } }),
                "\"news\" create.label must be text",
            ),
            (
                json!({ "name": "docs", "type": "group", "icon": false, "items": [] }),
                "\"docs\" icon must be a Hugeicons name",
            ),
            (
                json!({ "name": "docs", "type": "group", "create": { "label": "Add" }, "items": [] }),
                "\"docs\" group must not have create: a group is only a sidebar heading",
            ),
        ] {
            let err = validate_content(json!([node])).unwrap_err();
            assert_eq!(err["content"], message);
        }
    }

    #[test]
    fn components_parses_object() {
        let tmp = tempfile::tempdir().unwrap();
        write_astro(tmp.path(), "astro.config.mjs");
        write_settings(
            tmp.path(),
            r#"{"components":{"seo":{"type":"object","fields":[{"name":"title","type":"string"}]}}}"#,
        );
        let settings = load(tmp.path()).unwrap();
        assert!(settings.components.get("seo").is_some());
    }

    fn field_error(field: Value) -> Option<String> {
        let raw = serde_json::json!({
            "content": [{ "name": "posts", "path": "src/content/posts", "fields": [field] }]
        });
        let Value::Object(map) = raw else { panic!() };
        let tmp = tempfile::tempdir().unwrap();
        write_astro(tmp.path(), "astro.config.mjs");
        validate(tmp.path(), &map)
            .err()
            .and_then(|e| e.get("content").cloned())
    }

    #[test]
    fn content_accepts_list_and_options_spellings() {
        let ok = [
            serde_json::json!({ "name": "tags", "type": "string", "list": true }),
            serde_json::json!({ "name": "faq", "type": "object", "fields": [],
                "list": { "min": 1, "max": 3, "collapsible": { "collapsed": true, "summary": "{index}" } } }),
            serde_json::json!({ "name": "faq", "type": "array", "min": 0, "max": 2, "collapsible": true,
                "items": { "type": "string" } }),
            serde_json::json!({ "name": "kind", "type": "select", "options": { "values": ["a"], "multiple": true } }),
            serde_json::json!({ "name": "author", "type": "reference", "options": { "collection": "people" } }),
        ];
        for field in ok {
            assert_eq!(field_error(field.clone()), None, "{field}");
        }
    }

    #[test]
    fn content_rejects_bad_list_and_options() {
        let bad = [
            (
                serde_json::json!({ "name": "t", "type": "string", "list": "yes" }),
                "list must be",
            ),
            (
                serde_json::json!({ "name": "t", "type": "string", "list": { "min": -1 } }),
                "min must be",
            ),
            (
                serde_json::json!({ "name": "t", "type": "string", "list": { "min": 3, "max": 2 } }),
                "min must not be more than max",
            ),
            (
                serde_json::json!({ "name": "t", "type": "array", "max": "2" }),
                "max must be",
            ),
            (
                serde_json::json!({ "name": "t", "type": "string", "list": { "collapsible": "no" } }),
                "collapsible must be",
            ),
            (
                serde_json::json!({ "name": "t", "type": "select", "options": ["a"] }),
                "options must be",
            ),
            (
                serde_json::json!({ "name": "t", "type": "select", "options": { "values": "a" } }),
                "values must be",
            ),
            (
                serde_json::json!({ "name": "t", "type": "select", "options": { "multiple": "yes" } }),
                "multiple must be",
            ),
        ];
        for (field, expected) in bad {
            let err = field_error(field.clone()).unwrap_or_default();
            assert!(err.contains(expected), "{field}: {err}");
        }
    }

    #[test]
    fn content_rejects_field_with_type_and_component() {
        let raw = serde_json::json!({
            "content": [{
                "name": "posts",
                "path": "src/content/posts",
                "fields": [{ "name": "seo", "type": "object", "component": "seo" }]
            }],
            "components": { "seo": { "type": "object", "fields": [] } }
        });
        let Value::Object(map) = raw else { panic!() };
        let tmp = tempfile::tempdir().unwrap();
        write_astro(tmp.path(), "astro.config.mjs");
        let err = validate(tmp.path(), &map).unwrap_err();
        assert!(err.contains_key("content"), "{err:?}");
    }

    #[test]
    fn content_rejects_missing_component_ref() {
        let raw = serde_json::json!({
            "content": [{
                "name": "posts",
                "path": "src/content/posts",
                "fields": [{ "name": "seo", "component": "missing" }]
            }]
        });
        let Value::Object(map) = raw else { panic!() };
        let tmp = tempfile::tempdir().unwrap();
        write_astro(tmp.path(), "astro.config.mjs");
        let err = validate(tmp.path(), &map).unwrap_err();
        assert!(
            err.get("content").is_some_and(|m| m.contains("missing")),
            "{err:?}"
        );
    }

    #[test]
    fn content_rejects_component_cycle() {
        let raw = serde_json::json!({
            "components": {
                "a": { "type": "object", "fields": [{ "name": "b", "component": "b" }] },
                "b": { "type": "object", "fields": [{ "name": "a", "component": "a" }] }
            },
            "content": [{
                "name": "posts",
                "path": "src/content/posts",
                "fields": [{ "name": "x", "component": "a" }]
            }]
        });
        let Value::Object(map) = raw else { panic!() };
        let tmp = tempfile::tempdir().unwrap();
        write_astro(tmp.path(), "astro.config.mjs");
        let err = validate(tmp.path(), &map).unwrap_err();
        assert!(
            err.contains_key("content") || err.contains_key("components"),
            "{err:?}"
        );
    }
}

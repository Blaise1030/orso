//! Project-scoped read-only content inventory. Collection metadata comes from
//! `orso.json` `content` when set, otherwise `.astro/orso-content.json`.
use super::i18n::CollectionI18n;
use super::shape;
use crate::settings::{
    flatten_content, ContentCollectionConfig, ContentCreate, ContentNode, ContentOperations,
    ProjectSettings,
};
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
    /// Hugeicons name from `orso.yml` (`News01`); the app maps it, or shows the default icon.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub icon: Option<String>,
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
    /// Filename template from `orso.json`, when set.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub filename: Option<Value>,
    /// Site-path template for Open preview.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub preview: Option<String>,
    /// `create` options from `orso.yml`: `label` is the new-entry button's text.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub create: Option<ContentCreate>,
    /// Resolved create/rename/delete switches. Omitted when every action is allowed.
    #[serde(default, skip_serializing_if = "ops_are_open")]
    pub operations: ContentOps,
    /// The document is a top-level array of the field schema.
    #[serde(default, skip_serializing_if = "is_false")]
    pub list: bool,
    /// Nested files are entries. Ids may contain `/`.
    #[serde(default, skip_serializing_if = "is_false")]
    pub subfolders: bool,
    #[serde(default, skip_serializing)]
    pub exclude: Vec<String>,
    /// Pages-style format, when set (`json-frontmatter`, `datagrid`, …).
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub format: Option<String>,
    #[serde(default, skip_serializing)]
    pub delimiters: Option<(String, String)>,
    /// True when this collection was defined in `orso.json` `content`.
    #[serde(default, skip_serializing)]
    pub from_settings: bool,
    /// Translations stored as separate files; the wire shows the languages only.
    #[serde(default, skip_deserializing, skip_serializing_if = "Option::is_none")]
    pub i18n: Option<CollectionI18n>,
    /// When true, the save bar offers a commit message box (`settings.commit.allowCustomMessage`
    /// or a per-node `commit` override).
    #[serde(
        default,
        skip_serializing_if = "is_false",
        rename = "allowCustomMessage"
    )]
    pub allow_custom_message: bool,
}

fn is_false(value: &bool) -> bool {
    !*value
}

fn ops_are_open(ops: &ContentOps) -> bool {
    ops.create && ops.rename && ops.delete
}

/// Create, rename, and delete as the editor should offer them.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct ContentOps {
    pub create: bool,
    pub rename: bool,
    pub delete: bool,
}

impl Default for ContentOps {
    fn default() -> Self {
        Self {
            create: true,
            rename: true,
            delete: true,
        }
    }
}

impl ContentOps {
    fn resolve(node_type: &str, ops: Option<&ContentOperations>) -> Self {
        let file = node_type == "file";
        Self {
            create: ops.and_then(|o| o.create).unwrap_or(true),
            rename: ops.and_then(|o| o.rename).unwrap_or(!file),
            delete: ops.and_then(|o| o.delete).unwrap_or(true),
        }
    }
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
    /// In a translated collection: this file's language.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub locale: Option<String>,
    /// In a translated collection: every language of the entry and whether its file exists.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub translations: Option<Vec<Translation>>,
}

/// One language of a translated entry.
#[derive(Debug, Clone, Serialize, PartialEq, Eq)]
pub struct Translation {
    pub locale: String,
    pub exists: bool,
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
        && shape::pattern_ok(&c.kind, pattern, c.subfolders)
}

const KNOWN_FIELD_TYPES: &[&str] = &[
    "string",
    "boolean",
    "number",
    "date",
    "literal",
    "enum",
    "array",
    "object",
    "union",
    "reference",
    "image",
    "select",
    "text",
    "rich-text",
    "unsupported",
    "block",
    "code",
    "file",
    "uuid",
    "color",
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
    let mut hidden = Vec::new();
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
        // Not shown in the form, but named so a save with `contentMerge: false` keeps its value.
        if obj.get("hidden").and_then(Value::as_bool) == Some(true) {
            hidden.push(Value::String(name.into()));
            continue;
        }
        let desc = field_authoring_to_descriptor_inner(obj, components, stack)?;
        properties.insert(name.into(), desc);
    }
    let mut desc =
        json!({ "type": "object", "required": true, "properties": Value::Object(properties) });
    if !hidden.is_empty() {
        desc["hiddenKeys"] = Value::Array(hidden);
    }
    Ok(desc)
}

/// Pages CMS spellings in orso's: `options.{values,collection,format}` become the flat
/// `values`/`collection`/`language`, and `list: true | {min, max, default, collapsible}` (or
/// `multiple: true`) becomes `type: array` with the field itself as `items`.
pub(crate) fn normalize_field(obj: &Map<String, Value>) -> Map<String, Value> {
    let mut field = obj.clone();
    if let Some(Value::Object(options)) = field.get("options").cloned() {
        let renames = [
            ("values", "values"),
            ("collection", "collection"),
            ("format", "language"),
            ("multiple", "multiple"),
        ];
        for (from, to) in renames {
            if let Some(value) = options.get(from) {
                field.entry(to).or_insert_with(|| value.clone());
            }
        }
    }
    let multiple = field.get("multiple").and_then(Value::as_bool) == Some(true);
    let list = match field.get("list") {
        Some(Value::Bool(true)) => Some(Map::new()),
        Some(Value::Object(list)) => Some(list.clone()),
        _ if multiple => Some(Map::new()),
        _ => None,
    };
    let Some(list) = list else {
        return field;
    };
    let mut outer = Map::new();
    outer.insert("type".into(), Value::String("array".into()));
    for key in [
        "name",
        "label",
        "description",
        "required",
        "hidden",
        "localized",
    ] {
        if let Some(value) = field.remove(key) {
            outer.insert(key.into(), value);
        }
    }
    // The item keeps the list's name too, so a problem with it can say which field it is.
    if let Some(name) = outer.get("name") {
        field.insert("name".into(), name.clone());
    }
    // `required: true` on the field means each item must be filled in too.
    if outer.get("required").and_then(Value::as_bool) == Some(true) {
        field.insert("required".into(), Value::Bool(true));
    }
    for key in ["min", "max", "default", "collapsible"] {
        if let Some(value) = list.get(key) {
            outer.insert(key.into(), value.clone());
        }
    }
    field.remove("list");
    field.remove("multiple");
    // Other options (a media library, say) still apply to each item.
    if let Some(Value::Object(options)) = field.get_mut("options") {
        options.remove("multiple");
    }
    outer.insert("items".into(), Value::Object(field));
    outer
}

fn field_authoring_to_descriptor_inner(
    obj: &Map<String, Value>,
    components: &Map<String, Value>,
    stack: &mut Vec<String>,
) -> Result<Value, String> {
    let normalized = normalize_field(obj);
    let obj = &normalized;
    if let Some(comp) = obj.get("component").and_then(Value::as_str) {
        if stack.iter().any(|s| s == comp) {
            return Err(format!("component cycle involving {comp:?}"));
        }
        let def = components
            .get(comp)
            .ok_or_else(|| format!("unknown component {comp:?}"))?;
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
        let declared = obj.get("required").and_then(Value::as_bool);
        if let Some(m) = desc.as_object_mut() {
            m.insert("required".into(), Value::Bool(declared.unwrap_or(true)));
            match declared {
                Some(true) => {
                    m.insert("notEmpty".into(), Value::Bool(true));
                }
                Some(false) => {
                    m.remove("notEmpty");
                }
                None => {}
            }
            if obj.get("readonly").and_then(Value::as_bool) == Some(true) {
                m.insert("readonly".into(), Value::Bool(true));
            }
            if obj.get("localized").and_then(Value::as_bool) == Some(true) {
                m.insert("localized".into(), Value::Bool(true));
            }
        }
        return Ok(desc);
    }

    let raw_type = obj.get("type").and_then(Value::as_str).unwrap_or("string");
    let required = obj.get("required").and_then(Value::as_bool).unwrap_or(true);

    if raw_type == "block" {
        let mut desc = block_descriptor(obj, components, stack, required)?;
        mark_not_empty(obj, &mut desc);
        return Ok(desc);
    }

    if raw_type == "union" {
        let mut desc = union_descriptor(obj, components, stack, required)?;
        if desc["type"] == "union" {
            mark_not_empty(obj, &mut desc);
        }
        return Ok(desc);
    }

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
    if obj.get("required").and_then(Value::as_bool) == Some(true) {
        desc.insert("notEmpty".into(), Value::Bool(true));
    }
    if raw_type == "text" {
        desc.insert("multiline".into(), Value::Bool(true));
    }
    copy_field_meta(obj, &mut desc);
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
        if let Some(hidden) = nested.get("hiddenKeys") {
            desc.insert("hiddenKeys".into(), hidden.clone());
        }
    } else if let Some(properties_nested) = obj.get("properties") {
        desc.insert("properties".into(), properties_nested.clone());
    }
    if let Some(collection) = obj.get("collection") {
        desc.insert("collection".into(), collection.clone());
    }
    if mapped == "array" {
        list_meta(obj, &mut desc);
    }
    Ok(Value::Object(desc))
}

/// A field the author marked `required: true` refuses empty values too, as in Pages CMS; an
/// unmarked field (required by default) only needs to be present.
fn mark_not_empty(obj: &Map<String, Value>, desc: &mut Value) {
    if obj.get("required").and_then(Value::as_bool) == Some(true) {
        if let Some(m) = desc.as_object_mut() {
            m.insert("notEmpty".into(), Value::Bool(true));
        }
    }
}

fn copy_field_meta(obj: &Map<String, Value>, desc: &mut Map<String, Value>) {
    if let Some(label) = obj.get("label") {
        if !label.is_null() {
            desc.insert("label".into(), label.clone());
        }
    }
    if let Some(description) = obj.get("description").and_then(Value::as_str) {
        desc.insert("description".into(), Value::String(description.to_string()));
    }
    // Shown for entries that leave the field out (a table cell, a filter), never written for them.
    if let Some(default) = obj.get("default").filter(|v| !v.is_null()) {
        desc.insert("default".into(), default.clone());
    }
    match obj.get("pattern") {
        Some(Value::String(pattern)) => {
            desc.insert("pattern".into(), Value::String(pattern.clone()));
        }
        Some(Value::Object(pattern)) => {
            if let Some(regex) = pattern.get("regex") {
                desc.insert("pattern".into(), regex.clone());
            }
            if let Some(message) = pattern.get("message").and_then(Value::as_str) {
                desc.insert("patternMessage".into(), Value::String(message.to_string()));
            }
        }
        _ => {}
    }
    // `language` is orso's key; `options.format` is the Pages CMS spelling of the same thing.
    let language = obj.get("language").and_then(Value::as_str).or_else(|| {
        obj.get("options")
            .and_then(|o| o.get("format"))
            .and_then(Value::as_str)
    });
    if let Some(language) = language {
        desc.insert("language".into(), Value::String(language.to_string()));
    }
    if obj.get("readonly").and_then(Value::as_bool) == Some(true) {
        desc.insert("readonly".into(), Value::Bool(true));
    }
    if obj.get("localized").and_then(Value::as_bool) == Some(true) {
        desc.insert("localized".into(), Value::Bool(true));
    }
    // A file/image field's media library: a name, or `false` to hide browse/upload.
    if let Some(media) = obj
        .get("options")
        .and_then(|o| o.get("media"))
        .filter(|v| v.is_string() || v.as_bool() == Some(false))
    {
        desc.insert("media".into(), media.clone());
    }
}

/// A list's item limits and collapsible cards: `min`/`max` → `minItems`/`maxItems`,
/// `collapsible: true | {collapsed, summary}` → `collapsed` and `summary`.
fn list_meta(obj: &Map<String, Value>, desc: &mut Map<String, Value>) {
    if let Some(min) = obj.get("min").and_then(Value::as_u64) {
        desc.insert("minItems".into(), Value::from(min));
    }
    if let Some(max) = obj.get("max").and_then(Value::as_u64) {
        desc.insert("maxItems".into(), Value::from(max));
    }
    match obj.get("collapsible") {
        Some(Value::Bool(true)) => {
            desc.insert("collapsed".into(), Value::Bool(false));
        }
        Some(Value::Object(c)) => {
            let collapsed = c.get("collapsed").and_then(Value::as_bool).unwrap_or(false);
            desc.insert("collapsed".into(), Value::Bool(collapsed));
            if let Some(summary) = c.get("summary").and_then(Value::as_str) {
                desc.insert("summary".into(), Value::String(summary.to_string()));
            }
        }
        _ => {}
    }
}

fn block_descriptor(
    obj: &Map<String, Value>,
    components: &Map<String, Value>,
    stack: &mut Vec<String>,
    required: bool,
) -> Result<Value, String> {
    let Some(blocks) = obj.get("blocks").and_then(Value::as_array) else {
        return Err("block field needs a blocks array".into());
    };
    let variants = block_variants(blocks, "type", components, stack)?;
    let mut desc = Map::new();
    desc.insert("type".into(), Value::String("array".into()));
    desc.insert("required".into(), Value::Bool(required));
    copy_field_meta(obj, &mut desc);
    list_meta(obj, &mut desc);
    desc.insert(
        "items".into(),
        json!({
            "type": "union",
            "required": true,
            "discriminator": "type",
            "variants": variants
        }),
    );
    Ok(Value::Object(desc))
}

/// One object descriptor per `{name, label?, fields}` block, its `discriminator` key fixed to
/// the block's name.
fn block_variants(
    blocks: &[Value],
    discriminator: &str,
    components: &Map<String, Value>,
    stack: &mut Vec<String>,
) -> Result<Vec<Value>, String> {
    let mut variants = Vec::new();
    for block in blocks {
        let Some(block) = block.as_object() else {
            return Err("block entries must be objects".into());
        };
        let name = block
            .get("name")
            .and_then(Value::as_str)
            .filter(|s| !s.is_empty())
            .ok_or_else(|| "each block needs a name".to_string())?;
        let fields = block.get("fields").cloned().unwrap_or_else(|| json!([]));
        let mut nested = fields_to_descriptor_inner(&fields, components, stack)?;
        if let Some(props) = nested.get_mut("properties").and_then(Value::as_object_mut) {
            props.insert(
                discriminator.into(),
                json!({ "type": "literal", "required": true, "values": [name] }),
            );
        }
        if let Some(label) = block.get("label").filter(|l| l.is_string()) {
            nested["label"] = label.clone();
        }
        variants.push(nested);
    }
    Ok(variants)
}

/// `type: union`: one object the author shapes by picking a variant. Variants are the
/// `blocks` (as on a block field) or, when there are none, the object fields under `fields`,
/// each named for its variant. The chosen variant's name is stored under `discriminator`
/// (`type` unless the field names another key). A union whose variants can't be used is shown
/// read-only with the reason, like an unknown type, so the collection still loads.
fn union_descriptor(
    obj: &Map<String, Value>,
    components: &Map<String, Value>,
    stack: &mut Vec<String>,
    required: bool,
) -> Result<Value, String> {
    let discriminator = obj
        .get("discriminator")
        .and_then(Value::as_str)
        .filter(|s| !s.is_empty())
        .unwrap_or("type");
    let field_name = obj.get("name").and_then(Value::as_str).unwrap_or("union");
    let variants = match union_variants(obj, discriminator, components, stack)? {
        Ok(variants) => variants,
        Err(reason) => {
            return Ok(json!({
                "type": "unsupported",
                "required": false,
                "reason": format!("union field {field_name:?}: {reason}")
            }));
        }
    };
    let mut desc = Map::new();
    desc.insert("type".into(), Value::String("union".into()));
    desc.insert("required".into(), Value::Bool(required));
    copy_field_meta(obj, &mut desc);
    desc.insert(
        "discriminator".into(),
        Value::String(discriminator.to_string()),
    );
    desc.insert("variants".into(), Value::Array(variants));
    Ok(Value::Object(desc))
}

/// The union's variants, or why they can't be used (the inner error). The outer error is a
/// problem inside a variant's own fields, reported as for any nested field.
fn union_variants(
    obj: &Map<String, Value>,
    discriminator: &str,
    components: &Map<String, Value>,
    stack: &mut Vec<String>,
) -> Result<Result<Vec<Value>, String>, String> {
    // Hidden like any field: not offered in the form.
    let blocks: Option<Vec<Value>> = obj.get("blocks").and_then(Value::as_array).map(|b| {
        b.iter()
            .filter(|b| b.get("hidden").and_then(Value::as_bool) != Some(true))
            .cloned()
            .collect()
    });
    let blocks = blocks.as_deref().filter(|b| !b.is_empty());
    let fields = obj
        .get("fields")
        .and_then(Value::as_array)
        .filter(|f| !f.is_empty());
    let mut variants = Vec::new();
    let mut names: Vec<String> = Vec::new();
    if let Some(blocks) = blocks {
        for block in blocks {
            let Some(name) = variant_name(block) else {
                return Ok(Err("each variant needs a name".into()));
            };
            names.push(name.to_string());
        }
        variants = block_variants(blocks, discriminator, components, stack)?;
    } else if let Some(fields) = fields {
        for field in fields {
            let Some(name) = variant_name(field) else {
                return Ok(Err("each variant needs a name".into()));
            };
            // Hidden like any field: not offered in the form.
            if field.get("hidden").and_then(Value::as_bool) == Some(true) {
                continue;
            }
            let field = field
                .as_object()
                .expect("variant_name checked it is an object");
            let mut variant = field_authoring_to_descriptor_inner(field, components, stack)?;
            if variant["type"] != "object" {
                return Ok(Err(format!("variant {name:?} must be an object field")));
            }
            if !variant["properties"].is_object() {
                variant["properties"] = json!({});
            }
            let hidden_clash = variant["hiddenKeys"]
                .as_array()
                .is_some_and(|keys| keys.iter().any(|k| k == discriminator));
            if variant["properties"].get(discriminator).is_some() || hidden_clash {
                return Ok(Err(format!(
                    "variant {name:?} has a field named {discriminator:?}, which the discriminator uses; set discriminator to another key"
                )));
            }
            variant["properties"][discriminator] =
                json!({ "type": "literal", "required": true, "values": [name] });
            variant["required"] = json!(true);
            names.push(name.to_string());
            variants.push(variant);
        }
    }
    if variants.is_empty() {
        return Ok(Err("needs variants in blocks or fields".into()));
    }
    for (i, name) in names.iter().enumerate() {
        if names[..i].contains(name) {
            return Ok(Err(format!("two variants are named {name:?}")));
        }
    }
    // A block's own field named like the discriminator would be replaced by the literal.
    if let Some(blocks) = blocks {
        for (block, name) in blocks.iter().zip(&names) {
            let clashes = block
                .get("fields")
                .and_then(Value::as_array)
                .is_some_and(|f| {
                    f.iter()
                        .any(|f| f.get("name").and_then(Value::as_str) == Some(discriminator))
                });
            if clashes {
                return Ok(Err(format!(
                    "variant {name:?} has a field named {discriminator:?}, which the discriminator uses; set discriminator to another key"
                )));
            }
        }
    }
    Ok(Ok(variants))
}

/// A variant's `name`, when it is an object with a non-empty one.
fn variant_name(variant: &Value) -> Option<&str> {
    variant
        .as_object()?
        .get("name")
        .and_then(Value::as_str)
        .filter(|s| !s.is_empty())
}

fn collection_from_config(
    cfg: &ContentCollectionConfig,
    prefix: &str,
    components: &Map<String, Value>,
) -> Result<ContentCollection, String> {
    let path = cfg.path.as_deref().unwrap_or("");
    let kind = if let Some(format) = cfg.format.as_deref() {
        shape::kind_for_format(format, cfg.kind.as_deref())?
    } else {
        cfg.kind.clone().unwrap_or_else(|| {
            if cfg.node_type == "file" {
                shape::infer_kind(path)
            } else {
                shape::infer_kind(cfg.pattern.as_deref().unwrap_or(""))
            }
        })
    };
    let default_pattern = shape::default_pattern(&kind).to_string();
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
    let view = cfg.view.as_ref().and_then(|v| serde_json::to_value(v).ok());
    let delimiters = shape::delimiters_of(cfg.delimiters.as_ref())?;
    let list = cfg.list.unwrap_or(false)
        || cfg.format.as_deref() == Some("datagrid")
        || kind == "datagrid";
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
        filename: cfg.filename.clone(),
        preview,
        create: cfg.create.clone(),
        operations: ContentOps::resolve(&cfg.node_type, cfg.operations.as_ref()),
        list,
        // A tree is browsed by folder, so it lists nested entries unless told not to.
        subfolders: cfg
            .subfolders
            .unwrap_or(cfg.view.as_ref().and_then(|v| v.layout.as_deref()) == Some("tree")),
        exclude: cfg.exclude.clone().unwrap_or_default(),
        format: cfg.format.clone(),
        delimiters,
        from_settings: true,
        i18n: None,
        allow_custom_message: false,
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
        .map(|c: &ContentNode| {
            let mut out = collection_from_config(c, prefix, &settings.components)?;
            if let Some(value) = &c.i18n {
                out.i18n = Some(
                    super::i18n::collection_config(settings.i18n.as_ref(), value)
                        .map_err(|message| format!("{:?} {message}", c.name))?,
                );
            }
            out.allow_custom_message =
                super::commit_message::resolve_commit(&settings.commit, c.commit.as_ref())
                    .allows_custom_message();
            Ok(out)
        })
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
    use crate::settings;
    let file = settings::settings_file(project_root);
    let path = project_root.join(file);
    let text = match std::fs::read_to_string(&path) {
        Ok(text) => text,
        Err(e) if e.kind() == std::io::ErrorKind::NotFound => {
            return Ok(settings::ProjectSettings::defaults());
        }
        Err(e) => {
            return Err(ApiError::badreq(format!("{file}: could not be read: {e}"))
                .with_reason("invalid_settings"));
        }
    };
    let raw: Value = match settings::parse_source(file, &text) {
        Ok(v) => v,
        Err(message) => {
            return Err(
                ApiError::badreq(format!("{file}: {message}")).with_reason("invalid_settings")
            );
        }
    };
    let Some(map) = raw.as_object() else {
        return Err(
            ApiError::badreq(format!("{file}: must be a map of settings"))
                .with_reason("invalid_settings"),
        );
    };
    let has_content = map
        .get("content")
        .and_then(Value::as_array)
        .is_some_and(|a| !a.is_empty());
    match settings::validate(project_root, map) {
        Ok(s) => Ok(s),
        Err(errors) if has_content || errors.contains_key("content") => {
            Err(ApiError::badreq(settings::describe(project_root, &errors))
                .with_reason("invalid_settings"))
        }
        Err(_) => Ok(settings::ProjectSettings::defaults()),
    }
}

/// The sidebar, in the order `content` gives: a group is a heading over its own entries.
fn nav_from_settings(nodes: &[ContentNode]) -> Vec<ContentNavNode> {
    nodes
        .iter()
        .map(|n| ContentNavNode {
            name: n.name.clone(),
            label: n.label.clone(),
            node_type: n.node_type.clone(),
            icon: n.icon.clone(),
            children: n.is_group().then(|| nav_from_settings(n.children())),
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
            icon: None,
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
        project_root.join(crate::settings::settings_file(project_root))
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
            ApiError::badreq(format!(
                "{}: {message}",
                crate::settings::settings_file(project_root)
            ))
            .with_reason("invalid_settings")
        })?;
        let collections = finish(built);
        let nav = nav_from_settings(&settings.content);
        (collections, nav)
    } else {
        let collections = finish(manifest(&site, &prefix).await);
        let nav = nav_from_collections(&collections);
        (collections, nav)
    };
    CATALOG.lock().unwrap_or_else(|p| p.into_inner()).insert(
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
    collection: &ContentCollection,
    paths: &[String],
) -> Map<String, Value> {
    let kind = collection.kind.as_str();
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
    let entry = collection.parse_source(
        String::new(),
        String::new(),
        rel.to_string(),
        source,
        String::new(),
    );
    // Invalid / empty parse → empty values (still list the row). Arrays (list files) have no columns.
    let values = if entry.fields.is_object() {
        project_values(&entry.fields, paths)
    } else {
        Map::new()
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
    let files = match &c.i18n {
        Some(i18n) => translated_files(root, base, pattern, c.subfolders, &c.exclude, i18n).await?,
        None => collect_files(root, base, pattern, c.subfolders, &c.exclude).await?,
    };
    Ok(files
        .into_iter()
        .map(|(id, path)| {
            let values = cached_values(root, &path, c, &paths);
            ContentEntrySummary {
                collection: c.name.clone(),
                id,
                path,
                kind: c.kind.clone(),
                values,
            }
        })
        .collect())
}

async fn collect_files(
    root: &Path,
    base: &str,
    pattern: &str,
    subfolders: bool,
    exclude: &[String],
) -> Result<Vec<(String, String)>, ApiError> {
    let mut out = Vec::new();
    let mut stack = vec![base.to_string()];
    let recursive = subfolders || pattern.starts_with("**/");
    let mut first = true;
    while let Some(dir) = stack.pop() {
        let tree = match fs::tree(root, &dir).await {
            Ok(v) => v,
            Err(e) if first && e.code == crate::error::ErrorCode::Enoent => return Ok(vec![]),
            Err(e) => return Err(e),
        };
        first = false;
        for entry in tree {
            if entry.kind == fs::EntryKind::Dir {
                if recursive {
                    stack.push(entry.path);
                }
                continue;
            }
            if entry.kind != fs::EntryKind::File {
                continue;
            }
            let rel = entry
                .path
                .strip_prefix(base)
                .unwrap_or(&entry.path)
                .trim_start_matches('/');
            if shape::listed(rel, pattern, subfolders, exclude) {
                out.push((shape::id_of(rel), entry.path));
            }
        }
    }
    Ok(out)
}
/// A translated collection's entries: its default-language files, named as if untranslated.
async fn translated_files(
    root: &Path,
    base: &str,
    pattern: &str,
    subfolders: bool,
    exclude: &[String],
    i18n: &CollectionI18n,
) -> Result<Vec<(String, String)>, ApiError> {
    let scan = i18n.scan_base(base);
    let mut out = Vec::new();
    let mut stack = vec![scan];
    let mut first = true;
    while let Some(dir) = stack.pop() {
        let tree = match fs::tree(root, &dir).await {
            Ok(v) => v,
            Err(e) if first && e.code == crate::error::ErrorCode::Enoent => return Ok(vec![]),
            Err(e) => return Err(e),
        };
        first = false;
        for entry in tree {
            match entry.kind {
                fs::EntryKind::Dir => stack.push(entry.path),
                fs::EntryKind::File => {
                    let Some((rel, locale)) = i18n.classify(base, &entry.path) else {
                        continue;
                    };
                    if locale == i18n.default && shape::listed(&rel, pattern, subfolders, exclude) {
                        out.push((shape::id_of(&rel), entry.path));
                    }
                }
            }
        }
    }
    Ok(out)
}

/// The entry's path relative to the collection folder, untranslated (`about.md`), from its
/// default-language file's path.
pub(crate) fn entry_rel(c: &ContentCollection, default_path: &str) -> Option<String> {
    let base = c.loader["base"].as_str().unwrap_or_default();
    c.i18n
        .as_ref()?
        .classify(base, default_path)
        .map(|(rel, _)| rel)
}

/// Path of `locale`'s file of the entry at `rel` (see [`entry_rel`]). Refuses a language the
/// collection does not have.
pub(crate) fn locale_path(
    c: &ContentCollection,
    rel: &str,
    locale: &str,
) -> Result<String, ApiError> {
    let i18n = c
        .i18n
        .as_ref()
        .ok_or_else(|| ApiError::badreq(format!("{} is not translated", c.name)))?;
    if !i18n.locales.iter().any(|l| l == locale) {
        return Err(
            ApiError::badreq(format!("{} has no language {locale:?}", c.name))
                .with_reason("invalid_locale"),
        );
    }
    let base = c.loader["base"].as_str().unwrap_or_default();
    let path = i18n.path_for(base, rel, locale);
    if path.split('/').any(super::i18n::version_control) {
        return Err(super::mutation::unsafe_path(
            "content path enters version-control metadata",
        ));
    }
    Ok(path)
}

/// Mark `entry` as `locale`'s file of the entry at `rel` and list which languages exist.
pub(crate) fn with_translations(
    root: &Path,
    c: &ContentCollection,
    rel: &str,
    locale: &str,
    mut entry: ContentEntry,
) -> ContentEntry {
    let Some(i18n) = c.i18n.as_ref() else {
        return entry;
    };
    let base = c.loader["base"].as_str().unwrap_or_default();
    entry.translations = Some(
        i18n.locales
            .iter()
            .map(|l| Translation {
                locale: l.clone(),
                exists: std::fs::symlink_metadata(root.join(i18n.path_for(base, rel, l)))
                    .is_ok_and(|m| m.is_file()),
            })
            .collect(),
    );
    entry.locale = Some(locale.to_string());
    entry
}

pub async fn list_entries(root: &Path, name: &str) -> Result<Vec<ContentEntrySummary>, ApiError> {
    entries(root, &collection(root, name).await?).await
}
pub async fn read_entry(
    project_root: &Path,
    collection_name: &str,
    id: &str,
) -> Result<ContentEntry, ApiError> {
    read_entry_in(project_root, collection_name, id, None).await
}

/// [`read_entry`] in `locale` (the default when `None`) for a translated collection.
pub async fn read_entry_in(
    project_root: &Path,
    collection_name: &str,
    id: &str,
    locale: Option<&str>,
) -> Result<ContentEntry, ApiError> {
    let c = collection(project_root, collection_name).await?;
    if locale.is_some() && c.i18n.is_none() {
        return Err(ApiError::badreq(format!("{} is not translated", c.name)));
    }
    let e = entries(project_root, &c)
        .await?
        .into_iter()
        .find(|e| e.id == id)
        .ok_or_else(|| ApiError::enoent("no such content entry"))?;
    let default_locale = c.i18n.as_ref().map(|i| i.default.clone());
    let locale = locale.map(str::to_string).or(default_locale);
    let rel = entry_rel(&c, &e.path).unwrap_or_default();
    let path = match &locale {
        Some(l) => locale_path(&c, &rel, l)?,
        None => e.path.clone(),
    };
    let source = fs::read_file(project_root, &path)
        .await
        .map_err(|e| match e.code {
            crate::error::ErrorCode::Enoent => {
                ApiError::enoent("this entry has no translation in that language")
            }
            _ => e,
        })?
        .content
        .ok_or_else(|| ApiError::badreq("content entry is not UTF-8"))?;
    let branch = current_branch(project_root).await?;
    let entry = c.parse_source(e.collection, e.id, path, source, branch);
    Ok(match &locale {
        Some(l) => with_translations(project_root, &c, &rel, l, entry),
        None => entry,
    })
}
/// The checked-out branch name (empty when detached).
pub(crate) async fn current_branch(project_root: &Path) -> Result<String, ApiError> {
    let output = crate::git::command()?
        .args(["branch", "--show-current"])
        .current_dir(project_root)
        .output()
        .await?;
    Ok(String::from_utf8_lossy(&output.stdout).trim().to_string())
}
pub(crate) fn hash(source: &str) -> String {
    format!("{:x}", Sha256::digest(source.as_bytes()))
}
impl ContentCollection {
    /// Parse `source` with this collection's format and delimiters.
    pub(crate) fn parse_source(
        &self,
        collection: String,
        id: String,
        path: String,
        source: String,
        branch: String,
    ) -> ContentEntry {
        let delimiters = self
            .delimiters
            .as_ref()
            .map(|(open, close)| (open.as_str(), close.as_str()));
        parsed_entry(
            collection,
            id,
            path,
            &self.kind,
            self.format.as_deref(),
            delimiters,
            source,
            branch,
        )
    }
}

pub(crate) fn build_entry(
    collection: String,
    id: String,
    path: String,
    kind: &str,
    source: String,
    branch: String,
) -> ContentEntry {
    parsed_entry(collection, id, path, kind, None, None, source, branch)
}

#[allow(clippy::too_many_arguments)]
fn parsed_entry(
    collection: String,
    id: String,
    path: String,
    kind: &str,
    format: Option<&str>,
    delimiters: Option<(&str, &str)>,
    source: String,
    branch: String,
) -> ContentEntry {
    let (fields, body) = shape::parse_document(kind, format, delimiters, &source);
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
        locale: None,
        translations: None,
    }
}

#[cfg(test)]
mod field_descriptor_tests {
    use super::*;

    #[tokio::test]
    async fn current_branch_runs_the_process_wide_git() {
        let tmp = tempfile::tempdir().unwrap();
        let dir = tmp.path();
        let out = std::process::Command::new("git")
            .args(["init", "-q", "-b", "drafts"])
            .current_dir(dir)
            .output()
            .unwrap();
        assert!(out.status.success());
        let fake = crate::git::fake::FakeGit::new();
        let git_bin = crate::git::test_override(crate::git::GitBin::Managed(fake.launcher.clone()));

        let branch = current_branch(dir).await.unwrap();

        drop(git_bin);
        assert_eq!(branch, "drafts");
        assert!(
            fake.ran(dir, "branch --show-current"),
            "{:?}",
            fake.calls_in(dir)
        );
    }

    #[test]
    fn hidden_fields_leave_the_form_but_are_named_as_hidden_keys() {
        let fields = json!([
            { "name": "title", "type": "string" },
            { "name": "legacyId", "type": "number", "hidden": true },
            { "name": "seo", "type": "object", "fields": [
                { "name": "title", "type": "string" },
                { "name": "tracking", "type": "string", "hidden": true }
            ] }
        ]);
        let desc = fields_to_descriptor(&fields, &Map::new()).unwrap();
        assert!(desc["properties"].get("legacyId").is_none());
        assert_eq!(desc["hiddenKeys"], json!(["legacyId"]));
        assert_eq!(desc["properties"]["seo"]["hiddenKeys"], json!(["tracking"]));
        assert!(desc["properties"]["seo"]["properties"]
            .get("tracking")
            .is_none());
    }

    #[test]
    fn only_declared_required_refuses_empty_values() {
        let mut components = Map::new();
        components.insert("seo".into(), json!({ "type": "string", "required": true }));
        let fields = json!([
            { "name": "title", "type": "string", "required": true },
            { "name": "summary", "type": "string" },
            { "name": "note", "type": "string", "required": false },
            { "name": "seoTitle", "component": "seo" },
            { "name": "seoOptional", "component": "seo", "required": false }
        ]);
        let desc = fields_to_descriptor(&fields, &components).unwrap();
        let p = &desc["properties"];
        assert_eq!(p["title"]["notEmpty"], true);
        assert!(p["summary"].get("notEmpty").is_none());
        assert!(p["note"].get("notEmpty").is_none());
        assert_eq!(p["seoTitle"]["notEmpty"], true);
        assert!(p["seoOptional"].get("notEmpty").is_none());
        assert_eq!(p["seoOptional"]["required"], false);
    }

    #[test]
    fn pattern_object_gives_regex_and_message() {
        let fields = json!([{ "name": "sku", "type": "string",
            "pattern": { "regex": "^[A-Z]+$", "message": "Capitals only" } }]);
        let desc = fields_to_descriptor(&fields, &Map::new()).unwrap();
        assert_eq!(desc["properties"]["sku"]["pattern"], "^[A-Z]+$");
        assert_eq!(desc["properties"]["sku"]["patternMessage"], "Capitals only");
    }

    fn field(fields: Value) -> Value {
        let desc = fields_to_descriptor(&fields, &Map::new()).unwrap();
        let name = fields[0]["name"].as_str().unwrap().to_string();
        desc["properties"][name].clone()
    }

    #[test]
    fn list_true_is_an_array_of_the_field() {
        let listed = field(json!([{ "name": "tags", "type": "string", "list": true }]));
        let flat =
            field(json!([{ "name": "tags", "type": "array", "items": { "type": "string" } }]));
        assert_eq!(listed["type"], "array");
        assert_eq!(listed["items"]["type"], "string");
        assert_eq!(listed, flat);
    }

    #[test]
    fn list_object_gives_limits_and_collapsible_summary() {
        let listed = field(json!([{
            "name": "faq", "label": "FAQ", "type": "object",
            "list": { "min": 1, "max": 3, "collapsible": { "collapsed": true, "summary": "{index}. {fields.question}" } },
            "fields": [{ "name": "question", "type": "string" }]
        }]));
        assert_eq!(listed["type"], "array");
        assert_eq!(listed["label"], "FAQ");
        assert_eq!(listed["minItems"], 1);
        assert_eq!(listed["maxItems"], 3);
        assert_eq!(listed["collapsed"], true);
        assert_eq!(listed["summary"], "{index}. {fields.question}");
        assert_eq!(listed["items"]["type"], "object");
        assert!(listed["items"].get("label").is_none());
        assert_eq!(listed["items"]["properties"]["question"]["type"], "string");
    }

    #[test]
    fn array_spelling_with_min_max_matches_the_list_spelling() {
        let listed = field(json!([{
            "name": "faq", "type": "object",
            "list": { "min": 1, "max": 3, "collapsible": { "collapsed": false, "summary": "{fields.q}" } },
            "fields": [{ "name": "q", "type": "string" }]
        }]));
        let flat = field(json!([{
            "name": "faq", "type": "array", "min": 1, "max": 3,
            "collapsible": { "collapsed": false, "summary": "{fields.q}" },
            "items": { "type": "object", "fields": [{ "name": "q", "type": "string" }] }
        }]));
        assert_eq!(listed, flat);
    }

    #[test]
    fn a_listed_component_is_an_array_of_the_component() {
        let mut components = Map::new();
        components.insert(
            "link".into(),
            json!({ "type": "object", "fields": [{ "name": "url", "type": "string" }] }),
        );
        let desc = fields_to_descriptor(
            &json!([{ "name": "links", "component": "link", "list": true }]),
            &components,
        )
        .unwrap();
        assert_eq!(desc["properties"]["links"]["type"], "array");
        assert_eq!(
            desc["properties"]["links"]["items"]["properties"]["url"]["type"],
            "string"
        );
    }

    #[test]
    fn options_object_matches_the_flat_keys() {
        let nested = field(
            json!([{ "name": "kind", "type": "select", "options": { "values": ["a", "b"] } }]),
        );
        let flat = field(json!([{ "name": "kind", "type": "select", "values": ["a", "b"] }]));
        assert_eq!(nested, flat);
        assert_eq!(nested["values"], json!(["a", "b"]));

        let nested = field(
            json!([{ "name": "author", "type": "reference", "options": { "collection": "authors" } }]),
        );
        let flat =
            field(json!([{ "name": "author", "type": "reference", "collection": "authors" }]));
        assert_eq!(nested, flat);
        assert_eq!(nested["collection"], "authors");

        let nested =
            field(json!([{ "name": "snippet", "type": "code", "options": { "format": "ts" } }]));
        assert_eq!(nested["language"], "ts");
    }

    #[test]
    fn file_field_options_media_is_passed_to_the_descriptor() {
        let named = field(json!([{
            "name": "brochure",
            "type": "file",
            "options": { "media": "docs" }
        }]));
        assert_eq!(named["media"], "docs");
        let off = field(json!([{
            "name": "link",
            "type": "file",
            "options": { "media": false }
        }]));
        assert_eq!(off["media"], false);
        let plain = field(json!([{ "name": "path", "type": "file" }]));
        assert!(plain.get("media").is_none(), "{plain}");
    }

    /// Each variant's name, as its discriminator literal says it.
    fn variant_names(union: &Value) -> Vec<Value> {
        let key = union["discriminator"].as_str().unwrap();
        union["variants"]
            .as_array()
            .unwrap()
            .iter()
            .map(|v| v["properties"][key]["values"][0].clone())
            .collect()
    }

    #[test]
    fn union_with_blocks_gives_one_variant_per_block_keyed_by_type() {
        let union = field(json!([{ "name": "hero", "type": "union", "blocks": [
            { "name": "image", "fields": [{ "name": "src", "type": "string" }] },
            { "name": "video", "label": "Video", "fields": [{ "name": "url", "type": "string" }] }
        ] }]));
        assert_eq!(union["type"], "union");
        assert_eq!(union["discriminator"], "type");
        assert_eq!(variant_names(&union), vec![json!("image"), json!("video")]);
        let video = &union["variants"][1];
        assert_eq!(video["properties"]["url"]["type"], "string");
        assert_eq!(
            video["properties"]["type"],
            json!({ "type": "literal", "required": true, "values": ["video"] })
        );
        assert_eq!(video["label"], "Video");
        assert!(union["variants"][0]["properties"].get("url").is_none());
    }

    #[test]
    fn union_with_fields_gives_one_variant_per_object_field() {
        let union = field(json!([{ "name": "hero", "type": "union", "fields": [
            { "name": "image", "type": "object", "fields": [{ "name": "src", "type": "image" }] },
            { "name": "video", "type": "object", "fields": [{ "name": "url", "type": "string" }] }
        ] }]));
        assert_eq!(union["type"], "union");
        assert_eq!(union["discriminator"], "type");
        assert_eq!(variant_names(&union), vec![json!("image"), json!("video")]);
        assert_eq!(union["variants"][0]["properties"]["src"]["type"], "image");
        assert_eq!(
            union["variants"][1]["properties"]["type"],
            json!({ "type": "literal", "required": true, "values": ["video"] })
        );
        assert!(union["variants"][1]["properties"].get("src").is_none());
        assert!(union.get("properties").is_none());
        let labelled = field(json!([{ "name": "hero", "type": "union", "fields": [
            { "name": "video", "label": "Video clip", "type": "object", "fields": [] }
        ] }]));
        assert_eq!(labelled["variants"][0]["label"], "Video clip");
    }

    #[test]
    fn union_discriminator_can_be_renamed() {
        let union = field(
            json!([{ "name": "hero", "type": "union", "discriminator": "kind",
            "blocks": [{ "name": "video", "fields": [{ "name": "url", "type": "string" }] }] }]),
        );
        assert_eq!(union["discriminator"], "kind");
        assert_eq!(variant_names(&union), vec![json!("video")]);
        assert!(union["variants"][0]["properties"].get("type").is_none());
    }

    #[test]
    fn union_keeps_its_field_meta() {
        let union = field(json!([{ "name": "hero", "type": "union", "label": "Hero",
            "required": false, "readonly": true,
            "blocks": [{ "name": "video", "fields": [] }] }]));
        assert_eq!(union["label"], "Hero");
        assert_eq!(union["required"], false);
        assert_eq!(union["readonly"], true);
        assert_eq!(variant_names(&union), vec![json!("video")]);
    }

    #[test]
    fn listed_union_is_a_list_of_the_union() {
        let listed = field(
            json!([{ "name": "media", "type": "union", "list": { "min": 1, "max": 4 },
            "blocks": [{ "name": "video", "fields": [{ "name": "url", "type": "string" }] }] }]),
        );
        assert_eq!(listed["type"], "array");
        assert_eq!(listed["minItems"], 1);
        assert_eq!(listed["maxItems"], 4);
        assert_eq!(listed["items"]["type"], "union");
        assert_eq!(variant_names(&listed["items"]), vec![json!("video")]);
    }

    #[test]
    fn union_without_variants_is_shown_read_only() {
        for hero in [
            json!({ "name": "hero", "type": "union" }),
            json!({ "name": "hero", "type": "union", "blocks": [] }),
            json!({ "name": "hero", "type": "union", "fields": [] }),
        ] {
            let union = field(json!([hero]));
            assert_eq!(union["type"], "unsupported", "{hero}");
            assert_eq!(union["required"], false);
            assert!(union["reason"].as_str().unwrap().contains("variants"));
        }
    }

    /// A union `orso.yml` gets wrong is shown read-only with the reason; the collection (and
    /// every other one) still loads.
    fn read_only_reason(hero: Value) -> String {
        let desc = fields_to_descriptor(&json!([hero]), &Map::new())
            .expect("a bad union must not stop the collection loading");
        let union = &desc["properties"]["hero"];
        assert_eq!(union["type"], "unsupported", "{union}");
        assert_eq!(union["required"], false);
        union["reason"].as_str().unwrap().to_string()
    }

    #[test]
    fn union_with_a_variant_that_is_not_an_object_is_shown_read_only() {
        let reason = read_only_reason(json!({ "name": "hero", "type": "union", "fields": [
            { "name": "video", "type": "object", "fields": [{ "name": "url", "type": "string" }] },
            { "name": "caption", "type": "string" }
        ] }));
        assert!(reason.contains("\"caption\""), "{reason}");
        let reason = read_only_reason(
            json!({ "name": "hero", "type": "union", "fields": [{ "type": "object" }] }),
        );
        assert!(reason.contains("name"), "{reason}");
        let reason =
            read_only_reason(json!({ "name": "hero", "type": "union", "fields": ["video"] }));
        assert!(reason.contains("hero"), "{reason}");
    }

    #[test]
    fn union_with_duplicate_variant_names_is_shown_read_only() {
        let reason = read_only_reason(json!({ "name": "hero", "type": "union", "blocks": [
            { "name": "video", "fields": [] },
            { "name": "video", "fields": [{ "name": "url", "type": "string" }] }
        ] }));
        assert!(reason.contains("\"video\""), "{reason}");
    }

    #[test]
    fn union_variant_field_named_like_the_discriminator_is_shown_read_only() {
        let reason = read_only_reason(json!({ "name": "hero", "type": "union", "fields": [
            { "name": "link", "type": "object", "fields": [
                { "name": "type", "type": "select", "values": ["internal", "external"] }
            ] }
        ] }));
        assert!(reason.contains("discriminator"), "{reason}");
    }

    #[test]
    fn union_variant_hidden_field_named_like_the_discriminator_is_shown_read_only() {
        let reason = read_only_reason(json!({ "name": "hero", "type": "union", "fields": [
            { "name": "link", "type": "object", "fields": [
                { "name": "type", "type": "string", "hidden": true }
            ] }
        ] }));
        assert!(reason.contains("discriminator"), "{reason}");
    }

    #[test]
    fn listed_union_reason_names_the_field() {
        let listed = field(json!([{ "name": "media", "type": "union", "list": true }]));
        assert_eq!(listed["items"]["type"], "unsupported");
        let reason = listed["items"]["reason"].as_str().unwrap();
        assert!(reason.contains("\"media\""), "{reason}");
    }

    #[test]
    fn union_object_variant_without_fields_has_only_its_name() {
        let union = field(json!([{ "name": "hero", "type": "union", "fields": [
            { "name": "none", "type": "object" },
            { "name": "video", "type": "object", "fields": [{ "name": "url", "type": "string" }] }
        ] }]));
        assert_eq!(variant_names(&union), vec![json!("none"), json!("video")]);
        let none = union["variants"][0]["properties"].as_object().unwrap();
        assert_eq!(none.keys().collect::<Vec<_>>(), vec!["type"]);
    }

    #[test]
    fn union_prefers_blocks_and_falls_back_to_fields() {
        let both = json!([{ "name": "hero", "type": "union",
            "blocks": [{ "name": "image", "fields": [] }],
            "fields": [{ "name": "video", "type": "object", "fields": [] }] }]);
        assert_eq!(variant_names(&field(both)), vec![json!("image")]);
        let empty_blocks = json!([{ "name": "hero", "type": "union", "blocks": [],
            "fields": [{ "name": "video", "type": "object", "fields": [] }] }]);
        assert_eq!(variant_names(&field(empty_blocks)), vec![json!("video")]);
    }

    #[test]
    fn union_skips_hidden_variants() {
        let union = field(json!([{ "name": "hero", "type": "union", "fields": [
            { "name": "legacy", "type": "object", "hidden": true, "fields": [] },
            { "name": "video", "type": "object", "fields": [] }
        ] }]));
        assert_eq!(variant_names(&union), vec![json!("video")]);
        let union = field(json!([{ "name": "hero", "type": "union", "blocks": [
            { "name": "legacy", "hidden": true, "fields": [] },
            { "name": "video", "fields": [] }
        ] }]));
        assert_eq!(variant_names(&union), vec![json!("video")]);
    }

    #[test]
    fn color_is_a_known_type() {
        let color = field(json!([{ "name": "accent", "type": "color", "label": "Accent" }]));
        assert_eq!(color["type"], "color");
        assert_eq!(color["label"], "Accent");
        // An unknown type is not passed through: it is shown read-only.
        let unknown = field(json!([{ "name": "accent", "type": "colour-wheel" }]));
        assert_eq!(unknown["type"], "unsupported");
    }

    #[test]
    fn multiple_stores_a_list_of_choices() {
        let nested = field(
            json!([{ "name": "tags", "type": "select", "required": false,
            "options": { "values": ["news", "guide"], "multiple": true } }]),
        );
        let flat = field(
            json!([{ "name": "tags", "type": "select", "required": false,
            "values": ["news", "guide"], "multiple": true }]),
        );
        assert_eq!(nested, flat);
        assert_eq!(nested["type"], "array");
        assert_eq!(nested["required"], false);
        assert_eq!(nested["items"]["type"], "enum");
        assert_eq!(nested["items"]["values"], json!(["news", "guide"]));

        let refs = field(json!([{ "name": "authors", "type": "reference",
            "options": { "collection": "people", "multiple": true } }]));
        assert_eq!(refs["type"], "array");
        assert_eq!(refs["items"]["type"], "reference");
        assert_eq!(refs["items"]["collection"], "people");
    }
}

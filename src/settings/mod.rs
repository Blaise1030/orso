//! Per-project settings from `orso.yml` (or the older `orso.json`) at the repo root.
//!
//! A project uses `orso.yml` when it exists, else `orso.json`; a new file is written as
//! `orso.yml`. Both hold the same document: YAML is parsed into the same JSON value.
//!
//! The file and every field are optional. Missing fields fall back to the
//! defaults, empty strings mean "unset", and validation reports per-field
//! errors so the UI can point at the broken field.
//!
//! `http` holds the `/api/settings` and `/api/setup/*` routes, re-exported as
//! `crate::http::settings` and `crate::http::setup`.

pub mod http;

use crate::content::catalog;
use crate::content::lifecycle::{Journal, Undo};
use crate::content::mutation::{
    emit_checkpoint, lock_for, project_root, read_current, require_content_change, resolve, stale,
    write_atomic,
};
use crate::{error::ApiError, git, state::AppState};
use serde::{Deserialize, Serialize};
use serde_json::{json, Map, Value};
use std::collections::BTreeMap;
use std::os::unix::fs::PermissionsExt;
use std::path::{Path, PathBuf};

/// The settings file a new project gets, and the one read first.
pub const SETTINGS_YAML: &str = "orso.yml";
/// The older JSON settings file, still read when there is no `orso.yml`.
pub const SETTINGS_JSON: &str = "orso.json";
/// Settings file names in the order they are looked for.
pub const SETTINGS_FILES: [&str; 2] = [SETTINGS_YAML, SETTINGS_JSON];
/// The `# yaml-language-server` line that points editors at the schema from a YAML file.
pub const YAML_SCHEMA_COMMENT: &str = "# yaml-language-server: $schema=./schemas/orso.schema.json";

/// The settings file this project uses: the first of [`SETTINGS_FILES`] that exists, else
/// [`SETTINGS_YAML`] (where a new file goes).
pub fn settings_file(project: &Path) -> &'static str {
    SETTINGS_FILES
        .into_iter()
        .find(|name| std::fs::symlink_metadata(project.join(name)).is_ok())
        .unwrap_or(SETTINGS_YAML)
}

/// Whether the project has a settings file at all.
pub fn has_settings_file(project: &Path) -> bool {
    SETTINGS_FILES
        .iter()
        .any(|name| project.join(name).is_file())
}

fn is_yaml(file: &str) -> bool {
    file.ends_with(".yml") || file.ends_with(".yaml")
}

/// Parse a settings file's text as its format (YAML for `.yml`, else JSON). The error is the
/// message shown for the whole file, e.g. "invalid YAML: …".
pub fn parse_source(file: &str, text: &str) -> Result<Value, String> {
    if is_yaml(file) {
        if text.trim().is_empty() {
            return Ok(Value::Object(Map::new()));
        }
        serde_yaml::from_str::<Value>(text).map_err(|e| format!("invalid YAML: {e}"))
    } else {
        serde_json::from_str::<Value>(text).map_err(|e| format!("invalid JSON: {e}"))
    }
}

/// A settings document as text in `file`'s format, ending in a newline.
pub fn render_source(file: &str, value: &Value) -> Result<String, String> {
    if is_yaml(file) {
        let body = serde_yaml::to_string(value).map_err(|e| e.to_string())?;
        Ok(if body.trim() == "{}" {
            "{}\n".to_string()
        } else {
            body
        })
    } else {
        serde_json::to_string_pretty(value)
            .map(|s| format!("{s}\n"))
            .map_err(|e| e.to_string())
    }
}

/// The project's settings file name and text; `None` when there is none or it can't be read.
fn read_raw(project: &Path) -> Option<(&'static str, String)> {
    let file = settings_file(project);
    std::fs::read_to_string(project.join(file))
        .ok()
        .map(|text| (file, text))
}
/// Canonical JSON Schema for `orso.json`, shipped in the repo and copied next to a
/// project's `orso.json` by `orso init` (see [`SCHEMA_REF`]).
pub const SCHEMA_PATH: &str = "schemas/orso.schema.json";
/// The `$schema` value written into starter `orso.json` files: the schema file sits in
/// `schemas/` under the same repo root as `orso.json`.
pub const SCHEMA_REF: &str = "./schemas/orso.schema.json";
/// The schema document itself, embedded so `orso init` can ship it and tests can keep
/// it in sync with the validation below.
pub const SCHEMA_JSON: &str = include_str!("../../schemas/orso.schema.json");
pub const HOST: &str = "127.0.0.1";

/// Default `orso.json` `install` when the field is omitted (and for `orso init`).
pub const DEFAULT_INSTALL: &str = "npm install --no-audit --no-fund --no-progress";
/// Default `orso.json` `dev` when the field is omitted (and for `orso init`).
pub const DEFAULT_DEV: &str = "npm run dev -- --port {port} --host {host} --ignore-lock";
/// Labels on orso's pull requests when `orso.json` sets no `prLabels`.
pub const DEFAULT_PR_LABELS: &[&str] = &["orso"];
/// GitHub refuses label names longer than this.
const MAX_LABEL_CHARS: usize = 50;

/// How Publish merges a change's pull request (`orso.json` `mergeMethod`).
///
/// Squash is the default: orso checkpoints every assistant turn, so a merge commit would land
/// each of those `checkpoint: …` commits on `main`. Rebase is deliberately not offered: it
/// rewrites the change's commits, so they would never match what is on `main`.
#[derive(Debug, Clone, Copy, Default, PartialEq, Eq, Serialize)]
#[serde(rename_all = "lowercase")]
pub enum MergeMethod {
    #[default]
    Squash,
    Merge,
}

impl MergeMethod {
    /// The `merge_method` value GitHub's merge endpoint takes.
    pub fn as_str(self) -> &'static str {
        match self {
            Self::Squash => "squash",
            Self::Merge => "merge",
        }
    }

    fn parse(raw: &str) -> Option<Self> {
        match raw {
            "squash" => Some(Self::Squash),
            "merge" => Some(Self::Merge),
            _ => None,
        }
    }
}

/// Commit message settings (`settings.commit` or per-node `commit`), as in Pages CMS.
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize, Default)]
#[serde(rename_all = "camelCase")]
pub struct CommitSettings {
    /// Pages CMS `app` | `user`. Accepted for compatibility; orso ignores it.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub identity: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub allow_custom_message: Option<bool>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub templates: Option<CommitTemplates>,
}

impl CommitSettings {
    pub fn is_empty(&self) -> bool {
        self.identity.is_none() && self.allow_custom_message.is_none() && self.templates.is_none()
    }

    pub fn allows_custom_message(&self) -> bool {
        self.allow_custom_message.unwrap_or(false)
    }
}

/// Per-action commit message templates (`create` / `update` / `delete` / `rename`).
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize, Default)]
#[serde(rename_all = "camelCase")]
pub struct CommitTemplates {
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub create: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub update: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub delete: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub rename: Option<String>,
}

pub use crate::content::settings::{
    content_merge_default, flatten_content, ContentCollectionConfig, ContentCreate, ContentNode,
    ContentOperations, ContentView, ContentViewDefault, MediaConfig,
};

#[derive(Debug, Clone, PartialEq, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct ProjectSettings {
    pub root: String,
    pub install_dir: String,
    pub install: String,
    pub dev: String,
    /// Read leniently (a bad value falls back to the default) so a publishing setting never
    /// stops the dev server; [`publish_errors`] reports the bad value to the settings form.
    pub merge_method: MergeMethod,
    /// Read leniently, like [`pr_labels`].
    pub pr_labels: Vec<String>,
    /// CMS content collections from `orso.json`. Empty means use the Astro manifest.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub content: Vec<ContentNode>,
    /// Reusable field definitions referenced by `component` on fields.
    #[serde(default, skip_serializing_if = "Map::is_empty")]
    pub components: Map<String, Value>,
    /// When true, saves keep keys the schema does not define. Omitted means true.
    #[serde(default = "content_merge_default")]
    pub content_merge: bool,
    /// Root `i18n`: the project's languages, which translated collections inherit.
    #[serde(skip)]
    pub i18n: Option<crate::content::i18n::RootI18n>,
    /// Where uploads go (`media`). `None` keeps them next to their entry under `src/assets/`.
    /// One entry for a string/object; several for a named list.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub media: Option<Vec<MediaConfig>>,
    /// `settings.commit` (Pages CMS): templates and allowCustomMessage for content saves.
    /// `identity` is accepted and ignored — orso always commits as the signed-in user.
    #[serde(default, skip_serializing_if = "CommitSettings::is_empty")]
    pub commit: CommitSettings,
}

/// The project's media libraries, or `None` when `media` is unset or the settings don't load.
pub fn media_libraries(project: &Path) -> Option<Vec<MediaConfig>> {
    load(project).ok().and_then(|s| s.media)
}

/// The first media library (fields default to it), or `None` when `media` is unset.
pub fn media(project: &Path) -> Option<MediaConfig> {
    media_libraries(project).and_then(|libs| libs.into_iter().next())
}

/// The library named `name`, or `None` when missing.
pub fn media_named(project: &Path, name: &str) -> Option<MediaConfig> {
    media_libraries(project)?
        .into_iter()
        .find(|m| m.name == name)
}

/// Resolve a field's `options.media`: omitted → first library; a name → that library; `false` → none.
pub fn media_for_field(project: &Path, choice: Option<&Value>) -> Option<MediaConfig> {
    match choice {
        None => media(project),
        Some(Value::Bool(false)) => None,
        Some(Value::String(name)) => media_named(project, name),
        Some(_) => media(project),
    }
}

impl ProjectSettings {
    pub fn defaults() -> Self {
        Self {
            root: ".".to_string(),
            install_dir: ".".to_string(),
            install: DEFAULT_INSTALL.to_string(),
            dev: DEFAULT_DEV.to_string(),
            merge_method: MergeMethod::default(),
            pr_labels: default_pr_labels(),
            content: Vec::new(),
            components: Map::new(),
            content_merge: content_merge_default(),
            i18n: None,
            media: None,
            commit: CommitSettings::default(),
        }
    }

    pub fn site_dir(&self, project: &Path) -> PathBuf {
        join_rel(project, &self.root)
    }

    pub fn install_path(&self, project: &Path) -> PathBuf {
        join_rel(project, &self.install_dir)
    }

    pub fn dev_command(&self, port: u16) -> String {
        self.dev
            .replace("{port}", &port.to_string())
            .replace("{host}", HOST)
    }

    pub fn site_prefix(&self) -> String {
        if self.root == "." {
            String::new()
        } else {
            format!("{}/", self.root)
        }
    }
}

pub type FieldErrors = BTreeMap<String, String>;

fn join_rel(project: &Path, rel: &str) -> PathBuf {
    if rel == "." {
        project.to_path_buf()
    } else {
        project.join(rel)
    }
}

/// Normalize a relative path: `"."` or `a/b`, no `./`, no trailing `/`.
/// `.` and empty components are dropped; `..` pops a component when it can.
fn normalize_rel(raw: &str) -> String {
    let mut parts: Vec<&str> = Vec::new();
    for part in raw.split('/') {
        match part {
            "" | "." => {}
            ".." => {
                if parts.last().is_some_and(|p| *p != "..") {
                    parts.pop();
                } else {
                    parts.push(part);
                }
            }
            _ => parts.push(part),
        }
    }
    if parts.is_empty() {
        ".".to_string()
    } else {
        parts.join("/")
    }
}

fn string_field(raw: &Map<String, Value>, key: &str, errors: &mut FieldErrors) -> Option<String> {
    match raw.get(key) {
        None => None,
        Some(Value::String(s)) if s.is_empty() => None,
        Some(Value::String(s)) => Some(s.clone()),
        Some(_) => {
            errors.insert(key.to_string(), "must be a string".to_string());
            None
        }
    }
}

fn has_astro_config(dir: &Path) -> bool {
    let Ok(entries) = std::fs::read_dir(dir) else {
        return false;
    };
    entries.flatten().any(|entry| {
        entry
            .file_name()
            .to_string_lossy()
            .starts_with("astro.config.")
            && entry.path().is_file()
    })
}

/// Validate a directory field (`root`/`installDir`). Returns the normalized
/// value, or records an error under `key` and returns `None`.
fn validate_dir(
    project: &Path,
    key: &str,
    value: &str,
    explicit: bool,
    require_astro: bool,
    errors: &mut FieldErrors,
) -> Option<String> {
    if Path::new(value).is_absolute() || value.starts_with('/') {
        errors.insert(key.to_string(), "must be a relative path".to_string());
        return None;
    }
    let normalized = normalize_rel(value);
    let candidate = join_rel(project, &normalized);
    let canonical_project = match project.canonicalize() {
        Ok(p) => p,
        Err(e) => {
            errors.insert(key.to_string(), format!("project does not exist: {e}"));
            return None;
        }
    };
    let canonical = match candidate.canonicalize() {
        Ok(p) => p,
        Err(_) => {
            errors.insert(key.to_string(), "does not exist".to_string());
            return None;
        }
    };
    if !canonical.starts_with(&canonical_project) {
        errors.insert(key.to_string(), "must stay inside the project".to_string());
        return None;
    }
    if !canonical.is_dir() {
        errors.insert(key.to_string(), "must be a directory".to_string());
        return None;
    }
    if require_astro && explicit && !has_astro_config(&canonical) {
        errors.insert(
            key.to_string(),
            "must contain an astro.config.* file".to_string(),
        );
        return None;
    }
    Some(normalized)
}

pub fn validate(project: &Path, raw: &Map<String, Value>) -> Result<ProjectSettings, FieldErrors> {
    let defaults = ProjectSettings::defaults();
    let mut errors = FieldErrors::new();

    let root_raw = string_field(raw, "root", &mut errors);
    let root_explicit = root_raw.is_some();
    let root = match &root_raw {
        Some(value) => validate_dir(project, "root", value, root_explicit, true, &mut errors),
        None if errors.contains_key("root") => None,
        None => validate_dir(project, "root", &defaults.root, false, true, &mut errors),
    };

    let install_dir_raw = string_field(raw, "installDir", &mut errors);
    let install_dir = match &install_dir_raw {
        Some(value) => validate_dir(project, "installDir", value, true, false, &mut errors),
        None if errors.contains_key("installDir") => None,
        None => validate_dir(
            project,
            "installDir",
            &defaults.install_dir,
            false,
            false,
            &mut errors,
        ),
    };

    let install = match string_field(raw, "install", &mut errors) {
        Some(value) => Some(value),
        None if errors.contains_key("install") => None,
        None => Some(defaults.install.clone()),
    };

    let dev = match string_field(raw, "dev", &mut errors) {
        Some(value) => {
            if value.contains("{port}") {
                Some(value)
            } else {
                errors.insert("dev".to_string(), "must contain {port}".to_string());
                None
            }
        }
        None if errors.contains_key("dev") => None,
        None => Some(defaults.dev.clone()),
    };

    let section = crate::content::settings::parse_section(raw, &mut errors);
    let content = section.content;
    let components = section.components;
    let content_merge = section.content_merge;
    let i18n = section.i18n;
    let media = section.media;
    let commit = commit_of(raw, &mut errors);

    if !errors.is_empty() {
        return Err(errors);
    }
    Ok(ProjectSettings {
        root: root.unwrap_or(defaults.root),
        install_dir: install_dir.unwrap_or(defaults.install_dir),
        install: install.unwrap_or(defaults.install),
        dev: dev.unwrap_or(defaults.dev),
        merge_method: merge_method_of(raw),
        pr_labels: pr_labels_of(raw),
        content,
        components,
        content_merge,
        i18n,
        media,
        commit,
    })
}

/// `settings.commit` from Pages CMS. Unknown keys are ignored; bad shapes are reported.
fn commit_of(raw: &Map<String, Value>, errors: &mut FieldErrors) -> CommitSettings {
    let Some(value) = raw
        .get("settings")
        .and_then(Value::as_object)
        .and_then(|s| s.get("commit"))
        .or_else(|| raw.get("commit"))
    else {
        return CommitSettings::default();
    };
    match parse_commit_settings(value) {
        Ok(settings) => settings,
        Err(message) => {
            errors.insert("settings.commit".into(), message);
            CommitSettings::default()
        }
    }
}

/// Parse a `commit` map (`identity`, `allowCustomMessage`, `templates`).
pub fn parse_commit_settings(value: &Value) -> Result<CommitSettings, String> {
    let obj = value
        .as_object()
        .ok_or_else(|| "must be a map".to_string())?;
    let identity = match obj.get("identity") {
        None => None,
        Some(Value::String(s)) if s == "app" || s == "user" => Some(s.clone()),
        Some(Value::String(_)) => {
            return Err("identity must be \"app\" or \"user\"".into());
        }
        Some(_) => return Err("identity must be \"app\" or \"user\"".into()),
    };
    let allow_custom_message = match obj.get("allowCustomMessage") {
        None => None,
        Some(Value::Bool(b)) => Some(*b),
        Some(_) => return Err("allowCustomMessage must be a boolean".into()),
    };
    let templates = match obj.get("templates") {
        None => None,
        Some(Value::Object(map)) => Some(CommitTemplates {
            create: string_opt(map, "create")?,
            update: string_opt(map, "update")?,
            delete: string_opt(map, "delete")?,
            rename: string_opt(map, "rename")?,
        }),
        Some(_) => return Err("templates must be a map".into()),
    };
    Ok(CommitSettings {
        identity,
        allow_custom_message,
        templates,
    })
}

fn string_opt(map: &Map<String, Value>, key: &str) -> Result<Option<String>, String> {
    match map.get(key) {
        None => Ok(None),
        Some(Value::String(s)) => Ok(Some(s.clone())),
        Some(_) => Err(format!("templates.{key} must be a string")),
    }
}

/// Problems with the publishing fields (`mergeMethod`, `prLabels`), for the settings form.
/// Kept out of [`validate`]: the daemon reads these fields leniently and falls back to the
/// defaults, so a bad value must not stop the dev server the way a bad `dev` does. A save
/// still refuses it, and the form points at the field.
pub fn publish_errors(raw: &Map<String, Value>) -> FieldErrors {
    let mut errors = FieldErrors::new();
    match raw.get("mergeMethod") {
        None => {}
        Some(Value::String(s)) if s.is_empty() || MergeMethod::parse(s).is_some() => {}
        Some(_) => {
            errors.insert(
                "mergeMethod".to_string(),
                r#"must be "squash" or "merge""#.to_string(),
            );
        }
    }
    let not_a_list = || "must be a list of label names".to_string();
    match raw.get("prLabels") {
        None => {}
        Some(Value::Array(items)) if items.iter().any(|i| !i.is_string()) => {
            errors.insert("prLabels".to_string(), not_a_list());
        }
        Some(Value::Array(items))
            if items
                .iter()
                .filter_map(Value::as_str)
                .any(|l| l.trim().chars().count() > MAX_LABEL_CHARS) =>
        {
            errors.insert(
                "prLabels".to_string(),
                format!("labels must be {MAX_LABEL_CHARS} characters or fewer"),
            );
        }
        Some(Value::Array(_)) => {}
        Some(_) => {
            errors.insert("prLabels".to_string(), not_a_list());
        }
    }
    errors
}

pub fn load(project: &Path) -> Result<ProjectSettings, FieldErrors> {
    let file = settings_file(project);
    let path = project.join(file);
    let content = match std::fs::read_to_string(&path) {
        Ok(content) => content,
        Err(e) if e.kind() == std::io::ErrorKind::NotFound => {
            return Ok(ProjectSettings::defaults());
        }
        Err(e) => {
            let mut errors = FieldErrors::new();
            errors.insert("_file".to_string(), format!("could not be read: {e}"));
            return Err(errors);
        }
    };
    let value: Value = match parse_source(file, &content) {
        Ok(value) => value,
        Err(message) => {
            let mut errors = FieldErrors::new();
            errors.insert("_file".to_string(), message);
            return Err(errors);
        }
    };
    match value {
        Value::Object(map) => validate(project, &map),
        _ => {
            let mut errors = FieldErrors::new();
            errors.insert("_file".to_string(), NOT_A_MAP.to_string());
            Err(errors)
        }
    }
}

const NOT_A_MAP: &str = "must be a map of settings (a JSON object)";

#[derive(Serialize)]
#[serde(rename_all = "camelCase")]
pub struct SettingsDoc {
    pub exists: bool,
    /// The settings file name: `orso.yml`, or `orso.json` in a project that still uses it.
    pub file: String,
    /// The file's text as written, comments and layout included; empty when it is missing.
    pub source: String,
    pub settings: Map<String, Value>,
    pub defaults: ProjectSettings,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub hash: Option<String>,
    pub branch: String,
    pub errors: FieldErrors,
    /// The site folder the daemon actually uses: the validated, normalized `root`, or `.`
    /// when the file is missing or invalid (the same fallback as [`site_prefix`]).
    pub site_root: String,
}

#[derive(Deserialize)]
pub struct SaveSettings {
    pub project: String,
    pub branch: String,
    pub hash: Option<String>,
    /// The settings as a value, written in the file's format.
    #[serde(default)]
    pub settings: Map<String, Value>,
    /// The file's new text, written as is once it parses and validates; takes the place of
    /// `settings`, so comments and layout survive the save.
    #[serde(default)]
    pub source: Option<String>,
    /// The file to save as. Omitted means the project's current file. `orso.yml` on a project
    /// that uses `orso.json` converts it: `orso.yml` is written and `orso.json` removed in one
    /// checkpoint.
    #[serde(default)]
    pub file: Option<String>,
}

pub async fn read(state: &AppState, project: &str) -> Result<SettingsDoc, ApiError> {
    let root = project_root(state, project).await?;
    let file = settings_file(&root);
    let path = resolve(&root, file)?;
    let branch = catalog::current_branch(&root).await?;
    if std::fs::symlink_metadata(&path).is_err() {
        return Ok(SettingsDoc {
            exists: false,
            file: file.to_string(),
            source: String::new(),
            settings: Map::new(),
            defaults: ProjectSettings::defaults(),
            hash: None,
            branch,
            errors: FieldErrors::new(),
            site_root: ProjectSettings::defaults().root,
        });
    }
    let source = read_current(&path)?;
    let mut site_root = ProjectSettings::defaults().root;
    let (settings, errors) = match parse_source(file, &source) {
        Ok(Value::Object(map)) => {
            let mut errors = match validate(&root, &map) {
                Ok(valid) => {
                    site_root = valid.root;
                    FieldErrors::new()
                }
                Err(errors) => errors,
            };
            errors.extend(publish_errors(&map));
            (map, errors)
        }
        Ok(_) => {
            let mut errors = FieldErrors::new();
            errors.insert("_file".to_string(), NOT_A_MAP.to_string());
            (Map::new(), errors)
        }
        Err(message) => {
            let mut errors = FieldErrors::new();
            errors.insert("_file".to_string(), message);
            (Map::new(), errors)
        }
    };
    Ok(SettingsDoc {
        exists: true,
        file: file.to_string(),
        settings,
        defaults: ProjectSettings::defaults(),
        hash: Some(catalog::hash(&source)),
        source,
        branch,
        errors,
        site_root,
    })
}

pub async fn save(state: &AppState, req: SaveSettings) -> Result<SettingsDoc, ApiError> {
    let root = project_root(state, &req.project).await?;
    let lock = lock_for(&root);
    let _guard = lock.lock().await;
    require_content_change(&root, &req.branch).await?;
    let current = settings_file(&root);
    let file = match req.file.as_deref() {
        None => current,
        Some(f) if f == current => current,
        Some(SETTINGS_YAML) if current == SETTINGS_JSON => SETTINGS_YAML,
        Some(f) => {
            return Err(ApiError::badreq(format!(
                "settings can't be saved as {f}: this project uses {current}"
            )))
        }
    };
    // Converting reads the hash and old bytes from the file being replaced.
    let converting = file != current;

    // Raw text is parsed in the file's format; it must hold a map of settings.
    let settings = match &req.source {
        Some(text) => match parse_source(file, text) {
            Ok(Value::Object(map)) => map,
            Ok(_) => return Err(invalid_file(file, NOT_A_MAP.to_string())),
            Err(message) => return Err(invalid_file(file, message)),
        },
        None => req.settings.clone(),
    };
    // Empty-string known fields mean "unset": drop them before validating/writing.
    let cleaned: Map<String, Value> = settings
        .iter()
        .filter(|(k, v)| {
            !(matches!(
                k.as_str(),
                "root" | "installDir" | "install" | "dev" | "mergeMethod"
            ) && matches!(v, Value::String(s) if s.is_empty()))
        })
        .map(|(k, v)| (k.clone(), v.clone()))
        .collect();
    let mut errors = validate(&root, &cleaned).err().unwrap_or_default();
    errors.extend(publish_errors(&cleaned));
    if !errors.is_empty() {
        let details: Vec<Value> = errors
            .iter()
            .map(|(field, message)| json!({ "path": [field], "message": message }))
            .collect();
        return Err(ApiError::badreq(describe(&root, &errors))
            .with_reason("invalid_settings")
            .with_details(json!(details)));
    }
    let source = match &req.source {
        // Written as typed: comments and layout are the writer's.
        Some(text) if text.ends_with('\n') => text.clone(),
        Some(text) => format!("{text}\n"),
        None => render_source(file, &Value::Object(cleaned)).map_err(ApiError::badreq)?,
    };

    let path = resolve(&root, file)?;
    let current_path = resolve(&root, current)?;
    let (old, mode) = match (std::fs::symlink_metadata(&current_path), &req.hash) {
        (Err(_), None) => (None, 0o644),
        (Ok(meta), Some(hash)) if meta.is_file() => {
            let old = read_current(&current_path)?;
            if &catalog::hash(&old) != hash {
                return Err(stale());
            }
            // Unlike DESIGN.md, an unparseable file may be repaired here:
            // the matching hash proves the writer saw its current bytes.
            (Some(old), meta.permissions().mode() & 0o7777)
        }
        _ => return Err(stale()),
    };
    if converting && std::fs::symlink_metadata(&path).is_ok() {
        return Err(stale());
    }
    write_atomic(&path, source.as_bytes(), mode)?;
    let mut journal = Journal::default();
    if converting {
        journal.0.push(Undo::Remove(path.clone()));
        if let Some(bytes) = old {
            if let Err(e) = std::fs::remove_file(&current_path) {
                return Err(journal.fail(e.into()));
            }
            journal.0.push(Undo::Write {
                path: current_path.clone(),
                bytes,
                mode,
            });
        }
    } else {
        journal.0.push(match old {
            Some(bytes) => Undo::Write {
                path: path.clone(),
                bytes,
                mode,
            },
            None => Undo::Remove(path.clone()),
        });
    }
    let (summary, paths) = if converting {
        (
            "Moved project settings to orso.yml",
            vec![PathBuf::from(file), PathBuf::from(current)],
        )
    } else {
        ("Updated project settings", vec![PathBuf::from(file)])
    };
    let checkpoint = match git::checkpoint_paths(&root, summary, &paths).await {
        Ok(cp) => cp,
        Err(e) => return Err(journal.fail(e)),
    };
    emit_checkpoint(state, &req.project, checkpoint);
    read(state, &req.project).await
}

fn invalid_file(file: &str, message: String) -> ApiError {
    ApiError::badreq(format!("{file}: {message}"))
        .with_reason("invalid_settings")
        .with_details(json!([{ "path": [], "message": message }]))
}

/// One line for a project's settings errors, named after its file, e.g.
/// "orso.yml: dev must contain {port}".
pub fn describe(project: &Path, errors: &FieldErrors) -> String {
    let file = settings_file(project);
    if errors.is_empty() {
        return format!("{file}: invalid settings");
    }
    let parts: Vec<String> = errors
        .iter()
        .map(|(field, message)| match field.as_str() {
            "_file" => message.clone(),
            _ => format!("{field} {message}"),
        })
        .collect();
    format!("{file}: {}", parts.join("; "))
}

/// The configured `installDir` when that field validates on its own, else
/// the project dir. Used where settings as a whole may be invalid (the
/// dependency poll) so a valid install folder is still honoured.
pub fn install_dir_lenient(project: &Path) -> PathBuf {
    let fallback = || project.to_path_buf();
    let Some((file, content)) = read_raw(project) else {
        return fallback();
    };
    let Ok(Value::Object(map)) = parse_source(file, &content) else {
        return fallback();
    };
    let mut errors = FieldErrors::new();
    let Some(value) = string_field(&map, "installDir", &mut errors) else {
        return fallback();
    };
    match validate_dir(project, "installDir", &value, true, false, &mut errors) {
        Some(normalized) => join_rel(project, &normalized),
        None => fallback(),
    }
}

/// Labels put on the pull requests orso opens: `orso.json` `prLabels` (an array of label
/// names; `[]` turns labelling off), else [`DEFAULT_PR_LABELS`]. Read leniently so a bad value
/// never blocks sharing: a missing or unreadable file or a non-array value gives the default,
/// and entries GitHub would refuse (non-strings, blank, over 50 characters) are skipped.
pub fn pr_labels(project: &Path) -> Vec<String> {
    raw_settings(project).map_or_else(default_pr_labels, |map| pr_labels_of(&map))
}

fn pr_labels_of(raw: &Map<String, Value>) -> Vec<String> {
    let Some(Value::Array(items)) = raw.get("prLabels") else {
        return default_pr_labels();
    };
    let mut labels: Vec<String> = Vec::new();
    for item in items {
        let Value::String(s) = item else { continue };
        let label = s.trim();
        if label.is_empty()
            || label.chars().count() > MAX_LABEL_CHARS
            || labels.iter().any(|l| l == label)
        {
            continue;
        }
        labels.push(label.to_string());
    }
    labels
}

fn default_pr_labels() -> Vec<String> {
    DEFAULT_PR_LABELS.iter().map(|l| l.to_string()).collect()
}

/// How Publish merges: `orso.json` `mergeMethod`, else [`MergeMethod::Squash`]. Read leniently
/// like [`pr_labels`]: a missing file, broken settings elsewhere in it or an unknown value (the
/// settings form flags that one) must never stop a publish.
pub fn merge_method(project: &Path) -> MergeMethod {
    raw_settings(project).map_or_else(MergeMethod::default, |map| merge_method_of(&map))
}

fn merge_method_of(raw: &Map<String, Value>) -> MergeMethod {
    raw.get("mergeMethod")
        .and_then(Value::as_str)
        .and_then(MergeMethod::parse)
        .unwrap_or_default()
}

/// `orso.json` as a JSON object; `None` when it is missing, unreadable or not an object.
fn raw_settings(project: &Path) -> Option<Map<String, Value>> {
    let (file, content) = read_raw(project)?;
    match parse_source(file, &content).ok()? {
        Value::Object(map) => Some(map),
        _ => None,
    }
}

pub fn site_prefix(project: &Path) -> String {
    load(project).map(|s| s.site_prefix()).unwrap_or_default()
}

#[cfg(test)]
mod tests {
    use super::*;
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
    fn pr_labels_default_to_orso() {
        let tmp = tempfile::tempdir().unwrap();
        assert_eq!(pr_labels(tmp.path()), vec!["orso"]);
        write_settings(tmp.path(), r#"{"root": "."}"#);
        assert_eq!(pr_labels(tmp.path()), vec!["orso"]);
        write_settings(tmp.path(), r#"{"prLabels": "orso-review"}"#);
        assert_eq!(pr_labels(tmp.path()), vec!["orso"]);
        write_settings(tmp.path(), "not json");
        assert_eq!(pr_labels(tmp.path()), vec!["orso"]);
    }

    #[test]
    fn pr_labels_come_from_orso_json() {
        let tmp = tempfile::tempdir().unwrap();
        let long = "x".repeat(51);
        write_settings(
            tmp.path(),
            &format!(
                r#"{{"prLabels": [" content ", "needs-review", "", 3, "{long}", "content"]}}"#
            ),
        );
        assert_eq!(pr_labels(tmp.path()), vec!["content", "needs-review"]);
    }

    #[test]
    fn empty_pr_labels_turn_labelling_off() {
        let tmp = tempfile::tempdir().unwrap();
        write_settings(tmp.path(), r#"{"prLabels": []}"#);
        assert!(pr_labels(tmp.path()).is_empty());
    }

    #[test]
    fn merge_method_defaults_to_squash() {
        let tmp = tempfile::tempdir().unwrap();
        assert_eq!(merge_method(tmp.path()), MergeMethod::Squash);
        assert_eq!(
            ProjectSettings::defaults().merge_method,
            MergeMethod::Squash
        );
        for raw in [
            r#"{"root": "."}"#,
            r#"{"mergeMethod": ""}"#,
            r#"{"mergeMethod": "rebase"}"#,
            r#"{"mergeMethod": 1}"#,
            "not json",
        ] {
            write_settings(tmp.path(), raw);
            assert_eq!(merge_method(tmp.path()), MergeMethod::Squash, "{raw}");
        }
    }

    #[test]
    fn merge_method_comes_from_orso_json() {
        let tmp = tempfile::tempdir().unwrap();
        write_settings(tmp.path(), r#"{"mergeMethod": "merge"}"#);
        assert_eq!(merge_method(tmp.path()), MergeMethod::Merge);
        write_settings(tmp.path(), r#"{"mergeMethod": "squash"}"#);
        assert_eq!(merge_method(tmp.path()), MergeMethod::Squash);
    }

    #[test]
    fn publish_errors_point_at_bad_publishing_fields() {
        let errors = |raw: &str| {
            let Value::Object(map) = serde_json::from_str::<Value>(raw).unwrap() else {
                panic!("not an object");
            };
            publish_errors(&map)
        };
        assert!(errors(r#"{}"#).is_empty());
        assert!(errors(r#"{"mergeMethod": "merge", "prLabels": ["orso", "blog"]}"#).is_empty());
        assert!(errors(r#"{"mergeMethod": "", "prLabels": []}"#).is_empty());
        assert_eq!(
            errors(r#"{"mergeMethod": "rebase"}"#)
                .get("mergeMethod")
                .map(String::as_str),
            Some(r#"must be "squash" or "merge""#)
        );
        assert!(errors(r#"{"mergeMethod": true}"#).contains_key("mergeMethod"));
        assert!(errors(r#"{"prLabels": "orso"}"#).contains_key("prLabels"));
        assert!(errors(r#"{"prLabels": ["orso", 3]}"#).contains_key("prLabels"));
        let long = "x".repeat(51);
        assert!(errors(&format!(r#"{{"prLabels": ["{long}"]}}"#)).contains_key("prLabels"));
    }

    #[test]
    fn a_bad_merge_method_does_not_stop_the_dev_server() {
        let tmp = tempfile::tempdir().unwrap();
        write_astro(tmp.path(), "astro.config.mjs");
        write_settings(tmp.path(), r#"{"mergeMethod": "rebase"}"#);
        assert_eq!(load(tmp.path()).unwrap().merge_method, MergeMethod::Squash);
    }

    #[test]
    fn pr_labels_do_not_affect_validation() {
        let tmp = tempfile::tempdir().unwrap();
        write_astro(tmp.path(), "astro.config.mjs");
        write_settings(tmp.path(), r#"{"prLabels": "oops"}"#);
        assert!(load(tmp.path()).is_ok());
    }

    #[test]
    fn missing_file_gives_defaults() {
        let tmp = tempfile::tempdir().unwrap();
        assert_eq!(load(tmp.path()), Ok(ProjectSettings::defaults()));
        assert_eq!(
            ProjectSettings::defaults().dev,
            "npm run dev -- --port {port} --host {host} --ignore-lock"
        );
        assert_eq!(
            ProjectSettings::defaults().install,
            "npm install --no-audit --no-fund --no-progress"
        );
        assert_eq!(ProjectSettings::defaults().root, ".");
        assert_eq!(ProjectSettings::defaults().install_dir, ".");
    }

    #[test]
    fn missing_fields_fall_back() {
        let tmp = tempfile::tempdir().unwrap();
        write_settings(tmp.path(), r#"{"install":"pnpm install"}"#);
        let settings = load(tmp.path()).unwrap();
        assert_eq!(settings.install, "pnpm install");
        assert_eq!(settings.root, ".");
        assert_eq!(settings.dev, ProjectSettings::defaults().dev);
        assert_eq!(settings.install_dir, ".");
    }

    #[test]
    fn empty_fields_mean_unset() {
        let tmp = tempfile::tempdir().unwrap();
        write_settings(
            tmp.path(),
            r#"{"root":"","installDir":"","install":"","dev":""}"#,
        );
        assert_eq!(load(tmp.path()), Ok(ProjectSettings::defaults()));
        assert_eq!(
            ProjectSettings::defaults().site_dir(tmp.path()),
            tmp.path().to_path_buf()
        );
        assert_eq!(
            ProjectSettings::defaults().install_path(tmp.path()),
            tmp.path().to_path_buf()
        );
    }

    #[test]
    fn root_is_normalized() {
        let tmp = tempfile::tempdir().unwrap();
        write_astro(&tmp.path().join("apps/web"), "astro.config.mjs");
        for raw in ["./apps/web/", "apps/web"] {
            write_settings(tmp.path(), &format!(r#"{{"root":"{raw}"}}"#));
            let settings = load(tmp.path()).unwrap();
            assert_eq!(settings.root, "apps/web", "raw={raw}");
            assert_eq!(settings.site_prefix(), "apps/web/");
            assert_eq!(site_prefix(tmp.path()), "apps/web/");
            assert_eq!(settings.site_dir(tmp.path()), tmp.path().join("apps/web"));
        }
        // "." stays "." with an empty prefix.
        write_settings(tmp.path(), r#"{"root":"."}"#);
        // Root "." explicitly set requires an astro config at the root.
        write_astro(tmp.path(), "astro.config.mjs");
        let settings = load(tmp.path()).unwrap();
        assert_eq!(settings.root, ".");
        assert_eq!(settings.site_prefix(), "");
    }

    #[test]
    fn rejects_bad_paths() {
        let tmp = tempfile::tempdir().unwrap();
        for bad in ["/abs", "../x", "missing"] {
            write_settings(tmp.path(), &format!(r#"{{"root":"{bad}"}}"#));
            let err = load(tmp.path()).unwrap_err();
            assert!(err.contains_key("root"), "root={bad}: {err:?}");
            write_settings(tmp.path(), &format!(r#"{{"installDir":"{bad}"}}"#));
            let err = load(tmp.path()).unwrap_err();
            assert!(err.contains_key("installDir"), "installDir={bad}: {err:?}");
        }
    }

    #[test]
    fn rejects_symlink_escape() {
        let tmp = tempfile::tempdir().unwrap();
        let outside = tempfile::tempdir().unwrap();
        write_astro(outside.path(), "astro.config.mjs");
        #[cfg(unix)]
        std::os::unix::fs::symlink(outside.path(), tmp.path().join("apps")).unwrap();
        write_settings(tmp.path(), r#"{"root":"apps"}"#);
        let err = load(tmp.path()).unwrap_err();
        assert!(err.contains_key("root"), "{err:?}");
    }

    #[test]
    fn root_needs_astro_config() {
        let tmp = tempfile::tempdir().unwrap();
        fs::create_dir_all(tmp.path().join("apps/web")).unwrap();
        write_settings(tmp.path(), r#"{"root":"apps/web"}"#);
        let err = load(tmp.path()).unwrap_err();
        assert!(err.contains_key("root"), "{err:?}");
        for name in ["astro.config.ts", "astro.config.mjs"] {
            // Remove any previous config, then add this one.
            for entry in fs::read_dir(tmp.path().join("apps/web")).unwrap() {
                let p = entry.unwrap().path();
                if p.file_name()
                    .unwrap()
                    .to_string_lossy()
                    .starts_with("astro.config.")
                {
                    fs::remove_file(p).unwrap();
                }
            }
            fs::write(
                tmp.path().join("apps/web").join(name),
                "export default {};\n",
            )
            .unwrap();
            let settings = load(tmp.path()).unwrap();
            assert_eq!(settings.root, "apps/web", "config={name}");
        }
    }

    #[test]
    fn dev_needs_port() {
        let tmp = tempfile::tempdir().unwrap();
        write_settings(tmp.path(), r#"{"dev":"pnpm dev"}"#);
        let err = load(tmp.path()).unwrap_err();
        assert!(err.get("dev").unwrap().contains("{port}"), "{err:?}");
    }

    #[test]
    fn wrong_types_and_bad_json() {
        let tmp = tempfile::tempdir().unwrap();
        write_settings(tmp.path(), r#"{"root":1}"#);
        let err = load(tmp.path()).unwrap_err();
        assert!(err.contains_key("root"), "{err:?}");
        write_settings(tmp.path(), "not json");
        let err = load(tmp.path()).unwrap_err();
        assert!(err.contains_key("_file"), "{err:?}");
        write_settings(tmp.path(), "[]");
        let err = load(tmp.path()).unwrap_err();
        assert!(err.contains_key("_file"), "{err:?}");
    }

    #[test]
    fn dev_command_substitutes() {
        assert_eq!(
            ProjectSettings::defaults().dev_command(4567),
            "npm run dev -- --port 4567 --host 127.0.0.1 --ignore-lock"
        );
        let custom = ProjectSettings {
            dev: "run --port {port} --host {host} {other}".to_string(),
            ..ProjectSettings::defaults()
        };
        assert_eq!(
            custom.dev_command(4567),
            "run --port 4567 --host 127.0.0.1 {other}"
        );
    }

    #[test]
    fn install_dir_lenient_cases() {
        let tmp = tempfile::tempdir().unwrap();
        let dir = tmp.path();
        assert_eq!(install_dir_lenient(dir), dir.to_path_buf());
        fs::create_dir_all(dir.join("vendor")).unwrap();
        // Valid installDir wins even when another field is invalid.
        write_settings(dir, r#"{"installDir":"vendor","dev":"x"}"#);
        assert_eq!(install_dir_lenient(dir), dir.join("vendor"));
        // Invalid installDir falls back to the project dir.
        write_settings(dir, r#"{"installDir":"missing"}"#);
        assert_eq!(install_dir_lenient(dir), dir.to_path_buf());
        write_settings(dir, r#"{"installDir":1}"#);
        assert_eq!(install_dir_lenient(dir), dir.to_path_buf());
        write_settings(dir, "not json");
        assert_eq!(install_dir_lenient(dir), dir.to_path_buf());
    }

    #[test]
    fn describe_joins_and_names_the_file() {
        let tmp = tempfile::tempdir().unwrap();
        let mut errors = FieldErrors::new();
        errors.insert("dev".to_string(), "must contain {port}".to_string());
        errors.insert("root".to_string(), "must exist".to_string());
        assert_eq!(
            describe(tmp.path(), &errors),
            "orso.yml: dev must contain {port}; root must exist"
        );
        write_settings(tmp.path(), "{}");
        assert_eq!(
            describe(tmp.path(), &errors),
            "orso.json: dev must contain {port}; root must exist"
        );
    }

    #[test]
    fn describe_file_error_without_key() {
        let tmp = tempfile::tempdir().unwrap();
        let mut errors = FieldErrors::new();
        errors.insert("_file".to_string(), "invalid JSON: eof".to_string());
        write_settings(tmp.path(), "{");
        assert_eq!(
            describe(tmp.path(), &errors),
            "orso.json: invalid JSON: eof"
        );
    }

    #[test]
    fn commit_identity_is_accepted_and_documented_as_ignored() {
        // Pages CMS `identity` parses; orso never switches committer from it (see help docs).
        let tmp = tempfile::tempdir().unwrap();
        write_astro(tmp.path(), "astro.config.mjs");
        fs::write(
            tmp.path().join(SETTINGS_YAML),
            r#"settings:
  commit:
    identity: user
    allowCustomMessage: true
    templates:
      create: "content: {action} {filename}"
content:
  - name: notes
    path: content/notes
    pattern: "*.md"
    kind: markdown
    fields: [{ name: title, type: string }]
"#,
        )
        .unwrap();
        let settings = load(tmp.path()).expect("settings with identity");
        assert_eq!(settings.commit.identity.as_deref(), Some("user"));
        assert!(settings.commit.allows_custom_message());
        assert_eq!(
            settings
                .commit
                .templates
                .as_ref()
                .and_then(|t| t.create.as_deref()),
            Some("content: {action} {filename}")
        );
        // The signed-in-user rule is documented for authors (precise sentence, not loose substrings).
        let help = include_str!("../../site/src/content/helpDocs/en/sign-in-with-github.md");
        assert!(
            help.contains(
                "settings.commit.identity` (`app` or `user`) is accepted in `orso.yml` for compatibility and ignored"
            ),
            "help docs must say settings.commit.identity is accepted and ignored"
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

    fn schema() -> Value {
        serde_json::from_str(SCHEMA_JSON).expect("schemas/orso.schema.json is valid JSON")
    }

    #[test]
    fn schema_declares_draft_and_stays_permissive() {
        let schema = schema();
        assert_eq!(
            schema["$schema"],
            "https://json-schema.org/draft/2020-12/schema"
        );
        assert_eq!(schema["type"], "object");
        // The daemon preserves unknown top-level keys on save, so the schema must too.
        assert_ne!(schema["additionalProperties"], Value::Bool(false));
        for key in [
            "$schema",
            "root",
            "installDir",
            "install",
            "dev",
            "mergeMethod",
            "prLabels",
            "content",
            "components",
            "contentMerge",
            "media",
        ] {
            assert!(
                schema["properties"].get(key).is_some(),
                "schema is missing top-level {key}"
            );
        }
    }

    #[test]
    fn schema_enums_match_daemon_validation() {
        let schema = schema();
        let node = &schema["$defs"]["contentNode"];
        fn strings(v: &Value) -> Vec<&str> {
            v.as_array()
                .expect("enum is an array")
                .iter()
                .map(|s| s.as_str().expect("enum entries are strings"))
                .collect()
        }
        fn sorted(v: &Value) -> Vec<&str> {
            let mut out = strings(v);
            out.sort_unstable();
            out
        }
        assert_eq!(
            sorted(&node["properties"]["kind"]["enum"]),
            sorted(&json!(crate::content::settings::CONTENT_KINDS))
        );
        assert_eq!(
            sorted(&node["properties"]["type"]["enum"]),
            sorted(&json!(crate::content::settings::CONTENT_NODE_TYPES))
        );
        let merge = strings(&schema["properties"]["mergeMethod"]["enum"]);
        assert!(
            merge.contains(&"squash") && merge.contains(&"merge"),
            "{merge:?}"
        );
        // A group has no path; collections and files must have one.
        assert_eq!(node["required"], json!(["name"]));
        assert_eq!(node["else"]["required"], json!(["path"]));
        assert_eq!(node["if"]["properties"]["type"]["const"], "group");
        // The keys a group must not set are the ones the daemon rejects.
        let mut banned: Vec<&str> = node["then"]["not"]["anyOf"]
            .as_array()
            .expect("group rule lists banned keys")
            .iter()
            .filter_map(|rule| match rule["required"].as_array()?.as_slice() {
                [only] => only.as_str(),
                _ => None,
            })
            .collect();
        banned.sort_unstable();
        let mut expected: Vec<&str> = crate::content::settings::COLLECTION_ONLY_KEYS.to_vec();
        expected.extend(["path", "fields"]);
        expected.sort_unstable();
        assert_eq!(banned, expected);
        // As `i18n_of`: only a collection is translated, and its file names keep separators
        // and folders inside the site.
        assert_eq!(
            node["allOf"][0]["if"]["properties"]["type"]["const"],
            "file"
        );
        assert_eq!(node["allOf"][0]["then"]["not"]["required"], json!(["i18n"]));
        let path = &schema["$defs"]["contentI18n"]["oneOf"][1]["properties"]["path"];
        assert_eq!(path["properties"]["separator"]["pattern"], "^[^/\\\\]+$");
        assert!(path["properties"]["template"]["not"]["pattern"]
            .as_str()
            .is_some_and(|p| p.contains("[Gg][Ii][Tt]") && p.contains("\\.\\.")));
        assert_eq!(
            path["then"]["properties"]["position"]["enum"],
            json!(["root", "collection", "parent", "custom"])
        );
        assert_eq!(
            path["else"]["properties"]["position"]["enum"],
            json!(["prefix", "suffix"])
        );
        // Unknown field types are preserved and shown read-only, never rejected,
        // so `type` on a field must stay a free string rather than an enum.
        assert!(schema["$defs"]["field"]["properties"]["type"]
            .get("enum")
            .is_none());
    }

    #[test]
    fn repo_orso_yml_references_the_shipped_schema() {
        let root = Path::new(env!("CARGO_MANIFEST_DIR"));
        assert_eq!(settings_file(root), SETTINGS_YAML);
        let text = fs::read_to_string(root.join(SETTINGS_YAML)).unwrap();
        assert!(text.starts_with(YAML_SCHEMA_COMMENT), "{text}");
        assert!(YAML_SCHEMA_COMMENT.ends_with(SCHEMA_REF));
        parse_source(SETTINGS_YAML, &text).unwrap();
        let referenced = root.join(SCHEMA_REF.trim_start_matches("./"));
        assert_eq!(
            fs::read_to_string(&referenced).unwrap(),
            SCHEMA_JSON,
            "{SCHEMA_REF} must resolve to {SCHEMA_PATH}"
        );
    }

    #[test]
    fn orso_yml_is_preferred_and_new_files_are_yaml() {
        let tmp = tempfile::tempdir().unwrap();
        assert_eq!(settings_file(tmp.path()), SETTINGS_YAML);
        assert!(!has_settings_file(tmp.path()));
        fs::write(tmp.path().join(SETTINGS_JSON), r#"{"install":"json"}"#).unwrap();
        assert_eq!(settings_file(tmp.path()), SETTINGS_JSON);
        assert!(has_settings_file(tmp.path()));
        assert_eq!(load(tmp.path()).unwrap().install, "json");
        fs::write(
            tmp.path().join(SETTINGS_YAML),
            "install: yaml # a comment\n",
        )
        .unwrap();
        assert_eq!(settings_file(tmp.path()), SETTINGS_YAML);
        assert_eq!(load(tmp.path()).unwrap().install, "yaml");
    }

    #[test]
    fn parse_source_reads_each_format_and_names_the_error() {
        let yaml =
            "# settings\nprLabels:\n- orso\ncontent:\n- name: posts\n  path: src/content/posts\n";
        assert_eq!(
            parse_source("orso.yml", yaml).unwrap(),
            json!({"prLabels": ["orso"], "content": [{"name": "posts", "path": "src/content/posts"}]})
        );
        assert_eq!(parse_source("orso.yml", "  \n").unwrap(), json!({}));
        assert!(parse_source("orso.yml", "a: [")
            .unwrap_err()
            .starts_with("invalid YAML: "));
        assert!(parse_source("orso.json", "{")
            .unwrap_err()
            .starts_with("invalid JSON: "));
    }

    #[test]
    fn a_broken_orso_yml_is_a_file_error() {
        let tmp = tempfile::tempdir().unwrap();
        fs::write(tmp.path().join(SETTINGS_YAML), "- just\n- a list\n").unwrap();
        let errors = load(tmp.path()).unwrap_err();
        assert_eq!(errors["_file"], NOT_A_MAP);
        fs::write(tmp.path().join(SETTINGS_YAML), "dev: [\n").unwrap();
        assert!(load(tmp.path()).unwrap_err()["_file"].starts_with("invalid YAML"));
    }

    #[test]
    fn render_source_round_trips_yaml() {
        let value = json!({"root": "site", "prLabels": ["orso"], "content": [{"name": "posts", "path": "x"}]});
        let text = render_source("orso.yml", &value).unwrap();
        assert!(text.ends_with('\n'));
        assert_eq!(parse_source("orso.yml", &text).unwrap(), value);
        assert_eq!(render_source("orso.yml", &json!({})).unwrap(), "{}\n");
    }
}

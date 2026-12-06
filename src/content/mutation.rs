//! Safe structured content create/update; rename/delete live in `lifecycle`.
//!
//! Under a per-project lock: require an active change, check the opened branch and hash,
//! resolve only catalog-declared paths without following symlinks, validate the complete
//! candidate through the preview's integration endpoint, write through a same-directory
//! temporary file and rename, then checkpoint only the entry path (plus any images
//! attached through `images`).
use super::integration::{self, PREVIEW_SAVE_REASON};
use super::lifecycle::{Journal, Undo};
use super::{catalog, images};
use crate::{changes, error::ApiError, git, state::AppState};
use serde::Serialize;
use serde_json::{json, Map, Value};
use std::collections::{BTreeMap, HashMap};
use std::io::Write;
use std::os::unix::fs::{OpenOptionsExt, PermissionsExt};
use std::path::{Component, Path, PathBuf};
use std::sync::atomic::{AtomicU64, Ordering};
use std::sync::{Arc, Mutex as StdMutex, OnceLock};
use tokio::sync::Mutex;

pub use super::lifecycle::{
    delete_entry, inspect_impact, rename_entry, ContentImpact, DeleteEntry, RenameEntry,
};

pub enum SaveTarget {
    /// `folder` is the collection folder New entry was used from (`a/b`); none is the root.
    Create {
        slug: String,
        folder: Option<String>,
    },
    Update {
        id: String,
        hash: String,
    },
}

pub struct SaveEntry {
    pub project: String,
    pub collection: String,
    /// Branch the editor opened the entry on.
    pub branch: String,
    pub target: SaveTarget,
    /// Partial top-level update (complete starting fields for create).
    pub fields: Map<String, Value>,
    /// The whole document when the collection is a list (`list: true` or datagrid).
    pub items: Option<Vec<Value>>,
    /// Markdown/MDX body; `None` keeps the current body on update.
    pub body: Option<String>,
    /// Optional top-level fields to remove.
    pub unset: Vec<String>,
    /// Images named by `orso-image:<clientId>` tokens in `fields` or `body`.
    pub images: Vec<images::Upload>,
    /// In a translated collection, the language's file to update (default when `None`).
    pub locale: Option<String>,
    /// Optional custom commit message when `allowCustomMessage` is on.
    pub message: Option<String>,
}

/// A saved entry and, for each attached image, where it was placed.
#[derive(Debug, Serialize)]
pub struct SavedEntry {
    #[serde(flatten)]
    pub entry: catalog::ContentEntry,
    #[serde(skip_serializing_if = "BTreeMap::is_empty")]
    pub images: BTreeMap<String, images::SavedImage>,
}

pub(crate) fn lock_for(dir: &Path) -> Arc<Mutex<()>> {
    static LOCKS: OnceLock<StdMutex<HashMap<PathBuf, Arc<Mutex<()>>>>> = OnceLock::new();
    let mut map = LOCKS
        .get_or_init(Default::default)
        .lock()
        .unwrap_or_else(|p| p.into_inner());
    map.entry(dir.to_path_buf()).or_default().clone()
}

pub(super) fn unsafe_path(message: &str) -> ApiError {
    ApiError::sandbox(message).with_reason("unsafe_path")
}

pub(super) fn invalid_slug(message: &str) -> ApiError {
    ApiError::badreq(message).with_reason("invalid_slug")
}

pub(crate) fn stale() -> ApiError {
    ApiError::conflict("The entry changed since it was opened; reload to compare")
        .with_reason("stale_content")
}

/// Content edits always need an active change, for GitHub and local-only projects alike.
/// Returns the current branch, which must be the one the editor opened.
pub(crate) async fn require_content_change(root: &Path, opened: &str) -> Result<String, ApiError> {
    let Some(active) = changes::active(root).await? else {
        return Err(ApiError::change_required(
            "Start a change first — the live site can't be edited directly",
        ));
    };
    if active.branch != opened {
        return Err(ApiError::conflict(format!(
            "The project is now on {}; the entry was opened on {opened}",
            active.branch
        ))
        .with_reason("branch_changed"));
    }
    Ok(active.branch)
}

pub(super) fn validate_slug(slug: &str) -> Result<(), ApiError> {
    let valid = !slug.is_empty()
        && slug.len() <= 100
        && slug.split('-').all(|part| {
            !part.is_empty()
                && part
                    .bytes()
                    .all(|b| b.is_ascii_lowercase() || b.is_ascii_digit())
        });
    if !valid {
        return Err(invalid_slug(
            "Slugs use lowercase letters, digits, and single hyphens",
        ));
    }
    Ok(())
}

pub(super) fn validate_id(id: &str) -> Result<(), ApiError> {
    if id.is_empty() || id.starts_with('.') || id.contains(['/', '\\', '\0']) {
        return Err(invalid_slug("invalid entry id"));
    }
    Ok(())
}

/// A folder inside the collection to create in: plain names, no dot-files, `..` or backslashes.
fn create_folder(c: &catalog::ContentCollection, folder: Option<&str>) -> Result<String, ApiError> {
    let Some(folder) = folder.filter(|f| !f.is_empty()) else {
        return Ok(String::new());
    };
    // A folder already in the collection may have capitals, spaces or accents. Refused: empty
    // names, dot-folders (`..`, `.git`), a trailing dot, path and wildcard characters, and `~`
    // (Windows short names such as GIT~1).
    let plain = folder.len() <= 200
        && folder.split('/').all(|part| {
            !part.is_empty()
                && !part.starts_with('.')
                && !part.ends_with('.')
                && !part.contains(['\\', '\0', ':', '*', '?', '"', '<', '>', '|', '~'])
                && !part.chars().any(char::is_control)
        });
    if !plain {
        return Err(invalid_slug("invalid folder"));
    }
    if !c.subfolders {
        return Err(invalid_slug(
            "This collection has no folders; turn on subfolders",
        ));
    }
    Ok(folder.to_string())
}

fn entry_id_for_create(
    c: &catalog::ContentCollection,
    slug: &str,
    folder: Option<&str>,
    fields: &Map<String, Value>,
) -> Result<String, ApiError> {
    let mut folder = create_folder(c, folder)?;
    if let Some(filename) = c.filename.as_ref() {
        let spec = super::shape::filename_spec(filename).map_err(ApiError::badreq)?;
        // A leading `/` names the entry from the collection's root, whichever folder it came from.
        if spec.template.starts_with('/') {
            folder.clear();
        }
        if spec.field == super::shape::FilenameVisibility::Hidden {
            let primary = c
                .view
                .as_ref()
                .and_then(|v| v.get("primary"))
                .and_then(Value::as_str);
            let ext = super::shape::pattern_extension(c.loader["pattern"].as_str().unwrap_or(""));
            // Only the slug's last name stands in for {primary}, should a caller send the folder too.
            let fallback = slug.rsplit('/').next().unwrap_or(slug);
            let id = super::shape::filename_id(
                &spec.template,
                &ext,
                primary,
                fallback,
                fields,
                std::time::SystemTime::now(),
            );
            let nested = id.contains('/');
            if nested && !c.subfolders {
                return Err(invalid_slug(
                    "The filename template uses folders; turn on subfolders",
                ));
            }
            if !super::shape::valid_rel_id(&id, c.subfolders) {
                return Err(invalid_slug(
                    "The filename template did not produce a usable name",
                ));
            }
            return Ok(in_folder(&folder, &id));
        }
    }
    if c.subfolders {
        if !super::shape::valid_rel_id(slug, true) {
            return Err(invalid_slug(
                "Slugs use lowercase letters, digits, and single hyphens",
            ));
        }
        return Ok(in_folder(&folder, slug));
    }
    validate_slug(slug)?;
    Ok(slug.to_string())
}

fn in_folder(folder: &str, name: &str) -> String {
    if folder.is_empty() {
        name.to_string()
    } else {
        format!("{folder}/{name}")
    }
}

/// Project-relative path of `id` under the collection's declared loader.
pub(super) fn entry_path(c: &catalog::ContentCollection, id: &str) -> Result<String, ApiError> {
    let base = c.loader["base"].as_str().unwrap_or_default();
    let pattern = c.loader["pattern"].as_str().unwrap_or_default();
    let ext = super::shape::pattern_extension(pattern);
    let nested = id.contains('/');
    if nested && !c.subfolders && !pattern.starts_with("**/") {
        return Err(unsafe_path("content path escapes the collection"));
    }
    if id
        .split('/')
        .any(|part| part.is_empty() || part == "." || part == "..")
    {
        return Err(unsafe_path("content path escapes the collection"));
    }
    let name = if !ext.is_empty() {
        format!("{id}{ext}")
    } else if Path::new(pattern).file_stem().and_then(|s| s.to_str()) == Some(id) {
        pattern.to_string()
    } else {
        return Err(ApiError::enoent("no such content entry"));
    };
    let mut parts = vec![];
    for part in Path::new(base).join(&name).components() {
        match part {
            Component::CurDir => {}
            Component::Normal(p) => parts.push(
                p.to_str()
                    .ok_or_else(|| unsafe_path("content path is not UTF-8"))?
                    .to_string(),
            ),
            _ => return Err(unsafe_path("content path escapes the project")),
        }
    }
    if parts.iter().any(|p| super::i18n::version_control(p)) {
        return Err(unsafe_path("content path enters version-control metadata"));
    }
    Ok(parts.join("/"))
}

/// What the final component of a resolved path must be when it exists.
#[derive(Clone, Copy, PartialEq)]
pub(super) enum Leaf {
    File,
    Dir,
}

/// Resolve `rel` under the canonical root, refusing any symlink or non-directory parent
/// and a final component that is a symlink or not a regular file. Missing components are
/// allowed.
pub(crate) fn resolve(root: &Path, rel: &str) -> Result<PathBuf, ApiError> {
    resolve_as(root, rel, Leaf::File)
}

/// [`resolve`] with the expected kind of the final component.
pub(super) fn resolve_as(root: &Path, rel: &str, leaf: Leaf) -> Result<PathBuf, ApiError> {
    let mut target = std::fs::canonicalize(root)?;
    let parts: Vec<_> = Path::new(rel).components().collect();
    for (i, part) in parts.iter().enumerate() {
        if !matches!(part, Component::Normal(_)) {
            return Err(unsafe_path("content path escapes the project"));
        }
        target.push(part);
        let last = i + 1 == parts.len();
        match std::fs::symlink_metadata(&target) {
            Ok(meta) if meta.file_type().is_symlink() => {
                return Err(unsafe_path("content paths cannot pass through symlinks"))
            }
            Ok(meta) if !last && !meta.is_dir() => {
                return Err(unsafe_path("content parent is not a directory"))
            }
            Ok(meta) if last && leaf == Leaf::File && !meta.is_file() => {
                return Err(unsafe_path("content entry is not a regular file"))
            }
            Ok(meta) if last && leaf == Leaf::Dir && !meta.is_dir() => {
                return Err(unsafe_path("content asset path is not a directory"))
            }
            Ok(_) => {}
            Err(e) if e.kind() == std::io::ErrorKind::NotFound => {}
            Err(e) => return Err(e.into()),
        }
    }
    Ok(target)
}

/// Create the missing directories of `rel_dir` one level at a time, re-checking each for
/// symlinks. Directories it created are appended to `created`, outermost first, even when
/// it fails part-way.
pub(super) fn create_dirs(
    root: &Path,
    rel_dir: &str,
    created: &mut Vec<PathBuf>,
) -> Result<PathBuf, ApiError> {
    let target = resolve_as(root, rel_dir, Leaf::Dir)?;
    let canon_root = std::fs::canonicalize(root)?;
    let mut dir = canon_root.clone();
    for part in target.strip_prefix(&canon_root).unwrap().components() {
        dir.push(part);
        match std::fs::create_dir(&dir) {
            Ok(()) => created.push(dir.clone()),
            Err(e) if e.kind() == std::io::ErrorKind::AlreadyExists => {}
            Err(e) => return Err(e.into()),
        }
    }
    // Containment after creation: the directory's real path must be the lexical one.
    if std::fs::canonicalize(&target)? != target {
        return Err(unsafe_path("content parent escapes the project"));
    }
    resolve_as(root, rel_dir, Leaf::Dir)
}

/// Create the missing parents of the file at `rel`; see [`create_dirs`].
fn create_parents(root: &Path, rel: &str, created: &mut Vec<PathBuf>) -> Result<PathBuf, ApiError> {
    let parent = Path::new(rel).parent().and_then(Path::to_str).unwrap_or("");
    create_dirs(root, parent, created)?;
    resolve(root, rel)
}

/// Write `bytes` through a same-directory temporary file and atomic rename.
pub(crate) fn write_atomic(target: &Path, bytes: &[u8], mode: u32) -> Result<(), ApiError> {
    static COUNTER: AtomicU64 = AtomicU64::new(0);
    let name = target.file_name().unwrap().to_string_lossy();
    let tmp = target.with_file_name(format!(
        ".{name}.{}-{}.orso-tmp",
        std::process::id(),
        COUNTER.fetch_add(1, Ordering::Relaxed)
    ));
    let result = (|| {
        let mut file = std::fs::OpenOptions::new()
            .write(true)
            .create_new(true)
            .mode(mode)
            .custom_flags(libc::O_NOFOLLOW)
            .open(&tmp)?;
        file.write_all(bytes)?;
        file.sync_all()?;
        std::fs::rename(&tmp, target)
    })();
    if result.is_err() {
        let _ = std::fs::remove_file(&tmp);
    }
    result.map_err(ApiError::from)
}

/// Merge, validate, and render without `/__orso` for `orso.json`-backed collections.
#[allow(clippy::too_many_arguments)]
fn save_local(
    c: &catalog::ContentCollection,
    target: &Path,
    created: bool,
    id: &str,
    fields: Map<String, Value>,
    items: Option<Vec<Value>>,
    body: Option<String>,
    unset: &[String],
    merge: bool,
) -> Result<(Option<String>, u32, String), ApiError> {
    let _ = id;
    if c.list {
        let mut items = items.ok_or_else(|| {
            ApiError::badreq("this file is a list of entries").with_reason("invalid_schema")
        })?;
        if !merge {
            for item in &mut items {
                super::shape::retain_schema(&c.fields, item);
            }
        }
        // Each problem's path starts with the item's index, so the editor shows it on that item.
        let mut issues = Vec::new();
        for (index, item) in items.iter().enumerate() {
            let Some(map) = item.as_object() else {
                return Err(ApiError::badreq("each list item must be an object")
                    .with_status(422)
                    .with_reason("invalid_schema"));
            };
            issues.extend(
                super::validate::field_issues(&c.fields, map)
                    .into_iter()
                    .map(|issue| super::validate::prefix_path(issue, index)),
            );
            if let Some(i18n) = c.i18n.as_ref() {
                if i18n.scheme == super::i18n::I18nScheme::Fields {
                    issues.extend(
                        super::shape::localized_required_issues(
                            &c.fields,
                            &Value::Object(map.clone()),
                            &i18n.locales,
                        )
                        .into_iter()
                        .map(|issue| super::validate::prefix_path(issue, index)),
                    );
                }
            }
        }
        super::validate::refuse(issues)?;
        let source = render_value(c, &Value::Array(items), body.as_deref().unwrap_or(""))?;
        if !created {
            let old = read_current(target)?;
            let mode = std::fs::metadata(target)?.permissions().mode() & 0o7777;
            if source == old {
                return Ok((Some(old.clone()), mode, old));
            }
            return Ok((Some(old), mode, source));
        }
        return Ok((None, 0o644, source));
    }
    if created {
        let mut merged = fields;
        for key in unset {
            merged.remove(key);
        }
        if !merge {
            let mut value = Value::Object(merged);
            super::shape::retain_schema(&c.fields, &mut value);
            merged = value.as_object().cloned().unwrap_or_default();
        }
        validate_merged(c, &merged)?;
        let source = render_value(c, &Value::Object(merged), body.as_deref().unwrap_or(""))?;
        return Ok((None, 0o644, source));
    }
    let old = read_current(target)?;
    // Hash checked by caller via SaveTarget — re-read request isn't available here;
    // caller already compared when using the patch path. For local path, compare here
    // only after we get hash from outside — see save_entry match below.
    let mode = std::fs::metadata(target)?.permissions().mode() & 0o7777;
    let parsed = c.parse_source(
        c.name.clone(),
        String::new(),
        String::new(),
        old.clone(),
        String::new(),
    );
    let mut merged = match &parsed.fields {
        Value::Object(map) => map.clone(),
        _ => Map::new(),
    };
    for (k, v) in fields {
        merged.insert(k, v);
    }
    for key in unset {
        merged.remove(key);
    }
    if !merge {
        let mut value = Value::Object(merged);
        super::shape::retain_schema(&c.fields, &mut value);
        merged = value.as_object().cloned().unwrap_or_default();
    }
    validate_merged(c, &merged)?;
    let next_body = if super::shape::document_kind(&c.kind) {
        ""
    } else {
        body.as_deref().unwrap_or(parsed.body.as_str())
    };
    let source = render_value(c, &Value::Object(merged), next_body)?;
    if source == old {
        return Ok((Some(old.clone()), mode, old));
    }
    Ok((Some(old), mode, source))
}

/// Schema checks, plus every language of a required localized field when `scheme: fields`.
fn validate_merged(
    c: &catalog::ContentCollection,
    merged: &Map<String, Value>,
) -> Result<(), ApiError> {
    let mut issues = super::validate::field_issues(&c.fields, merged);
    if let Some(i18n) = c.i18n.as_ref() {
        if i18n.scheme == super::i18n::I18nScheme::Fields {
            issues.extend(super::shape::localized_required_issues(
                &c.fields,
                &Value::Object(merged.clone()),
                &i18n.locales,
            ));
        }
    }
    super::validate::refuse(issues)
}

pub(super) fn render_value(
    c: &catalog::ContentCollection,
    fields: &Value,
    body: &str,
) -> Result<String, ApiError> {
    let delimiters = c
        .delimiters
        .as_ref()
        .map(|(open, close)| (open.as_str(), close.as_str()));
    super::shape::render_document(&c.kind, c.format.as_deref(), delimiters, fields, body)
        .map_err(ApiError::badreq)
}

/// Merge field/body patches into `source` for `from_settings` collections (no `/__orso`).
/// Empty fields and no body keep the original bytes so formatting is preserved.
pub(super) fn patch_local(
    c: &catalog::ContentCollection,
    source: &str,
    fields: &Map<String, Value>,
    body: Option<&str>,
) -> Result<String, ApiError> {
    if fields.is_empty() && body.is_none() {
        return Ok(source.to_string());
    }
    let parsed = c.parse_source(
        c.name.clone(),
        String::new(),
        String::new(),
        source.to_string(),
        String::new(),
    );
    let mut merged = match &parsed.fields {
        Value::Object(map) => map.clone(),
        _ => Map::new(),
    };
    for (k, v) in fields {
        merged.insert(k.clone(), v.clone());
    }
    validate_merged(c, &merged)?;
    let next_body = if super::shape::document_kind(&c.kind) {
        ""
    } else {
        body.unwrap_or(parsed.body.as_str())
    };
    render_value(c, &Value::Object(merged), next_body)
}

/// Initial source for a new entry; the endpoint validates exactly these bytes.
fn render(kind: &str, fields: &Map<String, Value>, body: &str) -> Result<String, ApiError> {
    super::shape::render_document(kind, None, None, &Value::Object(fields.clone()), body)
        .map_err(ApiError::badreq)
}

pub(crate) fn read_current(target: &Path) -> Result<String, ApiError> {
    let bytes = std::fs::read(target)?;
    if bytes.len() as u64 > crate::fs::MAX_FILE_BYTES {
        return Err(ApiError::badreq("content entry is too large"));
    }
    String::from_utf8(bytes).map_err(|_| ApiError::badreq("content entry is not UTF-8"))
}

/// The registered project's directory.
pub(crate) async fn project_root(state: &AppState, project: &str) -> Result<PathBuf, ApiError> {
    state
        .projects
        .get(project)
        .await
        .map(|p| p.dir)
        .ok_or_else(|| ApiError::enoent(format!("no such project: {project}")))
}

/// A catalog collection whose loader and schema support structured editing.
pub(super) async fn editable_collection(
    root: &Path,
    name: &str,
) -> Result<catalog::ContentCollection, ApiError> {
    editable_in(&catalog::list_collections(root).await?, name)
}

/// [`editable_collection`] from an already-listed catalog.
pub(super) fn editable_in(
    collections: &[catalog::ContentCollection],
    name: &str,
) -> Result<catalog::ContentCollection, ApiError> {
    let unsupported =
        |message: String| ApiError::badreq(message).with_reason("unsupported_collection");
    let c = collections
        .iter()
        .find(|c| c.name == name)
        .cloned()
        .ok_or_else(|| unsupported(format!("no such content collection: {name}")))?;
    if !c.editable || !catalog::supported(&c) {
        return Err(unsupported(
            c.reason
                .clone()
                .unwrap_or_else(|| "collection is read-only".into()),
        ));
    }
    Ok(c)
}

pub(super) fn duplicate_slug(c: &catalog::ContentCollection, id: &str) -> ApiError {
    ApiError::conflict(format!("{} already has an entry named {id}", c.name))
        .with_reason("duplicate_slug")
}

/// Refusal to create, rename or delete a singleton collection's entry.
pub(super) fn protected(message: String) -> ApiError {
    ApiError::badreq(message).with_reason("protected_entry")
}

/// Announce a created checkpoint so History refreshes.
pub(crate) fn emit_checkpoint(state: &AppState, project: &str, cp: Option<git::Checkpoint>) {
    if let Some(cp) = cp {
        state.events.emit(
            "checkpoint.created",
            json!({
                "projectId": project,
                "sha": cp.sha,
                "summary": cp.summary,
                "author": cp.author,
                "ts": cp.ts,
                "avatarUrl": cp.avatar_url,
            }),
        );
    }
}

pub async fn save_entry(state: &AppState, request: SaveEntry) -> Result<SavedEntry, ApiError> {
    let root = project_root(state, &request.project).await?;
    let lock = lock_for(&root);
    let _guard = lock.lock().await;
    images::cleanup_orphans(&root);
    let branch = require_content_change(&root, &request.branch).await?;
    let c = editable_collection(&root, &request.collection).await?;
    if request.body.is_some()
        && super::shape::document_kind(&c.kind)
        && request.body.as_deref() != Some("")
    {
        return Err(ApiError::badreq(format!(
            "{} entries have no body",
            c.kind.to_uppercase()
        )));
    }

    let (id, created) = match &request.target {
        SaveTarget::Create { slug, folder } => {
            if c.singleton.is_some() {
                return Err(protected(format!("{} is update-only", c.name)));
            }
            if !c.operations.create {
                return Err(protected(format!(
                    "{} does not allow creating entries",
                    c.name
                )));
            }
            // A list file has no top-level fields; its first item names it.
            let naming = match request.items.as_ref().and_then(|items| items.first()) {
                Some(Value::Object(first)) => first,
                _ => &request.fields,
            };
            let id = entry_id_for_create(&c, slug, folder.as_deref(), naming)?;
            (id, true)
        }
        SaveTarget::Update { id, .. } => {
            if c.subfolders {
                if !super::shape::valid_rel_id(id, true)
                    && (id.is_empty()
                        || id.contains(['\\', '\0'])
                        || id
                            .split('/')
                            .any(|part| part.is_empty() || part.starts_with('.')))
                {
                    return Err(invalid_slug("invalid entry id"));
                }
            } else {
                validate_id(id)?;
            }
            (id.clone(), false)
        }
    };
    let rel = entry_path(&c, &id)?;
    let (rel, translation) = translated_rel(&c, &id, rel, created, request.locale.as_deref())?;
    let finish = |entry: catalog::ContentEntry| match &translation {
        Some((entry_rel, locale)) => {
            catalog::with_translations(&root, &c, entry_rel, locale, entry)
        }
        None => entry,
    };
    let target = resolve(&root, &rel)?;
    if created && std::fs::symlink_metadata(&target).is_ok() {
        return Err(duplicate_slug(&c, &id));
    }
    // Validate and stage attached images, turning their tokens into relative paths.
    let (mut fields, mut body) = (request.fields, request.body);
    let prepared = images::prepare(
        &root,
        &c.name,
        &id,
        &rel,
        &request.images,
        &mut fields,
        &mut body,
    )?;

    let (old, mode, source) = if c.from_settings {
        if !created {
            let SaveTarget::Update { hash, .. } = &request.target else {
                unreachable!()
            };
            let current = read_current(&target)?;
            if &catalog::hash(&current) != hash {
                return Err(stale());
            }
        }
        let merge = crate::settings::load(&root)
            .map(|s| s.content_merge)
            .unwrap_or(true);
        let (old, mode, source) = save_local(
            &c,
            &target,
            created,
            &id,
            fields,
            request.items.clone(),
            body,
            &request.unset,
            merge,
        )?;
        if !created && old.as_ref() == Some(&source) {
            return Ok(SavedEntry {
                entry: finish(c.parse_source(c.name.clone(), id, rel, source, branch)),
                images: BTreeMap::new(),
            });
        }
        (old, mode, source)
    } else {
        let endpoint = state
            .content_endpoint(&request.project)
            .await?
            .ok_or_else(|| ApiError::devserver(PREVIEW_SAVE_REASON))?;
        if created {
            let mut fields = fields.clone();
            for key in &request.unset {
                fields.remove(key);
            }
            let initial = render(&c.kind, &fields, body.as_deref().unwrap_or(""))?;
            let source =
                integration::patch(&endpoint, &c.name, &initial, &Map::new(), &[], None).await?;
            (None, 0o644, source)
        } else {
            let SaveTarget::Update { hash, .. } = &request.target else {
                unreachable!()
            };
            let old = read_current(&target)?;
            if &catalog::hash(&old) != hash {
                return Err(stale());
            }
            let mode = std::fs::metadata(&target)?.permissions().mode() & 0o7777;
            let body = if super::shape::document_kind(&c.kind) {
                None
            } else {
                body.as_deref()
            };
            let source =
                integration::patch(&endpoint, &c.name, &old, &fields, &request.unset, body).await?;
            if source == old {
                return Ok(SavedEntry {
                    entry: finish(c.parse_source(c.name.clone(), id, rel, old, branch)),
                    images: BTreeMap::new(),
                });
            }
            (Some(old), mode, source)
        }
    };

    // Every reference in the saved entry must name an existing entry of its target.
    let saved = c.parse_source(
        c.name.clone(),
        id.clone(),
        rel.clone(),
        source.clone(),
        String::new(),
    );
    // A save that changes a read-only field from its value in the file on disk is refused.
    if let Some(old) = &old {
        let before = c.parse_source(
            c.name.clone(),
            String::new(),
            String::new(),
            old.clone(),
            String::new(),
        );
        let schema = if c.list {
            json!({ "type": "array", "items": c.fields })
        } else {
            c.fields.clone()
        };
        super::validate::check_readonly(&schema, &before.fields, &saved.fields)?;
    }
    super::lifecycle::check_references(&root, &c, &id, &saved.fields).await?;

    // Re-verify immediately before mutating: the endpoint ran outside git's view.
    require_content_change(&root, &request.branch).await?;
    if created {
        if std::fs::symlink_metadata(resolve(&root, &rel)?).is_ok() {
            return Err(duplicate_slug(&c, &id));
        }
    } else if read_current(&resolve(&root, &rel)?)? != *old.as_ref().unwrap() {
        return Err(stale());
    }

    // Apply under an undo journal so a failed write or checkpoint leaves no partial update.
    let mut journal = Journal::default();
    let applied = (|| {
        let assets = match &prepared {
            Some(p) => p.place(&root, &mut journal)?,
            None => vec![],
        };
        let target = if created {
            let mut dirs = vec![];
            let target = create_parents(&root, &rel, &mut dirs);
            journal.0.extend(dirs.into_iter().map(Undo::RemoveDir));
            target?
        } else {
            resolve(&root, &rel)?
        };
        write_atomic(&target, source.as_bytes(), mode)?;
        journal.0.push(match &old {
            Some(old) => Undo::Write {
                path: target,
                bytes: old.clone(),
                mode,
            },
            None => Undo::Remove(target),
        });
        Ok::<_, ApiError>(assets)
    })();
    let assets = match applied {
        Ok(assets) => assets,
        Err(e) => return Err(journal.fail(e)),
    };

    let action = if created { "create" } else { "update" };
    let summary = format!(
        "{} {}/{id}",
        if created { "Create" } else { "Update" },
        c.name
    );
    let mut paths = vec![PathBuf::from(&rel)];
    paths.extend(assets.iter().map(PathBuf::from));
    let tokens = super::commit_message::CommitTokens::for_path(action, &c.name, &rel);
    let checkpoint = match super::commit_message::commit_content(
        state,
        &root,
        super::commit_message::ContentCommit {
            project: &request.project,
            collection: &c.name,
            branch: &branch,
            fallback: &summary,
            tokens,
            custom: request.message.as_deref(),
            paths: &paths,
        },
    )
    .await
    {
        Ok(cp) => cp,
        Err(e) => return Err(journal.fail(e)),
    };
    state.events.emit(
        "fs.change",
        json!({ "projectId": request.project, "path": rel, "kind": if created { "create" } else { "modify" } }),
    );
    for asset in &assets {
        state.events.emit(
            "fs.change",
            json!({ "projectId": request.project, "path": asset, "kind": "create" }),
        );
    }
    emit_checkpoint(state, &request.project, checkpoint);
    catalog::invalidate_entry_values(&root, Some(&rel));
    Ok(SavedEntry {
        entry: finish(c.parse_source(c.name.clone(), id, rel, source, branch)),
        images: prepared.as_ref().map(|p| p.saved()).unwrap_or_default(),
    })
}

/// The entry's path relative to its collection folder, untranslated (`about.md`).
fn untranslated_rel(c: &catalog::ContentCollection, id: &str) -> String {
    let pattern = c.loader["pattern"].as_str().unwrap_or_default();
    let ext = super::shape::pattern_extension(pattern);
    if ext.is_empty() {
        pattern.to_string()
    } else {
        format!("{id}{ext}")
    }
}

/// Path of `id`'s default-language file: [`entry_path`], or in a translated collection the
/// default language's file (`about.en.md` when the default carries its code too).
pub(super) fn default_entry_path(
    c: &catalog::ContentCollection,
    id: &str,
) -> Result<String, ApiError> {
    let rel = entry_path(c, id)?;
    match c.i18n.as_ref() {
        None => Ok(rel),
        Some(i18n) => catalog::locale_path(c, &untranslated_rel(c, id), &i18n.default),
    }
}

/// Refuse a new entry name (created or renamed to) that would read as a translation of
/// another entry in a translated collection, like `news-fr` with `-` before suffixed codes.
pub(super) fn refuse_translation_name(
    c: &catalog::ContentCollection,
    id: &str,
) -> Result<(), ApiError> {
    let Some(i18n) = c.i18n.as_ref() else {
        return Ok(());
    };
    let base = c.loader["base"].as_str().unwrap_or_default();
    if i18n.reserved(base, &untranslated_rel(c, id)) {
        return Err(invalid_slug(&format!(
            "{id} reads as a translation of another entry; choose another name"
        )));
    }
    Ok(())
}

/// In a translated collection, the file of `locale` (default when `None`) for `id`, plus the
/// entry's untranslated path and the language. A new entry must be created in the default
/// language under a name that cannot read as a translation.
fn translated_rel(
    c: &catalog::ContentCollection,
    id: &str,
    rel: String,
    created: bool,
    locale: Option<&str>,
) -> Result<(String, Option<(String, String)>), ApiError> {
    let Some(i18n) = c.i18n.as_ref() else {
        if locale.is_some() {
            return Err(ApiError::badreq(format!("{} is not translated", c.name)));
        }
        return Ok((rel, None));
    };
    let entry_rel = untranslated_rel(c, id);
    if created {
        if locale.is_some_and(|l| l != i18n.default) {
            return Err(ApiError::badreq(
                "Create the entry in the default language, then add its translations",
            ));
        }
        refuse_translation_name(c, id)?;
    }
    let locale = locale.unwrap_or(&i18n.default).to_string();
    let path = catalog::locale_path(c, &entry_rel, &locale)?;
    Ok((path, Some((entry_rel, locale))))
}

/// A request to copy an entry's default-language file to a missing language.
pub struct CreateTranslation {
    pub project: String,
    pub collection: String,
    pub id: String,
    pub locale: String,
    /// Branch the editor opened the entry on.
    pub branch: String,
}

/// Create `locale`'s file of a translated entry as a copy of its default-language file, on the
/// active change, and checkpoint it.
pub async fn create_translation(
    state: &AppState,
    request: CreateTranslation,
) -> Result<catalog::ContentEntry, ApiError> {
    let root = project_root(state, &request.project).await?;
    let lock = lock_for(&root);
    let _guard = lock.lock().await;
    let branch = require_content_change(&root, &request.branch).await?;
    let c = editable_collection(&root, &request.collection).await?;
    let i18n = c
        .i18n
        .clone()
        .ok_or_else(|| ApiError::badreq(format!("{} is not translated", c.name)))?;
    if i18n.scheme == super::i18n::I18nScheme::Fields {
        return Err(ApiError::badreq(format!(
            "{} stores every language in one file; switch language to edit a translation",
            c.name
        )));
    }
    if request.locale == i18n.default {
        return Err(ApiError::badreq(format!(
            "{} is the default language; it is not a translation",
            request.locale
        ))
        .with_reason("invalid_locale"));
    }
    validate_id(&request.id).or_else(|e| {
        if c.subfolders && super::shape::valid_rel_id(&request.id, true) {
            Ok(())
        } else {
            Err(e)
        }
    })?;
    let entry_rel = untranslated_rel(&c, &request.id);
    let rel = catalog::locale_path(&c, &entry_rel, &request.locale)?;
    let from = catalog::locale_path(&c, &entry_rel, &i18n.default)?;
    let source_path = resolve(&root, &from)?;
    if std::fs::symlink_metadata(&source_path).is_err() {
        return Err(ApiError::enoent("no such content entry"));
    }
    let source = read_current(&source_path)?;
    if std::fs::symlink_metadata(resolve(&root, &rel)?).is_ok() {
        return Err(ApiError::conflict(format!(
            "{}/{} already has a {} translation",
            c.name, request.id, request.locale
        ))
        .with_reason("translation_exists"));
    }
    let mode = std::fs::metadata(&source_path)?.permissions().mode() & 0o7777;

    let mut journal = Journal::default();
    let applied = (|| {
        let mut dirs = vec![];
        let target = create_parents(&root, &rel, &mut dirs);
        journal.0.extend(dirs.into_iter().map(Undo::RemoveDir));
        let target = target?;
        write_atomic(&target, source.as_bytes(), mode)?;
        journal.0.push(Undo::Remove(target));
        Ok::<_, ApiError>(())
    })();
    if let Err(e) = applied {
        return Err(journal.fail(e));
    }
    let summary = format!(
        "Translate {}/{} into {}",
        c.name, request.id, request.locale
    );
    let checkpoint = match git::checkpoint_paths(&root, &summary, &[PathBuf::from(&rel)]).await {
        Ok(cp) => cp,
        Err(e) => return Err(journal.fail(e)),
    };
    state.events.emit(
        "fs.change",
        json!({ "projectId": request.project, "path": rel, "kind": "create" }),
    );
    emit_checkpoint(state, &request.project, checkpoint);
    catalog::invalidate_entry_values(&root, Some(&rel));
    let entry = c.parse_source(c.name.clone(), request.id, rel, source, branch);
    Ok(catalog::with_translations(
        &root,
        &c,
        &entry_rel,
        &request.locale,
        entry,
    ))
}

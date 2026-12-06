//! The media library (`media` in `orso.yml`): list, upload and delete the files in its `input`
//! folder. Paths on the wire are relative to the library; every one is checked to stay inside it
//! (no `..`, no absolute or hidden parts, no symlinks on the way). Uploads and deletes need the
//! active change, like any content edit, and each one is a checkpoint on it.
//!
//! Several named libraries are supported; a single-object `media` is the library named
//! [`DEFAULT_LIBRARY`].
use super::file_types::{self, MediaRename};
use super::images::{self, ImageFormat};
use super::lifecycle::{Journal, Undo};
use super::mutation::{self as m, Leaf};
use crate::error::ApiError;
use crate::git;
use crate::settings::MediaConfig;
use crate::state::AppState;
use serde::Serialize;
use serde_json::json;
use sha2::{Digest, Sha256};
use std::collections::HashSet;
use std::io::Write;
use std::os::unix::fs::OpenOptionsExt;
use std::path::{Path, PathBuf};
use std::sync::atomic::{AtomicU64, Ordering};

/// The name of the library `media` configures.
pub const DEFAULT_LIBRARY: &str = "default";
/// Files per page when the client doesn't say.
pub const DEFAULT_PER_PAGE: usize = 100;
/// Most files one page may hold.
pub const MAX_PER_PAGE: usize = 500;

/// A file in the library.
#[derive(Debug, Clone, Serialize, PartialEq, Eq)]
pub struct MediaFile {
    pub name: String,
    /// Relative to the library's `input` folder.
    pub path: String,
    /// What an entry stores to link it: `output` + `/` + the encoded path.
    pub url: String,
    pub size: u64,
}

/// A subfolder of the library.
#[derive(Debug, Clone, Serialize, PartialEq, Eq)]
pub struct MediaFolder {
    pub name: String,
    pub path: String,
}

/// One page of a library folder: every subfolder, and a page of its files by name.
#[derive(Debug, Clone, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct MediaListing {
    pub library: String,
    pub input: String,
    pub output: String,
    pub path: String,
    pub folders: Vec<MediaFolder>,
    pub files: Vec<MediaFile>,
    pub page: usize,
    pub per_page: usize,
    pub total: usize,
}

/// The library called `name` in the project's settings.
pub fn library(root: &Path, name: &str) -> Result<MediaConfig, ApiError> {
    let libraries = crate::settings::media_libraries(root).ok_or_else(|| {
        ApiError::enoent("This project has no media library; set media in orso.yml")
            .with_reason("no_media_library")
    })?;
    libraries
        .into_iter()
        .find(|m| m.name == name)
        .ok_or_else(|| {
            ApiError::enoent(format!("no such media library: {name}"))
                .with_reason("no_media_library")
        })
}

/// `rel` checked as a path inside a library: `/`-separated, with no empty, `.`, `..` or hidden
/// parts. `""` is the library itself, allowed only when `root_ok`.
fn library_rel(rel: &str, root_ok: bool) -> Result<&str, ApiError> {
    if rel.is_empty() {
        return if root_ok {
            Ok(rel)
        } else {
            Err(m::unsafe_path("name a file in the media library"))
        };
    }
    let fine = !rel.contains(['\\', '\0'])
        && rel
            .split('/')
            .all(|part| !part.is_empty() && !part.starts_with('.'));
    if !fine {
        return Err(m::unsafe_path("media paths stay inside the library"));
    }
    Ok(rel)
}

/// The project-relative path of `rel` in `media`.
fn project_rel(media: &MediaConfig, rel: &str) -> String {
    if rel.is_empty() {
        media.input.clone()
    } else {
        format!("{}/{rel}", media.input)
    }
}

/// `output/<rel>` with each path segment URL-encoded, as uploads are linked.
fn url(media: &MediaConfig, rel: &str) -> String {
    let encoded: Vec<_> = rel.split('/').map(images::url_segment).collect();
    format!("{}/{}", media.output, encoded.join("/"))
}

fn join(folder: &str, name: &str) -> String {
    if folder.is_empty() {
        name.to_string()
    } else {
        format!("{folder}/{name}")
    }
}

/// List the folder `rel` of the library: subfolders, then `per_page` files from `page` (from 1).
/// Hidden files and symlinks are left out; a missing folder lists nothing.
pub fn list(
    root: &Path,
    name: &str,
    rel: &str,
    page: Option<usize>,
    per_page: Option<usize>,
) -> Result<MediaListing, ApiError> {
    let media = library(root, name)?;
    let rel = library_rel(rel, true)?;
    let dir = m::resolve_as(root, &project_rel(&media, rel), Leaf::Dir)?;
    let mut folders = vec![];
    let mut files = vec![];
    if dir.exists() {
        for e in std::fs::read_dir(&dir)? {
            let e = e?;
            let Some(file_name) = e.file_name().to_str().map(str::to_string) else {
                continue;
            };
            if file_name.starts_with('.') {
                continue;
            }
            let meta = std::fs::symlink_metadata(e.path())?;
            let path = join(rel, &file_name);
            if meta.is_dir() {
                folders.push(MediaFolder {
                    name: file_name,
                    path,
                });
            } else if meta.is_file() {
                files.push(MediaFile {
                    url: url(&media, &path),
                    name: file_name,
                    path,
                    size: meta.len(),
                });
            }
        }
    }
    folders.sort_by(|a, b| a.name.cmp(&b.name));
    files.sort_by(|a, b| a.name.cmp(&b.name));
    let page = page.unwrap_or(1).max(1);
    let per_page = per_page.unwrap_or(DEFAULT_PER_PAGE).clamp(1, MAX_PER_PAGE);
    let total = files.len();
    let files = files
        .into_iter()
        .skip((page - 1).saturating_mul(per_page))
        .take(per_page)
        .collect();
    Ok(MediaListing {
        library: name.to_string(),
        input: media.input,
        output: media.output,
        path: rel.to_string(),
        folders,
        files,
        page,
        per_page,
        total,
    })
}

/// An uploaded file: the client's name and its bytes.
pub struct MediaUpload {
    pub filename: String,
    pub bytes: Vec<u8>,
}

/// Write `uploads` into the folder `rel` of the library under names shaped by the library's
/// `rename` (`-2`, `-3`… on a clash) and commit them on the active change `branch`. Each file's
/// type must be allowed by the library (`categories` / `extensions`), checked from the name and
/// bytes. Nothing is written unless every upload is accepted.
pub async fn upload(
    state: &AppState,
    project: &str,
    name: &str,
    branch: &str,
    rel: &str,
    uploads: Vec<MediaUpload>,
) -> Result<Vec<MediaFile>, ApiError> {
    let root = m::project_root(state, project).await?;
    let lock = m::lock_for(&root);
    let _guard = lock.lock().await;
    let media = library(&root, name)?;
    let allowed = media.allowed_extensions().map_err(ApiError::badreq)?;
    let rel = library_rel(rel, true)?;
    let folder_rel = project_rel(&media, rel);
    let dir = m::resolve_as(&root, &folder_rel, Leaf::Dir)?;
    if uploads.is_empty() {
        return Err(ApiError::badreq("choose at least one file to upload"));
    }
    if uploads.len() > images::MAX_IMAGES {
        return Err(ApiError::badreq(format!(
            "upload at most {} files at once",
            images::MAX_IMAGES
        )));
    }
    let image_exts = file_types::category_extensions("image").unwrap();
    let mut formats: Vec<Option<ImageFormat>> = Vec::with_capacity(uploads.len());
    for u in &uploads {
        if u.bytes.len() > images::MAX_IMAGE_BYTES {
            return Err(images::too_large(&u.filename));
        }
        // Detect image bytes first so a cleaned name (`.hidden.png` → `hidden.png`) is used for
        // the type check, matching how the file will be stored.
        let detected = images::validate_upload(&u.bytes).ok();
        let probe = images::media_name(&u.filename, detected);
        file_types::refuse_disallowed(&probe, &u.bytes, &allowed)?;
        let ext = file_types::file_extension(&probe);
        // Image extensions still get the full structural check and a corrected extension.
        let format = if image_exts.iter().any(|e| *e == ext) {
            Some(match detected {
                Some(format) => format,
                None => images::validate_upload(&u.bytes).map_err(|mut e| {
                    e.message = format!("{}: {}", u.filename, e.message);
                    e
                })?,
            })
        } else {
            None
        };
        formats.push(format);
    }
    m::require_content_change(&root, branch).await?;

    // Names as a save would choose them: the first free `name.ext`, `name-2.ext`, ...
    // compared case-insensitively for case-insensitive filesystems.
    let mut taken = HashSet::new();
    if dir.exists() {
        for e in std::fs::read_dir(&dir)? {
            taken.insert(e?.file_name().to_string_lossy().to_lowercase());
        }
    }
    let mut names = Vec::with_capacity(uploads.len());
    for (u, format) in uploads.iter().zip(&formats) {
        // Seed with name + content hash so identical names in one batch still diverge for `random`.
        let seed = {
            let mut hasher = Sha256::new();
            hasher.update(u.filename.as_bytes());
            hasher.update(&u.bytes);
            format!("{:x}", hasher.finalize())
        };
        let renamed = file_types::rename_filename(&u.filename, media.rename, &seed);
        // Never hidden: the library neither lists nor deletes a name starting with `.`.
        let base = match media.rename {
            MediaRename::Keep | MediaRename::Safe | MediaRename::Random => {
                if matches!(media.rename, MediaRename::Keep) {
                    images::media_name(&renamed, *format)
                } else {
                    // safe/random already produced the stem; keep that extension.
                    let cleaned = images::media_name(&renamed, *format);
                    // Prefer the rename policy's stem with the corrected extension.
                    match (renamed.rsplit_once('.'), cleaned.rsplit_once('.')) {
                        (Some((stem, _)), Some((_, ext))) => format!("{stem}.{ext}"),
                        _ => cleaned,
                    }
                }
            }
        };
        let base = match base.trim_start_matches(['.', ' ']) {
            rest if rest.starts_with(|c: char| c != '.') && rest.contains('.') => rest.to_string(),
            _ => match format {
                Some(format) => format!("image.{}", format.extension()),
                None => "file.bin".into(),
            },
        };
        let (stem, ext) = base.rsplit_once('.').unwrap_or((base.as_str(), ""));
        let chosen = (1..)
            .map(|n| match n {
                1 => base.clone(),
                n => format!("{stem}-{n}.{ext}"),
            })
            .find(|n| !taken.contains(&n.to_lowercase()))
            .unwrap();
        taken.insert(chosen.to_lowercase());
        names.push(chosen);
    }

    let mut journal = Journal::default();
    let applied = (|| {
        let mut created = vec![];
        let dir = m::create_dirs(&root, &folder_rel, &mut created);
        journal.0.extend(created.into_iter().map(Undo::RemoveDir));
        let dir = dir?;
        for (u, name) in uploads.iter().zip(&names) {
            let target = dir.join(name);
            write_new(&target, &u.bytes)?;
            journal.0.push(Undo::Remove(target));
        }
        Ok::<_, ApiError>(())
    })();
    if let Err(e) = applied {
        return Err(journal.fail(e));
    }
    let paths: Vec<PathBuf> = names
        .iter()
        .map(|n| PathBuf::from(format!("{folder_rel}/{n}")))
        .collect();
    let summary = match names.as_slice() {
        [one] => format!("Upload {one} to media"),
        many => format!("Upload {} files to media", many.len()),
    };
    let checkpoint = match git::checkpoint_paths(&root, &summary, &paths).await {
        Ok(cp) => cp,
        Err(e) => return Err(journal.fail(e)),
    };
    for path in &paths {
        state.events.emit(
            "fs.change",
            json!({ "projectId": project, "path": path, "kind": "create" }),
        );
    }
    m::emit_checkpoint(state, project, checkpoint);
    Ok(names
        .into_iter()
        .zip(&uploads)
        .map(|(file_name, u)| {
            let path = join(rel, &file_name);
            MediaFile {
                url: url(&media, &path),
                name: file_name,
                path,
                size: u.bytes.len() as u64,
            }
        })
        .collect())
}

/// Create `target` with `bytes`, never replacing or following anything already there.
fn write_new(target: &Path, bytes: &[u8]) -> Result<(), ApiError> {
    let mut file = std::fs::OpenOptions::new()
        .write(true)
        .create_new(true)
        .mode(0o644)
        .custom_flags(libc::O_NOFOLLOW)
        .open(target)
        .map_err(|e| {
            if e.kind() == std::io::ErrorKind::AlreadyExists {
                let name = target.file_name().unwrap_or_default().to_string_lossy();
                ApiError::conflict(format!("{name} appeared during the upload; upload again"))
                    .with_reason("stale_content")
            } else {
                e.into()
            }
        })?;
    let written = file.write_all(bytes).and_then(|()| file.sync_all());
    if let Err(e) = written {
        let _ = std::fs::remove_file(target);
        return Err(e.into());
    }
    Ok(())
}

fn uncommitted(rel: &str) -> ApiError {
    ApiError::conflict(format!(
        "{rel} has changes that aren't saved in the project's history, so a delete couldn't be undone; save or discard them first"
    ))
    .with_reason("uncommitted_media")
}

/// Delete the library file `rel` and commit the removal on the active change `branch`. Only a
/// regular file inside the library, committed as it is (so history can restore it), can go. The
/// file is set aside until the commit lands, so a failed commit puts it back.
pub async fn delete(
    state: &AppState,
    project: &str,
    name: &str,
    branch: &str,
    rel: &str,
) -> Result<(), ApiError> {
    let root = m::project_root(state, project).await?;
    let lock = m::lock_for(&root);
    let _guard = lock.lock().await;
    images::cleanup_orphans(&root);
    let media = library(&root, name)?;
    let rel = library_rel(rel, false)?;
    let file_rel = project_rel(&media, rel);
    let target = m::resolve(&root, &file_rel)?;
    if std::fs::symlink_metadata(&target).is_err() {
        return Err(ApiError::enoent(format!(
            "{rel} is not in the media library"
        )));
    }
    m::require_content_change(&root, branch).await?;
    // Only a file committed as it is can come back from history; anything else would be lost.
    let status = git::run_env(
        &root,
        &["status", "--porcelain", "--ignored", "--", &file_rel],
        &[("GIT_LITERAL_PATHSPECS".into(), "1".into())],
    )
    .await?;
    if !status.trim().is_empty() {
        return Err(uncommitted(rel));
    }

    // Set aside in the staging folder (same filesystem; swept by the next content mutation if
    // the process dies before the commit).
    static COUNTER: AtomicU64 = AtomicU64::new(0);
    let staging = m::resolve_as(&root, images::STAGING, Leaf::Dir)?;
    match std::fs::create_dir(&staging) {
        Ok(()) => {}
        Err(e) if e.kind() == std::io::ErrorKind::AlreadyExists => {}
        Err(e) => return Err(e.into()),
    }
    let aside = staging.join(format!(
        "{}-{}-deleted",
        std::process::id(),
        COUNTER.fetch_add(1, Ordering::Relaxed)
    ));
    // Resolve again under the lock: the folders on the way could have changed while git ran.
    if m::resolve(&root, &file_rel)? != target {
        return Err(m::unsafe_path(
            "the media folder changed during the delete; try again",
        ));
    }
    std::fs::rename(&target, &aside)?;
    let journal = Journal(vec![Undo::Move {
        from: aside.clone(),
        to: target,
    }]);
    let summary = format!("Delete {rel} from media");
    let paths = [PathBuf::from(&file_rel)];
    let checkpoint = match git::checkpoint_paths(&root, &summary, &paths).await {
        // No commit means nothing in history holds the file: put it back.
        Ok(None) => return Err(journal.fail(uncommitted(rel))),
        Ok(cp) => cp,
        Err(e) => return Err(journal.fail(e)),
    };
    if let Err(e) = std::fs::remove_file(&aside) {
        eprintln!(
            "orso: deleted {file_rel} but could not remove {}: {e}",
            aside.display()
        );
    }
    state.events.emit(
        "fs.change",
        json!({ "projectId": project, "path": file_rel, "kind": "remove" }),
    );
    m::emit_checkpoint(state, project, checkpoint);
    Ok(())
}

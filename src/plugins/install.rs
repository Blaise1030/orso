//! Installing a partner plugin's skill into a project, and the project's install list.
//!
//! The skill is a `.tar.gz` named by the signed catalog. It is hashed before anything is
//! unpacked, unpacked into a sibling temp dir, and moved into `.agents/skills/<id>/` only once
//! every entry has passed. Everything written lives under that one folder.

use std::io::Read;
use std::path::{Component, Path, PathBuf};
use std::time::{SystemTime, UNIX_EPOCH};

use serde::{Deserialize, Serialize};
use serde_json::json;
use sha2::{Digest, Sha256};

use super::valid_id;
use crate::error::ApiError;
use crate::error::ErrorCode;
use crate::events::{PLUGIN_INSTALLED, PLUGIN_REMOVED};
use crate::state::AppState;

/// Cap on the bytes a skill may unpack to (counted as they are read, not as declared).
pub const MAX_UNPACKED_BYTES: u64 = 5 * 1024 * 1024;
/// Cap on the entries in one skill tarball.
const MAX_ENTRIES: usize = 2000;
/// Cap on the downloaded (compressed) tarball.
pub const MAX_DOWNLOAD_BYTES: u64 = 10 * 1024 * 1024;

/// Serialises read-modify-write of install lists and the install/unpack steps.
static LOCK: tokio::sync::Mutex<()> = tokio::sync::Mutex::const_new(());

fn unsafe_skill(why: impl std::fmt::Display) -> ApiError {
    ApiError::badreq(format!("unsafe skill archive: {why}")).with_reason("unsafe_skill")
}

/// Removes the temp dir on drop unless disarmed.
struct Partial(Option<PathBuf>);

impl Drop for Partial {
    fn drop(&mut self) {
        if let Some(p) = self.0.take() {
            let _ = std::fs::remove_dir_all(p);
        }
    }
}

/// Unpack a skill `.tar.gz` into `dest` (which must not exist yet). Only regular files and
/// directories are accepted; absolute paths, `..`, links and anything else are refused, as is a
/// total over [`MAX_UNPACKED_BYTES`]. `root` is the project folder: nothing is created above it. Nothing is left at `dest` or beside it on error.
pub fn unpack_skill(tar_gz: &[u8], dest: &Path, root: &Path) -> Result<(), ApiError> {
    let parent = dest
        .parent()
        .ok_or_else(|| ApiError::badreq("bad skill destination"))?;
    let id = dest
        .file_name()
        .and_then(|n| n.to_str())
        .ok_or_else(|| ApiError::badreq("bad skill destination"))?;
    // Missing parents (e.g. `.agents/skills`) are only created once the archive has passed, so
    // a rejected skill leaves the project untouched. The temp dir goes in the nearest existing
    // ancestor, which is on the same filesystem as `dest`. The walk never goes above `root`
    // (the project folder), which must already exist.
    if !dest.starts_with(root) || !root.is_dir() {
        return Err(ApiError::badreq("bad skill destination"));
    }
    let mut missing = Vec::new();
    let mut base = parent;
    while !base.exists() {
        if base == root {
            return Err(ApiError::badreq("bad skill destination"));
        }
        missing.push(base.to_path_buf());
        base = base
            .parent()
            .ok_or_else(|| ApiError::badreq("bad skill destination"))?;
    }
    let tmp = base.join(format!(".{id}.partial-{:016x}", rand::random::<u64>()));
    std::fs::create_dir(&tmp)?;
    let mut guard = Partial(Some(tmp.clone()));
    unpack_into(tar_gz, &tmp)?;
    std::fs::create_dir_all(parent)?;
    if let Err(e) = std::fs::rename(&tmp, dest) {
        for dir in &missing {
            let _ = std::fs::remove_dir(dir);
        }
        return Err(e.into());
    }
    guard.0 = None;
    Ok(())
}

/// Hard cap on decompressed bytes read from the archive: the content cap, plus a 1 KiB
/// allowance per entry for headers and padding, plus 1 MiB for long-name/pax records. It bounds
/// everything the tar reader consumes, including entries it buffers or skips.
const MAX_STREAM_BYTES: u64 = MAX_UNPACKED_BYTES + MAX_ENTRIES as u64 * 1024 + 1024 * 1024;

fn unpack_into(tar_gz: &[u8], root: &Path) -> Result<(), ApiError> {
    let limited = flate2::read::GzDecoder::new(tar_gz).take(MAX_STREAM_BYTES);
    let mut archive = tar::Archive::new(limited);
    // Filesystem errors here are caused by the archive's contents (duplicate or clashing
    // names), so they are the archive's fault, not an internal error.
    let fs_err = |e: std::io::Error| unsafe_skill(format!("cannot unpack entry ({e})"));
    let entries = archive
        .entries()
        .map_err(|e| unsafe_skill(format!("not a gzip tarball ({e})")))?;
    let mut total: u64 = 0;
    for (n, entry) in entries.enumerate() {
        if n >= MAX_ENTRIES {
            return Err(unsafe_skill("too many entries"));
        }
        let mut entry = entry.map_err(|e| unsafe_skill(format!("unreadable entry ({e})")))?;
        let kind = entry.header().entry_type();
        // Pax global headers are metadata only (`git archive` writes one).
        if kind == tar::EntryType::XGlobalHeader {
            continue;
        }
        let raw = entry
            .path()
            .map_err(|e| unsafe_skill(format!("bad entry path ({e})")))?
            .into_owned();
        let mut rel = PathBuf::new();
        for c in raw.components() {
            match c {
                Component::Normal(p) => rel.push(p),
                Component::CurDir => {}
                _ => {
                    return Err(unsafe_skill(format!(
                        "path {} is not allowed",
                        raw.display()
                    )))
                }
            }
        }
        let target = root.join(&rel);
        if kind.is_dir() {
            if !rel.as_os_str().is_empty() {
                std::fs::create_dir_all(&target).map_err(fs_err)?;
            }
            continue;
        }
        if !kind.is_file() || rel.as_os_str().is_empty() {
            return Err(unsafe_skill(format!(
                "{} is not a regular file or directory",
                raw.display()
            )));
        }
        let declared = entry.size();
        total = total.saturating_add(declared);
        if total > MAX_UNPACKED_BYTES {
            return Err(unsafe_skill("unpacked size over the limit"));
        }
        if let Some(dir) = target.parent() {
            std::fs::create_dir_all(dir).map_err(fs_err)?;
        }
        let exec = entry.header().mode().unwrap_or(0) & 0o100 != 0;
        let mut out = open_new(&target, if exec { 0o755 } else { 0o644 }).map_err(fs_err)?;
        // Count what is really read: a header may under-declare.
        let copied =
            std::io::copy(&mut (&mut entry).take(declared + 1), &mut out).map_err(fs_err)?;
        if copied != declared {
            return Err(unsafe_skill("entry size does not match its header"));
        }
    }
    // Hitting the byte cap truncates the stream, which can look like a clean end of archive.
    if archive.into_inner().limit() == 0 {
        return Err(unsafe_skill("archive expands past the size limit"));
    }
    Ok(())
}

fn open_new(path: &Path, mode: u32) -> std::io::Result<std::fs::File> {
    use std::os::unix::fs::OpenOptionsExt;
    // `create_new` refuses an existing file or symlink, so a repeated name cannot redirect a write.
    std::fs::OpenOptions::new()
        .write(true)
        .create_new(true)
        .mode(mode)
        .open(path)
}

#[derive(Serialize, Deserialize, Clone, Debug, PartialEq, Eq)]
#[serde(rename_all = "camelCase")]
pub struct InstallRecord {
    pub id: String,
    pub installed_at: u64,
}

#[derive(Serialize, Debug)]
#[serde(rename_all = "camelCase")]
pub struct InstalledView {
    pub installed: Vec<InstallRecord>,
    pub skill_folders: Vec<String>,
}

fn now_secs() -> u64 {
    SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map(|d| d.as_secs())
        .unwrap_or(0)
}

/// Reject an id the catalog could not have produced, before it reaches a path.
pub fn check_id(id: &str) -> Result<(), ApiError> {
    if valid_id(id) {
        Ok(())
    } else {
        Err(ApiError::badreq(format!("invalid plugin id: {id}")))
    }
}

fn installs_path(state: &AppState, project_id: &str) -> PathBuf {
    state
        .config
        .runtime_dir
        .join("plugins/projects")
        .join(project_id)
        .join("installs.json")
}

/// A missing or unreadable list is an empty one.
fn read_installs(path: &Path) -> Vec<InstallRecord> {
    std::fs::read(path)
        .ok()
        .and_then(|b| serde_json::from_slice(&b).ok())
        .unwrap_or_default()
}

fn write_installs(path: &Path, list: &[InstallRecord]) -> Result<(), ApiError> {
    let bytes =
        serde_json::to_vec(list).map_err(|e| ApiError::new(ErrorCode::Io, e.to_string()))?;
    crate::fs::write_private(path, &bytes)
}

/// `{project}/.agents/skills`, refusing a symlinked `.agents` or `.agents/skills` that would
/// send writes outside the project.
fn skills_root(project: &Path) -> Result<PathBuf, ApiError> {
    let mut p = project.to_path_buf();
    for part in [".agents", "skills"] {
        p.push(part);
        if let Ok(m) = std::fs::symlink_metadata(&p) {
            if m.file_type().is_symlink() || !m.is_dir() {
                return Err(ApiError::sandbox(format!(
                    "{part} must be a plain directory"
                )));
            }
        }
    }
    Ok(p)
}

fn exists(p: &Path) -> bool {
    std::fs::symlink_metadata(p).is_ok()
}

fn sha256_hex(bytes: &[u8]) -> String {
    Sha256::digest(bytes)
        .iter()
        .map(|b| format!("{b:02x}"))
        .collect()
}

/// The registered project folder, which must still exist: nothing is created above it.
async fn existing_project_dir(state: &AppState, project_id: &str) -> Result<PathBuf, ApiError> {
    let dir = crate::http::project_dir(state, project_id).await?;
    if dir.is_dir() {
        Ok(dir)
    } else {
        Err(ApiError::enoent(format!(
            "project folder is missing: {project_id}"
        )))
    }
}

pub async fn install(
    state: &AppState,
    project_id: &str,
    plugin_id: &str,
) -> Result<InstallRecord, ApiError> {
    check_id(plugin_id)?;
    let entry = state
        .plugins
        .entry(plugin_id)
        .await
        .ok_or_else(|| ApiError::enoent(format!("no such plugin: {plugin_id}")))?;
    let project = existing_project_dir(state, project_id).await?;
    let _guard = LOCK.lock().await;

    let list_path = installs_path(state, project_id);
    let mut list = read_installs(&list_path);
    if let Some(found) = list.iter().find(|r| r.id == plugin_id) {
        return Ok(found.clone());
    }

    let root = skills_root(&project)?;
    let dest = root.join(plugin_id);
    let mut created = false;
    if !exists(&dest) {
        let bytes = state
            .plugins
            .download(&entry.skill.url, MAX_DOWNLOAD_BYTES)
            .await?;
        if !sha256_hex(&bytes).eq_ignore_ascii_case(entry.skill.sha256.trim()) {
            return Err(
                ApiError::badreq("skill download does not match the catalog hash")
                    .with_reason("skill_hash_mismatch"),
            );
        }
        let to = dest.clone();
        let root_dir = project.clone();
        tokio::task::spawn_blocking(move || unpack_skill(&bytes, &to, &root_dir))
            .await
            .map_err(|e| ApiError::new(ErrorCode::Io, e.to_string()))??;
        created = true;
    }

    let record = InstallRecord {
        id: plugin_id.to_string(),
        installed_at: now_secs(),
    };
    list.push(record.clone());
    if let Err(e) = write_installs(&list_path, &list) {
        if created {
            let _ = std::fs::remove_dir_all(&dest);
        }
        return Err(e);
    }
    state.events.emit(
        PLUGIN_INSTALLED,
        json!({ "projectId": project_id, "pluginId": plugin_id }),
    );
    Ok(record)
}

pub async fn uninstall(
    state: &AppState,
    project_id: &str,
    plugin_id: &str,
    remove_skill: bool,
) -> Result<(), ApiError> {
    check_id(plugin_id)?;
    let project = existing_project_dir(state, project_id).await?;
    let _guard = LOCK.lock().await;

    let list_path = installs_path(state, project_id);
    let mut list = read_installs(&list_path);
    let before = list.len();
    list.retain(|r| r.id != plugin_id);
    if list.len() != before {
        write_installs(&list_path, &list)?;
    }
    if remove_skill {
        let dest = skills_root(&project)?.join(plugin_id);
        match std::fs::symlink_metadata(&dest) {
            Ok(m) if m.is_dir() => std::fs::remove_dir_all(&dest)?,
            // A link or file where the folder should be is not ours to follow.
            Ok(_) => std::fs::remove_file(&dest)?,
            Err(_) => {}
        }
    }
    state.events.emit(
        PLUGIN_REMOVED,
        json!({ "projectId": project_id, "pluginId": plugin_id }),
    );
    Ok(())
}

pub async fn installed(state: &AppState, project_id: &str) -> Result<InstalledView, ApiError> {
    let project = existing_project_dir(state, project_id).await?;
    let installed = read_installs(&installs_path(state, project_id));
    let root = skills_root(&project)?;
    let skill_folders = state
        .plugins
        .view()
        .await
        .entries
        .into_iter()
        .map(|e| e.id)
        .filter(|id| root.join(id).is_dir())
        .collect();
    Ok(InstalledView {
        installed,
        skill_folders,
    })
}

#[cfg(test)]
mod tests {
    use super::*;
    use flate2::write::GzEncoder;
    use flate2::Compression;
    use tar::{Builder, EntryType, Header};

    enum E<'a> {
        File(&'a str, &'a [u8]),
        Sym(&'a str, &'a str),
        Hard(&'a str, &'a str),
        Raw(&'a str, &'a [u8]),
        Big(&'a str, u64),
    }

    fn tarball(entries: &[E]) -> Vec<u8> {
        let mut b = Builder::new(Vec::new());
        for e in entries {
            let mut h = Header::new_gnu();
            match e {
                E::File(p, d) => {
                    h.set_size(d.len() as u64);
                    h.set_mode(0o644);
                    b.append_data(&mut h, p, *d).unwrap();
                }
                E::Sym(p, t) | E::Hard(p, t) => {
                    h.set_entry_type(if matches!(e, E::Sym(..)) {
                        EntryType::Symlink
                    } else {
                        EntryType::Link
                    });
                    h.set_size(0);
                    h.set_mode(0o644);
                    b.append_link(&mut h, p, t).unwrap();
                }
                E::Raw(p, d) => {
                    h.set_size(d.len() as u64);
                    h.set_mode(0o644);
                    h.as_old_mut().name[..p.len()].copy_from_slice(p.as_bytes());
                    h.set_cksum();
                    b.append(&h, *d).unwrap();
                }
                E::Big(p, n) => {
                    h.set_size(*n);
                    h.set_mode(0o644);
                    b.append_data(&mut h, p, std::io::repeat(0).take(*n))
                        .unwrap();
                }
            }
        }
        let raw = b.into_inner().unwrap();
        let mut gz = GzEncoder::new(Vec::new(), Compression::fast());
        std::io::Write::write_all(&mut gz, &raw).unwrap();
        gz.finish().unwrap()
    }

    fn leftovers(dir: &Path) -> Vec<String> {
        std::fs::read_dir(dir)
            .unwrap()
            .map(|e| e.unwrap().file_name().to_string_lossy().into_owned())
            .collect()
    }

    fn rejected(entries: &[E]) {
        let tmp = tempfile::tempdir().unwrap();
        let dest = tmp.path().join("resend");
        let err = unpack_skill(&tarball(entries), &dest, tmp.path()).unwrap_err();
        assert_eq!(err.reason, Some("unsafe_skill"));
        assert!(!dest.exists());
        assert!(
            leftovers(tmp.path()).is_empty(),
            "{:?}",
            leftovers(tmp.path())
        );
    }

    #[test]
    fn valid_tree_unpacks() {
        let tmp = tempfile::tempdir().unwrap();
        let dest = tmp.path().join("resend");
        let tgz = tarball(&[E::File("SKILL.md", b"hi"), E::File("refs/a.md", b"a")]);
        unpack_skill(&tgz, &dest, tmp.path()).unwrap();
        assert_eq!(std::fs::read(dest.join("SKILL.md")).unwrap(), b"hi");
        assert_eq!(std::fs::read(dest.join("refs/a.md")).unwrap(), b"a");
        assert_eq!(leftovers(tmp.path()), ["resend"]);
    }

    #[test]
    fn duplicate_name_is_rejected_as_unsafe() {
        rejected(&[E::File("SKILL.md", b"a"), E::File("SKILL.md", b"b")]);
        rejected(&[E::File("a", b"a"), E::File("a/b", b"b")]);
    }

    #[test]
    fn oversized_long_name_or_directory_payload_is_rejected() {
        // A GNU long-name record the tar reader would buffer whole.
        let mut b = Builder::new(Vec::new());
        let mut h = Header::new_gnu();
        h.set_entry_type(EntryType::GNULongName);
        h.set_size(MAX_STREAM_BYTES + 1);
        h.set_cksum();
        b.append(&h, std::io::repeat(b'a').take(MAX_STREAM_BYTES + 1))
            .unwrap();
        let mut gz = GzEncoder::new(Vec::new(), Compression::fast());
        std::io::Write::write_all(&mut gz, &b.into_inner().unwrap()).unwrap();
        let tgz = gz.finish().unwrap();
        let tmp = tempfile::tempdir().unwrap();
        let dest = tmp.path().join("resend");
        let err = unpack_skill(&tgz, &dest, tmp.path()).unwrap_err();
        assert_eq!(err.reason, Some("unsafe_skill"));
        assert!(leftovers(tmp.path()).is_empty());

        // A directory entry with a huge payload the reader would skip uncounted.
        let mut b = Builder::new(Vec::new());
        let mut h = Header::new_gnu();
        h.set_entry_type(EntryType::Directory);
        h.set_path("d/").unwrap();
        h.set_size(MAX_STREAM_BYTES + 1);
        h.set_cksum();
        b.append(&h, std::io::repeat(0).take(MAX_STREAM_BYTES + 1))
            .unwrap();
        let mut gz = GzEncoder::new(Vec::new(), Compression::fast());
        std::io::Write::write_all(&mut gz, &b.into_inner().unwrap()).unwrap();
        let err = unpack_skill(&gz.finish().unwrap(), &dest, tmp.path()).unwrap_err();
        assert_eq!(err.reason, Some("unsafe_skill"));
        assert!(leftovers(tmp.path()).is_empty());
    }

    #[test]
    fn missing_parents_are_not_left_behind_on_rejection() {
        let tmp = tempfile::tempdir().unwrap();
        let dest = tmp.path().join(".agents/skills/resend");
        let tgz = tarball(&[E::File("SKILL.md", b"x"), E::Sym("l", "/etc/passwd")]);
        assert!(unpack_skill(&tgz, &dest, tmp.path()).is_err());
        assert!(leftovers(tmp.path()).is_empty());
        unpack_skill(&tarball(&[E::File("SKILL.md", b"x")]), &dest, tmp.path()).unwrap();
        assert!(dest.join("SKILL.md").exists());
    }

    #[test]
    fn pax_global_header_is_skipped() {
        let mut b = Builder::new(Vec::new());
        let payload = b"52 comment=0123456789abcdef0123456789abcdef01234567\n";
        let mut h = Header::new_ustar();
        h.set_entry_type(EntryType::XGlobalHeader);
        h.set_path("pax_global_header").unwrap();
        h.set_size(payload.len() as u64);
        h.set_cksum();
        b.append(&h, &payload[..]).unwrap();
        let mut f = Header::new_gnu();
        f.set_size(2);
        f.set_mode(0o644);
        b.append_data(&mut f, "SKILL.md", &b"hi"[..]).unwrap();
        let mut gz = GzEncoder::new(Vec::new(), Compression::fast());
        std::io::Write::write_all(&mut gz, &b.into_inner().unwrap()).unwrap();
        let tmp = tempfile::tempdir().unwrap();
        let dest = tmp.path().join("resend");
        unpack_skill(&gz.finish().unwrap(), &dest, tmp.path()).unwrap();
        assert_eq!(std::fs::read(dest.join("SKILL.md")).unwrap(), b"hi");
        assert_eq!(std::fs::read_dir(&dest).unwrap().count(), 1);
    }

    #[test]
    fn symlink_is_rejected() {
        rejected(&[E::File("SKILL.md", b"x"), E::Sym("l", "/etc/passwd")]);
    }

    #[test]
    fn hardlink_is_rejected() {
        rejected(&[E::File("SKILL.md", b"x"), E::Hard("h", "SKILL.md")]);
    }

    #[test]
    fn parent_dir_is_rejected() {
        rejected(&[E::File("SKILL.md", b"x"), E::Raw("../x", b"y")]);
        rejected(&[E::Raw("a/../../x", b"y")]);
    }

    #[test]
    fn absolute_path_is_rejected() {
        rejected(&[E::File("SKILL.md", b"x"), E::Raw("/etc/x", b"y")]);
    }

    #[test]
    fn oversize_is_rejected() {
        rejected(&[E::Big("big.bin", MAX_UNPACKED_BYTES + 1)]);
    }

    #[test]
    fn total_across_files_is_capped() {
        let half = MAX_UNPACKED_BYTES / 2 + 1;
        rejected(&[E::Big("a", half), E::Big("b", half)]);
    }

    #[test]
    fn not_a_gzip_tarball_is_rejected() {
        let tmp = tempfile::tempdir().unwrap();
        let dest = tmp.path().join("resend");
        let err = unpack_skill(b"nope", &dest, tmp.path()).unwrap_err();
        assert_eq!(err.reason, Some("unsafe_skill"));
        assert!(leftovers(tmp.path()).is_empty());
    }
}

//! Canvas comment pins, `{state_dir}/{project}/pins.json`.
//!
//! A pin marks a spot on a preview frame and remembers the chat session it started. The file
//! holds the project's pins and the next pin number, which only ever goes up, so a number is
//! never reused, even after its pin is deleted. The daemon owns the file (it lives in the state
//! dir, not in the project's working tree, so `git status` is unaffected).
//!
//! Every read and write of one project's file takes that file's lock. A write goes to a temp file
//! that is renamed over the old one, so a failed write leaves the old file intact. An unreadable
//! file is moved aside to `pins.json.bad` and the store starts empty.

use std::collections::HashMap;
use std::path::{Path, PathBuf};
use std::sync::{Arc, Mutex, OnceLock};

use serde::{Deserialize, Serialize};

const FILE: &str = "pins.json";

/// One canvas pin. `number` is its identity within the project.
#[derive(Debug, Clone, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct Pin {
    pub number: u64,
    /// The page path the pin was left on (`/pricing`), without query or origin.
    pub path: String,
    /// The device frame: `desktop`, `tablet` or `mobile`.
    pub device: String,
    /// CSS path of the element the pin sits on.
    pub selector: String,
    /// Source file of the element (dev mode only), when known.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub file: Option<String>,
    /// `line:col` in `file`, when known.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub loc: Option<String>,
    /// Where in the element's box the pin sits, as fractions (0 to 1) of its width and height.
    pub fx: f64,
    pub fy: f64,
    /// The page point (CSS px) where the comment was left.
    pub x: f64,
    pub y: f64,
    /// The chat session the comment started.
    pub session_id: String,
    /// The first note, as typed.
    pub note: String,
    /// Unix milliseconds.
    pub created_at: u64,
    #[serde(default)]
    pub resolved: bool,
}

/// What a caller supplies to create a pin; the store adds the number, time and state.
#[derive(Debug, Clone, PartialEq, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct NewPin {
    pub path: String,
    pub device: String,
    pub selector: String,
    #[serde(default)]
    pub file: Option<String>,
    #[serde(default)]
    pub loc: Option<String>,
    pub fx: f64,
    pub fy: f64,
    pub x: f64,
    pub y: f64,
    pub session_id: String,
    pub note: String,
}

#[derive(Debug, Serialize, Deserialize)]
struct Stored {
    /// The number the next pin gets.
    next: u64,
    pins: Vec<Pin>,
}

impl Default for Stored {
    fn default() -> Self {
        Self {
            next: 1,
            pins: Vec::new(),
        }
    }
}

fn path(state_dir: &Path, project_id: &str) -> PathBuf {
    state_dir.join(project_id).join(FILE)
}

/// One lock per pins file, so projects don't wait on each other.
fn lock_for(file: &Path) -> Arc<Mutex<()>> {
    static LOCKS: OnceLock<Mutex<HashMap<PathBuf, Arc<Mutex<()>>>>> = OnceLock::new();
    let mut locks = LOCKS
        .get_or_init(Default::default)
        .lock()
        .unwrap_or_else(|e| e.into_inner());
    locks.entry(file.to_path_buf()).or_default().clone()
}

/// The stored pins. A missing file is empty; one that isn't valid JSON is moved to
/// `pins.json.bad` (replacing an earlier one) and the store starts empty. Any other read error
/// is returned, so a good file is never moved because of a passing I/O failure.
fn read(file: &Path) -> std::io::Result<Stored> {
    let bytes = match std::fs::read(file) {
        Ok(bytes) => bytes,
        Err(err) if err.kind() == std::io::ErrorKind::NotFound => return Ok(Stored::default()),
        Err(err) => return Err(err),
    };
    Ok(serde_json::from_slice(&bytes).unwrap_or_else(|_| {
        let _ = std::fs::rename(file, file.with_extension("json.bad"));
        Stored::default()
    }))
}

fn write(file: &Path, stored: &Stored) -> std::io::Result<()> {
    if let Some(dir) = file.parent() {
        std::fs::create_dir_all(dir)?;
    }
    let tmp = file.with_extension("json.tmp");
    std::fs::write(&tmp, serde_json::to_vec_pretty(stored)?)?;
    std::fs::rename(tmp, file)
}

fn now_ms() -> u64 {
    std::time::SystemTime::now()
        .duration_since(std::time::UNIX_EPOCH)
        .map(|d| d.as_millis() as u64)
        .unwrap_or(0)
}

/// The project's pins, in the order they were made. A file that can't be read right now lists
/// as empty and is left as it is.
pub fn list(state_dir: &Path, project_id: &str) -> Vec<Pin> {
    let file = path(state_dir, project_id);
    let lock = lock_for(&file);
    let _guard = lock.lock().unwrap_or_else(|e| e.into_inner());
    read(&file).map(|stored| stored.pins).unwrap_or_default()
}

/// Save a pin under the project's next number. On an error nothing is saved and the number is
/// not used up.
pub fn create(state_dir: &Path, project_id: &str, new: NewPin) -> std::io::Result<Pin> {
    let file = path(state_dir, project_id);
    let lock = lock_for(&file);
    let _guard = lock.lock().unwrap_or_else(|e| e.into_inner());
    let mut stored = read(&file)?;
    let pin = Pin {
        number: stored.next,
        path: new.path,
        device: new.device,
        selector: new.selector,
        file: new.file,
        loc: new.loc,
        fx: new.fx,
        fy: new.fy,
        x: new.x,
        y: new.y,
        session_id: new.session_id,
        note: new.note,
        created_at: now_ms(),
        resolved: false,
    };
    stored.next += 1;
    stored.pins.push(pin.clone());
    write(&file, &stored)?;
    Ok(pin)
}

/// Remove a pin. The counter is untouched, so its number is never handed out again.
/// `false` when there was no such pin.
pub fn delete(state_dir: &Path, project_id: &str, number: u64) -> std::io::Result<bool> {
    let file = path(state_dir, project_id);
    let lock = lock_for(&file);
    let _guard = lock.lock().unwrap_or_else(|e| e.into_inner());
    let mut stored = read(&file)?;
    let before = stored.pins.len();
    stored.pins.retain(|p| p.number != number);
    if stored.pins.len() == before {
        return Ok(false);
    }
    write(&file, &stored)?;
    Ok(true)
}

/// Set or clear a pin's resolved flag and return the pin. Nothing else about it changes: its
/// number, chat session and note stay. `None` when there was no such pin.
pub fn set_resolved(
    state_dir: &Path,
    project_id: &str,
    number: u64,
    resolved: bool,
) -> std::io::Result<Option<Pin>> {
    let file = path(state_dir, project_id);
    let lock = lock_for(&file);
    let _guard = lock.lock().unwrap_or_else(|e| e.into_inner());
    let mut stored = read(&file)?;
    let Some(pin) = stored.pins.iter_mut().find(|p| p.number == number) else {
        return Ok(None);
    };
    pin.resolved = resolved;
    let pin = pin.clone();
    write(&file, &stored)?;
    Ok(Some(pin))
}

#[cfg(test)]
mod tests {
    use super::*;

    fn new_pin(note: &str) -> NewPin {
        NewPin {
            path: "/".into(),
            device: "desktop".into(),
            selector: "body > h1".into(),
            file: Some("src/pages/index.astro".into()),
            loc: Some("4:3".into()),
            fx: 0.25,
            fy: 0.5,
            x: 120.0,
            y: 80.0,
            session_id: "chat-1".into(),
            note: note.into(),
        }
    }

    #[test]
    fn numbers_start_at_one_and_go_up_per_project() {
        let tmp = tempfile::tempdir().unwrap();
        let a1 = create(tmp.path(), "a", new_pin("x")).unwrap();
        let a2 = create(tmp.path(), "a", new_pin("y")).unwrap();
        let b1 = create(tmp.path(), "b", new_pin("z")).unwrap();
        assert_eq!((a1.number, a2.number, b1.number), (1, 2, 1));
        let listed: Vec<u64> = list(tmp.path(), "a").iter().map(|p| p.number).collect();
        assert_eq!(listed, vec![1, 2]);
    }

    #[test]
    fn a_deleted_number_is_never_handed_out_again() {
        let tmp = tempfile::tempdir().unwrap();
        create(tmp.path(), "a", new_pin("x")).unwrap();
        create(tmp.path(), "a", new_pin("y")).unwrap();
        assert!(delete(tmp.path(), "a", 2).unwrap());
        let next = create(tmp.path(), "a", new_pin("z")).unwrap();
        assert_eq!(next.number, 3);
        let listed: Vec<u64> = list(tmp.path(), "a").iter().map(|p| p.number).collect();
        assert_eq!(listed, vec![1, 3]);
    }

    #[test]
    fn deleting_a_missing_pin_reports_false_and_changes_nothing() {
        let tmp = tempfile::tempdir().unwrap();
        create(tmp.path(), "a", new_pin("x")).unwrap();
        assert!(!delete(tmp.path(), "a", 9).unwrap());
        assert_eq!(list(tmp.path(), "a").len(), 1);
    }

    #[test]
    fn twenty_concurrent_creates_get_twenty_distinct_numbers() {
        let tmp = tempfile::tempdir().unwrap();
        let dir = Arc::new(tmp.path().to_path_buf());
        let handles: Vec<_> = (0..20)
            .map(|i| {
                let dir = dir.clone();
                std::thread::spawn(move || {
                    create(&dir, "a", new_pin(&format!("note {i}")))
                        .unwrap()
                        .number
                })
            })
            .collect();
        let mut numbers: Vec<u64> = handles.into_iter().map(|h| h.join().unwrap()).collect();
        numbers.sort_unstable();
        assert_eq!(numbers, (1..=20).collect::<Vec<u64>>());
        assert_eq!(list(tmp.path(), "a").len(), 20);
    }

    #[test]
    fn a_corrupt_file_is_moved_aside_and_the_store_starts_empty() {
        let tmp = tempfile::tempdir().unwrap();
        let dir = tmp.path().join("a");
        std::fs::create_dir_all(&dir).unwrap();
        std::fs::write(dir.join("pins.json"), b"{ not json").unwrap();
        assert!(list(tmp.path(), "a").is_empty());
        assert_eq!(
            std::fs::read(dir.join("pins.json.bad")).unwrap(),
            b"{ not json"
        );
        assert!(!dir.join("pins.json").exists());
        // The store works again from here.
        assert!(create(tmp.path(), "a", new_pin("x")).is_ok());
        assert_eq!(list(tmp.path(), "a").len(), 1);
    }

    #[test]
    fn a_file_that_cannot_be_read_is_left_where_it_is_and_creating_fails() {
        let tmp = tempfile::tempdir().unwrap();
        let dir = tmp.path().join("a");
        // A directory where the file should be: reading it fails, and it is not "corrupt JSON".
        std::fs::create_dir_all(dir.join("pins.json")).unwrap();
        assert!(list(tmp.path(), "a").is_empty());
        assert!(create(tmp.path(), "a", new_pin("x")).is_err());
        assert!(dir.join("pins.json").is_dir());
        assert!(!dir.join("pins.json.bad").exists());
    }

    #[test]
    fn a_failed_write_leaves_the_old_file_intact_and_the_number_unused() {
        let tmp = tempfile::tempdir().unwrap();
        create(tmp.path(), "a", new_pin("first")).unwrap();
        let file = tmp.path().join("a").join("pins.json");
        let before = std::fs::read(&file).unwrap();
        // A directory where the temp file goes makes the write fail.
        std::fs::create_dir(tmp.path().join("a").join("pins.json.tmp")).unwrap();
        assert!(create(tmp.path(), "a", new_pin("second")).is_err());
        assert_eq!(std::fs::read(&file).unwrap(), before);
        std::fs::remove_dir(tmp.path().join("a").join("pins.json.tmp")).unwrap();
        assert_eq!(create(tmp.path(), "a", new_pin("retry")).unwrap().number, 2);
    }

    #[test]
    fn a_pin_round_trips_through_the_file_with_every_field() {
        let tmp = tempfile::tempdir().unwrap();
        let saved = create(tmp.path(), "a", new_pin("make this bigger")).unwrap();
        let loaded = list(tmp.path(), "a");
        assert_eq!(loaded, vec![saved.clone()]);
        assert_eq!(saved.note, "make this bigger");
        assert_eq!(saved.session_id, "chat-1");
        assert!(!saved.resolved);
        assert!(saved.created_at > 0);
    }

    #[test]
    fn resolving_changes_the_flag_only_and_reports_a_missing_pin_as_none() {
        let tmp = tempfile::tempdir().unwrap();
        let before = create(tmp.path(), "a", new_pin("x")).unwrap();

        let resolved = set_resolved(tmp.path(), "a", 1, true).unwrap().unwrap();
        assert_eq!(
            resolved,
            Pin {
                resolved: true,
                ..before.clone()
            }
        );
        assert_eq!(list(tmp.path(), "a"), vec![resolved]);
        assert_eq!(
            set_resolved(tmp.path(), "a", 1, false).unwrap().unwrap(),
            before
        );
        assert!(set_resolved(tmp.path(), "a", 7, true).unwrap().is_none());
    }
}

//! Durable app-wide preferences: the first-run dismissal, the assistant order, the
//! project rail's tab order, the keybinding overrides, the first-run tours already seen and
//! the experimental features turned on.
//!
//! The desktop UI is served from an ephemeral `http://127.0.0.1:<port>` origin, so
//! `localStorage` does not survive relaunch. Store these next to managed runtimes
//! under the per-user orso data directory.

use std::collections::BTreeMap;
use std::path::{Path, PathBuf};

use serde::Serialize;

use crate::config::default_runtime_dir;

/// Marker file written when the user skips or finishes onboarding.
const DISMISS_FILE: &str = "setup-dismissed";
/// The user's assistant order (App settings → Assistants), as a JSON array of ids.
const ASSISTANT_ORDER_FILE: &str = "assistant-order.json";
/// The user's project tab order (the rail's drag-to-reorder), as a JSON array of tab ids.
const RAIL_ORDER_FILE: &str = "rail-order.json";
/// The user's keybinding overrides (App settings → Keybindings), as a JSON map.
const KEYBINDINGS_FILE: &str = "keybindings.json";
/// Ids of the first-run tours the user finished or skipped, as a JSON array.
const TOURS_SEEN_FILE: &str = "tours-seen.json";
/// Ids of the experimental features the user turned on (App settings → Experimental).
const FEATURES_FILE: &str = "features.json";

/// Directory that holds app-wide prefs (parent of `runtimes/`).
pub fn prefs_dir() -> PathBuf {
    default_runtime_dir()
        .parent()
        .map(Path::to_path_buf)
        .unwrap_or_else(default_runtime_dir)
}

fn dismiss_path(dir: &Path) -> PathBuf {
    dir.join(DISMISS_FILE)
}

/// Whether onboarding was dismissed on this machine.
pub fn is_dismissed(dir: &Path) -> bool {
    dismiss_path(dir).is_file()
}

/// Persist dismissal so the wizard stays hidden across daemon restarts.
pub fn dismiss(dir: &Path) -> std::io::Result<()> {
    std::fs::create_dir_all(dir)?;
    std::fs::write(dismiss_path(dir), b"1")
}

/// The saved assistant order, first choice first; `None` until the user reorders
/// (or when the file is unreadable, which reads as "no order").
pub fn assistant_order(dir: &Path) -> Option<Vec<String>> {
    read_list(dir, ASSISTANT_ORDER_FILE)
}

/// Persist the assistant order.
pub fn save_assistant_order(dir: &Path, order: &[String]) -> std::io::Result<()> {
    write_list(dir, ASSISTANT_ORDER_FILE, order)
}

/// The saved rail tab order; `None` until the user reorders (or when unreadable).
pub fn rail_order(dir: &Path) -> Option<Vec<String>> {
    read_list(dir, RAIL_ORDER_FILE)
}

/// Persist the rail tab order.
pub fn save_rail_order(dir: &Path, order: &[String]) -> std::io::Result<()> {
    write_list(dir, RAIL_ORDER_FILE, order)
}

/// Keybinding overrides: action id → a key string such as `Mod+Shift+O`, or `None` for no key.
/// The web app decides which ids and keys are valid; this only keeps the map.
pub type Keybindings = BTreeMap<String, Option<String>>;

/// The saved keybinding overrides; `None` until the user changes one (or when the file is
/// unreadable, or isn't a map of key strings, which reads as "no overrides").
pub fn keybindings(dir: &Path) -> Option<Keybindings> {
    read_json(dir, KEYBINDINGS_FILE)
}

/// Persist the keybinding overrides.
pub fn save_keybindings(dir: &Path, overrides: &Keybindings) -> std::io::Result<()> {
    write_json(dir, KEYBINDINGS_FILE, overrides)
}

/// The first-run tours already seen; empty until one is finished or skipped.
pub fn tours_seen(dir: &Path) -> Vec<String> {
    read_list(dir, TOURS_SEEN_FILE).unwrap_or_default()
}

/// Persist the tours already seen.
pub fn save_tours_seen(dir: &Path, tours: &[String]) -> std::io::Result<()> {
    write_list(dir, TOURS_SEEN_FILE, tours)
}

/// The experimental features turned on; empty until one is (or when the file is unreadable).
pub fn features(dir: &Path) -> Vec<String> {
    read_list(dir, FEATURES_FILE).unwrap_or_default()
}

/// Persist the experimental features turned on.
pub fn save_features(dir: &Path, enabled: &[String]) -> std::io::Result<()> {
    write_list(dir, FEATURES_FILE, enabled)
}

fn read_list(dir: &Path, file: &str) -> Option<Vec<String>> {
    read_json(dir, file)
}

fn write_list(dir: &Path, file: &str, list: &[String]) -> std::io::Result<()> {
    write_json(dir, file, list)
}

fn read_json<T: serde::de::DeserializeOwned>(dir: &Path, file: &str) -> Option<T> {
    let bytes = std::fs::read(dir.join(file)).ok()?;
    serde_json::from_slice(&bytes).ok()
}

/// Written to a temp file and renamed, so a crash never leaves half a file behind.
fn write_json<T: Serialize + ?Sized>(dir: &Path, file: &str, value: &T) -> std::io::Result<()> {
    std::fs::create_dir_all(dir)?;
    let tmp = dir.join(format!("{file}.tmp"));
    std::fs::write(&tmp, serde_json::to_vec(value)?)?;
    std::fs::rename(tmp, dir.join(file))
}

#[cfg(test)]
mod tests {
    use super::*;
    use tempfile::tempdir;

    #[test]
    fn dismiss_persists_across_reads() {
        let dir = tempdir().unwrap();
        assert!(!is_dismissed(dir.path()));
        dismiss(dir.path()).unwrap();
        assert!(is_dismissed(dir.path()));
    }

    #[test]
    fn assistant_order_round_trips() {
        let dir = tempdir().unwrap();
        assert_eq!(assistant_order(dir.path()), None);
        let order = vec!["claude".to_string(), "opencode".to_string()];
        save_assistant_order(dir.path(), &order).unwrap();
        assert_eq!(assistant_order(dir.path()), Some(order));
    }

    #[test]
    fn tours_seen_round_trip_and_start_empty() {
        let dir = tempfile::tempdir().unwrap();
        assert!(tours_seen(dir.path()).is_empty());
        save_tours_seen(dir.path(), &["modes".to_string()]).unwrap();
        assert_eq!(tours_seen(dir.path()), vec!["modes".to_string()]);
    }

    #[test]
    fn rail_order_round_trips_apart_from_the_assistant_order() {
        let dir = tempdir().unwrap();
        assert_eq!(rail_order(dir.path()), None);
        let order = vec!["history".to_string(), "preview".to_string()];
        save_rail_order(dir.path(), &order).unwrap();
        assert_eq!(rail_order(dir.path()), Some(order));
        assert_eq!(assistant_order(dir.path()), None);
    }

    #[test]
    fn keybindings_round_trip_keeping_null_as_no_key() {
        let dir = tempdir().unwrap();
        assert_eq!(keybindings(dir.path()), None);
        let mut map = Keybindings::new();
        map.insert("newTask".to_string(), Some("Mod+Shift+K".to_string()));
        map.insert("chat".to_string(), None);
        save_keybindings(dir.path(), &map).unwrap();
        assert_eq!(keybindings(dir.path()), Some(map));
        assert_eq!(rail_order(dir.path()), None);
    }

    #[test]
    fn an_empty_keybindings_map_is_saved_and_differs_from_none() {
        let dir = tempdir().unwrap();
        save_keybindings(dir.path(), &Keybindings::new()).unwrap();
        assert_eq!(keybindings(dir.path()), Some(Keybindings::new()));
    }

    #[test]
    fn keybindings_that_are_not_a_map_of_strings_read_as_none() {
        let dir = tempdir().unwrap();
        for bad in [
            "{not json",
            "[\"Mod+K\"]",
            "{\"newTask\": 7}",
            "{\"newTask\": [\"Mod+K\"]}",
        ] {
            std::fs::write(dir.path().join(KEYBINDINGS_FILE), bad).unwrap();
            assert_eq!(keybindings(dir.path()), None, "{bad}");
        }
    }

    #[test]
    fn unreadable_assistant_order_reads_as_none() {
        let dir = tempdir().unwrap();
        std::fs::write(dir.path().join(ASSISTANT_ORDER_FILE), b"{not json").unwrap();
        assert_eq!(assistant_order(dir.path()), None);
    }
}

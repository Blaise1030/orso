//! Event broadcaster feeding `WS /ws/events`.
//!
//! Every event is a flat JSON object tagged by `"type"` (e.g. `fs.change`). Events are
//! serialised once and fanned out to all subscribers as text frames.

use std::sync::Arc;

use serde_json::{Map, Value};
use tokio::sync::broadcast;

/// A change's pull request was merged: `{ projectId, repo, pr }`. Published by `changes`; `review`
/// subscribes to tidy that change's screenshot assets.
pub const CHANGE_MERGED: &str = "change.merged";

/// An agent asked for a screenshot of the preview: `{ projectId, requestId, path, device }`.
/// Published by `preview` (`orso ctl screenshot`); every open app window hears it and the first
/// to answer `POST /api/projects/{id}/screenshots/{requestId}` wins.
pub const PREVIEW_CAPTURE: &str = "preview.capture";

/// A partner plugin's skill was installed in a project: `{ projectId, pluginId }`. Published by
/// `plugins`.
pub const PLUGIN_INSTALLED: &str = "plugin.installed";

/// A partner plugin was removed from a project: `{ projectId, pluginId }`. Published by `plugins`.
pub const PLUGIN_REMOVED: &str = "plugin.removed";

/// orso's own git became ready, or was updated: `{ version }`. Published by the "git is ready"
/// subscriber in `composition` once git runs from the new install. Modules that skipped work
/// while git was downloading subscribe and run it again.
pub const GIT_READY: &str = "git.ready";

/// Events buffered per subscriber before a slow consumer starts lagging.
const CAPACITY: usize = 1024;

#[derive(Clone)]
pub struct EventBus {
    tx: broadcast::Sender<Arc<str>>,
}

impl Default for EventBus {
    fn default() -> Self {
        Self::new()
    }
}

impl EventBus {
    pub fn new() -> Self {
        Self {
            tx: broadcast::channel(CAPACITY).0,
        }
    }

    /// Broadcast `{ "type": kind, ..fields }`. `fields` must be a JSON object. Having no
    /// subscribers is not an error.
    pub fn emit(&self, kind: &str, fields: Value) {
        let mut obj = match fields {
            Value::Object(m) => m,
            _ => Map::new(),
        };
        // The tag is authoritative: set last so fields cannot spoof it.
        obj.insert("type".into(), Value::String(kind.to_string()));
        if let Ok(text) = serde_json::to_string(&Value::Object(obj)) {
            let _ = self.tx.send(text.into());
        }
    }

    /// Receive serialised events emitted from now on.
    pub fn subscribe(&self) -> broadcast::Receiver<Arc<str>> {
        self.tx.subscribe()
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    #[test]
    fn events_are_flat_and_tagged() {
        let bus = EventBus::new();
        let mut rx = bus.subscribe();
        bus.emit("fs.change", json!({ "path": "a.md", "type": "spoofed" }));
        let v: Value = serde_json::from_str(&rx.try_recv().unwrap()).unwrap();
        assert_eq!(v["path"], "a.md");
        assert_eq!(v["type"], "fs.change");
    }

    #[test]
    fn emit_without_subscribers_is_fine() {
        EventBus::new().emit("x", json!({}));
    }
}

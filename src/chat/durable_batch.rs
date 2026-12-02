//! Per-chat durable write queue: hot deltas stay in memory until a flush
//! boundary; history/broadcast stay eager in [`super::manager`].

use std::path::{Path, PathBuf};
use std::time::{Duration, Instant};

use super::chunk::UiChunk;
use super::transcript::{append_batch, is_durable_immediate};

const FLUSH_BYTES: usize = 65_536;
const FLUSH_AFTER: Duration = Duration::from_millis(50);

/// Pending JSONL lines for one live chat.
pub struct DurableBatch {
    state_dir: PathBuf,
    project_id: String,
    chat_id: String,
    pending: Vec<UiChunk>,
    pending_bytes: usize,
    since: Option<Instant>,
}

impl DurableBatch {
    pub fn new(state_dir: PathBuf, project_id: String, chat_id: String) -> Self {
        Self {
            state_dir,
            project_id,
            chat_id,
            pending: Vec::new(),
            pending_bytes: 0,
            since: None,
        }
    }

    pub fn state_dir(&self) -> &Path {
        &self.state_dir
    }

    /// Queue or write `chunk`. Callers must already have updated history/broadcast.
    pub fn note(&mut self, chunk: UiChunk) {
        if is_durable_immediate(&chunk) {
            self.pending.push(chunk);
            self.flush();
            return;
        }
        self.pending_bytes = self.pending_bytes.saturating_add(chunk_bytes(&chunk));
        if self.since.is_none() {
            self.since = Some(Instant::now());
        }
        self.pending.push(chunk);
        let aged = self.since.is_some_and(|t| t.elapsed() >= FLUSH_AFTER);
        if self.pending_bytes >= FLUSH_BYTES || aged {
            self.flush();
        }
    }

    pub fn flush(&mut self) {
        if self.pending.is_empty() {
            return;
        }
        let chunks = std::mem::take(&mut self.pending);
        self.pending_bytes = 0;
        self.since = None;
        if let Err(e) = append_batch(&self.state_dir, &self.project_id, &self.chat_id, &chunks) {
            eprintln!(
                "orso: failed to write transcript of {}/{}: {e}",
                self.project_id, self.chat_id
            );
        }
    }
}

impl Drop for DurableBatch {
    fn drop(&mut self) {
        self.flush();
    }
}

fn chunk_bytes(chunk: &UiChunk) -> usize {
    serde_json::to_string(chunk)
        .map(|s| s.len() + 1)
        .unwrap_or(0)
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::chat::transcript::{self, load};

    fn delta(text: &str) -> UiChunk {
        UiChunk::TextDelta {
            session_id: "s".into(),
            text: text.into(),
        }
    }

    fn turn_end() -> UiChunk {
        UiChunk::TurnEnd {
            session_id: "s".into(),
            stop_reason: "end_turn".into(),
        }
    }

    fn permission() -> UiChunk {
        UiChunk::Permission {
            session_id: "s".into(),
            request_id: "1".into(),
            tool_call: serde_json::json!({}),
            options: serde_json::json!([]),
        }
    }

    fn disk_len(dir: &Path, chat: &str) -> usize {
        load(dir, "proj", chat).len()
    }

    #[test]
    fn deltas_stay_off_disk_until_turn_end() {
        let dir = tempfile::tempdir().unwrap();
        let mut batch = DurableBatch::new(dir.path().into(), "proj".into(), "c1".into());
        batch.note(delta("a"));
        batch.note(delta("b"));
        batch.note(delta("c"));
        assert_eq!(
            disk_len(dir.path(), "c1"),
            0,
            "hot deltas must not hit disk yet"
        );
        batch.note(turn_end());
        let on_disk = load(dir.path(), "proj", "c1");
        assert_eq!(on_disk.len(), 4);
        assert!(matches!(on_disk[0], UiChunk::TextDelta { .. }));
        assert!(matches!(on_disk[3], UiChunk::TurnEnd { .. }));
    }

    #[test]
    fn permission_flushes_pending_deltas() {
        let dir = tempfile::tempdir().unwrap();
        let mut batch = DurableBatch::new(dir.path().into(), "proj".into(), "c2".into());
        batch.note(delta("x"));
        assert_eq!(disk_len(dir.path(), "c2"), 0);
        batch.note(permission());
        let on_disk = load(dir.path(), "proj", "c2");
        assert_eq!(on_disk.len(), 2);
        assert!(matches!(on_disk[1], UiChunk::Permission { .. }));
    }

    #[test]
    fn drop_flushes_pending_delta() {
        let dir = tempfile::tempdir().unwrap();
        {
            let mut batch = DurableBatch::new(dir.path().into(), "proj".into(), "c3".into());
            batch.note(delta("orphan"));
            assert_eq!(disk_len(dir.path(), "c3"), 0);
        }
        let on_disk = load(dir.path(), "proj", "c3");
        assert_eq!(on_disk.len(), 1);
        assert!(matches!(&on_disk[0], UiChunk::TextDelta { text, .. } if text == "orphan"));
    }

    #[test]
    fn append_batch_writes_many_lines_under_one_call() {
        let dir = tempfile::tempdir().unwrap();
        let chunks = vec![delta("1"), delta("2"), turn_end()];
        transcript::append_batch(dir.path(), "proj", "c4", &chunks).unwrap();
        assert_eq!(load(dir.path(), "proj", "c4"), chunks);
    }
}

//! Screenshots the agent asks for (`orso ctl screenshot`): the request registry and the store.
//!
//! The daemon can't see the page (it is drawn inside the orso app), so it asks the app: a
//! `preview.capture` event goes out on the events socket, an app window takes the picture and
//! answers `POST /api/projects/{id}/screenshots/{requestId}`, and the waiting ctl call gets the
//! path of the PNG that was saved. One request per project at a time; the registry is one slot.
//!
//! Files go to `<state dir>/<project id>/screenshots/`, named by the daemon (never by anything
//! the app sent), so nothing is written to the project's working tree.

use std::collections::HashMap;
use std::path::{Path, PathBuf};
use std::sync::atomic::{AtomicU64, Ordering};
use std::sync::Mutex;
use std::time::Duration;

use serde_json::{json, Value};
use tokio::sync::oneshot;

use crate::error::ApiError;
use crate::infrastructure::image_type::{image_mime, PNG_MAGIC};
use crate::state::AppState;

/// Largest PNG accepted. Above the review shots' 2 MiB: these are always PNG, with no JPEG fallback.
pub const MAX_PNG_BYTES: usize = 4 * 1024 * 1024;

/// How long a command waits for a window, inside the CLI's own 10-second request limit. The app
/// gives up on its own before this (5 s for the page, 3 s for the capture).
const WAIT: Duration = Duration::from_secs(9);

/// What the waiting command is told when a window answered but the file could not be written.
const NOT_SAVED: &str = "The screenshot couldn't be saved.";

/// Longest message from an app window that is passed on to the command.
const MESSAGE_MAX: usize = 300;

/// What the waiting command is told when no window answered in time.
pub const NO_WINDOW: &str =
    "No orso window took the screenshot. Open this project in orso, then try again.";

/// A saved screenshot: where it is and how big the PNG really is.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Saved {
    pub path: PathBuf,
    pub width: u32,
    pub height: u32,
}

/// What a window answered: the saved shot, or why it couldn't take one.
type Outcome = Result<Saved, String>;

struct Slot {
    request_id: String,
    answer: oneshot::Sender<Outcome>,
}

/// One request in flight per project.
pub struct Screenshots {
    slots: Mutex<HashMap<String, Slot>>,
    wait_ms: AtomicU64,
}

impl Default for Screenshots {
    fn default() -> Self {
        Self {
            slots: Mutex::default(),
            wait_ms: AtomicU64::new(WAIT.as_millis() as u64),
        }
    }
}

impl Screenshots {
    /// How long a command waits for a window (tests shorten it).
    pub fn set_wait(&self, wait: Duration) {
        self.wait_ms
            .store(wait.as_millis() as u64, Ordering::Relaxed);
    }

    fn wait(&self) -> Duration {
        Duration::from_millis(self.wait_ms.load(Ordering::Relaxed))
    }

    /// Take the project's slot for a new request; refused while one is waiting.
    fn begin(&self, project: &str) -> Result<(String, oneshot::Receiver<Outcome>), ApiError> {
        let mut slots = self.slots.lock().unwrap();
        if slots.contains_key(project) {
            return Err(ApiError::conflict(
                "A screenshot is already being taken, try again.",
            ));
        }
        let request_id = crate::config::random_token();
        let (answer, rx) = oneshot::channel();
        slots.insert(
            project.to_string(),
            Slot {
                request_id: request_id.clone(),
                answer,
            },
        );
        Ok((request_id, rx))
    }

    /// Whether `request_id` is the project's request that is still waiting.
    fn is_waiting(&self, project: &str, request_id: &str) -> bool {
        self.slots
            .lock()
            .unwrap()
            .get(project)
            .is_some_and(|s| s.request_id == request_id)
    }

    /// Forget the project's request, if it is still `request_id`; hands back whoever waits.
    fn take(&self, project: &str, request_id: &str) -> Option<oneshot::Sender<Outcome>> {
        let mut slots = self.slots.lock().unwrap();
        if slots.get(project)?.request_id != request_id {
            return None;
        }
        slots.remove(project).map(|s| s.answer)
    }
}

/// Frees the project's slot when dropped (a no-op once an answer has taken it).
struct Forget<'a> {
    screenshots: &'a Screenshots,
    project: &'a str,
    request_id: &'a str,
}

impl Drop for Forget<'_> {
    fn drop(&mut self) {
        self.screenshots.take(self.project, self.request_id);
    }
}

/// Ask the app for a picture of the project's home page at desktop size and wait for it:
/// `{ path, width, height }`. Fails with [`NO_WINDOW`] when nothing answers in time.
pub async fn request(state: &AppState, project: &str) -> Result<Value, ApiError> {
    let (request_id, rx) = state.screenshots.begin(project)?;
    state.events.emit(
        crate::events::PREVIEW_CAPTURE,
        json!({
            "projectId": project,
            "requestId": request_id,
            "path": "/",
            "device": "desktop",
        }),
    );
    // However this ends (an answer, the deadline, or the command going away and this future being
    // dropped), the request is over: a later answer finds nothing waiting.
    let _over = Forget {
        screenshots: &state.screenshots,
        project,
        request_id: &request_id,
    };
    let outcome = tokio::time::timeout(state.screenshots.wait(), rx).await;
    match outcome {
        Ok(Ok(Ok(saved))) => Ok(json!({
            "path": saved.path,
            "width": saved.width,
            "height": saved.height,
        })),
        Ok(Ok(Err(message))) => Err(ApiError::agent(message)),
        _ => Err(ApiError::agent(NO_WINDOW).with_status(504)),
    }
}

/// An app window's answer to `request_id`: a whole PNG (saved, and handed to the waiting
/// command) or `{ "error": message }` (handed on as the command's failure). A refused body
/// doesn't use the request up, so another window can still answer it.
pub async fn answer(
    state: &AppState,
    project: &str,
    request_id: &str,
    content_type: &str,
    body: &[u8],
) -> Result<(), ApiError> {
    if !state.screenshots.is_waiting(project, request_id) {
        return Err(ApiError::enoent(
            "No screenshot is waiting for that request",
        ));
    }
    if content_type == "application/json" {
        let message = serde_json::from_slice::<Value>(body)
            .ok()
            .and_then(|v| v["error"].as_str().map(str::to_string))
            .filter(|m| !m.trim().is_empty())
            .ok_or_else(|| ApiError::badreq("expected {\"error\": \"<message>\"}"))?;
        let Some(waiting) = state.screenshots.take(project, request_id) else {
            return Err(ApiError::enoent(
                "No screenshot is waiting for that request",
            ));
        };
        let _ = waiting.send(Err(tidy(&message)));
        return Ok(());
    }
    if content_type != "image/png" {
        return Err(ApiError::badreq("expected image/png or application/json"));
    }
    let (width, height) = png_size(body)?;
    // Take the request first: an answer that lost the race (a second window, or the deadline)
    // saves nothing.
    let Some(waiting) = state.screenshots.take(project, request_id) else {
        return Err(ApiError::enoent(
            "No screenshot is waiting for that request",
        ));
    };
    let dir = shots_dir(&state.config.projects_dir, project);
    let path = dir.join(format!("{}.png", crate::config::random_token()));
    let (write_dir, write_path, bytes) = (dir, path.clone(), body.to_vec());
    let saved = tokio::task::spawn_blocking(move || {
        std::fs::create_dir_all(&write_dir)?;
        std::fs::write(&write_path, bytes)
    })
    .await;
    if !matches!(saved, Ok(Ok(()))) {
        // The window did its part: tell the command the real reason, not that nobody answered.
        let _ = waiting.send(Err(NOT_SAVED.to_string()));
        return Err(ApiError::io("saving the screenshot failed"));
    }
    if waiting
        .send(Ok(Saved {
            path: path.clone(),
            width,
            height,
        }))
        .is_err()
    {
        // The command gave up while this was being saved: nobody will read the file.
        let _ = std::fs::remove_file(&path);
    }
    Ok(())
}

/// A control character, or one that draws nothing but changes how the text reads: zero-width
/// and direction marks, and the "tag" block that can spell out text no one sees.
fn hidden(c: char) -> bool {
    c.is_control()
        || matches!(
            c,
            '\u{200B}'..='\u{200F}'
                | '\u{202A}'..='\u{202E}'
                | '\u{2060}'..='\u{2064}'
                | '\u{2066}'..='\u{2069}'
                | '\u{FEFF}'
                | '\u{E0000}'..='\u{E007F}'
        )
}

/// A message from the page's bridge, which is the page's data: control characters become spaces and
/// it is cut at [`MESSAGE_MAX`] characters, so it is safe to print for an agent.
fn tidy(message: &str) -> String {
    let one_line: String = message
        .chars()
        .map(|c| if hidden(c) { ' ' } else { c })
        .collect();
    one_line.trim().chars().take(MESSAGE_MAX).collect()
}

/// `<state dir>/<project>/screenshots/`.
fn shots_dir(projects_dir: &Path, project: &str) -> PathBuf {
    projects_dir
        .join(crate::projects::STATE_DIR)
        .join(project)
        .join("screenshots")
}

/// Width and height from a PNG's header (`IHDR` is always its first chunk): the file's real size.
/// Anything that is not a PNG with a whole, non-empty header is refused.
fn png_size(bytes: &[u8]) -> Result<(u32, u32), ApiError> {
    let not_png = || ApiError::badreq("Not a PNG image");
    if image_mime(bytes) != Some("image/png") || bytes.len() < 24 || &bytes[12..16] != b"IHDR" {
        return Err(not_png());
    }
    debug_assert!(bytes.starts_with(PNG_MAGIC));
    let be =
        |at: usize| u32::from_be_bytes([bytes[at], bytes[at + 1], bytes[at + 2], bytes[at + 3]]);
    let (width, height) = (be(16), be(20));
    if width == 0 || height == 0 {
        return Err(not_png());
    }
    Ok((width, height))
}

#[cfg(test)]
mod tests {
    use super::*;

    fn header(w: u32, h: u32) -> Vec<u8> {
        let mut b = PNG_MAGIC.to_vec();
        b.extend_from_slice(&13u32.to_be_bytes());
        b.extend_from_slice(b"IHDR");
        b.extend_from_slice(&w.to_be_bytes());
        b.extend_from_slice(&h.to_be_bytes());
        b
    }

    #[test]
    fn the_size_is_read_from_the_header() {
        assert_eq!(png_size(&header(1600, 1000)).unwrap(), (1600, 1000));
    }

    #[test]
    fn a_cut_or_empty_header_is_not_a_png() {
        assert!(png_size(&header(1, 1)[..20]).is_err());
        assert!(png_size(&header(0, 5)).is_err());
        assert!(png_size(PNG_MAGIC).is_err());
        assert!(png_size(b"not a png at all, no, really not.").is_err());
    }

    #[test]
    fn a_command_waits_9_seconds_inside_the_clis_10() {
        assert_eq!(Screenshots::default().wait(), Duration::from_secs(9));
    }

    #[test]
    fn one_request_per_project_and_only_its_own_id_takes_it() {
        let reg = Screenshots::default();
        let (id, _rx) = reg.begin("a").unwrap();
        assert!(reg.begin("a").is_err());
        assert!(reg.begin("b").is_ok());
        assert!(reg.take("b", &id).is_none());
        assert!(reg.take("a", "other").is_none());
        assert!(reg.take("a", &id).is_some());
        assert!(reg.begin("a").is_ok());
    }
}

//! Git checkpoints: one commit per settled agent turn, one-click restore.
//!
//! Callers (the ACP layer, later) invoke [`checkpoint`] once a turn has settled; the
//! settle/quiet-period logic lives with them. All operations on the same project
//! directory are serialised so a restore can never interleave with a checkpoint.

use std::collections::{HashMap, HashSet};
use std::path::{Path, PathBuf};
use std::sync::{Arc, Mutex as StdMutex, OnceLock};

use serde::Serialize;
use tokio::process::Command;
use tokio::sync::Mutex;

use crate::error::ApiError;
use crate::error::ErrorCode;

/// Which git orso runs. Held process-wide: startup sets it, and the "git is ready" subscriber
/// (`composition`) updates it when a managed git install or update finishes.
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum GitBin {
    /// The first `git` on `PATH`: Linux, and unit tests that set nothing.
    System,
    /// Managed git is not installed yet (downloading, or its download failed): nothing that
    /// needs git can run.
    NotReady,
    /// The managed git launcher (`<root>/orso-bin/git`).
    Managed(PathBuf),
}

impl GitBin {
    /// The program to start for a git command.
    pub(crate) fn program(&self) -> Result<PathBuf, ApiError> {
        match self {
            Self::System => Ok(PathBuf::from("git")),
            Self::NotReady => Err(ApiError::new(
                ErrorCode::GitNotReady,
                "Git isn't ready yet: it is downloading, or its download needs a retry.",
            )),
            Self::Managed(launcher) => Ok(launcher.clone()),
        }
    }
}

static GIT_BIN: std::sync::RwLock<GitBin> = std::sync::RwLock::new(GitBin::System);

/// Set which git every git process starts from now on.
pub fn set_git_bin(bin: GitBin) {
    *GIT_BIN.write().unwrap_or_else(|p| p.into_inner()) = bin;
}

/// The git orso runs now.
pub fn current_git_bin() -> GitBin {
    #[cfg(test)]
    if let Some(bin) = THREAD_GIT.with(|git| git.borrow().clone()) {
        return bin;
    }
    GIT_BIN.read().unwrap_or_else(|p| p.into_inner()).clone()
}

/// Background work that needs git and was turned away with `git_not_ready` says so in the log
/// once, however often it is turned away, so a long download doesn't flood the log.
#[derive(Debug, Default)]
pub(crate) struct GitWaitLog {
    logged: std::sync::atomic::AtomicBool,
}

impl GitWaitLog {
    /// Notes that `work` waits for git; only the first note is logged.
    pub(crate) fn note(&self, work: &str) {
        if !self.logged.swap(true, std::sync::atomic::Ordering::Relaxed) {
            eprintln!("orso: {work} waits for git, which is still downloading or needs a retry");
        }
    }

    /// Lines logged so far: 0 or 1.
    #[cfg(test)]
    pub(crate) fn lines(&self) -> usize {
        usize::from(self.logged.load(std::sync::atomic::Ordering::Relaxed))
    }
}

/// Whether `error` says managed git is still downloading.
pub(crate) fn is_not_ready(error: &ApiError) -> bool {
    error.code == ErrorCode::GitNotReady
}

/// Runs `work` once now if git is ready, then each time [`crate::events::GIT_READY`] is
/// published: how background work that was turned away with `git_not_ready` runs again.
/// Daemon shutdown stops it with [`ReadyTask::stop`].
pub(crate) fn when_ready<F, Fut>(events: &crate::events::EventBus, work: F) -> ReadyTask
where
    F: Fn() -> Fut + Send + 'static,
    Fut: std::future::Future<Output = ()> + Send,
{
    use tokio::sync::broadcast::error::RecvError;
    let stop = Arc::new(tokio::sync::Notify::new());
    if tokio::runtime::Handle::try_current().is_err() {
        return ReadyTask { stop, task: None };
    }
    let mut rx = events.subscribe();
    let stopped = stop.clone();
    let task = tokio::spawn(async move {
        // Git may have become ready before this subscriber started.
        if git_bin().is_ok() {
            work().await;
        }
        loop {
            // A run in progress always finishes: stopping only starts no other.
            let received = tokio::select! {
                biased;
                () = stopped.notified() => break,
                received = rx.recv() => received,
            };
            match received {
                Ok(text) => {
                    let ready = serde_json::from_str::<serde_json::Value>(&text)
                        .is_ok_and(|event| event["type"] == crate::events::GIT_READY);
                    if ready {
                        work().await;
                    }
                }
                // The missed events may have included it.
                Err(RecvError::Lagged(_)) if git_bin().is_ok() => work().await,
                Err(RecvError::Lagged(_)) => {}
                Err(RecvError::Closed) => break,
            }
        }
    });
    ReadyTask {
        stop,
        task: Some(task),
    }
}

/// Stops every task in `tasks` at once ([`ReadyTask::stop`]) and waits up to `within` for the
/// runs in progress. A run still going then is left to finish on its own.
pub async fn stop_all(tasks: Vec<ReadyTask>, within: std::time::Duration) {
    let stops = futures_util::future::join_all(tasks.into_iter().map(ReadyTask::stop));
    let _ = tokio::time::timeout(within, stops).await;
}

/// The task [`when_ready`] started. Dropping it leaves the task running, and shutdown no longer
/// waits for it.
#[must_use = "keep it, so daemon shutdown can stop the task and wait for its git"]
pub struct ReadyTask {
    stop: Arc<tokio::sync::Notify>,
    task: Option<tokio::task::JoinHandle<()>>,
}

impl ReadyTask {
    /// Starts no other run and waits for the one in progress, so no git it started outlives
    /// the daemon (#313).
    pub async fn stop(self) {
        self.stop.notify_one();
        if let Some(task) = self.task {
            let _ = task.await;
        }
    }
}

/// The git program to run: the launcher when managed, `git` otherwise, `git_not_ready` while
/// managed git is still downloading.
pub(crate) fn git_bin() -> Result<PathBuf, ApiError> {
    current_git_bin().program()
}

/// `git_not_ready` while managed git downloads. Helpers that read a failed git command as an
/// answer ("no commits yet", "no such checkpoint") check this first, so the wait isn't
/// mistaken for one.
fn ready() -> Result<(), ApiError> {
    git_bin().map(drop)
}

/// A git process (tokio). Every git process orso starts begins here.
pub(crate) fn command() -> Result<Command, ApiError> {
    Ok(Command::new(git_bin()?))
}

/// A blocking git process, for `Drop` and `spawn_blocking`.
pub(crate) fn std_command() -> Result<std::process::Command, ApiError> {
    Ok(std::process::Command::new(git_bin()?))
}

/// Tests: run git as `bin` until the guard drops, then go back to what was set before. The guard
/// holds a test-only lock, so tests that set the git run one at a time.
#[cfg(test)]
pub(crate) fn test_override(bin: GitBin) -> TestGit {
    static TEST_LOCK: StdMutex<()> = StdMutex::new(());
    let lock = TEST_LOCK.lock().unwrap_or_else(|p| p.into_inner());
    let previous = current_git_bin();
    set_git_bin(bin);
    TestGit {
        previous,
        _lock: lock,
    }
}

#[cfg(test)]
thread_local! {
    static THREAD_GIT: std::cell::RefCell<Option<GitBin>> = const { std::cell::RefCell::new(None) };
}

/// Tests: run git as `bin` on this thread only, until the guard drops. A `#[tokio::test]` runs
/// its spawned tasks on its own thread, so they see it too; other tests never do. For states
/// that would break tests running beside it, such as `NotReady`. `spawn_blocking` and other
/// threads don't see it: they run the process-wide git.
#[cfg(test)]
pub(crate) fn test_override_on_this_thread(bin: GitBin) -> ThreadGit {
    let previous = THREAD_GIT.with(|git| git.borrow_mut().replace(bin));
    ThreadGit(previous, std::marker::PhantomData)
}

/// See [`test_override_on_this_thread`]. Not `Send`: it belongs to its thread.
#[cfg(test)]
pub(crate) struct ThreadGit(Option<GitBin>, std::marker::PhantomData<*const ()>);

#[cfg(test)]
impl ThreadGit {
    /// Switch this thread's git, e.g. from `NotReady` to an installed one.
    pub(crate) fn set(&self, bin: GitBin) {
        THREAD_GIT.with(|git| *git.borrow_mut() = Some(bin));
    }
}

#[cfg(test)]
impl Drop for ThreadGit {
    fn drop(&mut self) {
        let previous = self.0.take();
        THREAD_GIT.with(|git| *git.borrow_mut() = previous);
    }
}

/// See [`test_override`].
#[cfg(test)]
pub(crate) struct TestGit {
    previous: GitBin,
    _lock: std::sync::MutexGuard<'static, ()>,
}

#[cfg(test)]
impl Drop for TestGit {
    fn drop(&mut self) {
        set_git_bin(self.previous.clone());
    }
}

/// Commit author/committer for a project repo, stored in its local git config.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Identity {
    pub name: String,
    pub email: String,
}

impl Identity {
    /// Used when nobody is signed in.
    pub fn orso() -> Self {
        Self {
            name: "orso".into(),
            email: "orso@localhost".into(),
        }
    }
}

/// Make `identity` the author of future commits in `dir` (agent commits included).
pub async fn set_identity(dir: &Path, identity: &Identity) -> Result<(), ApiError> {
    let lock = lock_for(dir);
    let _guard = lock.lock().await;
    run(dir, &["config", "--local", "user.name", &identity.name]).await?;
    run(dir, &["config", "--local", "user.email", &identity.email]).await?;
    Ok(())
}

/// Whether `dir` has both a repo-local author name and email.
pub async fn has_identity(dir: &Path) -> bool {
    run(dir, &["config", "--local", "user.name"]).await.is_ok()
        && run(dir, &["config", "--local", "user.email"]).await.is_ok()
}

const CHECKPOINT_PREFIX: &str = "checkpoint: ";
const MAX_SUMMARY_CHARS: usize = 100;
const FALLBACK_SUMMARY: &str = "agent turn";

/// `{ sha, summary, author, ts, avatarUrl? }` — `author` is the commit author name, `ts` the
/// commit time in unix seconds, `avatarUrl` the author's GitHub picture when their email says
/// who they are (see [`github_avatar`]).
#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
pub struct Checkpoint {
    pub sha: String,
    pub summary: String,
    pub author: String,
    pub ts: i64,
    #[serde(rename = "avatarUrl", skip_serializing_if = "Option::is_none")]
    pub avatar_url: Option<String>,
    /// In the timeline ([`log`]): whether the checkpoint is on `main`, i.e. it went out.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub published: Option<bool>,
}

/// The GitHub avatar for a commit author's email, when it is GitHub's noreply address
/// (`{id}+{login}@users.noreply.github.com`, which orso commits with when signed in). Other
/// emails would need a GitHub lookup, so they get none and the app shows initials.
pub fn github_avatar(email: &str) -> Option<String> {
    let local = email.trim().strip_suffix("@users.noreply.github.com")?;
    let (id, login) = local.split_once('+')?;
    (!id.is_empty() && id.bytes().all(|b| b.is_ascii_digit()) && !login.is_empty())
        .then(|| format!("https://avatars.githubusercontent.com/u/{id}?v=4"))
}

/// Splits `show --format=%ct%x1f%an%x1f%ae` output into time, author and avatar.
fn commit_meta(meta: &str) -> (i64, String, Option<String>) {
    let mut it = meta.trim().splitn(3, '\u{1f}');
    let ts = it.next().and_then(|t| t.parse().ok()).unwrap_or_default();
    let author = it.next().unwrap_or("").to_string();
    let avatar = it.next().and_then(github_avatar);
    (ts, author, avatar)
}

pub(crate) fn lock_for(dir: &Path) -> Arc<Mutex<()>> {
    static LOCKS: OnceLock<StdMutex<HashMap<PathBuf, Arc<Mutex<()>>>>> = OnceLock::new();
    let mut map = LOCKS
        .get_or_init(Default::default)
        .lock()
        .unwrap_or_else(|p| p.into_inner());
    map.entry(dir.to_path_buf()).or_default().clone()
}

/// [`run`] with extra environment variables (e.g. credentials for a fetch).
pub(crate) async fn run_env(
    dir: &Path,
    args: &[&str],
    env: &[(String, String)],
) -> Result<String, ApiError> {
    let mut command = command()?;
    command
        .args([
            "-c",
            "commit.gpgsign=false",
            "-c",
            "core.hooksPath=/dev/null",
            "-c",
            "core.quotepath=off",
        ])
        .args(args)
        .envs(env.iter().map(|(k, v)| (k, v)))
        .current_dir(dir)
        .stdin(std::process::Stdio::null());
    let out = command
        .output()
        .await
        .map_err(|e| ApiError::git(format!("failed to run git: {e}")))?;
    if !out.status.success() {
        return Err(ApiError::git(format!(
            "git {} failed ({}): {}",
            args.first().copied().unwrap_or(""),
            out.status,
            String::from_utf8_lossy(&out.stderr).trim()
        )));
    }
    Ok(String::from_utf8_lossy(&out.stdout).into_owned())
}

/// Run git in `dir`, returning stdout. Commit identity comes from the repo's local config.
/// Hooks are disabled: the tree is agent-authored and we never want it to execute code on our
/// behalf.
async fn run(dir: &Path, args: &[&str]) -> Result<String, ApiError> {
    run_with_index(dir, args, None).await
}

async fn run_with_index(
    dir: &Path,
    args: &[&str],
    index: Option<&Path>,
) -> Result<String, ApiError> {
    let mut command = command()?;
    if let Some(index) = index {
        command
            .env("GIT_INDEX_FILE", index)
            .env("GIT_LITERAL_PATHSPECS", "1");
    }
    let out = command
        .args([
            "-c",
            "commit.gpgsign=false",
            "-c",
            "core.hooksPath=/dev/null",
            "-c",
            "core.quotepath=off",
        ])
        .args(args)
        .current_dir(dir)
        .stdin(std::process::Stdio::null())
        .output()
        .await
        .map_err(|e| ApiError::git(format!("failed to run git: {e}")))?;
    if !out.status.success() {
        return Err(ApiError::git(format!(
            "git {} failed ({}): {}",
            args.first().copied().unwrap_or(""),
            out.status,
            String::from_utf8_lossy(&out.stderr).trim()
        )));
    }
    Ok(String::from_utf8_lossy(&out.stdout).into_owned())
}

/// Single-line, bounded summary; falls back to a generic label when empty.
fn clean_summary(summary: &str) -> String {
    let line = summary.lines().map(str::trim).find(|l| !l.is_empty());
    match line {
        Some(l) => l.chars().take(MAX_SUMMARY_CHARS).collect(),
        None => FALLBACK_SUMMARY.to_string(),
    }
}

/// Paths with local modifications (`git status --porcelain`), destination path for renames.
pub async fn changed_paths(dir: &Path) -> Result<Vec<String>, ApiError> {
    let out = run(dir, &["status", "--porcelain"]).await?;
    Ok(out
        .lines()
        .filter_map(|line| {
            if line.len() < 4 {
                return None;
            }
            let path = line[3..].trim();
            let path = path.rsplit(" -> ").next().unwrap_or(path);
            Some(path.to_string())
        })
        .collect())
}

/// Commit everything in the working tree as `checkpoint: <summary>`.
///
/// Returns `Ok(None)` (and creates no commit) when the tree is clean.
pub async fn checkpoint(dir: &Path, summary: &str) -> Result<Option<Checkpoint>, ApiError> {
    let lock = lock_for(dir);
    let _guard = lock.lock().await;

    if run(dir, &["status", "--porcelain"])
        .await?
        .trim()
        .is_empty()
    {
        return Ok(None);
    }
    // A merge the agent is still resolving: committing now would seal in conflict markers.
    if run(dir, &["rev-parse", "-q", "--verify", "MERGE_HEAD"])
        .await
        .is_ok()
    {
        return Ok(None);
    }
    let summary = clean_summary(summary);
    run(dir, &["add", "-A"]).await?;
    // Exit 0 means the index matches HEAD: nothing to commit after all.
    if run(dir, &["diff", "--cached", "--quiet"]).await.is_ok() {
        return Ok(None);
    }
    run(
        dir,
        &[
            "commit",
            "--no-verify",
            "-m",
            &format!("{CHECKPOINT_PREFIX}{summary}"),
        ],
    )
    .await?;
    let sha = run(dir, &["rev-parse", "HEAD"]).await?.trim().to_string();
    let meta = run(dir, &["show", "-s", "--format=%ct%x1f%an%x1f%ae", "HEAD"]).await?;
    let (ts, author, avatar_url) = commit_meta(&meta);
    Ok(Some(Checkpoint {
        sha,
        summary,
        author,
        ts,
        avatar_url,
        published: None,
    }))
}

/// Commit only the selected project-relative files as `checkpoint: <summary>`.
/// Paths must identify files, never directories or symlinks. Requires an existing HEAD.
pub async fn checkpoint_paths(
    dir: &Path,
    summary: &str,
    paths: &[PathBuf],
) -> Result<Option<Checkpoint>, ApiError> {
    commit_selected(dir, summary, paths, true).await
}

/// Like [`checkpoint_paths`], but the commit subject is `message` as given (no `checkpoint:`
/// prefix). Used for content saves that follow `settings.commit.templates`.
pub async fn commit_paths(
    dir: &Path,
    message: &str,
    paths: &[PathBuf],
) -> Result<Option<Checkpoint>, ApiError> {
    commit_selected(dir, message, paths, false).await
}

async fn commit_selected(
    dir: &Path,
    summary: &str,
    paths: &[PathBuf],
    checkpoint_prefix: bool,
) -> Result<Option<Checkpoint>, ApiError> {
    let lock = lock_for(dir);
    let _guard = lock.lock().await;
    if paths.is_empty() {
        return Ok(None);
    }
    let root = std::fs::canonicalize(dir)?;
    let mut selected = Vec::new();
    for path in paths {
        let name = path
            .to_str()
            .ok_or_else(|| ApiError::badreq("invalid path"))?;
        if name.is_empty()
            || name.contains('\0')
            || path.components().any(|part| {
                !matches!(part, std::path::Component::Normal(_))
                    || [".git", ".hg", ".svn", ".bzr", "_darcs", ".fossil", ".jj"]
                        .iter()
                        .any(|vcs| part.as_os_str().eq_ignore_ascii_case(vcs))
            })
        {
            return Err(ApiError::sandbox(
                "checkpoint paths must be project-relative files",
            ));
        }
        let mut target = root.clone();
        for part in path.components() {
            target.push(part);
            match std::fs::symlink_metadata(&target) {
                Ok(meta) if meta.file_type().is_symlink() => {
                    return Err(ApiError::sandbox(
                        "checkpoint paths cannot contain symlinks",
                    ));
                }
                Ok(_) => {}
                Err(err) if err.kind() == std::io::ErrorKind::NotFound => {}
                Err(err) => return Err(err.into()),
            }
        }
        if target.is_dir() {
            return Err(ApiError::badreq("checkpoint paths must identify files"));
        }
        selected.push(name);
    }

    // Hold Git's real index lock throughout preparation and publication. Git processes
    // using our isolated index acquire their own separate locks.
    let index = run(
        dir,
        &["rev-parse", "--path-format=absolute", "--git-path", "index"],
    )
    .await?;
    let index = PathBuf::from(index.trim());
    let index_lock = index.with_file_name("index.lock");
    let mut guard = ScopedIndexFiles::create(index_lock)?;
    let head = run(dir, &["rev-parse", "HEAD"]).await?.trim().to_string();
    let commit_index = guard.temporary.join("commit-index");
    run_with_index(dir, &["read-tree", &head], Some(&commit_index)).await?;
    // Literal pathspecs still match descendants. Refuse directory prefixes in
    // either HEAD or the user's index, even when the directory is gone on disk.
    for path in &selected {
        for source in [&commit_index, &index] {
            let entries =
                run_with_index(dir, &["ls-files", "-z", "--", path], Some(source)).await?;
            if entries
                .split('\0')
                .filter(|entry| !entry.is_empty())
                .any(|entry| entry != *path)
            {
                return Err(ApiError::badreq(
                    "checkpoint paths must identify exact files",
                ));
            }
        }
    }
    for path in &selected {
        // A path absent from HEAD and disk is already in the desired state.
        let tracked = run_with_index(dir, &["ls-files", "--", path], Some(&commit_index)).await?;
        if root.join(path).exists() || !tracked.is_empty() {
            run_with_index(dir, &["add", "-A", "--", path], Some(&commit_index)).await?;
        }
    }
    let tree = run_with_index(dir, &["write-tree"], Some(&commit_index)).await?;
    if tree.trim() == run(dir, &["rev-parse", "HEAD^{tree}"]).await?.trim() {
        return Ok(None);
    }
    // Prepare the new real index from the user's index, replacing only selected paths
    // with the exact tree being committed (without rereading the working tree).
    let prepared = guard.temporary.join("prepared-index");
    if index.exists() {
        std::fs::copy(&index, &prepared)?;
    } else {
        run_with_index(dir, &["read-tree", &head], Some(&prepared)).await?;
    }
    let mut reset = vec!["reset", "--quiet", tree.trim(), "--"];
    reset.extend(selected);
    run_with_index(dir, &reset, Some(&prepared)).await?;
    let summary = clean_summary(summary);
    let message = if checkpoint_prefix {
        format!("{CHECKPOINT_PREFIX}{summary}")
    } else {
        summary.clone()
    };
    let sha = run_with_index(
        dir,
        &["commit-tree", tree.trim(), "-p", &head, "-m", &message],
        Some(&commit_index),
    )
    .await?
    .trim()
    .to_string();
    let meta = run(dir, &["show", "-s", "--format=%ct%x1f%an%x1f%ae", &sha]).await?;
    let (ts, author, avatar_url) = commit_meta(&meta);
    // Compare-and-swap HEAD refuses an external branch update during preparation.
    // Publish the prepared index through Git's lock path, on the same filesystem.
    std::fs::copy(&prepared, &guard.lock)?;
    run(dir, &["update-ref", "-m", &message, "HEAD", &sha, &head]).await?;
    guard.publish(&index)?;
    Ok(Some(Checkpoint {
        sha,
        summary,
        author,
        ts,
        avatar_url,
        published: None,
    }))
}

struct ScopedIndexFiles {
    owns_lock: bool,
    lock: PathBuf,
    temporary: PathBuf,
}

impl ScopedIndexFiles {
    fn publish(&mut self, index: &Path) -> Result<(), ApiError> {
        std::fs::rename(&self.lock, index)?;
        self.owns_lock = false;
        Ok(())
    }

    fn create(lock: PathBuf) -> Result<Self, ApiError> {
        std::fs::OpenOptions::new()
            .write(true)
            .create_new(true)
            .open(&lock)
            .map_err(|err| ApiError::git(format!("cannot lock project index: {err}")))?;
        let temporary = lock
            .parent()
            .unwrap()
            .join(format!("orso-index-{:032x}", rand::random::<u128>()));
        let guard = Self {
            lock,
            temporary,
            owns_lock: true,
        };
        std::fs::create_dir(&guard.temporary)?;
        Ok(guard)
    }
}

impl Drop for ScopedIndexFiles {
    fn drop(&mut self) {
        if self.owns_lock {
            let _ = std::fs::remove_file(&self.lock);
        }
        let _ = std::fs::remove_dir_all(&self.temporary);
    }
}

/// Pathspec args limiting a command to `scope` (a project-relative folder such as `site`);
/// empty or `.` means the whole tree. `literal` magic keeps glob characters inert.
fn scope_pathspec(scope: &str) -> Option<String> {
    let scope = scope.trim_end_matches('/');
    (!scope.is_empty() && scope != ".").then(|| format!(":(literal){scope}"))
}

/// The branch new projects start on, and the default branch of a repo with no `origin/HEAD`.
pub const FALLBACK_DEFAULT_BRANCH: &str = "main";

/// The project's default branch (the live site): the branch `refs/remotes/origin/HEAD` points at,
/// which `git clone` sets from the remote's HEAD (e.g. `master`). Without it (no `origin`, or an
/// `origin` added after the project was made) it is [`FALLBACK_DEFAULT_BRANCH`]: template
/// projects are created with `init -b main`. Local and cheap (one `symbolic-ref`, no network),
/// so it is read fresh each time rather than cached: `git remote set-head` can move it.
pub async fn default_branch(dir: &Path) -> String {
    let target = run(
        dir,
        &["symbolic-ref", "--quiet", "refs/remotes/origin/HEAD"],
    )
    .await
    .ok();
    default_branch_from(target.as_deref())
}

/// [`default_branch`] from what `git symbolic-ref refs/remotes/origin/HEAD` printed. A name that
/// is not a plain branch name orso can pass to git and put in a GitHub URL as it is falls back.
pub fn default_branch_from(origin_head: Option<&str>) -> String {
    origin_head
        .map(str::trim)
        .and_then(|target| target.strip_prefix("refs/remotes/origin/"))
        .filter(|name| {
            crate::domain::ChangeBranch::parse(*name).is_ok()
                && *name != "HEAD"
                && name
                    .chars()
                    .all(|c| c.is_alphanumeric() || matches!(c, '.' | '_' | '-' | '/' | '+'))
        })
        .unwrap_or(FALLBACK_DEFAULT_BRANCH)
        .to_string()
}

/// Commits on the current branch that the default branch lacks (not published yet); `None`
/// without a local default branch, when nothing can be said about publishing.
async fn unpublished(dir: &Path) -> Result<Option<HashSet<String>>, ApiError> {
    let live = format!("refs/heads/{}", default_branch(dir).await);
    if run(dir, &["rev-parse", "--verify", "--quiet", &live])
        .await
        .is_err()
    {
        return Ok(None);
    }
    Ok(Some(
        run(dir, &["rev-list", "HEAD", &format!("^{live}")])
            .await?
            .lines()
            .map(str::to_string)
            .collect(),
    ))
}

/// Commits on the current branch, newest first. Includes the scaffold's initial commit so
/// a project can be restored to its pristine state. A non-empty `scope` (a project-relative
/// folder, see [`crate::settings::ProjectSettings::root`]) lists only commits touching it.
pub async fn log(dir: &Path, scope: &str) -> Result<Vec<Checkpoint>, ApiError> {
    ready()?;
    // No commits yet (or unborn HEAD): empty log rather than an error.
    if run(dir, &["rev-parse", "--verify", "--quiet", "HEAD"])
        .await
        .is_err()
    {
        return Ok(Vec::new());
    }
    let pathspec = scope_pathspec(scope);
    let mut args = vec!["log", "--format=%H%x1f%ct%x1f%an%x1f%ae%x1f%s"];
    if let Some(spec) = pathspec.as_deref() {
        args.extend(["--", spec]);
    }
    let out = run(dir, &args).await?;
    let unpublished = unpublished(dir).await?;
    Ok(out
        .lines()
        .filter_map(|line| {
            let mut it = line.splitn(5, '\u{1f}');
            let sha = it.next()?.to_string();
            let ts = it.next()?.parse().ok()?;
            let author = it.next()?.to_string();
            let avatar_url = github_avatar(it.next()?);
            let subject = it.next().unwrap_or("");
            let summary = subject
                .strip_prefix(CHECKPOINT_PREFIX)
                .unwrap_or(subject)
                .to_string();
            let published = unpublished.as_ref().map(|set| !set.contains(&sha));
            Some(Checkpoint {
                sha,
                summary,
                author,
                ts,
                avatar_url,
                published,
            })
        })
        .collect())
}

/// Full SHA of `HEAD`, or `None` before the first commit.
pub async fn head(dir: &Path) -> Option<String> {
    run(dir, &["rev-parse", "--verify", "--quiet", "HEAD"])
        .await
        .ok()
        .map(|out| out.trim().to_string())
}

/// Validate a client-supplied revision and resolve it to a full commit SHA that is part of
/// the current branch's history. Only hex is accepted, so it can never be read as an option
/// or a ref expression.
async fn resolve(dir: &Path, sha: &str) -> Result<String, ApiError> {
    ready()?;
    if sha.len() < 4 || sha.len() > 40 || !sha.bytes().all(|b| b.is_ascii_hexdigit()) {
        return Err(ApiError::badreq("sha must be 4-40 hex characters"));
    }
    let spec = format!("{sha}^{{commit}}");
    let full = run(dir, &["rev-parse", "--verify", "--quiet", &spec])
        .await
        .map_err(|_| ApiError::enoent(format!("no such checkpoint: {sha}")))?
        .trim()
        .to_string();
    // Must be reachable from HEAD: `merge-base --is-ancestor` exits 0 iff so.
    run(dir, &["merge-base", "--is-ancestor", &full, "HEAD"])
        .await
        .map_err(|_| ApiError::enoent(format!("no such checkpoint: {sha}")))?;
    Ok(full)
}

/// Unified diff introduced by the given commit (for the root commit: everything added),
/// limited to `scope` when it is a folder (see [`log`]).
pub async fn diff(dir: &Path, sha: &str, scope: &str) -> Result<String, ApiError> {
    let full = resolve(dir, sha).await?;
    let pathspec = scope_pathspec(scope);
    let mut args = vec![
        "show",
        "--format=",
        "--patch",
        "--no-color",
        "--no-ext-diff",
        "--no-textconv",
        &full,
    ];
    if let Some(spec) = pathspec.as_deref() {
        args.extend(["--", spec]);
    }
    run(dir, &args).await
}

/// Unified diff from `base` to `head` (both revisions), limited to `scope` like [`diff`].
/// Binary files show as `Binary files ... differ`.
pub async fn range_diff(
    dir: &Path,
    base: &str,
    head: &str,
    scope: &str,
) -> Result<String, ApiError> {
    let pathspec = scope_pathspec(scope);
    let mut args = vec![
        "diff",
        "--no-color",
        "--no-ext-diff",
        "--no-textconv",
        base,
        head,
    ];
    if let Some(spec) = pathspec.as_deref() {
        args.extend(["--", spec]);
    }
    run(dir, &args).await
}

/// What the current branch changes against the default branch: see [`branch_diff`].
#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct BranchDiff {
    /// The ref compared against: `origin/<default>` when the project has it, else `<default>`
    /// ([`default_branch`], e.g. `origin/main`); `None` when there is neither (then `diff` is
    /// empty).
    pub base: Option<String>,
    /// The checked-out branch; `None` on a detached head.
    pub branch: Option<String>,
    /// Unified diff from where the branch left `base` to the working tree.
    pub diff: String,
}

/// Everything the current branch changes against the default branch: its commits plus
/// uncommitted edits and new (untracked, not ignored) files, diffed from the merge base. Uses a
/// throwaway index, so the real index and working tree are left untouched.
pub async fn branch_diff(dir: &Path) -> Result<BranchDiff, ApiError> {
    ready()?;
    let branch = run(dir, &["symbolic-ref", "--quiet", "--short", "HEAD"])
        .await
        .ok()
        .map(|b| b.trim().to_string())
        .filter(|b| !b.is_empty());
    let live = default_branch(dir).await;
    let mut base_ref = None;
    for candidate in [format!("origin/{live}"), live] {
        let spec = format!("{candidate}^{{commit}}");
        if run(dir, &["rev-parse", "--verify", "--quiet", &spec])
            .await
            .is_ok()
        {
            base_ref = Some(candidate);
            break;
        }
    }
    let empty = |base: Option<&str>| BranchDiff {
        base: base.map(str::to_string),
        branch: branch.clone(),
        diff: String::new(),
    };
    let Some(base_ref) = base_ref else {
        return Ok(empty(None));
    };
    if run(dir, &["rev-parse", "--verify", "--quiet", "HEAD^{commit}"])
        .await
        .is_err()
    {
        return Ok(empty(Some(&base_ref)));
    }
    let base = run(dir, &["merge-base", &base_ref, "HEAD"])
        .await?
        .trim()
        .to_string();
    /// Removes the throwaway index (and its lock) however the diff ends.
    struct TempIndex(PathBuf);
    impl Drop for TempIndex {
        fn drop(&mut self) {
            let _ = std::fs::remove_file(&self.0);
            let _ = std::fs::remove_file(self.0.with_extension("lock"));
        }
    }
    let unique = std::time::SystemTime::now()
        .duration_since(std::time::UNIX_EPOCH)
        .map(|d| d.as_nanos())
        .unwrap_or_default();
    let tmp = TempIndex(std::env::temp_dir().join(format!(
        "orso-branch-diff-{}-{unique}.index",
        std::process::id()
    )));
    let index = tmp.0.clone();
    run_with_index(dir, &["read-tree", "HEAD"], Some(&index)).await?;
    run_with_index(dir, &["add", "-A", "--", "."], Some(&index)).await?;
    let diff = run_with_index(
        dir,
        &[
            "diff",
            "--cached",
            "--no-color",
            "--no-ext-diff",
            "--no-textconv",
            "-M",
            &base,
        ],
        Some(&index),
    )
    .await?;
    Ok(BranchDiff {
        base: Some(base_ref),
        branch,
        diff,
    })
}

/// One commit in a file's history. `path` is the file's name at that commit (it differs from
/// the requested path across renames); `published` means the commit is reachable from the
/// default branch ([`default_branch`]).
#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
pub struct FileVersion {
    pub sha: String,
    pub summary: String,
    pub author: String,
    pub ts: i64,
    pub path: String,
    pub published: bool,
}

/// Commits on the current branch that touched `path` (following renames), newest first.
pub async fn file_log(dir: &Path, path: &str) -> Result<Vec<FileVersion>, ApiError> {
    ready()?;
    if run(dir, &["rev-parse", "--verify", "--quiet", "HEAD"])
        .await
        .is_err()
    {
        return Ok(Vec::new());
    }
    let out = run(
        dir,
        &[
            "log",
            "--follow",
            "--diff-filter=d",
            "--name-only",
            "--format=%x1e%H%x1f%ct%x1f%an%x1f%s",
            "--",
            path,
        ],
    )
    .await?;
    let unpublished = unpublished(dir).await?;
    Ok(out
        .split('\u{1e}')
        .filter_map(|record| {
            let mut lines = record.lines();
            let mut it = lines.next()?.splitn(4, '\u{1f}');
            let sha = it.next()?.to_string();
            let ts = it.next()?.parse().ok()?;
            let author = it.next()?.to_string();
            let subject = it.next().unwrap_or("");
            let summary = subject
                .strip_prefix(CHECKPOINT_PREFIX)
                .unwrap_or(subject)
                .to_string();
            let path = lines.find(|l| !l.is_empty())?.to_string();
            let published = unpublished.as_ref().is_some_and(|set| !set.contains(&sha));
            Some(FileVersion {
                sha,
                summary,
                author,
                ts,
                path,
                published,
            })
        })
        .collect())
}

/// Contents of `path` as of commit `sha`.
pub async fn file_at(dir: &Path, sha: &str, path: &str) -> Result<String, ApiError> {
    if path.starts_with('-') || path.split('/').any(|s| s == "..") {
        return Err(ApiError::badreq("invalid path"));
    }
    let full = resolve(dir, sha).await?;
    run(dir, &["show", &format!("{full}:{path}")]).await
}

/// Restore the working tree to `sha`: `git reset --hard <sha> && git clean -fd`.
/// Ignored files (e.g. `node_modules`) are left alone. Returns the full SHA.
pub async fn restore(dir: &Path, sha: &str) -> Result<String, ApiError> {
    let lock = lock_for(dir);
    let _guard = lock.lock().await;
    let full = resolve(dir, sha).await?;
    run(dir, &["reset", "--hard", &full]).await?;
    run(dir, &["clean", "-fd"]).await?;
    Ok(full)
}

/// A fake git for tests: a script that logs its working folder and arguments, then runs the
/// system git. Each test reads only the lines for its own temporary repo, so a stray call from
/// another test can't make it pass.
#[cfg(test)]
pub(crate) mod fake {
    use std::os::unix::fs::PermissionsExt;
    use std::path::{Path, PathBuf};

    pub(crate) struct FakeGit {
        /// The script to run as git.
        pub(crate) launcher: PathBuf,
        log: PathBuf,
    }

    impl FakeGit {
        /// The folder is kept on purpose: the git is process-wide, so a concurrent test may
        /// still start it after this test ends.
        pub(crate) fn new() -> Self {
            let dir = tempfile::tempdir().unwrap().keep();
            let launcher = dir.join("git");
            let log = dir.join("calls.log");
            std::fs::write(
                &launcher,
                format!(
                    "#!/bin/sh\nprintf '%s\\t%s\\n' \"$(pwd -P)\" \"$*\" >> '{}'\nexec '{}' \"$@\"\n",
                    log.display(),
                    system_git().display()
                ),
            )
            .unwrap();
            std::fs::set_permissions(&launcher, std::fs::Permissions::from_mode(0o755)).unwrap();
            Self { launcher, log }
        }

        /// The argument lists of the calls made with `repo` as the working folder.
        pub(crate) fn calls_in(&self, repo: &Path) -> Vec<String> {
            let repo = std::fs::canonicalize(repo).unwrap();
            std::fs::read_to_string(&self.log)
                .unwrap_or_default()
                .lines()
                .filter_map(|line| line.split_once('\t'))
                .filter(|(pwd, _)| Path::new(pwd) == repo)
                .map(|(_, args)| format!(" {args} "))
                .collect()
        }

        /// Whether a call in `repo` ran `git … <command> …` (`command` may be several words).
        pub(crate) fn ran(&self, repo: &Path, command: &str) -> bool {
            self.calls_in(repo)
                .iter()
                .any(|args| args.contains(&format!(" {command} ")))
        }
    }

    /// The first executable `git` on `PATH`, as an absolute path.
    pub(crate) fn system_git() -> PathBuf {
        std::env::var_os("PATH")
            .into_iter()
            .flat_map(|path| std::env::split_paths(&path).collect::<Vec<_>>())
            .map(|dir| dir.join("git"))
            .find(|candidate| {
                candidate
                    .metadata()
                    .is_ok_and(|m| m.is_file() && m.permissions().mode() & 0o111 != 0)
            })
            .expect("a system git on PATH")
    }
}

#[cfg(test)]
mod tests {
    use super::{clean_summary, github_avatar};
    use super::{command, std_command, test_override, GitBin};
    use super::{commit_paths, run_env, set_identity, Identity};
    use std::path::PathBuf;

    #[test]
    fn default_branch_reads_origin_head_and_falls_back_to_main() {
        use super::default_branch_from as from;
        assert_eq!(from(Some("refs/remotes/origin/master\n")), "master");
        assert_eq!(from(Some("refs/remotes/origin/main")), "main");
        assert_eq!(
            from(Some("refs/remotes/origin/release/2026")),
            "release/2026"
        );
        // No `origin/HEAD` (no remote, or `origin` added after the project was made).
        assert_eq!(from(None), "main");
        assert_eq!(from(Some("")), "main");
        // Not a plain branch name orso can pass to git or put in a GitHub URL as it is.
        for odd in [
            "refs/remotes/upstream/master",
            "refs/remotes/origin/-x",
            "refs/remotes/origin/a..b",
            "refs/remotes/origin/a?b",
            "refs/remotes/origin/a#b",
            "refs/remotes/origin/HEAD",
        ] {
            assert_eq!(from(Some(odd)), "main", "{odd}");
        }
    }
    // Both tests below rely on `#[tokio::test]` running spawned tasks on the test's own thread:
    // `test_override_on_this_thread` is seen by the task `when_ready` spawns only there.
    #[tokio::test]
    async fn stopped_work_that_waited_for_git_never_runs_again() {
        let git = super::test_override_on_this_thread(GitBin::NotReady);
        let events = crate::events::EventBus::new();
        let (started_tx, mut started) = tokio::sync::mpsc::unbounded_channel();
        let task = super::when_ready(&events, move || {
            let _ = started_tx.send(());
            async {}
        });

        tokio::time::timeout(std::time::Duration::from_secs(5), task.stop())
            .await
            .expect("stop never returned: the idle task kept waiting for git.ready");
        git.set(GitBin::System);
        events.emit(crate::events::GIT_READY, serde_json::json!({}));
        tokio::time::sleep(std::time::Duration::from_millis(200)).await;

        assert!(started.try_recv().is_err(), "the work ran after the stop");
    }

    #[tokio::test]
    async fn stopping_all_gives_up_on_a_stuck_run_after_the_deadline() {
        let events = crate::events::EventBus::new();
        let (started_tx, mut started) = tokio::sync::mpsc::unbounded_channel();
        let stuck = super::when_ready(&events, move || {
            let _ = started_tx.send(());
            tokio::time::sleep(std::time::Duration::from_secs(60))
        });
        tokio::time::timeout(std::time::Duration::from_secs(5), started.recv())
            .await
            .expect("the work never ran");

        let stopped = tokio::time::timeout(
            std::time::Duration::from_secs(2),
            super::stop_all(vec![stuck], std::time::Duration::from_millis(200)),
        )
        .await;

        assert!(stopped.is_ok(), "stop_all waited past its deadline");
    }

    #[tokio::test]
    async fn stopping_work_that_waited_for_git_waits_for_the_run_in_progress_then_ends() {
        use std::sync::atomic::{AtomicUsize, Ordering};
        use std::sync::Arc;
        let git = super::test_override_on_this_thread(GitBin::NotReady);
        let events = crate::events::EventBus::new();
        let (started_tx, started) = tokio::sync::mpsc::unbounded_channel();
        let finished = Arc::new(AtomicUsize::new(0));
        let task = super::when_ready(&events, {
            let finished = finished.clone();
            move || {
                let started_tx = started_tx.clone();
                let finished = finished.clone();
                async move {
                    let _ = started_tx.send(());
                    tokio::time::sleep(std::time::Duration::from_millis(300)).await;
                    finished.fetch_add(1, Ordering::SeqCst);
                }
            }
        });
        git.set(GitBin::System);
        events.emit(crate::events::GIT_READY, serde_json::json!({}));
        let mut started = started;
        tokio::time::timeout(std::time::Duration::from_secs(5), started.recv())
            .await
            .expect("the work never ran on git.ready");

        tokio::time::timeout(std::time::Duration::from_secs(5), task.stop())
            .await
            .expect("stop never returned: the task kept waiting for git.ready");

        assert_eq!(finished.load(Ordering::SeqCst), 1, "stop returned mid-run");
    }

    #[test]
    fn not_ready_git_answers_git_not_ready_with_503_and_names_nothing_to_run() {
        let error = GitBin::NotReady
            .program()
            .expect_err("a git that isn't ready must not be run");
        assert_eq!(error.code.as_str(), "git_not_ready");
        assert_eq!(error.http_status(), 503);
    }

    #[test]
    fn without_managed_git_the_program_is_plain_git_from_path() {
        assert_eq!(GitBin::System.program().ok(), Some(PathBuf::from("git")));
    }

    #[test]
    fn managed_git_runs_its_launcher() {
        let launcher = PathBuf::from("/runtimes/git/2.56.1/orso-bin/git");
        assert_eq!(
            GitBin::Managed(launcher.clone()).program().ok(),
            Some(launcher)
        );
    }

    #[tokio::test]
    async fn every_git_helper_runs_the_process_wide_git() {
        let tmp = tempfile::tempdir().unwrap();
        let repo = tmp.path().join("repo");
        std::fs::create_dir(&repo).unwrap();
        git(&repo, &["init", "-q", "-b", "main"]);
        std::fs::write(repo.join("a.md"), "a\n").unwrap();
        git(&repo, &["add", "-A"]);
        git(&repo, &["commit", "-q", "-m", "first"]);
        let fake = super::fake::FakeGit::new();
        let _git = test_override(GitBin::Managed(fake.launcher.clone()));

        assert_eq!(
            command().unwrap().as_std().get_program(),
            fake.launcher.as_os_str()
        );
        assert_eq!(
            std_command().unwrap().get_program(),
            fake.launcher.as_os_str()
        );
        let log = super::log(&repo, "").await.unwrap();
        assert_eq!(log[0].summary, "first");
        set_identity(
            &repo,
            &Identity {
                name: "Ada".into(),
                email: "ada@example.com".into(),
            },
        )
        .await
        .unwrap();
        run_env(&repo, &["rev-parse", "HEAD"], &[]).await.unwrap();
        std::fs::write(repo.join("a.md"), "b\n").unwrap();
        commit_paths(&repo, "second", &[PathBuf::from("a.md")])
            .await
            .unwrap()
            .expect("a commit");

        let calls = fake.calls_in(&repo);
        let ran = |cmd: &str| {
            calls
                .iter()
                .any(|args| args.split_whitespace().any(|a| a == cmd))
        };
        // log (rev-parse first), run (config), run_env (rev-parse), run_with_index (read-tree, write-tree).
        for cmd in ["log", "config", "rev-parse", "read-tree", "write-tree"] {
            assert!(
                ran(cmd),
                "git {cmd} did not run through the managed git: {calls:?}"
            );
        }
    }

    #[test]
    fn github_avatar_comes_from_the_noreply_address_only() {
        assert_eq!(
            github_avatar("42+ada@users.noreply.github.com").as_deref(),
            Some("https://avatars.githubusercontent.com/u/42?v=4")
        );
        // Old-style noreply (no id), other hosts and malformed ids say nothing about the account.
        assert_eq!(github_avatar("ada@users.noreply.github.com"), None);
        assert_eq!(github_avatar("ada@example.com"), None);
        assert_eq!(github_avatar("x1+ada@users.noreply.github.com"), None);
        assert_eq!(github_avatar("42+@users.noreply.github.com"), None);
        assert_eq!(github_avatar(""), None);
    }

    #[test]
    fn published_index_cleanup_preserves_the_next_owners_lock() {
        let tmp = tempfile::tempdir().unwrap();
        let lock = tmp.path().join("index.lock");
        let mut guard = super::ScopedIndexFiles::create(lock.clone()).unwrap();
        let temporary = guard.temporary.clone();
        std::fs::write(&lock, b"our index").unwrap();
        guard.publish(&tmp.path().join("index")).unwrap();
        // Model another Git process acquiring the lock after the atomic rename.
        std::fs::OpenOptions::new()
            .write(true)
            .create_new(true)
            .open(&lock)
            .unwrap();
        std::fs::write(&lock, b"another operation").unwrap();
        drop(guard);
        assert_eq!(std::fs::read(&lock).unwrap(), b"another operation");
        assert_eq!(
            std::fs::read(tmp.path().join("index")).unwrap(),
            b"our index"
        );
        assert!(!temporary.exists());
    }

    fn git(dir: &std::path::Path, args: &[&str]) {
        let ok = std::process::Command::new("git")
            .args([
                "-c",
                "user.name=t",
                "-c",
                "user.email=t@t",
                "-c",
                "commit.gpgsign=false",
            ])
            .args(args)
            .current_dir(dir)
            .output()
            .unwrap()
            .status
            .success();
        assert!(ok, "git {args:?}");
    }

    #[tokio::test]
    async fn branch_diff_covers_commits_edits_and_new_files_since_main() {
        let tmp = tempfile::tempdir().unwrap();
        let dir = tmp.path();
        git(dir, &["init", "-q", "-b", "main"]);
        std::fs::write(dir.join("a.md"), "one\n").unwrap();
        std::fs::write(dir.join(".gitignore"), "ignored.txt\n").unwrap();
        git(dir, &["add", "-A"]);
        git(dir, &["commit", "-qm", "base"]);
        git(dir, &["checkout", "-qb", "content/x"]);
        std::fs::write(dir.join("a.md"), "one\ntwo\n").unwrap();
        git(dir, &["commit", "-qam", "edit"]);
        // main moving on later is not part of this branch's changes.
        git(dir, &["checkout", "-q", "main"]);
        std::fs::write(dir.join("main-only.md"), "m\n").unwrap();
        git(dir, &["add", "-A"]);
        git(dir, &["commit", "-qm", "main moves"]);
        git(dir, &["checkout", "-q", "content/x"]);
        // Uncommitted and new files count too; ignored ones don't.
        std::fs::write(dir.join("a.md"), "one\ntwo\nthree\n").unwrap();
        std::fs::write(dir.join("new.md"), "fresh\n").unwrap();
        std::fs::write(dir.join("ignored.txt"), "no\n").unwrap();

        let before = std::process::Command::new("git")
            .args(["status", "--porcelain"])
            .current_dir(dir)
            .output()
            .unwrap()
            .stdout;
        let out = super::branch_diff(dir).await.unwrap();
        assert_eq!(out.base.as_deref(), Some("main"));
        assert_eq!(out.branch.as_deref(), Some("content/x"));
        assert!(out.diff.contains("+two"), "{}", out.diff);
        assert!(out.diff.contains("+three"));
        assert!(out.diff.contains("b/new.md"));
        assert!(!out.diff.contains("ignored.txt"));
        assert!(!out.diff.contains("main-only.md"));
        // The real index and working tree are untouched.
        let after = std::process::Command::new("git")
            .args(["status", "--porcelain"])
            .current_dir(dir)
            .output()
            .unwrap()
            .stdout;
        assert_eq!(before, after);
    }

    #[test]
    fn summary_is_single_line_and_bounded() {
        assert_eq!(clean_summary("  \n first line \nsecond"), "first line");
        assert_eq!(clean_summary(""), "agent turn");
        assert_eq!(clean_summary(&"x".repeat(500)).chars().count(), 100);
    }
}

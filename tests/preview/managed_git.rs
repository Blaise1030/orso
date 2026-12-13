//! Managed git, slice 2 (#294): a preview snapshot build runs every git call through the managed
//! git, and none through the first `git` on the daemon's `PATH`.

#[path = "../common/managed_git.rs"]
mod managed_git;

use managed_git::{change_with_page, push_to_remote_main, ran, seed_site, Daemon};
use serde_json::json;

#[tokio::test]
async fn a_preview_snapshot_build_runs_only_managed_git() {
    let tmp = tempfile::tempdir().unwrap();
    let root = std::fs::canonicalize(tmp.path()).unwrap();
    let site = seed_site(&root);
    change_with_page(&site, "<h1>Mine</h1>\n");
    push_to_remote_main(&root, "<h1>Theirs</h1>\n");
    let daemon = Daemon::start_with_managed_git(&root).await;
    let (status, update) = daemon
        .call(
            "POST",
            "/api/changes/update",
            Some(json!({ "project": "site" })),
        )
        .await;
    assert_eq!(status, 200, "{update}");
    let session = update["conflictSessions"]["content/clash"]
        .as_str()
        .unwrap_or_else(|| panic!("no conflict session: {update}"))
        .to_string();

    // Builds "yours" and "latest" each in a throwaway worktree.
    let (status, previews) = daemon
        .call(
            "GET",
            &format!("/api/changes/conflicts/{session}/previews?project=site"),
            None,
        )
        .await;
    assert_eq!(status, 200, "{previews}");
    assert_eq!(previews["yours"]["status"], "ready", "{previews}");
    assert_eq!(previews["latest"]["status"], "ready", "{previews}");

    let calls = daemon.managed_calls_in(&site);
    let worktree = |sub: &str| {
        calls
            .iter()
            .filter(|args| args.contains(&format!(" worktree {sub} ")))
            .count()
    };
    // One `add` and one `remove` per built side, then a `prune`.
    assert_eq!(
        (worktree("add"), worktree("remove"), worktree("prune") >= 2),
        (2, 2, true),
        "the snapshot builds' worktrees did not use the managed git: {calls:?}"
    );
    assert!(ran(&calls, "worktree"));
    assert_eq!(
        daemon.tripwire_calls(),
        Vec::<String>::new(),
        "git ran from PATH"
    );
    daemon.stop().await;
}

//! Managed git, slice 2 (#294): a sync and a conflict preview run every git call through the
//! managed git, and none through the first `git` on the daemon's `PATH`.

#[path = "../common/managed_git.rs"]
mod managed_git;

use managed_git::{change_with_page, push_to_remote_main, ran, seed_site, Daemon};
use serde_json::json;

#[tokio::test]
async fn a_sync_and_a_conflict_preview_run_only_managed_git() {
    let tmp = tempfile::tempdir().unwrap();
    let root = std::fs::canonicalize(tmp.path()).unwrap();
    let site = seed_site(&root);
    change_with_page(&site, "<h1>Mine</h1>\n");
    push_to_remote_main(&root, "<h1>Theirs</h1>\n");
    let daemon = Daemon::start_with_managed_git(&root).await;

    // A sync: fetch `main` and merge it into every change; this change conflicts.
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

    // The conflict preview: the three versions of the conflicting page.
    let (status, detail) = daemon
        .call(
            "GET",
            &format!("/api/changes/conflicts/{session}?project=site"),
            None,
        )
        .await;
    assert_eq!(status, 200, "{detail}");
    assert_eq!(detail["files"][0]["path"], "index.html", "{detail}");

    let calls = daemon.managed_calls_in(&site);
    // Startup work that waited while git downloaded ran once it was ready: the author check
    // and the prune of stale conflict preview worktrees.
    for command in ["config --local user.name", "worktree prune"] {
        assert!(
            calls
                .iter()
                .any(|args| args.contains(&format!(" {command} "))),
            "git {command} did not run once git was ready: {calls:?}"
        );
    }
    for command in ["fetch", "merge-tree", "update-ref", "cat-file"] {
        assert!(
            ran(&calls, command),
            "git {command} did not run through the managed git: {calls:?}"
        );
    }
    assert_eq!(
        daemon.tripwire_calls(),
        Vec::<String>::new(),
        "git ran from PATH"
    );
    daemon.stop().await;
}

//! Managed git (#313): a git the daemon started for work that waited on `git.ready` ends before
//! the daemon exits on SIGTERM, so nothing it started still runs or writes once it has stopped.

#[path = "../common/managed_git.rs"]
mod managed_git;

use std::path::Path;
use std::time::Duration;

use managed_git::{git, seed_site, system_git, Daemon, GIT_VERSION};

/// A managed git that takes 2 s (longer than a normal stop, well inside the 5 s shutdown grace,
/// `GIT_WORK_GRACE`) to set an author email (the identity
/// scan's write: `… config --local user.email <email>`, after orso's `-c` options), and logs
/// `started` and `finished` around it. Other calls run at once.
fn slow_identity_git(log: &Path) -> String {
    format!(
        "#!/bin/sh\n\
         if [ \"$1\" = \"--version\" ]; then echo \"git version {GIT_VERSION}\"; exit 0; fi\n\
         unset GIT_EXEC_PATH GIT_TEMPLATE_DIR GIT_CONFIG_SYSTEM\n\
         case \"$*\" in\n\
         *\" config --local user.email \"?*)\n\
           printf 'started\\n' >> '{log}'\n\
           sleep 2\n\
           '{git}' \"$@\"; status=$?\n\
           printf 'finished\\n' >> '{log}'\n\
           exit $status;;\n\
         esac\n\
         exec '{git}' \"$@\"\n",
        log = log.display(),
        git = system_git().display(),
    )
}

#[tokio::test]
async fn on_sigterm_the_daemon_waits_for_the_identity_scan_git_it_started() {
    let tmp = tempfile::tempdir().unwrap();
    let root = std::fs::canonicalize(tmp.path()).unwrap();
    let site = seed_site(&root);
    // No author in the project: the identity scan at start sets one, once git is ready.
    git(&site, &["config", "--unset", "user.name"]);
    git(&site, &["config", "--unset", "user.email"]);
    let daemon = Daemon::start_with_git_script(&root, slow_identity_git).await;
    let log = daemon.git_log.clone();
    let lines = || std::fs::read_to_string(&log).unwrap_or_default();
    tokio::time::timeout(Duration::from_secs(30), async {
        while !lines().contains("started") {
            tokio::time::sleep(Duration::from_millis(20)).await;
        }
    })
    .await
    .unwrap_or_else(|_| {
        panic!(
            "the identity scan never set an author email (did orso's git arguments change? \
             see the `case` in slow_identity_git): {}",
            lines()
        )
    });

    let status = daemon.terminate().await;

    // Read at once: a git still running after the daemon exited would log `finished` later.
    assert_eq!(
        lines(),
        "started\nfinished\n",
        "the daemon exited while the git it started was still running"
    );
    assert!(status.success(), "orso exited with {status} on SIGTERM");
}

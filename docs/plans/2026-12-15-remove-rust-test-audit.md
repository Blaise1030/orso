# Remove Rust: test audit

Every test in `tests/*.rs`, mapped to the Go test or e2e spec that asserts the same behaviour today, so `tests/` can be deleted without losing a check. Written for slice 4a ([#364](https://github.com/Blaise1030/orso/issues/364)) of [the plan](2026-12-15-remove-rust.md); it covers F6.1 and F6.4 of [the spec](../specs/2026-12-15-remove-rust.md). Slice 4b ([#365](https://github.com/Blaise1030/orso/issues/365)) fills the "to port" rows. Unit tests inside `src/` are out of scope (owner's decision).

Terms: F6.1 and F6.4 are the spec's requirements for this audit (one row per test; the CLI flag table). F6.2 (each ported test seen failing with its behaviour broken before it passes), F6.3 (no row left uncovered) and F7.1 (each security guard has a Go test that fails without it) are slice 4b's. F5.1 to F5.4 are the spec's architecture rules, which slice 3 writes as `wails/architecture_test.go`. Slice 8 ([#369](https://github.com/Blaise1030/orso/issues/369)) deletes `src/` and `tests/`.

Audited 2026-12-15 on `main` at `97eacfc8`: **651 tests, 651 rows.** 580 are covered, 62 are to port in slice 4b, 5 are architecture rules slice 3 ([#363](https://github.com/Blaise1030/orso/issues/363)) ports, and 4 cannot exist in Go.

**Slice 4b, 2026-12-16: no row is left uncovered (F6.3).** Each of the 62 "to port" rows now names the Go test that ports it, and each of those tests was seen failing with its behaviour broken before it passed (F6.2; the runs are in [PR #383](https://github.com/Blaise1030/orso/pull/383)). The 5 architecture rows name slice 3's `wails/architecture_test.go` (#373). Porting found one Go bug, fixed in the same PR: the content history route answered 404 "no such checkpoint" instead of 503 `git_not_ready` while managed git downloads. The security guards are listed in [F7.1](#f71-security-guards).

## How to read a row

`| tests/<file>.rs::<test> | covered by <Go test or e2e spec> | ported to <new Go test> |`

| Second cell | Third cell | Meaning |
|---|---|---|
| `covered by <test>` | empty | A Go test (`wails/<path>_test.go::TestName`) or e2e test (`e2e/specs/<path>.spec.ts › <title>`) fails if this behaviour breaks. Several are joined with `;` when only together they assert the whole behaviour |
| empty | `ported to <test>` | Nothing asserted it on 2026-12-15; slice 4b wrote this Go test. What was missing is in [Gaps for slice 4b](#gaps-for-slice-4b) |
| empty | `ported to wails/architecture_test.go::…` | An architecture rule (F5.x) that slice 3 (issue #363, PR #373) wrote |
| `n/a: <reason>` | empty | The behaviour cannot exist in the Go daemon (it reads Rust source, or the file is not a test). A reviewer may contest any of these |

**Before slice 8 deletes `tests/`,** re-run the check that every cited Go test still exists and passes: this audit is a snapshot, and a renamed Go test would silently drop a row. Run it with `ORSO_NETWORK_TESTS=1` and `packages/astro/node_modules` installed: the three ports of Rust's `#[ignore = "needs network + npm"]` tests (in `wails/server/devserver_port_test.go`) skip without the variable, and the content-endpoint port skips without the Astro dependencies. The manual CI workflow runs the Rust ones with `--ignored` today; no Go job runs them yet.

"Covered" was judged by reading the Rust test and the Go or e2e test side by side: the same setup and the same observable outcome, not just the same endpoint. Partial coverage counts as to port. Each cited Go function and e2e title was checked to exist. On 2026-12-15 every cited Go test passed (`go test ./...` in `wails/`), and both cited e2e specs passed against the Go binary (`ORSO_BIN`); the output is in the PR.

## Summary

| Folder | Tests | Covered | Ported in 4b | Slice 3 (PR #373) | n/a |
|---|---:|---:|---:|---:|---:|
| `tests/ (top level)` | 56 | 39 | 9 | 5 | 3 |
| `tests/changes/` | 177 | 161 | 16 | 0 | 0 |
| `tests/chat/` | 16 | 15 | 1 | 0 | 0 |
| `tests/checkpoints/` | 15 | 15 | 0 | 0 | 0 |
| `tests/content/` | 165 | 162 | 3 | 0 | 0 |
| `tests/design/` | 16 | 16 | 0 | 0 | 0 |
| `tests/fixtures/` | 1 | 0 | 0 | 0 | 1 |
| `tests/github/` | 16 | 6 | 10 | 0 | 0 |
| `tests/plugins/` | 24 | 24 | 0 | 0 | 0 |
| `tests/preview/` | 72 | 65 | 7 | 0 | 0 |
| `tests/projects/` | 34 | 30 | 4 | 0 | 0 |
| `tests/settings/` | 59 | 47 | 12 | 0 | 0 |
| **Total** | **651** | **580** | **62** | **5** | **4** |

## F6.4: CLI flags and environment variables

Every flag and variable the Rust `orso serve`, `orso ctl` and `orso init` accept (`src/main.rs`, `src/ctl.rs`), and the Go one (`wails/cmd/orso/main.go`, `wails/ctl/ctl.go`) that accepts it with the same meaning. Checked once on 2026-12-15 by running both binaries built from `main` at `97eacfc8`: `target/debug/orso` (`cargo build`) and `wails/cmd/orso` (`go generate ./static && go build ./cmd/orso`): `--help` of each command, plus the bad values and variables in the "Checked" column. The commands and their output are in the PR.

**Result: every flag and variable has a Go match with the same meaning.** Differences are wording only:

- Go's help lists flags with one dash (`-port uint`) and shows `--github-cache-ttl-ms`, which Rust hides. Go accepts both `-port` and `--port`.
- A bad flag value prints Go's wording (`invalid value "not-hex" for flag -token: …`) where Rust prints clap's (`invalid value 'not-hex' for '--token <TOKEN>': …`); Go's `--port` and env-var errors copy clap's form. The reason text and exit code 2 are the same.
- `orso --version` prints `0.1.24` from Go and `0.1.30` from Rust: the Go build has no release version yet. Slice 1 ([#361](https://github.com/Blaise1030/orso/issues/361)) fixes that.
- Go's help leaves out the `-h` line, `init --help` has no `Arguments: [DIR]` block, and `ctl nope` prints no `Usage:` line.

In the "Checked" column, **help** means both binaries list the flag with the same description and variable, and the source passes it to the same setting; it was not exercised further. **source only** means it was compared in the code only. Every other entry was run on both binaries.

### `orso serve`

| Rust flag (env) | Go flag (env) | Meaning | Checked |
|---|---|---|---|
| `--port` (default 7800) | `--port` (default 7800) | Port on 127.0.0.1 | help; `--port 70000` refused by both, same message |
| `--origin` | `--origin` | Hosted PWA origin for CORS and the Host allowlist | help |
| `--projects-dir` (default `~/orso-projects`) | `--projects-dir` (same default) | Projects folder | help; serve run |
| `--no-auth` | `--no-auth` | Disable auth | both print `(auth disabled)` and answer `GET /api/projects` without a token with 200 |
| `--token` (hex, 1–128) | `--token` (same check) | Auth token | help; `--token not-hex` refused by both; ready link carries `?t=abcd12` in both |
| `--agents-config` | `--agents-config` | Path to agents.json | help |
| `--github-client-id` (`ORSO_GITHUB_CLIENT_ID`) | same | OAuth App client id | help |
| `--github-api-url` (`ORSO_GITHUB_API_URL`) | same | GitHub REST API base | help |
| `--github-web-url` (`ORSO_GITHUB_WEB_URL`) | same | GitHub web base for device flow | help |
| `--github-git-url` (`ORSO_GITHUB_GIT_URL`) | same | Base for clone URLs | help |
| `--github-cache-ttl-ms` (`ORSO_GITHUB_CACHE_TTL_MS`), hidden | same, shown in help | GitHub GET cache time | flag and env `abc` refused by both |
| `--ui-url` (`ORSO_UI_URL`) | same | Base URL of the ready link | `ORSO_UI_URL` gives `orso ready: http://ui.example:5173/?t=…` in both |
| `--runtime-dir` (`ORSO_RUNTIME_DIR`) | same | Managed Node and assistant builds | help |
| `--plugins-catalog-url` (`ORSO_PLUGINS_CATALOG_URL`) | same | Signed plugin catalog URL | help |
| `--plugins-public-key` (`ORSO_PLUGINS_PUBLIC_KEY`) | same | Catalog verification key | help |
| `--open` | `--open` | Open the ready URL in the browser | help |
| `--hostname` (default `orso.localhost`) | `--hostname` (same default) | Hostname in the ready URL | `--hostname h.localhost` gives `orso ready: http://h.localhost:<port>/?t=abcd12` in both; the default gives `orso.localhost` |
| `ORSO_RUNTIME_BASE` | `ORSO_RUNTIME_BASE` | Runtime download base URL | source only (`main.rs:181`, `main.go:293`) |
| `ORSO_RUNTIME_LOCK` | `ORSO_RUNTIME_LOCK` | Test seam: runtime lock file | source only (`main.rs:184`, `main.go:298`) |
| `ORSO_RUNTIME_TARGET` | `ORSO_RUNTIME_TARGET` | Test seam: `darwin-arm64` or `darwin-x64` | `bogus` gives the same "ignoring" warning in both |

### `orso ctl`

| Rust | Go | Meaning | Checked |
|---|---|---|---|
| `preview-status`, `restart-preview`, `change-status`, `refresh-preview`, `refresh-content`, `screenshot` | the same six | Subcommands | help lists the same six; `ctl nope` refused by both |
| `ORSO_URL`, `ORSO_PROJECT`, `ORSO_HOOK_TOKEN` | same | The chat session's daemon, project and hook token | with none set, both print `orso ctl: run this inside a orso agent session`, exit 1 |

### `orso init`

| Rust | Go | Meaning | Checked |
|---|---|---|---|
| `[DIR]` (default `.`) | `[DIR]` (default `.`) | Site folder | init into a temp folder prints the same lines in both |
| `--force` | `--force` | Replace an existing settings file | with an edited `orso.yml`, both keep it without `--force` and replace it with `--force` |

### Read elsewhere by the daemon

Not flags of `src/main.rs`, but read by the running Rust daemon; listed so nothing is missed.

| Variable | Go reads it in | Meaning |
|---|---|---|
| `ORSO_ACP_ARGV` | `wails/assistant/resolve.go`, `providers.go` | Override the assistant command (tests) |
| `ORSO_NO_BROWSER`, `ORSO_BROWSER_OPENER` | `wails/assistant/login.go` | Assistant login: skip or replace the browser |
| `ORSO_SYNC_TURN_LIMIT_SECS` | `wails/changes/sync.go` | Sync turn time limit |
| `ORSO_ALLOW_CHECKOUT`, `ORSO_REAL_GIT` | `wails/gitshim/gitshim.go` | Hidden `orso git-shim`: allow checkout, real git path. `git-shim -- --version` is refused the same way by both |
| `HOME`, `PATH`, `SHELL`, `XDG_DATA_HOME`, `CODEX_HOME` | `wails/platform`, `settings`, `assistant`, `terminal`, `chat` | Standard locations |

## F7.1: security guards

Each guard in [SECURITY.md](../../SECURITY.md) has Go tests that fail when the guard is removed. On 2026-12-16 each guard was removed from the Go code in turn (the condition that refuses was disabled), the tests were run, and the code was restored. The runs are in [PR #383](https://github.com/Blaise1030/orso/pull/383).

| Guard (Go code) | Removed | Tests that failed |
|---|---|---|
| Token auth (`wails/platform/auth.go` `RequireAuth`) | the refusal of a missing or wrong token | `wails/platform/auth_test.go::TestProtectedRouteWithoutTokenIsUnauthEnvelope`, `::TestWrongBearerTokenIsRejected`; `wails/server/server_test.go::TestProtectedRouteWithoutTokenIsUnauthEnvelope`, `::TestBearerTokenIsAcceptedAndAWrongOneRejected`, `::TestShellIsPublicButAPIAndPreviewStillRequireAToken` |
| | the refusal when auth is on but no token is configured | `wails/platform/auth_empty_token_test.go::TestAuthWithNoConfiguredTokenRefusesEvenAnEmptyToken` (new in 4b: before it, no test failed) |
| Hook token on `/api/ctl/*`, which skip the daemon token (`wails/preview/ctl.go` `authorize`) | the hook-token check | `wails/preview/ctl_test.go::TestAWrongHookTokenIsRefusedAndNothingIsRequested`, `::TestTheTokenOfAChatThatHasEndedIsRefusedAndNothingIsRequested`; `wails/server/ctl_port_test.go::TestEveryCtlRouteRefusesWithoutALiveChat`, `::TestCtlSkipsDaemonTokenAuthButStillNeedsTheHookToken` |
| Token on preview origins (`wails/preview/preview.go` gate) | the refusal of a missing or wrong preview token | `wails/server/changes_preview_port_test.go::TestRealOriginEachSnapshotIsServedAtTheRootOfItsOwnOrigin`; `wails/preview/preview_test.go::TestUnauthenticatedRequestsAreRefused` hangs instead (caught only by the test timeout) |
| Host check (`wails/platform/auth.go` `CheckHost`) | the 403 for a missing or foreign Host | `wails/platform/auth_test.go::TestForeignHostHeaderIsRejected`, `::TestMissingHostIsRejectedEvenForHealth`, `::TestNonUTF8HostIsRejected`, `::TestMalformedHostsAreRejected`; `wails/server/server_test.go::TestHostAllowlistStillAppliesToTheShellAndHealth` |
| Host check on preview origins (`wails/preview/preview.go` gate) | the 403 for a foreign Host | `wails/preview/preview_test.go::TestUnauthenticatedRequestsAreRefused` |
| WebSocket Origin check (`wails/server/server.go` events socket, `wails/terminal/http.go`) | the 403 for a foreign Origin on `/ws/events` | `wails/server/server_test.go::TestEventsSocketRefusesAForeignOrigin` |
| | the same on `/ws/terminal` | `wails/terminal/terminal_test.go::TestWSRoute` |
| Git shim allowlist (`wails/gitshim/gitshim.go`) | the deny branch of `run` | `wails/gitshim/gitshim_test.go::TestRunRefusesBeforeExec`; `wails/cmd/orso/main_test.go::TestDeniedCommandsNeverRunGit` |
| | `IsAllowed` allowing everything | `wails/gitshim/gitshim_test.go::TestRunRefusesBeforeExec`, `::TestAllowlistDeniesDangerousGit`; `wails/cmd/orso/main_test.go::TestDeniedCommandsNeverRunGit` |
| | the block on HEAD-moving commands | `wails/gitshim/gitshim_test.go::TestRunRefusesBeforeExec`; `wails/cmd/orso/main_test.go::TestCheckoutIsBlockedWithoutTheAllowEnv`, `::TestHeadMovingFormsAreBlocked` |
| Terminal allowlist (`wails/terminal`) | the check in `Start` | `wails/terminal/terminal_test.go::TestOnlyAllowedCommandsStart` |
| | the check in `Launcher.Run` | `wails/terminal/terminal_test.go::TestLauncherRefusesCommandsOffTheList` |
| | `IsAllowed` allowing everything | the two above, `wails/terminal/terminal_test.go::TestOnlyTheGuidesCommandsAreAllowed` and `wails/terminal/managedgit_test.go::TestXcodeSelectIsNotAllowed` |
| Project paths: files and checkpoints (`wails/platform/fs.go` `resolve`) | the `..` and absolute-path checks | `wails/platform/fs_test.go::TestTreeAndReadsStayInTheSandbox`; `wails/files/files_test.go::TestFileAPIsAreSandboxed` |
| | the check that the real path stays inside the project | the two above and `wails/platform/fs_test.go::TestSwappedIntermediateSymlinkIsCaughtByFDCheck` |
| Project paths: content (`wails/content/fs.go` `resolveIn`) | the `..` check | `wails/content/sandbox_test.go::TestContentReadsRefusePathsThatLeaveTheProject` (new in 4b: before it, no test failed) |
| | the absolute-path check | `wails/content/sandbox_test.go::TestContentReadsRefusePathsThatLeaveTheProject` (new in 4b) |
| | the check that the real path stays inside the project | `wails/content/sandbox_test.go::TestContentReadsRefusePathsThatLeaveTheProject`; `wails/content/catalog_test.go::TestEscapingManifestSymlinkIsIgnored` |
| | the tree walk's check that a symlink resolves inside the project | `wails/content/catalog_test.go::TestEscapingSymlinksAreNotReadable` |
| Project paths: delete (`wails/projects/registry.go` `ensureInsideProjectsDir`) | the refusal of a symlinked project folder | `wails/projects/sandbox_test.go::TestDeleteRefusesAProjectFolderThatIsASymlink` (new in 4b: before it, no test failed) |

## Gaps for slice 4b

What no Go test or e2e spec asserted on 2026-12-15, one line per row slice 4b ported. Kept as the record of why each test was written.

**`tests/changes/changes_cleanup.rs`**

- `http_cleanup_asks_github_through_the_cli_after_a_squash_merge`: No Go test drives cleanup through the `gh` CLI path end to end.

**`tests/changes/conflict_preview.rs`**

- `distinct_snapshots_assets_invalid_build_and_cleanup`: The Go test uses a fake builder, so the real build's "invalid" and "no page" results are never checked.
- `each_snapshot_is_served_at_the_root_of_its_own_origin`: `wails/preview` tests the 401, 302 and cookie, but nothing checks conflict previews go through that sign-in check.

**`tests/changes/default_branch.rs`**

- `routes_name_master_as_the_live_branch`: No test checks the real GitHub requests name `master` as the live branch.

**`tests/changes/managed_git.rs`**

- `a_sync_and_a_conflict_preview_run_only_managed_git`: Only parts are tested; no whole-daemon run checks that no git ran from `PATH`.

**`tests/changes/remote_tasks.rs`**

- `list_adds_a_remote_row_for_each_task_pr_with_no_local_branch`: Go tests filter PRs with a fake GitHub that copies the label and branch logic; the real filter in `wails/github` is untested here.
- `switch_remote_fetches_with_the_signed_in_token`: No Go test checks the fetch carries the signed-in token.
- `list_offers_prs_with_the_projects_labels_on_any_branch`: The real `wails/github` filter is only tested with a single label.
- `list_with_no_labels_offers_content_heads_only`: The real `wails/github` filter is not tested with no labels.
- `switch_remote_picks_up_a_labelled_pr_on_any_branch`: Only a fake GitHub that copies the filter is tested.
- `switch_remote_refuses_a_branch_whose_pr_lacks_the_projects_labels`: Only a fake GitHub that copies the filter is tested.
- `main_in_any_letter_case_is_never_a_task`: The real filter is only tested with a lowercase `main`.

**`tests/changes/sync_chat.rs`**

- `deleting_a_sync_chat_ends_it`: Needs the `wails/chat` delete route; no test covers that half.
- `post_message_after_restart_uses_the_sync_worktree`: Needs the `wails/chat` message route after a restart; untested.
- `a_sync_chat_without_a_worktree_never_uses_the_project_checkout`: Needs the `wails/chat` message route; untested.
- `message_during_checking_is_rejected`: Needs the `wails/chat` message route while checking; untested.

**`tests/chat/chat.rs`**

- `terminal_routes_are_gone`: The Go test checks only the chat router; the full daemon serving `/api/terminal/*` again would pass.

**`tests/content/content_e2e.rs`**

- `real_astro_saves_content_through_the_integration`: The Go test is a `t.Skip` stub; the e2e spec does not check the init files or the "Update posts/hello-orso" commit subject.

**`tests/content/content_endpoint.rs`**

- `fake_dev_server_patches_through_the_integration_endpoint`: The endpoint lookup from a running project (and none once the preview stops) is untested; `ContentEndpoint` in `wails/server/adapters.go` has no test.

**`tests/content/content_integration.rs`**

- `timeout_after_ten_seconds_is_a_devserver_error`: The Go test is a `t.Skip` stub (the Rust test is `#[ignore]` too).

**`tests/ctl.rs`**

- `every_ctl_route_refuses_without_a_live_chat`: Go checks a wrong or ended hook token only on the screenshot route (`wails/preview/ctl_test.go`); the other five routes are not checked for 403 with nothing leaked.
- `ctl_skips_daemon_token_auth_but_still_needs_the_hook_token`: Go checks the right hook token needs no daemon token; no test sends a forged hook token without the daemon token (403), or checks that an unknown `/api/ctl/other` still needs the daemon token (401).
- `preview_status_reports_devserver_port_and_path`: `TestCtlPreviewStatusAndRefresh` checks `devserver` and `previewPath` but not `port`, and not that the answer has no other fields.
- `preview_status_of_unknown_project_is_enoent`: No Go test asks preview-status about an unknown project and expects 404.
- `change_status_on_main_has_no_active_change`: No Go test checks the `change-status` answer (`active`, `dirty`, `changedPaths`).
- `change_status_reports_active_change_and_unsaved_edits`: No Go test checks the `change-status` answer (`active`, `dirty`, `changedPaths`).
- `refresh_routes_emit_ui_events_when_authorized`: Go checks refresh-preview's event type only; not refresh-content, the `{"ok": true}` body, or the event's `projectId`.

**`tests/git_shim.rs`**

- `chat_agent_env_sets_real_git_and_prepends_the_shim`: No test checks the chat agent's env sets `ORSO_REAL_GIT` and puts the shim first on `PATH`.
- `npm_install_and_the_dev_server_find_managed_git_before_usr_bin`: No test checks npm install and the dev server find managed git before `/usr/bin`.

**`tests/github/github.rs`**

- `sign_in_open_repo_and_author_commits`: No Go test for sign-in, then clone, then commit authorship.
- `publish_pushes_and_merges_the_change_without_cleaning_up`: No Go test for publish.
- `expired_token_signs_out_on_repos`: The Go test checks a fake projects stand-in, not the real project's `git config user.name`; the adapter in `wails/server/adapters.go` that joins the two is untested.
- `github_endpoints_require_auth`: No Go test for auth on the GitHub routes.
- `project_named_clone_can_still_be_deleted`: No Go test for deleting a project named "clone".
- `cli_login_signs_in_lists_repos_and_clones_without_storing_a_token`: No Go test for CLI login with clone.
- `logged_out_cli_is_not_signed_in`: No Go test for the clone step when the CLI is logged out.
- `status_applies_the_cli_identity_to_existing_projects`: The Go test checks a fake projects stand-in that starts as the orso identity, so its "starts as orso" check cannot fail; the real project's git identity is unchecked.
- `deploy_status_reports_the_merged_commits_checks`: No Go test for deploy status.
- `deploy_url_reports_a_building_or_failed_deploy_and_refuses_a_bad_sha`: No Go test for the deploy URL.

**`tests/preview/devserver.rs`**

- `ctl_preview_status_carries_the_crash_output_until_a_restart`: No test checks `message` in the preview-status answer; Go checks the crash message on its own.
- `switching_a_change_restarts_the_dev_server`: Go checks only the dev-server half, not a switch through the changes API.
- `delete_stops_the_whole_process_tree`: Go calls `Stop` directly and the fake runtime's `Stop` does nothing; `DELETE /api/projects` is not checked.
- `real_astro_dev_server_is_served_through_its_preview_origin`: Real npm and Astro (`#[ignore]` in Rust); e2e uses a stub site.

**`tests/preview/devserver_token.rs`**

- `each_start_injects_a_fresh_token_and_resolves_the_endpoint`: `ContentEndpoint` in `wails/server/adapters.go` is untested.

**`tests/preview/managed_git.rs`**

- `a_preview_snapshot_build_runs_only_managed_git`: Go calls `Build()` with a fake git; no whole-daemon run through `/api/changes/update` and conflict previews checks that no git ran from `PATH`.

**`tests/preview/preview.rs`**

- `the_app_learns_the_origin_from_the_api`: No test checks the 401 on `/api/projects/{id}/preview` without auth.

**`tests/projects/managed_git.rs`**

- `on_sigterm_the_daemon_waits_for_the_identity_scan_git_it_started`: Only the platform-level wait is tested, not the daemon waiting on SIGTERM.

**`tests/projects/projects.rs`**

- `failed_quarantine_blocks_writes_and_keeps_corrupt_file`: Go checks `InitError` but not that the server refuses to start when it is set.
- `real_npm_install_and_site_builds`: Real npm install, `npm ci` and build (`#[ignore]` in Rust).
- `branch_protection_doc_ships_with_the_daemon`: e2e checks status and text; not the `text/plain; charset=utf-8` type or that the body starts with the heading.

**`tests/settings/managed_git.rs`**

- All 11 tests: Only parts are tested: no end-to-end download, `git_not_ready`, then launcher run; 2 of 12 helpers checked for `git_not_ready`; dev-server `PATH` after git or Node installs, Node download request, git `downloadBytes`, git left out of providers, status during or after a failed update, and runtimes `git` null on Linux or with no pinned git are unchecked.

**`tests/settings/setup_status.rs`**

- `a_saved_github_session_counts_as_signed_in`: The Go test uses a fake GitHub that always says signed in; a saved `github.json` making `githubSignedIn` true is unchecked.

## Rows

### `tests/ (top level)`

| Rust test | Covered by | Ported to |
|---|---|---|
| tests/architecture.rs::domain_has_no_io_or_framework_deps | | ported to `wails/architecture_test.go::TestArchitectureRules`; `wails/architecture_test.go::TestArchitectureHoldsForWails` (slice 3: issue #363, PR #373; F5.1) |
| tests/architecture.rs::application_depends_only_on_domain | n/a: Go has no application layer; the domain rule (platform imports no module) is F5.1, slice 3 (#363) | |
| tests/architecture.rs::interfaces_do_not_reach_into_infrastructure_internals | n/a: Go has no interfaces layer; wiring stays in the composers by F5.2, slice 3 (#363) | |
| tests/architecture.rs::composition_is_the_router_entry_point | | ported to `wails/architecture_test.go::TestArchitectureRules`; `wails/architecture_test.go::TestArchitectureHoldsForWails` (slice 3: issue #363, PR #373; F5.2) |
| tests/architecture.rs::domain_owns_error_code | | ported to `wails/architecture_test.go::TestArchitectureRules`; `wails/architecture_test.go::TestArchitectureHoldsForWails` (slice 3: issue #363, PR #373; F5.4) |
| tests/architecture.rs::only_git_rs_starts_git | | ported to `wails/architecture_test.go::TestArchitectureRules`; `wails/architecture_test.go::TestArchitectureHoldsForWails` (slice 3: issue #363, PR #373; F5.3) |
| tests/architecture.rs::the_git_spawn_check_catches_every_spelling_and_skips_test_code | | ported to `wails/architecture_test.go::TestArchitectureRules`; `wails/architecture_test.go::TestArchitectureHoldsForWails` (slice 3: issue #363, PR #373; F5.3) |
| tests/architecture.rs::the_shim_exception_is_still_there | n/a: Go needs no shim exception; the shim's `syscall.Exec` matches neither form F5.3 checks (plan, slice 3) | |
| tests/ctl.rs::every_ctl_route_refuses_without_a_live_chat | | ported to `wails/server/ctl_port_test.go::TestEveryCtlRouteRefusesWithoutALiveChat` |
| tests/ctl.rs::ctl_rejects_a_malformed_body | covered by `wails/preview/ctl_test.go::TestCtlPreviewStatusAndRefresh` | |
| tests/ctl.rs::ctl_skips_daemon_token_auth_but_still_needs_the_hook_token | | ported to `wails/server/ctl_port_test.go::TestCtlSkipsDaemonTokenAuthButStillNeedsTheHookToken` |
| tests/ctl.rs::preview_status_reports_devserver_port_and_path | | ported to `wails/preview/ctl_port_test.go::TestPreviewStatusReportsDevserverPortAndPath` |
| tests/ctl.rs::preview_status_of_unknown_project_is_enoent | | ported to `wails/preview/ctl_port_test.go::TestPreviewStatusOfAnUnknownProjectIsEnoent` |
| tests/ctl.rs::change_status_on_main_has_no_active_change | | ported to `wails/server/ctl_port_test.go::TestChangeStatusOnMainHasNoActiveChange` |
| tests/ctl.rs::change_status_reports_active_change_and_unsaved_edits | | ported to `wails/server/ctl_port_test.go::TestChangeStatusReportsActiveChangeAndUnsavedEdits` |
| tests/ctl.rs::refresh_routes_emit_ui_events_when_authorized | | ported to `wails/server/ctl_port_test.go::TestRefreshRoutesEmitUIEventsWhenAuthorized` |
| tests/ctl.rs::screenshot_outside_an_agent_session_prints_one_sentence_and_fails | covered by `wails/cmd/orso/main_test.go::TestScreenshotOutsideAnAgentSessionPrintsOneSentenceAndFails` | |
| tests/ctl.rs::screenshot_prints_one_pretty_json_object_and_exits_zero | covered by `wails/cmd/orso/main_test.go::TestScreenshotPrintsOnePrettyJSONObjectAndExitsZero`; `e2e/specs/preview/ctl-screenshot.spec.ts › an agent gets a PNG of the home page at desktop size` | |
| tests/git_shim.rs::checkout_is_blocked_without_the_allow_env | covered by `wails/cmd/orso/main_test.go::TestCheckoutIsBlockedWithoutTheAllowEnv` | |
| tests/git_shim.rs::head_moving_forms_are_blocked | covered by `wails/cmd/orso/main_test.go::TestHeadMovingFormsAreBlocked` | |
| tests/git_shim.rs::non_checkout_commands_pass_through | covered by `wails/cmd/orso/main_test.go::TestNonCheckoutCommandsPassThrough` | |
| tests/git_shim.rs::path_only_checkout_does_not_move_head_and_passes_through | covered by `wails/cmd/orso/main_test.go::TestPathOnlyCheckoutDoesNotMoveHeadAndPassesThrough` | |
| tests/git_shim.rs::checkout_is_allowed_with_the_allow_env | covered by `wails/cmd/orso/main_test.go::TestCheckoutIsAllowedWithTheAllowEnv` | |
| tests/git_shim.rs::exit_code_and_stdout_pass_through_faithfully | covered by `wails/cmd/orso/main_test.go::TestExitCodeAndStdoutPassThroughFaithfully` | |
| tests/git_shim.rs::switch_without_arguments_is_not_head_moving | covered by `wails/cmd/orso/main_test.go::TestSwitchWithoutArgumentsIsNotHeadMoving` | |
| tests/git_shim.rs::chat_agent_env_sets_real_git_and_prepends_the_shim | | ported to `wails/server/managedgit_port_test.go::TestAChatAgentsEnvSetsRealGitAndPrependsTheShim` |
| tests/git_shim.rs::the_assistants_git_status_and_commit_run_the_managed_git | covered by `e2e/specs/settings/no-system-git.spec.ts › onboarding, the starter and an assistant commit never run a git from PATH` | |
| tests/git_shim.rs::the_shim_execs_the_managed_git_launcher_not_the_first_git_on_path | covered by `wails/cmd/orso/main_test.go::TestNonCheckoutCommandsPassThrough`; `wails/gitshim/gitshim_test.go::TestRealGitSkipsTheShimAndBareNames` | |
| tests/git_shim.rs::a_chats_path_has_the_shim_first_then_managed_git_before_usr_bin | covered by `wails/assistant/managedgit_test.go::TestChildPathPutsTheGitLauncherFolderOnPathNeverGitsBin` | |
| tests/git_shim.rs::npm_install_and_the_dev_server_find_managed_git_before_usr_bin | | ported to `wails/server/managedgit_port_test.go::TestNpmInstallAndTheDevServerFindManagedGitBeforeUsrBin` |
| tests/health.rs::health_over_real_socket_returns_200_json | covered by `wails/server/server_test.go::TestHealthOverRealSocketReturns200JSON` | |
| tests/health.rs::health_returns_ok_json_with_version | covered by `wails/server/server_test.go::TestHealthOverRealSocketReturns200JSON` | |
| tests/health.rs::health_needs_no_auth_even_when_auth_enabled | covered by `wails/server/server_test.go::TestHealthNeedsNoAuthEvenWhenAuthEnabled` | |
| tests/health.rs::unknown_route_uses_error_envelope | covered by `wails/server/server_test.go::TestUnknownRouteUsesErrorEnvelope` | |
| tests/health.rs::protected_route_without_token_is_unauth_envelope | covered by `wails/server/server_test.go::TestProtectedRouteWithoutTokenIsUnauthEnvelope` | |
| tests/health.rs::bearer_token_is_accepted | covered by `wails/server/server_test.go::TestBearerTokenIsAcceptedAndAWrongOneRejected`; `wails/platform/auth_test.go::TestBearerTokenIsAccepted` | |
| tests/health.rs::wrong_bearer_token_is_rejected | covered by `wails/server/server_test.go::TestBearerTokenIsAcceptedAndAWrongOneRejected`; `wails/platform/auth_test.go::TestWrongBearerTokenIsRejected` | |
| tests/health.rs::query_token_sets_session_cookie_and_cookie_authenticates | covered by `wails/server/server_test.go::TestTokenLinkOnRootSetsSessionCookieAndCookieAuthenticates`; `wails/platform/auth_test.go::TestQueryTokenSetsSessionCookieAndCookieAuthenticates` | |
| tests/health.rs::foreign_host_header_is_rejected | covered by `wails/platform/auth_test.go::TestForeignHostHeaderIsRejected`; `wails/server/server_test.go::TestHostAllowlistStillAppliesToTheShellAndHealth` | |
| tests/health.rs::configured_origin_host_is_allowed | covered by `wails/platform/auth_test.go::TestConfiguredOriginHostIsAllowed`; `wails/server/server_test.go::TestHostAllowlistStillAppliesToTheShellAndHealth` | |
| tests/health.rs::post_health_uses_error_envelope | covered by `wails/server/server_test.go::TestPostHealthUsesErrorEnvelope` | |
| tests/health.rs::missing_host_is_rejected_even_for_health | covered by `wails/platform/auth_test.go::TestMissingHostIsRejectedEvenForHealth` | |
| tests/health.rs::non_utf8_host_is_rejected | covered by `wails/platform/auth_test.go::TestNonUTF8HostIsRejected` | |
| tests/health.rs::malformed_hosts_are_rejected | covered by `wails/platform/auth_test.go::TestMalformedHostsAreRejected` | |
| tests/health.rs::cli_rejects_token_with_reserved_characters | covered by `wails/cmd/orso/main_test.go::TestCLIRejectsTokenWithReservedCharacters` | |
| tests/health.rs::serve_rejects_invalid_token_in_config | covered by `wails/cmd/orso/main_test.go::TestServeRejectsInvalidTokenInConfig` | |
| tests/static.rs::shell_is_public_but_api_and_preview_still_require_a_token | covered by `wails/server/server_test.go::TestShellIsPublicButAPIAndPreviewStillRequireAToken`; `wails/static/static_test.go::TestPublicShellAllowlistIsExplicit` | |
| tests/static.rs::paths_outside_the_shell_allowlist_require_a_token | covered by `wails/static/static_test.go::TestPublicShellAllowlistIsExplicit`; `wails/platform/auth_test.go::TestProtectedRouteWithoutTokenIsUnauthEnvelope`; `wails/platform/auth_test.go::TestBearerTokenIsAccepted` | |
| tests/static.rs::public_shell_allowlist_is_explicit | covered by `wails/static/static_test.go::TestPublicShellAllowlistIsExplicit` | |
| tests/static.rs::root_serves_index_html_without_a_token_and_never_caches_it | covered by `wails/static/static_test.go::TestRootServesIndexHTMLAndNeverCachesIt`; `wails/server/server_test.go::TestShellIsPublicButAPIAndPreviewStillRequireAToken` | |
| tests/static.rs::token_link_on_root_sets_session_cookie | covered by `wails/server/server_test.go::TestTokenLinkOnRootSetsSessionCookieAndCookieAuthenticates`; `wails/platform/auth_test.go::TestQueryTokenSetsSessionCookieAndCookieAuthenticates` | |
| tests/static.rs::pwa_files_are_served_with_right_types_and_cache_policy | covered by `wails/static/static_test.go::TestPWAFilesAreServedWithRightTypesAndCachePolicy` | |
| tests/static.rs::fingerprinted_assets_are_immutable_and_support_etag | covered by `wails/static/static_test.go::TestFingerprintedAssetsAreImmutableAndSupportETag` | |
| tests/static.rs::client_routes_fall_back_to_index_but_missing_files_and_daemon_paths_404 | covered by `wails/static/static_test.go::TestClientRoutesFallBackToIndexButMissingFilesAndDaemonPaths404` | |
| tests/static.rs::host_allowlist_still_applies_to_the_shell | covered by `wails/server/server_test.go::TestHostAllowlistStillAppliesToTheShellAndHealth` | |
| tests/static.rs::content_editor_template_files_are_embedded | covered by `wails/static/static_test.go::TestContentEditorTemplateFilesAreEmbedded` | |

### `tests/changes/`

| Rust test | Covered by | Ported to |
|---|---|---|
| tests/changes/change_guard.rs::require_change_blocks_github_on_main_allows_local_and_branches | covered by `wails/changes/remote_test.go::TestRequireChangeBlocksGithubOnMainAllowsLocalAndBranches` | |
| tests/changes/change_guard.rs::checkpoint_guard_blocks_main_for_github_via_require_change | covered by `wails/changes/remote_test.go::TestCheckpointGuardBlocksMainForGithubViaRequireChange` | |
| tests/changes/changes.rs::create_suffixes_on_collision | covered by `wails/changes/changes_test.go::TestCreateSuffixesOnCollision` | |
| tests/changes/changes.rs::create_works_without_origin | covered by `wails/changes/changes_test.go::TestCreateWorksWithoutOrigin` | |
| tests/changes/changes.rs::create_carries_edits_from_main_but_refuses_from_another_change | covered by `wails/changes/changes_test.go::TestCreateCarriesEditsFromMainButRefusesFromAnotherChange` | |
| tests/changes/changes.rs::create_fetches_main_first | covered by `wails/changes/changes_test.go::TestCreateFetchesMainFirst` | |
| tests/changes/changes.rs::create_from_local_main_when_dirty_edits_clash_with_origin | covered by `wails/changes/changes_test.go::TestCreateFromLocalMainWhenDirtyEditsClashWithOrigin` | |
| tests/changes/changes.rs::active_returns_branch_and_title | covered by `wails/changes/changes_test.go::TestActiveReturnsBranchAndTitle` | |
| tests/changes/changes.rs::list_open_content_branches_newest_first | covered by `wails/changes/changes_test.go::TestListOpenContentBranchesNewestFirst` | |
| tests/changes/changes.rs::switch_checks_out_and_refuses_dirty | covered by `wails/changes/changes_test.go::TestSwitchChecksOutAndRefusesDirty` | |
| tests/changes/changes.rs::switch_from_dirty_main_says_discard_not_checkpoint | covered by `wails/changes/changes_test.go::TestSwitchFromDirtyMainSaysDiscardNotCheckpoint` | |
| tests/changes/changes.rs::has_edits_only_once_the_change_differs_from_main | covered by `wails/changes/changes_test.go::TestHasEditsOnlyOnceTheChangeDiffersFromMain` | |
| tests/changes/changes.rs::has_edits_ignores_merges_of_main | covered by `wails/changes/changes_test.go::TestHasEditsIgnoresMergesOfMain` | |
| tests/changes/changes.rs::has_edits_without_origin_compares_with_local_main | covered by `wails/changes/changes_test.go::TestHasEditsWithoutOriginComparesWithLocalMain` | |
| tests/changes/changes.rs::http_edits_reports_whether_the_change_differs_from_main | covered by `wails/changes/changes_test.go::TestHTTPEditsReportsWhetherTheChangeDiffersFromMain` | |
| tests/changes/changes.rs::push_sends_branch_to_origin | covered by `wails/changes/remote_test.go::TestPushSendsBranchToOrigin` | |
| tests/changes/changes.rs::integrate_remote_merges_a_teammates_commits_into_the_change | covered by `wails/changes/remote_test.go::TestIntegrateRemoteMergesATeammatesCommitsIntoTheChange` | |
| tests/changes/changes.rs::integrate_remote_fast_forwards_a_change_with_no_local_work | covered by `wails/changes/remote_test.go::TestIntegrateRemoteFastForwardsAChangeWithNoLocalWork` | |
| tests/changes/changes.rs::integrate_remote_reports_a_conflict_and_leaves_the_change_alone | covered by `wails/changes/remote_test.go::TestIntegrateRemoteReportsAConflictAndLeavesTheChangeAlone` | |
| tests/changes/changes.rs::integrate_remote_is_a_no_op_before_the_first_push | covered by `wails/changes/remote_test.go::TestIntegrateRemoteIsANoOpBeforeTheFirstPush` | |
| tests/changes/changes.rs::http_create_and_active | covered by `wails/changes/changes_test.go::TestHTTPCreateAndActive` | |
| tests/changes/changes.rs::http_status_is_null_without_a_github_remote | covered by `wails/changes/remote_test.go::TestHTTPStatusIsNullWithoutAGithubRemote` | |
| tests/changes/changes.rs::http_sync_is_not_needed_when_main_is_already_latest | covered by `wails/changes/remote_test.go::TestHTTPSyncIsNotNeededWhenMainIsAlreadyLatest` | |
| tests/changes/changes.rs::http_ready_only_accepts_this_projects_changes | covered by `wails/changes/remote_test.go::TestHTTPReadyDraftPublishOnlyAcceptThisProjectsChanges` | |
| tests/changes/changes.rs::http_draft_only_accepts_this_projects_changes | covered by `wails/changes/remote_test.go::TestHTTPReadyDraftPublishOnlyAcceptThisProjectsChanges` | |
| tests/changes/changes.rs::http_publish_only_accepts_this_projects_changes | covered by `wails/changes/remote_test.go::TestHTTPReadyDraftPublishOnlyAcceptThisProjectsChanges` | |
| tests/changes/changes_cleanup.rs::cleanup_refuses_unmerged_branch | covered by `wails/changes/cleanup_test.go::TestCleanupRefusesUnmergedBranch` | |
| tests/changes/changes_cleanup.rs::cleanup_fast_forwards_main_and_deletes_only_the_local_branch | covered by `wails/changes/cleanup_test.go::TestCleanupFastForwardsMainAndDeletesOnlyTheLocalBranch` | |
| tests/changes/changes_cleanup.rs::cleanup_trusts_a_merged_pr_for_squash_merges | covered by `wails/changes/cleanup_test.go::TestCleanupTrustsAMergedPRForSquashMerges` | |
| tests/changes/changes_cleanup.rs::cleanup_after_get_latest_on_a_squash_merged_change | covered by `wails/changes/cleanup_test.go::TestCleanupAfterGetLatestOnASquashMergedChange` | |
| tests/changes/changes_cleanup.rs::cleanup_refuses_edits_after_get_latest_on_a_squash_merged_change | covered by `wails/changes/cleanup_test.go::TestCleanupRefusesEditsAfterGetLatestOnASquashMergedChange` | |
| tests/changes/changes_cleanup.rs::cleanup_keeps_the_branch_when_main_cannot_fast_forward | covered by `wails/changes/cleanup_test.go::TestCleanupKeepsTheBranchWhenMainCannotFastForward` | |
| tests/changes/changes_cleanup.rs::cleanup_refuses_dirty_tree_and_non_change_branches | covered by `wails/changes/cleanup_test.go::TestCleanupRefusesDirtyTreeAndNonChangeBranches` | |
| tests/changes/changes_cleanup.rs::cleanup_refuses_edits_made_after_the_pr_merged | covered by `wails/changes/cleanup_test.go::TestCleanupRefusesEditsMadeAfterThePRMerged` | |
| tests/changes/changes_cleanup.rs::cleanup_refuses_edits_made_after_the_merge_without_github | covered by `wails/changes/cleanup_test.go::TestCleanupRefusesEditsMadeAfterTheMergeWithoutGithub` | |
| tests/changes/changes_cleanup.rs::cleanup_ignores_a_merged_pr_from_an_earlier_change_with_the_same_name | covered by `wails/changes/cleanup_test.go::TestCleanupIgnoresAMergedPRFromAnEarlierChangeWithTheSameName` | |
| tests/changes/changes_cleanup.rs::create_avoids_names_still_on_origin | covered by `wails/changes/cleanup_test.go::TestCreateAvoidsNamesStillOnOrigin` | |
| tests/changes/changes_cleanup.rs::pr_matches_the_tip_or_its_ancestors_only | covered by `wails/changes/cleanup_test.go::TestPRMatchesTheTipOrItsAncestorsOnly` | |
| tests/changes/changes_cleanup.rs::cleanup_refuses_a_change_without_commits_of_its_own | covered by `wails/changes/cleanup_test.go::TestCleanupRefusesAChangeWithoutCommitsOfItsOwn` | |
| tests/changes/changes_cleanup.rs::cleanup_needs_github_only_when_git_cannot_tell | covered by `wails/changes/cleanup_test.go::TestCleanupNeedsGithubOnlyWhenGitCannotTell` | |
| tests/changes/changes_cleanup.rs::cleanup_without_reaching_origin | covered by `wails/changes/cleanup_test.go::TestCleanupWithoutReachingOrigin` | |
| tests/changes/changes_cleanup.rs::cleanup_keeps_a_remote_branch_someone_pushed_to_since | covered by `wails/changes/cleanup_test.go::TestCleanupKeepsARemoteBranchSomeonePushedToSince` | |
| tests/changes/changes_cleanup.rs::discard_deletes_an_unpublished_change_and_returns_to_main | covered by `wails/changes/cleanup_test.go::TestDiscardDeletesAnUnpublishedChangeAndItsRemoteBranch` | |
| tests/changes/changes_cleanup.rs::discard_another_change_stays_put | covered by `wails/changes/changes_test.go::TestDiscardAnotherChangeStaysPut` | |
| tests/changes/changes_cleanup.rs::discard_refuses_non_changes_and_a_dirty_checked_out_change | covered by `wails/changes/changes_test.go::TestDiscardRefusesNonChangesAndADirtyCheckedOutChange` | |
| tests/changes/changes_cleanup.rs::http_cleanup_route | covered by `wails/changes/cleanup_test.go::TestHTTPCleanupRoute` | |
| tests/changes/changes_cleanup.rs::http_cleanup_checks_locally_before_asking_github | covered by `wails/changes/cleanup_test.go::TestHTTPCleanupChecksLocallyBeforeAskingGithub` | |
| tests/changes/changes_cleanup.rs::http_cleanup_surfaces_github_errors_and_times_out | covered by `wails/changes/cleanup_test.go::TestHTTPCleanupSurfacesGithubErrorsAndTimesOut` | |
| tests/changes/changes_cleanup.rs::http_cleanup_deletes_the_branch_its_merged_pr_describes | covered by `wails/changes/cleanup_test.go::TestHTTPCleanupDeletesTheBranchItsMergedPRDescribes` | |
| tests/changes/changes_cleanup.rs::http_status_and_list_ignore_a_pr_for_other_commits | covered by `wails/changes/cleanup_test.go::TestHTTPStatusAndListIgnoreAPRForOtherCommits` | |
| tests/changes/changes_cleanup.rs::http_cleanup_asks_github_through_the_cli_after_a_squash_merge | | ported to `wails/server/changes_github_port_test.go::TestRealGithubHTTPCleanupAsksGithubThroughTheCLIAfterASquashMerge` |
| tests/changes/changes_cleanup.rs::http_delete_closes_the_pr_and_deletes_both_branches | covered by `wails/changes/cleanup_test.go::TestHTTPDeleteClosesThePRAndDeletesBothBranches` | |
| tests/changes/changes_cleanup.rs::http_delete_keeps_the_change_when_github_refuses_to_close_the_pr | covered by `wails/changes/cleanup_test.go::TestHTTPDeleteKeepsTheChangeWhenGithubRefusesToCloseThePR` | |
| tests/changes/changes_conflicts.rs::session_records_three_versions_without_touching_branch | covered by `wails/changes/conflicts_test.go::TestSessionRecordsThreeVersionsWithoutTouchingBranch` | |
| tests/changes/changes_conflicts.rs::choice_keeps_clean_incoming_edits_and_finish_authors_merge | covered by `wails/changes/conflicts_test.go::TestChoiceKeepsCleanIncomingEditsAndFinishAuthorsMerge` | |
| tests/changes/changes_conflicts.rs::both_combines_each_conflict_region_once_and_abandon_changes_nothing | covered by `wails/changes/conflicts_test.go::TestBothCombinesEachConflictRegionOnceAndAbandonChangesNothing` | |
| tests/changes/changes_conflicts.rs::binary_conflict_rejects_both_and_stale_tip_rejects_finish | covered by `wails/changes/conflicts_test.go::TestBinaryConflictRejectsBothAndStaleTipRejectsFinish` | |
| tests/changes/changes_conflicts.rs::advance_branch_refuses_moved_tip | covered by `wails/changes/conflicts_test.go::TestAdvanceBranchRefusesMovedTip` | |
| tests/changes/changes_conflicts.rs::binary_choice_preserves_exact_bytes | covered by `wails/changes/conflicts_test.go::TestBinaryChoicePreservesExactBytes` | |
| tests/changes/changes_conflicts.rs::latest_choice_uses_latest_file_mode | covered by `wails/changes/conflicts_test.go::TestLatestChoiceUsesLatestFileMode` | |
| tests/changes/changes_conflicts.rs::deletion_conflict_can_keep_deleted_or_modified_file | covered by `wails/changes/conflicts_test.go::TestDeletionConflictCanKeepDeletedOrModifiedFile` | |
| tests/changes/changes_conflicts.rs::sessions_on_different_branches_coexist | covered by `wails/changes/conflicts_test.go::TestSessionsOnDifferentBranchesCoexist` | |
| tests/changes/changes_conflicts.rs::finish_checks_result_build_even_when_preview_was_never_opened | covered by `wails/changes/conflicts_test.go::TestFinishChecksResultBuildEvenWhenPreviewWasNeverOpened` | |
| tests/changes/changes_conflicts.rs::conflict_api_lists_choices_and_finishes_only_its_project | covered by `wails/changes/conflicts_test.go::TestConflictAPIListsChoicesAndFinishesOnlyItsProject` | |
| tests/changes/changes_leave.rs::leave_checks_out_main_and_keeps_the_change_branch | covered by `wails/changes/changes_test.go::TestLeaveChecksOutMainAndKeepsTheChangeBranch` | |
| tests/changes/changes_leave.rs::leave_is_a_no_op_when_already_on_main | covered by `wails/changes/remote_test.go::TestLeaveIsANoOpWhenAlreadyOnMain` | |
| tests/changes/changes_leave.rs::leave_refuses_a_dirty_tree | covered by `wails/changes/changes_test.go::TestLeaveRefusesADirtyTree` | |
| tests/changes/changes_leave.rs::http_leave_route | covered by `wails/changes/changes_test.go::TestHTTPLeaveRoute` | |
| tests/changes/conflict_preview.rs::distinct_snapshots_assets_invalid_build_and_cleanup | | ported to `wails/server/changes_preview_port_test.go::TestRealBuildDistinctSnapshotsAssetsInvalidBuildAndCleanup` |
| tests/changes/conflict_preview.rs::missing_dependencies_keep_text_flow_available | covered by `wails/changes/preview_test.go::TestMissingDependenciesKeepTextFlowAvailable` | |
| tests/changes/conflict_preview.rs::each_snapshot_is_served_at_the_root_of_its_own_origin | | ported to `wails/server/changes_preview_port_test.go::TestRealOriginEachSnapshotIsServedAtTheRootOfItsOwnOrigin` |
| tests/changes/default_branch.rs::default_branch_is_what_origin_head_names | covered by `wails/changes/default_branch_test.go::TestDefaultBranchIsWhatOriginHeadNames` | |
| tests/changes/default_branch.rs::default_branch_is_main_without_origin_head | covered by `wails/changes/default_branch_test.go::TestDefaultBranchIsMainWithoutOriginHead` | |
| tests/changes/default_branch.rs::a_task_starts_from_the_latest_origin_master | covered by `wails/changes/default_branch_test.go::TestATaskStartsFromTheLatestOriginMaster` | |
| tests/changes/default_branch.rs::edits_on_master_move_into_a_new_task | covered by `wails/changes/default_branch_test.go::TestEditsOnMasterMoveIntoANewTask` | |
| tests/changes/default_branch.rs::master_is_the_live_site_and_never_a_task | covered by `wails/changes/default_branch_test.go::TestMasterIsTheLiveSiteAndNeverATask` | |
| tests/changes/default_branch.rs::a_task_merged_into_master_leaves_the_list | covered by `wails/changes/default_branch_test.go::TestATaskMergedIntoMasterLeavesTheList` | |
| tests/changes/default_branch.rs::leaving_a_task_checks_out_master | covered by `wails/changes/default_branch_test.go::TestLeavingATaskChecksOutMaster` | |
| tests/changes/default_branch.rs::discarding_the_checked_out_task_lands_on_master | covered by `wails/changes/default_branch_test.go::TestDiscardingTheCheckedOutTaskLandsOnMaster` | |
| tests/changes/default_branch.rs::branch_diff_compares_against_origin_master | covered by `wails/changes/default_branch_test.go::TestBranchDiffComparesAgainstOriginMaster` | |
| tests/changes/default_branch.rs::has_edits_compares_against_origin_master | covered by `wails/changes/default_branch_test.go::TestHasEditsComparesAgainstOriginMaster` | |
| tests/changes/default_branch.rs::get_latest_brings_master_into_master_and_every_task | covered by `wails/changes/default_branch_test.go::TestGetLatestBringsMasterIntoMasterAndEveryTask` | |
| tests/changes/default_branch.rs::cleanup_of_a_merged_task_returns_to_the_updated_master | covered by `wails/changes/default_branch_test.go::TestCleanupOfAMergedTaskReturnsToTheUpdatedMaster` | |
| tests/changes/default_branch.rs::reviewing_a_change_fetches_and_diffs_against_origin_master | covered by `wails/review/default_branch_test.go::TestReviewingAChangeFetchesAndDiffsAgainstOriginMaster` | |
| tests/changes/default_branch.rs::a_repo_without_origin_still_uses_main | covered by `wails/changes/default_branch_test.go::TestARepoWithoutOriginStillUsesMain` | |
| tests/changes/default_branch.rs::routes_name_master_as_the_live_branch | | ported to `wails/server/changes_github_port_test.go::TestRealGithubRoutesNameMasterAsTheLiveBranch` |
| tests/changes/default_branch.rs::a_template_project_lists_main_as_the_live_branch | covered by `wails/changes/default_branch_test.go::TestATemplateProjectListsMainAsTheLiveBranch` | |
| tests/changes/get_latest.rs::fast_forwards_main | covered by `wails/changes/latest_test.go::TestGetLatestFastForwardsMain` | |
| tests/changes/get_latest.rs::leaving_checkout_skips_the_active_change_and_tolerates_dirty_tree | covered by `wails/changes/latest_test.go::TestGetLatestLeavingCheckoutSkipsTheActiveChangeAndToleratesDirtyTree` | |
| tests/changes/get_latest.rs::merges_main_into_each_change_as_the_user | covered by `wails/changes/latest_test.go::TestGetLatestMergesMainIntoEachChangeAsTheUser` | |
| tests/changes/get_latest.rs::already_up_to_date_is_a_no_op | covered by `wails/changes/latest_test.go::TestGetLatestAlreadyUpToDateIsANoOp` | |
| tests/changes/get_latest.rs::refuses_uncommitted_changes | covered by `wails/changes/latest_test.go::TestGetLatestRefusesUncommittedChanges` | |
| tests/changes/get_latest.rs::conflicting_changes_are_reported_and_left_untouched | covered by `wails/changes/latest_test.go::TestGetLatestConflictingChangesAreReportedAndLeftUntouched` | |
| tests/changes/get_latest.rs::local_only_project_merges_local_main | covered by `wails/changes/latest_test.go::TestGetLatestLocalOnlyProjectMergesLocalMain` | |
| tests/changes/get_latest.rs::http_update_route | covered by `wails/changes/latest_test.go::TestHTTPUpdateRoute` | |
| tests/changes/get_latest.rs::fetch_uses_the_auth_env | covered by `wails/changes/latest_test.go::TestGetLatestFetchUsesTheAuthEnv` | |
| tests/changes/get_latest.rs::failure_while_applying_leaves_every_ref_untouched | covered by `wails/changes/latest_test.go::TestGetLatestFailureWhileApplyingLeavesEveryRefUntouched` | |
| tests/changes/get_latest.rs::refuses_when_an_untracked_file_is_in_the_way | covered by `wails/changes/latest_test.go::TestGetLatestRefusesWhenAnUntrackedFileIsInTheWay` | |
| tests/changes/get_latest.rs::diverged_main_is_kept_and_changes_get_github_main | covered by `wails/changes/latest_test.go::TestGetLatestDivergedMainIsKeptAndChangesGetGithubMain` | |
| tests/changes/get_latest.rs::get_latest_brings_squash_merged_work_into_the_other_changes | covered by `wails/changes/latest_test.go::TestGetLatestBringsSquashMergedWorkIntoTheOtherChanges` | |
| tests/changes/get_latest.rs::needs_latest_is_false_when_nothing_would_move | covered by `wails/changes/latest_test.go::TestNeedsLatestIsFalseWhenNothingWouldMove` | |
| tests/changes/get_latest.rs::needs_latest_when_remote_main_moved | covered by `wails/changes/latest_test.go::TestNeedsLatestWhenRemoteMainMoved` | |
| tests/changes/get_latest.rs::needs_latest_when_a_change_missed_local_main | covered by `wails/changes/latest_test.go::TestNeedsLatestWhenAChangeMissedLocalMain` | |
| tests/changes/get_latest.rs::tip_is_only_matches_the_branch_head | covered by `wails/changes/latest_test.go::TestTipIsOnlyMatchesTheBranchHead` | |
| tests/changes/get_latest.rs::git_version_check | covered by `wails/changes/latest_test.go::TestGitVersionCheck` | |
| tests/changes/managed_git.rs::a_sync_and_a_conflict_preview_run_only_managed_git | | ported to `wails/cmd/orso/managedgit_port_test.go::TestASyncAndAConflictPreviewRunOnlyManagedGit` |
| tests/changes/push_shared.rs::share_opens_a_combine_session_for_a_colliding_remote_change | covered by `wails/changes/push_shared_test.go::TestShareOpensACombineSessionForACollidingRemoteChange` | |
| tests/changes/push_shared.rs::publish_opens_a_combine_session_instead_of_failing_the_push | covered by `wails/changes/push_shared_test.go::TestPublishOpensACombineSessionInsteadOfFailingThePush` | |
| tests/changes/push_shared.rs::share_pushes_a_clean_remote_merge_without_a_session | covered by `wails/changes/push_shared_test.go::TestSharePushesACleanRemoteMergeWithoutASession` | |
| tests/changes/push_shared.rs::an_open_combine_on_one_change_does_not_block_publishing_another | covered by `wails/changes/push_shared_test.go::TestAnOpenCombineOnOneChangeDoesNotBlockPublishingAnother` | |
| tests/changes/push_shared.rs::an_open_combine_blocks_publishing_the_same_change | covered by `wails/changes/push_shared_test.go::TestAnOpenCombineBlocksPublishingTheSameChange` | |
| tests/changes/remote_tasks.rs::pick_up_checks_out_a_tracking_branch_and_lists_it_as_local | covered by `wails/changes/remote_tasks_test.go::TestPickUpChecksOutATrackingBranchAndListsItAsLocal` | |
| tests/changes/remote_tasks.rs::pick_up_fetches_with_the_given_env | covered by `wails/changes/remote_tasks_test.go::TestPickUpFetchesWithTheGivenEnv` | |
| tests/changes/remote_tasks.rs::pick_up_of_a_missing_remote_branch_names_it_and_leaves_head | covered by `wails/changes/remote_tasks_test.go::TestPickUpOfAMissingRemoteBranchNamesItAndLeavesHead` | |
| tests/changes/remote_tasks.rs::pick_up_refuses_a_dirty_tree_before_fetching | covered by `wails/changes/remote_tasks_test.go::TestPickUpRefusesADirtyTreeBeforeFetching` | |
| tests/changes/remote_tasks.rs::pick_up_refuses_a_non_task_branch | covered by `wails/changes/remote_tasks_test.go::TestPickUpRefusesANonTaskBranch` | |
| tests/changes/remote_tasks.rs::list_adds_a_remote_row_for_each_task_pr_with_no_local_branch | | ported to `wails/server/changes_remote_port_test.go::TestRealGithubListAddsARemoteRowForEachTaskPRWithNoLocalBranch` |
| tests/changes/remote_tasks.rs::list_without_github_answers_lists_local_tasks_only_and_no_error | covered by `wails/changes/remote_tasks_test.go::TestListWithoutGithubAnswersListsLocalTasksOnlyAndNoError` | |
| tests/changes/remote_tasks.rs::list_of_a_project_not_on_github_has_no_remote_rows | covered by `wails/changes/remote_tasks_test.go::TestListOfAProjectNotOnGithubHasNoRemoteRows` | |
| tests/changes/remote_tasks.rs::switch_remote_picks_up_the_head_of_an_open_task_pr | covered by `wails/changes/remote_tasks_test.go::TestSwitchRemotePicksUpTheHeadOfAnOpenTaskPR` | |
| tests/changes/remote_tasks.rs::switch_remote_fetches_with_the_signed_in_token | | ported to `wails/server/changes_remote_port_test.go::TestRealGithubSwitchRemoteFetchesWithTheSignedInToken` |
| tests/changes/remote_tasks.rs::switch_remote_refuses_anything_but_an_open_task_pr_head | covered by `wails/changes/remote_tasks_test.go::TestSwitchRemoteRefusesAnythingButAnOpenTaskPRHead` | |
| tests/changes/remote_tasks.rs::is_task_branch_is_content_or_a_marked_branch_never_main | covered by `wails/changes/remote_tasks_test.go::TestIsTaskBranchIsContentOrAMarkedBranchNeverMain` | |
| tests/changes/remote_tasks.rs::pick_up_of_a_non_content_branch_marks_it_as_the_active_task | covered by `wails/changes/remote_tasks_test.go::TestPickUpOfANonContentBranchMarksItAsTheActiveTask` | |
| tests/changes/remote_tasks.rs::active_on_a_marked_branch_is_the_task_without_github | covered by `wails/changes/remote_tasks_test.go::TestActiveOnAMarkedBranchIsTheTaskWithoutGithub` | |
| tests/changes/remote_tasks.rs::list_shows_marked_branches_and_unmarks_one_whose_tip_is_in_main | covered by `wails/changes/remote_tasks_test.go::TestListShowsMarkedBranchesAndUnmarksOneWhoseTipIsInMain` | |
| tests/changes/remote_tasks.rs::push_sends_a_marked_branch_and_refuses_an_unmarked_one | covered by `wails/changes/remote_tasks_test.go::TestPushSendsAMarkedBranchAndRefusesAnUnmarkedOne` | |
| tests/changes/remote_tasks.rs::get_latest_and_delete_leave_a_marked_branch_alone | covered by `wails/changes/remote_tasks_test.go::TestGetLatestAndDeleteLeaveAMarkedBranchAlone` | |
| tests/changes/remote_tasks.rs::list_offers_prs_with_the_projects_labels_on_any_branch | | ported to `wails/server/changes_remote_port_test.go::TestRealGithubListOffersPRsWithTheProjectsLabelsOnAnyBranch` |
| tests/changes/remote_tasks.rs::list_with_no_labels_offers_content_heads_only | | ported to `wails/server/changes_remote_port_test.go::TestRealGithubListWithNoLabelsOffersContentHeadsOnly` |
| tests/changes/remote_tasks.rs::switch_remote_picks_up_a_labelled_pr_on_any_branch | | ported to `wails/server/changes_remote_port_test.go::TestRealGithubSwitchRemotePicksUpALabelledPROnAnyBranch` |
| tests/changes/remote_tasks.rs::switch_refuses_an_unmarked_branch_and_main | covered by `wails/changes/remote_tasks_test.go::TestSwitchRefusesAnUnmarkedBranchAndMain` | |
| tests/changes/remote_tasks.rs::list_unmarks_a_picked_up_branch_whose_pr_is_no_longer_a_task | covered by `wails/changes/remote_tasks_test.go::TestListUnmarksAPickedUpBranchWhosePRIsNoLongerATask` | |
| tests/changes/remote_tasks.rs::switch_remote_refuses_a_branch_whose_pr_lacks_the_projects_labels | | ported to `wails/server/changes_remote_port_test.go::TestRealGithubSwitchRemoteRefusesABranchWhosePRLacksTheProjectsLabels` |
| tests/changes/remote_tasks.rs::share_never_opens_a_conflict_to_resolve_on_a_picked_up_branch | covered by `wails/changes/remote_tasks_test.go::TestShareNeverOpensAConflictToResolveOnAPickedUpBranch` | |
| tests/changes/remote_tasks.rs::list_offers_a_task_pr_whose_local_branch_is_not_a_task | covered by `wails/changes/remote_tasks_test.go::TestListOffersATaskPRWhoseLocalBranchIsNotATask` | |
| tests/changes/remote_tasks.rs::two_lists_at_once_both_clear_the_markers | covered by `wails/changes/remote_tasks_test.go::TestTwoListsAtOnceBothClearTheMarkers` | |
| tests/changes/remote_tasks.rs::share_pushes_a_picked_up_branch_to_its_existing_pr | covered by `wails/changes/remote_tasks_test.go::TestSharePushesAPickedUpBranchToItsExistingPR` | |
| tests/changes/remote_tasks.rs::list_returns_its_rows_when_a_marker_cannot_be_cleared | covered by `wails/changes/remote_tasks_test.go::TestListReturnsItsRowsWhenAMarkerCannotBeCleared` | |
| tests/changes/remote_tasks.rs::list_route_returns_its_rows_when_a_marker_cannot_be_cleared | covered by `wails/changes/remote_tasks_test.go::TestListRouteReturnsItsRowsWhenAMarkerCannotBeCleared` | |
| tests/changes/remote_tasks.rs::main_in_any_letter_case_is_never_a_task | | ported to `wails/server/changes_remote_port_test.go::TestRealGithubMainInAnyLetterCaseIsNeverATask`; `wails/changes/remote_tasks_test.go::TestMainInAnyLetterCaseIsNeverATask` |
| tests/changes/sync_chat.rs::start_creates_worktree_record_and_intro | covered by `wails/changes/sync_test.go::TestSyncStartCreatesWorktreeRecordAndIntro` | |
| tests/changes/sync_chat.rs::a_second_sync_for_the_same_project_is_refused | covered by `wails/changes/sync_test.go::TestASecondSyncForTheSameProjectIsRefused` | |
| tests/changes/sync_chat.rs::an_unknown_provider_is_a_bad_request | covered by `wails/changes/sync_test.go::TestAnUnknownProviderIsABadRequest` | |
| tests/changes/sync_chat.rs::a_missing_session_returns_plain_copy | covered by `wails/changes/sync_test.go::TestAMissingSessionReturnsPlainCopy` | |
| tests/changes/sync_chat.rs::missing_cli_is_unavailable | covered by `wails/changes/sync_test.go::TestMissingCLIIsUnavailable` | |
| tests/changes/sync_chat.rs::http_start_returns_a_chat_id | covered by `wails/changes/sync_test.go::TestHTTPStartReturnsAChatID` | |
| tests/changes/sync_chat.rs::http_sync_status_is_scoped_to_the_project | covered by `wails/changes/sync_test.go::TestHTTPSyncStatusIsScopedToTheProject` | |
| tests/changes/sync_chat.rs::http_end_requires_the_project_and_session | covered by `wails/changes/sync_test.go::TestHTTPEndRequiresTheProjectAndSession` | |
| tests/changes/sync_chat.rs::http_auto_route_is_gone | covered by `wails/changes/sync_test.go::TestHTTPAutoRouteIsGone` | |
| tests/changes/sync_chat.rs::http_finish_choice_abandon_blocked_while_combining | covered by `wails/changes/sync_test.go::TestHTTPFinishChoiceAbandonBlockedWhileCombining` | |
| tests/changes/sync_chat.rs::end_marks_the_chat_and_removes_the_worktree | covered by `wails/changes/sync_test.go::TestEndMarksTheChatAndRemovesTheWorktree` | |
| tests/changes/sync_chat.rs::end_cancels_forgets_and_removes | covered by `wails/changes/sync_test.go::TestEndCancelsForgetsAndRemoves`; `wails/changes/sync_test.go::TestEndMarksTheChatAndRemovesTheWorktree` | |
| tests/changes/sync_chat.rs::deleting_a_sync_chat_ends_it | | ported to `wails/server/changes_sync_port_test.go::TestRealChatDeletingASyncChatEndsIt` |
| tests/changes/sync_chat.rs::end_refuses_an_unsafe_chat_id | covered by `wails/changes/sync_test.go::TestEndRefusesAnUnsafeChatID` | |
| tests/changes/sync_chat.rs::sweep_expires_after_an_hour | covered by `wails/changes/sync_test.go::TestSweepExpiresAfterAnHour` | |
| tests/changes/sync_chat.rs::sweep_removes_orphan_worktrees | covered by `wails/changes/sync_test.go::TestSweepRemovesOrphanWorktrees` | |
| tests/changes/sync_chat.rs::recover_keeps_a_matching_worktree | covered by `wails/changes/sync_test.go::TestRecoverKeepsAMatchingWorktree` | |
| tests/changes/sync_chat.rs::recover_ends_a_broken_sync | covered by `wails/changes/sync_test.go::TestRecoverEndsABrokenSync` | |
| tests/changes/sync_chat.rs::recover_ends_a_checking_sync | covered by `wails/changes/sync_test.go::TestRecoverEndsACheckingSync` | |
| tests/changes/sync_chat.rs::post_message_after_restart_uses_the_sync_worktree | | ported to `wails/server/changes_sync_port_test.go::TestRealChatPostMessageAfterRestartUsesTheSyncWorktree` |
| tests/changes/sync_chat.rs::a_sync_chat_without_a_worktree_never_uses_the_project_checkout | | ported to `wails/server/changes_sync_port_test.go::TestRealChatASyncChatWithoutAWorktreeNeverUsesTheProjectCheckout` |
| tests/changes/sync_chat.rs::markers_leave_a_note_and_keep_working | covered by `wails/changes/sync_test.go::TestMarkersLeaveANoteAndKeepWorking` | |
| tests/changes/sync_chat.rs::agent_commit_keeps_working | covered by `wails/changes/sync_test.go::TestAgentCommitKeepsWorking` | |
| tests/changes/sync_chat.rs::draft_moved_ends | covered by `wails/changes/sync_test.go::TestDraftMovedEnds` | |
| tests/changes/sync_chat.rs::resolved_turn_builds_and_lands | covered by `wails/changes/sync_test.go::TestResolvedTurnBuildsAndLands` | |
| tests/changes/sync_chat.rs::site_in_a_folder_builds_there_and_lands | covered by `wails/changes/sync_test.go::TestSiteInAFolderBuildsThereAndLands` | |
| tests/changes/sync_chat.rs::merge_commit_excludes_node_modules_link | covered by `wails/changes/sync_test.go::TestMergeCommitExcludesNodeModulesLink` | |
| tests/changes/sync_chat.rs::build_failure_repairs_once | covered by `wails/changes/sync_test.go::TestBuildFailureRepairsOnce` | |
| tests/changes/sync_chat.rs::repair_in_a_site_folder_ignores_the_dependency_link | covered by `wails/changes/sync_test.go::TestRepairInASiteFolderIgnoresTheDependencyLink` | |
| tests/changes/sync_chat.rs::second_build_failure_ends | covered by `wails/changes/sync_test.go::TestSecondBuildFailureEnds` | |
| tests/changes/sync_chat.rs::message_during_checking_is_rejected | | ported to `wails/server/changes_sync_port_test.go::TestRealChatMessageDuringCheckingIsRejected` |
| tests/changes/sync_chat.rs::land_refuses_a_sync_that_ended_while_the_commit_was_built | covered by `wails/changes/sync_test.go::TestLandRefusesASyncThatEndedWhileTheCommitWasBuilt` | |
| tests/changes/sync_chat.rs::land_refuses_a_record_whose_tip_moved_after_the_build | covered by `wails/changes/sync_test.go::TestLandRefusesARecordWhoseTipMovedAfterTheBuild` | |
| tests/changes/sync_chat.rs::decision_line_is_singular_only_for_one | covered by `wails/changes/sync_test.go::TestDecisionLineIsSingularOnlyForOne` | |
| tests/changes/sync_watchdog.rs::a_long_turn_is_cancelled_and_noted | covered by `wails/changes/sync_test.go::TestALongTurnIsCancelledAndNoted` | |
| tests/changes/sync_watchdog.rs::a_stale_watchdog_does_not_cancel_a_newer_turn | covered by `wails/changes/sync_test.go::TestAStaleWatchdogDoesNotCancelANewerTurn` | |

### `tests/chat/`

| Rust test | Covered by | Ported to |
|---|---|---|
| tests/chat/chat.rs::chat_summary_includes_kind_and_sync | covered by `wails/chat/http_test.go::TestChatSummaryIncludesKindAndSync` | |
| tests/chat/chat.rs::chat_message_against_fake_acp_appends_transcript | covered by `wails/chat/http_test.go::TestChatMessageAgainstFakeACPAppendsTranscript` | |
| tests/chat/chat.rs::chat_stream_replays_then_live | covered by `wails/chat/http_test.go::TestChatStreamReplaysThenLive` | |
| tests/chat/chat.rs::stream_after_skips_replay_prefix | covered by `wails/chat/http_test.go::TestStreamAfterSkipsReplayPrefix` | |
| tests/chat/chat.rs::a_terminal_sync_stream_ends | covered by `wails/chat/http_test.go::TestATerminalSyncStreamEnds` | |
| tests/chat/chat.rs::a_working_sync_stream_waits_and_ends_once_terminal | covered by `wails/chat/http_test.go::TestAWorkingSyncStreamWaitsAndEndsOnceTerminal` | |
| tests/chat/chat.rs::a_stream_ends_when_its_chat_is_deleted | covered by `wails/chat/http_test.go::TestAStreamEndsWhenItsChatIsDeleted` | |
| tests/chat/chat.rs::chat_stop_cancels_turn | covered by `wails/chat/http_test.go::TestChatStopCancelsTurn` | |
| tests/chat/chat.rs::chat_approve_permission | covered by `wails/chat/http_test.go::TestChatApprovePermission` | |
| tests/chat/chat.rs::chat_id_traversal_rejected | covered by `wails/chat/http_test.go::TestChatIDTraversalRejected` | |
| tests/chat/chat.rs::delete_during_handshake_does_not_keep_terminal_blocked | covered by `wails/chat/http_test.go::TestDeleteDuringHandshakeDoesNotKeepTerminalBlocked` | |
| tests/chat/chat.rs::turn_end_appends_checkpoint_chunk | covered by `wails/chat/turnend_test.go::TestTurnEndAppendsCheckpointChunk` | |
| tests/chat/chat.rs::terminal_routes_are_gone | | ported to `wails/server/ctl_port_test.go::TestTheDaemonServesNoTerminalRoutes` |
| tests/chat/chat.rs::providers_and_models_move_to_chat_paths | covered by `wails/chat/http_test.go::TestProvidersAndModelsMoveToChatPaths`; `wails/assistant/providers_test.go::TestDefaultProvidersIncludeACPArgvForFourIDs` | |
| tests/chat/chat.rs::chat_attachments_work_under_the_chat_path | covered by `wails/chat/http_test.go::TestChatAttachmentsWorkUnderTheChatPath` | |
| tests/chat/chat.rs::overlapping_cold_messages_with_stored_model_both_send | covered by `wails/chat/http_test.go::TestOverlappingColdMessagesWithStoredModelBothSend` | |

### `tests/checkpoints/`

| Rust test | Covered by | Ported to |
|---|---|---|
| tests/checkpoints/checkpoints.rs::dirty_tree_creates_checkpoint_and_clean_tree_skips | covered by `wails/checkpoints/checkpoints_test.go::TestDirtyTreeCreatesCheckpointAndCleanTreeSkips` | |
| tests/checkpoints/checkpoints.rs::no_checkpoint_while_a_merge_is_unresolved | covered by `wails/checkpoints/checkpoints_test.go::TestNoCheckpointWhileAMergeIsUnresolved` | |
| tests/checkpoints/checkpoints.rs::log_and_diff_endpoints_match_git | covered by `wails/checkpoints/checkpoints_test.go::TestLogAndDiffEndpointsMatchGit` | |
| tests/checkpoints/checkpoints.rs::history_is_scoped_to_the_configured_site_root | covered by `wails/checkpoints/checkpoints_test.go::TestHistoryIsScopedToTheConfiguredSiteRoot` | |
| tests/checkpoints/checkpoints.rs::restore_resets_files_and_cleans_untracked | covered by `wails/checkpoints/checkpoints_test.go::TestRestoreResetsFilesAndCleansUntracked` | |
| tests/checkpoints/checkpoints.rs::checkpoint_errors_use_envelope | covered by `wails/checkpoints/checkpoints_test.go::TestCheckpointErrorsUseEnvelope` | |
| tests/checkpoints/checkpoints.rs::restore_rejects_commits_outside_current_history | covered by `wails/checkpoints/checkpoints_test.go::TestRestoreRejectsCommitsOutsideCurrentHistory` | |
| tests/checkpoints/checkpoints.rs::tree_and_file_reads | covered by `wails/files/files_test.go::TestTreeAndFileReads` | |
| tests/checkpoints/checkpoints.rs::file_apis_are_sandboxed | covered by `wails/files/files_test.go::TestFileAPIsAreSandboxed` | |
| tests/checkpoints/checkpoints.rs::endpoints_require_auth_and_are_read_only | covered by `wails/checkpoints/checkpoints_test.go::TestEndpointsRequireAuthAndAreReadOnly` | |
| tests/checkpoints/checkpoints.rs::nested_vcs_dirs_are_blocked_and_hidden_at_any_depth | covered by `wails/files/files_test.go::TestNestedVCSDirsAreBlockedAndHiddenAtAnyDepth` | |
| tests/checkpoints/checkpoints.rs::oversized_files_are_rejected_with_413 | covered by `wails/files/files_test.go::TestOversizedFilesAreRejectedWith413` | |
| tests/checkpoints/checkpoints.rs::finish_turn_commits_and_lists_files | covered by `wails/checkpoints/checkpoints_test.go::TestFinishTurnCommitsAndListsFiles` | |
| tests/checkpoints/checkpoints.rs::finish_turn_blocked_on_main_with_remote | covered by `wails/checkpoints/checkpoints_test.go::TestFinishTurnBlockedOnMainWithRemote` | |
| tests/checkpoints/checkpoints.rs::log_marks_published_checkpoints_and_github_avatars | covered by `wails/checkpoints/checkpoints_test.go::TestLogMarksPublishedCheckpointsAndGithubAvatars` | |

### `tests/content/`

| Rust test | Covered by | Ported to |
|---|---|---|
| tests/content/content_catalog.rs::manifest_catalog_and_raw_entries | covered by `wails/content/catalog_test.go::TestManifestCatalogAndRawEntries` | |
| tests/content/content_catalog.rs::catalog_under_subfolder_root | covered by `wails/content/catalog_test.go::TestCatalogUnderSubfolderRoot` | |
| tests/content/content_catalog.rs::has_preview_path_defaults_false_and_passes_through_true | covered by `wails/content/catalog_test.go::TestHasPreviewPathDefaultsFalseAndPassesThroughTrue` | |
| tests/content/content_catalog.rs::hidden_defaults_false_and_a_hidden_collection_is_never_editable | covered by `wails/content/catalog_test.go::TestHiddenDefaultsFalseAndAHiddenCollectionIsNeverEditable` | |
| tests/content/content_catalog.rs::missing_manifest_lists_nothing | covered by `wails/content/catalog_test.go::TestMissingManifestListsNothing` | |
| tests/content/content_catalog.rs::invalid_manifests_list_nothing | covered by `wails/content/catalog_test.go::TestInvalidManifestsListNothing` | |
| tests/content/content_catalog.rs::unsupported_loader_is_visible_with_its_reason | covered by `wails/content/catalog_test.go::TestUnsupportedLoaderIsVisibleWithItsReason` | |
| tests/content/content_catalog.rs::unsupported_pattern_without_reason_gets_the_default_reason | covered by `wails/content/catalog_test.go::TestUnsupportedPatternWithoutReasonGetsTheDefaultReason` | |
| tests/content/content_catalog.rs::required_unsupported_schema_is_read_only | covered by `wails/content/catalog_test.go::TestRequiredUnsupportedSchemaIsReadOnly` | |
| tests/content/content_catalog.rs::catalog_cache_follows_the_manifest_and_root | covered by `wails/content/catalog_test.go::TestCatalogCacheFollowsTheManifestAndRoot` | |
| tests/content/content_catalog.rs::escaping_symlinks_are_not_readable | covered by `wails/content/catalog_test.go::TestEscapingSymlinksAreNotReadable` | |
| tests/content/content_catalog.rs::escaping_manifest_symlink_is_ignored | covered by `wails/content/catalog_test.go::TestEscapingManifestSymlinkIsIgnored` | |
| tests/content/content_catalog.rs::content_routes_require_project_and_share_auth_boundary | covered by `wails/content/catalog_test.go::TestContentRoutesRequireProject`; `wails/server/server_test.go::TestShellIsPublicButAPIAndPreviewStillRequireAToken` | |
| tests/content/content_catalog.rs::collections_from_orso_json_content | covered by `wails/content/catalog_test.go::TestCollectionsFromOrsoJsonContent` | |
| tests/content/content_catalog.rs::settings_collection_preview_sets_has_preview_path | covered by `wails/content/catalog_test.go::TestSettingsCollectionPreviewSetsHasPreviewPath` | |
| tests/content/content_catalog.rs::omitted_required_defaults_true_in_descriptor | covered by `wails/content/catalog_test.go::TestOmittedRequiredDefaultsTrueInDescriptor` | |
| tests/content/content_catalog.rs::collections_prefer_content_over_manifest | covered by `wails/content/catalog_test.go::TestCollectionsPreferContentOverManifest` | |
| tests/content/content_catalog.rs::empty_content_array_uses_manifest | covered by `wails/content/catalog_test.go::TestEmptyContentArrayUsesManifest` | |
| tests/content/content_catalog.rs::invalid_content_does_not_fall_back_to_manifest | covered by `wails/content/catalog_test.go::TestInvalidContentDoesNotFallBackToManifest` | |
| tests/content/content_catalog.rs::yaml_kind_is_supported | covered by `wails/content/catalog_test.go::TestYamlKindIsSupported` | |
| tests/content/content_catalog.rs::summary_values_from_markdown_frontmatter | covered by `wails/content/catalog_test.go::TestSummaryValuesFromMarkdownFrontmatter` | |
| tests/content/content_catalog.rs::summary_values_dotted_path | covered by `wails/content/catalog_test.go::TestSummaryValuesDottedPath` | |
| tests/content/content_catalog.rs::summary_values_empty_on_bad_file | covered by `wails/content/catalog_test.go::TestSummaryValuesEmptyOnBadFile` | |
| tests/content/content_catalog.rs::yaml_build_entry_fields | covered by `wails/content/catalog_test.go::TestYamlBuildEntryFields` | |
| tests/content/content_catalog.rs::descriptor_resolves_component_ref | covered by `wails/content/catalog_test.go::TestDescriptorResolvesComponentRef` | |
| tests/content/content_catalog.rs::descriptor_nests_object_fields | covered by `wails/content/catalog_test.go::TestDescriptorNestsObjectFields` | |
| tests/content/content_catalog.rs::descriptor_omits_hidden_fields | covered by `wails/content/catalog_test.go::TestDescriptorOmitsHiddenFields` | |
| tests/content/content_catalog.rs::catalog_nav_nests_groups_and_lists_their_collections | covered by `wails/content/catalog_test.go::TestCatalogNavNestsGroupsAndListsTheirCollections` | |
| tests/content/content_catalog.rs::catalog_carries_icons_and_create_labels | covered by `wails/content/catalog_test.go::TestCatalogCarriesIconsAndCreateLabels` | |
| tests/content/content_catalog.rs::catalog_rejects_a_group_with_a_path | covered by `wails/content/catalog_test.go::TestCatalogRejectsAGroupWithAPath` | |
| tests/content/content_catalog.rs::catalog_file_is_singleton | covered by `wails/content/catalog_test.go::TestCatalogFileIsSingleton` | |
| tests/content/content_catalog.rs::catalog_nav_is_one_flat_list_in_order | covered by `wails/content/catalog_test.go::TestCatalogNavIsOneFlatListInOrder` | |
| tests/content/content_catalog.rs::unknown_field_type_stays_editable | covered by `wails/content/catalog_test.go::TestUnknownFieldTypeStaysEditable` | |
| tests/content/content_catalog.rs::descriptor_missing_component_errors | covered by `wails/content/catalog_test.go::TestDescriptorMissingComponentErrors` | |
| tests/content/content_catalog.rs::text_field_is_a_multiline_string | covered by `wails/content/catalog_test.go::TestTextFieldIsAMultilineString` | |
| tests/content/content_catalog.rs::code_field_language_from_language_or_options_format | covered by `wails/content/catalog_test.go::TestCodeFieldLanguageFromLanguageOrOptionsFormat` | |
| tests/content/content_checkpoint.rs::commits_only_selected_content_preserving_unrelated_index_and_worktree | covered by `wails/content/checkpoint_test.go::TestCommitsOnlySelectedContentPreservingUnrelatedIndexAndWorktree` | |
| tests/content/content_checkpoint.rs::creates_and_deletes_selected_files_with_literal_names | covered by `wails/content/checkpoint_test.go::TestCreatesAndDeletesSelectedFilesWithLiteralNames` | |
| tests/content/content_checkpoint.rs::unchanged_or_empty_selection_does_not_commit_or_touch_index | covered by `wails/content/checkpoint_test.go::TestUnchangedOrEmptySelectionDoesNotCommitOrTouchIndex` | |
| tests/content/content_checkpoint.rs::rejects_escaping_metadata_and_directory_paths_before_mutation | covered by `wails/content/checkpoint_test.go::TestRejectsEscapingMetadataAndDirectoryPathsBeforeMutation` | |
| tests/content/content_checkpoint.rs::rejects_removed_directory_from_head | covered by `wails/content/checkpoint_test.go::TestRejectsRemovedDirectoryFromHead` | |
| tests/content/content_checkpoint.rs::rejects_removed_directory_from_index | covered by `wails/content/checkpoint_test.go::TestRejectsRemovedDirectoryFromIndex` | |
| tests/content/content_checkpoint.rs::rejects_directory_replaced_with_file_from_head | covered by `wails/content/checkpoint_test.go::TestRejectsDirectoryReplacedWithFileFromHead` | |
| tests/content/content_checkpoint.rs::rejects_directory_replaced_with_file_from_index | covered by `wails/content/checkpoint_test.go::TestRejectsDirectoryReplacedWithFileFromIndex` | |
| tests/content/content_e2e.rs::real_astro_saves_content_through_the_integration | | ported to `wails/server/devserver_port_test.go::TestRealAstroSavesContentThroughTheIntegration` |
| tests/content/content_endpoint.rs::fake_dev_server_patches_through_the_integration_endpoint | | ported to `wails/server/ctl_port_test.go::TestFakeDevServerPatchesThroughTheIntegrationEndpoint` |
| tests/content/content_history.rs::file_log_lists_commits_touching_path_newest_first | covered by `wails/content/history_test.go::TestFileLogListsCommitsTouchingPathNewestFirst` | |
| tests/content/content_history.rs::file_log_marks_main_commits_published | covered by `wails/content/history_test.go::TestFileLogMarksMainCommitsPublished` | |
| tests/content/content_history.rs::file_log_follows_renames_and_file_at_reads_old_path | covered by `wails/content/history_test.go::TestFileLogFollowsRenamesAndFileAtReadsOldPath` | |
| tests/content/content_history.rs::file_log_is_empty_for_untracked_file | covered by `wails/content/history_test.go::TestFileLogIsEmptyForUntrackedFile` | |
| tests/content/content_history.rs::file_log_skips_deletion_commits | covered by `wails/content/history_test.go::TestFileLogSkipsDeletionCommits` | |
| tests/content/content_history.rs::file_at_rejects_option_and_parent_paths | covered by `wails/content/history_test.go::TestFileAtRejectsOptionAndParentPaths` | |
| tests/content/content_history.rs::file_at_rejects_non_hex_sha | covered by `wails/content/history_test.go::TestFileAtRejectsNonHexSha` | |
| tests/content/content_history.rs::history_endpoint_lists_versions | covered by `wails/content/history_test.go::TestHistoryEndpointListsVersions` | |
| tests/content/content_history.rs::version_endpoint_returns_parsed_old_content | covered by `wails/content/history_test.go::TestVersionEndpointReturnsParsedOldContent` | |
| tests/content/content_history.rs::version_endpoint_404s_for_commit_not_touching_entry | covered by `wails/content/history_test.go::TestVersionEndpoint404sForCommitNotTouchingEntry` | |
| tests/content/content_history.rs::version_endpoint_returns_old_content_after_rename | covered by `wails/content/history_test.go::TestVersionEndpointReturnsOldContentAfterRename` | |
| tests/content/content_history.rs::history_requires_collection_and_id | covered by `wails/content/history_test.go::TestHistoryRequiresCollectionAndID` | |
| tests/content/content_images.rs::byte_inspection_accepts_real_images_up_to_ten_mib | covered by `wails/content/images_test.go::TestByteInspectionAcceptsRealImagesUpToTenMiB` | |
| tests/content/content_images.rs::byte_inspection_rejects_svg_arbitrary_truncated_and_oversized_bytes | covered by `wails/content/images_test.go::TestByteInspectionRejectsSvgArbitraryTruncatedAndOversizedBytes` | |
| tests/content/content_images.rs::asset_names_are_sanitized_and_use_the_detected_extension | covered by `wails/content/images_test.go::TestAssetNamesAreSanitizedAndUseTheDetectedExtension` | |
| tests/content/content_images.rs::media_names_keep_the_original_name_with_an_extension_that_matches_the_bytes | covered by `wails/content/images_test.go::TestMediaNamesKeepTheOriginalNameWithAnExtensionThatMatchesTheBytes` | |
| tests/content/content_images.rs::catalog_names_the_media_library_only_when_configured | covered by `wails/content/images_test.go::TestCatalogNamesTheMediaLibraryOnlyWhenConfigured` | |
| tests/content/content_images.rs::media_uploads_go_to_input_and_the_entry_stores_output_urls | covered by `wails/content/images_test.go::TestMediaUploadsGoToInputAndTheEntryStoresOutputUrls` | |
| tests/content/content_images.rs::media_shorthand_and_full_url_output | covered by `wails/content/images_test.go::TestMediaShorthandAndFullUrlOutput` | |
| tests/content/content_images.rs::media_input_is_relative_to_the_repository_root_even_with_root_set | covered by `wails/content/images_test.go::TestMediaInputIsRelativeToTheRepositoryRootEvenWithRootSet` | |
| tests/content/content_images.rs::media_folder_that_is_a_symlink_is_refused | covered by `wails/content/images_test.go::TestMediaFolderThatIsASymlinkIsRefused` | |
| tests/content/content_images.rs::markdown_image_saves_entry_and_asset_in_one_scoped_checkpoint | covered by `wails/content/images_test.go::TestMarkdownImageSavesEntryAndAssetInOneScopedCheckpoint` | |
| tests/content/content_images.rs::assets_under_subfolder_root | covered by `wails/content/images_test.go::TestAssetsUnderSubfolderRoot` | |
| tests/content/content_images.rs::frontmatter_image_field_gets_relative_path_with_alt_companion | covered by `wails/content/images_test.go::TestFrontmatterImageFieldGetsRelativePathWithAltCompanion` | |
| tests/content/content_images.rs::collisions_get_deterministic_unique_names_and_extension_follows_bytes | covered by `wails/content/images_test.go::TestCollisionsGetDeterministicUniqueNamesAndExtensionFollowsBytes` | |
| tests/content/content_images.rs::create_with_image_places_it_under_the_new_slug | covered by `wails/content/images_test.go::TestCreateWithImagePlacesItUnderTheNewSlug` | |
| tests/content/content_images.rs::mislabeled_svg_or_arbitrary_bytes_roll_back_everything | covered by `wails/content/images_test.go::TestMislabeledSvgOrArbitraryBytesRollBackEverything` | |
| tests/content/content_images.rs::image_save_without_a_ready_preview_stages_nothing | covered by `wails/content/images_test.go::TestImageSaveWithoutAReadyPreviewStagesNothing` | |
| tests/content/content_images.rs::oversized_image_is_rejected_with_a_clear_reason | covered by `wails/content/images_test.go::TestOversizedImageIsRejectedWithAClearReason` | |
| tests/content/content_images.rs::blank_alt_unknown_and_unused_images_are_rejected | covered by `wails/content/images_test.go::TestBlankAltUnknownAndUnusedImagesAreRejected` | |
| tests/content/content_images.rs::schema_validation_failure_rolls_back_staged_assets | covered by `wails/content/images_test.go::TestSchemaValidationFailureRollsBackStagedAssets` | |
| tests/content/content_images.rs::io_failure_after_placing_assets_rolls_them_back | covered by `wails/content/images_test.go::TestIOFailureAfterPlacingAssetsRollsThemBack` | |
| tests/content/content_images.rs::symlinked_collection_asset_directory_is_refused | covered by `wails/content/images_test.go::TestSymlinkedCollectionAssetDirectoryIsRefused` | |
| tests/content/content_images.rs::symlinked_slug_asset_directory_is_refused | covered by `wails/content/images_test.go::TestSymlinkedSlugAssetDirectoryIsRefused` | |
| tests/content/content_images.rs::orphan_staging_and_temp_files_are_cleaned_on_the_next_operation | covered by `wails/content/images_test.go::TestOrphanStagingAndTempFilesAreCleanedOnTheNextOperation` | |
| tests/content/content_images.rs::media_list_pages_the_files_inside_the_library_only | covered by `wails/content/images_test.go::TestMediaListPagesTheFilesInsideTheLibraryOnly` | |
| tests/content/content_images.rs::media_list_refuses_paths_that_leave_the_library | covered by `wails/content/images_test.go::TestMediaListRefusesPathsThatLeaveTheLibrary` | |
| tests/content/content_images.rs::media_list_needs_a_configured_library | covered by `wails/content/images_test.go::TestMediaListNeedsAConfiguredLibrary` | |
| tests/content/content_images.rs::media_upload_commits_files_under_their_own_names_on_the_change | covered by `wails/content/images_test.go::TestMediaUploadCommitsFilesUnderTheirOwnNamesOnTheChange` | |
| tests/content/content_images.rs::media_upload_refuses_non_images_traversal_and_no_change | covered by `wails/content/images_test.go::TestMediaUploadRefusesNonImagesTraversalAndNoChange` | |
| tests/content/content_images.rs::media_upload_keeps_only_the_file_name_of_what_the_browser_sends | covered by `wails/content/images_test.go::TestMediaUploadKeepsOnlyTheFileNameOfWhatTheBrowserSends` | |
| tests/content/content_images.rs::media_delete_removes_and_commits_a_library_file | covered by `wails/content/images_test.go::TestMediaDeleteRemovesAndCommitsALibraryFile` | |
| tests/content/content_images.rs::media_delete_refuses_files_history_could_not_restore | covered by `wails/content/images_test.go::TestMediaDeleteRefusesFilesHistoryCouldNotRestore` | |
| tests/content/content_images.rs::media_delete_reads_a_file_name_literally_not_as_a_pattern | covered by `wails/content/images_test.go::TestMediaDeleteReadsAFileNameLiterallyNotAsAPattern` | |
| tests/content/content_images.rs::media_upload_removes_what_it_wrote_when_the_commit_fails | covered by `wails/content/images_test.go::TestMediaUploadRemovesWhatItWroteWhenTheCommitFails` | |
| tests/content/content_images.rs::media_upload_never_names_a_file_hidden | covered by `wails/content/images_test.go::TestMediaUploadNeverNamesAFileHidden` | |
| tests/content/content_images.rs::media_delete_puts_the_file_back_when_the_commit_fails | covered by `wails/content/images_test.go::TestMediaDeletePutsTheFileBackWhenTheCommitFails` | |
| tests/content/content_images.rs::media_writes_need_a_change | covered by `wails/content/images_test.go::TestMediaWritesNeedAChange` | |
| tests/content/content_images.rs::media_writes_refuse_another_library | covered by `wails/content/images_test.go::TestMediaWritesRefuseAnotherLibrary` | |
| tests/content/content_images.rs::media_named_library_accepts_allowed_types_and_keeps_names | covered by `wails/content/images_test.go::TestMediaNamedLibraryAcceptsAllowedTypesAndKeepsNames` | |
| tests/content/content_images.rs::media_delete_needs_a_configured_library | covered by `wails/content/images_test.go::TestMediaDeleteNeedsAConfiguredLibrary` | |
| tests/content/content_images.rs::media_delete_refuses_anything_outside_the_library | covered by `wails/content/images_test.go::TestMediaDeleteRefusesAnythingOutsideTheLibrary` | |
| tests/content/content_integration.rs::patch_posts_the_exact_request_and_returns_the_source | covered by `wails/content/integration_test.go::TestPatchPostsTheExactRequestAndReturnsTheSource` | |
| tests/content/content_integration.rs::preview_path_posts_the_exact_request_and_returns_the_path | covered by `wails/content/integration_test.go::TestPreviewPathPostsTheExactRequestAndReturnsThePath` | |
| tests/content/content_integration.rs::patch_omits_body_when_none | covered by `wails/content/integration_test.go::TestPatchOmitsBodyWhenNone` | |
| tests/content/content_integration.rs::ok_without_a_string_source_is_a_devserver_error | covered by `wails/content/integration_test.go::TestOkWithoutAStringSourceIsADevserverError` | |
| tests/content/content_integration.rs::ok_with_invalid_json_is_a_devserver_error | covered by `wails/content/integration_test.go::TestOkWithInvalidJsonIsADevserverError` | |
| tests/content/content_integration.rs::invalid_schema_keeps_status_reason_and_issues | covered by `wails/content/integration_test.go::TestInvalidSchemaKeepsStatusReasonAndIssues` | |
| tests/content/content_integration.rs::bad_request_message_becomes_badreq | covered by `wails/content/integration_test.go::TestBadRequestMessageBecomesBadreq` | |
| tests/content/content_integration.rs::unsupported_collection_becomes_badreq_with_reason | covered by `wails/content/integration_test.go::TestUnsupportedCollectionBecomesBadreqWithReason` | |
| tests/content/content_integration.rs::unauthorized_is_a_devserver_error_without_the_token | covered by `wails/content/integration_test.go::TestUnauthorizedIsADevserverErrorWithoutTheToken` | |
| tests/content/content_integration.rs::other_statuses_report_the_status_and_a_bounded_excerpt | covered by `wails/content/integration_test.go::TestOtherStatusesReportTheStatusAndABoundedExcerpt` | |
| tests/content/content_integration.rs::unreachable_endpoint_is_a_devserver_error | covered by `wails/content/integration_test.go::TestUnreachableEndpointIsADevserverError` | |
| tests/content/content_integration.rs::non_loopback_endpoint_is_refused_without_a_request | covered by `wails/content/integration_test.go::TestNonLoopbackEndpointIsRefusedWithoutARequest` | |
| tests/content/content_integration.rs::request_over_two_mib_is_refused_before_sending | covered by `wails/content/integration_test.go::TestRequestOverTwoMiBIsRefusedBeforeSending` | |
| tests/content/content_integration.rs::response_over_two_mib_is_rejected | covered by `wails/content/integration_test.go::TestResponseOverTwoMiBIsRejected` | |
| tests/content/content_integration.rs::streamed_response_over_two_mib_without_length_is_rejected | covered by `wails/content/integration_test.go::TestStreamedResponseOverTwoMiBWithoutLengthIsRejected` | |
| tests/content/content_integration.rs::timeout_after_ten_seconds_is_a_devserver_error | | ported to `wails/content/devserver_timeout_test.go::TestTimeoutAfterTenSecondsIsADevserverError` |
| tests/content/content_lifecycle.rs::rename_and_delete_require_an_active_change | covered by `wails/content/lifecycle_test.go::TestRenameAndDeleteRequireAnActiveChange` | |
| tests/content/content_lifecycle.rs::impact_reports_schema_references_owned_assets_and_prose_links | covered by `wails/content/lifecycle_test.go::TestImpactReportsSchemaReferencesOwnedAssetsAndProseLinks` | |
| tests/content/content_lifecycle.rs::rename_rewrites_references_and_owned_assets_in_one_reversible_checkpoint | covered by `wails/content/lifecycle_test.go::TestRenameRewritesReferencesAndOwnedAssetsInOneReversibleCheckpoint`; `wails/checkpoints/checkpoints_test.go::TestRestoreResetsFilesAndCleansUntracked` | |
| tests/content/content_lifecycle.rs::delete_refuses_referenced_entries_and_removes_entry_and_assets_reversibly | covered by `wails/content/lifecycle_test.go::TestDeleteRefusesReferencedEntriesAndRemovesEntryAndAssetsReversibly`; `wails/checkpoints/checkpoints_test.go::TestRestoreResetsFilesAndCleansUntracked` | |
| tests/content/content_lifecycle.rs::rename_is_all_or_nothing_when_a_reference_fails_validation | covered by `wails/content/lifecycle_test.go::TestRenameIsAllOrNothingWhenAReferenceFailsValidation` | |
| tests/content/content_lifecycle.rs::failed_checkpoint_rolls_back_rename_and_delete | covered by `wails/content/lifecycle_test.go::TestFailedCheckpointRollsBackRenameAndDelete` | |
| tests/content/content_lifecycle.rs::rename_rejects_stale_branch_duplicate_and_invalid_slugs | covered by `wails/content/lifecycle_test.go::TestRenameRejectsStaleBranchDuplicateAndInvalidSlugs` | |
| tests/content/content_lifecycle.rs::rename_without_a_ready_preview_changes_nothing | covered by `wails/content/lifecycle_test.go::TestRenameWithoutAReadyPreviewChangesNothing` | |
| tests/content/content_lifecycle.rs::symlinked_owned_asset_directory_is_rejected_without_touching_outside | covered by `wails/content/lifecycle_test.go::TestSymlinkedOwnedAssetDirectoryIsRejectedWithoutTouchingOutside` | |
| tests/content/content_lifecycle.rs::rename_settings_backed_without_preview | covered by `wails/content/lifecycle_test.go::TestRenameSettingsBackedWithoutPreview` | |
| tests/content/content_mutation.rs::local_and_github_projects_reject_writes_on_main | covered by `wails/content/mutation_test.go::TestLocalProjectsRejectWritesOnMain`; `wails/content/mutation_preview_test.go::TestGithubProjectsRejectWritesOnMain` | |
| tests/content/content_mutation.rs::create_and_update_succeed_on_active_change_with_scoped_checkpoints | covered by `wails/content/mutation_preview_test.go::TestCreateAndUpdateSucceedOnActiveChangeWithScopedCheckpoints` | |
| tests/content/content_mutation.rs::stale_hash_and_changed_branch_reject_without_writes | covered by `wails/content/mutation_preview_test.go::TestStaleHashAndChangedBranchRejectWithoutWrites` | |
| tests/content/content_mutation.rs::duplicate_and_invalid_slugs_reject | covered by `wails/content/mutation_preview_test.go::TestDuplicateAndInvalidSlugsReject` | |
| tests/content/content_mutation.rs::schema_errors_contain_field_paths_and_leave_files_untouched | covered by `wails/content/mutation_preview_test.go::TestSchemaErrorsContainFieldPathsAndLeaveFilesUntouched` | |
| tests/content/content_mutation.rs::symlink_escapes_reject_without_writing_outside | covered by `wails/content/mutation_preview_test.go::TestSymlinkEscapesRejectWithoutWritingOutside` | |
| tests/content/content_mutation.rs::unchanged_save_preserves_mtime_and_creates_no_checkpoint | covered by `wails/content/mutation_preview_test.go::TestUnchangedSavePreservesMtimeAndCreatesNoCheckpoint` | |
| tests/content/content_mutation.rs::unrelated_staged_and_unstaged_changes_survive_a_save | covered by `wails/content/mutation_preview_test.go::TestUnrelatedStagedAndUnstagedChangesSurviveASave` | |
| tests/content/content_mutation.rs::dangling_and_empty_references_are_refused_without_writes | covered by `wails/content/mutation_preview_test.go::TestDanglingAndEmptyReferencesAreRefusedWithoutWrites` | |
| tests/content/content_mutation.rs::without_a_ready_preview_collections_are_read_only_and_saves_write_nothing | covered by `wails/content/mutation_preview_test.go::TestWithoutAReadyPreviewCollectionsAreReadOnlyAndSavesWriteNothing` | |
| tests/content/content_mutation.rs::save_settings_backed_without_preview | covered by `wails/content/mutation_test.go::TestSaveSettingsBackedWithoutPreview` | |
| tests/content/content_mutation.rs::save_settings_backed_requires_title | covered by `wails/content/mutation_test.go::TestSaveSettingsBackedRequiresTitle` | |
| tests/content/content_mutation.rs::nested_required_and_pattern_messages_refuse_the_save_at_their_paths | covered by `wails/content/mutation_test.go::TestNestedRequiredAndPatternMessagesRefuseTheSaveAtTheirPaths` | |
| tests/content/content_mutation.rs::hidden_fields_survive_a_save_without_content_merge | covered by `wails/content/mutation_test.go::TestHiddenFieldsSurviveASaveWithoutContentMerge` | |
| tests/content/content_mutation.rs::a_list_outside_its_min_and_max_is_refused_on_save | covered by `wails/content/mutation_test.go::TestAListOutsideItsMinAndMaxIsRefusedOnSave` | |
| tests/content/content_mutation.rs::list_file_problems_are_reported_at_the_item_index | covered by `wails/content/mutation_test.go::TestListFileProblemsAreReportedAtTheItemIndex` | |
| tests/content/content_mutation.rs::save_manifest_backed_still_needs_preview | covered by `wails/content/mutation_test.go::TestSaveManifestBackedStillNeedsPreview` | |
| tests/content/content_mutation.rs::readonly_change_is_refused_against_the_file_on_disk | covered by `wails/content/mutation_test.go::TestReadonlyChangeIsRefusedAgainstTheFileOnDisk` | |
| tests/content/content_mutation.rs::readonly_values_sent_unchanged_do_not_block_a_save | covered by `wails/content/mutation_test.go::TestReadonlyValuesSentUnchangedDoNotBlockASave` | |
| tests/content/content_mutation.rs::readonly_is_compared_with_the_working_file_not_head | covered by `wails/content/mutation_test.go::TestReadonlyIsComparedWithTheWorkingFileNotHead` | |
| tests/content/content_mutation.rs::a_tree_collection_lists_entries_in_folders | covered by `wails/content/mutation_preview_test.go::TestATreeCollectionListsEntriesInFolders` | |
| tests/content/content_mutation.rs::a_new_entry_is_named_inside_the_folder_it_was_made_from | covered by `wails/content/mutation_preview_test.go::TestANewEntryIsNamedInsideTheFolderItWasMadeFrom` | |
| tests/content/content_mutation.rs::a_leading_slash_names_the_entry_from_the_collection_root | covered by `wails/content/mutation_preview_test.go::TestALeadingSlashNamesTheEntryFromTheCollectionRoot` | |
| tests/content/content_mutation.rs::a_folder_that_leaves_the_collection_is_refused | covered by `wails/content/mutation_preview_test.go::TestAFolderThatLeavesTheCollectionIsRefused` | |
| tests/content/content_mutation.rs::an_empty_generated_segment_is_refused | covered by `wails/content/mutation_preview_test.go::TestAnEmptyGeneratedSegmentIsRefused` | |
| tests/content/content_mutation.rs::a_leading_slash_starts_from_the_root_even_when_the_name_is_typed | covered by `wails/content/mutation_preview_test.go::TestALeadingSlashStartsFromTheRootEvenWhenTheNameIsTyped` | |
| tests/content/content_mutation.rs::a_new_list_file_is_named_from_its_first_item | covered by `wails/content/mutation_preview_test.go::TestANewListFileIsNamedFromItsFirstItem` | |
| tests/content/content_translations.rs::catalog_lists_only_default_files_and_reports_locales | covered by `wails/content/translations_test.go::TestCatalogListsOnlyDefaultFilesAndReportsLocales` | |
| tests/content/content_translations.rs::reading_an_entry_names_its_locale_and_which_translations_exist | covered by `wails/content/translations_test.go::TestReadingAnEntryNamesItsLocaleAndWhichTranslationsExist` | |
| tests/content/content_translations.rs::saving_a_translation_writes_only_its_file | covered by `wails/content/translations_test.go::TestSavingATranslationWritesOnlyItsFile` | |
| tests/content/content_translations.rs::creating_a_translation_copies_the_default_and_checkpoints_it | covered by `wails/content/translations_test.go::TestCreatingATranslationCopiesTheDefaultAndCheckpointsIt` | |
| tests/content/content_translations.rs::creating_a_translation_needs_a_change | covered by `wails/content/translations_test.go::TestCreatingATranslationNeedsAChange` | |
| tests/content/content_translations.rs::folder_translations_round_trip | covered by `wails/content/translations_test.go::TestFolderTranslationsRoundTrip` | |
| tests/content/content_translations.rs::new_entries_cannot_take_a_name_that_reads_as_a_translation | covered by `wails/content/translations_test.go::TestNewEntriesCannotTakeANameThatReadsAsATranslation` | |
| tests/content/content_translations.rs::invalid_i18n_settings_are_reported | covered by `wails/content/translations_test.go::TestInvalidI18nSettingsAreReported` | |
| tests/content/content_translations.rs::explicit_default_entries_can_be_renamed_and_deleted | covered by `wails/content/translations_test.go::TestExplicitDefaultEntriesCanBeRenamedAndDeleted` | |
| tests/content/content_translations.rs::renaming_cannot_take_a_name_that_reads_as_a_translation | covered by `wails/content/translations_test.go::TestRenamingCannotTakeANameThatReadsAsATranslation` | |
| tests/content/content_translations.rs::a_collection_uses_its_own_languages_over_the_root | covered by `wails/content/translations_test.go::TestACollectionUsesItsOwnLanguagesOverTheRoot` | |
| tests/content/content_translations.rs::a_template_into_version_control_metadata_is_refused | covered by `wails/content/translations_test.go::TestATemplateIntoVersionControlMetadataIsRefused` | |
| tests/content/content_translations.rs::fields_scheme_catalog_reports_scheme_and_refuses_create_translation | covered by `wails/content/translations_test.go::TestFieldsSchemeCatalogReportsSchemeAndRefusesCreateTranslation` | |
| tests/content/content_translations.rs::fields_scheme_save_refuses_a_required_locale_gap | covered by `wails/content/translations_test.go::TestFieldsSchemeSaveRefusesARequiredLocaleGap` | |

### `tests/design/`

| Rust test | Covered by | Ported to |
|---|---|---|
| tests/design/design.rs::template_project_has_design | covered by `wails/design/design_test.go::TestTemplateProjectHasDesign` | |
| tests/design/design.rs::missing_file_returns_starter | covered by `wails/design/design_test.go::TestMissingFileReturnsStarter` | |
| tests/design/design.rs::create_writes_file_and_checkpoints | covered by `wails/design/design_test.go::TestCreateWritesFileAndCheckpoints` | |
| tests/design/design.rs::create_when_present_is_stale | covered by `wails/design/design_test.go::TestCreateWhenPresentIsStale` | |
| tests/design/design.rs::update_with_old_hash_is_stale | covered by `wails/design/design_test.go::TestUpdateWithOldHashIsStale` | |
| tests/design/design.rs::unknown_keys_and_order_survive_update | covered by `wails/design/design_test.go::TestUnknownKeysAndOrderSurviveUpdate` | |
| tests/design/design.rs::no_frontmatter_round_trips | covered by `wails/design/design_test.go::TestNoFrontmatterRoundTrips` | |
| tests/design/design.rs::empty_tokens_with_dashed_body_round_trip | covered by `wails/design/design_test.go::TestEmptyTokensWithDashedBodyRoundTrip` | |
| tests/design/design.rs::empty_tokens_with_plain_body_write_no_frontmatter | covered by `wails/design/design_test.go::TestEmptyTokensWithPlainBodyWriteNoFrontmatter` | |
| tests/design/design.rs::body_with_rule_is_kept | covered by `wails/design/design_test.go::TestBodyWithRuleIsKept` | |
| tests/design/design.rs::save_without_change_requires_change | covered by `wails/design/design_test.go::TestSaveWithoutChangeRequiresChange` | |
| tests/design/design.rs::invalid_frontmatter_is_reported | covered by `wails/design/design_test.go::TestInvalidFrontmatterIsReported` | |
| tests/design/design.rs::tokens_must_be_object | covered by `wails/design/design_test.go::TestTokensMustBeObject` | |
| tests/design/design.rs::correct_hash_of_invalid_file_is_refused | covered by `wails/design/design_test.go::TestCorrectHashOfInvalidFileIsRefused` | |
| tests/design/design.rs::crlf_frontmatter_round_trips | covered by `wails/design/design_test.go::TestCRLFFrontmatterRoundTrips` | |
| tests/design/design.rs::failed_checkpoint_restores_previous_file | covered by `wails/design/design_test.go::TestFailedCheckpointRestoresPreviousFile` | |

### `tests/fixtures/`

| Rust test | Covered by | Ported to |
|---|---|---|
| tests/fixtures/architecture/spawns_git.rs::test_code_may_run_the_system_git | n/a: fixture text read by tests/architecture.rs, not a compiled test | |

### `tests/github/`

| Rust test | Covered by | Ported to |
|---|---|---|
| tests/github/github.rs::sign_in_open_repo_and_author_commits | | ported to `wails/server/github_port_test.go::TestSignInOpenRepoAndAuthorCommits` |
| tests/github/github.rs::publish_pushes_and_merges_the_change_without_cleaning_up | | ported to `wails/server/github_port_test.go::TestPublishPushesAndMergesTheChangeWithoutCleaningUp` |
| tests/github/github.rs::sign_in_is_unavailable_without_a_client_id | covered by `wails/github/http_test.go::TestSignInIsUnavailableWithoutAClientID` | |
| tests/github/github.rs::device_sign_in_goes_to_the_web_host_not_the_api_host | covered by `wails/github/http_test.go::TestDeviceSignInGoesToTheWebHostNotTheAPIHost` | |
| tests/github/github.rs::expired_token_signs_out_on_repos | | ported to `wails/server/github_port_test.go::TestExpiredTokenSignsOutOnReposAndResetsTheProjectsAuthor` |
| tests/github/github.rs::github_endpoints_require_auth | | ported to `wails/server/github_port_test.go::TestEveryGithubRouteRequiresTheToken` |
| tests/github/github.rs::project_named_clone_can_still_be_deleted | | ported to `wails/server/github_port_test.go::TestAProjectNamedCloneCanStillBeDeleted` |
| tests/github/github.rs::cli_login_signs_in_lists_repos_and_clones_without_storing_a_token | | ported to `wails/server/github_port_test.go::TestCLILoginSignsInListsReposAndClonesWithoutStoringAToken` |
| tests/github/github.rs::cli_identity_falls_back_to_the_noreply_address_without_a_global_git_identity | covered by `wails/github/http_test.go::TestCLIIdentityFallsBackToTheNoreplyAddressWithoutAGlobalGitIdentity` | |
| tests/github/github.rs::logged_out_cli_is_not_signed_in | | ported to `wails/server/github_port_test.go::TestALoggedOutCLIIsNotSignedInAndCannotClone` |
| tests/github/github.rs::cli_status_is_cached_between_calls | covered by `wails/github/http_test.go::TestCLIStatusIsCachedBetweenCalls` | |
| tests/github/github.rs::gh_not_logged_in_error_on_repos_is_a_400_and_drops_the_cache | covered by `wails/github/http_test.go::TestGhNotLoggedInErrorOnReposIsA400AndDropsTheCache` | |
| tests/github/github.rs::oauth_session_takes_priority_over_the_cli | covered by `wails/github/http_test.go::TestOAuthSessionTakesPriorityOverTheCLI` | |
| tests/github/github.rs::status_applies_the_cli_identity_to_existing_projects | | ported to `wails/server/github_port_test.go::TestStatusAppliesTheCLIIdentityToExistingProjects` |
| tests/github/github.rs::deploy_status_reports_the_merged_commits_checks | | ported to `wails/server/github_port_test.go::TestDeployStatusReportsTheMergedCommitsChecks` |
| tests/github/github.rs::deploy_url_reports_a_building_or_failed_deploy_and_refuses_a_bad_sha | | ported to `wails/server/github_port_test.go::TestDeployURLReportsABuildingOrFailedDeployAndRefusesABadSha` |

### `tests/plugins/`

| Rust test | Covered by | Ported to |
|---|---|---|
| tests/plugins/plugins.rs::no_url_serves_bundled | covered by `wails/plugins/plugins_test.go::TestNoURLServesBundled` | |
| tests/plugins/plugins.rs::placeholder_key_serves_bundled_without_fetching | covered by `wails/plugins/plugins_test.go::TestPlaceholderKeyServesBundledWithoutFetching` | |
| tests/plugins/plugins.rs::verified_remote_is_served_and_cached | covered by `wails/plugins/plugins_test.go::TestVerifiedRemoteIsServedAndCached` | |
| tests/plugins/plugins.rs::bad_signature_falls_back | covered by `wails/plugins/plugins_test.go::TestBadSignatureFallsBack` | |
| tests/plugins/plugins.rs::fetch_failure_uses_stale_verified_cache | covered by `wails/plugins/plugins_test.go::TestFetchFailureUsesStaleVerifiedCache` | |
| tests/plugins/plugins.rs::tampered_cache_is_ignored | covered by `wails/plugins/plugins_test.go::TestTamperedCacheIsIgnored` | |
| tests/plugins/plugins.rs::fresh_cache_skips_network | covered by `wails/plugins/plugins_test.go::TestFreshCacheSkipsNetwork` | |
| tests/plugins/plugins.rs::future_dated_cache_is_refreshed | covered by `wails/plugins/plugins_test.go::TestFutureDatedCacheIsRefreshed` | |
| tests/plugins/plugins.rs::failed_refresh_backs_off | covered by `wails/plugins/plugins_test.go::TestFailedRefreshBacksOff` | |
| tests/plugins/plugins.rs::concurrent_requests_refresh_once | covered by `wails/plugins/plugins_test.go::TestConcurrentRequestsRefreshOnce` | |
| tests/plugins/plugins.rs::install_writes_skill_and_record | covered by `wails/plugins/plugins_test.go::TestInstallWritesSkillAndRecord` | |
| tests/plugins/plugins.rs::install_is_idempotent | covered by `wails/plugins/plugins_test.go::TestInstallIsIdempotent` | |
| tests/plugins/plugins.rs::existing_folder_is_kept | covered by `wails/plugins/plugins_test.go::TestExistingFolderIsKept` | |
| tests/plugins/plugins.rs::hash_mismatch_writes_nothing | covered by `wails/plugins/plugins_test.go::TestHashMismatchWritesNothing` | |
| tests/plugins/plugins.rs::unsafe_tarball_writes_nothing | covered by `wails/plugins/plugins_test.go::TestUnsafeTarballWritesNothing` | |
| tests/plugins/plugins.rs::failed_download_is_a_gateway_error_and_writes_nothing | covered by `wails/plugins/plugins_test.go::TestFailedDownloadIsAGatewayErrorAndWritesNothing` | |
| tests/plugins/plugins.rs::unknown_plugin_404 | covered by `wails/plugins/plugins_test.go::TestUnknownPlugin404` | |
| tests/plugins/plugins.rs::bad_plugin_id_400 | covered by `wails/plugins/plugins_test.go::TestBadPluginID400` | |
| tests/plugins/plugins.rs::uninstall_keeps_skill_by_default | covered by `wails/plugins/plugins_test.go::TestUninstallKeepsSkillByDefault` | |
| tests/plugins/plugins.rs::uninstall_remove_skill | covered by `wails/plugins/plugins_test.go::TestUninstallRemoveSkill` | |
| tests/plugins/plugins.rs::unknown_project_404 | covered by `wails/plugins/plugins_test.go::TestUnknownProject404` | |
| tests/plugins/plugins.rs::rejected_install_leaves_a_project_without_agents_untouched | covered by `wails/plugins/plugins_test.go::TestRejectedInstallLeavesAProjectWithoutAgentsUntouched` | |
| tests/plugins/plugins.rs::install_into_a_deleted_project_folder_is_404_and_writes_nothing | covered by `wails/plugins/plugins_test.go::TestInstallIntoADeletedProjectFolderIs404AndWritesNothing` | |
| tests/plugins/plugins.rs::bundled_contact_form_installs_offline | covered by `wails/plugins/plugins_test.go::TestBundledContactFormInstallsOffline` | |

### `tests/preview/`

| Rust test | Covered by | Ported to |
|---|---|---|
| tests/preview/devserver.rs::create_supervises_dev_server_with_a_preview_origin_and_reports_ready | covered by `wails/preview/devserver_test.go::TestCreateSupervisesDevServerWithAPreviewOriginAndReportsReady` | |
| tests/preview/devserver.rs::stopping_a_dev_server_for_good_frees_its_preview_port | covered by `wails/preview/devserver_test.go::TestStoppingADevServerForGoodFreesItsPreviewPort` | |
| tests/preview/devserver.rs::crashes_restart_at_most_three_times_then_park_as_crashed_until_manual_restart | covered by `wails/preview/devserver_test.go::TestCrashesRestartAtMostThreeTimesThenParkAsCrashedUntilManualRestart` | |
| tests/preview/devserver.rs::restart_budget_resets_after_a_stable_run | covered by `wails/preview/devserver_test.go::TestRestartBudgetResetsAfterAStableRun` | |
| tests/preview/devserver.rs::startup_crashes_only_publish_the_terminal_state_with_the_output_tail | covered by `wails/preview/devserver_test.go::TestStartupCrashesOnlyPublishTheTerminalStateWithTheOutputTail` | |
| tests/preview/devserver.rs::ctl_preview_status_carries_the_crash_output_until_a_restart | | ported to `wails/preview/ctl_port_test.go::TestCtlPreviewStatusMessageCarriesTheCrashOutputUntilARestart` |
| tests/preview/devserver.rs::unrecordable_reported_port_is_never_announced_ready | covered by `wails/preview/devserver_test.go::TestUnrecordableReportedPortIsNeverAnnouncedReady` | |
| tests/preview/devserver.rs::start_failure_marks_project_crashed_and_restart_recovers | covered by `wails/preview/devserver_test.go::TestStartFailureMarksProjectCrashedAndRestartRecovers` | |
| tests/preview/devserver.rs::manual_restart_replaces_the_running_process | covered by `wails/preview/devserver_test.go::TestManualRestartReplacesTheRunningProcess` | |
| tests/preview/devserver.rs::switching_a_change_restarts_the_dev_server | | ported to `wails/server/devserver_port_test.go::TestSwitchingAChangeRestartsTheDevServer` |
| tests/preview/devserver.rs::restart_unknown_project_is_404 | covered by `wails/preview/devserver_test.go::TestRestartUnknownProjectIs404` | |
| tests/preview/devserver.rs::delete_stops_the_whole_process_tree | | ported to `wails/server/devserver_port_test.go::TestDeleteStopsTheWholeProcessTree` |
| tests/preview/devserver.rs::daemon_shutdown_stops_dev_servers | covered by `wails/preview/devserver_test.go::TestDaemonShutdownStopsDevServers` | |
| tests/preview/devserver.rs::daemon_restart_resumes_projects_and_reallocates_a_busy_port | covered by `wails/preview/devserver_test.go::TestDaemonRestartResumesProjectsAndReallocatesABusyPort` | |
| tests/preview/devserver.rs::configured_dev_command_reaches_ready | covered by `wails/preview/devserver_test.go::TestConfiguredDevCommandReachesReady` | |
| tests/preview/devserver.rs::invalid_settings_crash_without_retry | covered by `wails/preview/devserver_test.go::TestInvalidSettingsCrashWithoutRetry` | |
| tests/preview/devserver.rs::invalid_settings_at_resume | covered by `wails/preview/devserver_test.go::TestInvalidSettingsAtResume` | |
| tests/preview/devserver.rs::fixing_invalid_settings_restarts | covered by `wails/preview/devserver_test.go::TestFixingInvalidSettingsRestarts` | |
| tests/preview/devserver.rs::crashed_server_reinstalls_once_its_packages_change | covered by `wails/preview/devserver_test.go::TestCrashedServerReinstallsOnceItsPackagesChange` | |
| tests/preview/devserver.rs::settings_change_restarts | covered by `wails/preview/devserver_test.go::TestSettingsChangeRestarts` | |
| tests/preview/devserver.rs::disabled_supervision_leaves_projects_starting_and_restart_is_a_noop | covered by `wails/preview/devserver_test.go::TestDisabledSupervisionLeavesProjectsStartingAndRestartIsANoop` | |
| tests/preview/devserver.rs::real_astro_dev_server_is_served_through_its_preview_origin | | ported to `wails/server/devserver_port_test.go::TestRealAstroDevServerIsServedThroughItsPreviewOrigin` |
| tests/preview/devserver_token.rs::each_start_injects_a_fresh_token_and_resolves_the_endpoint | | ported to `wails/server/ctl_port_test.go::TestEachStartInjectsAFreshTokenAndResolvesTheEndpoint` |
| tests/preview/managed_git.rs::a_preview_snapshot_build_runs_only_managed_git | | ported to `wails/cmd/orso/managedgit_port_test.go::TestAPreviewSnapshotBuildRunsOnlyManagedGit` |
| tests/preview/pins.rs::f1_4_a_created_pin_comes_back_numbered_with_every_field_and_is_listed | covered by `wails/preview/pins_test.go::TestF1_4ACreatedPinComesBackNumberedWithEveryFieldAndIsListed` | |
| tests/preview/pins.rs::f1_6_numbers_go_up_per_project | covered by `wails/preview/pins_test.go::TestF1_6NumbersGoUpPerProject` | |
| tests/preview/pins.rs::f1_6_a_number_freed_by_a_delete_is_not_handed_out_again | covered by `wails/preview/pins_test.go::TestF1_6ANumberFreedByADeleteIsNotHandedOutAgain` | |
| tests/preview/pins.rs::f1_7_a_failed_save_is_an_error_and_leaves_no_pin_behind | covered by `wails/preview/pins_test.go::TestF1_7AFailedSaveIsAnErrorAndLeavesNoPinBehind` | |
| tests/preview/pins.rs::f2_4_saving_a_pin_leaves_the_project_working_tree_clean | covered by `wails/preview/pins_test.go::TestF2_4SavingAPinLeavesTheProjectWorkingTreeClean` | |
| tests/preview/pins.rs::an_unknown_project_is_404_for_both_verbs | covered by `wails/preview/pins_test.go::TestAnUnknownProjectIs404ForBothVerbs` | |
| tests/preview/pins.rs::a_pin_the_canvas_could_not_have_made_is_refused_and_not_saved | covered by `wails/preview/pins_test.go::TestAPinTheCanvasCouldNotHaveMadeIsRefusedAndNotSaved` | |
| tests/preview/pins.rs::f2_2_the_same_pins_come_back_with_the_same_numbers_and_sessions_after_a_restart | covered by `wails/preview/pins_test.go::TestF2_2TheSamePinsComeBackWithTheSameNumbersAndSessionsAfterARestart` | |
| tests/preview/pins.rs::f4_4_deleting_a_pin_removes_that_pin_only_and_the_counter_moves_on | covered by `wails/preview/pins_test.go::TestF4_4DeletingAPinRemovesThatPinOnlyAndTheCounterMovesOn` | |
| tests/preview/pins.rs::deleting_a_pin_that_does_not_exist_or_in_an_unknown_project_is_404 | covered by `wails/preview/pins_test.go::TestDeletingAPinThatDoesNotExistOrInAnUnknownProjectIs404` | |
| tests/preview/pins.rs::f4_1_resolving_a_pin_marks_that_pin_only_and_keeps_its_session_and_number | covered by `wails/preview/pins_test.go::TestF4_1ResolvingAPinMarksThatPinOnlyAndKeepsItsSessionAndNumber` | |
| tests/preview/pins.rs::f4_2_a_resolved_pin_is_reopened_by_patching_the_flag_back | covered by `wails/preview/pins_test.go::TestF4_2AResolvedPinIsReopenedByPatchingTheFlagBack` | |
| tests/preview/pins.rs::resolving_survives_a_restart_of_the_store | covered by `wails/preview/pins_test.go::TestResolvingSurvivesARestartOfTheStore` | |
| tests/preview/pins.rs::patching_a_missing_pin_or_project_is_404_and_a_bad_body_is_400 | covered by `wails/preview/pins_test.go::TestPatchingAMissingPinOrProjectIs404AndABadBodyIs400` | |
| tests/preview/preview.rs::html_is_forwarded_byte_for_byte_at_the_origin_root_with_the_bridge_added | covered by `wails/preview/preview_test.go::TestHTMLIsForwardedByteForByteAtTheOriginRootWithTheBridgeAdded` | |
| tests/preview/preview.rs::unauthenticated_requests_are_refused | covered by `wails/preview/preview_test.go::TestUnauthenticatedRequestsAreRefused` | |
| tests/preview/preview.rs::first_load_token_becomes_a_cookie_and_leaves_the_address | covered by `wails/preview/preview_test.go::TestFirstLoadTokenBecomesACookieAndLeavesTheAddress` | |
| tests/preview/preview.rs::daemon_credentials_also_open_the_preview | covered by `wails/preview/preview_test.go::TestDaemonCredentialsAlsoOpenThePreview` | |
| tests/preview/preview.rs::a_page_with_the_bridge_already_gets_no_second_one | covered by `wails/preview/preview_test.go::TestAPageWithTheBridgeAlreadyGetsNoSecondOne` | |
| tests/preview/preview.rs::the_dev_server_is_never_asked_for_compressed_bodies | covered by `wails/preview/preview_test.go::TestTheDevServerIsNeverAskedForCompressedBodies` | |
| tests/preview/preview.rs::request_is_forwarded_with_path_query_and_body_but_without_credentials | covered by `wails/preview/preview_test.go::TestRequestIsForwardedWithPathQueryAndBodyButWithoutCredentials` | |
| tests/preview/preview.rs::websocket_hmr_is_tunnelled_with_subprotocol | covered by `wails/preview/preview_test.go::TestWebsocketHMRIsTunnelledWithSubprotocol` | |
| tests/preview/preview.rs::websocket_with_foreign_origin_is_refused | covered by `wails/preview/preview_test.go::TestWebsocketWithForeignOriginIsRefused` | |
| tests/preview/preview.rs::the_app_learns_the_origin_from_the_api | | ported to `wails/server/ctl_port_test.go::TestTheDaemonHandsThePreviewOriginOnlyToAnAuthenticatedApp` |
| tests/preview/preview.rs::old_preview_links_redirect_to_the_origin | covered by `wails/preview/preview_test.go::TestOldPreviewLinksRedirectToTheOrigin`; `wails/server/server_test.go::TestShellIsPublicButAPIAndPreviewStillRequireAToken` | |
| tests/preview/preview.rs::dead_dev_server_is_503_while_starting_then_502 | covered by `wails/preview/preview_test.go::TestDeadDevServerIs503WhileStartingThen502` | |
| tests/preview/preview.rs::large_request_body_survives_the_proxy | covered by `wails/preview/preview_test.go::TestLargeRequestBodySurvivesTheProxy` | |
| tests/preview/preview.rs::releasing_an_origin_frees_its_port | covered by `wails/preview/preview_test.go::TestReleasingAnOriginFreesItsPort` | |
| tests/preview/preview.rs::supervision_opens_the_origin_and_stopping_closes_it | covered by `wails/preview/preview_test.go::TestSupervisionOpensTheOriginAndStoppingClosesIt` | |
| tests/preview/screenshots.rs::an_answered_request_gets_the_saved_png_path_and_its_size | covered by `wails/preview/screenshots_test.go::TestAnAnsweredRequestGetsTheSavedPNGPathAndItsSize` | |
| tests/preview/screenshots.rs::the_file_is_named_by_the_daemon_never_by_the_request_id | covered by `wails/preview/screenshots_test.go::TestTheFileIsNamedByTheDaemonNeverByTheRequestID` | |
| tests/preview/screenshots.rs::a_screenshot_leaves_the_project_checkout_untouched | covered by `wails/preview/screenshots_test.go::TestAScreenshotLeavesTheProjectCheckoutUntouched` | |
| tests/preview/screenshots.rs::a_wrong_hook_token_is_refused_and_nothing_is_requested | covered by `wails/preview/ctl_test.go::TestAWrongHookTokenIsRefusedAndNothingIsRequested` | |
| tests/preview/screenshots.rs::the_token_of_a_chat_that_has_ended_is_refused_and_nothing_is_requested | covered by `wails/preview/ctl_test.go::TestTheTokenOfAChatThatHasEndedIsRefusedAndNothingIsRequested` | |
| tests/preview/screenshots.rs::the_right_hook_token_needs_no_daemon_token | covered by `wails/preview/ctl_test.go::TestTheRightHookTokenNeedsNoDaemonToken` | |
| tests/preview/screenshots.rs::with_no_window_answering_it_fails_in_time_and_a_late_answer_is_refused | covered by `wails/preview/screenshots_test.go::TestWithNoWindowAnsweringItFailsInTimeAndALateAnswerIsRefused` | |
| tests/preview/screenshots.rs::an_answer_needs_the_daemon_token | covered by `wails/preview/ctl_test.go::TestAnAnswerNeedsTheDaemonToken` | |
| tests/preview/screenshots.rs::an_answer_that_is_not_a_whole_png_or_is_too_big_saves_nothing | covered by `wails/preview/screenshots_test.go::TestAnAnswerThatIsNotAWholePNGOrIsTooBigSavesNothing` | |
| tests/preview/screenshots.rs::a_request_id_of_another_project_or_an_unknown_one_is_a_404 | covered by `wails/preview/screenshots_test.go::TestARequestIDOfAnotherProjectOrAnUnknownOneIsA404` | |
| tests/preview/screenshots.rs::a_window_that_cannot_take_it_fails_the_command_with_its_message | covered by `wails/preview/screenshots_test.go::TestAWindowThatCannotTakeItFailsTheCommandWithItsMessage` | |
| tests/preview/screenshots.rs::a_windows_message_reaches_the_agent_short_and_on_one_line | covered by `wails/preview/screenshots_test.go::TestAWindowsMessageReachesTheAgentShortAndOnOneLine` | |
| tests/preview/screenshots.rs::a_second_request_while_one_waits_is_refused_and_the_first_is_not_disturbed | covered by `wails/preview/screenshots_test.go::TestASecondRequestWhileOneWaitsIsRefusedAndTheFirstIsNotDisturbed` | |
| tests/preview/screenshots.rs::the_size_reported_is_the_pngs_own | covered by `wails/preview/screenshots_test.go::TestTheSizeReportedIsThePNGsOwn` | |
| tests/preview/screenshots.rs::a_png_signature_without_a_header_chunk_or_a_json_answer_without_a_message_is_refused | covered by `wails/preview/screenshots_test.go::TestAPNGSignatureWithoutAHeaderChunkOrAJSONAnswerWithoutAMessageIsRefused` | |
| tests/preview/screenshots.rs::when_two_windows_answer_the_first_wins_and_one_file_is_saved | covered by `wails/preview/screenshots_test.go::TestWhenTwoWindowsAnswerTheFirstWinsAndOneFileIsSaved` | |
| tests/preview/screenshots.rs::a_command_that_goes_away_frees_the_project_for_the_next_one | covered by `wails/preview/screenshots_test.go::TestACommandThatGoesAwayFreesTheProjectForTheNextOne` | |
| tests/preview/screenshots.rs::a_screenshot_that_cannot_be_saved_says_so_instead_of_blaming_the_windows | covered by `wails/preview/screenshots_test.go::TestAScreenshotThatCannotBeSavedSaysSoInsteadOfBlamingTheWindows` | |
| tests/preview/watch.rs::edits_emit_fs_change_and_ignored_dirs_stay_quiet | covered by `wails/preview/watch_test.go::TestEditsEmitFsChangeAndIgnoredDirsStayQuiet` | |

### `tests/projects/`

| Rust test | Covered by | Ported to |
|---|---|---|
| tests/projects/managed_git.rs::on_sigterm_the_daemon_waits_for_the_identity_scan_git_it_started | | ported to `wails/cmd/orso/managedgit_port_test.go::TestOnSigtermTheDaemonWaitsForTheIdentityScanGitItStarted` |
| tests/projects/project_init.rs::missing_settings_skips_devserver_until_init | covered by `wails/preview/devserver_test.go::TestMissingSettingsSkipsDevServerUntilInit` | |
| tests/projects/project_init.rs::resume_all_skips_projects_without_orso_json | covered by `wails/preview/devserver_test.go::TestResumeAllSkipsProjectsWithoutSettings` | |
| tests/projects/project_init.rs::init_http_writes_orso_yml_and_starts_preview | covered by `wails/projects/projects_test.go::TestInitHTTPWritesOrsoYmlAndStartsPreview` | |
| tests/projects/projects.rs::create_copies_template_inits_git_and_returns_id_and_port | covered by `wails/projects/projects_test.go::TestCreateCopiesTemplateInitsGitAndReturnsIDAndPort` | |
| tests/projects/projects.rs::duplicate_names_get_distinct_ids_dirs_and_ports | covered by `wails/projects/projects_test.go::TestDuplicateNamesGetDistinctIDsDirsAndPorts` | |
| tests/projects/projects.rs::create_does_not_reuse_an_existing_unregistered_directory | covered by `wails/projects/projects_test.go::TestCreateDoesNotReuseAnExistingUnregisteredDirectory` | |
| tests/projects/projects.rs::concurrent_creates_do_not_collide | covered by `wails/projects/projects_test.go::TestConcurrentCreatesDoNotCollide` | |
| tests/projects/projects.rs::invalid_create_requests_use_error_envelope | covered by `wails/projects/projects_test.go::TestInvalidCreateRequestsUseErrorEnvelope` | |
| tests/projects/projects.rs::delete_requires_confirm_then_removes_dir | covered by `wails/projects/projects_test.go::TestDeleteRequiresConfirmThenRemovesDir` | |
| tests/projects/projects.rs::delete_only_touches_registered_projects | covered by `wails/projects/projects_test.go::TestDeleteOnlyTouchesRegisteredProjects` | |
| tests/projects/projects.rs::registry_survives_restart | covered by `wails/projects/projects_test.go::TestRegistrySurvivesRestart` | |
| tests/projects/projects.rs::corrupt_registry_is_quarantined_under_a_unique_name | covered by `wails/projects/projects_test.go::TestCorruptRegistryIsQuarantinedUnderAUniqueName` | |
| tests/projects/projects.rs::failed_quarantine_blocks_writes_and_keeps_corrupt_file | | ported to `wails/server/ctl_port_test.go::TestTheDaemonRefusesToStartWhenTheCorruptRegistryCannotBeMovedAside`; `wails/projects/projects_test.go::TestFailedQuarantineBlocksWritesAndKeepsCorruptFile` |
| tests/projects/projects.rs::delete_that_fails_to_commit_leaves_project_intact_and_is_retryable | covered by `wails/projects/projects_test.go::TestDeleteThatFailsToCommitLeavesProjectIntactAndIsRetryable` | |
| tests/projects/projects.rs::cleanup_failure_after_commit_is_non_fatal | covered by `wails/projects/projects_test.go::TestCleanupFailureAfterCommitIsNonFatal` | |
| tests/projects/projects.rs::delete_of_project_whose_dir_vanished_drops_the_entry | covered by `wails/projects/projects_test.go::TestDeleteOfProjectWhoseDirVanishedDropsTheEntry` | |
| tests/projects/projects.rs::trash_leftovers_are_purged_on_start | covered by `wails/projects/projects_test.go::TestTrashLeftoversArePurgedOnStart` | |
| tests/projects/projects.rs::project_endpoints_require_auth | covered by `wails/projects/projects_test.go::TestProjectEndpointsRequireAuth`; `wails/server/server_test.go::TestProtectedRouteWithoutTokenIsUnauthEnvelope` | |
| tests/projects/projects.rs::real_npm_install_and_site_builds | | ported to `wails/server/devserver_port_test.go::TestRealNpmInstallAndSiteBuilds` |
| tests/projects/projects.rs::new_projects_carry_a_local_identity_and_it_can_be_replaced | covered by `wails/projects/projects_test.go::TestNewProjectsCarryALocalIdentityAndItCanBeReplaced` | |
| tests/projects/projects.rs::startup_gives_older_projects_a_local_identity | covered by `wails/projects/projects_test.go::TestStartupGivesOlderProjectsALocalIdentity` | |
| tests/projects/projects.rs::startup_repairs_a_half_written_identity | covered by `wails/projects/projects_test.go::TestStartupRepairsAHalfWrittenIdentity` | |
| tests/projects/projects.rs::create_from_clone_copies_the_repo_records_it_and_sets_the_identity | covered by `wails/projects/projects_test.go::TestCreateFromCloneCopiesTheRepoRecordsItAndSetsTheIdentity` | |
| tests/projects/projects.rs::clone_with_invalid_settings_still_opens | covered by `wails/projects/projects_test.go::TestCloneWithInvalidSettingsStillOpens` | |
| tests/projects/projects.rs::clone_without_settings_file_skips_install | covered by `wails/projects/projects_test.go::TestCloneWithoutSettingsFileSkipsInstall` | |
| tests/projects/projects.rs::failed_clone_leaves_nothing_behind | covered by `wails/projects/projects_test.go::TestFailedCloneLeavesNothingBehind` | |
| tests/projects/projects.rs::protection_hint_dismissal_is_persisted_per_project | covered by `wails/projects/projects_test.go::TestProtectionHintDismissalIsPersistedPerProject` | |
| tests/projects/projects.rs::branch_protection_doc_ships_with_the_daemon | | ported to `wails/server/ctl_port_test.go::TestBranchProtectionDocShipsWithTheDaemon` |
| tests/projects/template_deploy.rs::preview_alias_follows_the_branch_name | covered by `wails/projects/units_test.go::TestPreviewAliasFollowsTheBranchName` | |
| tests/projects/template_deploy.rs::long_branches_are_cut_to_fit_and_stay_distinct | covered by `wails/projects/units_test.go::TestLongBranchesAreCutToFitAndStayDistinct` | |
| tests/projects/template_deploy.rs::preview_alias_neutralises_shell_metacharacters | covered by `wails/projects/units_test.go::TestPreviewAliasNeutralisesShellMetacharacters` | |
| tests/projects/template_deploy.rs::deploy_commands_use_the_sanitised_alias_not_the_raw_head_ref | covered by `wails/projects/units_test.go::TestDeployCommandsUseTheSanitisedAliasNotTheRawHeadRef` | |
| tests/projects/template_deploy.rs::pr_previews_check_out_the_head_sha_they_record_the_deployment_for | covered by `wails/projects/units_test.go::TestPRPreviewsCheckOutTheHeadSHATheyRecordTheDeploymentFor` | |

### `tests/settings/`

| Rust test | Covered by | Ported to |
|---|---|---|
| tests/settings/features.rs::nothing_is_turned_on_until_saved | covered by `wails/settings/setup_test.go::TestNothingIsTurnedOnUntilSaved` | |
| tests/settings/features.rs::turned_on_features_read_back_without_repeats | covered by `wails/settings/setup_test.go::TestTurnedOnFeaturesReadBackWithoutRepeats` | |
| tests/settings/features.rs::an_empty_list_turns_everything_off_again | covered by `wails/settings/setup_test.go::TestAnEmptyListTurnsEverythingOffAgain` | |
| tests/settings/features.rs::a_list_that_is_not_short_feature_ids_is_refused_and_the_file_kept | covered by `wails/settings/setup_test.go::TestAListThatIsNotShortFeatureIdsIsRefusedAndTheFileKept` | |
| tests/settings/features.rs::needs_the_daemon_token | covered by `wails/settings/schema_test.go::TestFeaturesNeedTheDaemonToken` | |
| tests/settings/features.rs::an_unreadable_file_reads_as_nothing_turned_on | covered by `wails/settings/setup_test.go::TestAnUnreadableFileReadsAsNothingTurnedOn` | |
| tests/settings/keybindings.rs::reads_null_until_overrides_are_saved | covered by `wails/settings/setup_test.go::TestReadsNullUntilOverridesAreSaved` | |
| tests/settings/keybindings.rs::saved_overrides_read_back_with_null_as_no_key | covered by `wails/settings/setup_test.go::TestSavedOverridesReadBackWithNullAsNoKey` | |
| tests/settings/keybindings.rs::an_empty_map_is_saved_so_reset_all_survives_a_relaunch | covered by `wails/settings/setup_test.go::TestAnEmptyMapIsSavedSoResetAllSurvivesARelaunch` | |
| tests/settings/keybindings.rs::overrides_that_are_not_a_map_of_key_strings_or_null_are_refused_and_the_file_kept | covered by `wails/settings/setup_test.go::TestOverridesThatAreNotAMapOfKeyStringsOrNullAreRefusedAndTheFileKept` | |
| tests/settings/keybindings.rs::more_than_100_entries_are_refused_and_100_are_kept | covered by `wails/settings/setup_test.go::TestMoreThan100EntriesAreRefusedAnd100AreKept` | |
| tests/settings/keybindings.rs::a_body_over_8_kb_is_refused_and_the_file_kept | covered by `wails/settings/setup_test.go::TestABodyOver8KBIsRefusedAndTheFileKept` | |
| tests/settings/keybindings.rs::a_body_just_under_8_kb_is_saved | covered by `wails/settings/setup_test.go::TestABodyJustUnder8KBIsSaved` | |
| tests/settings/keybindings.rs::a_file_that_is_not_a_map_reads_as_no_overrides | covered by `wails/settings/setup_test.go::TestAFileThatIsNotAMapReadsAsNoOverrides` | |
| tests/settings/keybindings.rs::saving_requires_the_token_too | covered by `wails/settings/schema_test.go::TestKeybindingsSavingRequiresTheTokenToo` | |
| tests/settings/keybindings.rs::requires_the_token | covered by `wails/settings/schema_test.go::TestKeybindingsRequireTheToken` | |
| tests/settings/managed_git.rs::daemon_downloads_git_then_runs_it_through_the_launcher | | ported to `wails/cmd/orso/managedgit_port_test.go::TestTheDaemonDownloadsGitThenRunsItThroughTheLauncher` |
| tests/settings/managed_git.rs::while_git_downloads_every_git_helper_answers_git_not_ready | | ported to `wails/server/managedgit_port_test.go::TestWhileGitDownloadsEveryGitHelperAnswersGitNotReady` (11 of Rust's 12 helpers: Go has no `commit_paths`; content commits go through `platform.CheckpointPaths`, which it checks) |
| tests/settings/managed_git.rs::when_git_is_ready_orso_runs_the_launcher_and_site_tools_find_it_first | | ported to `wails/server/managedgit_port_test.go::TestWhenGitIsReadyOrsoRunsTheLauncherAndSiteToolsFindItFirst` |
| tests/settings/managed_git.rs::when_node_installs_after_git_is_ready_site_tools_find_managed_node | | ported to `wails/server/managedgit_port_test.go::TestWhenNodeInstallsAfterGitIsReadySiteToolsFindManagedNode` |
| tests/settings/managed_git.rs::when_node_updates_site_tools_move_to_the_new_node | | ported to `wails/server/managedgit_port_test.go::TestWhenNodeUpdatesSiteToolsMoveToTheNewNode` |
| tests/settings/managed_git.rs::the_node_download_request_answers_after_site_tools_have_managed_node | | ported to `wails/server/managedgit_port_test.go::TestTheNodeDownloadRequestAnswersAfterSiteToolsHaveManagedNode` |
| tests/settings/managed_git.rs::runtimes_snapshot_reports_managed_git_and_its_download_size | | ported to `wails/server/managedgit_port_test.go::TestRuntimesSnapshotReportsManagedGitAndItsDownloadSize` |
| tests/settings/managed_git.rs::setup_status_git_waits_for_managed_git_even_with_a_system_git | | ported to `wails/server/managedgit_port_test.go::TestSetupStatusGitWaitsForManagedGitEvenWithASystemGit` |
| tests/settings/managed_git.rs::setup_status_git_stays_true_while_an_older_git_runs_during_an_update | | ported to `wails/server/managedgit_port_test.go::TestSetupStatusGitStaysTrueWhileAnOlderGitRunsDuringAnUpdate` |
| tests/settings/managed_git.rs::on_linux_the_snapshot_has_no_git_and_status_finds_the_system_one | | ported to `wails/settings/managedgit_port_test.go::TestOnLinuxTheSnapshotHasNoGitAndStatusFindsTheSystemOne` |
| tests/settings/managed_git.rs::with_a_lock_that_pins_no_git_status_finds_the_system_one | | ported to `wails/server/managedgit_port_test.go::TestWithALockThatPinsNoGitStatusFindsTheSystemOne` |
| tests/settings/settings.rs::get_without_file | covered by `wails/settings/http_test.go::TestGetWithoutFile` | |
| tests/settings/settings.rs::get_reports_the_normalized_site_root | covered by `wails/settings/http_test.go::TestGetReportsTheNormalizedSiteRoot` | |
| tests/settings/settings.rs::get_reports_field_errors | covered by `wails/settings/http_test.go::TestGetReportsFieldErrors` | |
| tests/settings/settings.rs::save_on_change_writes_and_checkpoints | covered by `wails/settings/http_test.go::TestSaveOnChangeWritesAndCheckpoints` | |
| tests/settings/settings.rs::save_keeps_unknown_keys | covered by `wails/settings/http_test.go::TestSaveKeepsUnknownKeys` | |
| tests/settings/settings.rs::save_on_main_requires_change | covered by `wails/settings/http_test.go::TestSaveOnMainRequiresChange` | |
| tests/settings/settings.rs::save_with_stale_hash | covered by `wails/settings/http_test.go::TestSaveWithStaleHash` | |
| tests/settings/settings.rs::save_rejects_invalid | covered by `wails/settings/http_test.go::TestSaveRejectsInvalid` | |
| tests/settings/settings.rs::get_reports_publishing_defaults_and_errors | covered by `wails/settings/http_test.go::TestGetReportsPublishingDefaultsAndErrors` | |
| tests/settings/settings.rs::save_writes_publishing_fields_and_rejects_bad_ones | covered by `wails/settings/http_test.go::TestSaveWritesPublishingFieldsAndRejectsBadOnes` | |
| tests/settings/settings.rs::save_repairs_invalid_json | covered by `wails/settings/http_test.go::TestSaveRepairsInvalidJSON` | |
| tests/settings/settings.rs::get_returns_the_file_text_and_name | covered by `wails/settings/http_test.go::TestGetReturnsTheFileTextAndName` | |
| tests/settings/settings.rs::get_reports_broken_yaml_as_a_file_error | covered by `wails/settings/http_test.go::TestGetReportsBrokenYAMLAsAFileError` | |
| tests/settings/settings.rs::save_source_keeps_comments_and_layout | covered by `wails/settings/http_test.go::TestSaveSourceKeepsCommentsAndLayout` | |
| tests/settings/settings.rs::save_source_rejects_bad_yaml_and_bad_values | covered by `wails/settings/http_test.go::TestSaveSourceRejectsBadYAMLAndBadValues` | |
| tests/settings/settings.rs::save_source_to_a_json_project_stays_json | covered by `wails/settings/http_test.go::TestSaveSourceToAJSONProjectStaysJSON` | |
| tests/settings/settings.rs::save_as_orso_yml_converts_a_json_project | covered by `wails/settings/http_test.go::TestSaveAsOrsoYmlConvertsAJSONProject` | |
| tests/settings/settings.rs::save_as_another_file_is_refused | covered by `wails/settings/http_test.go::TestSaveAsAnotherFileIsRefused` | |
| tests/settings/setup.rs::status_reports_runtime_and_opencode_needs_sign_in_for_free_models | covered by `wails/settings/setup_assistant_test.go::TestStatusReportsRuntimeAndOpenCodeNeedsSignInForFreeModels` | |
| tests/settings/setup.rs::runtimes_snapshot_has_node_and_providers | covered by `wails/settings/setup_assistant_test.go::TestRuntimesSnapshotHasNodeAndProviders` | |
| tests/settings/setup.rs::download_returns_ready_status_and_emits_events | covered by `wails/settings/setup_assistant_test.go::TestDownloadReturnsReadyStatusAndEmitsEvents` | |
| tests/settings/setup.rs::cancel_and_retry_return_runtime_status | covered by `wails/settings/setup_assistant_test.go::TestCancelAndRetryReturnRuntimeStatus` | |
| tests/settings/setup.rs::verify_runs_the_resolved_acp_command | covered by `wails/settings/setup_assistant_test.go::TestVerifyRunsTheResolvedACPCommand` | |
| tests/settings/setup.rs::sign_in_reads_the_url_and_cancels_the_process | covered by `wails/settings/setup_assistant_test.go::TestSignInReadsTheURLAndCancelsTheProcess` | |
| tests/settings/setup.rs::claude_chat_ready_after_the_adapter_is_installed | covered by `wails/settings/setup_assistant_test.go::TestClaudeChatReadyAfterTheAdapterIsInstalled` | |
| tests/settings/setup.rs::failed_adapter_install_keeps_claude_unready_with_a_plain_reason | covered by `wails/settings/setup_assistant_test.go::TestFailedAdapterInstallKeepsClaudeUnreadyWithAPlainReason` | |
| tests/settings/setup.rs::verify_installs_the_adapter_before_the_handshake | covered by `wails/settings/setup_assistant_test.go::TestVerifyInstallsTheAdapterBeforeTheHandshake` | |
| tests/settings/setup_status.rs::reports_git_and_gh_found_and_no_agents_on_search_path | covered by `wails/settings/setup_test.go::TestReportsGitAndGhFoundAndNoAgentsOnSearchPath` | |
| tests/settings/setup_status.rs::reports_everything_missing_on_an_empty_search_path | covered by `wails/settings/setup_test.go::TestReportsEverythingMissingOnAnEmptySearchPath` | |
| tests/settings/setup_status.rs::an_agent_on_the_search_path_is_available | covered by `wails/settings/setup_test.go::TestAnAgentOnTheSearchPathIsAvailable` | |
| tests/settings/setup_status.rs::a_saved_github_session_counts_as_signed_in | | ported to `wails/server/github_port_test.go::TestASavedGithubSessionCountsAsSignedInForSetup` |
| tests/settings/setup_status.rs::requires_the_token | covered by `wails/settings/schema_test.go::TestSetupStatusRequiresTheToken` | |

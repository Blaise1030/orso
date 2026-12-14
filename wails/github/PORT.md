# github port status (src/github → wails/github)

Rust tests in scope: 124 (104 in `src/github/mod.rs`, 5 in `cache.rs`, 15 in
`tests/github/github.rs`; earlier notes said 122 / 13 — the integration file has 15).
Ported with a passing Go equivalent: 116 (all 104 + 5 unit tests, 7 integration tests).
Partly ported (not counted): 3. Not ported (another module's route or middleware): 5. Run:
`cd wails && go vet ./github && go test -count=1 ./github`.

Tests never reach GitHub (httptest servers) or run the machine's `gh` (fake shell scripts).

## Routes (`src/github/http.rs`)

| Route | Status |
|---|---|
| `GET /api/github/status` | ported |
| `POST /api/github/device` | ported |
| `POST /api/github/device/poll` | ported |
| `POST /api/github/signout` | ported |
| `GET /api/github/repos` | ported |
| `POST /api/github/clone` | not this module: `projects::clone` (projects port) |

Identity changes reach the projects through `IdentityApplier` (declared here; the projects
port implements it with `apply_identity`). `Register(mux, auth, projects)` wires the routes.

## `GithubAuth` and helpers (`mod.rs`) — all ported

| Item | Go |
|---|---|
| `open`, `status`, CLI state cache, `token`, `identity`, `note_applied`, `applied_guard` | `Open`, `Status`, `cliState`, `Token`, `Identity`, `NoteApplied`, `ApplyCurrent` (github.go, http.go) |
| device flow, `commit_session` (0600), `sign_out`, `sign_out_if_token` | github.go |
| `repos`, `repos_checked`, `cli_repos`, `fetch_user` | github.go |
| `clone_url`, `git_env`, `git_auth_env`, `git_cli_env`, `global_git_identity`, `validate_repo`, `pr_title`, `pr_body`, `not_signed_in` | github.go |
| REST plumbing + `cache.rs` | `getJSON`, `cachedGet`, `apiJSON`, `apiRaw`, `parse`, `githubError`, `ghHTTPStatus` (github.go, cache.go); `ghAPIError`, `getAll` (pulls.go) |
| `find_pr`, `signed_in_login`, `can_push`, `main_head`, `ensure_head` | github.go |
| `close_pr`, `create_draft_pr` (+ labels), `mark_ready_for_review`, `convert_to_draft`, `set_pr_draft_mutation`, `graphql_url` | `ClosePR`, `CreateDraftPR`, `MarkReadyForReview`, `ConvertToDraft`, `setPRDraft`, `graphqlURL` (pulls.go) |
| `merge_pr`, `publish_refused`, `merge_method_refused`, `publish_failed`, `pr_status`, `pr_ref`, `pr_states`, `pull_and_state`, `pr_state`, `sent_back`, `latest_decisions` | `MergePR`, `PRStatus`, `PRRef`, `PRStates`, … (pulls.go) |
| `review_inbox`, `open_task_pulls`, `closed_reviews`, `review_detail`, `conversation`, `timeline`, `reviewers`, `my_review_state`, `comment_counts`, `add_comment`, `submit_review`, `submit_review_event`, `review_item` | `ReviewInbox`, `OpenTaskPulls`, `ClosedReviews`, `ReviewDetail`, `Conversation`, `AddComment`, `SubmitReview`, `SubmitReviewEvent`, … (pulls.go) |
| `commit_files_to_branch`, `commit_blobs`, `git_post`, `clean_review_assets`, `assets_write_error`, `raw_file`, `raw_blob_url` | `CommitFilesToBranch`, `CleanReviewAssets`, `RawFile`, `RawBlobURL`, … (pulls.go) |
| `live_url`, `preview_url`, `deploy_state`, `aggregate_checks`, `deploy_state_of`, `production_url_from_preview`, `project_worker_name`, `worker_name_from_wrangler`, `is_http_url` | `LiveURL`, `PreviewURL`, `DeployState`, `ProjectWorkerName`, `WorkerNameFromWrangler`, … (pulls.go) |
| `main_protection`, `branch_settings_url` | `MainProtection`, `BranchSettingsURL` (pulls.go) |
| `src/main.rs` GitHub flags/env (`ORSO_GITHUB_CLIENT_ID`, `_API_URL`, `_WEB_URL` (defaults to the API URL), `_GIT_URL`, `_CACHE_TTL_MS`), `config::resolve_gh` | `ConfigFromEnv`, `ResolveGh` (config.go) |

Go shapes for Rust `Option`s: a missing PR / pull is `nil`; a missing URL from `PreviewURL` /
`LiveURL` / `ProjectWorkerName` is `""` / `false`; `ClosePR` returns 0 for "no open PR";
`AssetsCleanup{}` is `Nothing`. `MergeMethod` and `Decision` are local string types
(`settings::MergeMethod`, `review` `Decision`).

## Interfaces for the integrator

- `IdentityApplier` (`ApplyIdentity(Identity)`) — projects port (`apply_identity`).
- `ProjectWorkerName(project, siteDir func(project) (string, error))` — `siteDir` is
  `settings::load(project).site_dir(project)` from the settings port.

## Tests

Ported (116): every `mod.rs` and `cache.rs` test, under the Rust name in CamelCase
(github_test.go, cache_test.go, pulls_test.go). `get_cache_forgets_a_repository_after_a_write_to_it`
writes through `AddComment` as in Rust; `head_check_reads_past_the_get_cache` goes through
`SubmitReview`. From `tests/github`: sign_in_is_unavailable_without_a_client_id,
expired_token_signs_out_on_repos, cli_identity_falls_back_*, cli_status_is_cached_between_calls,
gh_not_logged_in_error_on_repos_*, oauth_session_takes_priority_over_the_cli,
status_applies_the_cli_identity_to_existing_projects (projects replaced by a fake
`IdentityApplier`; the git config writes are the projects port's to test).

Partly ported (not counted): sign_in_open_repo_and_author_commits,
cli_login_signs_in_lists_repos_and_clones_*, logged_out_cli_is_not_signed_in — the clone and
commit-author steps go through `POST /api/github/clone` and project git config, which belong to
projects.

Not ported (other modules' routes, wired by the integrator): publish_pushes_and_merges_* (changes
publish route), deploy_status_reports_the_merged_commits_checks and
deploy_url_reports_a_building_or_failed_deploy_* (`/api/projects/{id}/deploy[-url]`, projects;
the GitHub half, `DeployState` / `PreviewURL` over check runs, is covered by
deploy_state_reads_the_merge_commits_check_runs and preview_url_*),
github_endpoints_require_auth (bearer middleware is platform's),
project_named_clone_can_still_be_deleted (projects).

Two extra Go tests: `ConfigFromEnv` and `WorkerNameFromWrangler` (no Rust test covers them).

## Differences from Rust

- Cache keys hash the token with SHA-256 (Rust: `DefaultHasher`); keys are process-local.
- Through `gh`, `apiJSON` reports an unparsable body as "unexpected response from GitHub"
  (Rust says "…from the GitHub CLI").
- `PRStates`: a lookup past its timeout keeps running in the background (bounded by the HTTP
  client's 30 s timeout) where Rust drops the future. `MainProtection` cancels its requests.
- `encoding/json` matches GitHub's field names case-insensitively and accepts `null` for the
  string fields serde would reject; no test depends on either.
- `ConfigFromEnv` ignores an unparsable `ORSO_GITHUB_CACHE_TTL_MS` (clap would refuse to start).

## Needs from platform

- A `GITHUB_ERR` (502) constructor in `platform/error.go`; this package builds it locally
  (`githubErr`).
- Bearer-token auth middleware for `/api/*` (github_endpoints_require_auth).
- Daemon wiring: `github.Open(github.ConfigFromEnv(os.Getenv), "{projects}/.orso")`,
  `NoteApplied` at start, and `github.Register(mux, auth, projects)` in `daemon.go`, once the
  projects port provides an `IdentityApplier`.

## Managed git (403d4989)

`globalGitIdentity` runs the process-wide git; while it downloads the gh answer isn't cached,
so the first call once git is ready reads the global identity. `IdentityApplier.ApplyIdentity`
returns false while git downloads and `ApplyCurrent` then records nothing. Tests:
managedgit_test.go (the three Rust tests).

## Default branch (26d8cc42)

`CreateDraftPR(repo, head, base, …)`, `OpenTaskPulls(repo, labels, live)`, `MainHead(repo, live)`,
`LiveURL(repo, live, worker)` and `MainProtection(repo, live)` take the project's default branch
(callers pass `platform.DefaultBranch`) instead of naming `main`. Tests pass `"main"` like Rust;
`TestCreateDraftPRSendsTitleBodyAndDraft` also opens one into `master`.

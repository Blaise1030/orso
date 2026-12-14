# changes — port status

Port of `src/changes/` (mod.rs, http.rs, conflicts.rs, conflict_sessions.rs, conflict_preview.rs,
sync_chat.rs). `go vet ./changes && go test -count=1 ./changes` pass.

## Routes

| Route | Status |
|---|---|
| `POST /api/changes` | ported |
| `GET /api/changes` (PR states, remote task rows, unmarking) | ported |
| `GET /api/changes/active` | ported |
| `POST /api/changes/leave` | ported |
| `POST /api/changes/update` (Get latest, conflict sessions, pending update while an agent runs) | ported |
| `GET /api/changes/sync` (Get latest needed?) | ported |
| `GET /api/changes/live` | ported |
| `GET /api/changes/conflicts`, `GET /api/changes/conflicts/{id}` | ported |
| `GET /api/changes/conflicts/{id}/previews`, `…/previews/page` | ported |
| `POST /api/changes/conflicts/{id}/choice`, `/finish`, `/abandon` | ported |
| `GET/POST /api/changes/conflicts/{id}/sync`, `POST …/sync/{chat}/end` | ported |
| `DELETE /api/changes/{branch}` (closes PR, deletes remote branch) | ported |
| `POST /api/changes/{branch}/switch` (with `remote`: pick up a task PR) | ported |
| `POST /api/changes/{branch}/share`, `/cleanup`, `/ready`, `/draft`, `/publish` | ported |
| `GET /api/changes/{branch}/status`, `/edits` | ported (one `{branch}/{action}` dispatcher; Go's mux calls `{branch}/status` and `conflicts/{id}` overlapping) |
| `GET /api/branch-diff` | ported |
| `GET /api/docs/branch-protection` | ported (embedded copy, see below) |
| `GET /api/projects/{id}/deploy`, `/deploy-url` | ported |

## Public API

- Branches: `Create`, `Get`, `Active`, `List`, `Switch`, `LeaveToMain`, `HasEdits`, `Discard`, `SetDescription`, `SetTitle`, `IsTaskBranch`, `IsMain`, `BranchName`, `DisplayTitle`, `RequireChange`.
- Remote: `Push`, `PickUp`, `IntegrateRemote`, `CheckCleanup`, `Cleanup`, `PRMatches`, `WasPushed`, `DeleteRemote`, `IsCheckedOut`, `HasLocalBranch`.
- Get latest: `GetLatest`, `GetLatestLeavingCheckout`, `NeedsLatest`, `TipIs`, `CheckGitVersion`.
- Conflicts: `ConflictSessions` (`Start/Get/List/Choose/Finish/FinishValidated/Abandon/ActiveIDs`), `AdvanceBranch`, `MergeCommit`, `PreviewCommit`, `Text`.
- Previews: `ConflictPreviews` (`Prepare/Serve/HasPage/IsInvalid/RemoveSession/RemoveSource/Prune/Startup/Shutdown`), `StartupSweep`, `LinkNodeModules`.
- Sync chat (on `*Service`): `StartSync`, `EndSync`, `End`, `WatchTurn`, `OnTurnEnd`, `Recover`, `Sweep`, `Land`; `Verify`, `Intro`, `OpeningPrompt`, `Title`, `Label`, `PagesNeedingDecision`, `RemoveWorktree`, the writer-facing copy constants.
- Wiring: `New(Deps) *Service`, `(*Service).Register(mux)`, `FinishPendingUpdate`. `Register(mux, projects)` stays for `main.go` (no GitHub, chats or previews wired).

## Interfaces for the integrator (deps.go)

| Interface | Satisfied by |
|---|---|
| `GitHub` | wails/github (GithubAuth: token/CLI sign-in, git env, PR calls, protection, deploys) |
| `Settings` (`PRLabels`, `MergeMethod`, `Folders`) | wails/settings |
| `DevServers.Start(project)` | wails/preview |
| `SnapshotBuilder`, `OriginOpener` (in `ConflictPreviews`) | wails/preview (snapshot build, `OriginServer` bind) |
| `SyncStore` | wails/chat history |
| `Chats` | wails/chat manager + `ensure_agent` / `acp_argv_for` |
| `Deps.HintDismissed` | wails/projects |
| `Service.End`, `Service.WatchTurn` | consumed by wails/chat (`SyncChats`) |

Daemon wiring: call `OnTurnEnd` and `FinishPendingUpdate` from the chat turn-end hook, `Recover` and `Previews.Startup` at boot, `Sweep` on a timer, `Previews.Shutdown` at exit.

## Tests

Rust: 160 in `tests/changes/` + 26 unit tests in `src/changes/` = 186. Ported: 184.

GitHub and the chat manager are fakes of the interfaces above (`testkit_test.go`, `synckit_test.go`); builds run `scripts.build` with `sh` through a fake `npm`.

Not ported (belong to wails/chat routes):
- `post_message_after_restart_uses_the_sync_worktree` (`POST /api/chat/…/message`).
- `a_sync_chat_without_a_worktree_never_uses_the_project_checkout` (same route).

Ported in part (the rest is another module's):
- `message_during_checking_is_rejected`, `turn_end_locks_the_composer…`: the chat route's 409 is wails/chat's; the phase and single land are tested here.
- `deleting_a_sync_chat_ends_it`: goes through `Service.End` rather than `DELETE /api/chat`.
- `switch_remote_fetches_with_the_signed_in_token`: the auth header comes from the fake `GitEnv`; building it is wails/github's.
- `http_cleanup_asks_github_through_the_cli…`: a seam signed in without a token stands in for the fake `gh`.
- `each_snapshot_is_served_at_the_root_of_its_own_origin`: the origin token/401/302 are wails/preview's `OriginServer`.
- `http_ready/draft/publish_only_accept_this_projects_changes` are one table test.

## Known differences

- `branch-protection.md` is a copy of `docs/branch-protection.md` (go:embed can't leave wails/). shortcut in http.go.
- `GITHUB_ERR` is built locally (`githubErr`, status 502); platform has no constructor for it.

## Needs from platform

- A `GithubErr` constructor in wails/platform to replace the local `githubErr`.

## Managed git (403d4989)

Every git call (`gitRaw`, `runPlain`, `update-ref --stdin`, worktree prune) starts through
`platform.GitCommand`, so it runs the managed git and answers `git_not_ready` while it
downloads. `ConflictPreviews` keeps sides turned away with `git_not_ready` (and the startup
prunes) and builds them on `git.ready` (`RerunWhenGitReady`, started by `server`); remove/prune/
shutdown forget waiting sides. `StartupSweep` returns the repos it could not prune. Tests:
managedgit_test.go (conflict_preview.rs's two waiting tests, the process-wide prune and
conflicts.rs's process-wide git). Not ported: mod.rs `get_latest_runs_the_process_wide_git`
(covered by the shared `gitRaw` path).

## Default branch (26d8cc42)

Every use of `main` goes through `DefaultBranch` (= `platform.DefaultBranch`, src/git.rs
`default_branch`): create (fetch, start point, dirty carry), `IsTaskBranch`/marked branches,
list, pick up, leave, discard, `RequireChange`, `HasEdits`, `NeedsLatest`, Get latest (fetch,
fast-forward, "Get latest from <default>", the untracked-files message), conflict sessions'
merge message, cleanup (fetch, messages, checkout) and the update route's incoming ref.
`IsMain` became `IsDefaultBranch(branch, default)`, still case-insensitive. The `GitHub` seam
takes the live branch: `OpenTaskPulls(repo, labels, live)`, `CreateDraftPR(repo, branch, base,
…)`, `MainProtection(repo, live)`, `LiveURL(repo, live, worker)`, `MainHead(repo, live)`. Wire:
`GET /api/changes` adds `defaultBranch`; leave, cleanup and delete answer it as `branch`.
Tests: default_branch_test.go ports tests/changes/default_branch.rs (all but the review test,
which is in wails/review). `routes_name_master_as_the_live_branch` runs against a recording fake
`GitHub` (which live branch each call named) instead of a fake HTTP API, and clones with plain
`git clone` instead of the projects registry; `a_template_project_lists_main_as_the_live_branch`
uses a seeded `init -b main` repo. Go-only extra in that test: DELETE answers `master`.

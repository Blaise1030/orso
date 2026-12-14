# checkpoints: port status (src/checkpoints + the history half of src/git.rs)

| Rust | Go | Status |
|---|---|---|
| `GET /api/checkpoints?project=` | `Register` → `list` | ported |
| `GET /api/checkpoints/{sha}/diff?project=` | `Register` → `diff` | ported (text/plain) |
| `POST /api/checkpoints/{sha}/restore {project}` | `Register` → `restore` | ported; ungated on main as in Rust |
| commit_message / checkpoint_subject_from_draft | `CommitMessage`, `CheckpointSubjectFromDraft` | ported |
| require_change | `RequireChange(platform.Project)` | ported |
| finish_turn / TurnOutcome | `FinishTurn(events, projects, id, summary, pendingUpdate)` / `TurnOutcome` | ported; `pendingUpdate` is changes `finish_pending_update` (nil for none), run in the background after the commit step like Rust's `tokio::spawn` |
| git::log / head / diff / restore / resolve | `Log`, `Head`, `Diff`, `Restore`, `resolve` | ported here (platform/git.go is read-only for us) |
| git::checkpoint (returning the Checkpoint) | `Create` (`platform.CheckpointSHA`, then reads that commit) | ported |
| git::changed_paths, github_avatar | `ChangedPaths`, `GithubAvatar` | ported |
| settings::site_prefix | `SiteScope` func passed to `Register` | interface; the daemon passes the settings port's `SitePrefix` |

Wiring (not done, not this package's file): `checkpoints.Register(mux, projects, func(dir string) string { return settings.SitePrefix(dir, …) })`.

## Tests
Rust tests in scope: 23 (tests/checkpoints/checkpoints.rs 15, src/checkpoints/http.rs 8).
Ported and passing: 23. 11 here, 4 file-API ones in wails/files, the 8 unit tests as two
table tests (`TestCommitMessage` 5 cases, `TestCheckpointSubjectFromDraft` 3 cases).
endpoints_require_auth_and_are_read_only runs the routes behind `platform.RequireAuth`.
Extra: `TestGithubAvatarComesFromTheNoreplyAddressOnly` (src/git.rs unit test; the function moved here).

## Shortcuts / differences
- Tests use a seeded repo (author "orso", "Initial commit…") instead of the scaffold, and a fake
  `SiteScope` (orso.json root when that folder exists) instead of settings' full validation.
- finish_turn_blocked_on_main_with_remote uses a project with `Repo` set rather than a real clone.

## Platform
Uses `platform.CheckpointSHA` (added for this port; `Checkpoint` now wraps it).

## Managed git (403d4989)

`Log` and `resolve` check git is ready first, so a download is never read as "no commits" or
"no such checkpoint".

## Default branch (26d8cc42)

`RequireChange` and the log's unpublished set use `platform.DefaultBranch` instead of `main`.

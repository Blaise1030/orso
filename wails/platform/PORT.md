# platform: port status (src/fs.rs, events.rs, setup_prefs.rs, shell.rs, auth.rs, config.rs)

`error.go` and `git.go` predate this port; later ports only added to them: `AgentErr`,
`DevserverErr`, `GithubErr` (502, src/domain/error.rs) and `CheckpointSHA` (`Checkpoint` now
wraps it, same behaviour). Everything below is library code;
the routes that use it (`/api/files/*` in src/files, `/api/setup/*` prefs in src/settings) belong
to those modules' ports. Nothing here is wired into `main.go`/`daemon.go`.

| Rust | Go | Status |
|---|---|---|
| fs::tree / read_file / read_raw | `Tree`, `ReadFile`, `ReadRaw` (fs.go, unix only) | ported, every sandbox check |
| fs::write_private, MAX_FILE_BYTES | `WritePrivate`, `MaxFileBytes` | ported |
| fs fd_path (F_GETPATH / /proc/self/fd) | `fdPath` in fs_darwin.go / fs_linux.go | ported; other unix returns an error (as Rust) |
| events::EventBus + kind consts | `EventBus` (`Emit`, `Subscribe` → chan + cancel), `ChangeMerged`… | ported, see lag shortcut |
| setup_prefs::* | `PrefsDir`, `IsDismissed`/`Dismiss`, `AssistantOrder`, `RailOrder`, `KeybindingOverrides`, `ToursSeen`, `Features` + `Save*` | ported; "None" is `ok=false` |
| shell::login_command / login_path / exec_line_with_shim | `LoginCommand(ctx,…)`, `LoginPath`, `ExecLineWithShim` | ported |
| shell::login_shell (getpwuid_r) | `loginShell`: `dscl` on macOS, `/etc/passwd` elsewhere | ported differently (no cgo) |
| auth::check_host / require_auth | `CheckHost(origin, next)`, `RequireAuth(cfg, isPublicShell, next)` | ported; caller passes static.rs `is_public_shell_request` |
| auth::ws_origin_allowed, SESSION_COOKIE | `WSOriginAllowed`, `SessionCookie` | ported |
| config::parse_token / random_token / resolve_token / validate | `ParseToken`, `RandomToken`, `ResolveToken`, `AuthConfig.Validate` | ported |
| config::default_runtime_dir / resolve_gh / hook_exe_path | `DefaultRuntimeDir`, `ResolveGh`, `HookExePath(hookExe)` | ported |
| config::Config, GithubConfig (serve config struct) | none | not ported: the entry point owns it; only `AuthConfig` (origin, no_auth, token) is here |

## Tests
Rust tests in scope: 41 (fs 6, events 2, setup_prefs 8, shell 3, auth 2, config 3, tests/health.rs 17).
Ported and passing: 34 (all 24 unit tests + 10 health.rs auth/Host cases, run against the
middlewares around a stand-in mux). Go-only extras: `TestTreeAndReadsStayInTheSandbox`
(end-to-end sandbox cases), `TestLoginShellFallbackFindsAShell`, `TestHookPathsSkipTheDaemonToken`,
`TestUpstreamErrorsAre502WithTheirCode`.

Not ported (need the real router / CLI, which is not this package):
- health_over_real_socket_returns_200_json, health_returns_ok_json_with_version,
  unknown_route_uses_error_envelope, post_health_uses_error_envelope (405 as BADREQ envelope):
  router behaviour, belongs to the daemon's mux.
- cli_rejects_token_with_reserved_characters, serve_rejects_invalid_token_in_config: CLI/serve;
  the rule itself is covered by `ParseToken`/`AuthConfig.Validate` tests.

## Known differences (shortcut comments in code)
- `classify` (tree listing) uses path-based lstat/EvalSymlinks instead of fstatat/openat on the
  listed dir's fd: a swap mid-listing can leak a sibling's kind/size, never contents (reads always
  go through the O_NOFOLLOW + fd-path check). Upgrade with golang.org/x/sys/unix if approved.
- `EventBus`: a full subscriber (1024 buffered) misses new events; tokio drops the oldest and
  reports Lagged.

## Needs from platform / deps
- Optional: `golang.org/x/sys` as a direct dependency (already in go.sum) for fd-relative
  fstatat/openat in `classify`.

## Managed git (403d4989, src/git.rs, domain/error.rs, events.rs, shell.rs)

| Rust | Go | Status |
|---|---|---|
| `GitBin` (System, NotReady, Managed), `set_git_bin`, `current_git_bin`, `git_bin`, `command`, `std_command` | `GitBin`, `SetGitBin`, `CurrentGitBin`, `GitProgram`, `GitCommand`, `GitCommandContext` (gitbin.go) | ported; every git process in the daemon starts through `GitCommand` (`Git`, `CurrentBranch` here, and each package's own helpers) |
| `ErrorCode::GitNotReady` (`git_not_ready`, 503), `is_not_ready`, `ready()` | `GitNotReadyErr`, `IsGitNotReady`, `GitIsReady` | ported; `Run`/`AsGitErr` pass `git_not_ready` through instead of wrapping it as GIT_ERR; `GetBranchDiff` checks readiness first |
| `GitWaitLog`, `when_ready`, `ReadyTask`, `stop_all`, `events::GIT_READY` | `GitWaitLog`, `WhenGitReady`, `ReadyTask.Stop`, `StopAll`, `GitReady` | ported; the Go event bus has no Lagged signal, so a missed `git.ready` is not re-checked here (the server's follower re-reads git's phase while it is not ready) |
| `shell::with_path_first` | `WithPathFirst` | ported |
| `git::fake`, `test_override`, `test_override_on_this_thread` | `platform/gittest` (`New`, `Use`, `UseFake`) | ported as a process-wide override restored on test cleanup (Go tests in a package run one at a time here, so no per-thread override is needed) |

Tests: `gitbin_test.go` ports the src/git.rs managed-git unit tests (program per GitBin, 503,
every helper through the process-wide git, `when_ready` stop/stop_all deadline/run in progress).

## Default branch (26d8cc42, src/git.rs)

| Rust | Go | Status |
|---|---|---|
| `FALLBACK_DEFAULT_BRANCH`, `default_branch`, `default_branch_from` | `FallbackDefaultBranch`, `DefaultBranch`, `DefaultBranchFrom(out, ok)` (git.go) | ported: `symbolic-ref --quiet refs/remotes/origin/HEAD` through the process-wide git, not cached, no `remote set-head`; unsafe names fall back to `main` |
| `ChangeBranch::is_default` | `IsDefaultBranch` | ported (case-insensitive) |
| `unpublished`, `branch_diff` base | `GetBranchDiff` (`origin/<default>` then `<default>`); unpublished lives in wails/checkpoints and wails/content | ported |

Test: `TestDefaultBranchReadsOriginHeadAndFallsBackToMain` (the src/git.rs unit test).
Difference: Rust's `char::is_alphanumeric` is Unicode Alphabetic/Numeric; Go uses
`unicode.IsLetter || unicode.IsNumber`, which differ only on combining marks (no test depends on it).

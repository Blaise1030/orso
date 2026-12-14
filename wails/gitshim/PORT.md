# gitshim: Rust → Go port status

Source: `src/git_shim.rs` (security-critical: default-deny allowlist for the agent's `git`).
Tests: its `#[cfg(test)]` units here; `tests/git_shim.rs` (runs the binary) in `wails/cmd/orso`.

## Public functions

| Rust | Go | Status |
|---|---|---|
| `ALLOW_ENV`, `REAL_GIT_ENV`, `BLOCKED_MSG`, `DENIED_MSG` | `AllowEnv`, `RealGitEnv`, `BlockedMsg`, `DeniedMsg` | ported |
| `shim_dir` | `ShimDir(projectsDir)` | ported (`.orso` = projects `STATE_DIR`) |
| `is_head_moving`, `is_allowed` (+ `has_forbidden_globals`, `subcommand_start`, `checkout_moves_head`, `branch_is_list_only`, `remote_is_list_only`) | `IsHeadMoving`, `IsAllowed` + same private helpers | ported rule for rule |
| `ensure_shim_dir(&Config)` | `EnsureShimDir(projectsDir, hookExe) (dir, ok)` | ported; pass `platform.HookExePath(cfg.HookExe)` |
| `resolve_system_git` | `ResolveSystemGit` | ported |
| `run` (exec the real git, exit 1 on refusal) | `Run(args) int` (`syscall.Exec`) | ported |
| `real_git`, `is_shim`, `is_executable`, `write_executable`, `sh_quote`, `shim_script` | same, private | ported |

## Tests: 7 of 7 units ported (`gitshim_test.go`)

head_moving_matrix, pass_through_head_moving_negatives, allowlist_allows_repo_work,
allowlist_denies_dangerous_git, resolve_system_git_is_a_path_or_bare_name,
ensure_shim_writes_an_executable_idempotent_launcher (idempotence checked by a reset mtime, not
two reads of the clock), ensure_shim_skips_an_empty_projects_dir.
Go-only: `TestShimScriptQuotesTheBinaryPath`, `TestRealGitSkipsTheShimAndBareNames`,
`TestRunRefusesBeforeExec`.

## Known differences

- An empty `PATH`: Rust's `split_paths("")` yields one empty entry, so it checks `./git` in the
  current directory; Go's `filepath.SplitList("")` yields none, so it never looks there (stricter).
- A bare `git` fallback is resolved with `exec.LookPath` before `syscall.Exec` (Rust `exec` does
  the same PATH search via execvp).

## Used by (integrator)

- `src/http/chat.rs agent_env`: `EnsureShimDir`, `ResolveSystemGit`, `RealGitEnv` — the chat port
  builds the agent env (PATH led by the shim dir, `ORSO_REAL_GIT`). Its test
  `chat_agent_env_sets_real_git_and_prepends_the_shim` belongs there.

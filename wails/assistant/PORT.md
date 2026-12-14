# assistant: port status (src/assistant)

Library code only: src/assistant has no routes. Its HTTP surface (`/api/setup/*` runtime,
provider, registry and agent routes) is in `wails/settings` (setup_assistant.go), which imports
this package. Nothing here is wired into `main.go`/`daemon.go`; see `wails/settings/PORT.md` for
the wiring.

| Rust | Go | Status |
|---|---|---|
| providers: `Provider`, `ProviderSource`, `default_providers`, `display_name`, `can_resume` | `Provider`, `DefaultProviders`, `DisplayName`, `CanResume` | ported (camelCase JSON, source omitted when builtin) |
| providers: `load`, `parse`, `save`, `upsert`, `upsert_local`, `remove_user`, `acp_overrides` | `Load`, `Parse`, `Save`, `Upsert`, `UpsertLocal`, `RemoveUser`, `ACPOverrides` | ported; agents.json key order kept (preserve_order) via a token decoder |
| providers: `reject_unpinned_acp`, `set_test_acp_argv`, `acp_argv` | `RejectUnpinnedACP`, `SetTestACPArgv`, `ACPArgv` | ported |
| providers: `launch_spec`, `headless_spec`, `AgentSession`, `LaunchSpec` | `LaunchSpecFor`, `HeadlessSpec`, `AgentSession`, `LaunchSpec` | ported; JSON args use no HTML escaping, like serde |
| providers: `GIT_GUIDE`, `ORSO_GUIDE`, `agent_guide`, `gets_git_guide`, `write_cursor_rule` | `GitGuide`, `OrsoGuide` (guides.go, generated verbatim), `AgentGuide`, `GetsGitGuide`, `WriteCursorRule` | ported |
| runtime/mod.rs `RuntimeError` | `RuntimeError{Kind, Message}` + `KindOf(err)` | ported; same Display text |
| runtime/descriptors.rs (lock file, `RuntimeSpec`, stage/verify, manifests, versions) | descriptors.go | ported |
| runtime/archive.rs (safe tar.gz/zip extraction) | archive.go (stdlib archive/tar, archive/zip) | ported |
| runtime/resolve.rs (`RuntimeResolver`, ACP precedence, child PATH) | resolve.go | ported; `resolve_checked` is sync with a ctx |
| runtime/adapter.rs (Claude/Codex ACP adapter via managed npm) | adapter.go | ported; blocking instead of async |
| runtime/acp_registry.rs | acp_registry.go | ported (net/http fetch, `IndexURL` overridable) |
| runtime/login.rs (`LoginManager`) | login.go | ported, see the ACP probe gap below |
| runtime/manager.rs (`RuntimeManager` download/cancel/retry/cleanup/events) | manager.go | ported; events are a buffered chan per subscriber |
| `RuntimeTarget::current` | `CurrentTarget()` | ported |
| state.rs `runtime_lock` (built-in `agent-runtime.lock.json`) | `RuntimeLockOrDefault(path)`, embedded copy | ported; the copy must be re-copied when the repo-root lock changes |
| state.rs `bridge_runtime_events` | `BridgeRuntimeEvents(m, emit)` | ported; `emit` is `(*platform.EventBus).Emit` |
| chat/http.rs `acp_argv_for`, `has_explicit_acp`, `acp_unavailable_reason`, `agent_env` | `Agents.ACPArgv`, `HasExplicitACP`, `UnavailableReason` ("" = available), `Env` | ported here (they only use assistant state), agents.go |
| chat `AcpClient` initialize + session/new (verify, Claude auth probe) | `ACPHandshake(ctx, argv, dir, env, session)` | ported as a minimal one-shot client; `LoginManager.Probe` defaults to it |

## Tests
Rust tests in scope: 102 (providers 39, archive 13, descriptors 11, resolve 12, manager 10,
login 7, adapter 6, acp_registry 4). Ported: 102; 101 run, and `stages_real_vendor_archives`
(`#[ignore]` in Rust) is `TestStagesRealVendorArchives`, skipped unless `ORSO_RUNTIME_ARCHIVE_DIR`
holds the vendor archives (macOS). Go-only extras:
`TestUpsertLocalAndRemoveUserRoundTrip`, `TestRegistryListsBinaryPlatforms`, and agents_test.go
(handshake against `testdata/fake_agent.py`, a copy of chat's fake agent; ACP argv precedence;
the built-in lock).
Every "agent CLI" in tests is a shell script in a temp dir (fake npm, fake opencode/claude);
downloads come from an httptest stub. `go test -race` passes.

## Known differences (shortcut comments in code)
- `Provider` optional metadata is a plain string: `Some("")` and `None` are the same.
- `packageBin`: when no `claude-agent-acp`/`codex-acp` bin key exists, "first key containing
  acp" is alphabetical, not package.json order.
- `LoginManager.Probe` (Claude ACP `initialize` fallback when `claude auth status` cannot answer)
  defaults to `ACPHandshake` rather than chat's full ACP client; same requests, same error text.
- `Agents.Providers` returns `[]assistant.Provider`; `wails/chat`'s `Agents.Providers` wants
  `[]chat.Provider` (`DisplayName *string`), so the integrator needs a one-method adapter.
- `LoginShellPath` now stops after 5 s like `shell::login_path`.
- `RuntimeManager.Subscribe`: a full subscriber (256 buffered) misses new events; tokio's
  broadcast reports Lagged instead.
- `availableBytes` uses `syscall.Statfs` on every unix (Rust: macOS only, else unknown).

## Needs from platform / wiring
- Nothing from `wails/platform` beyond `Error`/`BadReq`/`IOErr`. `AGENT_ERR` (502) is built
  directly as `&platform.Error{Status: 502, Code: "AGENT_ERR"}`; a `platform.AgentErr` helper
  would be tidier.
- The daemon must construct `RuntimeManager`, `RuntimeResolver`, `LoginManager` and `Agents`
  once and share them between `wails/settings` (`Setup`) and `wails/chat` (`Deps.Agents`), and
  call `BridgeRuntimeEvents` with the event bus.

## Managed git (403d4989)

- `RuntimeGit` ("git") is in `AllRuntimes` after Node; not a chat provider (`ProviderID` "").
- descriptors: git unpacks with links skipped and strip 0; `stageGit` makes `bin/` and
  `libexec/git-core/` runnable, writes the six helpers git runs by name and the
  `orso-bin/git` launcher (`GitLauncher`); `BinDir` for git is the launcher's folder, so child
  PATHs get `orso-bin`, never git's `bin`.
- manager: `installedPhase` shows Update available for an older managed git (startup and a
  cancelled update).
- `Agents.RealGit` is now a func read at each spawn (the server passes the managed launcher
  while orso runs its own git).
- `AdapterInstaller.Shutdown` / `RuntimeManager.ShutdownAdapters` (Go-only): the daemon cancels
  running adapter installs on exit, so their npm doesn't outlive it (Rust's kill_on_drop does
  this when the runtime shuts down).
- Tests (managedgit_test.go): the 3 descriptors.rs git tests, the 4 manager.rs git tests and the
  resolve.rs child-PATH test, plus a git entry in the test lock (`TestParsesLockAndSelectsTargets`).

## Default branch (26d8cc42)

`GitGuide` regenerated verbatim from the new `GIT_GUIDE` (names `<live>` and how to find it
with `git rev-parse --abbrev-ref origin/HEAD`). Test: `TestGitGuideNamesHowToFindTheLiveBranch`.

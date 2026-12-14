# preview: Rust → Go port status

Source: `src/preview/` (mod, devserver, snapshot_build, watch, pins, screenshots, http).
Tests: `src/preview/*` unit tests and `tests/preview/*.rs`.
Run: `cd wails && go vet ./preview && go test -count=1 ./preview` (about 25 s; the deps-poll tests wait out 3 s polls).

## Routes

| Route | Status |
|---|---|
| `POST /api/projects/{id}/devserver/restart` | ported |
| `GET /api/projects/{id}/preview` | ported |
| `POST /api/projects/{id}/screenshots/{request}` | ported (4 MiB limit → 413) |
| `GET`/`POST /api/projects/{id}/pins` | ported |
| `PATCH`/`DELETE /api/projects/{id}/pins/{pin}` | ported |
| `/preview/{id}`, `/preview/{id}/{rest...}` (legacy redirect) | ported |
| `POST /api/ctl/screenshot` | ported (ctl.go `RegisterCtl`, hook token through `HookTokens`) |
| `POST /api/ctl/preview-status`, `restart-preview`, `refresh-preview` | ported (ctl.go; `Service.PreviewStatus` is ctl's `preview_status_value`) |
| `POST /api/ctl/change-status`, `refresh-content` | not here: they read the changes/content modules; the integrator wires them next to `RegisterCtl` |

`Register(mux, *Service)` wires them; `RegisterCtl(mux, *Service, HookTokens, Events)` the ctl ones (`chat.Manager` satisfies `HookTokens`). Daemon auth (token, Host allowlist) is the daemon's middleware and is not applied by `Register`.

## Public functions

| Rust | Go | Status |
|---|---|---|
| `preview::app_origins` | `AppOrigins` | ported |
| `OriginServer::bind/access/port/close` | `BindOrigin`, `(*OriginServer).Access/Port/Close` | ported |
| gate: Host check, `?t=` redirect + cookie, daemon credentials, credential stripping | `gate` | ported |
| `PreviewOrigins::ensure/port/release/shutdown` | `Origins.Ensure/Port/Release/Shutdown` | ported |
| reverse proxy + WebSocket tunnel | `Origins.proxy` (`httputil.ReverseProxy`) | ported |
| `bridge_script`, `with_bridge` (preview bridge in every proxied HTML page) | `BridgeScript`, `withBridge` (bridge.go); sources from `Config.Bridge` | ported |
| `redirect_legacy` | `Origins.redirectLegacy` | ported |
| `DevServerManager::start/stop/resume_all/shutdown/enabled/content_token/crash_message/set_path` | `DevServers.*` | ported |
| `DevServerOptions` (configured / disabled / custom) | `Options`, `NewOptions`, `CustomOptions` | ported |
| `ready_port`, tail, ANSI strip, deps fingerprint, `record_deps` | `ReadyPort`, `tailBuf`, `depsFingerprint`, `RecordDeps` | ported |
| `projects::install_with_path` (used by the supervisor) | `Install` | ported locally; the projects port can call it |
| `snapshot_build::build/sweep` | `Build`, `Sweep` | ported |
| `WatchManager::start/stop/shutdown` | `Watcher.Start/Stop/Shutdown` | ported as a poller (see gaps) |
| `pins::list/create/delete/set_resolved` | `ListPins`, `CreatePin`, `DeletePin`, `SetPinResolved` | ported |
| `screenshots::request/answer`, `Screenshots::set_wait` | `Screenshots.Request/Answer/SetWait` | ported |

## Seams (interfaces declared here; the daemon passes the real ones)

- `Registry` (src/projects `ProjectRegistry`): `Get`, `List`, `ClaimedPorts`, `SetDevserver`, `EnsureFreePort`, `SetPort`, `Info`.
- `Events` (src/events `EventBus`): `Emit(kind, data)`; the bus adds `"type": kind`.
- `SettingsReader` (src/settings): `HasFile`, `File`, `Load` (error text = `settings::describe`), `InstallDirLenient`.
- `Config`: daemon token, `NoAuth`, `--origin`, port, host name, `--ui-url`, state dir (`{projects_dir}/.orso`).

Tests use in-package fakes for all four (`helpers_test.go`).

## Rust tests: 110 of 111 have a passing Go equivalent

| File | Ported | Not ported |
|---|---|---|
| `src/preview/mod.rs` (7) | 7 | |
| `src/preview/pins.rs` (9) | 9 | |
| `src/preview/screenshots.rs` (4) | 4 | |
| `src/preview/devserver.rs` (10) | 10 | |
| `src/preview/snapshot_build.rs` (8) | 8 (fake `npm` on PATH runs `build.sh`; timeout test scaled to under 1 s) | |
| `src/preview/watch.rs` (4) | 4 (`access_events_are_not_changes`: reading a file is no change in the poller's scan diff) | |
| `tests/preview/pins.rs` (14) | 14 | |
| `tests/preview/preview.rs` (13) | 13 | the 401-without-daemon-auth halves of `the_app_learns_the_origin_from_the_api` and `old_preview_links_redirect_to_the_origin` (daemon middleware) |
| `tests/preview/screenshots.rs` (18) | 18 (ctl ones in `ctl_test.go`, fake `HookTokens`, answer route behind `platform.RequireAuth`) | |
| `tests/preview/devserver.rs` (22) | 21 (`switching_a_change_restarts_the_dev_server`: supervisor half, `git switch` then `DevServers.Start` as the changes port does) | `real_astro_dev_server_is_served_through_its_preview_origin`: `#[ignore]` in Rust (network + npm) |
| `tests/preview/devserver_token.rs` (1) | 1 (token half; `AppState::content_endpoint` is daemon wiring) | |
| `tests/preview/watch.rs` (1) | 1 (driven through `Watcher` directly, not project create/delete) | |

The two partial tests in `preview.rs` count as ported. Also here: project_init.rs's `missing_settings_skips_devserver_until_init` and `resume_all_skips_projects_without_orso_json` (supervisor tests listed under projects), and Go-only `TestCtlPreviewStatusAndRefresh`.

## Known gaps and differences

- **Watcher polls** the tree every 100 ms instead of OS notifications (`shortcut:` in `watch.go`), because `wails/go.mod` has no fsnotify. Memory is one entry per watched file. To upgrade, add `github.com/fsnotify/fsnotify` (or use kqueue/inotify) and keep `relative`, `diff` and the 200-path cap.
- **Deps fingerprint** uses sha256 instead of Rust's `DefaultHasher`. A marker written by the Rust daemon reads as stale once, so the project reinstalls once.
- **Screenshot saved after the command left**: Rust deletes the file; Go leaves it (`shortcut:` in `screenshots.go`).
- **413 body**: an over-limit screenshot answers the JSON error envelope; axum answers plain text. Same status.
- **Restart route answer** is `Registry.Info(id)`, so the shape of the project JSON comes from the projects port.

## Needs from platform / daemon wiring

- `daemon.go` must build a `Service` (real registry, event bus, settings reader), call `Register`, put daemon auth in front of these routes, call `DevServers.ResumeAll()` at start and `Shutdown()` at exit, and start/stop `Watcher` with projects.
- `DEVSERVER_ERR` (502/503) and the 504 `AGENT_ERR` keep `&platform.Error{...}` literals because their status differs from `platform.DevserverErr`/`AgentErr`'s 502.
- Call `RegisterCtl` with the chat manager as `HookTokens`. The changes port should call `DevServers.Start` after a switch or create (its `shortcut:` already notes this).

## Managed git (403d4989)

`Build` answers `git_not_ready` (a `*platform.Error`, the Rust `BuildError::GitNotReady`) before
writing anything; worktree add/remove/prune run the process-wide git, and cleanup is skipped
when there is none. Tests: managedgit_test.go. Not ported: the cancelled-build test (Go's
`Build` is not cancelled by dropping it).

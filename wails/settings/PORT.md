# settings: Rust → Go port status

Source: `src/settings/` (`mod.rs`, `http/mod.rs`, `http/setup.rs`) plus the prefs it keeps
(`src/setup_prefs.rs`, a Platform file, ported here privately). Tests: `tests/settings/` and the
`#[cfg(test)]` blocks in `src/settings/`. The assistant half of `http/setup.rs` is in
`setup_assistant.go` and uses `wails/assistant` directly.

Wiring (not done, `daemon.go` is not this package's):

```go
lock := assistant.RuntimeLockOrDefault(cfg.RuntimeLock)        // "" → built-in lock
target := assistant.CurrentTarget()                              // "" off macOS
pinned := target
if pinned == "" { pinned = assistant.DarwinArm64 }               // state.rs: unwrap_or(DarwinArm64)
runtimes := assistant.NewRuntimeManager(cfg.RuntimeDir, lock, pinned) // .WithBaseURL(cfg.RuntimeBaseURL)
providers, _ := assistant.Load(cfg.AgentsConfig)
overrides, _ := assistant.ACPOverrides(cfg.AgentsConfig)
resolver := assistant.NewResolver(cfg.RuntimeDir, lock, pinned).
	WithLoginShellPath(loginPath).WithGitShim(shimDir).WithProviders(providers).WithAgentsACP(overrides)
agents := &assistant.Agents{Resolver: resolver, Runtimes: runtimes, AgentsConfig: cfg.AgentsConfig,
	Port: cfg.Port, HookExe: platform.HookExePath(cfg.HookExe), RealGit: realGit}
assistant.BridgeRuntimeEvents(runtimes, events.Emit)            // setup.runtime on /ws/events
(&settings.Service{Projects: projects, Content: contentParser, Events: events}).Register(mux)
(&settings.Setup{PrefsDir: settings.DefaultPrefsDir(), ProjectsDir: dir, GitHub: gh, Terminal: term,
	Agents: agents, Logins: assistant.NewLoginManager(resolver), RuntimeDir: cfg.RuntimeDir,
	Target: target, RefreshPaths: func(p string) { projects.SetInstallPath(p); devservers.SetPath(p) },
}).Register(mux)
```

`agents` (an `*assistant.Agents`) is also what `wails/chat`'s `Agents` interface wants; see
`wails/assistant/PORT.md`.

## Routes

| Route | Status |
|---|---|
| `GET /api/settings?project=` | ported |
| `PUT /api/settings` (settings, source, hash, file conversion to orso.yml) | ported; `checkpoint.created` on `Service.Events` |
| `GET /api/setup/status` | ported |
| `GET /api/setup/runtimes` | ported |
| `POST /api/setup/dismiss` | ported |
| `PUT /api/setup/assistant-order` | ported |
| `GET`/`PUT /api/setup/rail-order` | ported |
| `GET`/`PUT /api/setup/keybindings` | ported |
| `GET`/`PUT /api/setup/features` | ported |
| `GET`/`POST /api/setup/tours` | ported |
| `POST /api/setup/terminal` | ported through the `Terminal` port; nil answers 501 like off-macOS |
| `POST /api/setup/runtimes/{id}/download`, `/cancel`, `/retry` | ported |
| `POST /api/setup/providers/{id}/verify` | ported; handshake is `assistant.ACPHandshake` (override with `Setup.Handshake`) |
| `POST`/`GET /api/setup/providers/{id}/sign-in`, `POST …/sign-in/code`, `/cancel`, `/sign-out` | ported |
| `GET /api/setup/acp-registry`, `POST /api/setup/acp-registry/{id}/add` | ported |
| `POST /api/setup/agents/local`, `DELETE /api/setup/agents/{id}` | ported |

The runtime/provider/registry/agent routes are only registered when `Setup.Agents` is set; without
it, status/runtimes report an unsupported node and no providers.

## Public functions (mod.rs)

| Rust | Go | Status |
|---|---|---|
| `settings_file`, `has_settings_file` | `SettingsFile`, `HasSettingsFile` | ported |
| `parse_source`, `render_source` | `ParseSource`, `RenderSource` | ported; values are `Object` (ordered) like serde_json `preserve_order` |
| `ProjectSettings::{defaults, site_dir, install_path, dev_command, site_prefix}` | `Defaults`, methods | ported |
| `validate`, `load`, `site_prefix` | `Validate`, `Load`, `SitePrefix` (take a `ContentParser`) | ported; content section only through the port |
| `publish_errors`, `describe`, `install_dir_lenient`, `pr_labels`, `merge_method` | `PublishErrors`, `Describe`, `InstallDirLenient`, `PRLabels`, `GetMergeMethod` | ported |
| `parse_commit_settings` | `ParseCommitSettings` | ported |
| `read`, `save` | `Service.Read`, `Service.Save` | ported |
| `media_libraries`, `media`, `media_named`, `media_for_field` | `MediaLibraries`, `Media`, `MediaNamed`, `MediaForField` (schema.go) | ported over the `ContentParser`'s media JSON (one `json.RawMessage` per library); content keeps its typed `MediaConfig` |
| `SCHEMA_JSON` | `SchemaJSON` (embedded copy in `schemas/`) | ported; `TestEmbeddedSchemaMatchesTheRepo` fails when it drifts |
| setup.rs `SetupProbes` | `probeCache` (unexported) | ported |

## Interfaces declared here (consumer side)

- `ContentParser` (content): `ParseSection(raw json.RawMessage, errors FieldErrors) ContentSection`, Rust `content::settings::parse_section`. With nil, `content`/`components`/`media`/`i18n` are not validated or carried (`contentMerge` is read if it is a bool).
- `GitHub` (github): `SignedIn() bool`.
- `Terminal` (terminal): `Run(command) error`.
- `Setup.RefreshPaths func(path string)` (projects `set_install_path` + devservers `set_path`).
- `Service.Events`, `*platform.EventBus`.

## Tests

Rust tests in scope: 85 (mod.rs 31, setup.rs unit 6, settings.rs 18, features.rs 6,
keybindings.rs 10, setup_status.rs 5, tests/settings/setup.rs 9). Ported and passing: 82.
Go-only extras: status dismissal/order, tours/rail order, local agent routes, schema copy,
media helpers, the `checkpoint.created` event.

- tests/settings/setup.rs runs on every OS (target pinned to darwin-arm64), not macOS only. Its
  event test reads `setup.runtime` through `assistant.BridgeRuntimeEvents`, not the WS bus.
- The four daemon-token tests run through `platform.RequireAuth` in front of the setup mux.

Not ported, and why:
- mod.rs `field_pattern_the_daemon_cannot_compile_is_refused`, `array_items_are_checked_like_other_fields`, `schema_enums_match_daemon_validation`: they test content's section (regex fields, `CONTENT_KINDS`, `COLLECTION_ONLY_KEYS`), which sits behind `ContentParser`; they belong in `wails/content`'s tests.

## Known differences

- `RenderSource` YAML indents list items under their key (yaml.v3); serde_yaml does not. Same parse.
- YAML parse/JSON error message text after `invalid YAML: ` / `invalid JSON: ` is Go's, not serde's.
- Prefs dir is a field (`Setup.PrefsDir`), not read from `ORSO_RUNTIME_DIR` per request; `DefaultPrefsDir()` reproduces Rust's `prefs_dir()`.
- `acp-registry/{id}/add` reads `acceptLicense` with Go's case-insensitive field match.

## Needs from platform

- `hash`, `resolve`, `readCurrent`, `writeAtomic`, `requireContentChange`, `stale` are copied from `wails/design`; move them to `wails/platform` (content mutation helpers) and delete both copies.
- `githubAvatar` is copied from `wails/checkpoints`; a `platform` `CheckpointPaths` that returns the checkpoint (sha, summary, author, ts, avatar) would replace `emitCheckpoint`'s `git log`.
- The setup prefs files (`src/setup_prefs.rs`) are Platform-owned in Rust (terminal reads its dir); if another Go package needs them, move `PrefsDir` + the read/write helpers to platform.

## Managed git (403d4989)

`GET /api/setup/runtimes` has `git` (null unless there is a managed target and the lock pins
git); `SetupStatus.git` with managed git is true once a managed git runs or one is installed.
A successful download refreshes npm/dev-server PATHs before answering. Covered by
`wails/server` tests (`TestSetupRuntimesReportsManagedGit`, `TestSetupStatusGit*`).
Tests updated as tests/settings/setup.rs and setup_status.rs were: the runtimes snapshot has
`git` (notDownloaded with the built-in lock), and the status tests run with a lock that pins
nothing (the Linux contract).

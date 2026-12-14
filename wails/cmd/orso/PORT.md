# cmd/orso: Rust → Go port status

Source: `src/main.rs` (clap CLI), `src/config.rs` (`Config`, `GithubConfig`), `src/lib.rs`
`serve`, `ready_url`, `advertise_base`, `open_ready_url`. Token/runtime-dir/gh rules are
`wails/platform` (`ParseToken`, `ResolveToken`, `DefaultRuntimeDir`, `ResolveGh`, `HookExePath`).

## Subcommands

| Rust | Status |
|---|---|
| `serve` with every flag: `--port` (7800), `--origin`, `--projects-dir` (~/orso-projects), `--no-auth`, `--token` (hex, validated at parse), `--agents-config` (~/.config/orso/agents.json), `--github-client-id`, `--github-api-url`, `--github-web-url` (defaults to the API URL), `--github-git-url`, `--github-cache-ttl-ms` (default 15 s), `--ui-url`, `--runtime-dir`, `--plugins-catalog-url`, `--plugins-public-key`, `--open`, `--hostname` (orso.localhost) | ported, same `ORSO_*` env fallbacks (empty = unset, like clap), `ORSO_RUNTIME_BASE` |
| ready line `orso ready: <url>` / `… (auth disabled)` (parsed by `e2e/fixtures/daemon.ts`) | ported |
| `ctl <preview-status\|restart-preview\|change-status\|refresh-preview\|refresh-content\|screenshot>` | ported (`wails/ctl`) |
| `init [DIR] [--force]` | ported CLI; the work is the `Init` hook |
| hidden `git-shim -- <argv>` | ported (`wails/gitshim`) |
| `--version` / `-V`, `--help` | ported (`version` var; help text is Go-flag style, not clap's) |
| usage errors exit 2 with `error: …` on stderr; runtime errors `orso: …` exit 1 | ported |

## Hooks the integrator implements (in a new file in this package)

- `NewDaemon func(cfg Config) (Daemon, error)`: build AppState + router from `cfg` (`cfg.Port`
  is the bound port). An error (e.g. the projects registry's `InitError`) refuses to start before
  the ready line. `Daemon.Serve(ctx, ln)` serves until `ctx` (SIGINT/SIGTERM) is done, then shuts
  down like `serve_until` (chats, dev servers, watchers, conflict previews).
- `Init func(dir string, force bool) (string, error)`: `projects.Init(dir, force, assets,
  settings)` with `projects.Assets{Template: static.Template, Integration: static.Integration,
  Skills: static.Skills, Schema: static.Schema}`.

Without them, `serve`/`init` fail with `orso: … is not wired into this build`.

## Tests

| Rust | Go |
|---|---|
| lib.rs ready_url_tests: 5 of 5 | `TestReadyURL` |
| health.rs `cli_rejects_token_with_reserved_characters`, `serve_rejects_invalid_token_in_config` | ported (binary / `serve`) |
| config.rs units: 3 | already ported in `wails/platform/config_test.go` |
| tests/ctl.rs `screenshot_outside_an_agent_session_prints_one_sentence_and_fails` | ported (binary) |
| tests/ctl.rs `screenshot_prints_one_pretty_json_object_and_exits_zero` | ported against a stub `/api/ctl/screenshot`; the real route + fake window belong to the `/api/ctl` port |
| tests/git_shim.rs: 7 of 8 (all binary tests) | ported with `testdata/fake_git.sh` |
| tests/git_shim.rs `chat_agent_env_sets_real_git_and_prepends_the_shim` | not here: tests `http::chat::agent_env` (chat port) |

The binary tests re-run the test binary as `orso` (`ORSO_TEST_AS_CLI=1`, see `TestMain`).
Go-only: ready-line, auth-disabled/UI URL, `NewDaemon` refusal, serve defaults, flags + env,
usage exit codes, `init` argument order, denied commands through the binary.

## Known differences

- Go `flag`: single-dash `-port` also works; `--no-auth=false` is accepted; in `init -- dir --force`
  the `--force` is still a flag (`shortcut:` comment in `parseInterleaved`).
- An empty optional flag (`--origin ""`) is "unset"; clap keeps `Some("")`.
- `Config.SearchPath`/`RuntimeBaseURL` are `*string` (None vs empty matters); other optional
  strings use "".
- The compiled-in plugin catalog URL is `-ldflags "-X main.defaultPluginsCatalogURL=…"`.

## Managed git test seam (403d4989)

`ORSO_RUNTIME_LOCK` (non-empty) and `ORSO_RUNTIME_TARGET` (`darwin-arm64`/`darwin-x64`, anything
else is ignored with a warning) become `Config.RuntimeLock`/`RuntimeTarget`. Test:
`TestServeReadsTheRuntimeSeam`.

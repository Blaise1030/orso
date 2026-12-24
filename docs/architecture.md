# Architecture — clean architecture (ports & adapters)

orso is layered so dependencies point inward only: shared code never depends on
a feature, and only the wiring code knows every part.

The Go daemon has three layers:

```
  composers (server, cmd/orso, main)   build and wire everything
        │
        ▼
  modules (changes, chat, content, …)  one package per feature
        │
        ▼
  platform                             auth, errors, events, prefs, git
```

The web app has four:

```
            ┌─────────────┐   ┌──────────────────┐
            │ interfaces  │   │ infrastructure   │
            │ http, CLI,  │   │ git, fs, GitHub, │
            │ ctl, Vue UI │   │ process, events  │
            └──────┬──────┘   └────────┬─────────┘
                   │                   │ implements ports
                   ▼                   ▼
            ┌─────────────────────────────────┐
            │ application: use-cases + ports  │
            └────────────────┬────────────────┘
                             ▼
            ┌─────────────────────────────────┐
            │ domain: pure types + invariants │
            └─────────────────────────────────┘
        composition root wires adapters -> use-cases -> interfaces
```

## Go daemon (`wails/`)

| Layer | Location | Contents |
|---|---|---|
| platform | [wails/platform/](../wails/platform/) | Shared code every module may use: token auth and the Host check (`auth.go`), the error envelope and its constructors (`error.go`), the `EventBus` and event names (`events.go`), app preferences (`prefs.go`), the login-shell `PATH` (`shell.go`), and the only code that starts git (`git.go`, `gitbin.go`). Imports no other orso package. |
| modules | `wails/<module>/` | One package per product module (`assistant`, `changes`, `chat`, `checkpoints`, `content`, `design`, `files`, `github`, `plugins`, `preview`, `projects`, `review`, `settings`, `terminal`), plus the Go-only `ctl` (the `orso ctl` client), `gitshim` (the `git` the chat agent sees) and `updates` (the Mac app looking for a newer release and replacing itself with it; it announces each change as `update.changed`). Each declares the small interfaces it needs and mounts its routes with `Register(mux, …)` in `http.go`. |
| composers | [wails/server/](../wails/server/), [wails/cmd/orso/](../wails/cmd/orso/), [wails/main.go](../wails/main.go) | `server` builds the real implementations, adapts them to each module's interfaces (`adapters.go`), mounts every route behind the Host check and token auth, and serves `WS /ws/events` and the embedded app. `cmd/orso` is the CLI (`orso serve`, `ctl`, `init`, `git-shim`). `main.go` is the Mac app: a Wails window running `server` in-process. |
| static | [wails/static/](../wails/static/) | The embedded web app, starter `DESIGN.md`, bridge, skills and schema, filled by `go generate ./static`. |

Pieces of shared state that `server` builds once and hands to the modules, so a change to either goes through the Platform team ([conventions/ownership.md](conventions/ownership.md#shared-seams)): the partner-plugin catalog (`plugins/catalog.go`; remote, the signature at `<url>.sig`, 24h cache, bundled fallback), and one screenshot slot per project (`preview/screenshots.go`): `orso ctl screenshot` emits `preview.capture` (`{projectId, requestId, path, device}`) on the events socket, an open app window answers `POST /api/projects/{id}/screenshots/{requestId}`, and the waiting command gets the saved path. Agent actions use a third, the same way: one action slot per project (`preview/actions.go`): `orso ctl click|hover|type` emits `preview.act`, the first window to claim it (`POST /api/projects/{id}/actions/{requestId}/claim`) acts in its preview through the bridge and answers `POST /api/projects/{id}/actions/{requestId}`; `orso ctl navigate` only emits `preview.navigate`.

## Web UI (`web/src/`)

| Layer | Location | Contents |
|---|---|---|
| domain | [domain/index.ts](../web/src/domain/index.ts) | Wire types + pure rules (canonical defs in `core/types` during migration). |
| application | [application/index.ts](../web/src/application/index.ts) | `DaemonPort` + use-cases taking the port as an argument. |
| infrastructure | [infrastructure/index.ts](../web/src/infrastructure/index.ts) | Daemon REST/WS clients (`core/api`, `core/socket`, `core/daemon`). |
| ui (interfaces) | [ui/index.ts](../web/src/ui/index.ts) | Vue shell (`app/`), feature views/stores (`modules/`), primitives (`components/`). No direct `fetch`. |

## Rules (enforced by tests)

- [wails/architecture_test.go](../wails/architecture_test.go): `platform` imports no other orso package; only composers import a composer or call another package's `Register`; only `platform` starts git; outside `platform`, errors are made with `platform`'s constructors. It parses every non-test `.go` file in `wails/` and names the file that breaks a rule.
- [architecture.test.ts](../web/src/architecture.test.ts): the web layers (domain has no I/O, application imports no infrastructure or interfaces), use-cases proven against a fake port; every web module has an `index.ts`, and modules import each other only through it.

Run: `go test .` in `wails/` and `pnpm --dir web test src/architecture.test.ts`.

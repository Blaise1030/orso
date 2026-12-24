<!-- repo-conventions v2 -->
# Architecture

Where new code goes and what may depend on what. The full picture, for `wails/` and `web/src/`, is in [docs/architecture.md](../architecture.md).

## Layers

- **Go daemon (`wails/`):** `platform` (shared code: auth, paths, errors, events, prefs, git) ← modules (one package per feature) ← composers (`server`, `cmd/orso` and the root `main` package, which build and wire everything). `go test .` in `wails/` (`architecture_test.go`) enforces it:
  - `platform` imports no other orso package (its subpackages, such as `platform/gittest`, included).
  - Only composers import a composer, and only composers call another package's `Register`.
  - Only `platform` starts git (`exec.Command("git", …)` or `platform.GitProgram()`); every other package goes through `platform`'s git helpers.
  - Outside `platform`, a `platform.Error` is made with a `platform` constructor, never a literal with its `Code` set.
- **Web (`web/src/`):** `domain -> application (ports/use-cases) -> {infrastructure adapters, interfaces}`, wired only in `web/src/main.ts`. `pnpm -C web test src/architecture.test.ts` enforces it.
- Run both after structural changes.
- Web code reaches the daemon only through the infrastructure layer, never raw `fetch`. `@/infrastructure` re-exports `useDaemon`, `createApi` and the socket from `@/core` (the legacy infrastructure folder). New code imports from `@/infrastructure`.

## Modules

A product feature lives in **one module folder, under the same name in every place**. The module owns everything under those folders: components, stores, utils, route handlers, tests and its `AGENTS.md`. Its team owns the folders ([ownership.md](ownership.md)).

| Place | Holds |
|---|---|
| `web/src/modules/<module>/` | Components, stores, queries, utils, and `*.test.ts` next to each file. `index.ts` is the module's public API |
| `wails/<module>/` | The Go package: logic, `http.go` (its `Register(mux, …)` and route handlers), and `*_test.go` next to each file |
| `e2e/specs/<module>/` | Playwright specs |

Rules:

1. **Used by one module → it lives in that module.** A component, util or helper that only one module uses goes inside that module's folder, not in `components/` or `lib/`.
2. **Used by two or more → it moves to a shared folder, owned by Platform.** On the web that's `web/src/lib/`, `web/src/components/` or `components/ui/`. In Go it's `wails/platform/`. Move it in the PR that adds the second user.
3. **Other modules import only from `index.ts`.** `@/modules/review` is fine; `@/modules/review/store` is not. In Go, use only a package's exported names.
4. **`wails/server/server.go` only wires routes.** Handlers live in `wails/<module>/http.go`, mounted by the module's `Register`.
5. **A new module** gets all its folders, an `AGENTS.md`, and a CODEOWNERS line for each folder, in the same PR. The test selector finds its tests by folder name ([testing.md](testing.md#which-tests-are-picked)), so keep them in `wails/<module>/` and `e2e/specs/<module>/`.

Every product module has its folders: `assistant`, `changes`, `chat`, `checkpoints`, `content`, `design`, `files`, `github`, `plugins`, `preview`, `projects`, `review`, `settings`, `terminal`, plus `content-schema` (web only) and the Go-only `ctl`, `gitshim` and `updates`. Rule 3 is enforced on the web: `web/src/architecture.test.ts` fails when a file outside a module imports one of its files (`vi.mock(...)` in tests is exempt). Shared tests (`wails/architecture_test.go`, `wails/server/`) and `e2e/specs/smoke.spec.ts` are owned by Platform.

## How modules work together (Go)

A module may use another in four ways. Each one has its own job:

| Need | Use | Example |
|---|---|---|
| Read data or run an action in another module | Its exported API | `server` passes `settings.PRLabels` to `review` |
| A capability another package provides | A **small interface the consumer declares** in its own package (a `Deps` struct or an interface such as `settings.ContentParser`). The composer adapts the real implementation to it in `wails/server/adapters.go` | A module takes an interface, so tests pass a fake |
| React when something happens in another module | An **event** on `platform.EventBus`. The module where it happens emits it; any module subscribes | `changes` emits `change.merged`; `review` cleans its screenshot assets. `changes` doesn't need to know `review` exists |
| Long-lived state (managers, caches, sessions) | Built once in `wails/server/server.go` and handed to each module's `Register` | the chat manager, the dev servers |

Dependency rules:

1. Feature modules may depend on `platform`, and on another module's exported API.
2. **No cycles** (Go refuses them). If two modules need each other, one direction becomes an event or an interface.
3. A new `platform` API, a new event type or new wiring in `server` goes through Platform review ([ownership.md](ownership.md#shared-seams)).
4. Depend on another module through its exported API or an event, never by reading its files. The test selector reads those links with `go list -deps` ([testing.md](testing.md#which-tests-are-picked)).

Event names are constants in `wails/platform/events.go`, next to the payload they carry.

## Configuration

Each kind of configuration has one owner:

| Kind | Where | Owner | How modules use it |
|---|---|---|---|
| Daemon config (`orso serve` flags, env) | `wails/cmd/orso/config.go`, plus `wails/platform/config.go` for the parts modules read | Platform | Passed in by the composer |
| App preferences (setup, assistant and rail order) | `wails/platform/prefs.go` | Platform owns the file | Each module owns its own keys |
| Project settings (`orso.yml`) | `wails/settings/` | `settings` owns reading, writing and the shared validation helpers | Each module owns **its section** (`content` parses its own through `settings.ContentParser`) |

## Other code

- `packages/bridge/` is the preview bridge the daemon embeds and injects into every preview page. `templates/*` are the starters new sites are made from; the daemon downloads one from this repo at the app's release tag (`wails/projects/templates.go`), and the app embeds none. `wails/main.go` is the Mac app.
- `packages/ui/` (`@orso/ui`) holds presentational Vue components that `web/` and `site/` both render. Source only: each consumer aliases `@orso/ui` to it, nothing is published or installed. Components there take props and emit events; they never touch Pinia, the router or the daemon, so the app's stores stay in `web/src/` and feed them. Rules and how to extract a component: [packages/ui/AGENTS.md](../../packages/ui/AGENTS.md).
- Skills: none of the repo skills decide where code goes. Read the nearest `AGENTS.md` before editing a directory.
- Update [docs/architecture.md](../architecture.md) when layers, ports or modules change.

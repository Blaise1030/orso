<!-- repo-conventions v2 -->
# Architecture

Where new code goes and what may depend on what. The full picture, with layer tables for `src/` and `web/src/`, is in [docs/architecture.md](../architecture.md).

## Layers

- `domain -> application (ports/use-cases) -> {infrastructure adapters, interfaces}`. Wiring happens only in `src/composition.rs` (Rust) and `web/src/main.ts` (web).
- Domain has no I/O. Application imports nothing from infrastructure or interfaces. `cargo test --test architecture` and `pnpm -C web test src/architecture.test.ts` enforce both. Run them after structural changes.
- New Rust code imports the layer paths, not the legacy re-export shims (`orso::error`, `orso::http`, `orso::git`, ...).
- Web code reaches the daemon only through the infrastructure layer, never raw `fetch`. `@/infrastructure` re-exports `useDaemon`, `createApi` and the socket from `@/core` (the legacy infrastructure folder). New code imports from `@/infrastructure`.

## Modules

A product feature lives in **one module folder, under the same name in every place**. The module owns everything under those folders: components, stores, utils, route handlers, tests and its `AGENTS.md`. Its team owns the folders ([ownership.md](ownership.md)).

| Place | Holds |
|---|---|
| `web/src/modules/<module>/` | Components, stores, queries, utils, and `*.test.ts` next to each file. `index.ts` is the module's public API |
| `src/<module>/` | `mod.rs` (logic, with unit tests inline), `http.rs` (route handlers), helper files |
| `tests/<module>/` | Rust integration tests. Each file is a `[[test]]` entry in `Cargo.toml`, so `cargo test --test <name>` keeps working |
| `e2e/specs/<module>/` | Playwright specs |

Rules:

1. **Used by one module → it lives in that module.** A component, util or helper that only one module uses goes inside that module's folder, not in `components/` or `lib/`.
2. **Used by two or more → it moves to a shared folder, owned by Platform.** On the web that's `web/src/lib/`, `web/src/components/` or `components/ui/`. In Rust it's `src/infrastructure/` or a Platform file. Move it in the PR that adds the second user.
3. **Other modules import only from `index.ts`.** `@/modules/review` is fine; `@/modules/review/store` is not. In Rust, use only items the module marks `pub` in `mod.rs`.
4. **`src/http/mod.rs` only wires routes.** Handlers live in `src/<module>/http.rs`.
5. **A new module** gets all its folders, an `AGENTS.md`, and a CODEOWNERS line for each folder, in the same PR. The test selector finds its tests by folder name ([testing.md](testing.md#which-tests-are-picked)), so keep them in `tests/<module>/` and `e2e/specs/<module>/`.

### Moving there

Every product module has moved: `review`, `design`, `terminal`, `chat`, `files`, `content`, `checkpoints`, `projects`, `preview`, `settings`, `changes`, `assistant`, `github`, plus `content-schema` (web only). Each has its folders, an `AGENTS.md` and its CODEOWNERS lines, and every web module has an `index.ts`. Rule 3 is now enforced on the web: `web/src/architecture.test.ts` fails when a file outside a module imports one of its files (`vi.mock(...)` in tests is exempt).

What's left:

- Platform files stay loose in `src/*.rs`: `git.rs` (most modules use it), `fs.rs` (files, content and the `FilePort` adapter), `setup_prefs.rs` (settings and terminal), plus the startup and security files.
- A few moved files keep a crate-root re-export (`orso::init`, `orso::devserver`, `orso::snapshot_build`, `orso::watch`, `orso::conflict_preview`, `orso::providers`, `orso::runtime`) so the contract tests stay unchanged. New code uses the module path.
- `src/http/mod.rs` still re-exports each module's `http` under its old name (`http::reviews`, `http::content`, ...), so handlers can call each other through `crate::http::`.
- Shared tests (`architecture`, `health`, `static`, `ctl`, `git_shim`) and `e2e/specs/smoke.spec.ts` stay at the top of `tests/` and `e2e/specs/`, owned by Platform.

A new module follows the layout from the start: its folders, an `AGENTS.md`, an `index.ts` and its CODEOWNERS lines, in the same PR.

## How modules work together (Rust)

A module may use another in four ways. Each one has its own job:

| Need | Use | Example |
|---|---|---|
| Read data or run an action in another module | Its `pub` items in `mod.rs`, never its internal files | `review` calls `github::project_worker_name` |
| A capability Platform provides (git, files, GitHub API, projects, events) | A **port**: a trait in `src/application/ports.rs` (`GitPort`, `FilePort`, `ProjectPort`, `GithubPort`, `EventPort`), wired in `src/composition.rs` | A module takes `&dyn GitPort`, so tests pass a fake |
| React when something happens in another module | An **event** on the `EventBus`. The module where it happens publishes it; any module subscribes | `changes` emits `change.merged`; `review` cleans its screenshot assets. `changes` doesn't need to know `review` exists |
| Long-lived state (managers, caches, sessions) | One field per module on `AppState` (`src/state.rs`), created in `composition.rs`. A new field goes through Platform | `chats`, `devservers`, `conflicts` |

Dependency rules:

1. Feature modules may depend on Platform, and on another module's `pub` API.
2. **No cycles.** If two modules need each other, one direction becomes an event.
3. A new port, a new event type or a new `AppState` field goes through Platform review ([ownership.md](ownership.md#shared-seams)).
4. Depend on another module through its `pub` API or an event, never by reading its files. The test selector picks which tests to run from those links; any other dependency must be registered in `.github/scripts/ci-select.mjs` ([testing.md](testing.md#which-tests-are-picked)).

Event names are constants in `src/events.rs`, next to the payload they carry. A subscriber that reacts in the background is started once from `composition::start_subscribers`. Example: `changes` emits `CHANGE_MERGED`; `review::http::clean_assets_on_merge` subscribes.

## Configuration

Each kind of configuration has one owner:

| Kind | Where | Owner | How modules use it |
|---|---|---|---|
| Daemon config (`orso serve` flags, env) | `src/config.rs` | Platform | Read `state.config` |
| App preferences (setup, assistant and rail order) | `src/setup_prefs.rs` | Platform owns the file | Each module owns its own keys |
| Project settings (`orso.json`) | `src/settings/mod.rs` | `settings` owns reading, writing and the shared validation helpers | Each module owns **its section** |

A module's `orso.json` section is a struct with its defaults, a `validate` function and its JSON-schema fragment, in `src/<module>/settings.rs`. The module registers the section in `composition.rs`. `settings` merges every registered section, and the schema-driven settings form shows a new section without UI changes. Adding a setting then changes one module, and that module's team reviews it.

Today `src/settings/mod.rs` still validates every section itself. Move a section out when its module next changes its settings.

## Other code

- `packages/astro/` is the Astro integration that is installed into users' sites. `templates/astro-starter/` is the starter that new sites are made from. `src-tauri/` is the desktop shell.
- `packages/ui/` (`@orso/ui`) holds presentational Vue components that `web/` and `site/` both render. Source only: each consumer aliases `@orso/ui` to it, nothing is published or installed. Components there take props and emit events; they never touch Pinia, the router or the daemon, so the app's stores stay in `web/src/` and feed them. Rules and how to extract a component: [packages/ui/AGENTS.md](../../packages/ui/AGENTS.md).
- Skills: none of the repo skills decide where code goes. Read the nearest `AGENTS.md` before editing a directory.
- Update [docs/architecture.md](../architecture.md) when layers, ports or modules change.

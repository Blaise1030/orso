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
5. **A new module** gets all its folders, an `AGENTS.md`, and a CODEOWNERS line for each folder, in the same PR.

### Moving there

This layout is the target. Today:

- About 30 Rust files sit loose in `src/*.rs`, and the route handlers are in `src/http/*.rs`.
- Integration tests and e2e specs are flat in `tests/` and `e2e/specs/`.
- No web module has an `index.ts` yet, so modules import each other's files directly.

Moved so far: `review`.

Move one module per PR, without changing behaviour: the contract tests in `tests/` pass unchanged. That PR adds the module's `index.ts` and switches other modules to import from it. Once every module has moved, the web architecture test enforces rule 3. Until then, new code follows the target layout.

## Other code

- `packages/astro/` is the Astro integration that is installed into users' sites. `templates/astro-starter/` is the starter that new sites are made from. `src-tauri/` is the desktop shell.
- Skills: none of the repo skills decide where code goes. Read the nearest `AGENTS.md` before editing a directory.
- Update [docs/architecture.md](../architecture.md) when layers, ports or modules change.

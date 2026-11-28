# orso — autonomous agent guide

Local site-builder daemon: Rust daemon (`src/`, binary `orso`) with embedded Vue UI (`web/`), Tauri shell (`src-tauri/`), Astro integration (`packages/astro/`) and starter template (`templates/astro-starter/`).

**Read the nearest `AGENTS.md` before editing a directory.** Root rules here; each module directory has its own.

## Clean architecture (enforced by tests)
`domain -> application (ports/use-cases) -> {infrastructure adapters, interfaces}`; wiring only in `src/composition.rs` (Rust) / `web/src/main.ts` (web). See [architecture](docs/architecture.md). Run `cargo test --test architecture` and `pnpm -C web test src/architecture.test.ts` after structural changes.

## Commands
| Task | Command |
|---|---|
| Dev (daemon :7800 + Vite :5173) | `just dev` |
| Full build | `just build` |
| All tests | `just test` |
| Rust tests | `cargo test` |
| Web tests | `pnpm -C web test` |
| E2E (Playwright) | `just e2e` |

## Repo rules
- Tracker: GitHub Issues, `Blaise1030/orso`. Branch/PR only when asked.
- Behaviour-preserving by default: routes, wire types, and the `{error:{code,message}}` envelope are contracts — integration tests in `tests/` assert them unmodified.
- Worktrees are temporary: remove after merge/push/PR (`git worktree remove` + `prune`) unless it has uncommitted changes — then ask.
- Do not edit `web/dist`, `target/`, or generated lockfiles by hand.

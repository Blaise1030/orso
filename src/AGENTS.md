# Rust daemon (`src/`)

Single crate: lib (`lib.rs`) + bin (`main.rs`). Layer dirs: `domain/`, `application/`, `infrastructure/`, `interfaces/` — each has its own `AGENTS.md`. Subsystem dirs `http/ chat/ changes/ content/ runtime/ terminal/` likewise.

## Single-file modules
### `auth`
Token auth + Host allowlist middleware (`require_auth`, `check_host`).
### `changes`
Change branches: `content/<slug>` from latest `main`; create/switch/share/publish/leave.
### `composition`
Composition root: wires adapters -> use-cases -> router. Only wiring place.
### `config`
`orso serve` runtime configuration + token parsing/validation.
### `conflict_preview`
Immutable built previews of the three sides of a conflict, one origin each.
### `ctl`
`orso ctl`: agent-facing app state; posts hook token to `/api/ctl/*`, prints JSON.
### `design`
Project `DESIGN.md`: YAML tokens (order-preserving) + Markdown body.
### `devserver`
Per-project `npm run dev` supervision, ports, readiness, preview tokens.
### `error`
Shared `ApiError` + envelope; `ErrorCode` itself lives in `src/domain/error.rs`.
### `events`
`EventBus` -> `WS /ws/events`; flat JSON tagged by `type`.
### `fs`
Sandboxed read-only project file access (tree/file/raw); all paths relative + checked.
### `git`
Git checkpoints, log/diff/restore, identity; one commit per settled turn.
### `git_shim`
Agent `git` PATH shim: default-deny allowlist for chat agents.
### `github`
GitHub device-flow sign-in, session, repos/PRs (large: prefer adding behind `GithubPort`).
### `github_cache`
TTL/ETag cache for token GitHub GETs.
### `init`
`orso init`: vendor integration + skills, write starter `orso.json`.
### `preview`
Per-project preview origins: loopback proxy to the dev server.
### `projects`
Project registry id->dir; create/clone/init, state dir.
### `providers`
Coding-CLI provider registry + turn-end hook injection.
### `review`
Fetch a change head into `refs/orso/review/<n>`; review without touching checkout.
### `review_shots`
Screenshot review comments stored on the repo.
### `settings`
Per-project `orso.json` settings with defaults.
### `setup_prefs`
Durable app prefs: setup dismissal, assistant/rail order.
### `shell`
Login-shell PATH helpers for spawned agents.
### `snapshot_build`
Build one revision in a throwaway worktree to a static snapshot.
### `state`
`AppState`: runtime registry + turn-end wiring. Wiring only — no new business rules here; add ports in `src/composition.rs`.
### `static_files (`static.rs`)`
Embedded web build, template and integration assets (rust-embed).
### `watch`
Per-project fs watcher -> `fs.change` events.
### `main (bin)`
CLI entry: `serve` / `ctl` / `init` / hidden `git-shim`. Parsing only; delegate to lib.
### `lib`
Daemon library + `serve`/`serve_until` lifecycle. Keep public modules re-exported for tests.

## Autonomous workflow
1. Read this file, the module's `mod.rs` (or the file named below), and its tests first.
2. State the change in one sentence; keep it inside this module's seam. Cross a seam via `src/application/ports.rs`, never by reaching into another module's internals.
3. Reproduce first (failing test or command), make the smallest fix, then verify.
4. Never commit, push, or open a PR unless the user asked in this session. Leave unrelated/untracked files alone.

## Verify
```sh
cargo test --lib            # unit tests
cargo test --test architecture
```
Run the integration test file that names this area (e.g. `cargo test --test changes`) before claiming done.

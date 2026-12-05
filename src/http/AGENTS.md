# Interfaces — axum HTTP handlers

`mod.rs` is the router + host/auth middleware wiring; every handler lives in its module's own `http.rs` (or `http/`), re-exported here under its old name (`reviews` = `crate::review::http`, `content` = `crate::content::http`, `setup` = `crate::settings::http::setup`, ...). The files left here are Platform's: `error`, `events`, `health`, `ctl`. Handlers: parse query/body, call state/subsystems, return `ApiError` envelope. Add routes in `mod.rs` and the handler in the module's `http.rs`; keep rules out (push them to the owning subsystem).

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

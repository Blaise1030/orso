# Interfaces — axum HTTP handlers

One file per resource (`changes`, `chat`, `content`, `projects`, `setup`, ...), or a re-export of a module's own `http.rs` (`reviews` = `crate::review::http`; new modules follow that); `mod.rs` is the router + host/auth middleware wiring. Handlers: parse query/body, call state/subsystems, return `ApiError` envelope. Add routes in `mod.rs` and a handler file; keep rules out (push them to the owning subsystem).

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

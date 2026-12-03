# Module — design

Owns the project's `DESIGN.md` on the daemon side:

- `mod.rs`: parse and save `DESIGN.md` (YAML design tokens, order-preserving, plus a Markdown body). Saves follow the content-edit rules (active change, opened branch, file hash).
- `http.rs`: the `/api/design` routes. `src/http/mod.rs` wires them as `http::design`.

The web side is `web/src/modules/design/`, and the integration tests are in `tests/design/`. Content-edit helpers come from `crate::content`, which this module uses but doesn't own.

## Autonomous workflow
1. Read this file, `mod.rs` and the file you're changing, plus its tests.
2. State the change in one sentence; keep it inside this module. Use other modules only through their `pub` items, never their internals.
3. Reproduce first (failing test or command), make the smallest fix, then verify.
4. Never commit, push, or open a PR unless the user asked in this session. Leave unrelated/untracked files alone.

## Verify
```sh
cargo test --lib design       # this module's unit tests
cargo test --test design      # tests/design/design.rs
cargo test --test architecture
```

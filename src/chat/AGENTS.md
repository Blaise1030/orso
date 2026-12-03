# Module — chat

Owns agent processes per (project, chat): `manager.rs` lifecycle, `acp.rs` protocol, `history.rs`/`transcript.rs` persistence, `models.rs`, and `http.rs`, the `/api/chat/*` routes (`src/http/mod.rs` wires them as `http::chat`). Turn-end effects are wired in `state.rs`, not here.

The web side is `web/src/modules/chat/`, the integration tests are in `tests/chat/` and the e2e spec in `e2e/specs/chat/`.

## Autonomous workflow
1. Read this file, the module's `mod.rs` (or the file named below), and its tests first.
2. State the change in one sentence; keep it inside this module's seam. Cross a seam via `src/application/ports.rs`, never by reaching into another module's internals.
3. Reproduce first (failing test or command), make the smallest fix, then verify.
4. Never commit, push, or open a PR unless the user asked in this session. Leave unrelated/untracked files alone.

## Verify
```sh
cargo test --lib chat        # this module's unit tests
cargo test --test chat       # tests/chat/chat.rs
cargo test --test architecture
```

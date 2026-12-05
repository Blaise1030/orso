# Module — checkpoints

Owns checkpoints on the daemon side: the history of saved turns on a change, their diffs and restore.

- `http.rs`: `GET /api/checkpoints`, `GET /api/checkpoints/{sha}/diff`, `POST /api/checkpoints/{sha}/restore`. `src/http/mod.rs` wires them as `http::checkpoints`. It also holds the "start a change first" guard (`require_change`) that edit paths use, and the turn-end commit (`finish_turn`) that chat and `state.rs` call.

The git operations (`checkpoint_paths`, log, diff, restore) are in `src/git.rs`. The web side is `web/src/modules/checkpoints/`, and the integration tests are in `tests/checkpoints/`.

## Autonomous workflow
1. Read this file, `mod.rs` and the file you're changing, plus its tests.
2. State the change in one sentence; keep it inside this module. Use other modules only through their `pub` items, never their internals.
3. Reproduce first (failing test or command), make the smallest fix, then verify.
4. Never commit, push, or open a PR unless the user asked in this session. Leave unrelated/untracked files alone.

## Verify
```sh
cargo test --lib checkpoints      # this module's unit tests
cargo test --test checkpoints     # tests/checkpoints/checkpoints.rs
cargo test --test architecture
```

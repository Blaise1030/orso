# Module — files

Owns the project file browser on the daemon side:

- `http.rs`: `GET /api/tree` and `GET /api/file`. `src/http/mod.rs` wires them as `http::files`.

The sandboxed reads are in `src/fs.rs`. Platform owns that file because `content` and the `FilePort` adapter use it too. The web side is `web/src/modules/files/`.

## Autonomous workflow
1. Read this file, `mod.rs` and the file you're changing, plus its tests.
2. State the change in one sentence; keep it inside this module. Use other modules only through their `pub` items, never their internals.
3. Reproduce first (failing test or command), make the smallest fix, then verify.
4. Never commit, push, or open a PR unless the user asked in this session. Leave unrelated/untracked files alone.

## Verify
```sh
cargo test --lib files        # this module's and fs.rs's unit tests
cargo test --test checkpoints # covers /api/file reads of checkpointed files
cargo test --test architecture
```

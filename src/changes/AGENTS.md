# Module — changes

Owns change branches end to end on the daemon side: the branch model (`mod.rs`), conflict sessions (`conflict_sessions.rs`), conflict logic (`conflicts.rs`), built conflict previews (`conflict_preview.rs`), agent-assisted sync (`sync_chat.rs`, reviewed by Assistant) and `http.rs`, the `/api/changes/*` routes (`src/http/mod.rs` wires them as `http::changes`). Never mutate a branch on conflict-preview paths.

`src/git.rs` stays a Platform file: checkpoints, content, design, review, projects and settings use it too. `lib.rs` re-exports `conflict_preview` as `orso::conflict_preview` for the tests. The web side is `web/src/modules/changes/` (the old `diff/` folder merged into it), the integration tests are in `tests/changes/` and the e2e specs in `e2e/specs/changes/`.

## Autonomous workflow
1. Read this file, the module's `mod.rs` (or the file named below), and its tests first.
2. State the change in one sentence; keep it inside this module's seam. Cross a seam via `src/application/ports.rs`, never by reaching into another module's internals.
3. Reproduce first (failing test or command), make the smallest fix, then verify.
4. Never commit, push, or open a PR unless the user asked in this session. Leave unrelated/untracked files alone.

## Verify
```sh
cargo test --lib changes        # this module's unit tests
cargo test --test changes       # or any tests/changes/<name>.rs
cargo test --test architecture
```

# Module — content

Owns catalog, lifecycle, mutation, images, content settings (`settings.rs`) and the `/__orso` integration endpoint for Astro collections. Saves go through checkpoints; respect `MAX_SAVE_BYTES` and stale-content reasons.

- `http/mod.rs`: the `/api/content/*` routes. `src/http/mod.rs` wires them as `http::content`.
- `http/history.rs`: the content history routes, wired as `http::history`.

The web side is `web/src/modules/content/`, the integration tests are in `tests/content/` and the e2e spec in `e2e/specs/content/`.

## Autonomous workflow
1. Read this file, the module's `mod.rs` (or the file named below), and its tests first.
2. State the change in one sentence; keep it inside this module's seam. Cross a seam via `src/application/ports.rs`, never by reaching into another module's internals.
3. Reproduce first (failing test or command), make the smallest fix, then verify.
4. Never commit, push, or open a PR unless the user asked in this session. Leave unrelated/untracked files alone.

## Verify
```sh
cargo test --lib content             # this module's unit tests
cargo test --test content_endpoint   # or any tests/content/<name>.rs
cargo test --test architecture
```

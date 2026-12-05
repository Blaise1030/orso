# Module — github

Owns GitHub on the daemon side:

- `mod.rs`: device-flow sign-in, the signed-in account, repositories, pull requests and reviews (large: prefer adding behind `GithubPort`; splitting it is a separate task).
- `cache.rs`: the TTL/ETag cache for token-made GitHub GETs.
- `http.rs`: the `/api/github/*` routes. `src/http/mod.rs` wires them as `http::github`.

The web side is `web/src/modules/github/`, and the integration tests are in `tests/github/`. `review` and `changes` use this module's `pub` items.

## Autonomous workflow
1. Read this file, `mod.rs` and the file you're changing, plus its tests.
2. State the change in one sentence; keep it inside this module. Use other modules only through their `pub` items, never their internals.
3. Reproduce first (failing test or command), make the smallest fix, then verify.
4. Never commit, push, or open a PR unless the user asked in this session. Leave unrelated/untracked files alone.

## Verify
```sh
cargo test --lib github       # this module's unit tests (mod, cache, http)
cargo test --test github      # tests/github/github.rs
cargo test --test architecture
```

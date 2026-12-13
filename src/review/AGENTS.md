# Module — review

Owns reviewing a teammate's change end to end on the daemon side:

- `mod.rs`: fetch a change head into `refs/orso/review/<n>` and diff it without touching the checkout.
- `shots.rs`: screenshot review comments, checked and stored on the repo's `orso-review-assets` branch.
- `http.rs`: the `/api/projects/{id}/reviews/*` routes. `src/http/mod.rs` wires them as `http::reviews`. It also subscribes to `change.merged` (`clean_assets_on_merge`) to tidy a merged change's images.

The web side is `web/src/modules/review/`, and the e2e specs are in `e2e/specs/review/`. GitHub calls go through `crate::github`, which the review module uses but doesn't own.

## Autonomous workflow
1. Read this file, `mod.rs` and the file you're changing, plus its tests.
2. State the change in one sentence; keep it inside this module. Use other modules only through their `pub` items, never their internals.
3. Reproduce first (failing test or command), make the smallest fix, then verify.
4. Never commit, push, or open a PR unless the user asked in this session. Leave unrelated/untracked files alone.

## Verify
```sh
cargo test --lib review       # this module's unit tests (mod, shots, http)
cargo test --test architecture
```
For UI-visible changes also run `pnpm -C e2e exec playwright test specs/review` (needs `pnpm -C web build` and `cargo build` first; `just test-affected --e2e` does all of it).

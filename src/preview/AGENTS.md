# Module — preview

Owns the site preview on the daemon side:

- `mod.rs`: preview origins, one loopback origin per running dev server or built snapshot, each with its own token.
- `devserver.rs`: per-project `npm run dev` supervision, ports, readiness and preview tokens.
- `snapshot_build.rs`: build one revision in a throwaway worktree to a static snapshot (conflict previews use it).
- `watch.rs`: the per-project file watcher that publishes `fs.change` events.
- `pins.rs`: canvas comment pins, `{state_dir}/{project}/pins.json` (per-file lock, temp file and rename, a corrupt file moved to `pins.json.bad`, numbers never reused).
- `screenshots.rs`: the screenshot an agent asks for (`orso ctl screenshot`): one request slot per project (`AppState.screenshots`), the `preview.capture` event, the answer check (PNG bytes, 4 MiB) and the save under `{state_dir}/{project}/screenshots/`. The daemon names the file; the request id never reaches a path.
- `http.rs`: the dev server routes, the pin routes (`GET`/`POST /api/projects/{id}/pins`, `DELETE /api/projects/{id}/pins/{pin}`) and the screenshot answer (`POST /api/projects/{id}/screenshots/{request}`). `src/http/mod.rs` wires them as `http::devserver`.

`lib.rs` re-exports `devserver`, `snapshot_build` and `watch` at the crate root (`orso::devserver`, ...) for the tests. New code uses `crate::preview::<file>`. The web side is `web/src/modules/preview/`, the integration tests are in `tests/preview/` and the e2e spec in `e2e/specs/preview/`. The app-wide `e2e/specs/smoke.spec.ts` stays shared.

## Autonomous workflow
1. Read this file, `mod.rs` and the file you're changing, plus its tests.
2. State the change in one sentence; keep it inside this module. Use other modules only through their `pub` items, never their internals.
3. Reproduce first (failing test or command), make the smallest fix, then verify.
4. Never commit, push, or open a PR unless the user asked in this session. Leave unrelated/untracked files alone.

## Verify
```sh
cargo test --lib preview        # this module's unit tests
cargo test --test preview       # or devserver, devserver_token, watch, pins
cargo test --test architecture
```
`preview::snapshot_build::...build_removes_worktree_after_timeout` can be flaky under load; rerun it alone.

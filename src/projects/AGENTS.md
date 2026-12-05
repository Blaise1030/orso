# Module — projects

Owns the project registry and new sites on the daemon side:

- `mod.rs`: the registry (id → directory under `--projects-dir`), create from the embedded `templates/astro-starter`, clone, delete, ports and the state dir.
- `init.rs`: `orso init`, which vendors the integration and skills into an existing site and writes a starter `orso.json`. `lib.rs` re-exports it as `orso::init` for the CLI and tests.
- `http.rs`: the `/api/projects/*` routes. `src/http/mod.rs` wires them as `http::projects`.

The web side is `web/src/modules/projects/`, and the integration tests are in `tests/projects/`.

## Autonomous workflow
1. Read this file, `mod.rs` and the file you're changing, plus its tests.
2. State the change in one sentence; keep it inside this module. Use other modules only through their `pub` items, never their internals.
3. Reproduce first (failing test or command), make the smallest fix, then verify.
4. Never commit, push, or open a PR unless the user asked in this session. Leave unrelated/untracked files alone.

## Verify
```sh
cargo test --lib projects       # this module's unit tests (mod, init, http)
cargo test --test projects      # or project_init, template_deploy
cargo test --test architecture
```

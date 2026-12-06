# Module — settings

Owns project settings and app setup on the daemon side:

- `mod.rs`: per-project settings (`orso.yml`, or the older `orso.json`) with defaults, the JSON schema and the shared validation helpers. Content's section lives in `src/content/settings.rs` and is re-exported from here. Each module owns its own section of the file (docs/conventions/architecture.md, "Configuration").
- `http/mod.rs`: the `/api/settings` routes. `src/http/mod.rs` wires them as `http::settings`.
- `http/setup.rs`: the onboarding and app setup routes (`/api/setup/*`), wired as `http::setup`.

App preferences (`src/setup_prefs.rs`) stay a Platform file: `terminal` reads its directory too, and each module owns its own keys. The web side is `web/src/modules/settings/`, and the integration tests are in `tests/settings/`.

## Autonomous workflow
1. Read this file, `mod.rs` and the file you're changing, plus its tests.
2. State the change in one sentence; keep it inside this module. Use other modules only through their `pub` items, never their internals.
3. Reproduce first (failing test or command), make the smallest fix, then verify.
4. Never commit, push, or open a PR unless the user asked in this session. Leave unrelated/untracked files alone.

## Verify
```sh
cargo test --lib settings       # this module's unit tests (mod, http, setup)
cargo test --test settings      # or setup, setup_status
cargo test --test architecture
```

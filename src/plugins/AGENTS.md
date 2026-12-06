# Module — plugins

Owns the partner-plugin catalog on the daemon side:

- `catalog.rs`: the catalog wire types (mirroring `services/plugins-api/src/catalog-types.ts`), the ed25519 signature check, and entry filtering. Pure: no network, no disk.
- `source.rs`: `PluginCatalog` (on `AppState.plugins`): fetches the catalog from the configured full URL (e.g. `https://…/v1/catalog`) and its signature from `<url>.sig`, verifies, caches under `<runtime_dir>/plugins/catalog-cache.json` (24h), and falls back to the last verified cache, then the bundled copy.
- `install.rs`: downloads a skill tarball, checks its sha256, unpacks it (regular files and dirs only, 5 MB cap) into `<project>/.agents/skills/<id>/` (the project folder must exist, else 404 ENOENT; nothing is written above it), and keeps the per-project list at `<runtime_dir>/plugins/projects/<project-id>/installs.json`. Emits `plugin.installed` / `plugin.removed`.
- `http.rs`: `GET /api/plugins/catalog` → `{source, stale, entries}`; `GET /api/projects/{id}/plugins`, `POST`/`DELETE /api/projects/{id}/plugins/{plugin}`.

Data locations:

- The Worker in `services/plugins-api/` builds and signs the catalog. The public key is `services/plugins-api/catalog-public-key.txt` (compiled in; a placeholder until the production key lands).
- The catalog body is verified as the received bytes, before it is parsed.
- The bundled fallback catalog comes from `bundled-catalog.json`. With no URL or no usable key the daemon never fetches.
- Built-in plugins: a skill URL `bundled:<id>/<file>` names a tarball compiled in from `bundled-skills/<id>/<file>` (`BUNDLED_SKILLS` in `source.rs`), so it installs offline. It is still checked against the catalog `sha256`. The Contact form plugin ships this way; its entry is also in `services/plugins-api/src/catalog.ts` (with the same tarball under `skills/`), so keep the two in step.
- Entries that are unknown (category, transport), malformed, have a bad `id`, or need a newer app are hidden, not errors.

The web side is `web/src/modules/plugins/`, and the integration tests are in `tests/plugins/`.

## Autonomous workflow
1. Read this file, `mod.rs` and the file you're changing, plus its tests.
2. State the change in one sentence; keep it inside this module. Use other modules only through their `pub` items, never their internals.
3. Reproduce first (failing test or command), make the smallest fix, then verify.
4. Never commit, push, or open a PR unless the user asked in this session. Leave unrelated/untracked files alone.

## Verify
```sh
cargo test --lib plugins
cargo test --test architecture
```

# plugins: port status (src/plugins)

| Rust | Go | Status |
|---|---|---|
| `GET /api/plugins/catalog` | `Register` | ported |
| `GET /api/projects/{id}/plugins` | `Register` → `Installer.Installed` | ported |
| `POST /api/projects/{id}/plugins/{plugin}` | `Installer.Install` | ported |
| `DELETE /api/projects/{id}/plugins/{plugin}?removeSkill=` | `Installer.Uninstall` | ported (204) |
| catalog.rs (types, verify, valid_id, parse_entries, semver gate) | catalog.go | ported; semver compare hand-written |
| source.rs PluginCatalog (remote → cache → bundled, 24h TTL, 5 min backoff) | source.go `Catalog` | ported |
| install.rs unpack_skill, installs.json, events | install.go | ported |
| bundled-catalog.json, bundled-skills/ | copies embedded here | ported; **keep in step with src/plugins/** |

Wiring (not done): `plugins.Register(mux, &plugins.Installer{Projects, Catalog: plugins.NewCatalog(plugins.Config{RuntimeDir, CatalogURL, PublicKey, AppVersion}), Events, RuntimeDir})`.
`AppVersion` must be the daemon version (Cargo's 0.1.24 today); `CatalogURL` is the build-time `ORSO_PLUGINS_CATALOG_URL`.

## Tests
Rust tests in scope: 46 (catalog.rs 10, install.rs 12, tests/plugins/plugins.rs 24). Ported and passing: 46.
Extra: `TestEntrySerialisesLikeSerde` (wire shape, field order, nulls).

## Shortcuts / differences
- `DecodePublicKey` does not reject 32-byte non-points; `Verify` is crypto/ed25519 (RFC 8032), not
  dalek's `verify_strict` (also rejects small-order keys/R). The key is compiled in, so low risk.
- The compiled key is a Go const copy of services/plugins-api/catalog-public-key.txt (placeholder).
- Go's tar reader treats a directory entry's payload as more headers instead of skipping it, so
  any directory entry with a declared size is refused as unsafe (Rust refuses only when it blows the cap).
- Download errors say "request failed"/"download interrupted" rather than reqwest's text.
- Catalog decode matches JSON keys case-insensitively (encoding/json); serde is exact.

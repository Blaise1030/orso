# static: Rust → Go port status

Source: `src/static.rs`. Tests: its `#[cfg(test)]` units and `tests/static.rs`.

## Embedding

`go:embed` cannot reach outside `wails/`, so `gen.go` (`go generate ./static`, run from `wails/`)
copies into `embedded/` (git-ignored except its `.gitignore`, which also keeps `go:embed` compiling
before generation):

| Repo | `embedded/` | Excludes (the RustEmbed attributes) |
|---|---|---|
| `web/dist` (optional, `allow_missing`) | `web/` | `.DS_Store` |
| `templates/astro-starter` | `template/` | `node_modules`, `dist`, `.astro`, `integrations/orso`, `.DS_Store` |
| `packages/astro/src` | `integration/` | `node_modules`, `test`, `panel`, `.DS_Store` |
| `skills/vendor/vibesdk` | `skills/` | `README.md`, `.DS_Store` |
| `schemas/orso.schema.json` | `orso.schema.json` | — |

Symlinks are followed (template `CLAUDE.md` → `AGENTS.md`), like rust-embed. Re-run the generator
after `pnpm -C web build` or a template change; the build (`just`) should run it before `go build`.

## Public API

| Rust | Go | Status |
|---|---|---|
| `WebApp`, `Template`, `OrsoAstro`, `BundledSkills` | `WebApp`, `Template`, `Integration`, `Skills` (`fs.FS`) | ported |
| `settings::SCHEMA_JSON` (include_str) | `Schema []byte` | ported (for the settings port) |
| `BUNDLED_SKILL_NAMES` | `BundledSkillNames` | ported |
| `template_paths`, `orso_astro_paths`, `embed_paths` | `Paths(fs.FS)` | ported |
| `is_daemon_path` | `IsDaemonPath` | ported |
| `is_public_shell_request` | `IsPublicShellRequest(method, path)` | ported; pass it to `platform.RequireAuth` |
| `serve` (SPA fallback, ETag sha256, `If-None-Match`, cache policy, build hint) | `Handler()`, `SPA(fs.FS)` | ported |
| `extract_template`, `extract_orso_integration`, `extract_bundled_skills`, `safe_join` | — | live in `wails/projects` (`ExtractTemplate`, …, reading `projects.Assets`) |

## Tests

static.rs units: 6 of 9 here — template_contains_content_model_and_excludes_build_artifacts,
template_drops_the_legacy_helper_and_schema_registry, orso_astro_contains_package_sources_only,
template_does_not_embed_orso_astro, bundled_skills_embed_the_three_frontend_design_skills,
synced_integrations_orso_match_packages_astro_src (reads the repo). Not here:
extract_template_copies_integrations_orso, extract_template_installs_bundled_frontend_skills,
safe_join_rejects_traversal: the extract code is `wails/projects`' (its PORT.md does not list them
yet; port them there with `static.Template` etc. as `projects.Assets`). `safe_join` has no Go
counterpart: `fs.FS` paths are always relative and `..`-free (`fs.ValidPath`).

tests/static.rs: 6 of 10 here — public_shell_allowlist_is_explicit (with the
paths_outside_the_shell_allowlist list at the allowlist level), root_serves_index_html…,
pwa_files_are_served…, fingerprinted_assets_are_immutable_and_support_etag,
client_routes_fall_back_to_index_but_missing_files_and_daemon_paths_404,
content_editor_template_files_are_embedded. SPA tests run on a `fstest.MapFS` stand-in for
`web/dist` (Rust skips them without a build); `TestEmbeddedWebAppServesIndex` uses the real build.
Not here (they test the composed router: `platform.CheckHost` + `platform.RequireAuth` around
`Handler()`): shell_is_public_but_api_and_preview_still_require_a_token,
paths_outside_the_shell_allowlist_require_a_token (the 401s), token_link_on_root_sets_session_cookie,
host_allowlist_still_applies_to_the_shell. The integrator ports them with the daemon mux.

Template tests fail (not skip) until `go generate ./static` ran: a daemon without the template
cannot scaffold, and Rust fails to compile in that case.

## Known differences

- MIME types come from a fixed table of mime_guess answers (`.webmanifest` →
  `application/manifest+json`, `.js` → `text/javascript`, …), then `mime.TypeByExtension`.
- ETags are computed on first request per file and cached (rust-embed hashes at build time).

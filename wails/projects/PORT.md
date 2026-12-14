# projects: Rust → Go port status

Source: `src/projects/` (`mod.rs`, `http.rs`, `init.rs`). Tests: `tests/projects/` plus the `#[cfg(test)]` units.

## Routes

| Route | Status |
|---|---|
| `GET /api/projects` | ported |
| `POST /api/projects` `{name}` | ported |
| `POST /api/github/clone` `{repo, name?}` | ported (GitHub through the `GitHub` interface) |
| `PATCH /api/projects/{id}` `{autoApprove?, name?}` | ported |
| `DELETE /api/projects/{id}?confirm=true` | ported |
| `POST /api/projects/{id}/protection-hint/dismiss` | ported |
| `POST /api/projects/{id}/init` | ported |

Not wired in `wails/daemon.go` yet (platform's job): call `projects.Register(mux, reg, gh, rt)`.

## Public functions

| Rust | Go | Status |
|---|---|---|
| `ProjectRegistry::open`, `init_error` | `Open`, `InitError` | ported; the daemon must refuse to start when `InitError() != ""` |
| `list`, `get`, `create`, `create_from`, `delete`, `update` | same names | ported |
| `set_devserver`, `set_port`, `ensure_free_port`, `claimed_ports` | same names | ported |
| `protection_hint_dismissed`, `dismiss_protection_hint` | same names | ported |
| `apply_identity`, `ensure_identities` | same names | ported |
| `with_install_path`, `set_install_path` | `SetInstallPath` | ported |
| `install`, `install_with_path` | `Registry.Install` | ported |
| `validate_name`, `slugify` | `ValidateName`, `Slugify` | ported |
| `git::set_identity`, `git::has_identity`, `Identity::orso` | `SetIdentity`, `HasIdentity`, `OrsoIdentity` | ported here (platform has no identity helpers) |
| `init::run`, `starter_settings`, `orso_config_snippet` | `Init`, `StarterSettings`, `OrsoConfigSnippet` | ported |
| `static_files::extract_template`, `extract_orso_integration`, `extract_bundled_skills` | `ExtractTemplate`, `ExtractIntegration`, `ExtractSkills` | ported, reading from `Assets` |
| — | `Registry.Platform()` | new: the registry as `platform.Projects` for the other ported packages |

## Interfaces declared here (other agents' modules)

- `Settings` (src/settings): `Load(dir) (Loaded, error)` (root, installDir, install command; error text = `settings::describe`) and `InstallDirLenient(dir)`.
- `GitHub` (src/github): `Identity()`, `ValidateRepo`, `GitEnv()`, `CloneURL`.
- `Runtime` (preview devservers + watchers + chats): `Start(id)` (watch + start dev server, records status through `Registry.SetDevserver`), `Stop(id)`, `SetAutoApprove(id, on)`.
- `Options.RecordDeps` (preview `devserver::record_deps`), called after a successful install.
- `Assets`: the files Rust embeds (`templates/astro-starter`, `packages/astro/src`, `skills/vendor/vibesdk`, `schemas/orso.schema.json`). `go:embed` cannot reach outside `wails/`, so the daemon passes `fs.FS` values in.

## Tests: 42 of 44 ported (2 of them live in wails/preview)

| Rust test | Go |
|---|---|
| projects.rs: 21 of 24 | ported (`projects_test.go`) |
| `project_endpoints_require_auth` | ported: the routes behind `platform.RequireAuth` |
| `real_npm_install_and_site_builds` (`#[ignore]`, network) | not ported |
| `branch_protection_doc_ships_with_the_daemon` | not ported: the route is `src/changes/http.rs` |
| project_init.rs `init_http_writes_orso_yml_and_starts_preview` | ported with a fake `Runtime` |
| project_init.rs `missing_settings_skips_devserver_until_init`, `resume_all_skips_projects_without_orso_json` | ported in wails/preview (`TestMissingSettingsSkipsDevServerUntilInit`, `TestResumeAllSkipsProjectsWithoutSettings`): they test the dev server supervisor |
| template_deploy.rs: 5 of 5 | ported (read the template files in the repo) |
| mod.rs units: 4 of 4, http.rs: 1 of 1, init.rs: 7 of 7 | ported (`units_test.go`) |

Plus one Go-only test: `TestUpdateRenamesAndPersists` (PATCH had no Rust test).

## Known differences

- `DELETE /api/projects/..` and `/api/projects/real/../../outside`: Go's `ServeMux` redirects dot-segment paths to the cleaned path (3xx) where axum answers 404. Nothing is deleted either way.
- Starter `orso.yml` / `orso.json` text is hand-written to match serde's output (`shortcut:` in `init.go`); render it through the settings port once that exists.
- `init`'s fallback `root` lookup parses either settings file with `yaml.v3` (JSON is valid YAML for these files).
- JSON field names match case-insensitively in Go (`{"Name": …}` is accepted); serde is exact.

## Needs from platform

- Wire `Register` and `Open` in `daemon.go`, with real `Settings`, `GitHub`, `Runtime` and `Assets` (e.g. `os.DirFS` of the repo dirs or an `embed.FS` built at the module root).
- Refuse to start when `Registry.InitError()` is set (Rust `serve` does).
- Hand `Registry.Platform()` (or the registry itself) to the other ported packages instead of the static `platform.Projects` map.

## Managed git (403d4989)

`git` runs the process-wide git. `ApplyIdentity` returns false (logged once) while git
downloads; `EnsureIdentities` waits and `RescanWhenGitReady` (started by `server`) runs it on
`git.ready` with the identity of that moment. Tests: managedgit_test.go (the three Rust tests).

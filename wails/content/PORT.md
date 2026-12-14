# content: Rust to Go port status

Port of `src/content/` (routes in `src/content/http/`) into package `content`. Wire it with
`content.Register(mux, projects, content.Deps{Previews, Events, Identity})`; any member may be nil
(then no preview is ever running, events go nowhere, and commit templates get empty user tokens).

## Routes

| Route | Status |
|---|---|
| `GET /api/content/collections` | ported, with `media` (one unnamed library is an object, several an array) and per-collection `i18n` |
| `GET /api/content/entries` | ported (translations listed once, by their default-locale file) |
| `GET /api/content/entry` | ported, with `locale` and `translations` |
| `GET /api/content/history` | ported |
| `GET /api/content/history/{sha}` | ported |
| `POST /api/content/entry` (create) | ported: JSON or multipart with images, filename templates, folders, list files, settings- and manifest-backed (through `/__orso`) collections, commit templates |
| `PUT /api/content/entry` (update) | ported, with `locale`, `unset`, images and custom commit messages |
| `DELETE /api/content/entry` | ported (owned assets set aside until the commit lands) |
| `POST /api/content/entry/rename` | ported (rewrites references and owned asset links in one commit) |
| `POST /api/content/entry/impact` | ported |
| `POST /api/content/entry/translation` | ported |
| `POST /api/content/preview-path` | ported (settings `preview` template, else the running preview's `previewPath`) |
| `GET/POST/DELETE /api/projects/{id}/media/{library}` | ported |
| `/__orso` integration client (integration.rs) | ported (`integration.go`): loopback only, 2 MiB caps, 10 s timeout, no proxy or redirects |

## Rust files

| File | Go |
|---|---|
| `catalog.rs` | `catalog.go`, `descriptor.go` (no catalog/list-value cache, see below) |
| `shape.rs` | `shape.go`, `shape_extra.go` (filename templates, preview links, TOML, localized fields) |
| `validate.rs` | `validate.go` |
| `mutation.rs` | `mutation.go` |
| `lifecycle.rs` | `lifecycle.go` (impact, rename, delete, undo journal) |
| `images.rs` | `images.go` |
| `media.rs`, `http/media.rs` | `media.go` |
| `integration.rs` | `integration.go` |
| `i18n.rs` | `i18n.go` |
| `commit_message.rs` | `commit.go` |
| `file_types.rs` | `filetypes.go` |
| `preview_path.rs` | `shape_extra.go` (`previewLink`), `http.go` |
| `settings.rs` (content section) | `settings.go`, `settings_extra.go` |
| `http/*.rs` | `http.go`, `media.go` |

Also in this package: the src/fs.rs `tree`/`read_file` sandbox (`fs.go`) and src/git.rs
`file_log`/`file_at` (`history.go`), since nothing in `platform` has them yet.

## Tests

Rust tests in scope: 165 in `tests/content/` plus 140 `#[test]`s in `src/content/` = 305.
Ported: 305 (303 run and pass; the 2 that Rust marks `#[ignore]` are `t.Skip` stubs).

| Rust tests | Go |
|---|---|
| `content_catalog.rs` 36 | `catalog_test.go` 36. `content_routes_require_project_and_share_auth_boundary`: only the 404 half; the 401 half is the daemon's auth middleware |
| `content_checkpoint.rs` 8 | `checkpoint_test.go` 8 |
| `content_history.rs` 12 | `history_test.go` 12 |
| `content_mutation.rs` 27 | `mutation_test.go` 11 + `mutation_preview_test.go` 17 (`local_and_github_projects_reject_writes_on_main` is split in two; the GitHub half uses a `Repo`-tagged clone instead of the projects module's clone) |
| `content_lifecycle.rs` 10 | `lifecycle_test.go` 10. The History-restore halves call the checkpoints module's restore route; here they check the parent commit still holds the original files |
| `content_translations.rs` 14 | `translations_test.go` 14 |
| `content_images.rs` 40 | `images_test.go` 40 |
| `content_integration.rs` 16 | `integration_test.go` 16 (the 10 s timeout test is skipped, `#[ignore]` in Rust too) |
| `content_endpoint.rs` 1, `content_e2e.rs` 1 | `integration_test.go`: endpoint ported; e2e skipped (needs npm, network and the projects/devserver modules; `#[ignore]` in Rust) |
| `catalog.rs` 25, `validate.rs` 23 | `descriptor_test.go` 25, `validate_test.go` 23 |
| `shape.rs` 21 | `shape_test.go` 3 + `shape_extra_test.go` 18 |
| `i18n.rs` 13, `commit_message.rs` 8, `settings.rs` 43 | `i18n_test.go` 13, `commit_test.go` 8, `settings_test.go` 43 (`media_for_field` is a settings-module helper no content code calls; only default and by-name library selection are checked) |
| `file_types.rs` 5, `preview_path.rs` 2 | `filetypes_test.go` 7 |

The preview-backed tests run the repo's own fake dev server
(`packages/astro/test/fixtures/fake-devserver.mjs`, as `tests/common::fake_devserver` does) once
per test binary through `fakeEndpoint`, restarting it before its 60 s lifetime guard. They skip
when `node` or `packages/astro/node_modules` is missing.

## Known differences (shortcut comments in the code)

- YAML documents (`kind: yaml`) are written with yaml.v3; the data round-trips but layout may
  differ from serde_yaml's. Front matter (`yaml_flow`) and JSON are byte-identical.
- TOML documents are written with BurntSushi/toml (keys sorted like the toml crate); spacing
  of nested tables may differ from the toml crate's.
- No catalog cache: every request rereads settings, the manifest and entry files.
- Settings validation checks only the root-level keys content owns; `src/settings` checks the rest.
- Number formatting approximates ryu's exponent form (exact for everyday numbers).
- Commits with a custom message or template: `platform.CheckpointPaths` always adds the
  `checkpoint: ` prefix, so `commitSelected` rewrites that commit's message with
  `commit-tree`/`update-ref` under `platform.Lock`.
- `encoding/json` matches request field names case-insensitively where serde is exact.

## Needs from platform / other ports

- `platform.CommitPaths(dir, message, paths)`: a scoped commit without the `checkpoint: `
  prefix, to replace the commit-tree rewrite in `commit.go`.
- `content.Previews` (`ContentEndpoint(project) (*content.Endpoint, error)`): the dev-server
  port; `Endpoint{URL: "http://127.0.0.1:<port>/__orso", Token: <ORSO_CONTENT_TOKEN>}` while a
  preview with the orso integration is ready, nil otherwise.
- `content.Events` (`Emit(kind, fields)`): `*platform.EventBus`.
- `content.Identity` (`Identity() (name, email string)`): the github port's signed-in user.
- daemon.go: `content.Register(mux, projects, content.Deps{...})`.

## Managed git (403d4989)

`FileLog` checks git is ready first; `current_branch` is `platform.CurrentBranch` (the
process-wide git, tested in wails/platform). Media status keeps `git_not_ready`.

## Default branch (26d8cc42)

A file version is published when the default branch (`platform.DefaultBranch`) reaches it.

<!-- repo-conventions v2 -->
# Testing

- Where tests live: Rust unit tests inline in the module (`#[cfg(test)]`); Rust integration tests in `tests/`; web tests as `*.test.ts` next to the source file in `web/src/`; Playwright e2e in `e2e/`.
- Frameworks: `cargo test` (unit and integration), vitest (web), Playwright (e2e, owned by the repo owner).
- Which level a change needs:

  | Change | Tests |
  |---|---|
  | Domain rule or use-case (Rust) | Unit test in the module |
  | Route, wire type or error envelope | Integration test in `tests/` |
  | Web store, use-case or component | vitest `*.test.ts` next to the file |
  | Layer boundaries | `tests/architecture.rs` / `web/src/architecture.test.ts` |
  | A user flow across daemon and UI | Playwright in `e2e/` |

- Behaviour-preserving by default: routes, wire types, and the `{error:{code,message}}` envelope are contracts — integration tests in `tests/` assert them unmodified.
- Bug fixes start with a failing test that reproduces the bug.
- Tests assert behaviour, not implementation: they would fail if the code were wrong.
- Don't: edit the contract tests in `tests/` to fit a refactor (change the code; see [tests/AGENTS.md](../../tests/AGENTS.md)), or weaken an e2e assertion to make a run green (see [e2e/AGENTS.md](../../e2e/AGENTS.md)).

## Which tests are picked

You don't run every test for every change. [`.github/scripts/ci-select.mjs`](../../.github/scripts/ci-select.mjs) picks the tests a change can break, and `just test-affected` runs that pick on your machine ([verification.md](verification.md)). The manual `ci.yml` workflow uses the same selector for its path-filtered jobs.

| Change | Runs |
|---|---|
| Module `m` (`src/m/`, `tests/m/`) | `cargo test --lib -- m::`, the `[[test]]` targets under `tests/m/`, the same for every module that imports `m` or listens for an event `m` emits, and always the shared targets (`architecture`, `health`, `static`, `ctl`, `git_shim`) |
| Web (`web/src/`, `web/packages/`) | `vitest related <changed files>` plus `src/architecture.test.ts`. Vitest follows imports itself |
| e2e | `specs/smoke.spec.ts` plus `specs/<m>/` for every affected module, Rust or web |
| Shared code (`src/*.rs`, `src/{application,domain,infrastructure,interfaces,http}/`, `tests/common/`, `tests/fixtures/`, `Cargo.*`, `schemas/`, web config, shared web folders, e2e fixtures) | Everything |
| `ci.yml`, `ci-select*`, a manual CI run (Actions → CI → Run workflow) | Everything |

The selector reads dependencies from the code: `crate::m` / `orso::m` paths and their re-export aliases, `@/modules/m` imports, and `events::X` constants. Imports and events need no upkeep. Keep it accurate when a dependency is something else:

- **A test reads a file outside its module** (`include_str!`, a fixture path, a template or package folder): add the path and the module whose tests read it to `RUST_INPUTS`.
- **A new re-export** under another name (`pub use crate::m::x as y` in `src/lib.rs` or `src/http/mod.rs`): add `y: "m"` to `RUST_ALIASES`.
- **A new Platform folder in `src/`**: add it to `RUST_SHARED_DIRS`, so a change there runs everything.
- **A new web file that changes how every test runs** (config, setup): add it to `WEB_ALL`.
- **A test for module `m`** goes in `tests/m/` or `e2e/specs/m/`. A test at the top of `tests/` or `e2e/specs/` is shared: it runs on every PR.
- **A new module** needs nothing: its folders are found by name.

`just test-affected` runs the pick for your checkout, uncommitted changes included (`--dry-run` lists the commands, `--e2e` adds the Playwright specs). It is the gate, not a shortcut: a wrong pick is a missed test, so keep the selector accurate (below).

Change the selector with its tests: `node --test .github/scripts/ci-select.test.mjs`.

## Route contracts

New routes and the integration tests that pin them, so a change to one shows which tests to read:

| Route | Contract | Tests |
|---|---|---|
| `GET /api/projects/{id}/media/{library}?path=&page=&perPage=` | `{library, input, output, path, folders: [{name, path}], files: [{name, path, url, size}], page, perPage, total}`. Paths are library-relative; `..`, absolute, hidden and symlinked paths are refused (403, `unsafe_path`); no `media` → 404 `no_media_library` | `tests/content/content_images.rs` (`media_list_*`) |
| `POST /api/projects/{id}/media/{library}` | multipart `branch`, optional `path` (folder), one `file` part each → `{files: [...]}`. At most 20 files of 10 MiB, and 60 MiB in all, per request (the web client batches). Types must match the library's `categories`/`extensions` (default: images); refused with 400 `unsupported_media` (or `unsupported_image` for a bad image). Names follow the library's `rename`. Needs the active change (409 `branch_changed`, `CHANGE_REQUIRED`); one checkpoint | `media_upload_*` |
| `DELETE /api/projects/{id}/media/{library}` | JSON `{branch, path}` → `{path}`. Only a regular file inside the library (403 `unsafe_path`, 404 when missing), committed as it is (409 `uncommitted_media` otherwise, so history can restore it); needs the active change; one checkpoint, and a failed commit puts the file back | `media_delete_*`, `media_writes_*` |
| `GET /api/projects/{id}/pins` | `{pins: [Pin]}` in creation order; an unreadable file lists as empty and is left as it is; unknown project → 404 | `tests/preview/pins.rs` |
| `POST /api/projects/{id}/pins` | JSON `{path, device, selector, file?, loc?, fx, fy, x, y, sessionId, note}` → 201 with the pin plus its `number` (the project's next, never reused), `createdAt`, `resolved: false`. `path` starts with `/`, `device` is `desktop`/`tablet`/`mobile`, `file` is project-relative, `loc` is `line:col`, text at most 4096 bytes; otherwise 400. A failed write → 500 `EIO` and nothing saved. Stored in `{state_dir}/{project}/pins.json`, not in the working tree | `tests/preview/pins.rs` (`f1_*`, `f2_4_*`) |
| `PATCH /api/projects/{id}/pins/{pin}` | JSON `{resolved: bool}` and nothing else → 200 with the updated pin. Only that flag changes: its chat, number and note are not touched. Unknown project or pin → 404; any other body → 400 | `tests/preview/pins.rs` (`f4_1_*`, `f4_2_*`, `patching_*`) |
| `DELETE /api/projects/{id}/pins/{pin}` | `{deleted: <number>}`. Removes that pin only: its chat is not touched and its number is never handed out again. Unknown project or pin → 404 | `tests/preview/pins.rs` |
| `POST /api/ctl/screenshot` | JSON `{project, token}` with the live chat's hook token (no daemon token; wrong or stale token → 403 and the app is not asked). Emits `preview.capture {projectId, requestId, path: "/", device: "desktop"}` and waits up to 9 s for a window's answer → `{path, width, height}`: an absolute path of a PNG under `{state_dir}/{project}/screenshots/`, and the PNG's real size. No answer → 504 "No orso window took the screenshot…" and the request is forgotten; a window that cannot take it → its own message (cut to 300 characters, control and invisible characters removed) in the error envelope; a file that cannot be written → "The screenshot couldn't be saved."; the command going away frees the project at once; a second request while one waits → 409. The CLI adds `note` ("approximate: …") on success only | `tests/preview/screenshots.rs`, `tests/ctl.rs`, `src/ctl.rs` tests |
| `POST /api/projects/{id}/screenshots/{requestId}` | An app window's answer (daemon token required, so 401 without). `Content-Type: image/png` with the PNG (checked by its bytes and a whole, non-empty header; at most 4 MiB → 413, not a PNG → 400) or `application/json` `{"error": message}`. Saved by the daemon under a name of its own, never the request id. An unknown, expired or another project's `requestId` → 404 and nothing saved. A refused body doesn't use the request up | `tests/preview/screenshots.rs` |

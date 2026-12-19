<!-- repo-conventions v2 -->
# Testing

- Where tests live: Go tests as `*_test.go` next to the file in `wails/<package>/`; web tests as `*.test.ts` next to the source file in `web/src/`; Playwright e2e in `e2e/`.
- Frameworks: `go test` (Go daemon), vitest (web), Playwright (e2e, owned by the repo owner).
- Which level a change needs:

  | Change | Tests |
  |---|---|
  | Logic in a Go module | `*_test.go` in that module's package |
  | Route, wire type or error envelope | A Go test that calls the route over HTTP: the module's `*_test.go` (for example `wails/content/images_test.go`), and `wails/server/routes_test.go`, which checks that every route the daemon had before the Go move is still served |
  | Web store, use-case or component | vitest `*.test.ts` next to the file |
  | Layer boundaries | `wails/architecture_test.go` / `web/src/architecture.test.ts` |
  | A user flow across daemon and UI | Playwright in `e2e/` |

- Behaviour-preserving by default: routes, wire types, and the `{error:{code,message}}` envelope are contracts. Each module's route tests (`*_test.go`, listed under [Route contracts](#route-contracts)) assert them unmodified, and `wails/server/routes_test.go` checks that the older routes are still served.
- Bug fixes start with a failing test that reproduces the bug.
- Tests assert behaviour, not implementation: they would fail if the code were wrong.
- Don't: edit a route contract test to fit a refactor (change the code instead), or weaken an e2e assertion to make a run green (see [e2e/AGENTS.md](../../e2e/AGENTS.md)).

## Which tests are picked

You don't run every test for every change. [`.github/scripts/ci-select.mjs`](../../.github/scripts/ci-select.mjs) picks the tests a change can break, and `just test-affected` runs that pick on your machine ([verification.md](verification.md)). The manual `ci.yml` workflow uses the same selector for its path-filtered jobs.

| Change | Runs |
|---|---|
| Daemon (`wails/`, or a file its tests read: `GO_INPUTS`) | `go test ./...` in `wails/`. Go's test cache skips the packages the change can't affect |
| Module `m` (`wails/m/`) | e2e for `m`, for every package `go list -deps` shows depends on `m`, and for every web module that imports web module `m` |
| Web (`web/src/`, `web/packages/`) | `vitest related <changed files>` plus `src/architecture.test.ts`. Vitest follows imports itself |
| e2e | `specs/smoke.spec.ts` plus `specs/<m>/` for every affected module, Go or web |
| Shared code (`wails/*.go`, `wails/go.*`, `wails/{platform,server,static,cmd}/`, `schemas/`, web config, shared web folders, e2e fixtures) | `go test ./...` and every e2e spec |
| `ci.yml`, `ci-select*`, a manual CI run (Actions → CI → Run workflow) | Everything |

The selector reads dependencies from the code: `go list -deps` for Go packages and `@/modules/m` imports for web modules. Imports need no upkeep. Keep it accurate when a dependency is something else:

- **A Go test reads or embeds a file outside `wails/`** (a fixture path, a template or package folder): add the path and the module whose tests read it to `GO_INPUTS`.
- **A new Platform package in `wails/`**: add it to `GO_SHARED_DIRS`, so a change there runs every e2e spec.
- **A module subscribes to another module's platform event** (`bus.Subscribe()` and a `platform.X` kind) without importing it: add the pair to `GO_EVENT_LISTENERS`.
- **A new web file that changes how every test runs** (config, setup): add it to `WEB_ALL`.
- **A test for module `m`** goes in `wails/m/` or `e2e/specs/m/`. A spec at the top of `e2e/specs/` is shared: it runs on every PR.
- **A new module** needs nothing: its folders are found by name.

`just test-affected` runs the pick for your checkout, uncommitted changes included (`--dry-run` lists the commands, `--e2e` builds the Go daemon (`target/go/orso`) and adds the Playwright specs). It is the gate, not a shortcut: a wrong pick is a missed test, so keep the selector accurate (below).

Change the selector with its tests: `node --test .github/scripts/ci-select.test.mjs .github/scripts/test-affected.test.mjs`.

## Route contracts

New routes and the Go tests that pin them, so a change to one shows which tests to read:

| Route | Contract | Tests |
|---|---|---|
| `GET /api/templates` | `{templates: [{id, name, description, framework}]}`, in the order the gallery shows them: Astro (`astro-starter`) first. `framework` is an icon key the web app maps to an icon | `wails/projects/http_test.go` |
| `POST /api/projects` | JSON `{name, template?}` → 201 with the new project. `template` is an id from `GET /api/templates`; missing or empty means `astro-starter`. An id not in the list → 400 `BADREQ` and nothing created; a failed template download → 502 `GITHUB_ERR` and nothing created | `wails/projects/http_test.go`, `wails/projects/templates_test.go` |
| `POST /api/projects/open` | JSON `{path}` → 201 with the new project, `local: true`, started where it is (nothing copied into the projects dir); 200 with the existing project when that folder is already open. `path` must be absolute and a git repository (has `.git`); the disk root, the home folder, and the projects dir, anything inside it or anything holding it → 400 `BADREQ` and nothing added. `DELETE /api/projects/{id}` on a `local` project only forgets it: its folder is never touched | `wails/projects/openlocal_test.go` |
| `POST /api/projects/pick-folder` | Mac app only (404 elsewhere): shows the native folder picker → `{path}`, `null` when cancelled | — (native dialog; `web/src/modules/projects/ProjectsGrid.test.ts` covers the client) |
| `GET /api/projects/{id}/media/{library}?path=&page=&perPage=` | `{library, input, output, path, folders: [{name, path}], files: [{name, path, url, size}], page, perPage, total}`. Paths are library-relative; `..`, absolute, hidden and symlinked paths are refused (403, `unsafe_path`); no `media` → 404 `no_media_library` | `wails/content/images_test.go` (`TestMediaList*`) |
| `POST /api/projects/{id}/media/{library}` | multipart `branch`, optional `path` (folder), one `file` part each → `{files: [...]}`. At most 20 files of 10 MiB, and 60 MiB in all, per request (the web client batches). Types must match the library's `categories`/`extensions` (default: images); refused with 400 `unsupported_media` (or `unsupported_image` for a bad image). Names follow the library's `rename`. Needs the active change (409 `branch_changed`, `CHANGE_REQUIRED`); one checkpoint | `wails/content/images_test.go` (`TestMediaUpload*`) |
| `DELETE /api/projects/{id}/media/{library}` | JSON `{branch, path}` → `{path}`. Only a regular file inside the library (403 `unsafe_path`, 404 when missing), committed as it is (409 `uncommitted_media` otherwise, so history can restore it); needs the active change; one checkpoint, and a failed commit puts the file back | `wails/content/images_test.go` (`TestMediaDelete*`, `TestMediaWrites*`) |
| `GET /api/projects/{id}/pins` | `{pins: [Pin]}` in creation order; an unreadable file lists as empty and is left as it is; unknown project → 404 | `wails/preview/pins_test.go` |
| `POST /api/projects/{id}/pins` | JSON `{path, device, selector, file?, loc?, fx, fy, x, y, sessionId, note}` → 201 with the pin plus its `number` (the project's next, never reused), `createdAt`, `resolved: false`. `path` starts with `/`, `device` is `desktop`/`tablet`/`mobile`, `file` is project-relative, `loc` is `line:col`, text at most 4096 bytes; otherwise 400. A failed write → 500 `EIO` and nothing saved. Stored in `{state_dir}/{project}/pins.json`, not in the working tree | `wails/preview/pins_test.go` |
| `PATCH /api/projects/{id}/pins/{pin}` | JSON `{resolved: bool}` and nothing else → 200 with the updated pin. Only that flag changes: its chat, number and note are not touched. Unknown project or pin → 404; any other body → 400 | `wails/preview/pins_test.go` |
| `DELETE /api/projects/{id}/pins/{pin}` | `{deleted: <number>}`. Removes that pin only: its chat is not touched and its number is never handed out again. Unknown project or pin → 404 | `wails/preview/pins_test.go` |
| `POST /api/ctl/screenshot` | JSON `{project, token, path?, device?}` with the live chat's hook token (no daemon token; wrong or stale token → 403 and the app is not asked). `path` defaults to `/` and must start with one `/` (no scheme or host, no backslash, spaces or hidden characters, at most 2048 bytes); `device` defaults to `desktop` and is `desktop`/`tablet`/`mobile`; otherwise 400 and the app is not asked (the CLI refuses them before any request, exit 2). Emits `preview.capture {projectId, requestId, path, device}` and waits up to 9 s for a window's answer → `{path, width, height}`: an absolute path of a PNG under `{state_dir}/{project}/screenshots/`, and the PNG's real size. No answer → 504 "No orso window took the screenshot…" and the request is forgotten; a window that cannot take it → its own message (cut to 300 characters, control and invisible characters removed) in the error envelope; a file that cannot be written → "The screenshot couldn't be saved."; the command going away frees the project at once; a second request while one waits → 409. The CLI adds `note` ("approximate: …") on success only | `wails/preview/screenshots_test.go`, `wails/preview/ctl_test.go`, `wails/server/ctl_port_test.go`, `wails/ctl/ctl_test.go` |
| `POST /api/ctl/navigate` | JSON `{project, token, path}` with the live chat's hook token (wrong or stale → 403). `path` is required and checked as for `ctl/screenshot`; otherwise 400 and nothing is sent. A dev server that isn't ready fails at once, saying its state. Emits `preview.navigate {projectId, path}` → `{ok, path}` without waiting for the page to load | `wails/preview/act_ctl_test.go`, `wails/ctl/ctl_test.go` |
| `POST /api/ctl/{click,hover,type}` | JSON `{project, token, selector, text?}` with the live chat's hook token (wrong or stale → 403); body at most 16 KiB (400). `selector` is 1–500 bytes with no hidden characters; `text` only for `type`, required there, at most 2,000 characters; otherwise 400 and no window is asked (the CLI refuses them first, exit 2). A dev server that isn't ready fails at once. Emits `preview.act {projectId, requestId, action, selector, text}` and waits up to 9 s → `{action, element}` (`element` from the page, tidied as for screenshots). No answer → 504 "No orso window acted…" and the project is free again; the command going away → 504 "The command was stopped…"; a window that couldn't act → its message; a second request while one waits → 409 | `wails/preview/act_ctl_test.go`, `wails/preview/actions_test.go`, `wails/ctl/ctl_test.go` |
| `POST /api/projects/{id}/actions/{requestId}/claim` | An app window taking a `preview.act` before it acts (daemon token required). The first claim → 200; any later one → 409, and that window doesn't act. An unknown or finished `requestId` → 404 | `wails/preview/actions_test.go`, `wails/preview/act_ctl_test.go` |
| `POST /api/projects/{id}/actions/{requestId}` | The claiming window's answer (daemon token required), JSON at most 16 KiB: `{action, element}` or `{error}`. Anything else → 400. An unknown, finished or another project's `requestId` → 404 | `wails/preview/actions_test.go`, `wails/preview/act_ctl_test.go` |
| `POST /api/projects/{id}/screenshots/{requestId}` | An app window's answer (daemon token required, so 401 without). `Content-Type: image/png` with the PNG (checked by its bytes and a whole, non-empty header; at most 4 MiB → 413, not a PNG → 400) or `application/json` `{"error": message}`. Saved by the daemon under a name of its own, never the request id. An unknown, expired or another project's `requestId` → 404 and nothing saved. A refused body doesn't use the request up | `wails/preview/screenshots_test.go` |
| `GET /api/setup/keybindings` | `{overrides}`: the designer's keybinding overrides as a map of action id → key string or `null` (no key); `null` until one is saved or when the file isn't such a map. Kept by the daemon because the desktop UI's local storage doesn't survive a relaunch | `wails/settings/setup_test.go` |
| `PUT /api/setup/keybindings` | JSON `{overrides}` → `{overrides}`. The map must be action id → key string or `null`, at most 100 entries, body at most 8 KB; otherwise 400 `BADREQ` and the saved file is kept. An empty map is saved (it is "reset all"). Which ids and keys the app can use is the app's call | `wails/settings/setup_test.go` |
| `GET /api/setup/features` | `{enabled}`: ids of the experimental features turned on in App settings → Experimental; `[]` until one is, or when the file is unreadable. Kept by the daemon because the desktop UI's local storage doesn't survive a relaunch | `wails/settings/setup_test.go` |
| `PUT /api/setup/features` | JSON `{enabled}` → `{enabled}` with repeats dropped. Each id 1–64 characters, at most 64 ids, body at most 4 KB; otherwise 400 `BADREQ` and the saved file is kept. An empty list turns everything off. Which ids mean something is the app's call | `wails/settings/setup_test.go` |
| `GET /api/changes?project=` (`defaultBranch`), `POST /api/changes/leave`, `POST /api/changes/{branch}/cleanup`, `DELETE /api/changes/{branch}`, `GET /api/branch-diff` | `defaultBranch` (next to `changes`) is the project's live branch: what the clone's `refs/remotes/origin/HEAD` names (e.g. `master`), else `main` (no `origin`, or one added later). Leave, cleanup and delete return it as `branch` when they land on the live site; branch-diff's `base` is `origin/<it>` or `<it>`. Tasks start from it, Get latest/cleanup/review fetch it, and pull requests are opened into it | `wails/changes/default_branch_test.go`, `wails/review/default_branch_test.go` |
| `GET /api/changes?project=` (remote rows) | After the local tasks, `{branch, title, remote: true, prState: "draft" or "open"}` for each open task PR in the project's own repo whose `content/*` head isn't a local branch. Forks (and deleted forks) are left out. Best effort within 4 s: not on GitHub, signed out, or GitHub failing or slow gives the local tasks alone and no error | `wails/changes/remote_tasks_test.go` (`TestList*`), `wails/server/changes_remote_port_test.go` |
| `GET /api/changes/conflicts?project=`, `GET\|POST /api/changes/conflicts/{id}…` | A combine is a worktree at `{StateDir}/combine/{project}/{id}`, mid-merge: `id` is the branch, base64url-encoded (stable, so it survives a daemon restart), `tip` its `HEAD`, `incoming` its `MERGE_HEAD`, `choices` read from its index. A session has no `expiresAt`. Listed only while the worktree has `MERGE_HEAD`; finish and abandon remove it | `wails/changes/combine_test.go`, `wails/changes/conflicts_test.go`, `e2e/specs/changes/conflicts-restart.spec.ts` |
| `POST /api/changes/{branch}/switch` with `remote: true` | JSON `{project, remote: true}` → `{branch, title}` (the PR's title): fetches `origin/<branch>`, creates a tracking branch and checks it out (clean tree, 409 otherwise). 400 before any save or git call when the name is invalid or not `content/*`, it isn't the head of an open task PR, or GitHub errors, times out or nobody is signed in | `wails/changes/remote_tasks_test.go` (`TestSwitchRemote*`, `TestPickUp*`), `wails/server/changes_remote_port_test.go` |

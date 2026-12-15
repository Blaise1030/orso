# Go only: remove Rust from orso

- Status: approved (2026-12-15)
- Tracker: none yet (the plan creates the parent issue)
- Cost: $unknown (the host reports no usage) · model claude-opus-5-5 · review claude-opus-5-5 · generated 2026-12-15

**Areas.** Deleted: `src/`, `tests/`, `build.rs`, `Cargo.toml`, `Cargo.lock`, `src-tauri/`, `.agents/skills/porting-rust-module-to-go/`, `.claude/skills/porting-rust-module-to-go`, `.github/scripts/desktop-latest-json.sh`, the 17 `wails/*/PORT.md` files. Changed: `wails/` (version, desktop chip, architecture test, ported tests, `scripts/bundle.sh`), `.github/workflows/{ci,release,release-pr,desktop-release}.yml`, `.github/scripts/{ci-select.mjs,test-affected.mjs}`, `scripts/install.sh`, `justfile`, `e2e/fixtures/daemon.ts` and `daemon.test.ts`, `web/src/app/desktopUpdateCheck.ts`, `site/scripts/orso-yml-reference.test.mjs`, `.claude/skills/qa-onboarding-sandbox/scripts/sandbox.sh`. Docs: `AGENTS.md`, `CLAUDE.md`, `README.md`, `REVIEW.md`, `SECURITY.md`, `.github/CODEOWNERS`, `docs/architecture.md`, `docs/desktop-release.md`, all 7 files in `docs/conventions/`, `wails/AGENTS.md`, `packages/astro/README.md`, and every `AGENTS.md`/`CLAUDE.md` under a deleted folder.

## Terms

| Term | Means |
|---|---|
| Go daemon | The orso server in `wails/`, run by the Mac app or by `orso serve` |
| Mac app | `wails/main.go`, the Wails window that runs the Go daemon in-process |
| CLI | `wails/cmd/orso`: `orso serve`, `ctl`, `init`, and the hidden `git-shim` |
| `platform` | `wails/platform/`: shared code (auth, paths, errors, git). Imports no other orso package |
| Module | A feature package in `wails/` (`assistant`, `changes`, `chat`, `checkpoints`, `content`, `ctl`, `design`, `files`, `github`, `gitshim`, `plugins`, `preview`, `projects`, `review`, `settings`, `terminal`). Per `docs/conventions/architecture.md`, a module may use `platform` and another module's exported API |
| Composer | The packages that build and wire everything: `server`, `cmd/orso`, and the root `main` package |
| `static` | `wails/static/`: embedded assets (web app, template, schema), filled by `go generate ./static` |
| Git shim | The `git` the chat agent sees: `orso git-shim` (`wails/gitshim/`), which allows some git commands and runs the real git named by `ORSO_REAL_GIT` |
| `ORSO_BIN` | The e2e fixtures' environment variable naming which `orso` binary to start |

## Problem

orso has two daemons and two Mac apps doing the same job. The Rust daemon (`src/`, about 1,380 tests) and the Tauri app (`src-tauri/`) ship as `orso-*.dmg` and the CLI tarballs; the Go daemon (`wails/`, about 1,360 tests) ships beside them as `orso-go-*.dmg`. Every fix lands twice: [PR #358](https://github.com/Blaise1030/orso/pull/358) fixed the same GitHub sign-in bug in `src/main.rs` and `wails/cmd/orso/main.go`.

The Go daemon can stand alone:

- The full e2e suite passes against it: 78 passed, 0 failed, 5 skipped (the same 5 are skipped on Rust: one demo-only spec and the hidden Review tab). Run locally on 2026-12-15 with `ORSO_BIN` set to a build of `wails/cmd/orso`.
- `wails/server/server.go` serves plugins, checkpoints and `ctl change-status`; the "not done" notes in `wails/*/PORT.md` are out of date.
- The CLI cross-compiles for Linux on both chips with `CGO_ENABLED=0` (built locally; not yet run on Linux).
- Existing users keep their data: both apps use bundle id `io.github.blaise1030.orso`, `~/Library/Application Support/orso/`, `~/orso-projects` and the same `.orso/` files. Read from the code, not yet run.

What still ties the project to Rust or Tauri:

- **Version.** `Cargo.toml` and `package.json` are bumped at release. Go hard-codes `0.1.24` in four places: `wails/main.go:37` and `wails/cmd/orso/config.go:23` (overridden for the DMG by `bundle.sh` from `package.json`, not for the CLI), plus `wails/assistant/agents.go:201` and `wails/chat/acp.go:23`, which are sent to agents as `clientInfo`.
- **Release.** `release.yml` builds the CLI tarballs (Mac and Linux, both chips), `install.sh` downloads them, and the formula for the [Blaise1030/homebrew-tap](https://github.com/Blaise1030/homebrew-tap) points at them; all built with cargo. `release-pr.yml` bumps `Cargo.toml`. The release e2e builds Rust.
- **Desktop.** The site's download button and the in-app update check use `orso-<target>.dmg`, today the Tauri DMG; `desktop-release.yml:131,135` names the Go DMG `orso-go-*`. The update check needs `data-desktop-arch` (`aarch64` or `x86_64`), which only Tauri sets, so Go app users are sent to the releases page. `wails/scripts/bundle.sh` reads its icon from `src-tauri/icons/`.
- **Tests and tooling.** `ci.yml`, `ci-select.mjs`, `test-affected.mjs`, the `justfile` and the e2e default binary (`target/debug/orso`) assume cargo. Go tests run only in `desktop-release.yml`. `tests/architecture.rs` has no Go equivalent. The release checklist's dependency audit is `cargo audit`; nothing audits Go dependencies. `docs/conventions/testing.md` says route contracts are pinned by `tests/*.rs`.

## Flows

### F1: A new user downloads the Mac app
`User clicks Download on the site → gets the Go app's DMG → opens orso`

- F1.1: Given a published release, then its assets include `orso-v<ver>-aarch64-apple-darwin.dmg`, `orso-v<ver>-x86_64-apple-darwin.dmg`, `orso-aarch64-apple-darwin.dmg` and `orso-x86_64-apple-darwin.dmg`, each built from `wails/`, and no `orso-go-*` asset.
- F1.2: Given the site, when its download button renders, then it links `orso-<target>.dmg` for the visitor's chip (same names as today, now the Go app).
- F1.3: Given the release DMG, when mounted, then the app's bundle id is `io.github.blaise1030.orso` and its name is `orso`.
- F1.4: Given release `v<ver>`, then the Mac app's `GET /api/health`, the CLI's `orso --version` and the `clientInfo.version` sent to agents all report `<ver>`. The version comes from `package.json` (which `release-pr.yml` already bumps) through one `-ldflags -X` value; no Go file holds a version number.

### F2: An existing user updates
`User on an older orso → sees the update prompt → downloads the Go app → keeps their projects, settings and sign-ins`

- F2.1: Given the Go Mac app, when a page loads, then `document.documentElement.dataset.desktopArch` is `aarch64` on an Apple silicon Mac and `x86_64` on an Intel Mac, judged by the hardware (an Intel build under Rosetta still reports `aarch64`), as `src-tauri/src/main.rs` does today.
- F2.2: Given a newer release exists, when the update check runs in the Go Mac app, then it links that release's `orso-<target>.dmg` for the Mac's chip.
- F2.3: Given a projects folder and `~/Library/Application Support/orso/` written by the Rust daemon (`.orso/projects.json`, `.orso/github.json`, `.orso/sessions.json`, and the prefs `setup-dismissed`, `assistant-order.json`, `rail-order.json`, `keybindings.json`, `tours-seen.json`, `features.json`), when the Go daemon starts on them, then it lists the same projects, the same GitHub user and the same chat sessions, keeps the same assistant and project-rail order, and does not show setup again.

### F3: A CLI user installs and runs `orso`
`User runs install.sh or brew install → gets the Go orso → orso serve works`

- F3.1: Given a published release, then for each `t` in `aarch64-apple-darwin`, `x86_64-apple-darwin`, `x86_64-unknown-linux-gnu`, `aarch64-unknown-linux-gnu` its assets include `orso-v<ver>-<t>.tar.gz`, `orso-<t>.tar.gz` and a `.sha256` for each, holding the Go `orso` binary.
- F3.2: Given `scripts/install.sh` run on Linux x86_64 for a release, when it finishes, then `orso --version` prints that release's version.
- F3.3: Given the release workflow ran, then `Formula/orso.rb` in Blaise1030/homebrew-tap points at those tarballs and their checksums.
- F3.4: Given the release e2e job, then it runs the full Playwright suite against the Linux x86_64 Go binary from F3.1 and passes.

### F4: A developer works on orso
`Developer runs just dev / just build / just test / just test-affected --e2e → everything runs on Go`

- F4.1: Given a checkout, when `just dev`, `just build`, `just test` and `just test-affected --e2e` run, then none calls cargo, and each succeeds.
- F4.2: Given a change under `wails/<module>/`, when `just test-affected --e2e` runs, then it runs `go test ./...` in `wails/` (Go's test cache skips unchanged packages) and the e2e specs of every module that `go list -deps` shows depends on the changed package. No Go source parser is written.
- F4.3: Given the e2e fixtures, when `ORSO_BIN` is unset, then they start the Go binary that `just build` writes.
- F4.4: Given `ci.yml` run by hand, then it runs `go vet ./...`, `gofmt -l .` (empty output) and `go test ./...` in `wails/`, and no cargo step.
- F4.5: Given the release checklist (`docs/conventions/ai-sdlc.md` § Release), then its dependency audit is `govulncheck ./...` in `wails/`, replacing both `cargo audit` lines.
- F4.6: Given the repo, then `src/`, `tests/`, `build.rs`, `Cargo.toml`, `Cargo.lock` and `src-tauri/` do not exist, and `git grep -n -e cargo -e 'src/[a-z_/]*\.rs' -- ':!wails' ':!CHANGELOG.md' ':!docs/specs' ':!docs/plans' ':!docs/retros' ':!docs/perf'` prints nothing.
- F4.7: Given `docs/conventions/testing.md`, then its route-contract rule and table point at Go tests (`wails/server/routes_test.go` and each module's `*_test.go`), not at `tests/*.rs`.

### F5: The architecture rules hold in Go
`Developer adds an import or a git call that breaks a rule → go test ./... fails and names the file`

One test file, `wails/architecture_test.go`, parses every non-test `.go` file in `wails/` with `go/parser`. Ported from `tests/architecture.rs`:

- F5.1 (ported: domain has no outward dependencies): Given a non-test file under `wails/platform/` (including subpackages such as `platform/gittest`) that imports an orso package outside `wails/platform/`, then the test fails naming the file.
- F5.2 (ported: one composition root): Given a module that imports a composer (`server`, `cmd/orso`, the root package), then the test fails naming the file. Given a non-test file outside the composers that calls another package's `Register` function (`<pkg>.Register(…)` with `<pkg>` an imported orso package), then the test fails naming the file. A module calling its own `Register` or methods named `Register` (as `wails/changes/http.go:56` does) is allowed.
- F5.3 (ported: only `git.rs` starts git): Given a non-test file outside `wails/platform/` that calls `exec.Command`, `exec.CommandContext`, `os.StartProcess` or `syscall.Exec` with a program argument that is the string literal `"git"` or a direct call to `platform.GitProgram()`, then the test fails naming the file. (The git shim's `syscall.Exec` at `wails/gitshim/gitshim.go:254` runs a path it resolved from `ORSO_REAL_GIT`; it matches neither form, so it needs no exception.)
- F5.4 (new rule): Given a non-test file outside `wails/platform/` with a `platform.Error` composite literal (`platform.Error{…}` or `&platform.Error{…}`) whose `Code` field is set, then the test fails naming the file. Error values are made with `platform`'s constructors (`AgentErr`, `newErr`'s exported wrappers, or a new one added to `platform/error.go`); the 15 such literals outside `platform` today are replaced.
- F5.5: Given today's `wails/`, after the F5.4 replacements, then the test passes with no exemptions.

### F6: No behaviour is lost with `tests/`
`Before tests/ is deleted, every behaviour it checks is covered in Go or ported`

- F6.1: Given each test in `tests/*.rs`, then `docs/plans/2026-12-15-remove-rust-test-audit.md` (written by the audit slice, before the delete) has one row: `| tests/<file>.rs::<test> | covered by <Go test or e2e spec> | ported to <new Go test> |`.
- F6.2: Given a row marked ported, then that Go test was seen failing with the behaviour broken before it passed.
- F6.3: Given the audit, then no row is left uncovered.
- F6.4: Given every flag and environment variable the Rust `orso serve`, `orso ctl` and `orso init` accept today (`src/main.rs`), then the audit lists the Go flag or variable that accepts it with the same meaning, checked once by running both binaries.

### F7: Security guards survive
- F7.1: Given the Go daemon, then the token auth, the Host check, the git shim allowlist, the terminal allowlist and the project path checks each have a Go test that fails when the guard is removed, named in the audit (F6.1).

## Approach

Keep `main` releasable throughout: first make Go carry everything Rust does (version, packaging, update check, architecture test, audit, tooling, CI), then switch the release to Go, then delete Rust and fix the docs.

```mermaid
flowchart LR
  V[Version from package.json<br/>F1.4] --> R[Switch release.yml, release-pr.yml,<br/>desktop-release.yml to Go<br/>F1, F3]
  P[desktopArch + update check<br/>F2] --> R
  A[Architecture test F5<br/>tests/ audit + ports F6, F7] --> D[Delete src/, tests/, Cargo,<br/>src-tauri/ F4.6]
  T[justfile, test-affected, e2e default,<br/>ci.yml F4.1–F4.4] --> D
  R --> D
  D --> G[Docs, CODEOWNERS, skills,<br/>PORT.md F4.5, F4.7]
```

Shapes this adds or changes:

```go
// (CHANGED) one version for the daemon, the CLI and agents' clientInfo; set at build time
// wails/platform/version.go
var Version = "dev" // -ldflags "-X github.com/Blaise1030/orso/wails/platform.Version=$(jq -r .version package.json)"

// (CHANGED) wails/daemon.go: also mark the Mac's hardware chip, as src-tauri does
// document.documentElement.dataset.desktopArch = "aarch64" | "x86_64"

// (NEW) wails/architecture_test.go: F5.1–F5.5
```

```sh
# (CHANGED) release.yml, per target t
CGO_ENABLED=0 GOOS=<darwin|linux> GOARCH=<arm64|amd64> \
  go build -ldflags "-X …/platform.Version=$VER" -o bin/orso ./wails/cmd/orso
# (CHANGED) desktop-release.yml:131,135 drop the "go-" prefix: orso-v<ver>-<t>.dmg, orso-<t>.dmg
# (MOVED) src-tauri/icons/icon.icns → wails/build/icon.icns, read by wails/scripts/bundle.sh
```

Rejected:
- Deleting Rust first and fixing what breaks: `main` couldn't release until every follow-up landed.
- Keeping the Rust CLI while the Mac app moves to Go: two daemons again, the problem this removes.
- Porting `ci-select.mjs`'s Rust parser to Go: `go test ./...` caches unchanged packages, and `go list -deps` gives the module graph for e2e.

## Out of scope

- Windows and Linux desktop apps (Wails can build them; not shipped).
- Notarising the Mac app.
- Restructuring Go packages; F5 only replaces the 15 error-code literals.
- Rewriting the "ported from `src/…rs`" comments inside `wails/` (F4.6 excludes `wails/`).
- Rewriting `CHANGELOG.md`, old specs, plans, retros and perf reports that mention Rust.

## Open questions

None. Decided 2026-12-15 by the user: remove all Rust; keep the CLI, built from Go, with `install.sh` and Homebrew; port all architecture rules; audit `tests/` before deleting.

Changed from the user's wording after review: "port all rules" becomes F5.1–F5.3 plus a new F5.4, each a check on direct syntax that `go/parser` can see (imports, call expressions, composite literals), not on data flow. The Rust layer rules (domain, application, infrastructure, interfaces) have no Go counterpart, and a ban on modules importing each other would contradict `docs/conventions/architecture.md` ("Feature modules may depend on Platform, and on another module's `pub` API") and today's code (7 such imports).

## Release notes

orso now runs on one engine, written in Go, for the Mac app and the `orso` command line. Your projects, settings and GitHub sign-in carry over when you update.

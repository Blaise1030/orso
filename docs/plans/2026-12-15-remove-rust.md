# Go only: remove Rust from orso: slice plan

- Status: draft
- Spec: docs/specs/2026-12-15-remove-rust.md
- Parent: none yet (created when tracked)
- Cost: $unknown (the host reports no usage) · model claude-opus-5-5 · review claude-opus-5-5 · generated 2026-12-15

Branches: `feat/remove-rust-<issue>-<short>`, based on `main` (docs/conventions/branching.md). Slice 7 stacks on slice 1 or 2 with `gh stack` if either is still open. Slice 8 waits for all the others and for one Go release (see Deployment).

```mermaid
flowchart LR
  S1[1 Version from package.json] --> S7[7 Release builds Go]
  S2[2 Go app update check] --> S7
  S3[3 Architecture test] --> S8[8 Delete Rust, fix docs]
  S4[4 tests/ audit + ports] --> S8
  S5[5 Rust data carries over] --> S8
  S6[6 Dev tooling on Go] --> S8
  S7 --> S8
```

Slices 1–6 don't depend on each other and can run in parallel (at most 3 at once).

## Slice 1: Every orso build reports the release's version

- Tracker: —
- Depends on: none
- Flow: release bumps `package.json` → the Mac app, `orso --version` and agents' `clientInfo` all report it
- Acceptance criteria:
  - F1.4: Given release `v<ver>`, then the Mac app's `GET /api/health`, the CLI's `orso --version` and the `clientInfo.version` sent to agents all report `<ver>`. The version comes from `package.json` (which `release-pr.yml` already bumps) through one `-ldflags -X` value; no Go file holds a version number.
- End-to-end test: `wails/cmd/orso/version_e2e_test.go`: build `./cmd/orso` with `-ldflags "-X …/platform.Version=9.9.9"`; run `orso --version` → `9.9.9`; start `orso serve`, `GET /api/health` → `version: 9.9.9`; start a chat with the test agent stub and read the `initialize` request → `clientInfo.version: 9.9.9`.
- Unit tests: F1.4: a test that greps `wails/` for a semver literal outside tests and `platform.Version`'s `"dev"` default fails if one appears.
- Touches: `wails/platform/version.go` (new), `wails/main.go:37`, `wails/cmd/orso/config.go:23`, `wails/assistant/agents.go:201`, `wails/chat/acp.go:23`, `wails/scripts/bundle.sh`, `justfile` (Go build recipe passes the flag), `desktop-release.yml` Go build step.
- Builds: `platform.Version`
- Owner: Platform · Shared seams: `wails/platform/`
- Not in this slice: switching `release.yml` to Go (slice 7).

## Slice 2: The Go Mac app finds updates for its chip

- Tracker: —
- Depends on: none
- Flow: a user on the Go Mac app opens orso → the update check links the new release's DMG for their Mac's chip
- Acceptance criteria:
  - F2.1: Given the Go Mac app, when a page loads, then `document.documentElement.dataset.desktopArch` is `aarch64` on an Apple silicon Mac and `x86_64` on an Intel Mac, judged by the hardware (an Intel build under Rosetta still reports `aarch64`), as `src-tauri/src/main.rs` does today.
  - F2.2: Given a newer release exists, when the update check runs in the Go Mac app, then it links that release's `orso-<target>.dmg` for the Mac's chip.
- End-to-end test: `e2e/specs/settings/desktop-update-go.spec.ts`: load the web app with the script the Go Mac app injects (taken from `wails/`, not hand-written in the spec) and a stubbed releases feed with a newer version → the update prompt links `orso-aarch64-apple-darwin.dmg`.
- Unit tests: F2.1: a Go test of the injected script for each hardware answer (arm64 native, arm64 under Rosetta, x86_64), with the hardware probe faked. F2.2: a `desktopUpdateCheck.test.ts` case for each `desktopArch` value.
- Touches: `wails/daemon.go` (or wherever the Mac app sets up its page), `web/src/app/desktopUpdateCheck.ts` only if a gap shows.
- Builds: the `desktopArch` script in the Go Mac app
- Owner: Platform · Shared seams: none
- Not in this slice: renaming the DMG assets (slice 7).

## Slice 3: Go enforces the architecture rules

- Tracker: —
- Depends on: none
- Flow: a developer adds an import or git call that breaks a rule → `go test ./...` fails and names the file
- Acceptance criteria:
  - F5.1 (ported: domain has no outward dependencies): Given a non-test file under `wails/platform/` (including subpackages such as `platform/gittest`) that imports an orso package outside `wails/platform/`, then the test fails naming the file.
  - F5.2 (ported: one composition root): Given a module that imports a composer (`server`, `cmd/orso`, the root package), then the test fails naming the file. Given a non-test file outside the composers that calls another package's `Register` function (`<pkg>.Register(…)` with `<pkg>` an imported orso package), then the test fails naming the file. A module calling its own `Register` or methods named `Register` (as `wails/changes/http.go:56` does) is allowed.
  - F5.3 (ported: only `git.rs` starts git): Given a non-test file outside `wails/platform/` that calls `exec.Command`, `exec.CommandContext`, `os.StartProcess` or `syscall.Exec` with a program argument that is the string literal `"git"` or a direct call to `platform.GitProgram()`, then the test fails naming the file. (The git shim's `syscall.Exec` at `wails/gitshim/gitshim.go:254` runs a path it resolved from `ORSO_REAL_GIT`; it matches neither form, so it needs no exception.)
  - F5.4 (new rule): Given a non-test file outside `wails/platform/` with a `platform.Error` composite literal (`platform.Error{…}` or `&platform.Error{…}`) whose `Code` field is set, then the test fails naming the file. Error values are made with `platform`'s constructors (`AgentErr`, `newErr`'s exported wrappers, or a new one added to `platform/error.go`); the 15 such literals outside `platform` today are replaced.
  - F5.5: Given today's `wails/`, after the F5.4 replacements, then the test passes with no exemptions.
- End-to-end test: `wails/architecture_test.go` run as part of `go test ./...` over the real tree (F5.5).
- Unit tests: F5.1–F5.4: one case each over a small fake tree in `wails/testdata/architecture/<rule>/` that breaks the rule (and, for F5.2, one that calls its own `Register` and must pass).
- Touches: `wails/architecture_test.go`, `wails/testdata/architecture/`, `wails/platform/error.go`, the files holding the 15 literals.
- Builds: `wails/architecture_test.go`
- Owner: Platform · Shared seams: `wails/platform/error.go`
- Not in this slice: deleting `tests/architecture.rs` (slice 8).

## Slice 4: Every Rust test's behaviour is covered in Go

- Tracker: —
- Depends on: none
- Flow: a reviewer opens the audit → every test in `tests/` maps to a Go test or e2e spec, and the gaps are ported
- Acceptance criteria:
  - F6.1: Given each test in `tests/*.rs`, then `docs/plans/2026-12-15-remove-rust-test-audit.md` (written by the audit slice, before the delete) has one row: `| tests/<file>.rs::<test> | covered by <Go test or e2e spec> | ported to <new Go test> |`.
  - F6.2: Given a row marked ported, then that Go test was seen failing with the behaviour broken before it passed.
  - F6.3: Given the audit, then no row is left uncovered.
  - F6.4: Given every flag and environment variable the Rust `orso serve`, `orso ctl` and `orso init` accept today (`src/main.rs`), then the audit lists the Go flag or variable that accepts it with the same meaning, checked once by running both binaries.
  - F7.1: Given the Go daemon, then the token auth, the Host check, the git shim allowlist, the terminal allowlist and the project path checks each have a Go test that fails when the guard is removed, named in the audit (F6.1).
- End-to-end test: a script that lists every `#[test]`/`#[tokio::test]` in `tests/` (651 today) and fails if any is missing from the audit table or has an empty "covered by" or "ported to" cell; run in the PR.
- Unit tests: F6.2 and F7.1: each new Go test, with its red run saved in the PR (behaviour broken, then passing). F6.4: the flag table, with the commands run on both binaries pasted in the PR.
- Touches: `docs/plans/2026-12-15-remove-rust-test-audit.md`, new `*_test.go` across `wails/` modules.
- Builds: the audit
- Owner: Platform · Shared seams: every module's tests (each team's owner may want to look at its rows)
- Not in this slice: deleting `tests/` (slice 8). If the gaps are many, the PR stays one slice but lists ported tests by module so each can be reviewed alone.

## Slice 5: Data written by the Rust daemon works in Go

- Tracker: —
- Depends on: none
- Flow: an existing user updates → the Go daemon shows the same projects, GitHub user, chats and order, with no setup
- Acceptance criteria:
  - F2.3: Given a projects folder and `~/Library/Application Support/orso/` written by the Rust daemon (`.orso/projects.json`, `.orso/github.json`, `.orso/sessions.json`, and the prefs `setup-dismissed`, `assistant-order.json`, `rail-order.json`, `keybindings.json`, `tours-seen.json`, `features.json`), when the Go daemon starts on them, then it lists the same projects, the same GitHub user and the same chat sessions, keeps the same assistant and project-rail order, and does not show setup again.
- End-to-end test: `e2e/specs/projects/rust-data-carries-over.spec.ts`: start the Go daemon on `e2e/fixtures/rust-written/` (captured once from a real Rust daemon run, with a fake token pointing at the e2e GitHub stub) → the projects grid, the GitHub account, a chat's history and the rail order match; no setup wizard.
- Unit tests: F2.3: a Go test in `wails/server/` that reads each fixture file and checks the decoded values.
- Touches: `e2e/fixtures/rust-written/`, the spec, Go readers only if a field fails to load.
- Builds: the Rust-written fixture
- Owner: Sites & onboarding · Shared seams: none
- Not in this slice: anything else in the update flow (slice 2).

## Slice 6: Developers build and test with Go only

- Tracker: —
- Depends on: none
- Flow: a developer runs `just dev` / `build` / `test` / `test-affected --e2e` → Go builds and tests run, e2e uses the Go binary
- Acceptance criteria:
  - F4.1: Given a checkout, when `just dev`, `just build`, `just test` and `just test-affected --e2e` run, then none calls cargo, and each succeeds.
  - F4.2: Given a change under `wails/<module>/`, when `just test-affected --e2e` runs, then it runs `go test ./...` in `wails/` (Go's test cache skips unchanged packages) and the e2e specs of every module that `go list -deps` shows depends on the changed package. No Go source parser is written.
  - F4.3: Given the e2e fixtures, when `ORSO_BIN` is unset, then they start the Go binary that `just build` writes.
  - F4.4: Given `ci.yml` run by hand, then it runs `go vet ./...`, `gofmt -l .` (empty output) and `go test ./...` in `wails/`, and no cargo step.
- End-to-end test: on the slice branch with a one-line change in `wails/github/`, run `just test-affected --e2e` with a `cargo` that exits 1 first on `PATH` → it passes and runs the `settings/onboarding-github-sign-in` spec.
- Unit tests: F4.2: `ci-select.test.mjs` cases for a `wails/` change (mapping from a faked `go list -deps` output). F4.3: `e2e/fixtures/daemon.test.ts`. F4.1 and F4.4: the `cargo` trap above, plus a run of `ci.yml` by hand on the branch.
- Touches: `justfile`, `.github/scripts/ci-select.mjs`, `test-affected.mjs`, `e2e/fixtures/daemon.ts`, `.github/workflows/ci.yml`, `.claude/skills/qa-onboarding-sandbox/scripts/sandbox.sh`, `site/scripts/orso-yml-reference.test.mjs`.
- Builds: the Go test-affected path
- Owner: Platform · Shared seams: `.github/`
- Not in this slice: deleting the Rust recipes' sources (slice 8).

## Slice 7: Releases ship the Go app and CLI

- Tracker: —
- Depends on: 1, 2
- Flow: release PR merges → the release has Go DMGs and tarballs under today's names, install.sh and Homebrew get the Go CLI
- Acceptance criteria:
  - F1.1: Given a published release, then its assets include `orso-v<ver>-aarch64-apple-darwin.dmg`, `orso-v<ver>-x86_64-apple-darwin.dmg`, `orso-aarch64-apple-darwin.dmg` and `orso-x86_64-apple-darwin.dmg`, each built from `wails/`, and no `orso-go-*` asset.
  - F1.2: Given the site, when its download button renders, then it links `orso-<target>.dmg` for the visitor's chip (same names as today, now the Go app).
  - F1.3: Given the release DMG, when mounted, then the app's bundle id is `io.github.blaise1030.orso` and its name is `orso`.
  - F3.1: Given a published release, then for each `t` in `aarch64-apple-darwin`, `x86_64-apple-darwin`, `x86_64-unknown-linux-gnu`, `aarch64-unknown-linux-gnu` its assets include `orso-v<ver>-<t>.tar.gz`, `orso-<t>.tar.gz` and a `.sha256` for each, holding the Go `orso` binary.
  - F3.2: Given `scripts/install.sh` run on Linux x86_64 for a release, when it finishes, then `orso --version` prints that release's version.
  - F3.3: Given the release workflow ran, then `Formula/orso.rb` in Blaise1030/homebrew-tap points at those tarballs and their checksums.
  - F3.4: Given the release job's e2e, then it runs the full Playwright suite against the Linux x86_64 Go binary from F3.1 and passes.
- End-to-end test: there is no release dry run (`release.yml` publishes when dispatched). Locally: run the workflow's build commands for all 4 targets and the DMG bundling into `dist/`, then a script checks the asset names (F1.1, F3.1), mounts the DMG and reads `Info.plist` (F1.3), runs the Linux tarball's `orso --version` in `docker run ubuntu` (F3.2, with install.sh pointed at the local files), and runs `.github/scripts/homebrew-formula.sh` on `dist/` (F3.3). The full e2e suite runs locally against the Linux binary in Docker (F3.4). The real release re-checks all of these (Deployment).
- Unit tests: F1.2: the site's download-link test for both chips. The other criteria are checked by the script above; its output goes in the PR.
- Touches: `.github/workflows/{release,release-pr,desktop-release}.yml`, `scripts/install.sh`, `.github/scripts/homebrew-formula.sh`, `wails/scripts/bundle.sh`, `src-tauri/icons/icon.icns` → `wails/build/icon.icns`.
- Builds: the Go release jobs
- Owner: Platform · Shared seams: `.github/`
- Not in this slice: removing the Rust build jobs' sources (slice 8). The Tauri jobs are removed here, so the next release is Go only.

## Slice 8: Rust is gone and the docs describe Go

- Tracker: —
- Depends on: 3, 4, 5, 6, 7, and one published Go release (Deployment step 2)
- Flow: a developer reads the repo → no Rust code, and every doc and rule points at Go
- Acceptance criteria:
  - F4.5: Given the release checklist (`docs/conventions/ai-sdlc.md` § Release), then its dependency audit is `govulncheck ./...` in `wails/`, replacing both `cargo audit` lines.
  - F4.6: Given the repo, then `src/`, `tests/`, `build.rs`, `Cargo.toml`, `Cargo.lock` and `src-tauri/` do not exist, and `git grep -n -e cargo -e 'src/[a-z_/]*\.rs' -- ':!wails' ':!CHANGELOG.md' ':!docs/specs' ':!docs/plans' ':!docs/retros' ':!docs/perf'` prints nothing.
  - F4.7: Given `docs/conventions/testing.md`, then its route-contract rule and table point at Go tests (`wails/server/routes_test.go` and each module's `*_test.go`), not at `tests/*.rs`.
- End-to-end test: `just test` and `just e2e` on the slice branch, both green; the F4.6 `git grep` added to `ci.yml` as a step and run by hand.
- Unit tests: F4.5 and F4.7: the doc lines, checked by the F4.6 grep and read in review. F4.6: the grep step.
- Touches: deletes `src/`, `tests/`, `build.rs`, `Cargo.toml`, `Cargo.lock`, `src-tauri/`, the porting skill, `.github/scripts/desktop-latest-json.sh`, the 17 `wails/*/PORT.md`; edits the docs listed in the spec's Areas, `.github/CODEOWNERS`, `docs/conventions/ownership.md`.
- Builds: nothing new
- Owner: Platform · Shared seams: `.github/CODEOWNERS`, every `AGENTS.md`/`CLAUDE.md`
- Not in this slice: rewriting `CHANGELOG.md`, old specs, plans, retros or the "ported from" comments in `wails/` (spec, Out of scope).

## Criteria coverage

| Criteria | Slice |
|---|---|
| F1.4 | 1 |
| F2.1, F2.2 | 2 |
| F5.1–F5.5 | 3 |
| F6.1–F6.4, F7.1 | 4 |
| F2.3 | 5 |
| F4.1–F4.4 | 6 |
| F1.1–F1.3, F3.1–F3.4 | 7 |
| F4.5–F4.7 | 8 |

Every spec criterion is in exactly one slice.

## Deployment

- Tracker: — · Blocked by: every slice item · Deployed by: a human, ticking each step at release

1. [ ] Merge slices 1–7 (orso; slices 1–7). Slice 8 stays open: Rust is the fallback until a Go release is proven.
2. [ ] Merge the `chore(release): vX.Y.Z` PR so `release.yml` publishes the first Go-only release (orso; slice 7). Before it: the release checklist in `docs/conventions/ai-sdlc.md` § Release, with `govulncheck ./...` in `wails/` added by hand (slice 8 writes it into the doc). Check `HOMEBREW_TAP_DEPLOY_KEY` is set, or the tap update is skipped with only a warning.
3. [ ] Check the release: the 4 DMGs and 8 tarballs with `.sha256` and no `orso-go-*` (F1.1, F3.1); the release e2e job is green (F3.4); `Formula/orso.rb` in homebrew-tap has the new version (F3.3); on a Linux box `curl -fsSL …/install.sh | sh` then `orso --version` (F3.2); on a Mac with the previous Tauri release installed, the update prompt links the new DMG and, after installing, projects and the GitHub sign-in are still there (F2.2, F2.3).
4. [ ] If step 3 fails: delete the release's Go assets, revert slice 7 on `main`, and cut a patch release from the Rust jobs. Slice 8 is not merged, so this needs only one revert.
5. [ ] Merge slice 8 (orso; slice 8) — after step 3, because deleting Rust removes the fallback in step 4.

<!-- repo-conventions v2 -->
# Verification

**CI is the gate.** Run the fast checks below on your own machine, push, and open the PR as a draft. `.github/workflows/ci.yml` runs on every push to a PR and picks the tests the change can break ([testing.md](testing.md#which-tests-are-picked)). A PR merges only when its **CI passed** check is green.

**The loop.**

```bash
gh pr checks --watch --required   # blocks until CI finishes; no polling loop
gh run view <run-id> --log-failed # on failure: read, fix, commit, push
```

Fix the cause, not the test. If a failure looks flaky, rerun only the failed jobs once (`gh run rerun <run-id> --failed`); if it fails again, treat it as real.

**After the merge**, `ci.yml` runs every test on `main`, and `ci-macos.yml` runs the Go suite and the Mac app's code on a Mac when `wails/` changed. If either is red, fix or revert before anything else merges. The Mac run isn't a required check because macOS runners can queue for half an hour; it also runs on PRs that touch Mac-only code (`wails/*.go`, `*_darwin.go`), and those wait for it before merging.

To run every test on a branch before merging: `gh workflow run ci.yml --ref <branch>`.

**Locally, run only what is fast.** Format, vet and the narrow tests for what you touched, plus the e2e spec you added or changed. Don't run `just test`, `just e2e` or a full `just test-affected --e2e` before every push: CI runs them, and parallel agents running them at once slow the whole machine down.

**E2E runs the Go daemon.** The Playwright fixtures start `target/go/orso`, and `just build` and `just test-affected --e2e` build it first (`pnpm -C web build`, `go generate ./static`, then `go build ./cmd/orso` in `wails/`). Go builds are incremental: seconds after a small edit. To run a spec on your own, run `just build`, then `pnpm -C e2e e2e specs/<module>/<file>.spec.ts`. To run any spec against another build, set `ORSO_BIN`.

| Check | Where | Command | Must pass |
|---|---|---|---|
| Format (Go daemon) | local | `gofmt -l .` in `wails/` prints nothing | yes when `wails/` changed |
| Vet (Go daemon) | local | `go vet ./...` in `wails/` | yes when `wails/` changed |
| Tests for what you touched | local | `go test ./<module>/` in `wails/`, `pnpm -C web exec vitest related --run <file>` | yes |
| E2E spec you added or changed | local | `just build`, then `pnpm -C e2e e2e specs/<module>/<file>.spec.ts` | yes when you touched a spec |
| Workflow or selector change | local | `node --test .github/scripts/ci-select.test.mjs .github/scripts/test-affected.test.mjs` | yes when `.github/scripts/ci-select*` changed |
| The tests the change can break: Go, web, packages, template, plugins API, e2e | CI | runs on every push to the PR | yes: `CI passed` is green |
| E2E, whole suite | CI | runs on every push to `main`, and in `release.yml` on the binary that ships | yes at release ([ai-sdlc.md](ai-sdlc.md#release)) |

- `just test-affected` (with or without `--e2e`) still works for a local preview of what CI will pick ([testing.md](testing.md#which-tests-are-picked)); it is optional, not the gate.
- **E2E is part of the gate**, through CI. When you add or change a spec, run it alone first (`-g "<test name>"` narrows it further). Never weaken an assertion to get a pass ([e2e/AGENTS.md](../../e2e/AGENTS.md)).
- Wait on CI with `gh run watch`, and run local tests in the foreground with a long enough timeout. Don't poll with `sleep` loops: the wait is the same, and the polling adds more.
- If you do run a full local suite, don't run several at once across worktrees. Playwright runs queue on a machine-wide lock ([e2e/README.md](../../e2e/README.md#one-run-at-a-time-per-machine)), but daemon builds don't.
- After structural changes: `go test .` in `wails/` (`architecture_test.go`) and `pnpm -C web test src/architecture.test.ts`.
- Needs before running: `pnpm -C web install --frozen-lockfile`, and the matching `npm --prefix … ci` only for packages whose tests you run (`just test` does these).

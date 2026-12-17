<!-- repo-conventions v2 -->
# Verification

**CI is the gate.** Run the fast checks below on your own machine, push the branch, then run `.github/workflows/ci.yml` on it and fix every failure until the run is green. A PR isn't ready for review until the latest commit has a green CI run, and the PR's **How it was tested** section links that run and lists the local commands you ran. The methodology is the same as before (test-first, never weaken an assertion); only where the full suite runs has changed.

**The loop.** CI runs every job and every test, e2e included, on a clean machine:

```bash
git push -u origin HEAD
gh workflow run ci.yml --ref "$(git branch --show-current)"
sleep 5   # the run takes a moment to appear
id=$(gh run list -w ci.yml -b "$(git branch --show-current)" -L 1 --json databaseId --jq '.[0].databaseId')
gh run watch "$id" --exit-status   # blocks until the run finishes; no polling loop
gh run view "$id" --log-failed     # on failure: read, fix, commit, push, run again
```

Fix the cause, not the test. If a failure looks flaky, rerun only the failed jobs once (`gh run rerun "$id" --failed`); if it fails again, treat it as real. Don't mark the PR ready for review while the latest commit's run is red, cancelled or missing.

**Show the result on the PR.** A run started with `gh workflow run` doesn't appear in the PR's checks, so a PR can look green while CI is still running or never ran. When the run finishes, post its result on the commit it tested:

```bash
sha=$(gh run view "$id" --json headSha --jq .headSha)
state=$(gh run view "$id" --json conclusion --jq 'if .conclusion == "success" then "success" else "failure" end')
gh api "repos/{owner}/{repo}/statuses/$sha" -f state="$state" -f context=ci.yml -f target_url="$(gh run view "$id" --json url --jq .url)"
```

**Locally, run only what is fast.** Format, vet and the narrow tests for what you touched, plus the e2e spec you added or changed. Don't run `just test`, `just e2e` or a full `just test-affected --e2e` before every push: CI runs them, and parallel agents running them at once slow the whole machine down.

**E2E runs the Go daemon.** The Playwright fixtures start `target/go/orso`, and `just build` and `just test-affected --e2e` build it first (`pnpm -C web build`, `go generate ./static`, then `go build ./cmd/orso` in `wails/`). Go builds are incremental: seconds after a small edit. To run a spec on your own, run `just build`, then `pnpm -C e2e e2e specs/<module>/<file>.spec.ts`. To run any spec against another build, set `ORSO_BIN`.

| Check | Where | Command | Must pass |
|---|---|---|---|
| Format (Go daemon) | local | `gofmt -l .` in `wails/` prints nothing | yes when `wails/` changed |
| Vet (Go daemon) | local | `go vet ./...` in `wails/` | yes when `wails/` changed |
| Tests for what you touched | local | `go test ./<module>/` in `wails/`, `pnpm -C web exec vitest related --run <file>` | yes |
| E2E spec you added or changed | local | `just build`, then `pnpm -C e2e e2e specs/<module>/<file>.spec.ts` | yes when you touched a spec |
| Workflow or selector change | local | `node --test .github/scripts/ci-select.test.mjs .github/scripts/test-affected.test.mjs` | yes when `.github/scripts/ci-select*` changed |
| Everything: Go, web, packages, template, plugins API, e2e | CI | `gh workflow run ci.yml --ref <branch>` | yes: green on the latest commit before review |
| E2E, whole suite | local or CI | `just e2e` | yes at release ([ai-sdlc.md](ai-sdlc.md#release)) |

- `just test-affected` (with or without `--e2e`) still works for a local preview of what CI will pick ([testing.md](testing.md#which-tests-are-picked)); it is optional, not the gate.
- **E2E is part of the gate**, through CI. When you add or change a spec, run it alone first (`-g "<test name>"` narrows it further). Never weaken an assertion to get a pass ([e2e/AGENTS.md](../../e2e/AGENTS.md)).
- Wait on CI with `gh run watch`, and run local tests in the foreground with a long enough timeout. Don't poll with `sleep` loops: the wait is the same, and the polling adds more.
- If you do run a full local suite, don't run several at once across worktrees. Playwright runs queue on a machine-wide lock ([e2e/README.md](../../e2e/README.md#one-run-at-a-time-per-machine)), but daemon builds don't.
- After structural changes: `go test .` in `wails/` (`architecture_test.go`) and `pnpm -C web test src/architecture.test.ts`.
- Needs before running: `pnpm -C web install --frozen-lockfile`, and the matching `npm --prefix … ci` only for packages whose tests you run (`just test` does these).

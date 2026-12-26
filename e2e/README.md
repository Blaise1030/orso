# Playwright e2e

End-to-end tests run against a real `orso serve` process, the built web UI, a local bare
git remote, and a stubbed GitHub API.

## Run

The specs run against the Go daemon, `target/go/orso`, that `just build` writes. It embeds `web/dist`,
so build the web app first. `ORSO_BIN=<path>` (from the repo root, or absolute) runs another build.

```bash
just test-affected --e2e                                # the PR gate: builds the Go daemon, runs the affected specs
just build && pnpm -C e2e e2e specs/<module>/<file>.spec.ts   # one spec
just e2e                                                # the whole suite (at release)
```

### One run at a time per machine

A run first takes a machine-wide lock (`/tmp/orso-e2e.lock`, see `fixtures/e2eLock.ts`), so
agents in parallel worktrees don't run orso's suite together and overload the machine into timing
failures. A second run prints
`e2e lock: waiting for another e2e run on this machine (pid …)` and starts when the first
finishes. A lock left by a killed run, or held for over 3 hours, is taken over.
`ORSO_E2E_LOCK=off` skips the lock; `ORSO_E2E_LOCK=<path>` moves it.

Two things to know: Playwright's UI mode (and the VS Code extension) holds the lock until you
close it, so close it or set `ORSO_E2E_LOCK=off` there. And a second run waiting in the **same**
`e2e/` folder has already cleared `test-results/`, so the running one loses its traces; wait for
it instead. The landing captures (`e2e/landing/`) and help screenshots (`e2e/help/`, `just help-shots`) have their own configs and don't take the lock.

## Fixtures

| File | Role |
|------|------|
| `fixtures/githubStub.ts` | HTTP stub for device flow, `/user`, `/user/repos`, pulls / PR status, GraphQL `markPullRequestReadyForReview`, labelled review PRs (`addReviewPr`), repo permissions, review POSTs (`reviewPosts()`) |
| `fixtures/bareRemote.ts` | Seeds `acme/site.git` with a `main` branch |
| `fixtures/daemon.ts` | Starts stub + bare remote + `orso serve` (`target/go/orso`, or `ORSO_BIN`) (+ fake ACP agent), clones via API; `pushPullHead` pushes a teammate's commit to `refs/pull/<n>/head` |
| `fixtures/orso.ts` | Playwright fixture wiring cleanup |
| `fixtures/e2eLock.ts` | Machine-wide lock taken in `globalSetup.ts`: one e2e run per machine at a time |

Fixture helpers create temp dirs under the OS temp directory and remove them in `stop()`.

## Selectors

Prefer stable `data-testid` attributes (`files-panel`, `preview-panel`, `project-grid`,
`project-${id}`, …). Avoid CSS classes or DOM structure.

The default workspace tab is Preview (`/p/:id/preview`); smoke (and later specs) click the
**Code** tab before asserting `files-panel`.

## Unit tests

Vitest covers stub and bare-remote helpers:

```bash
pnpm -C e2e test
```

# Retro: `orso ctl screenshot` (v0.1.33)

- Date: 2026-12-17
- Spec: docs/specs/2026-12-08-ctl-screenshot.md · Plan: docs/plans/2026-12-08-ctl-screenshot.md · Issues: #244, #245–#249 · PRs: #253, #398, #405, #401, #400, follow-ups #409, #408, release #407

## Numbers

| Phase | Runs | Human interventions | Review passes | Cost | Notes |
|---|---|---|---|---|---|
| Spec | 1 | 1 (gate) | 1 | unknown | 2026-12-08 |
| Plan | 1 | 1 (gate) | 1 | unknown | approved 2026-12-08; built 9 days later, after the Rust→Go port |
| Build/Review | 4 slices (+ slice 1 earlier) | 5: ask for parallel, chain, merge, CI-gate rule change, merge #401 | 1 per slice, no Blockers on any PR | unknown | ~1 day wall clock; most of it waiting on the local gate, then on CI |
| Release | 1 | 1 (deploy confirmation) | security review: 0 findings | unknown | follow-up #409 found by the docs drift check |

## What went wrong

| # | Phase | What happened | Root cause |
|---|---|---|---|
| 1 | Build | #400's agent guide said the shot "shows only the home page", so agents wouldn't use `--path`/`--device` | #248 (guide) ran in parallel with #245 (flags), off a main without the flags. The plan said slices 2–5 depend only on slice 1, but slice 5 *describes* slice 2's behaviour |
| 2 | Build | Every slice named Rust files (`src/ctl.rs`, …) deleted by #386 | Plan approved 2026-12-08, built after the port; nothing checks a plan's `Touches:` paths before dispatch |
| 3 | Build | Three agents each ran the full local gate: load ~150, then a reboot lost agents and `/tmp` evidence | Local full gate was the rule; fixed mid-run by #399 (CI is the gate) |
| 4 | Build | All PRs red in CI on `web/src/demo` tests for ~1 h | main itself was red (site/ not installed in CI); fixed by #399. No CI on main to show it |
| 5 | Release | Owner saw green ticks on #408/#409 and read them as done | `ci.yml` runs are started by hand (`workflow_dispatch`), so they never appear as PR checks |
| 6 | Build/Release | The macOS Go job was cancelled after 15 min with no runner, three times | Few macOS runners; cause of the 15-min cutoff not found (no `timeout-minutes` in ci.yml) |
| 7 | Build | `gh stack add` refused because the lower layer's branch was checked out in another worktree | Each slice gets its own worktree; gh stack expects the stack in one |
| 8 | Build | Agents read spec and plan with `git show origin/feat/ctl-screenshot:…` | The spec/plan PR (#250) was never merged; it stayed a draft for 9 days |

## Proposed fixes

| # | Fix | File | Approved? |
|---|---|---|---|
| 1 | A slice that documents or describes another slice's behaviour (guide, help, landing) depends on that slice; never run them in parallel | shipit `plan.md` (dependency rule) | yes, Blaise1030/shipit#158 |
| 2 | Before dispatch, check every slice's `Touches:` path exists on the base; if not, update the plan (paths only) and say so | shipit `SKILL.md` § Dispatch step 1 | yes, Blaise1030/shipit#158 |
| 3 | After a green `ci.yml` run, post it as a commit status on the PR head (`gh api repos/{owner}/{repo}/statuses/<sha> -f state=success -f context=ci.yml -f target_url=<run>`), so the PR shows it | docs/conventions/verification.md § The loop | yes, this PR |
| 4 | Run Go tests on `ubuntu-latest`; keep macOS only for the darwin build. Or find the 15-min cutoff first | .github/workflows/ci.yml | not yet |
| 5 | Stacked slices share one worktree, or create the upper layer with `gh stack` from the lower layer's worktree | docs/conventions/branching.md § Stacked PRs | not yet |
| 6 | Merge the spec/plan PR when the plan is approved, so slices read them from main | docs/conventions/ai-sdlc.md | yes, this PR |
| 7 | Keep buildit red-run evidence in the worktree (git-ignored), not `/tmp` | buildit `build.md` | not yet |

## Keep doing

- CI as the gate (#399): it took the load off the machine and made parallel slices practical.
- Stacking only the slices that share files (#245 → #246) and running the rest in parallel.
- The release docs drift check: it caught fix 1's bug before users did.
- Fresh-eyes test review before the PR: it caught a test that couldn't fail in #400 and #401.

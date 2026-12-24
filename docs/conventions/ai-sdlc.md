# AI SDLC

How a feature goes from idea to release when agents do the work. Agents build locally, run the fast checks in [verification.md](verification.md) on their machine, and CI gates every PR into `main`. 🧑 marks a gate, where the agent stops and waits for a human.

The flow is: spec, plan, then one PR per slice built and reviewed in parallel, then release and retro. Each gate waits for a human.

```
SPEC🧑 → PLAN🧑 → BUILD → REVIEW ↺ 🧑merge × slices (parallel) → RELEASE🧑 → RETRO🧑
```

This doc holds **this repo's rules** for each step.

## Project rules

| Rule | Here |
|---|---|
| Tracker | GitHub Issues, `Blaise1030/orso` (`gh issue …`) |
| Labels | ready: `agent-ready` · blocked: `needs-your-input` · lane: `lane:*` |
| Specs | `docs/specs/<YYYY-MM-DD>-<slug>.md` |
| Plans | `docs/plans/<YYYY-MM-DD>-<slug>.md` |
| Spec and plan PR | One PR carries both. Merge it into `main` when the plan is approved and its slices are tracked, before any slice starts, so builders read them from `main` |
| Demos | `docs/demos/<issue>-<slug>.mp4` (not committed), embedded inline in the PR's **Evidence** with `gh pr create/edit --attach` (gh 2.105+; see [git.md](git.md)). Record with the demo helper in `e2e/landing/demokit/`: `openContext` gives a staged demo daemon plus recording, `clip()` in `capture.spec.ts` trims and encodes, and `Demo` comes from `e2e/landing/demokit/`. Run `just landing-shots` (add `ONLY=<id>`) |
| Retros and trial log | `docs/retros/<YYYY-MM-DD>-<slug>.md`, `docs/retros/trial-log.md` |
| Integration: branch names, base, building on unmerged work, PR target | [branching.md](branching.md) |
| Commit and PR format, requesting review | [git.md](git.md), `.github/pull_request_template.md`. Link the issue with `Fixes #N` |
| Required checks and known-flaky tests | [verification.md](verification.md) |
| Tests and end-to-end location | [testing.md](testing.md), `e2e/AGENTS.md`. Specs go in `e2e/specs/<module>/` |
| Area conventions | the nearest `AGENTS.md`, plus [architecture.md](architecture.md) before adding a file or module |
| Owners and shared seams | [ownership.md](ownership.md). In a PR, a shared seam is flagged as `Platform review needed: <files>` |
| Code review | root `REVIEW.md`, via `/code-review` |
| Security | `SECURITY.md`, via `security-review` |
| Release checklist | [Release](#release) below |

## Release

This runs on the `chore(release): vX.Y.Z` PR that `release-pr.yml` keeps open on `release/next`. All four checks must pass before that PR is merged. Merging it builds, tests, tags and publishes. If a job fails, nothing is published: choose **Re-run failed jobs** on the run. To undo a published release, revert on `main` and release the next patch version; never move a tag.

1. **Security.**
   - `govulncheck ./...` in `wails/` (`go install golang.org/x/vuln/cmd/govulncheck@latest`).
   - `pnpm -C web audit --prod`.
   - `npm audit --omit=dev` in every `templates/*` starter (each `Templates` entry in `wails/projects/templates.go`) and in `services/plugins-api`.
   - `gitleaks git --log-opts="<last tag>..HEAD"`.
   - `security-review` over the diff since the last tag. Follow [SECURITY.md](../../SECURITY.md).
2. **Green `main`.** The latest `ci.yml` and `ci-macos.yml` runs on `main` pass. They run every test, so nothing is re-run by hand; `release.yml` runs the whole e2e suite again on the binary that ships.
3. **Landing page.** Update the `site/` homepage sections (`site/src/components/sections/`) for the user-visible `feat` entries. If the UI they show changed, re-capture the app images with `just landing-shots`.
4. **Help docs.** Run `finding-help-docs-drift`, then edit `site/src/content/helpDocs`. Read `site/AGENTS.md` first.

Steps 3 and 4 go in one PR to `main`, titled `docs(site): landing and help for vX.Y.Z` (`deploy-site.yml` gives it a preview). It's merged before the release PR.

## Not yet built

These are still manual. Automate them only if a retro shows it's needed:

- Security audit jobs, and a release-PR check, in a workflow. Until then the release checklist runs them by hand.

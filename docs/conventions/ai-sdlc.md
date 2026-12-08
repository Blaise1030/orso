# AI SDLC

How a feature goes from idea to release when agents do the work. Agents run and verify locally, with no cloud agent and no CI gate: the agent runs the checks in [verification.md](verification.md) on its machine and records them in the PR, so no one waits on GitHub Actions. 🧑 marks a gate, where the agent stops and waits for a human.

Run it with the `/shipkit` skill from the [shipit](https://github.com/Blaise1030/shipit) plugin, which `.claude/settings.json` installs for this repo (accept the plugin prompt when you trust the folder, or run `/plugin install shipit@shipit`). The skill holds the process, one file per phase (`spec.md`, `plan.md`, `release.md`, `retro.md`), plus `init.md`, which sets up the rules below. Each slice is built and reviewed by the plugin's `/buildkit` skill (`build.md`, `review.md`), which also works on its own for a single issue. This doc holds **this repo's rules**, which the skill looks up here.

```
SPEC🧑 → PLAN🧑 → [/buildkit: BUILD → REVIEW ↺]🧑merge × slices (parallel) → RELEASE🧑 → RETRO🧑
```

- `/shipkit <idea or issue #>` runs every phase and stops at each gate.
- `/shipkit` on its own resumes from the spec, the plan and GitHub.
- `/shipkit status` reports where things stand.
- `/shipkit spec|plan|release|retro` runs one phase.
- `/buildkit #N` takes one issue to a ready PR (build, then review). It first confirms the expected outcome with you if the issue doesn't make it clear, and sends anything bigger than one PR to `/shipkit`; `/buildkit review <PR>` reviews only.
- `/shipkit init report` checks that every rule below is still stated and its links resolve.

## Project rules

| Rule | Here |
|---|---|
| Tracker | GitHub Issues, `Blaise1030/orso` (`gh issue …`) |
| Labels | ready: `agent-ready` · blocked: `needs-your-input` · lane: `lane:*` |
| Specs | `docs/specs/<YYYY-MM-DD>-<slug>.md` |
| Plans | `docs/plans/<YYYY-MM-DD>-<slug>.md` |
| Demos | `docs/demos/<issue>-<slug>.mp4` (not committed), embedded inline in the PR's **Evidence** with `gh pr create/edit --attach` (gh 2.105+; see [git.md](git.md)). Record with `demokit` on `e2e/landing/`: `openContext` gives a staged demo daemon plus recording, `clip()` in `capture.spec.ts` trims and encodes, and `Demo` comes from `e2e/landing/demokit/`. Run `just landing-shots` (add `ONLY=<id>`) |
| Retros and trial log | `docs/retros/<YYYY-MM-DD>-<slug>.md`, `docs/retros/trial-log.md` |
| Integration: branch names, base, building on unmerged work, PR target | [branching.md](branching.md) |
| Commit and PR format, requesting review | [git.md](git.md), `.github/pull_request_template.md`. Link the issue with `Fixes #N` |
| Required checks and known-flaky tests | [verification.md](verification.md) |
| Tests and end-to-end location | [testing.md](testing.md), `e2e/AGENTS.md`. Specs go in `e2e/specs/<module>/` |
| Area conventions | the nearest `AGENTS.md`, plus [architecture.md](architecture.md) before adding a file or module |
| Owners and shared seams | [ownership.md](ownership.md). In a PR, a shared seam is flagged as `Platform review needed: <files>` |
| Fresh-eyes review | `elephant-goldfish-review` (shipit plugin): reviewers with no context read the spec, the plan, each slice's tests and each PR before its gate |
| Code review | root `REVIEW.md`, via `/code-review` |
| Security | `SECURITY.md`, via `security-review` |
| Release checklist | [Release](#release) below |

## Release

This runs on the `chore(release): vX.Y.Z` PR that `release-pr.yml` keeps open on `release/next`. All four checks must pass before that PR is merged. Merging it tags and publishes.

1. **Security.**
   - `cargo audit`, plus `cargo audit --file src-tauri/Cargo.lock`.
   - `pnpm -C web audit --prod`.
   - `npm audit --omit=dev` in `packages/astro`, `templates/astro-starter` and `services/plugins-api`.
   - `gitleaks git --log-opts="<last tag>..HEAD"`.
   - `security-review` over the diff since the last tag. Follow [SECURITY.md](../../SECURITY.md).
2. **Full regression** on `release/next`: `just test` **and** `just e2e`. E2E is optional for each PR but required here.
3. **Landing page.** Update the `site/` homepage sections (`site/src/components/sections/`) for the user-visible `feat` entries. If the UI they show changed, re-capture the app images with `just landing-shots`.
4. **Help docs.** Run `finding-help-docs-drift`, then edit `site/src/content/helpDocs`. Read `site/AGENTS.md` first.

Steps 3 and 4 go in one PR to `main`, titled `docs(site): landing and help for vX.Y.Z` (`deploy-site.yml` gives it a preview). It's merged before the release PR.

## Not yet built

These are still manual. Automate them only if a retro shows it's needed:

- Security audit jobs, and a release-PR check, in a workflow. Until then the release checklist runs them by hand.
- Branch protection on `main` ([docs/branch-protection.md](../branch-protection.md)).

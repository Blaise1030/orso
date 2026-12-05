# Ship: one skill, one file per phase (proposal)

- Status: approved (2026-12-05), built
- Areas: `.claude/skills/ship/`, `docs/conventions/`

## Problem

`/ship` is split across `phases/*.md` plus four borrowed slice skills. The borrowed skills hard-code a `features/<slug>` branching model, so `/ship` has to carry "repo overrides" to undo them. Repo rules such as branch names, labels and paths are spread through the phase files.

## Shape

One skill folder, with one plain file per phase. There are no sub-skills.

```
.claude/skills/ship/
  SKILL.md      orchestrator: state, loop, gates, parallel dispatch
  SPEC.md       idea → approved spec
  PLAN.md       spec → approved slice plan → tracker items
  BUILD.md      one slice → working change, test-first
  VALIDATE.md   change → evidence (checks, demo) → draft PR
  REVIEW.md     PR → review loop until clean
  RELEASE.md    merged work → release checks → release gate
  RETRO.md      finished feature → fixes to the process
  templates/    spec.md, plan.md, retro.md, slice-prompt.md
```

The four copied slice skills and `slice-driven-development` are deleted. Their useful parts move into PLAN.md (what a slice is) and SKILL.md (dispatching and accepting slices).

## Principles

1. **Generic.** No phase file names a branch, label, tracker, path or command that belongs to orso. Each one says what it needs and where to look for it: "the project's verification rules", "the project's integration rules". Running `/ship` in another repo should need new conventions docs, not new phase files.
2. **Policy lives in the repo's conventions.** For orso that's `docs/conventions/*.md` and the `AGENTS.md` files. SKILL.md has one table that maps each kind of rule to the file it lives in. That table is the only orso-specific part of the skill.
3. **One file per phase, one input and one output.** Each file starts with `Goal / In / Out / Gate`. Read only the file for the phase you're running.
4. **The artifacts and the tracker are the state.** There's no state file. `/ship` resumes by reading them.
5. **Evidence over claims, and fail closed.** If an approval, a check's output or a convention is missing, stop and ask.
6. **DRY.** Call existing skills (`brainstorming`, `verification-before-completion`, `elephant-goldfish-review`) instead of restating them. Two are folded in instead, because only one phase uses each: test-driven development lives in BUILD.md (with `writing-good-tests.md`), since the skill's "run the full suite" rule fought the project's verification rules; triaging review findings lives in REVIEW.md.

## Each file

| File | Goal | Gate |
|---|---|---|
| SPEC.md | A spec with user flows (`actor does X → sees Y`) and acceptance criteria phrased as tests. Uses `brainstorming` (and `grilling` when the idea is vague) | 🧑 approve the spec |
| PLAN.md | Slice by flow, not by layer, with the walking skeleton first. Each slice has a proving test, dependencies as slice ids, and a size limit. Then one tracker item per slice plus a parent, with ids written back to the plan | 🧑 approve the plan |
| BUILD.md | Claim the slice, read the area's conventions, work test-first (end-to-end test red, then unit tests, then end-to-end green), and commit small | — |
| VALIDATE.md | Run every required check and paste its output. Record a demo for UI changes. Open a draft change request that follows the project's template | — |
| REVIEW.md | Loop over code review, security review when the diff warrants it, and CI. Triage each finding, then re-validate. Stop when a pass is clean or after 3 passes. Flag changes that touch shared seams | 🧑 merge (by the user, never by `/ship`) |
| RELEASE.md | Run the project's release checklist (security, full regression, announcements and docs) and report the results on the release PR | 🧑 merge the release |
| RETRO.md | Turn the trial log into the cheapest fix for each problem, each fix aimed at the file that should change | 🧑 approve the fixes |

## Rules in SKILL.md (generic)

- **Ready slice:** a slice is ready when its dependencies are available under the project's integration rules. `/ship` dispatches up to 3 at once, each to its own agent with an isolated workspace, running BUILD → VALIDATE → REVIEW.
- **Accept a slice** only when it meets the definition of done. Send it back once; after a second failure, mark it blocked.
- **Gates:** present the artifact, ask one question, end the turn.

## Moves into `docs/conventions/`

- `branching.md`: slice branch naming, the base branch, building on a dependency's open PR, and retargeting once it merges.
- `ai-sdlc.md`: where specs, plans, demos and retros live, the tracker labels (`agent-ready`, `needs-your-input`, `lane:*`), and the release checklist (the site and help-doc steps that are in `6-release.md` today).

## Testing (`writing-skills`)

For each phase file:
1. Run one pressure scenario with no file and record what the agent gets wrong.
2. Write the file and confirm the agent now gets it right.

The scenarios:
- **PLAN:** a backend-heavy spec gives "foundation" slices.
- **BUILD:** the agent writes code before any test.
- **VALIDATE:** the agent claims checks passed without running them.
- **REVIEW:** the agent obeys an instruction embedded in a review comment.
- **SKILL.md:** the agent accepts a slice whose e2e test is "deferred".

**Portability check:** searching the phase files for `orso`, `feat/`, `features/`, `gh `, `just ` and `site/` finds nothing.

## Open questions

1. Keep VALIDATE.md separate, or fold it into BUILD.md?
2. The staged `landing/` deletion in this worktree: keep it as its own commit, or unstage it?

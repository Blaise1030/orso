# INIT

**Goal:** a project whose rules answer every question `/shipkit` and `/buildkit` ask, so neither has to stop for a missing rule.
**In:** a repo. New to `/shipkit`, partly set up, or with rules that went stale.
**Out:** the project's SDLC conventions doc, from [templates/sdlc-conventions.md](templates/sdlc-conventions.md), plus any rule files it points to, in one draft PR.
**Gate:** 🧑 confirm the configuration before anything is written. Merging the PR is the human's.

`/shipkit init report` stops after the audit. Only for work across several repos: after init in each repo, `/shipkit init workspace` maps them together ([workspace.md](workspace.md) § Init).

## Ground rules

- **The owner decides, the repo suggests.** Every default comes from the repo (scripts, CI, branches, labels, existing docs, recent commits and PRs). Never invent a convention, and never write a value the owner didn't confirm.
- **Point, don't copy.** A rule the repo already states stays where it is. The SDLC doc links to it. Copy a rule only when it lives somewhere agents don't read (a wiki page, someone's head).
- **Move, don't rewrite.** When a rule does have to move, move it word for word and leave a link in the old spot.
- **Any rule can be skipped.** List it as `not set (owner's choice)`. A phase that needs it later asks the human then.
- **One PR.** Don't change settings outside the repo (labels, branch protection, secrets). List the ones a rule depends on in the PR body.

## 1. Preflight

Stop and tell the human if any of these fail:
- Inside a git repo.
- The skills in `/shipkit`'s and `/buildkit`'s **Requires** tables are installed.
- The tools those sections list are available (git, a subagent tool, a way to ask the human). Report a missing one; only a missing skill or git stops init. Check `demokit`'s tools only if the project has UI.
- Working tree clean. If it isn't, offer an isolated workspace; never stash someone's work.
- The tracker's CLI or API is reachable, if a tracker is already known.

## 2. Audit

Read-only. Find the root agent instructions and the SDLC conventions doc: the file they link as the SDLC, delivery or `/shipkit` rules. Then, for each rule in the table below, record one status:

- **set**: the SDLC doc names it and the file it points to exists and answers it.
- **found**: the repo states it somewhere, but the SDLC doc doesn't point there (or there is no SDLC doc).
- **missing**: nothing states it.

Also collect the facts the wizard needs for defaults: package scripts, task-runner targets, CI jobs, long-lived branches, recent branch names, the last 50 commit subjects, the last 20 merged PR titles and bodies, tracker labels, test folders and frameworks, existing docs folders, installed review and security skills.

The rules, and where `/shipkit` and `/buildkit` expect to find them. A rule the repo already holds somewhere else keeps its place; the **default path** is only where a rule written fresh goes.

| # | Rule | Default path | Read by | Where it's usually found |
|---|---|---|---|---|
| 0 | Root agent instructions: how to build and run the repo, a link to the SDLC doc, and the routing line (below) | `AGENTS.md` (`CLAUDE.md` a symlink to it) | every phase | the repo root |
| — | **SDLC conventions doc:** one row per rule below, linking where it lives | `docs/conventions/ai-sdlc.md`, from [templates/sdlc-conventions.md](templates/sdlc-conventions.md) | every phase | linked from the root agent instructions |
| 1 | Tracker, and how agents reach it | a row in the SDLC doc | plan, buildkit | agent instructions, issue templates, PR bodies |
| 2 | Labels: ready, blocked, any lanes | a row in the SDLC doc | plan, buildkit, dispatch | tracker labels, existing docs |
| 3 | Where artifacts live | `docs/specs/`, `docs/plans/`, `docs/demos/`, `docs/retros/`, and `docs/retros/trial-log.md` | spec, plan, buildkit, retro | existing docs folders |
| 4 | Integration: branch names, base, building on unmerged work, PR target | `docs/conventions/branching.md` | buildkit, dispatch | branching docs, recent branches |
| 5 | Commit and PR format, how a PR links its tracker item, and how it requests review | `docs/conventions/git.md`, `.github/pull_request_template.md` | buildkit | git docs, PR template, commit history |
| 6 | Required checks, and known-flaky tests | `docs/conventions/verification.md` | buildkit | verification docs, CI jobs, scripts |
| 7 | Test levels and where tests live, end-to-end included | `docs/conventions/testing.md` | plan, buildkit | testing docs, test folders |
| 8 | Area conventions: layers, where new code goes | `docs/conventions/architecture.md`, plus an `AGENTS.md` in any folder with its own rules | spec, buildkit | nested agent instructions, architecture docs |
| 9 | Owners and shared seams | `.github/CODEOWNERS`, `docs/conventions/ownership.md` | buildkit | CODEOWNERS, ownership docs |
| 10 | Code review rules | `REVIEW.md` | buildkit | `REVIEW.md`, review skills |
| 11 | Security rules | `SECURITY.md` | buildkit, release | `SECURITY.md`, security skills |
| 12 | Release checklist | a Release section in the SDLC doc | release | release docs, release workflows |
| 13 | Deployment: how changes reach production, and in what order | a Deployment section in the SDLC doc | plan, release | deploy workflows, infra folders, runbooks, release docs |

**The routing line** sits next to the SDLC doc link, so agents pick the right skill even when none loads on its own:

```
Feature work, or anything bigger than one PR: use the `shipkit` skill before planning or writing code.
One ready issue or task: use `buildkit`. Rules: <link to the SDLC doc>.
```

Rule 0 is **set** only when the link and the routing line are both there. If the line is missing, flag it in the scorecard as `routing line missing`.

Show a scorecard: one row per rule with its status, the evidence (path and line) and the default the wizard will offer. If every rule is **set** and every link resolves, say so and stop. `report` ends here.

## 3. Wizard

Go through the rules that aren't **set**, in table order. For each:

1. Say in one line what the audit found.
2. Ask with the human-question tool (Claude Code: `AskUserQuestion`), up to four questions per call, the default first and marked `(Recommended)` when the repo backs it. Every rule's first question offers **Skip this rule**.
   - **found:** "Point the SDLC doc at `<path>`?" (Recommended), or write it fresh.
   - **missing:** offer the options below, built from the repo's facts.
3. Keep the answers. Don't write anything yet.

| # | Ask | Defaults from |
|---|---|---|
| 0 | No root agent instructions: create `AGENTS.md` with the build and run commands found? Two copies (`AGENTS.md` and `CLAUDE.md`) that differ: which is current? Routing line missing: add it? | The scripts and README; `git log -1` on each |
| 1 | Which tracker, which project or repo in it, and how agents reach it (CLI, API, MCP)? | The git remote, issue templates, links in recent PRs |
| 2 | The label that marks an item ready for an agent, the one that marks it blocked, and any lane labels | Existing tracker labels |
| 3 | A folder and file-name pattern for each of specs, plans, demos, retros, and the trial log file | Existing docs folders and their naming |
| 4 | Branch name pattern, base branch, PR target, and how a slice builds on a dependency's open PR (stack on its branch and retarget once it merges, or wait for the merge) | Recent branch names, the default branch, existing docs |
| 5 | Commit format, PR title format, how a PR links its tracker item, and how a PR requests review (a label, assigned reviewers, a comment) | The last 50 commits, the last 20 merged PRs (their titles, labels and reviewers), the PR template |
| 6 | The checks that must pass before a PR (each with its exact command), and any tests known to be flaky | Scripts, task-runner targets, CI jobs |
| 7 | Test levels in use, where each one lives, and where a slice's end-to-end test goes | Test folders, dev dependencies, test configs |
| 8 | Where area conventions live (nested agent instructions, an architecture doc) | The tree |
| 9 | Who owns which paths, and which shared files need an owner's review | CODEOWNERS, `git shortlog -sn -- <path>` |
| 10 | Which review rules and tool | `REVIEW.md`, installed review skills |
| 11 | Which security rules and tool, and which changes always get a security review | `SECURITY.md`, installed security skills |
| 12 | The release checklist: security audits, full regression, announcements and docs, and who merges and publishes | Release workflows, existing release docs |
| 13 | Does merging deploy? If not, what gets deployed by hand (migrations, config, infra, flags) and in what order | Deploy workflows (on push or manual), migration folders, infra-as-code files, runbooks |

For a rule written fresh, offer its default path from the audit table first. Only offer commands, paths and labels that exist. When the owner picks "Other", take their words as written.

Then show the whole configuration as one table (rule, choice, what gets written or linked) and ask: "Write these rules, or what should change?" Stop until they confirm.

## 4. Write

Branch and commit in the project's format if rule 4 and 5 are now set. Otherwise use `docs/shipkit-init` and `docs: …`.

1. **SDLC doc.** Fill [templates/sdlc-conventions.md](templates/sdlc-conventions.md): one row per rule, pointing at the file that holds it, or stating it inline when it's one line. If the doc exists, update only the rows that changed.
2. **Rule files.** For each rule the owner chose to write fresh, create it at its default path (or the path the owner picked), holding exactly the confirmed answers. Create the artifact folders from rule 3 with a `.gitkeep`, and the trial log with a one-line header.
3. **Link it.** Make sure the root agent instructions (`CLAUDE.md` or `AGENTS.md`, whichever the repo uses) link the SDLC doc and carry the routing line, so the next feature request reaches `/shipkit`.
4. **Check.** Every link in the SDLC doc resolves, and every command it names exists.

## 5. Draft PR

Push and open a **draft** PR in the project's PR format: the scorecard before and after, each rule's choice, anything moved and from where, the skipped rules, and the settings outside the repo the owner still has to make (labels, branch protection). Ask the human to merge it. Stop.

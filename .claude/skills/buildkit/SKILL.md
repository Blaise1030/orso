---
name: buildkit
description: Use when the user types /buildkit, or asks to pick up one tracker item, issue, slice or well-defined task and take it to a ready-for-review PR — build it test-first, prove it, and loop on review — or to resume or re-review a PR already in progress. /shipkit calls it once per slice. Checks size first: an item with more than one outcome that could ship on its own is several PRs, and goes to /shipkit to be planned into slices.
---

# Buildkit

Takes one piece of work to a PR a human can merge, in two phases, one file each. A phase is read only when it runs.

```
BUILD → REVIEW ↺ → 🧑merge
```

- [build.md](build.md): test-first, until every acceptance criterion has a passing test. Tests follow [writing-good-tests.md](writing-good-tests.md).
- [review.md](review.md): prove it with real check output, open a draft PR, then loop on fresh-eyes, code and security review until clean.

## Requires

These skills must be installed beside this one. Check before starting; if one is missing, say which and stop. Don't substitute a self-review or skip the step.

| Skill | Used in |
|---|---|
| `humanize` | every human-facing message, PR narrative and merge ask (read it; follow it) |
| `elephant-goldfish-review` | build.md (`test_critic` on the tests) and review.md (pass 1 on the PR) |
| `demokit` | review.md, only when the change touches UI |

Tools: git, and a subagent tool for the fresh code and security reviewers. Without one, say so in the PR and ask a human for those reviews instead of reviewing your own work. The tracker CLI, code review and security review tools come from the project rules.

## Project rules

The phase files hold the process. The project's own rules decide the rest: tracker and labels, integration (branch names, bases, building on unmerged work), commit and PR format, how a PR requests review, required checks, test locations, ownership, review and security rules, and where demos go. With more than one repo, these are the rules of the repo you're building in.

Read them from the project's SDLC conventions doc. Find it from the root agent instructions (`CLAUDE.md` or `AGENTS.md`); `/shipkit init` creates it at `docs/conventions/ai-sdlc.md` by default. If the project has none, suggest `/shipkit init` and stop. When a phase needs a rule the project doesn't state, **ask the human and stop that piece of work.** Don't fill the gap with a common convention.

## Invocations

| Invocation | Does |
|---|---|
| `/buildkit <item or task>` | **Before building**, then build.md, then review.md, then stops at the merge gate |
| `/buildkit` | Resume: the first matching row of **State** decides |
| `/buildkit build <item>` | **Before building**, then build.md only |
| `/buildkit review <PR>` | review.md only, on an existing PR or branch |

## Before building

Do both checks before build.md, every time. Neither one can be skipped because the work looks obvious.

**1. Is it small enough?** Count the user-visible outcomes in the acceptance criteria (or the request, if there are none). An outcome is something a user can do or see that could ship and be useful on its own. Criteria that only make sense together, like pin and unpin, are one outcome. Then, before writing any code, print one line:

```
Size check: <n> independently shippable outcomes (<list>) → OK, one PR
Size check: <n> independently shippable outcomes (<list>) → too big, stopping: run /shipkit <item>
```

It's too big, and you stop, if any of these is true:

- More than one outcome could ship on its own.
- It won't fit in one reviewable PR.
- It needs a product or design decision nobody has made yet.
- It changes an interface other code depends on (an API, a data format, a schema), or code more than one owner reviews.

When it's too big, say which of these applies (`→ too big, stopping: <reason>` for the last three), list the outcomes as candidate slices, and offer to write the spec and plan with `/shipkit`. Don't build. Don't trim the work to make it fit. Only if the human then explicitly asks, build the first outcome alone as one slice, and say the rest still needs planning.

| Excuse for skipping the size check | Answer |
|---|---|
| "It's small", "it's fully specified", "it's just a few functions" | Size is the number of outcomes, not lines or clarity. Four clear outcomes are four PRs |
| "Splitting is overhead; one PR is faster" | One big PR is slower to review and harder to revert. The plan takes minutes |

**2. Is the expected outcome clear?** You must be able to write each acceptance criterion as Given/When/Then, with an outcome a test can check. If the item has criteria, read them back and check. If they're missing, vague ("works well", "handles errors", "faster") or say what to build but not what should happen, ask the human what the expected outcome is. Use the human-question tool if there is one. Propose criteria as Given/When/Then for them to confirm or correct, and start building only once they confirm. Don't guess an outcome.

When `/shipkit` calls buildkit on a slice, the slice was already sized and its criteria approved: print `Size check: shipkit slice → OK, one PR` and go on. If a criterion is still unclear, don't ask: end with `BLOCKED` and the question.

## State

Nothing is stored except the branch, the PR and the tracker item.

| Check | Next |
|---|---|
| No branch for the item | build.md |
| Branch with commits, no PR | review.md, from **Prove it** |
| PR draft, red, or with unaddressed findings | review.md, next pass |
| PR ready, every required check passing, no unaddressed findings | Merge gate: ask the human to merge |

## Done

Every item, with evidence:

- The end-to-end test is committed at the planned path and passing (the output is in the PR).
- A unit test for every acceptance criterion, passing.
- `test_critic` found no criterion without a test and no test that can't fail.
- Every required check passing on the final commit (the output is in the PR).
- The PR is ready for review, every required check passes (from your own run, as the project's rules say), and the PR closes the tracker item (`Closes #<id>` on GitHub).
- A demo is saved, if the change touches UI.
- The PR body has a `Deploy:` section: `merge only`, or each step the change needs at deploy time beyond merging (a migration, config, infra, a flag, an order against another deploy). Don't edit the feature's deployment item: release.md collects these.

## Report

When called by an orchestrator such as `/shipkit`, end with exactly one line:

```
DONE: PR <url>; e2e <path>; review passes <k>; fixed/rejected <n>/<m>; shared seams <list|none>; demo <path|n/a>; deploy <merge only|n steps in the PR>
BLOCKED: <what blocks you>; <command output>; <what you need from a human>
```

When run alone, present the PR per `humanize` (short brief a tired reviewer can act on — not the full body) and ask the human to merge it.

## Always

- **REQUIRED SUB-SKILL:** `humanize` for PR bodies, summary comments and the merge ask.
- `/buildkit` counts as permission to commit, push and open a PR for this work. It never merges, tags or deploys.
- When the item is blocked, comment the blocker on it, mark it blocked, and stop.
- Append one line to the project's trial log for anything that needed a human, failed or was slow: date, phase, item, what happened.

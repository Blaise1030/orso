---
name: buildkit
description: Use when the user types /buildkit, or asks to take one tracker item, issue, slice or well-defined task to a ready-for-review PR — build it test-first, prove it, and loop on review — or to resume or re-review a PR already in progress. /shipkit calls it once per slice.
---

# Buildkit

Takes one piece of work to a PR a human can merge, in two phases, one file each. A phase is read only when it runs.

```
BUILD → REVIEW ↺ → 🧑merge
```

- [build.md](build.md): test-first, until every acceptance criterion has a passing test. Tests follow [writing-good-tests.md](writing-good-tests.md).
- [review.md](review.md): prove it with real check output, open a draft PR, then loop on fresh-eyes, code and security review and CI until clean.

## Requires

These skills must be installed beside this one. Check before starting; if one is missing, say which and stop. Don't substitute a self-review or skip the step.

| Skill | Used in |
|---|---|
| `elephant-goldfish-review` | build.md (`test_critic` on the tests) and review.md (pass 1 on the PR) |
| `record-product-video` | review.md, only when the change touches UI |

## Project rules

The phase files hold the process. The project's own rules decide the rest: tracker and labels, integration (branch names, bases, building on unmerged work), commit and PR format, required checks, test locations, ownership, review and security rules, and where demos go.

Read them from the project's SDLC conventions doc. In this repo that's `docs/conventions/ai-sdlc.md`. If the project has none, suggest `/shipkit init` and stop. When a phase needs a rule the project doesn't state, **ask the human and stop that piece of work.** Don't fill the gap with a common convention.

## Invocations

| Invocation | Does |
|---|---|
| `/buildkit <item or task>` | build.md, then review.md, then stops at the merge gate |
| `/buildkit` | Resume: the first matching row of **State** decides |
| `/buildkit build <item>` | build.md only |
| `/buildkit review <PR>` | review.md only, on an existing PR or branch |

The work needs acceptance criteria. A tracker item or slice links them. For a task given in chat with none, write the criteria back as Given/When/Then and ask the human to confirm them before building. Anything bigger than one reviewable PR goes to `/shipkit` instead.

## State

Nothing is stored except the branch, the PR and the tracker item.

| Check | Next |
|---|---|
| No branch for the item | build.md |
| Branch with commits, no PR | review.md, from **Prove it** |
| PR draft, red, or with unaddressed findings | review.md, next pass |
| PR ready and green, no unaddressed findings | Merge gate: ask the human to merge |

## Done

Every item, with evidence:

- The end-to-end test is committed at the planned path and passing (the output is in the PR).
- A unit test for every acceptance criterion, passing.
- `test_critic` found no criterion without a test and no test that can't fail.
- Every required check passing on the final commit (the output is in the PR).
- The PR is ready for review, CI is green, and the PR links the tracker item.
- A demo is saved, if the change touches UI.

## Report

When called by an orchestrator such as `/shipkit`, end with exactly one line:

```
DONE: PR <url>; e2e <path>; review passes <k>; fixed/rejected <n>/<m>; shared seams <list|none>; demo <path|n/a>
BLOCKED: <what blocks you>; <command output>; <what you need from a human>
```

When run alone, present the PR and ask the human to merge it.

## Always

- `/buildkit` counts as permission to commit, push and open a PR for this work. It never merges, tags or deploys.
- When the item is blocked, comment the blocker on it, mark it blocked, and stop.
- Append one line to the project's trial log for anything that needed a human, failed or was slow: date, phase, item, what happened.

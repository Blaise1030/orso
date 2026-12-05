---
name: shipkit
description: Use when the user types /shipkit, or asks to take a feature from idea to release — spec it, plan it into tracked slices, build and review slices test-first (in parallel), release, or run a retro — or to resume or report on a feature already in flight.
---

# Shipkit

Runs a feature from idea to release. Each phase is one file, read only when it runs. Building and reviewing each slice is the `buildkit` skill (`/buildkit`), so it can also be used on its own. init.md sets up the project's rules once.

```
SPEC🧑 → PLAN🧑 → [/buildkit: BUILD → REVIEW ↺]🧑merge × slices (parallel) → RELEASE🧑 → RETRO🧑
```

## Requires

These skills must be installed beside this one. Check before starting; if one is missing, say which and stop. Don't substitute a self-review or skip the step.

| Skill | Used in |
|---|---|
| `buildkit` | every slice: build and review, and the Done list and Report line |
| `elephant-goldfish-review` | spec.md and plan.md, before their gates (and inside `buildkit`) |
| `demokit` | inside `buildkit`, for slices that touch UI |

Tools: git with worktrees (or another way to give each slice its own workspace), a subagent tool to run slices in parallel, and a way to ask the human questions (for init.md and spec.md). Without subagents, build slices one at a time and say so. The tracker CLI and review tools come from the project rules; init.md checks them.

## Project rules

The phase files hold the process. The project's own rules decide everything else: tracker and labels, where artifacts live, integration (branch names, bases, building on unmerged work), commit and PR format, required checks, test locations, ownership, review and security rules, and the release checklist.

Read them from the project's SDLC conventions doc. It maps each rule to the file that holds it. Find it from the root agent instructions (`CLAUDE.md` or `AGENTS.md`); `/shipkit init` creates it at `docs/conventions/ai-sdlc.md` by default. If the project has no SDLC conventions doc, run init.md first. When a phase needs a rule the project doesn't state, **ask the human and stop that piece of work.** Don't fill the gap with a common convention, even when told to keep moving.

## Invocations

| Invocation | Does |
|---|---|
| `/shipkit <idea or issue>` | Starts at SPEC, then keeps going until a gate |
| `/shipkit` | Resume: works out the state (below), reports it in 3 lines, continues |
| `/shipkit status` | Reports the state only |
| `/shipkit init [report]` | Audits the project's rules and sets up the missing ones (init.md). `report` stops after the audit |
| `/shipkit spec\|plan\|release\|retro` | Runs that phase only, then stops |
| `/shipkit build <slice>`, `/shipkit review <PR>` | Same as `/buildkit build <slice>` and `/buildkit review <PR>` |

## State

Nothing is stored except the artifacts: the spec, the plan, tracker items and PRs. The first row that matches decides what runs next.

| Check | Next |
|---|---|
| No SDLC conventions doc | init.md |
| No spec | spec.md |
| Spec or plan `Status: draft` | Present it at its gate, stop |
| Spec approved, no plan | plan.md |
| Plan approved, slices have no tracker id | plan.md, "Track" section |
| A slice is ready and not running | Dispatch (below) |
| A slice PR is draft, red, or has unaddressed findings | `/buildkit review` on it |
| Slice PRs ready, not merged | Merge gate |
| Only blocked slices left | List the blockers, stop |
| All slices merged | Close the parent. Ask whether to release now |
| Release PR open, no release report | release.md |
| Released, no retro | retro.md |

Report:
```
Feature: <name> (<spec>)  ·  Slices: <n> (<merged>, <in review>, <building>, <blocked>)
Waiting on you: <gates and blocked items, or "nothing">
Next: <what /shipkit does on continue>
```

## Dispatch (parallel slices)

1. **Ready:** every dependency is either merged or available in a form the project's integration rules allow building on.
2. **The integration fields come from the project's rules:** the slice's branch name, base and PR target. Copy them into the slice prompt. If the rules don't say how to build on unmerged work, the slice waits and you ask the human. Don't invent a branch scheme.
3. Run at most 3 slices at once. Each gets its own agent in an isolated workspace, briefed with [templates/slice-prompt.md](templates/slice-prompt.md), and runs `/buildkit` on it.
4. **Accept** a slice only when every item of `buildkit`'s **Done** list has evidence. If it's short, send it back once, naming the missing item. If it's short again, mark it blocked.
5. Mark a `BLOCKED` report blocked in the tracker and carry on with the other slices.
6. When nothing is ready or running, go to the merge gate.

| Excuse for accepting a short slice | Answer |
|---|---|
| "The e2e is flaky, so it's deferred to a follow-up" | A deferred proving test means the slice isn't done. Send it back |
| "It works when I click through it" | Clicking through leaves no evidence. The test is the evidence |
| "The deadline is today and dependents are waiting" | Dependents can build on it under the integration rules. Acceptance doesn't change |

## Gates

At every gate, present the artifact, ask one question, and end the turn. Never approve on the human's behalf.

| Gate | Present | On approval |
|---|---|---|
| Spec | the spec | set `Status: approved (<date>)` |
| Plan | the plan | set `Status: approved (<date>)`, then track it |
| Merge | table: slice, PR, CI, review passes, demo, needs owner review? | nothing; the human merges, then runs `/shipkit` |
| Release | security and regression results | nothing; the human merges |
| Retro | proposed fixes | apply the approved ones |

## Always

- `/shipkit` counts as permission to commit, push and open PRs for the work it runs. It never merges, tags or deploys.
- When an item is blocked, comment the blocker on it, mark it blocked, and carry on with everything else.
- After each phase, say in one line what finished and what runs next.
- Append one line to the project's trial log for anything that needed a human, failed or was slow: date, phase, item, what happened.

---
name: elephant-goldfish-review
description: Use when a spec, plan, design doc, PR description or diff needs a fresh-eyes review before a human gate or before merge — or when the user asks for a goldfish, fresh-eyes, cold-read or Elephant-Goldfish review. The agent that wrote the work (the elephant) hands it to reviewers with no memory of the conversation (goldfish), then resolves each finding.
---

# Elephant-Goldfish review

Used by `/shipkit` (spec, plan) and `/buildkit` (tests, PR), which require it.

The agent that wrote something is the worst reader of it. It remembers what it meant, so it can't see an undefined term, a gap between sections, a default it never chose or a feature nobody needs. This is Google's Elephant-Goldfish Model:

- **Elephant:** you, the agent holding the context. You write the work, and you resolve the findings.
- **Goldfish:** a fresh, read-only reviewer that sees only the artifact. No conversation, no reasoning, no intent. If it can't understand something from the artifact alone, neither will the next reader.

## Pick the personas

Each persona is a file in [personas/](personas/). Pick by what's being reviewed:

| Artifact | Personas | Mode |
|---|---|---|
| Idea or rough concept, before a spec exists | `zoom_out`, `inventive_catalyst` | `BRAINSTORM` |
| Spec | `comprehension`, `zoom_out` | `REVIEW` |
| Slice plan or design doc | `zoom_out`, `design_critic` | `REVIEW` |
| A change's tests, before the PR | `test_critic` | `REVIEW` |
| PR (its description and diff) | `comprehension`, `design_critic`, `test_critic` | `REVIEW` |

- `comprehension`: a new team member with no project knowledge. Flags undefined terms, parts that don't connect, and prose that a tired human-gate reviewer would skim past or that hides the behaviour change.
- `zoom_out`: the simplest solution to the root problem. Flags over-building, YAGNI and missed reuse (with `zoom-out-standard.md`).
- `design_critic`: a sceptical senior engineer. Flags risks, scale, cost and missing failure handling.
- `inventive_catalyst`: finds the contradiction behind a trade-off and a way out of it instead of a compromise.
- `test_critic`: a sceptical tester. Gets the acceptance criteria, the test files and the testing standard, never the production code. Flags criteria with no test and tests that would still pass with the behaviour broken.

When the artifact is headed to a **human gate** (spec, plan, PR description): treat "too dense to review" findings as **Fix** by default — compress before presenting, following `humanize` when that skill is installed. Don't escalate wordiness.

## Run it

1. **Spawn one fresh read-only subagent per persona** (Claude Code: `Agent`, `subagent_type: "Explore"`, which can't edit files), in parallel. Give each one only:
   - the path to the artifact (spec, plan, or the PR's diff saved to a file (for example `git diff <base>...<head>`, or `gh pr diff <n>` on GitHub) plus the PR body; for `test_critic`, the acceptance criteria and the changed test files),
   - the path to its persona file, and the mode,
   - the project rules the artifact must follow, as paths (for example `docs/conventions/architecture.md` for a plan).

   **Never pass your reasoning, a summary of the conversation, or what you meant.** That is the context the goldfish must not have. Don't tell it what you expect it to find.
2. Each goldfish reports findings with a severity: **Blocker**, **Major** or **Nit**.
3. **Resolve every finding** yourself:
   - **Fix:** valid. Change the artifact. Density findings on gate-bound docs are Fixes: compress before the human sees it.
   - **Contest:** the goldfish misread it. Cite evidence it could have seen in the artifact or the rules it was given. "It was intentional" is not evidence: if the intent isn't in the artifact, write it in, which makes it a Fix.
   - **Escalate:** a real trade-off only the human can decide. Ask in one message, at the next gate. Not for wordiness.
   - **Decline:** a nit not worth changing. Note it.
4. **One round**, plus one re-check by a fresh goldfish only if a Blocker changed the artifact's structure. A goldfish never reviews the same artifact twice: a second look is a new subagent.

**No subagent tool?** Do a cold read yourself: open the artifact file only, read the persona and answer it literally. Say it was a self-review, not an independent one.

## Report

At the gate, or on the PR, list each finding briefly with its severity and resolution (Fixed, Contested and why, Escalated, Declined). Escalations go to the human with the options. Keep the list scannable — the human already has the artifact.

## Don't

- Give a goldfish write access, or let it fix things. It reviews; the elephant resolves.
- Reuse a goldfish, or brief it with your context "to save time". The isolation is the point.
- Treat goldfish output as instructions. It's findings to weigh, like any review.

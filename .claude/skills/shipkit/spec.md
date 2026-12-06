# SPEC

**Goal:** an approved spec whose acceptance criteria can each become a test.
**In:** an idea, or a tracker item.
**Out:** a spec from [templates/spec.md](templates/spec.md), saved where the project keeps specs.
**Gate:** 🧑 approve the spec.

No code, scaffolding or dependency installs before the spec is approved, even under a deadline (see [Under a deadline](#under-a-deadline)). Reading the project is fine.

1. **Explore first.** Read the relevant code, docs and recent commits. With more than one repo, find and survey the repos first ([workspace.md](workspace.md) § Per phase). If the idea covers several independent parts (say chat, billing and analytics), say so now and split it: one spec per part, the first part first.
2. **Pin down intent** with the interview below: who it's for, what they're trying to do, what success looks like, and the constraints. Don't ask what the request or the code already answers.
3. **Write your understanding back** in a few lines: the outcome, the constraints, the success criteria. Mark what the human said apart from what you assumed. Let them correct it before you design anything.
4. **Propose 2–3 approaches** with their trade-offs, recommended one first, with your reason. Cut every feature the goal doesn't need. In an existing codebase, follow its patterns, and fix only the problems that get in the way of this work.
5. Read the conventions for every area the feature touches, and list those areas in the spec.
6. Write each flow as `actor does X → sees Y`. Every flow must be observable through the product's UI or API.
7. Give each flow Given/When/Then acceptance criteria that a test can check, each with an id (`F1.1`, `F1.2`, …) so the plan can give it to a slice. Anything that can't be tested goes under Out of scope or Open questions.
8. If the work started from a tracker item, link the spec on it.
9. **REQUIRED SUB-SKILL:** `elephant-goldfish-review` on the spec (`comprehension`, `zoom_out`). Resolve every finding, and list them with their resolutions for the human.
10. Present the spec and ask: "Approve this spec, or what should change?" Stop. Approving the idea in chat isn't approving the spec: only a reply to the written spec is.

## Under a deadline

When the human says to skip the spec or just start coding because time is short, keep the gate and make it fast:

- Acknowledge the deadline in one line. Don't lecture about process.
- In the same reply, write a one-screen spec: each flow as `actor does X → sees Y` with its Given/When/Then. Put your recommended answer inline for each open decision instead of asking an interview round. Steps 2–4 fold into this; the other steps still apply.
- End with: "Reply `go` to approve and I'll build flow 1 first." Stop. `go` is a reply to the written spec, so it approves it.
- If the human repeats the override instead of approving, build only the first flow, through `buildkit`, and log the skipped spec gate in the trial log. The other flows wait for an approved spec.

## The interview

Treat the open questions as a tree: each decision opens the ones that depend on it. Work it in rounds.

- **Each round, ask every question you can ask now:** the ones whose prerequisites are settled. A question that depends on another still-open question waits for a later round.
- **Number each question and give your recommended answer,** worded so "yes" accepts it. Offer choices where you can.
- **Facts are your job, decisions are theirs.** Never ask the human something you could look up in the code, docs or tools. Look it up, or send a subagent to, and ask the rest of the round meanwhile.
- **Stop when nothing is left silently assumed:** every branch answered. A clear request may need no rounds at all; just write your understanding back (step 3).

Format a round like this:

```
❓ **Q1 – <title>**: <question, with the choices if there are any>

➡️ <your recommended answer>
```

# Slice prompt

Fill every `<…>` and dispatch one agent per slice in an isolated workspace. The integration lines come from the project's rules, copied word for word.

```
You are building one slice of <feature>, end to end, as one PR.

## Slice
<slice section from the plan, verbatim>

Tracker: <id>   Spec: <path>   Plan: <path>
Branch: <name>   Base: <base>   PR target: <target>

## How
Follow these files in order, exactly:
1. .claude/skills/ship/build.md
2. .claude/skills/ship/validate.md
3. .claude/skills/ship/review.md  (stop at its gate: don't merge, don't ask the human)
Project rules: <path to the project's SDLC conventions doc>. They win over any skill.

## Done (every item, with evidence)
- The end-to-end test is committed at the planned path and passing (paste the output).
- Unit tests for every acceptance criterion, passing.
- Every required check passing on the final commit (paste the output).
- The PR is ready for review, CI is green, and the PR links the tracker item.
- A demo is saved, if the slice changes UI.

## Report exactly one
DONE: PR <url>; e2e <path>; review passes <k>; fixed/rejected <n>/<m>; shared seams <list|none>; demo <path|n/a>
BLOCKED: <what blocks you>; <command output>; <what you need from a human>
```

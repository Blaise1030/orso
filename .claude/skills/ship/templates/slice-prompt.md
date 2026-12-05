# Slice prompt

Fill every `<…>` and dispatch one agent per slice in an isolated workspace. The integration lines come from the project's rules, copied word for word.

```
You are building one slice of <feature>, end to end, as one PR.

## Slice
<slice section from the plan, verbatim>

Tracker: <id>   Spec: <path>   Plan: <path>
Branch: <name>   Base: <base>   PR target: <target>

## How
Run the `implement` skill on this slice (/implement <id>), exactly as written.
You were called by an orchestrator: stop at its merge gate, don't merge, don't ask the human.
Project rules: <path to the project's SDLC conventions doc>. They win over any skill.

## Done and report
Meet every item of implement's Done list, with evidence.
End with exactly one line from implement's Report section: DONE or BLOCKED.
```

# RETRO

**Goal:** make the next run need fewer humans.
**In:** a finished feature or release, and the project's trial log.
**Out:** a retro from [templates/retro.md](templates/retro.md), saved where the project keeps retros, with proposed fixes.
**Gate:** 🧑 approve the fixes. Apply only the approved ones.

1. **Gather:** the trial-log lines, the tracker items and PRs, review findings, CI failures, and every item that was marked blocked.
2. For each problem, propose the cheapest fix that would have prevented it:

| Problem | Fix goes in |
|---|---|
| An agent lacked context about an area | that area's conventions file |
| The spec or a slice was vague | `templates/spec.md` or `templates/plan.md` |
| The same manual step was done twice or more | a phase step, or a new skill |
| A phase step was wrong or got skipped | that phase file |
| A project rule was missing or unclear | the project's conventions |
| A deploy step was missing or out of order | the project's Deployment rule (or the cross-repo order rule) |
| CI didn't catch it | a CI job |

3. Present the fixes and stop.

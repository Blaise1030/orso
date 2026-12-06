# <Feature>: slice plan

- Status: draft | approved (<date>)
- Spec: <path>
- Parent: <tracker id>

## Slice <N>: <flow, user-facing verb phrase>

- Tracker: <id>                                  # filled in when tracked
- Depends on: <slice ids | none>
- Flow: <actor> does <X> → sees <Y>              # REQUIRED
- Acceptance criteria:                           # REQUIRED: copied verbatim from the spec, with their ids
  - <F1.1>: Given <state>, when <action>, then <observable result>
- End-to-end test: <path>: <scenario, step by step>   # REQUIRED
- Unit tests: <one per criterion above, by id>   # REQUIRED
- Touches: <files or areas>
- Repo items: <repo>: <its part, its test, criteria ids> → <repo>: …   # only with more than one repo, in build order
- Owner: <team>  ·  Shared seams: <list | none>
- Not in this slice: <what later slices add>
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Deployment

- Tracker: <id> · Blocked by: every slice item · Deployed by: a human, ticking each step at release
- Or replace this whole section with one line: `Merge only: <why>`

1. [ ] <what to deploy> (<repo or deployable>; slices <ids>) — <why it goes here>
2. [ ] …
N. [ ] Check after deploy: <smoke test, alarm or metric to watch, how to roll back>

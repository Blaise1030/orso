# <Feature>: slice plan

- Status: draft | approved (<date>)
- Spec: <path>
- Parent: <tracker id>

## Slice <N>: <flow, user-facing verb phrase>

- Tracker: <id>                                  # filled in when tracked
- Depends on: <slice ids | none>
- Flow: <actor> does <X> → sees <Y>              # REQUIRED
- End-to-end test: <path>: <scenario, step by step>   # REQUIRED
- Unit tests: <one behaviour per line>          # REQUIRED
- Touches: <files or areas>
- Owner: <team>  ·  Shared seams: <list | none>
- Not in this slice: <what later slices add>
- Done when: the end-to-end and unit tests pass, the required checks are green, and the PR links this item

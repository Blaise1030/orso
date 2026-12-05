<!-- /shipkit SDLC conventions. Written by /shipkit init; edit freely. -->
# SDLC

How a feature goes from idea to release when agents do the work, with the `/shipkit` and `/buildkit` skills. The skills hold the process; this doc holds **this project's rules**, which they look up here. 🧑 marks a gate, where the agent stops for a human.

## Project rules

| Rule | Here |
|---|---|
| Tracker | <tracker, project or repo, how agents reach it> |
| Labels | ready: `<label>` · blocked: `<label>` · lanes: `<pattern or none>` |
| Specs | `<folder>/<file pattern>` |
| Plans | `<folder>/<file pattern>` |
| Demos | `<folder>/<file pattern>` |
| Retros and trial log | `<folder>/<file pattern>`, `<trial log file>` |
| Integration: branch names, base, building on unmerged work, PR target | <link> |
| Commit and PR format, tracker linking, how a PR requests review | <link> |
| Required checks and known-flaky tests | <link> |
| Tests and end-to-end location | <link> |
| Area conventions | <link> |
| Owners and shared seams | <link> |
| Code review | <link or skill> |
| Security | <link or skill> |
| Release checklist | <link, or a Release section below> |

A rule marked `not set` was skipped at init. A phase that needs it asks the human.

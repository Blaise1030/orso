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
| Deployment: how changes reach production, and in what order | <"merging deploys", or a link, or a Deployment section below> |

A rule marked `not set` was skipped at init. A phase that needs it asks the human.

<!-- Only for a workspace of more than one repo (/shipkit init workspace). Delete otherwise. -->
## Workspace

| Rule | Here |
|---|---|
| Tracker and repo labels | <tracker> · repo label: `<pattern, e.g. repo:<name>>` |
| Contract | <where cross-repo shapes are written, and who owns each kind> |
| Cross-repo order | <how a repo builds on another's unmerged change, and what goes first> |

The Deployment rule above orders deploys across repos; each repo's own SDLC doc orders the steps inside it.

| Repo | Purpose | Clone or remote | SDLC doc | Owner | Label |
|---|---|---|---|---|---|
| <name> | <one line> | <path or URL> | <path> | <team> | `repo:<name>` |

## How work is sliced

These hold for any work bigger than one PR, whether or not the `shipkit` skill is loaded.

- No code before the spec is approved 🧑.
- Slice by user-visible flow, never by layer. No "foundation", "types", "contract", "integration" or "e2e-only" slices.
- Slice 1 is the walking skeleton: the thinnest end-to-end version of the main flow.
- Each slice ships with the test that proves its flow end to end.
- Dependencies are slice ids, listed only when a flow really needs the other slice. Independent slices run in parallel.

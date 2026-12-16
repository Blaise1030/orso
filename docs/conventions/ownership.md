<!-- repo-conventions v2 -->
# Ownership

Teams own a part of the **product end to end**: the web module, the Go package, the HTTP routes, the Go and e2e tests, and the help articles for it. A team can ship a feature without waiting on another. The Platform team owns what every team shares, including the `wails/platform/` package (same name, different things: one is a team, the other a Go package).

The exact paths are in [.github/CODEOWNERS](../../.github/CODEOWNERS), one block per team. Today every block points at `@Blaise1030`. GitHub teams need the repo to be in an organisation; once it is, replace the handle in each block with the team.

## Teams own modules

A team owns its **modules**, and a module owns everything under its folders: components, stores, utils, route handlers, Go, web and e2e tests, and its `AGENTS.md`. A module uses the same name in every place: `web/src/modules/<m>/`, `wails/<m>/` and `e2e/specs/<m>/` ([architecture.md](architecture.md#modules)). Code that two or more modules use lives in a shared folder, and Platform owns it.

| Team | Modules |
|---|---|
| Editing | `content`, `content-schema`, `design`, `files` |
| Tasks & publishing | `changes` (the web `diff/` folder joins it), `checkpoints` |
| Review & collaboration | `review`, `github` |
| Assistant | `chat`, `assistant`, `terminal` |
| Sites & onboarding | `projects`, `preview`, `settings` |
| Growth & docs | `site/` (not a module) |
| Platform | Layer folders, shared `web/src/lib/`, `components/`, `core/`, `app/`; `wails/platform/`, the composers (`wails/server/`, `wails/cmd/`, `wails/*.go`), `wails/ctl/`, `wails/gitshim/`, `wails/static/`; `.github/` |

Every module has moved, so each team's CODEOWNERS block is its module folders.

## Where the code is

| Team | Owns | Web (`web/src/modules/`) | Go (`wails/`) |
|---|---|---|---|
| Editing | Content forms, schema, design tokens, files, the Astro integration (`packages/astro`, the `integrations/orso` bridge) | `content`, `content-schema`, `design`, `files` | `content/`, `design/`, `files/` |
| Tasks & publishing | Tasks (branches), checkpoints, get latest, conflicts, publish | `changes`, `checkpoints` | `changes/`, `checkpoints/` |
| Review & collaboration | Review inbox, Approve / Send back, screenshots, share preview, GitHub, invites | `review`, `github` | `github/`, `review/` |
| Assistant | Chat, providers, agent installs, terminal | `chat`, `assistant` | `assistant/`, `chat/`, `terminal/` |
| Sites & onboarding | Projects home, new site from `templates/astro-starter`, dev server, preview, setup, settings | `projects`, `preview`, `settings` | `preview/`, `projects/`, `settings/`. `platform/prefs.go` is Platform's file; each module owns its own keys in it |
| Growth & docs | Homepage, help centre, blog (`site/`) | — | — |
| Platform | Layers, wiring, security, desktop app, CI and release | `app/`, `core/`, `components/`, `ui/`, `lib/`, `test/`, the layer folders | `platform/` (auth, errors, events, prefs, shell, git), `server/`, `cmd/orso/`, the Mac app (`*.go`, `build/`, `frontend/`, `scripts/`), `ctl/`, `gitshim/`, `static/`; `.github/` |

## Shared seams

Any team may change these, but **Platform reviews the change**, because they are contracts or are shared by every team:

- Wire types and the API client: `web/src/core/types.ts`, `web/src/core/api.ts`.
- The routes, middleware and wiring: `wails/server/` (`server.go`, `adapters.go`).
- `wails/platform/`: a new shared API or event type goes through Platform.
- Security paths: `wails/platform/auth.go`, `wails/gitshim/`, `wails/platform/shell.go`, `wails/terminal/` (see [SECURITY.md](../../SECURITY.md)).
- The settings page shell. Each team owns its own section of the schema-driven settings form.

## Placement calls

- `wails/changes/sync.go` (the agent helping with a sync) belongs to Tasks & publishing, and Assistant reviews it.
- `templates/astro-starter/` belongs to Sites & onboarding, except its `integrations/orso/` bridge, which belongs to Editing along with `packages/astro/`.

## Every team's definition of done

A change to a team's area isn't finished until:

1. The tests for its level pass ([testing.md](testing.md)), and so do the checks in [verification.md](verification.md).
2. The help articles for that area match the product. Run the `finding-help-docs-drift` skill. Growth & docs owns the homepage, but the feature team flags anything there that's out of date.

## New modules and moved code

- A new module gets all its folders, an `AGENTS.md`, and a line per folder in the owning team's CODEOWNERS block, in the same PR.
- When a module moves into the target layout, the same PR replaces its old file lines in CODEOWNERS with the module folders.
- When a second module starts using a module's util or component, it moves to a shared folder and becomes Platform's.

## With fewer people

- 4 teams: merge Review into Tasks & publishing (call it Workflow), and Sites into Platform.
- 3 teams: Editing + Assistant, Workflow, Platform.

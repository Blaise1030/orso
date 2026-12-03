<!-- repo-conventions v2 -->
# Ownership

Teams own a part of the **product end to end**: the web module, the Rust code, the HTTP routes, the integration and e2e tests, and the help articles for it. A team can ship a feature without waiting on another. Platform owns what every team shares.

The exact paths are in [.github/CODEOWNERS](../../.github/CODEOWNERS), one block per team. Today every block points at `@Blaise1030`. GitHub teams need the repo to be in an organisation; once it is, replace the handle in each block with the team.

## Teams

| Team | Owns | Web (`web/src/modules/`) | Rust (`src/`) |
|---|---|---|---|
| Editing | Content forms, schema, design tokens, files, the Astro integration (`packages/astro`, the `integrations/orso` bridge) | `content`, `content-schema`, `design`, `files` | `content/`, `design.rs`; `http/content`, `files`, `design`, `history` |
| Tasks & publishing | Tasks (branches), checkpoints, get latest, conflicts, publish | `changes`, `diff`, `checkpoints` | `changes/`, `changes.rs`, `git.rs`, `conflict_preview.rs`; `http/changes`, `checkpoints` |
| Review & collaboration | Review inbox, Approve / Send back, screenshots, share preview, GitHub, invites | `review`, `github` | `review.rs`, `review_shots.rs`, `github.rs`, `github_cache.rs`; `http/reviews`, `github` |
| Assistant | Chat, providers, agent installs, terminal | `chat`, `assistant` | `chat/`, `runtime/`, `terminal/`, `providers.rs`; `http/chat`, `terminal` |
| Sites & onboarding | Projects home, new site from `templates/astro-starter`, dev server, preview, setup, settings | `projects`, `preview`, `settings` | `projects.rs`, `init.rs`, `devserver.rs`, `preview.rs`, `snapshot_build.rs`, `watch.rs`, `settings.rs`, `setup_prefs.rs`; `http/projects`, `devserver`, `setup`, `settings` |
| Growth & docs | Homepage, help centre, blog (`site/`) | — | — |
| Platform | Layers, wiring, security, desktop app, CI and release | `app/`, `core/`, `components/`, `ui/`, `lib/`, `test/`, the layer folders | `domain/`, `application/`, `infrastructure/`, `interfaces/`, `http/mod.rs`, `auth.rs`, `git_shim.rs`, `shell.rs`, `composition.rs`, startup files; `src-tauri/`, `.github/` |

## Shared seams

Any team may change these, but **Platform reviews the change**, because they are contracts or are shared by every team:

- Wire types and the API client: `web/src/core/types.ts`, `web/src/core/api.ts`.
- The router and middleware: `src/http/mod.rs`.
- Ports: `src/application/ports.rs`. A new port goes through Platform.
- Security paths: `auth.rs`, `git_shim.rs`, `shell.rs`, `src/terminal/` (see [SECURITY.md](../../SECURITY.md)).
- The settings page shell. Each team owns its own section of the schema-driven settings form.

## Placement calls

- `src/changes/sync_chat.rs` (the agent helping with a sync) belongs to Tasks & publishing, and Assistant reviews it.
- `templates/astro-starter/` belongs to Sites & onboarding, except its `integrations/orso/` bridge, which belongs to Editing along with `packages/astro/`.

## Every team's definition of done

A change to a team's area isn't finished until:

1. The tests for its level pass ([testing.md](testing.md)), and so do the checks in [verification.md](verification.md).
2. The help articles for that area match the product. Run the `finding-help-docs-drift` skill. Growth & docs owns the homepage, but the feature team flags anything there that's out of date.

## New modules

A new `web/src/modules/<name>/` or `src/<name>/` gets an `AGENTS.md`, and a line in the owning team's block in CODEOWNERS, in the same PR.

## With fewer people

- 4 teams: merge Review into Tasks & publishing (call it Workflow), and Sites into Platform.
- 3 teams: Editing + Assistant, Workflow, Platform.

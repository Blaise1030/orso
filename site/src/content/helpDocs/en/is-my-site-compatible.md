---
title: Is my site compatible?
description: Check what an existing site needs before you use it with orso.
category: existing-site
order: 1
---

An existing site works in orso once it meets a few requirements. orso needs no code in your site: its settings live in an `orso.yml` at the repo root. Use this checklist before you start.

## Must have

| Requirement | Why |
| --- | --- |
| The site is on GitHub and you have write access | orso clones, pushes and opens pull requests |
| The default branch is `main` | Changes, sync and publishing all work against `main` |
| A `dev` script in `package.json` that starts the dev server, or a `dev` command in `orso.yml` | orso starts the dev server for the live preview |

## Needed for each feature

| Requirement | Unlocks |
| --- | --- |
| Nothing: orso adds its preview bridge to every page it previews | Picking elements, comments on the canvas, page errors and the address bar |
| `content` in `orso.yml` ([how](/help/orso-yml-content/)) | The Content tab, with editable entries |
| A `DESIGN.md` at the repo root | The Design tab |
| A deploy that records GitHub deployments with an `environment_url` | Preview and **Open live site** links |
| An `orso.yml` ([how](/help/configure-orso-yml/)), if you use pnpm or yarn or the site isn't at the repo root | The right install and dev commands |

## Optional

- `prLabels` in `orso.yml` sets the labels on pull requests orso opens, and open pull requests with those labels show in the Tasks menu. The default is `[orso]`. Use `[]` for none.
- Pull request preview builds with `ORSO_PREVIEW=1` (never in production) let orso take review screenshots without a screen-sharing prompt.
- Push access to create an `orso-review-assets` branch lets orso attach screenshots to review comments. orso deletes the branch when no open task needs it, and you can delete it at any time.

## The dev command

When `dev` is not set in `orso.yml`, orso picks the command from your `package.json`: Next.js and Nuxt sites get their own, and any other site gets `npm run dev -- --port {port} --host {host} --ignore-lock`. Set `dev` only when that doesn't fit. See [orso.yml: project settings](/help/orso-yml-project/).

## Next step

The easiest way to meet these requirements is [Set up your site with the agent skill](/help/set-up-with-the-agent-skill/). If you would rather make the changes yourself, see [Set up your site by hand](/help/set-up-by-hand/).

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
| The site is a Git repository whose `origin` is on GitHub, and you have write access | orso pushes and opens pull requests. A site without a GitHub `origin` still opens, but only on your Mac: you can't share or publish it from orso |
| A site with no GitHub `origin` has a `main` branch. A site cloned from GitHub can use another default branch, such as `master` | Changes, sync and publishing all work against the default branch |
| A `dev` script in `package.json` that starts the dev server, or a `dev` command in `orso.yml` | orso starts the dev server for the live preview |

## Needed for each feature

| Requirement | Unlocks |
| --- | --- |
| Nothing: orso adds its preview bridge to every page it previews | Picking elements, page errors and the address bar |
| `content` in `orso.yml` ([how](/help/orso-yml-content/)) | The Content tab, with editable entries |
| A `DESIGN.md` at the repo root (**Create design** in the Design tab adds one) | Design settings in the Design tab |
| A deploy that records GitHub deployments with an `environment_url` | **Open deployed preview** links, and the preview and live site in Reviews |
| An `orso.yml` ([how](/help/configure-orso-yml/)), if you use pnpm or yarn or the site isn't at the repo root | The right install and dev commands |

## Optional

- `prLabels` in `orso.yml` sets the labels on pull requests orso opens, and open pull requests with those labels show in the **Drafts** list. The default is `[orso]`. Use `[]` for none.
- Push access to create an `orso-review-assets` branch lets orso attach screenshots to review comments. orso deletes the branch when no open draft needs it, and you can delete it at any time.

## The dev command

When `dev` is not set in `orso.yml`, orso picks the command from your `package.json`: Next.js and Nuxt sites get their own, and any other site gets `npm run dev -- --port {port} --host {host} --ignore-lock`. Set `dev` when that doesn't fit: `--ignore-lock` is an Astro option, so SvelteKit, 11ty and other Vite sites need their own `dev` without it. See [orso.yml: project settings](/help/orso-yml-project/).

## Next step

The easiest way to meet these requirements is [Set up your site with the agent skill](/help/set-up-with-the-agent-skill/). If you would rather make the changes yourself, see [Set up your site by hand](/help/set-up-by-hand/).

---
title: The preview is blank or broken
description: Fix a preview that won't load, or loads without styles.
category: troubleshooting
order: 4
---

## The preview never loads

- **Install failed.** When you open a project, orso installs the site's dependencies first. If the install fails, the preview can't start. Check the message orso shows, and make sure `orso.yml` ([Configure orso.yml](/help/configure-orso-yml/)) uses the right install command if you use pnpm or yarn.
- **No `dev` script.** The site's `package.json` needs a `dev` script that starts the dev server, or a `dev` command in `orso.yml`. That command must contain `{port}`.
- **The site isn't at the repo root.** Set `root` in `orso.yml` to the folder that holds the site's `package.json`.

## The page loads without styles, or links go to the wrong place

orso serves your site's preview at the root of its own address, so plain links like `/about/` work. If styles or links break only in orso, look for settings left over from an older orso:

- a `base` in your framework config read from `PUBLIC_BASE`;
- a link helper that adds `BASE_URL` or strips a `/preview/{id}` prefix.

Remove them. See [Set up your site by hand](/help/set-up-by-hand/) for the current setup.

## The preview doesn't update when I edit

Remove any `vite.server.hmr` block left over from an older orso, so live updates reach the preview the way your dev server sends them. Reloading the preview shows your latest saved edits in the meantime.

## I can't pick elements on the page

orso adds its preview bridge to every page it previews, so you don't need to set anything up. It goes right after the page's `<head>` tag, so check that:

- the page has a `<head>` tag (Astro layouts do);
- the site doesn't send a `Content-Security-Policy` that blocks inline scripts while it runs in development.

![The home page headline outlined in blue while picking an element](../../../assets/helpDocs/preview-not-loading/pick-an-element.webp)

## The page shows an error

orso shows build and page errors over the preview. Read the message: it usually names the file and line. You can ask the assistant to fix it: "fix the error shown in the preview".

![A crashed dev server: the error, with Restart dev server and Fix this with your assistant](../../../assets/helpDocs/preview-not-loading/preview-stopped.webp)

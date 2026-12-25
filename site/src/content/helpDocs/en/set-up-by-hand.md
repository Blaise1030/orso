---
title: Set up your site by hand
description: The manual steps to make an existing site work with orso.
category: existing-site
order: 3
---

If you prefer not to use [the agent skill](/help/set-up-with-the-agent-skill/), these are the steps it would take. Do them on a new branch. Your site's code doesn't change: orso is set up by one file, `orso.yml`. (Running `orso init` also adds agent skills and a schema file, but nothing your site builds with.)

## 1. Add `orso.yml`

Put an `orso.yml` at the repo root. Start with `content`, which tells orso what the Content tab shows:

```yaml
content:
  - name: posts
    label: Posts
    path: src/content/posts
    pattern: "*.md"
    fields:
      - { name: title, type: string }
      - { name: body, type: rich-text }
```

Every key is in [orso.yml: content](/help/orso-yml-content/). Without `content`, the Content tab is empty. See [Make your content collections editable](/help/make-collections-editable/).

## 2. Change commands only if you need to

orso picks the dev command from your `package.json`. Add `dev`, `install` or `root` only when the defaults don't fit, such as with pnpm or a site in a subfolder. See [Configure orso.yml](/help/configure-orso-yml/).

orso previews your site at the root of its own address, so links that start with `/` work as written. If your live site itself needs a `base` (for example a site served from a subpath), keep it. The preview still opens at `/`, so type the base path in the preview's address bar.

You don't add a script for the preview tools. orso adds its preview bridge to every page it previews, which lets you pick elements, see page errors and use the address bar.

## 3. Add `DESIGN.md`

Put a `DESIGN.md` at the repo root. It holds your colours, fonts and spacing in YAML front matter, followed by a short description of the look.

## 4. Check it

Open the repo in orso. It installs your packages and starts the dev server itself. The preview should load, and the Content tab should list your collections. If it doesn't, see [The preview is blank or broken](/help/preview-not-loading/).

## Coming from an older orso?

Older versions of orso asked you to copy an integration into your site. Your site no longer needs it. Remove:

- orso's integration folder under `integrations/`, its entry in your config's integrations, and its runtime packages (`yaml`, `js-yaml`, `jsonc-parser`, `linkedom`) if nothing else uses them;
- an `orso-astro` dependency and any script that syncs it;
- the orso loaders in your content config: switch them back to your framework's own, and describe the same collections in `content` in `orso.yml`;
- settings left over for the preview: a `base` read from `PUBLIC_BASE`, a `vite.server.hmr` block read from `ORSO_DEV_PORT` or `ORSO_PROXY_PORT`, and any link helper that adds `import.meta.env.BASE_URL`.

The page checks that ran after `npm run build` were part of that code and are gone with it.

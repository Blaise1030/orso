---
title: Set up your site by hand
description: The manual steps to make an existing site work with orso.
category: existing-site
order: 3
---

If you prefer not to use [the agent skill](/help/set-up-with-the-agent-skill/), these are the steps it would take. Do them on a new branch. Your site's code doesn't change: orso is set up by one file, `orso.yml`.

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

## 2. Set `dev` only if you need to

orso picks the dev command from your `package.json`. Add `dev`, `install` or `root` only when the defaults don't fit, such as with pnpm or a site in a subfolder. See [Configure orso.yml](/help/configure-orso-yml/).

orso previews your site at the root of its own address, so links that start with `/` work as written. If your live site itself needs a `base` (for example a site served from a subpath), keep it. The preview still opens at `/`.

You don't add a script for the preview tools. orso adds its preview bridge to every page it previews, which lets you pick elements, comment on the canvas, see page errors and use the address bar.

## 3. Add `DESIGN.md`

Put a `DESIGN.md` at the repo root. It holds your colours, fonts and spacing in YAML front matter, followed by a short description of the look.

## 4. Check it

Run the dev server, then open the repo in orso. The preview should load, and the Content tab should list your collections. If it doesn't, see [The preview is blank or broken](/help/preview-not-loading/).

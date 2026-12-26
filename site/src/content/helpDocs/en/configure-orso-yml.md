---
title: Configure orso.yml
description: Tell orso how to install and run your site when the defaults don't fit.
category: existing-site
order: 5
---
By default, orso runs `npm install --no-audit --no-fund --no-progress` and the dev command picked from your `package.json` (`npm run dev -- --port {port} --host {host} --ignore-lock` unless it is a Next.js or Nuxt site) at the root of your repo. Add an `orso.yml` at the repo root when your site needs something else. See [Is my site compatible?](/help/is-my-site-compatible/) for the full checklist.

You don't have to write the file yourself. Open **Settings** for the project: every field below has a form with its help text and default, and the YAML is one click away if you'd rather edit it directly. Saving writes `orso.yml`.

![The Settings tab: a form with site folder, install command and dev command, and a YAML button at the top](../../../assets/helpDocs/configure-orso-yml/settings-tab.webp)

## Example

```yaml
# yaml-language-server: $schema=./schemas/orso.schema.json
root: site
installDir: .
install: pnpm install
dev: pnpm dev --port {port} --host {host}
prLabels:
  - orso
  - content
```

The first line is a comment that points editors such as VS Code at orso's schema, so they complete field names and flag bad values as you type. orso writes it, with the schema at `schemas/orso.schema.json`, when it sets up a repo. Keep it if you edit the file by hand.

## Fields

Every field is optional.

| Field        | What it does                                     | Default                                 |
| ------------ | ------------------------------------------------ | --------------------------------------- |
| `root`       | The folder that holds the site's `package.json`  | `.`                                     |
| `installDir` | Where to run the install command                 | The repo root                           |
| `install`    | The install command                              | `npm install --no-audit --no-fund --no-progress` |
| `dev`        | The dev server command. It must contain `{port}` | Picked from `package.json` |
| `prLabels`   | Labels added to pull requests orso opens; open pull requests with these labels show in the **Drafts** list | `[orso]`. Use `[]` for none             |
| `mergeMethod` | How **Publish** merges a draft: `squash` adds the whole draft as one commit, `merge` keeps each saved step as its own commit | `squash` |
| `content`    | Collections, single files and sidebar groups orso shows in the Content tab, with their fields, list view, filename template, and preview link | None: the Content tab is empty until you add it |
| `contentMerge` | When `true`, saves keep keys that are not in the schema. When `false`, saves rewrite the document from the schema | `true` |
| `components` | Reusable field definitions that fields in `content` refer to by name | None |
| `media`      | The folder uploads are saved in (`input`, from the repo root) and the path entries store for them (`output`). See [Media](/help/media/) | Uploads go to `src/assets/<collection>/<entry>/` |

To define collections and reusable fields, see [Define content structures in orso.yml](/help/define-content-structures/).

## Still have an orso.json?

Older projects kept these settings in `orso.json`. orso still reads it when there is no `orso.yml`, and keeps saving to it, so nothing breaks. To switch, open **Settings** for the project and choose **Convert to orso.yml**. orso turns the settings into YAML; choose **Save** to write `orso.yml` in place of `orso.json`. You can also rename the file yourself: JSON is valid YAML, so it works as it is. Don't keep both files, because orso ignores `orso.json` once `orso.yml` exists.

## When you need it

- You want the Content tab to show your content. Add `content` ([how](/help/orso-yml-content/)).
- You use pnpm, yarn or bun, or the dev command orso picks doesn't fit.
- Your site is in a subfolder, as in a monorepo.
- You want different labels on orso's pull requests, so reviewers can filter them.

For every key, its default and more examples, see the [orso.yml reference](/help/orso-yml-overview/).

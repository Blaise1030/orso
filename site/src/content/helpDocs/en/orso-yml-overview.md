---
title: orso.yml overview
description: Where orso.yml lives, how to edit it, a complete example and every top-level key, with links to the full reference.
category: orso-yml
order: 1
---

`orso.yml` tells orso how to run your site and what your editors can change. It sits at the root of your repository, next to `.git`. Every key is optional, and a key you leave out gets its default. The file itself is not: until the project has one, it shows **Needs setup** and orso doesn't start your site.

Older projects keep the same settings in `orso.json`. orso reads `orso.json` only when there is no `orso.yml`, and once `orso.yml` exists it ignores `orso.json`. A new project always gets `orso.yml`.

The file stays at the repo root even when your site is in a subfolder. In that case, set `root` to the folder that holds the site's `package.json`. Each `path` in `content` is then read from inside that folder. `installDir`, the `input` folder of `media` and [some translation folders](/help/orso-yml-localization/#one-file-per-language) are still read from the repo root.

## Edit it

Open **Settings** from the tab menu at the top left of the project. You can edit the file two ways, and switch between them at any time:

- **Form** shows the main keys, with a short help line and the default where there is one. Fill in a field and orso writes the YAML for you.
- **YAML** shows the file as text, with comments and layout kept as you wrote them.

![The Settings tab showing orso.yml as text, with Form, YAML, Discard and Save at the top](../../../assets/helpDocs/orso-yml-overview/edit-the-file.webp)

For help, choose **Ask assistant** in the header. It puts a request in the chat with any problems and unsaved edits, for you to finish and send. The **?** button opens this article.

Choose **Save** to write the file. Like any other edit, it is saved on a draft. If you are on the live site, orso starts a draft for it.

orso checks the file as you type:

- A problem is marked at its key, in the form and in the YAML view. The header counts them, such as **2 problems**.
- **Save** stays off until the problems are fixed. Some checks, such as whether a folder exists, run only when you choose **Save**.
- If the file on disk has an error that stops your site, a banner says the dev server won't start until it is fixed. A bad `mergeMethod` or `prLabels` value doesn't stop the site: orso uses the default until you fix it.

Keys orso doesn't know are kept when you save, and orso ignores them. The exception is a few small objects, such as `commit`, `settings.commit`, `operations`, `create`, the object forms of `filename` and `view.node`, and a field's `pattern`, `list` and `collapsible`: there the form flags an unknown key as a problem.

### Convert to orso.yml

If the project still uses `orso.json`, the header shows **Convert to orso.yml**. Choose it and orso turns your settings into YAML. Choose **Save** to write `orso.yml` and remove `orso.json` in one step. The button is off while the file has problems.

## A complete example

This file shows a blog in a `site` folder, with translated posts, one settings file, a shared SEO field group, an uploads folder and commit messages.

```yaml
# yaml-language-server: $schema=./schemas/orso.schema.json
root: site
installDir: site
install: pnpm install
dev: pnpm dev --port {port} --host {host}

i18n:
  locales: [en, fr]
  default: en

media:
  input: site/public/uploads
  output: /uploads

components:
  seo:
    type: object
    fields:
      - { name: title, type: string }
      - { name: description, type: text }

content:
  - name: posts
    label: Posts
    type: collection
    path: src/content/posts
    pattern: "*.md"
    i18n: true
    preview: /blog/{slug}/
    fields:
      - { name: title, type: string, required: true }
      - { name: date, type: date, required: true }
      - { name: cover, type: image }
      - { name: seo, component: seo }
      - { name: body, type: rich-text }
    view:
      fields: [title, date]
      primary: title
      default: { sort: date, order: desc }
  - name: site
    label: Site settings
    type: file
    path: src/data/site.json
    fields:
      - { name: name, type: string, required: true }
      - { name: tagline, type: string }

commit:
  templates:
    create: "Add {path}"
    update: "Update {path}"
    delete: "Delete {path}"
```

The first line is a comment that points editors such as VS Code at orso's schema, so they complete key names and flag bad values as you type. orso writes it, and the schema file, when it sets up a repo that has no `orso.yml`. Keep it if you edit the file by hand.

## Top-level keys

| Key | What it does | Article |
| --- | --- | --- |
| `$schema` | Points editors at the schema, in `orso.json`. orso keeps it and ignores it | This page |
| `root` | The folder that holds the site's `package.json` | [Project](/help/orso-yml-project/) |
| `installDir` | The folder the install command runs in | [Project](/help/orso-yml-project/) |
| `install` | The command that installs your site's packages | [Project](/help/orso-yml-project/) |
| `dev` | The command that starts your site's dev server | [Project](/help/orso-yml-project/) |
| `mergeMethod` | How **Publish** merges a draft: `squash` or `merge` | [Settings](/help/orso-yml-settings/) |
| `prLabels` | Labels on the pull requests orso opens, and which pull requests the **Drafts** list and **Reviews** show | [Settings](/help/orso-yml-settings/) |
| `content` | The collections, single files and sidebar groups in the Content tab | [Content](/help/orso-yml-content/) and [Fields](/help/orso-yml-fields/) |
| `components` | Field groups you define once and reuse by name | [Components](/help/orso-yml-components/) |
| `contentMerge` | Whether saves keep keys your fields don't describe | [Settings](/help/orso-yml-settings/) |
| `i18n` | Your site's languages | [Localization](/help/orso-yml-localization/) |
| `media` | Where uploads are saved and the path entries store for them | [Media](/help/orso-yml-media/) |
| `settings` | The Pages CMS spelling of `commit` and `contentMerge` | [Settings](/help/orso-yml-settings/) |
| `commit` | Commit message templates for content saves | [Settings](/help/orso-yml-settings/) |

Most projects only need `content` and `media`. Add `root` and `installDir` when your site is in a subfolder, and `install` and `dev` when it doesn't use npm.

## Coming from Pages CMS

orso reads the Pages CMS spellings it supports, so much of a `.pages.yml` works as it is:

- `settings.commit` and `settings.content.merge`.
- `items` for the entries of a group.
- `media` as a folder name, an `input` and `output` pair, or a list of named libraries.
- `options.values`, `options.multiple`, `options.collection` and `options.format` on a field, and `options.media` to pick a library.
- `commit.identity`, which orso accepts and ignores: it always commits as you.

One default differs. Pages CMS drops keys your fields don't describe unless `settings.content.merge` is on. orso keeps them unless you turn `contentMerge` off.

Other Pages CMS keys, such as `actions` or `settings.cache`, are kept in the file but do nothing in orso.

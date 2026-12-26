---
title: Translate content into other languages
description: Keep one file per language, or language keys inside one file; switch language in the editor and start a missing file translation from the default language.
category: existing-site
order: 7
---

orso can edit a collection whose entries are translated into several languages, with each language in its own file. Writers open an entry, pick a language from the language menu, and see which translations exist. A missing translation starts as a copy of the default language, ready to translate. To set up collections first, see [Define content structures in orso.yml](/help/define-content-structures/).

## List your languages

Add `i18n` at the top level of `orso.yml` with the language codes your site uses. `default` is the language new entries are written in and translations are copied from. Without it, the first language in the list is the default.

```yaml
i18n:
  default: en
  locales: [en, fr, de]
```

## Translate a collection

Give each translated collection its own `i18n`. It says how the files for each language are named.

```yaml
content:
  - name: pages
    path: src/content/pages
    pattern: "*.md"
    i18n:
      scheme: files
      path:
        type: filename
        position: suffix
```

With this setup, `about.md` is the English page and `about.fr.md` is its French translation. The entry list shows `about` once.

`i18n: true` is short for the setup above. A collection can also list its own `locales` and `default` in place of the site's.

## Choose where translations live

`path.type` is `filename` (the language is in the file name) or `folder` (each language has its own folder). `path.position` sets where it goes:

| `type` | `position` | French file for `about.md` |
|---|---|---|
| `filename` | `suffix` (default) | `about.fr.md` |
| `filename` | `prefix` | `fr.about.md` |
| `folder` | `collection` (default) | `src/content/pages/fr/about.md` |
| `folder` | `root` | `fr/src/content/pages/about.md` |
| `folder` | `parent` | a `fr` folder beside the file, for example `guides/fr/about.md` |
| `folder` | `custom` | the folder named by `template`, for example `src/content/{locale}/pages` |

`path.separator` sets what joins the language and the name for `filename` (default `.`). `path.default` is `omit` (the default language uses the plain name, `about.md`) or `explicit` (it carries the language too, `about.en.md` or `en/about.md`).

With `omit`, a new entry can't have a name that reads as a translation. With `separator: "-"`, for example, `news-fr` is refused, because orso would read it as the French translation of `news`.

## Switch language and add a translation

1. Open an entry in the **Content** tab.
2. Click the language button next to the entry's name. Each language shows ✓ when its file exists and – when it doesn't.
3. Pick a language with ✓ to edit that file. Saving writes only that language's file.
4. Pick a language with – to create it. orso copies the default language's file, saves it on your draft, and opens it so you can translate it.

![The language menu: EN and FR have files, and DE offers to create one from EN](../../../assets/helpDocs/translate-content/language-menu.webp)

![The French version of an entry open in the Content tab](../../../assets/helpDocs/translate-content/a-translation.webp)

Like any edit, a translation goes on a draft. On the live site, orso starts one for you, named after the entry.

Delete and rename act on the default language's file, so they're offered only while it's open. Rename or delete the other languages' files in your code editor or with the assistant.

## Translate fields inside one file

When every language should live in the same file, set `scheme: fields` and mark the fields that differ per language with `localized: true`. Shared fields (a price, a publish flag) omit it and are edited once.

```yaml
content:
  - name: products
    path: content/products
    pattern: "*.md"
    i18n:
      scheme: fields
    fields:
      - name: title
        type: string
        localized: true
      - name: price
        type: number
```

The file stores `title: { en: Red mug, fr: Mug rouge }` and a single `price`. Switching language in the editor changes only the localized fields; saving writes every language together. orso refuses a save when a required localized field has no value in one of the languages. Fields are required unless you set `required: false`.

Do not put `localized: true` inside another localized field, object or list — mark only one level. The Markdown body cannot be localized inside one file; use `scheme: files` for translated bodies.

![A product whose three languages live in one file, all ticked in the language menu](../../../assets/helpDocs/translate-content/fields-in-one-file.webp)

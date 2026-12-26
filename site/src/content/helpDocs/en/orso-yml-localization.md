---
title: Localization
description: Set your site's languages with i18n, choose how each collection stores translations, and see how rename and delete treat them.
category: orso-yml
order: 6
---

The `i18n` key tells orso which languages your content is written in. Set the languages once at the top level of `orso.yml`, then turn translation on for each collection that needs it. This page lists the keys. For the steps in the editor, see [Translate content into other languages](/help/translate-content/).

## Declare your languages in `i18n`

```yaml
i18n:
  locales: [en, fr, pt-BR]
  default: en
```

| Key | What it does |
|---|---|
| `locales` | The language codes your site uses. Required, with at least one code. A code is two or three letters, optionally followed by parts joined with `-` or `_`, such as `en`, `fr` or `pt-BR`. Each code may appear once. |
| `default` | The language new entries are written in and translations are copied from. It must be one of `locales`. Without it, the first code in `locales` is the default. |

The top-level `i18n` translates nothing on its own. It gives the languages that translated collections use.

## Turn on translation for a collection

Add `i18n` to a collection in `content`. Only a collection can be translated: orso refuses `i18n` on a `file` or a `group`.

```yaml
content:
  - name: pages
    path: src/content/pages
    pattern: "*.md"
    i18n: true
```

`i18n: true` stores one file per language, named like `about.fr.md`. Give an object to choose more:

| Key | What it does |
|---|---|
| `scheme` | `files` (the default): one file per language. `fields`: every language inside one file. |
| `locales` | This collection's languages, in place of the top-level ones. |
| `default` | This collection's default language, in place of the top-level one. |
| `path` | Where each language's file lives, with `scheme: files`. See below. |

A collection needs languages from somewhere: its own `locales`, or the top-level `i18n`. If it lists its own `locales` but no `default`, the top-level `default` must be among them.

```yaml
content:
  - name: docs
    path: src/content/docs
    pattern: "*.md"
    i18n:
      locales: [en, de]
      default: en
```

## One file per language

With `scheme: files`, each language has its own copy of the entry. `path` says how the copies are named.

| Key | What it does |
|---|---|
| `path.type` | `filename` (the default): the language is in the file name. `folder`: each language has its own folder. |
| `path.position` | Where the language goes. For `filename`: `suffix` (the default) or `prefix`. For `folder`: `collection` (the default), `root`, `parent` or `custom`. |
| `path.separator` | For `filename`, what joins the language and the name. Defaults to `.`. It can't be empty or contain `/` or `\`. |
| `path.default` | `omit` (the default): the default language's file has the plain name. `explicit`: it carries its language code too. |
| `path.template` | For `position: custom`, the folder of each language's files. It must contain `{locale}`. |

Here is where the French file of `about.md` goes in a collection at `src/content/pages`:

| `type` | `position` | French file |
|---|---|---|
| `filename` | `suffix` | `src/content/pages/about.fr.md` |
| `filename` | `prefix` | `src/content/pages/fr.about.md` |
| `folder` | `collection` | `src/content/pages/fr/about.md` |
| `folder` | `root` | `fr/src/content/pages/about.md` |
| `folder` | `parent` | a `fr` folder beside the file, such as `src/content/pages/guides/fr/intro.md` |
| `folder` | `custom` | the folder named by `template`, such as `src/content/{locale}/pages` |

```yaml
content:
  - name: blog
    path: src/content/blog
    pattern: "*.md"
    i18n:
      scheme: files
      path:
        type: folder
        position: custom
        template: "src/content/{locale}/blog"
        default: explicit
```

With `position: root` or `custom`, the folder is read from the repo root, even when `root` is set. For a site in `site`, write `template: "site/src/content/{locale}/blog"`.

The entry list shows each entry once, whatever languages it has.

![The language menu: EN and FR have files, and DE offers to create one from EN](../../../assets/helpDocs/translate-content/language-menu.webp)

## Every language in one file

With `scheme: fields`, each entry stays one file. Mark the fields whose value differs per language with `localized: true`. Fields without it are shared by every language and edited once.

```yaml
content:
  - name: products
    path: src/content/products
    pattern: "*.yml"
    i18n:
      scheme: fields
    fields:
      - { name: title, type: string, localized: true }
      - { name: price, type: number }
```

A localized field is stored as a map from language to value:

```yaml
title:
  en: Red mug
  fr: Mug rouge
price: 12
```

- `localized: true` on an `object` stores one object per language. On a list, it stores one list per language.
- Mark only one level. orso refuses a `localized` field inside another localized field, object or list.
- orso refuses `localized` in a collection whose `scheme` is not `fields`.
- The Markdown body can't be localized inside one file. Use `scheme: files` to translate bodies.
- A localized field must have a value in every language before you can save, unless it sets `required: false`. With `required: true`, an empty value counts as missing too.
- A field that still holds one plain value, from before you marked it `localized`, opens as the default language's value. orso stores it as a map when you edit that field and save.

![A product whose three languages live in one file, all ticked in the language menu](../../../assets/helpDocs/translate-content/fields-in-one-file.webp)

## Rename, delete and file paths

With `scheme: files`, every language's file is worked out from the entry's name in the default language, using the `path` rules above.

- New entries are created in the default language. Add the other languages from the language menu in the editor, which copies the default language's file.
- Rename and delete act on the default language's file, including when `path.default` is `explicit` (`about.en.md`). They are offered only while that language is open. orso doesn't rename or delete the other languages' files, so change those in your code editor or with the assistant.
- With `path.default: omit`, orso refuses a new name that would read as a translation of another entry. With `separator: "-"`, for example, `news-fr` is refused, because it would be the French file of `news`.
- orso matches the longest language code first, so `about.pt-BR.md` is read as `pt-BR`, not `pt`.
- orso refuses a path or template that leads into `.git` or another version-control folder.

With `scheme: fields`, there is one file per entry, so rename and delete work as in any collection. The editor stays on the language you were editing after a rename.

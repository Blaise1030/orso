---
title: Text and code fields
description: Give writers a multi-line box for longer text, and a highlighted editor for code.
category: existing-site
order: 8
---

Two field types in `orso.yml` hold longer text than a one-line `string`.

## Text

A `text` field is edited in a box that grows as you type. Press Enter to start a new line. The line breaks are kept when you save, so a summary or an address keeps its shape.

```yaml
fields:
  - { name: summary, type: text }
```

![A Summary text field holding two lines](../../../assets/helpDocs/orso-yml-fields/text.webp)

## Code

A `code` field is edited in a code editor with line numbers and syntax colours. Name the language with `language`:

```yaml
fields:
  - { name: css, type: code, language: css }
```

![A Css code field with line numbers and coloured code](../../../assets/helpDocs/orso-yml-fields/code.webp)

orso colours `css`, `scss`, `html`, `javascript`, `typescript`, `json`, `yaml`, `markdown`, `python`, `rust`, `xml`, `astro`, `vue` and `svelte`. Short forms such as `js`, `ts` and `md` work too. Any other language, or none, shows the code as plain text.

A config written for Pages CMS names the language in `options.format` instead. orso reads that the same way:

```yaml
fields:
  - name: script
    type: code
    options:
      format: javascript
```

When a field sets both, `language` wins.

Both types save plain strings, so your site reads them as it would any other text. Add `readonly: true` to show a field without letting writers change it. See [Define content structures in orso.yml](/help/define-content-structures/) for the rest of the field types.

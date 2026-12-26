---
title: Fields
description: Every field type you can use in orso.yml, the keys all fields share, and the options each type takes.
category: orso-yml
order: 3
---

A field is one value in an entry, such as a title, a date or a cover image. You list fields under `fields` on a collection or file in `content` (see [Content](/help/orso-yml-content/)), or inside a reusable definition in `components` (see [Components](/help/orso-yml-components/)). Each field becomes one input in the entry form.

```yaml
fields:
  - { name: title, type: string, required: true }
  - { name: date, type: date }
  - { name: draft, type: boolean }
  - { name: body, type: rich-text }
```

## Keys every field takes

| Key | What it does |
|---|---|
| `name` | The key the value is stored under in the file. A field without a `name` is skipped. A field named `body` is the Markdown body, not a frontmatter key. The form never shows a field with that name, even in a data file or inside an `object`. |
| `type` | The kind of input. See the types below. Set `type` or `component`, never both. |
| `component` | The name of a reusable definition in the top-level `components`, used instead of `type`. A `label` or `required` here overrides the component's own, and `required: false` works only here, not in the component. `readonly`, `hidden`, `list` and `localized` work here too; other keys belong in the component. |
| `label` | The text shown above the input. Defaults to the field name, made readable. A top-level `title` shows as **Display title**. |
| `description` | Help text shown under the label. |
| `required` | Left out, the value must be in the file but may be empty. `true` also refuses an empty text; on a list, it refuses empty items but not an empty list, so set `min: 1` for that. `false` makes the field optional. |
| `pattern` | A regular expression a text value must match before orso saves it. Write it as a string, or as `{ regex, message }` to show your own message. An optional field left empty is not checked. Lookahead, lookbehind and backreferences are not supported. |
| `hidden` | `true` leaves the field out of the form. Its value stays in the file when the entry is saved. |
| `readonly` | `true` shows the field greyed out, with every field inside it. A save that changes it is refused. With `list` or `multiple`, only the saved items are locked and writers can add more; use `type: array` to lock the whole list. |
| `default` | The value a new entry or a new list item starts with. The entry list also shows it for entries that leave the field out. orso never writes it into existing entries. |
| `list` | `true` lets writers add, remove and reorder several values. See [Lists](#lists). |
| `localized` | `true` stores one value per language. See [Localization](/help/orso-yml-localization/). |

```yaml
fields:
  - name: sku
    label: Product code
    type: string
    description: Two capital letters, a dash and three digits.
    required: true
    pattern:
      regex: "^[A-Z]{2}-[0-9]{3}$"
      message: Use two capital letters, a dash and three digits
  - { name: legacyId, type: number, hidden: true }
  - { name: createdAt, type: date, readonly: true }
  - { name: status, type: select, values: [draft, live], default: draft }
```

## Lists

Add `list: true` to any field, and the value is saved as a list of that field. Give `list` an object to set limits:

```yaml
fields:
  - name: faq
    type: object
    list:
      min: 1
      max: 5
      collapsible:
        collapsed: true
        summary: "{index}. {fields.question}"
    fields:
      - { name: question, type: string }
      - { name: answer, type: text }
```

- `min` and `max` are the fewest and most items. A save outside them is refused.
- `default` is the list a new entry starts with.
- `collapsible: true` shows each item as a card that opens and closes. Write it as an object to set more. `collapsed: true` starts the cards closed. `summary` is the text on each card, with `{index}` for its position (from 1) and `{fields.name}` for one of its fields. Use `{value}` for an item that isn't an object.

`list` is the same as `type: array` with the field as `items`.

![A FAQ list shown as numbered cards, each with a question and an answer, and an Add item button](../../../assets/helpDocs/orso-yml-fields/lists.webp)

## Field types

### `string`

One line of text.

```yaml
fields:
  - { name: title, type: string }
```

![A one-line title field](../../../assets/helpDocs/orso-yml-fields/string.webp)

### `text`

Several lines of text, in a box that grows as you type. The line breaks are kept. It is saved as a plain string.

```yaml
fields:
  - { name: summary, type: text }
```

![A summary field holding two lines](../../../assets/helpDocs/orso-yml-fields/text.webp)

### `rich-text`

The Markdown body of a `markdown` or `mdx` entry, edited in the entry's **Content** tab, beside **Form**. Only a field named `body` can use it. orso refuses `rich-text` on any other field.

```yaml
fields:
  - { name: body, type: rich-text }
```

![A blog post's text open in the editor on its Content tab](../../../assets/helpDocs/edit-blog-posts-and-collections/content-entry.webp)

### `number`

A number input. The value is saved as a number, not as text.

```yaml
fields:
  - { name: price, type: number }
```

![A price field holding 24](../../../assets/helpDocs/orso-yml-fields/number.webp)

### `boolean`

A checkbox, saved as `true` or `false`.

```yaml
fields:
  - { name: featured, type: boolean }
```

![A ticked Featured checkbox](../../../assets/helpDocs/orso-yml-fields/boolean.webp)

### `date`

A date picker. The value is saved as text in `YYYY-MM-DD` form. A new entry starts with today's date, unless the field sets `required: false`.

```yaml
fields:
  - { name: date, type: date, required: true }
```

![A date field with a calendar icon](../../../assets/helpDocs/orso-yml-fields/date.webp)

### `literal`

A fixed value that writers see but can't change. It is the first item of `values`, and a new entry starts with it, unless the field sets `required: false`. Write it as text: put a number in quotes.

```yaml
fields:
  - { name: layout, type: literal, values: [post] }
```

![A Layout value shown as plain text](../../../assets/helpDocs/orso-yml-fields/literal.webp)

### `enum`

A dropdown of the choices in `values`. The chosen value is saved as text, so put numbers, `true` and `false` in quotes in `values`. A new entry starts with the first value, unless the field sets `required: false`; then the dropdown also offers **Not set**. Add `multiple: true` to let writers choose several; the value is then saved as a list.

```yaml
fields:
  - { name: size, type: enum, values: [small, medium, large] }
```

![A Size dropdown set to medium](../../../assets/helpDocs/orso-yml-fields/enum.webp)

### `select`

The same as `enum`. Use whichever name you prefer.

```yaml
fields:
  - { name: tags, type: select, values: [news, guide, release], multiple: true }
```

![A Tags dropdown with news and guide chosen](../../../assets/helpDocs/orso-yml-fields/select.webp)

### `array`

A list of values. `items` is the field each item uses. `min`, `max` and `collapsible` work as on `list`. A list of `string` or `text` items is edited as tags, where a comma starts a new tag, and a list of `enum` or `select` items as one dropdown where you pick several. Neither shows cards, so `collapsible` does nothing there.

```yaml
fields:
  - name: links
    type: array
    max: 3
    items:
      type: object
      fields:
        - { name: label, type: string }
        - { name: url, type: string }
```

![A list of links, each with a label and an address, and an Add item button](../../../assets/helpDocs/orso-yml-fields/array.webp)

### `object`

A group of fields saved together under one key. List them in `fields`.

```yaml
fields:
  - name: seo
    type: object
    fields:
      - { name: title, type: string }
      - { name: description, type: text }
```

![A group with a title and a description inside](../../../assets/helpDocs/orso-yml-fields/object.webp)

### `union`

One object that can take one of several shapes. Writers pick a shape, and the form shows that shape's fields. List the shapes in `blocks`, each with a `name`, an optional `label` and its `fields`. Without `blocks`, each entry in `fields` is one shape: an `object` field named for it.

The name of the chosen shape is saved under `type`. Set `discriminator` to save it under another key.

```yaml
fields:
  - name: hero
    type: union
    discriminator: kind
    blocks:
      - name: image
        fields:
          - { name: src, type: image }
      - name: video
        fields:
          - { name: url, type: string }
```

Each shape needs a name. A shape in `blocks` without one is an error, and the Content tab shows it instead of your content. No two shapes may share a name, and no shape may have a field named like the discriminator. If one of these two rules is broken, orso shows the field read-only with the reason, and the rest of the entry stays editable.

![A Hero field set to the image shape, with that shape's fields below](../../../assets/helpDocs/orso-yml-fields/union.webp)

### `reference`

A dropdown of the entries in another collection, named by `collection`. The entry's id is saved, which is its file name without the extension. Add `multiple: true` to choose several. A save that names an entry that doesn't exist is refused. If orso can't list that collection, the field is a text box for the id.

```yaml
fields:
  - { name: author, type: reference, collection: authors }
```

![An Author dropdown set to one entry](../../../assets/helpDocs/orso-yml-fields/reference.webp)

### `image`

An image you upload or drop in: PNG, JPEG, WebP or GIF, up to 10 MiB each. orso asks for its alt text, then saves the image's path. If the same object has a field named like the image with `Alt` (`coverImage` and `coverAlt`, or `photo` and `photoAlt`), the alt text is saved there too. With a media library set up, **Choose existing** picks a file already uploaded.

Uploads and **Choose existing** always use the first media library. `options.media: false` hides **Choose existing**. See [Media](/help/orso-yml-media/).

```yaml
fields:
  - { name: coverImage, type: image }
  - { name: coverAlt, type: string }
```

![An image field showing its picture, with Choose existing below](../../../assets/helpDocs/orso-yml-fields/image.webp)

### `block`

A list of sections that each take one of several shapes, such as a page built from a hero, a quote and a gallery. List the shapes in `blocks`, each with a `name`, an optional `label` and its `fields`. Each item is saved as an object whose `type` is the shape's name, so don't name a field in a shape `type`. `min`, `max` and `collapsible` work as on `list`.

```yaml
fields:
  - name: sections
    type: block
    blocks:
      - name: hero
        label: Hero
        fields:
          - { name: heading, type: string }
      - name: quote
        fields:
          - { name: text, type: text }
          - { name: author, type: string }
```

![A list of sections, each with its own shape and fields](../../../assets/helpDocs/orso-yml-fields/block.webp)

### `code`

A code editor with line numbers and syntax colours. Name the language with `language`, such as `css`, `html`, `javascript`, `typescript`, `json`, `yaml` or `markdown`. Any other language shows as plain text. See [Text and code fields](/help/text-and-code-fields/) for the full list.

```yaml
fields:
  - { name: styles, type: code, language: css }
```

![A code field with line numbers and coloured code](../../../assets/helpDocs/orso-yml-fields/code.webp)

### `color`

A colour picker next to a text box. The picker writes a colour like `#1a2b3c`. The text box takes any value you type. It is saved as text.

```yaml
fields:
  - { name: accent, type: color }
```

![A colour swatch next to a box with its hex value](../../../assets/helpDocs/orso-yml-fields/color.webp)

### `file`

A text box with the file's path, and a button to upload a file. With a media library set up, the upload goes to that library, and **Choose existing** picks a file already in it. The library's allowed file types limit what you can pick. `options.media` names the library, or `false` hides the upload and **Choose existing** buttons. See [Media](/help/orso-yml-media/).

```yaml
fields:
  - name: brochure
    type: file
    options:
      media: documents
```

![A file field with a path box, Choose File and Choose existing](../../../assets/helpDocs/orso-yml-fields/file.webp)

### `uuid`

A text box with a **New id** button that fills in a random id. A new entry starts with one, unless the field sets `required: false`.

```yaml
fields:
  - { name: id, type: uuid, readonly: true }
```

![An id field with a New id button](../../../assets/helpDocs/orso-yml-fields/uuid.webp)

## Unknown types

orso keeps a field whose `type` it doesn't know. The value stays in the file, and the form shows it read-only with "Read only: unknown field type" followed by the type name, so the rest of the entry can still be edited. This lets you keep fields that another tool reads. In the form, orso gives such a field the type `unsupported`; you don't write that type yourself.

## Pages CMS spellings

orso reads a config written for Pages CMS:

- `list` on a field, as above. It is the same as `type: array` with the field as `items`.
- `options` holding a type's settings: `values` and `multiple` for `select`, `collection` and `multiple` for `reference`, and `format` for `code` (the same as `language`). `options.media` picks a library for `file`, and `false` turns off **Choose existing** for `image` and `file`.

When a field sets both the flat key and the `options` key, the flat key wins.

```yaml
fields:
  - name: tags
    type: select
    options:
      values: [news, guide, release]
      multiple: true
  - name: author
    type: reference
    options:
      collection: authors
  - name: script
    type: code
    options:
      format: javascript
```

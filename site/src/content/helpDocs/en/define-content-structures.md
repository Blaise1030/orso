---
title: Define content structures in orso.yml
description: Define collections, single files and reusable fields with content and components in orso.yml.
category: existing-site
order: 6
---

Besides install and dev settings, `orso.yml` can describe your content itself: which collections and single files orso shows in the Content tab, which fields each entry has, and how the entry list is sorted and searched. The Content tab shows only what `content` lists. When it is empty or missing, the Content tab is empty. For the other `orso.yml` fields, see [Configure orso.yml](/help/configure-orso-yml/).

## Define a collection

Add a `content` list at the top level of `orso.yml`. Paths are relative to the folder named by `root`.

```yaml
# yaml-language-server: $schema=./schemas/orso.schema.json
root: site
content:
  - name: posts
    label: Posts
    type: collection
    path: src/content/posts
    pattern: "*.md"
    kind: markdown
    fields:
      - { name: title, type: string, required: true }
      - { name: date, type: date, required: true }
      - { name: body, type: rich-text }
    view:
      fields: [title, date]
      primary: title
      default: { sort: date, order: desc }
```

There are three kinds of node:

| `type`       | What it is                                                        |
| ------------ | ----------------------------------------------------------------- |
| `collection` | Many files in `path` matching `pattern` (the default)              |
| `file`       | One data or text file at `path`, opened straight in the editor. For one Markdown page, see [Content](/help/orso-yml-content/#content-collections-files-and-groups) |
| `group`      | A heading in the Content sidebar that nests other nodes in `items` (or `content`) |

A collection needs a `name` (unique across the whole list, groups included) and a `path`. `kind` is worked out from `pattern` when you leave it out. It is one of:

| `kind`     | Files                                   | Pattern               |
| ---------- | --------------------------------------- | --------------------- |
| `markdown` | Markdown with frontmatter                | `*.md`                |
| `mdx`      | MDX with frontmatter                     | `*.mdx`               |
| `json`     | JSON data                                | `*.json`              |
| `yaml`     | YAML data                                | `*.yml` or `*.yaml`   |
| `toml`     | TOML data                                | `*.toml`              |
| `datagrid` | A CSV table                              | `*.csv`               |
| `code`     | Any text file, edited as plain text      | `*.` and the file's extension; set `kind` yourself |
| `raw`      | The same as `code`                       | `*.` and the file's extension; set `kind` yourself |

A JSON, YAML, TOML or CSV collection can also name a single file as its pattern, such as `pattern: "team.json"`. Each field needs a `name` and a `type` such as `string`, `text`, `number`, `boolean`, `date`, `select`, `image`, `reference`, `array` or `object`. A field named `body` with type `rich-text` is the Markdown body. The optional `view` chooses the fields the entry list can be sorted and filtered by, the field shown as an entry's name (`primary`), and how the list is first sorted.

A group has a `name`, an optional `label`, and its nodes under `items`, the name Pages CMS uses, or `content`. Use one of the two. A group has no `path` or `fields`, and groups can nest inside groups. In the Content sidebar the label is a heading that folds its collections away when you click it.

```yaml
content:
  - name: docs
    label: Docs
    type: group
    items:
      - { name: guides, label: Guides, path: src/content/guides }
      - { name: reference, label: Reference, path: src/content/reference }
```

Defining a structure does not create any files. Add entries afterwards in the Content tab.

![The Content sidebar, with collections that open to show their entries and a Site group below them](../../../assets/helpDocs/define-content-structures/collections.webp)

## A list in one file

Some sites keep many items in one file, such as a team list in `team.json`. Add `list: true` and the file's `kind` to a JSON, YAML or CSV file, and orso treats the file as a list of items, each with the fields you give. A CSV file (`datagrid`) is always a list.

```yaml
content:
  - name: team
    label: Team
    type: file
    path: src/data/team.json
    kind: json
    list: true
    fields:
      - { name: name, type: string, required: true }
      - { name: role, type: string }
```

![A team list open in the Content tab: each person has a Name, a Role and a Remove button](../../../assets/helpDocs/define-content-structures/a-list-in-one-file.webp)

## Folders as a tree

For a collection kept in nested folders, set `view.layout: tree`. The Content tab shows the folders, which you can fold, and lists the entries inside them. A tree lists files in nested folders unless you set `subfolders: false`.

```yaml
content:
  - name: docs
    path: src/content/docs
    pattern: "*.md"
    view:
      layout: tree
      node: index.md
      foldersFirst: true
```

`node` names the file that stands for its folder, so choosing a folder opens it. `foldersFirst: true` lists folders before entries.

![The Content sidebar with a Guides collection whose folders open to show the entries inside](../../../assets/helpDocs/define-content-structures/folders-as-a-tree.webp)

## Check what writers enter

These rules apply to every field, including fields inside an `object`, list items and blocks. orso checks them when a writer saves; if one fails, the message shows under that field and nothing is saved.

- `required: true` means the field must be filled in. An empty text counts as missing. A field without `required` must be present but may be empty; `required: false` makes it optional.
- `pattern` is a regular expression the value must match. Write it as `pattern: "^[A-Z]{2}-[0-9]{3}$"`, or as `pattern: { regex: "^[A-Z]{2}-[0-9]{3}$", message: "Use two capital letters, a dash and three digits" }` to show your own message. An optional field left empty is not checked. Lookahead, lookbehind and backreferences are not supported: orso refuses a configuration that uses them, and names the field.
- `hidden: true` leaves the field out of the form. Its value stays in the file when the entry is saved, even with `contentMerge: false`.

![An empty Display title outlined in red, with the message "title: required" under it](../../../assets/helpDocs/define-content-structures/check-what-writers-enter.webp)

## Let writers add several

Add `list: true` to any field and writers can add, remove and reorder as many as they like. The value is saved as a list. Give `list` an object to set limits and show the items as cards:

```yaml
- name: faq
  label: FAQ
  type: object
  list:
    min: 1
    max: 3
    collapsible:
      collapsed: true
      summary: "{index}. {fields.question}"
  fields:
    - name: question
      type: string
    - name: answer
      type: text
```

- `min` and `max` are the fewest and most items. The form won't remove the last allowed item or add one past the limit, and a save outside them is refused.
- `collapsible` shows each item as a card that opens and closes. `collapsed: true` starts them closed; `summary` is the text on each card, with `{index}` for its position (from 1) and `{fields.name}` for one of its fields. New items open so they can be filled in.
- Drag an item by its handle to move it, or focus the handle and press Alt+Up or Alt+Down.

`list` is the same as `type: array` with the field as `items`; orso reads both, and `min`, `max` and `collapsible` work on an `array` field too.

![A FAQ list shown as numbered cards, each with a question and an answer, and an Add item button](../../../assets/helpDocs/orso-yml-fields/lists.webp)

## Choices and references

A `select` field takes its choices in `values`, and a `reference` field takes the collection to pick from in `collection`. Add `multiple: true` to either to let writers choose several; the value is saved as a list. You can also write these the Pages CMS way, inside `options`:

```yaml
- name: tags
  type: select
  options:
    values: [news, guide, release]
    multiple: true
- name: author
  type: reference
  options:
    collection: authors
```

A `code` field's `options.format` is the same as `language`.

![An Author dropdown and a Topics dropdown with two topics chosen](../../../assets/helpDocs/define-content-structures/choices-and-references.webp)

## Read-only fields

Add `readonly: true` to a field that editors should see but not change, such as a publish date or an id set by another tool:

```yaml
fields:
  - { name: date, type: date, readonly: true }
  - name: seo
    type: object
    fields:
      - { name: canonical, type: string, readonly: true }
```

The entry form shows the field greyed out, whatever its type. On an `object`, a list or a block, every field inside it is read-only too, and `readonly: true` works the same on a field that uses a component. With `list` or `multiple`, only the saved items are locked: writers can still add new ones. Use `type: array` to lock the whole list. If a save tries to change a read-only value anyway, orso refuses it with "date is read-only" (naming the field) and leaves the file as it was. The value can still be changed by editing the file directly.

In a new entry, list item or block, a read-only field starts with its `default`, or the usual starting value for its type, and the form doesn't let writers change it. A list item that holds a read-only value can't be removed or moved, and neither can an item above it, because the items below would shift up a place. A block that holds one can't be switched to another type. Items below the last one holding a read-only value, and blocks whose read-only fields are empty, can still be removed or switched.

![A read-only Display title, greyed out, above a date that can be edited](../../../assets/helpDocs/define-content-structures/read-only-field.webp)

## Icons and the create button

Give any collection, file or group an `icon` to show next to its name in the Content sidebar. Use a [Hugeicons](https://hugeicons.com/icons) name in PascalCase, as Pages CMS does: `News01`, `Image01`, `Calendar03`. A name Hugeicons does not have shows the default icon instead. On a collection, `create.label` changes the text of the **New entry** button.

```yaml
content:
  - name: newsletters
    label: Newsletters
    path: src/content/newsletters
    icon: News01
    create:
      label: Add a newsletter
  - name: media
    label: Media
    type: group
    icon: Image01
    items:
      - { name: photos, label: Photos, path: src/content/photos }
```

## Reuse fields with components

If the same group of fields turns up in several collections — SEO fields are the usual case — define it once in the top-level `components` object, then refer to it from any field list. A component is just a field definition with a name of its own, most often an `object` with nested `fields`.

```yaml
components:
  seo:
    type: object
    label: SEO
    fields:
      - { name: title, type: string }
      - { name: description, type: text }
content:
  - name: posts
    path: src/content/posts
    pattern: "*.md"
    kind: markdown
    fields:
      - { name: title, type: string, required: true }
      - { name: seo, component: seo }
```

When orso loads the collection, it expands each `component` reference into the fields it names, so the entry form shows the SEO title and description as if you had written them inline. A `label` or `required` on the referring field overrides the component's own, so one component can be optional in one collection and required in another.

Rules orso checks when it saves:

- A field sets exactly one of `type` or `component`, never both.
- The named component must exist in `components`. An unknown name is an error, not a silent skip.
- Components must not refer to themselves, directly or in a circle.
- Each value in `components` must be a field definition object.

![A Search engines group in the entry form, with a search title and a search description](../../../assets/helpDocs/orso-yml-components/component-in-form.webp)

## Commit messages

Each save in the Content tab is a commit. To choose how those commits are worded, add `commit` with a template for each action: `create`, `update`, `delete` and `rename`.

```yaml
commit:
  templates:
    create: "content: add {filename}"
    update: "content: update {filename}"
    delete: "content: remove {filename}"
    rename: "content: rename {oldFilename} to {newFilename}"
  allowCustomMessage: true
```

Templates can use `{action}`, `{path}`, `{filename}`, `{name}` (the collection), `{owner}`, `{repo}`, `{branch}`, `{userName}` and `{userEmail}`, and for a rename `{oldPath}`, `{newPath}`, `{oldFilename}` and `{newFilename}`. An action without a template keeps orso's own message.

`allowCustomMessage: true` adds a **Commit message (optional)** box above **Save**, so writers can word a save themselves. It is off by default.

You can also put `commit` on one collection or file in `content`. Its settings override the matching top-level ones for that node only.

## Edit the structure in Settings

You do not have to write this YAML by hand. Open **Settings** for the project. In the **Form** view, the **Content** section adds collections, files and groups and edits their fields and entry list, and the **Components** section holds reusable definitions. The same form sets the filename template, exclude list, subfolders, format, frontmatter delimiters, list mode, create/rename/delete, the sidebar icon, the create button's label, and a preview link such as `/blog/{slug}/`. Saving writes `content` and `components` back to `orso.yml`, and the Content tab reloads. Prefer typing? Switch the settings to the YAML view and edit the file there.

![A collection open in the Settings form, with its label, type, path, pattern and preview path](../../../assets/helpDocs/define-content-structures/edit-in-settings.webp)

**Keep unknown keys** (`contentMerge`, on by default) leaves keys that are not in the schema in the file when you save. Turn it off to rewrite each entry from the schema only.

If you do edit `orso.yml` by hand, keep the `# yaml-language-server` comment on the first line. orso writes it when it sets up a repo and puts the schema at `schemas/orso.schema.json`, so editors such as VS Code complete field names and flag bad values (an unknown `kind`, a group with a path, a field with both `type` and `component`) while you type. orso still checks the rules a schema cannot express, such as duplicate names and component circles, and reports them when the file is saved.

For every key, its default and more examples, see the [orso.yml reference](/help/orso-yml-overview/).

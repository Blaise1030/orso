---
title: "orso.yml: content"
description: Every key of content in orso.yml, for collections, single files and groups, with defaults and examples.
category: orso-yml
order: 2
---

`content` lists what the Content tab shows: collections, single files, and groups that put them under a heading in the sidebar. Each item is a node. orso builds the Content tab from `orso.yml` alone, whatever framework your site uses. When `content` is missing or empty, the Content tab shows **No content collections**, with a link to this article and an **Ask the agent to set it up** button.

If `content` has a mistake, the Content tab shows the error. Paths are relative to the folder named by `root` (see [Project settings](/help/orso-yml-project/)).

```yaml
content:
  - name: posts
    label: Posts
    path: src/content/posts
    pattern: "*.md"
    fields:
      - { name: title, type: string }
      - { name: body, type: rich-text }
  - name: site
    label: Site settings
    type: file
    path: src/data/site.json
    fields:
      - { name: title, type: string }
```

## `content`: collections, files and groups

| `type`       | What it is |
| ------------ | ---------- |
| `collection` | Many files in the folder `path` that match `pattern`. This is the default. |
| `file`       | The one file at `path`. Choosing it in the sidebar opens it straight in the editor. Markdown and MDX files don't work here (see below). |
| `group`      | A heading in the Content sidebar over other nodes. It has no files of its own. |

A single file can't be created, renamed or deleted from the Content tab. It can only be edited.

For a single Markdown or MDX page, use a collection with `singleton: true` whose `name` is the file name: `name: about` opens `about.md` in `path`.

A group lists its nodes under `items`, the name Pages CMS uses, or under `content`. Use one of the two. A group may set only `name`, `label`, `icon` and `items` (or `content`). Groups can nest inside groups. Clicking a group's heading folds its nodes away.

```yaml
content:
  - name: docs
    label: Docs
    type: group
    icon: Folder01
    items:
      - { name: guides, label: Guides, path: src/content/guides }
      - { name: reference, label: Reference, path: src/content/reference }
```

![The Content sidebar, with collections that open to show their entries and a Site group below them](../../../assets/helpDocs/define-content-structures/collections.webp)

## Node keys

| Key | Type | Default | What it does |
| --- | ---- | ------- | ------------ |
| `name` | string | required | Id of the node, used in links. Must be unique across the whole list, groups included. |
| `label` | string | `name`, made readable | Text in the Content sidebar. `blog-posts` shows as **Blog posts**. |
| `type` | `collection`, `file` or `group` | `collection` | What the node is (see above). |
| `path` | string | required | The folder (collection) or file (file). A group must not have one. |
| `pattern` | string | from `kind` | Which files in `path` are entries, such as `*.md`. Collections only. |
| `kind` | string | from `pattern` or `path` | The file format (see below). |
| `format` | string | from `kind` | How the file is read and written, when it differs from the usual way for its `kind`. |
| `delimiters` | string or pair of strings | `---` | Markers around the frontmatter. A string opens and closes; `["<open>", "<close>"]` sets each. |
| `subfolders` | boolean | `false` (`true` for a tree) | List files in nested folders too. |
| `exclude` | list of strings | none | File names, or paths inside the collection, to leave out, such as `README.md`. |
| `list` | boolean | `false` | The file holds a list of items. JSON, YAML and CSV only, and you must write out `kind` or `format`. |
| `singleton` | boolean | `false` | Treat a collection as one entry, named after the collection. |
| `filename` | string or object | none | How new entries are named (see below). |
| `view` | object | none | Names, sorting, filters, search and layout of the entry list (see below). |
| `operations` | object | all on | Turn creating, renaming or deleting off (see below). |
| `icon` | string | per type | Sidebar icon (see below). |
| `create` | object | none | `create.label` is the text of the new-entry button. |
| `fields` | list | none | The fields of each entry. See [Fields](/help/orso-yml-fields/). |
| `i18n` | `true` or object | none | Translate the collection. See [Localization](/help/orso-yml-localization/). |
| `preview` | string | none | The site page an entry is shown on, such as `/blog/{slug}/`. `{slug}` is the entry's id; `{primary}`, `{year}`, `{month}`, `{day}` and top-level fields such as `{title}` work too. |
| `commit` | object | top-level `commit` | Commit messages for this node only. See [Settings](/help/orso-yml-settings/). |

A field named `body` with type `rich-text` is the Markdown body of a `markdown` or `mdx` entry. It is kept out of the frontmatter and edited in the entry's **Content** tab.

## File formats

When you leave out `kind`, orso works it out from the extension in `pattern`, or in `path` for a single file. An extension it doesn't know counts as `markdown`, so for other text files set `kind: code` or `kind: raw` yourself. When you leave out `pattern`, orso uses the one in the last column.

| `kind` | Files | Inferred from | Default `pattern` |
| ------ | ----- | ------------- | ----------------- |
| `markdown` | Markdown with frontmatter | `.md` (and anything unknown) | `*.md` |
| `mdx` | MDX with frontmatter | `.mdx` | `*.mdx` |
| `json` | JSON data | `.json` | `*.json` |
| `yaml` | YAML data | `.yml` or `.yaml` | `*.yml` |
| `toml` | TOML data | `.toml` | `*.toml` |
| `datagrid` | A CSV table, always a list | `.csv` | `*.csv` |
| `code` | Any text file, edited as plain text | set it yourself | `*.txt` |
| `raw` | The same as `code` | set it yourself | `*.txt` |

Every value in a CSV file is text. Give its fields a text type such as `string`, `date` or `select`: orso refuses to save a `number` or `boolean` field read from CSV.

`pattern` must fit the `kind`:

- `markdown` takes `*.md` only, and `mdx` takes `*.mdx` only. Neither takes a single file name.
- `json`, `yaml`, `toml` and `datagrid` take their glob, or one file name such as `team.json`.
- `code` and `raw` take `*.` and any extension, or one file name.
- `**/` in front, such as `**/*.md`, works only with `subfolders` on.

`format` names the way a file is read and written: `yaml-frontmatter`, `json-frontmatter`, `toml-frontmatter`, `yaml`, `json`, `toml`, `datagrid`, `code` or `raw`. The frontmatter formats are for `markdown` (or `mdx`). Set `format` without `kind` and orso uses the kind it implies. If you set both, they must agree.

```yaml
content:
  - name: notes
    path: src/content/notes
    pattern: "*.md"
    format: toml-frontmatter
    delimiters: "+++"
  - name: team
    type: file
    path: src/data/team.yml
    kind: yaml
    list: true
    fields:
      - { name: name, type: string }
      - { name: role, type: string }
```

## Filenames

An entry's id is its file name without the extension. With `subfolders` on, the id includes the folders, such as `2026/hello`. Without `filename`, writers type the name of a new Markdown, MDX or YAML entry in the **Slug** box, which starts as `untitled`. Names use lowercase letters, digits and single hyphens, up to 100 characters.

The form has no **Slug** box for JSON, TOML, CSV, `code` and `raw` entries, for files with `list: true`, or when the collection has a field named `slug`. New entries there are named `untitled`, `untitled-2` and so on, and can't be renamed in the form, so give those collections a `filename`.

`filename` names new entries from a template instead. A string is the template, and writers can't edit the name. An object also sets when they can.

| Key | Type | Default | What it does |
| --- | ---- | ------- | ------------ |
| `template` | string | required | The file name, built from the tokens below. |
| `field` | `false`, `create` or `true` | `false` | `false` fills the name from the template, and writers can't change it. `create` lets them change it while creating. `true` lets them change it while creating and editing. |

Tokens in the template:

- `{primary}` or `{slug}`: the `view.primary` field, or else the first of `title`, `name` and `label` that has a value, made URL-safe.
- `{year}`, `{month}`, `{day}`, `{hour}`, `{minute}`, `{second}`: the time the entry is created, in UTC when `field` is `false`.
- `{fields.title}`, or just `{title}`: the value of that field, made URL-safe.

The extension from `pattern` is added for you, so leave it out. A template with `/` puts the entry in folders, which needs `subfolders` on. A `/` at the start names the entry from the collection's folder, whichever folder **New entry** was used from. With `field: false`, entries can't be renamed.

With `create` or `true`, the **Slug** box is filled once, when the new entry opens. It doesn't follow the title as it is typed, so `{primary}` starts as `untitled`.

```yaml
content:
  - name: posts
    path: src/content/posts
    pattern: "*.md"
    filename:
      template: "{year}-{month}-{day}-{primary}"
      field: create
```

## Views

`view` sets how a collection's entries are listed.

| Key | Type | Default | What it does |
| --- | ---- | ------- | ------------ |
| `layout` | `list` or `tree` | `list` | `tree` shows nested folders, which you can fold. |
| `fields` | list of strings | none | Fields you can sort and filter the list by. Without it, you can sort by entry name only. Dotted paths such as `author.name` reach into objects. |
| `primary` | string | `title` if listed in `fields`, else the entry name | The field shown as the entry's name in the list. A tree shows file names instead. |
| `sort` | list of strings | `fields` | Which of `fields` are offered under **Sort by** in the **Sort and filter** menu. |
| `search` | list of strings | `fields` plus the entry name | What the **Filter content** box matches. Needs `fields`; without it, only entry names match. |
| `default.sort` | string | `primary` | The field the list is sorted by when it opens. |
| `default.order` | `asc` or `desc` | `asc` | The order it is sorted in. |
| `node` | string or object | none | Tree only: the file that stands for its folder, such as `index.md`. |
| `node.filename` | string | required in the object | The same file name, when you also set `hideDirs`. |
| `node.hideDirs` | `nodes`, `others` or `all` | none | Tree only: folders to leave out. `nodes` hides folders that have the node file and shows that file as an entry. `others` hides folders without one. `all` hides every folder. |
| `foldersFirst` | boolean | `false` | Tree only: list folders before entries. |

Without `fields`, the list is sorted by entry name, A to Z unless `default.order` is `desc`. A tree has no **Sort and filter** menu.

![The Sort and filter menu, with Sort by, Date and Author](../../../assets/helpDocs/orso-yml-content/sort-and-filter.webp)

```yaml
content:
  - name: posts
    path: src/content/posts
    view:
      fields: [title, date, author.name]
      primary: title
      search: [title]
      default: { sort: date, order: desc }
```

A tree lists entries from nested folders unless you set `subfolders: false`. It sorts folders and entries by name. With `node`, choosing a folder opens its node file. Nothing else inside a folder left out by `hideDirs` is listed. Each folder row has its own button for a new entry inside that folder.

```yaml
content:
  - name: docs
    path: src/content/docs
    pattern: "*.md"
    view:
      layout: tree
      node: { filename: index.md, hideDirs: nodes }
      foldersFirst: true
```

![A collection shown as a tree, with folders that open to show the entries inside](../../../assets/helpDocs/define-content-structures/folders-as-a-tree.webp)

## Operations

`operations` turns off actions writers have on a collection's entries. Missing keys stay on.

| Key | Type | Default | What it does |
| --- | ---- | ------- | ------------ |
| `create` | boolean | `true` | Allow new entries. When off, the new-entry button is turned off. |
| `rename` | boolean | `true` | Allow renaming entries. |
| `delete` | boolean | `true` | Allow deleting entries. |

orso refuses a blocked action even if it is asked for another way.

```yaml
content:
  - name: authors
    path: src/content/authors
    operations:
      create: true
      rename: false
      delete: false
```

## Icons and create labels

| Key | Type | Default | What it does |
| --- | ---- | ------- | ------------ |
| `icon` | string | a folder (collection), a file (file) or none (group) | A [Hugeicons](https://hugeicons.com/icons) name shown next to the node in the sidebar. Works on collections, files and groups. |
| `create.label` | string | `New entry` | Text of the new-entry button of a collection. |

Write the icon name in PascalCase, as Pages CMS does: `News01`, `Image01`, `Calendar03`. The kebab-case name (`news-01`) works too. A name Hugeicons doesn't have shows the default icon.

```yaml
content:
  - name: newsletters
    label: Newsletters
    path: src/content/newsletters
    icon: News01
    create:
      label: Add a newsletter
```

## Read-only content

You can let writers see content without changing it:

- Turn off `create`, `rename` and `delete` in `operations` to stop entries being added, renamed or removed. Writers can still edit them.
- Add `readonly: true` to a field to show it greyed out. orso refuses a save that changes it. With `list` or `multiple`, writers can still add items. See [Fields](/help/orso-yml-fields/).
- A field whose `type` orso doesn't know keeps its value and shows read-only. The rest of the entry stays editable.
- A field with `type: unsupported` makes the whole collection read-only, unless the field sets `required: false`.

For the reusable fields a node can use, see [Components](/help/orso-yml-components/).

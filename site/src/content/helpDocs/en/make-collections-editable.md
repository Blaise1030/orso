---
title: Make your content collections editable
description: Describe your collections in orso.yml so they appear in the Content tab.
category: existing-site
order: 4
---

The Content tab shows what `content` in `orso.yml` lists, and nothing else. Add each collection you want to edit as a node. For editing entries, see [Edit blog posts and other collections](/help/edit-blog-posts-and-collections/).

## Describe a collection

```yaml
content:
  - name: blog
    label: Blog
    path: src/content/blog
    pattern: "*.md"
    fields:
      - { name: title, type: string }
      - { name: pubDate, type: date }
      - { name: body, type: rich-text }
```

## Rules

- `pattern` picks the files. Use `*.md`, `*.mdx` or `*.json`, or another format listed in [orso.yml: content](/help/orso-yml-content/).
- For a single settings file, use `type: file` with the file's `path`. It can be JSON, YAML, TOML or CSV. A single Markdown file opens read-only.
- To edit entries kept in nested folders, such as docs grouped by section, give the collection a tree layout (below).

## Collections with folders

```yaml
content:
  - name: docs
    path: src/content/docs
    pattern: "*.md"
    view:
      layout: tree
```

The Content tab then shows the folders, which you can fold, and lists the entries inside them. See [Define content structures in orso.yml](/help/define-content-structures/).

![The Content sidebar with a Guides collection whose folders open to show the entries inside](../../../assets/helpDocs/define-content-structures/folders-as-a-tree.webp)

## How fields appear

orso builds the editing form from the `fields` you list. Each field gets an input that suits its type, such as text, dates, numbers, lists or images. The body of a Markdown file opens in the rich-text editor.

![A blog post's form, with its slug, title, summary, date and cover image](../../../assets/helpDocs/edit-blog-posts-and-collections/fields.webp)

## Open the right page in the preview

To show an entry's page next to the editor, set `preview` on the collection, with `{slug}` standing for the entry:

```yaml
content:
  - name: blog
    path: src/content/blog
    preview: /blog/{slug}/
```

Keep the `fields` from above on the same collection.

Open an entry, then choose **Show preview beside the editor**, the two-column icon at the top right of the editor. Choose it again (**Hide preview**) to close the preview.

![A blog post in the editor with its page previewed on the right](../../../assets/helpDocs/make-collections-editable/preview-beside-the-editor.webp)

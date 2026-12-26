---
title: Edit blog posts and other collections
description: Create, edit and delete entries in the Content tab.
category: editing-content
order: 1
---

The **Content** tab lists your site's content collections, such as blog posts.

## Edit an entry

1. Open the **Content** tab and choose a collection in the sidebar. Its entries open under it.
2. Choose an entry. It opens on the right, and the sidebar stays open so you can go straight to another one. Its fields are on the **Form** tab, its text on the **Content** tab, and its earlier versions on the **History** tab.
3. Make your edits.
4. Choose **Save**. Edits aren't saved automatically, and the preview updates after you save. Choose **Discard** to throw your edits away.

To see the page while you edit, choose **Show preview beside the editor**. The button is there when the collection has a [`preview` path](/help/make-collections-editable/) in `orso.yml`.

![A blog post open in the Content tab: the collections on the left, its text in the editor, and the Form, Content and History tabs at the top right](../../../assets/helpDocs/edit-blog-posts-and-collections/content-entry.webp)

To find an entry, type in **Filter content**. The **Sort and filter** button under it changes the order and shows only entries with the values you pick, such as drafts.

![The Sort and filter menu, with Sort by, Date and Author](../../../assets/helpDocs/orso-yml-content/sort-and-filter.webp)

If you're on the live site, saving starts a draft named after the entry and keeps your edits there. See [Edit your first page](/help/edit-your-first-page/).

## Fields

The form is built from the collection's schema, so each field gets the right kind of input:

- **Text** for titles and descriptions
- **Dates** for publish dates
- **References** for fields that point to another entry, such as a post's categories
- **Lists** for things like tags
- **Images** for covers and other pictures (see [Add images](/help/add-images/))

Required fields are marked, and orso tells you if a value doesn't fit the schema.

![A blog post's form, with its slug, title, summary, date and cover image](../../../assets/helpDocs/edit-blog-posts-and-collections/fields.webp)

## The body

The body is Markdown, edited in a rich-text editor. Use it for headings, lists, links, quotes, code and images. Select text to format it, or type `/` to add a block. MDX files, and Markdown the editor can't represent, such as HTML, open as raw text instead.

![The menu that opens when you type / in the body, listing headings, lists, a quote and a code block](../../../assets/helpDocs/edit-blog-posts-and-collections/add-a-block.webp)

## Create or delete an entry

Choose **New entry** under the collection to add one. To delete one, open it and choose **Delete**, the bin icon at the top. An entry's **Slug** is its file name, and it becomes part of the page's URL, so choose a short, readable one. An entry that others refer to can't be deleted until you remove those references.

![An open entry with the bin icon at the top marked, and New entry under its collection on the left](../../../assets/helpDocs/edit-blog-posts-and-collections/create-or-delete.webp)

## Read-only collections

A collection marked read-only can be viewed but not edited in the Content tab, and you can ask the assistant to edit its files. A single file (`type: file` in `orso.yml`) is read-only when it's Markdown or MDX, or when orso doesn't know its format. A collection is read-only when it has a required field with `type: unsupported`. See [Make your content collections editable](/help/make-collections-editable/).

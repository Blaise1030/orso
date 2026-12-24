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

To see the page while you edit, choose **Show preview beside the editor**.

![A blog post open in the Content tab: the body in the rich-text editor, and its fields, such as slug, title, date and cover image, on the right](../../../assets/helpDocs/edit-blog-posts-and-collections/content-entry.png)

To find an entry, type in **Filter content**. The **Sort and filter** button under it changes the order and shows only entries with the values you pick, such as drafts.

If you're on the live site, orso asks you to create a task first. See [Edit your first page](/help/edit-your-first-page/).

## Fields

The form is built from the collection's schema, so each field gets the right kind of input:

- **Text** for titles and descriptions
- **Dates** for publish dates
- **References** for fields that point to another entry, such as a post's categories
- **Lists** for things like tags
- **Images** for covers and other pictures (see [Add images](/help/add-images/))

Required fields are marked, and orso tells you if a value doesn't fit the schema.

## The body

The body is Markdown, edited in a rich-text editor. Use it for headings, lists, links, quotes, code and images. Headings become the "On this page" links on help articles and the table of contents on blog posts.

## Create or delete an entry

Choose **New entry** under the collection to add one. To delete one, open it and choose **Delete**, the bin icon at the top. The entry's ID is its file name, and it becomes part of the page's URL, so choose a short, readable one.

## Read-only collections

A collection marked read-only can be viewed but not edited in the Content tab, and you can ask the assistant to edit its files. A collection is read-only when its entry in `content` in `orso.yml` has no `fields`, uses a file format orso can't edit, or has a required field of a type orso doesn't support. See [Make your content collections editable](/help/make-collections-editable/).

---
title: Media
description: Choose the folders uploaded files are saved in, and which types each field accepts.
category: existing-site
order: 9
---
By default, orso saves an image you upload next to its entry, in `src/assets/<collection>/<entry>/`, and links it with a path relative to the entry. On an Astro site, Astro then optimises it when it builds your site.

Set `media` in `orso.yml` to save uploads in shared folders instead, the way Pages CMS does.

## Set up a media folder

```yaml
media:
  input: public/uploads
  output: /uploads
```

- `input` is the folder the files are saved in. It's relative to the repo root, even when `root` points at a subfolder. For a site in `site/`, write `input: site/public/uploads`.
- `output` is the path (or full URL) your site serves that folder at. Entries store `output` followed by the file name, such as `/uploads/team.png`.

A folder name on its own is short for the same name in both places: `media: uploads` means `input: uploads` and `output: /uploads`. Slashes at the start or end of `input`, and at the end of `output`, are ignored.

Files in an Astro site's `public/` folder are served as they are, so `public/uploads` with `/uploads` works without any other setup.

## Several libraries

Use a list when different fields need different folders or file types. Each library needs a unique `name`:

```yaml
media:
  - name: images
    label: Images
    input: public/images
    output: /images
    categories: [image]
    rename: safe
  - name: docs
    label: Documents
    input: public/docs
    output: /docs
    categories: [document]
    rename: false
```

- `categories` limits types (`image`, `document`, `video`, `audio`, `compressed`, `code`, `font`, `spreadsheet`). `extensions` (for example `[pdf, png]`) overrides them. With neither set, only images are accepted. Images you upload must be PNG, JPEG, WebP or GIF, whatever the library allows.
- `rename`: `false` keeps the original name (the default), `safe` (or `true`) makes it URL-safe, `random` gives a unique name.

A file field picks a library with `options.media`, or hides browse/upload with `false`:

```yaml
- name: brochure
  type: file
  options:
    media: docs
- name: link
  type: file
  options:
    media: false
```

Fields without `options.media` use the first library. Image fields always upload to the first library; on an image field, `options.media: false` only hides the **Choose existing** button under the upload box.

## What happens when you upload

- Names follow the library's `rename`. If the folder already has that name, orso adds `-2`, `-3` and so on. It never replaces a file.
- An image's extension follows what the file really is, so a WebP named `photo.gif` is saved as `photo.webp`.
- Spaces and other special characters in the name are encoded in the link, such as `/uploads/My%20photo.png`.
- The file is saved on your draft, in one commit.

The editor shows saved files from the media folders, and Preview shows them as your site serves them.

## Browse the media folder

With `media` set, **Media** appears at the top of the Content sidebar. It shows the files in the first library with thumbnails, folder by folder.

![The Media view, with five pictures as thumbnails and an Upload button](../../../assets/helpDocs/media/browse-the-media-folder.webp)

- **Upload** adds files the library allows (up to 10 MiB each) under names shaped by `rename`.
- The delete button on a file removes it, after you confirm. Entries that still link to it show a broken image, so change them first. A file that isn't saved in your project's history yet (added outside orso and never committed, or changed since) can't be deleted here, because the delete couldn't be undone.
- Uploads and deletes are saved on your draft, one commit each. On the live site, orso starts a draft for them.

## Reuse a file

An image field has **Choose existing** under its upload box. Pick a file from the media folder, describe it, and choose **Insert**: the field stores its link, such as `/uploads/team.png`, and nothing is uploaded again. The image dialog in the body editor has the same **Choose existing** option. A file field can upload or choose from its library too. It uploads the file as soon as you pick it, on your draft. On the live site, orso starts one.

![The Add image dialog on Choose existing, showing the pictures in the media folder](../../../assets/helpDocs/media/reuse-a-file.webp)

Without `media`, nothing changes: uploads keep going to the entry's asset folder. See [Add images](/help/add-images/) for how to upload, and [Configure orso.yml](/help/configure-orso-yml/) for the other settings.

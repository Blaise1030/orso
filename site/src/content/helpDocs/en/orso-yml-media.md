---
title: "orso.yml: media"
description: Set where uploads are saved with media in orso.yml, which files each library takes, and how fields pick one.
category: orso-yml
order: 5
---

`media` sets where uploaded files are saved and the link written into your content. It works like `media` in Pages CMS. For how to upload, browse and reuse files in the app, see [Media](/help/media/).

Without `media`, orso saves an image in `src/assets/<collection>/<entry>/` inside your site's folder, and links it with a path relative to the entry.

## Three ways to write `media`

| Form | Example | What it means |
| ---- | ------- | ------------- |
| A folder name | `media: uploads` | One library named `default`, with `input: uploads` and `output: /uploads`. |
| One object | `media: { input: public/uploads, output: /uploads }` | One library, named `default` unless you give a `name`. |
| A list | see below | Several named libraries. The list needs at least one. |

```yaml
media:
  input: public/uploads
  output: /uploads
```

## Library keys

| Key | Type | Default | What it does |
| --- | ---- | ------- | ------------ |
| `name` | string | `default` (required in a list) | The library's id, used by a field's `options.media`. In a list, each name must be unique and use only letters, numbers, dashes and underscores. |
| `label` | string | none | A display name. orso keeps it, but the sidebar entry is always called **Media**. |
| `input` | string | required | The folder files are saved in. |
| `output` | string | required | The path or full URL your site serves that folder at. |
| `categories` | list | `[image]` | The kinds of file the library takes (see below). |
| `extensions` | list of strings | none | The file extensions the library takes, such as `[pdf, png]`. Overrides `categories`. |
| `rename` | `false`, `true`, `safe` or `random` | `false` | How uploaded files are named (see below). |

## Input and output

`input` is relative to the repository root, even when `root` points at a subfolder. For a site in `site/`, write `input: site/public/uploads`. It must be a folder inside the repository: no `..` and no `.git`. Slashes at the start and end are ignored.

`output` is what your site serves the folder at. A slash at the end is ignored. orso doesn't set up your site to serve the folder. Files in an Astro site's `public/` folder are served as they are, so `public/uploads` with `/uploads` works with no other setup.

When a writer uploads or picks a file, the entry stores `output`, a `/`, and the file name. Spaces and other special characters in the name are encoded, so `My photo.png` is stored as `/uploads/My%20photo.png`. A file in a subfolder of the library keeps its folder: `/uploads/team/anna.png`.

## Allowed files

With neither `categories` nor `extensions`, a library takes images only. `categories` can list:

| Category | Extensions |
| -------- | ---------- |
| `image` | jpg, jpeg, apng, png, gif, svg, ico, avif, bmp, tif, tiff, webp |
| `document` | pdf, doc, docx, ppt, pptx, xls, xlsx, txt, rtf |
| `video` | mp4, avi, mov, wmv, flv, mpeg, webm, ogv, ts, 3gp, 3g2 |
| `audio` | mp3, wav, aac, ogg, flac, weba, oga, opus, mid, midi, 3gp, 3g2 |
| `compressed` | zip, rar, 7z, tar, gz, tgz, bz, bz2 |
| `code` | js, jsx, ts, tsx, html, css, scss, json, xml, yaml, yml, md, py, rb, php, java, c, cpp, h, cs, go, rs, sql |
| `font` | ttf, otf, woff, woff2, eot |
| `spreadsheet` | csv, tsv, ods |

An unknown category is an error. A leading dot in `extensions` is ignored, so `.pdf` and `pdf` are the same.

## Names and limits

| `rename` | New name |
| -------- | -------- |
| `false` | The file's own name. This is the default. |
| `true` or `safe` | A URL-safe version of the name. |
| `random` | A random name. The extension is kept. |

- If the folder already has a file with that name, orso adds `-2`, `-3` and so on. It never replaces a file. Names are compared without regard to case.
- Each file can be up to 10 MiB.
- Images are checked from their content. Only PNG, JPEG, WebP and GIF images can be uploaded, even when the library allows other image extensions. An image's extension follows what the file really is, so a WebP named `photo.gif` is saved as `photo.webp`.

## Several libraries

Use a list when fields need different folders or file types.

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
    extensions: [pdf]
```

The first library in the list is the default:

- Fields without `options.media` use it.
- Images uploaded in an image field or the body editor are saved to it, and **Choose existing** picks from it.
- **Media** in the Content sidebar shows it.

## Pick a library in a field

A `file` field picks its library with `options.media`. Set it to a library's `name`, or to `false` to turn off upload and browsing so writers type a link instead. Without it, the field uses the first library.

```yaml
fields:
  - name: brochure
    type: file
    options:
      media: docs
  - name: link
    type: file
    options:
      media: false
  - name: photo
    type: image
    options:
      media: false
```

On an `image` field, `media: false` hides **Choose existing**. Image fields always save new uploads to the first library.

A `file` field with a library uploads the file as soon as you choose it, in its own commit on your draft. On the live site, orso starts a draft for it. Images are uploaded when you save the entry. See [Fields](/help/orso-yml-fields/) for the `file` and `image` types.

![A Route map file field, with a path box, Choose File and Choose existing](../../../assets/helpDocs/orso-yml-media/file-field.webp)

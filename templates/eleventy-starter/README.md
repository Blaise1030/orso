# 11ty starter

A minimal [11ty](https://www.11ty.dev/) site for Orso: a home page, a list of posts and a page for
each post. Posts are Markdown files.

## Run it

In Orso the site starts by itself. On your own machine, after cloning:

```bash
npm install
npm run dev
```

Then open http://localhost:8080. 11ty's dev server listens on every network interface, so other
devices on your network can open it too.

## Edit these first

- `src/index.njk`: the home page.
- `src/_includes/layout.njk`: the header and footer every page shares.
- `src/style.css`: the only stylesheet. Colours are the variables at its top (see `DESIGN.md`).
- `src/content/posts/`: the posts, one Markdown file each, with a `title` and a `date`.
  `hello-orso.md` is shown at `/posts/hello-orso/`.

The posts list is `src/posts.njk`. `eleventy.config.js` gathers the posts into the `posts`
collection, and `src/content/posts/posts.11tydata.js` gives each post its layout and address.

## Publish it

`npm run build` writes a static site to `_site/`. Upload that folder to any static host.

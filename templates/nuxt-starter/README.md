# Nuxt starter

A minimal Nuxt site for Orso: a home page, a list of posts and a page for each post. Posts are
Markdown files, read with Nuxt Content.

## Run it

In Orso the site starts by itself. On your own machine (Node 22.13 or newer), after cloning:

```bash
npm install
npm run dev
```

Then open http://localhost:3000.

## Edit these first

- `src/pages/index.vue`: the home page.
- `src/app.vue`: the layout, with the header and footer every page shares.
- `src/assets/main.css`: the only stylesheet. Colours are the variables at its top (see `DESIGN.md`).
- `src/content/posts/`: the posts, one Markdown file each, with a `title` and a `date`.
  `hello-orso.md` is shown at `/posts/hello-orso/`.

The post pages are `src/pages/posts/index.vue` (the list) and `src/pages/posts/[slug].vue` (one
post). `content.config.ts` tells Nuxt Content where the posts are.

## Publish it

`npm run build` writes a static site to `.output/public`. Upload that folder to any static host.

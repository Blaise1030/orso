# Next.js starter

A minimal Next.js site for Orso: a home page, a list of posts and a page for each post. Posts are
Markdown files.

## Run it

In Orso the site starts by itself. On your own machine, after cloning:

```bash
npm install
npm run dev
```

Then open http://localhost:3000.

## Edit these first

- `src/app/page.js`: the home page.
- `src/app/layout.js`: the header and footer every page shares.
- `src/app/globals.css`: the only stylesheet. Colours are the variables at its top (see `DESIGN.md`).
- `src/content/posts/`: the posts, one Markdown file each, with a `title` and a `date`.
  `hello-orso.md` is shown at `/posts/hello-orso/`.

The post pages are `src/app/posts/page.js` (the list) and `src/app/posts/[slug]/page.js` (one
post). `src/lib/posts.js` reads the Markdown files.

## Publish it

`npm run build` writes a static site to `out/`. Upload that folder to any static host.

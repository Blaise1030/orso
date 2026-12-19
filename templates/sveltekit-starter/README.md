# SvelteKit starter

A minimal SvelteKit site for Orso: a home page, a list of posts and a page for each post. Posts are
Markdown files.

## Run it

In Orso the site starts by itself. On your own machine, after cloning:

```bash
npm install
npm run dev
```

Then open http://localhost:5173.

## Edit these first

- `src/routes/+page.svelte`: the home page.
- `src/routes/+layout.svelte`: the header and footer every page shares.
- `src/app.css`: the only stylesheet. Colours are the variables at its top (see `DESIGN.md`).
- `src/content/posts/`: the posts, one Markdown file each, with a `title` and a `date`.
  `hello-orso.md` is shown at `/posts/hello-orso/`.

The post pages are `src/routes/posts/+page.svelte` (the list) and
`src/routes/posts/[slug]/+page.svelte` (one post); the `+page.server.js` beside each loads its posts. `src/lib/posts.js` reads the Markdown files with
Vite's `import.meta.glob`.

## Publish it

`npm run build` writes a static site to `build/`. Upload that folder to any static host.

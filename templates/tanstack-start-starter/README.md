# TanStack Start starter

A minimal TanStack Start site for Orso: a home page, a list of posts and a page for each post. Posts
are Markdown files. The pages are plain JavaScript (JSX); there is no TypeScript to set up.

## Run it

In Orso the site starts by itself. On your own machine (Node 22.12 or later), after cloning:

```bash
npm install
npm run dev
```

Then open http://localhost:5173.

## Edit these first

- `src/routes/index.jsx`: the home page.
- `src/routes/__root.jsx`: the layout every page shares (header and footer).
- `src/styles.css`: the only stylesheet. Colours are the variables at its top (see `DESIGN.md`).
- `src/content/posts/`: the posts, one Markdown file each, with a `title` and a `date`.
  `hello-orso.md` is shown at `/posts/hello-orso/`. A new file gets its page by itself.

Each file in `src/routes/` is a page: `posts/index.jsx` is the list of posts and `posts/$slug.jsx`
one post. Their `loader` calls the server functions in `src/posts.js`, which read the Markdown files
with Vite's `import.meta.glob`.

## Publish it

`npm run build` writes a static site to `dist/client/`. Upload that folder to any static host.

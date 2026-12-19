# Remix (React Router) starter

A minimal React Router site for Orso: a home page, a list of posts and a page for each post. Posts
are Markdown files. Remix became React Router (v7 and later); this site uses React Router 8's
framework mode, in plain JavaScript.

## Run it

In Orso the site starts by itself. On your own machine (Node 22.22 or later), after cloning:

```bash
npm install
npm run dev
```

Then open http://localhost:5173.

## Edit these first

- `app/routes/home.jsx`: the home page.
- `app/root.jsx`: the layout every page shares (header and footer).
- `app/app.css`: the only stylesheet. Colours are the variables at its top (see `DESIGN.md`).
- `src/content/posts/`: the posts, one Markdown file each, with a `title` and a `date`.
  `hello-orso.md` is shown at `/posts/hello-orso/`. A new file gets its page by itself.

The pages are listed in `app/routes.js`. The post pages are `app/routes/posts.jsx` (the list) and
`app/routes/post.jsx` (one post); each `loader` reads the Markdown files through
`app/posts.server.js`, which uses Vite's `import.meta.glob`.

## Publish it

`npm run build` writes a static site to `build/client/`. Upload that folder to any static host.

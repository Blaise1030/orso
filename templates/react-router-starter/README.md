# Remix (React Router) starter

A minimal React Router site for Orso: a home page, a list of posts and a page for each post. Posts
are Markdown files. React Router v7 and later is what Remix became; this site uses its framework
mode, in plain JavaScript.

## Run it

In Orso the site starts by itself. On your own machine, after cloning:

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
  `hello-orso.md` is shown at `/posts/hello-orso/`.

The pages are listed in `app/routes.js`. The post pages are `app/routes/posts.jsx` (the list) and
`app/routes/post.jsx` (one post); each `loader` reads the Markdown files through
`app/posts.server.js`, which uses Vite's `import.meta.glob`.

## Publish it

`npm run build` writes a static site to `build/client/`. Upload that folder to any static host.

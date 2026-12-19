# Agent guide: Remix (React Router) starter

Minimal React Router v8 site in framework mode (what Remix became), plain JavaScript, built as a
static site (`build/client/`): `react-router.config.js` sets `ssr: false` and prerenders every page.

## Pages

- `app/routes.js` lists the pages; keep it to these three:
  - `/`: `app/routes/home.jsx`
  - `/posts/`: `app/routes/posts.jsx`
  - `/posts/{slug}/`: `app/routes/post.jsx`
- Every page shares the layout in `app/root.jsx` (`Layout`), which imports the one stylesheet,
  `app/app.css`. Keep `suppressHydrationWarning` on its `<html>`: Orso's preview styles `<html>`
  before React hydrates.
- The posts pages get their data from their `loader`, which runs only on the server (at build
  time for the static site), so the Markdown and `marked` never ship to the browser. Keep post
  reading in loaders and in `*.server.js` files. The build writes each page's loader data beside
  its HTML (`_.data`); that is page data, not JavaScript.
- Links are plain `<a href>`, so each page loads in full from its prerendered HTML. Keep them so.
- `react-router.config.js` lists the pages to prerender, one per post file. `vite.config.js` makes
  that list again in dev when a post is added or removed, so a new post has its page without a
  restart.

## Content model

- The Orso Content tab reads its collections from `orso.yml` (`content`). Edit it to add a
  collection or change a field.
- `posts` ← `src/content/posts/*.md`: `title`, `date` (`YYYY-MM-DD`), Markdown body. A post's slug
  is its file name without `.md`.
- `app/posts.server.js` reads the posts with `import.meta.glob(..., { query: "?raw" })`
  (`getPosts()`, newest first; `getPost(slug)`), so a new file shows up in dev without a restart.
  It parses front matter of one `key: value` per line. Write each value as JSON
  (`title: "It's here"`), as Orso does; YAML quoting, lists and comments are not read. `marked`
  turns the body into HTML.

## Conventions

- Keep it small: no CSS framework, UI library, linter, TypeScript or test framework. Style with
  the variables in `app/app.css` (`DESIGN.md`).
- Links end in a slash (`/posts/hello-orso/`).
- Orso runs the `dev` command from `orso.yml`: don't start a second dev server, and don't run
  `npm run build` after ordinary edits.
- `npm test` builds the site and checks it with Node's built-in `node --test` (`scripts/*.test.mjs`).

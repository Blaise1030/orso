# Agent guide: TanStack Start starter

Minimal TanStack Start site (React, Vite plugin), plain JavaScript, built as a static site
(`dist/client/`): `vite.config.js` prerenders every page by following the links from `/`.

## Pages

- Each file in `src/routes/` is a page; keep it to these three:
  - `/`: `src/routes/index.jsx`
  - `/posts/`: `src/routes/posts/index.jsx`
  - `/posts/{slug}/`: `src/routes/posts/$slug.jsx`
- Every page shares the layout in `src/routes/__root.jsx`, which links the one stylesheet,
  `src/styles.css`. Keep `suppressHydrationWarning` on its `<html>`: Orso's preview styles `<html>`
  before React hydrates.
- `src/routeTree.gen.ts` is made by the TanStack Start plugin on every dev and build run; don't
  edit or commit it. It is the only TypeScript file, and Vite compiles it itself.
- The posts pages get their data from their `loader`, which calls a server function in
  `src/posts.js`. Server functions run only on the server (at build time for the static site), so
  the Markdown and `marked` never ship to the browser. Keep post reading inside them: a loader on
  its own runs in the browser too.
- Links are plain `<a href>`, so each page loads in full from its prerendered HTML, and every page
  is reachable by a link (the prerender follows links). Keep them so.

## Content model

- The Orso Content tab reads its collections from `orso.yml` (`content`). Edit it to add a
  collection or change a field.
- `posts` ← `src/content/posts/*.md`: `title`, `date` (`YYYY-MM-DD`), Markdown body. A post's slug
  is its file name without `.md`.
- `src/posts.js` reads the posts with `import.meta.glob(..., { query: "?raw" })` (`getPosts()`,
  newest first; `getPost({ data: slug })`), so a new file shows up in dev without a restart. It
  parses front matter of one `key: value` per line. Write each value as JSON
  (`title: "It's here"`), as Orso does; YAML quoting, lists and comments are not read. `marked`
  turns the body into HTML.

## Conventions

- Keep it small: no CSS framework, UI library, linter, TypeScript or test framework. Style with
  the variables in `src/styles.css` (`DESIGN.md`).
- Links end in a slash (`/posts/hello-orso/`).
- Orso runs the `dev` command from `orso.yml`: don't start a second dev server, and don't run
  `npm run build` after ordinary edits.
- `npm test` builds the site and checks it with Node's built-in `node --test` (`scripts/*.test.mjs`).

# Agent guide: Next.js starter

Minimal Next.js (App Router) site in plain JavaScript, built as a static export (`out/`).

## Pages

- `/`: `src/app/page.js`
- `/posts/`: `src/app/posts/page.js`
- `/posts/{slug}/`: `src/app/posts/[slug]/page.js`
- Every page shares `src/app/layout.js`, which imports the one stylesheet, `src/app/globals.css`.

## Content model

- The Orso Content tab reads its collections from `orso.yml` (`content`). Edit it to add a
  collection or change a field.
- `posts` ← `src/content/posts/*.md`: `title`, `date` (`YYYY-MM-DD`), Markdown body. A post's slug
  is its file name without `.md`.
- `src/lib/posts.js` reads the posts (`getPosts()`, newest first; `getPost(slug)`) and parses
  front matter of one `key: value` per line. `marked` turns the body into HTML.

## Conventions

- Keep it small: no CSS framework, UI library, linter or test runner. Style with the variables in
  `globals.css` (`DESIGN.md`).
- Links end in a slash (`/posts/hello-orso/`); `next.config.mjs` sets `trailingSlash`.
- Keep the Orso-managed dev server running; don't run `npm run build` after ordinary edits.
- `npm test` builds the site and checks its pages (`scripts/build.test.mjs`).

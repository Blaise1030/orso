# Agent guide: SvelteKit starter

Minimal SvelteKit site in plain JavaScript (Svelte 5), built as a static site (`build/`) with
`@sveltejs/adapter-static`.

## Pages

- `/`: `src/routes/+page.svelte`
- `/posts/`: `src/routes/posts/+page.svelte`
- `/posts/{slug}/`: `src/routes/posts/[slug]/+page.svelte`
- Each posts page gets its data from the `+page.server.js` beside it, which runs only on the
  server, so the Markdown and `marked` never ship to the browser. Keep post reading there.
- Every page shares `src/routes/+layout.svelte`, which imports the one stylesheet, `src/app.css`.
  `src/routes/+layout.js` prerenders every page and ends every address in a slash.

## Content model

- The Orso Content tab reads its collections from `orso.yml` (`content`). Edit it to add a
  collection or change a field.
- `posts` ← `src/content/posts/*.md`: `title`, `date` (`YYYY-MM-DD`), Markdown body. A post's slug
  is its file name without `.md`.
- `src/lib/posts.js` reads the posts with `import.meta.glob(..., { query: "?raw" })` (`getPosts()`,
  newest first; `getPost(slug)`), so a new file shows up in dev without a restart. It parses front
  matter of one `key: value` per line. Write each value as JSON (`title: "It's here"`), as Orso
  does; YAML quoting, lists and comments are not read. `marked` turns the body into HTML.

## Conventions

- Keep it small: no CSS framework, UI library, linter, TypeScript or test framework. Style with
  the variables in `src/app.css` (`DESIGN.md`).
- Links end in a slash (`/posts/hello-orso/`).
- Orso runs the `dev` command from `orso.yml`: don't start a second dev server, or run
  `npm run build` after ordinary edits.
- `npm test` builds the site and checks it with Node's built-in `node --test` (`scripts/*.test.mjs`).

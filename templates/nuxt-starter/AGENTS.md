# Agent guide: Nuxt starter

Minimal Nuxt site in plain Vue, with posts read by Nuxt Content, built as a static site
(`nuxt generate` → `.output/public`). `nuxt.config.ts` sets `srcDir: "src"`.

## Pages

- `/`: `src/pages/index.vue`
- `/posts/`: `src/pages/posts/index.vue`
- `/posts/{slug}/`: `src/pages/posts/[slug].vue`
- Every page renders inside `src/app.vue`, the one layout (there is no `layouts/` folder). The one
  stylesheet is `src/assets/main.css`, loaded by `css` in `nuxt.config.ts`.

## Content model

- The Orso Content tab reads its collections from `orso.yml` (`content`). Edit it to add a
  collection or change a field.
- `posts` ← `src/content/posts/*.md`: `title`, `date` (`YYYY-MM-DD`), Markdown body. A post's slug
  is its file name without `.md`; Nuxt Content gives it the path `/posts/{slug}`.
- `content.config.ts` defines the `posts` collection for Nuxt Content. Its folder is an absolute
  path on purpose: with a relative one, posts edited while `nuxt dev` runs don't reload.
  `@nuxt/content` is pinned to an exact version: check that this still holds before bumping it.
- Query posts with `queryCollection("posts")` and render a body with `<ContentRenderer>`.
- Nuxt Content keeps its index in Node's built-in SQLite (`sqliteConnector: "native"`), so no
  native module is installed. Node 22.13 or newer is needed.

## Conventions

- Keep it small: no CSS framework, UI library, linter or test framework. Style with the variables
  in `main.css` (`DESIGN.md`).
- Links end in a slash (`/posts/hello-orso/`).
- Orso runs the `dev` command from `orso.yml`: don't start a second dev server, and don't run
  `npm run build` after ordinary edits.
- `npm test` builds the site and checks it with Node's built-in `node --test` (`scripts/*.test.mjs`).

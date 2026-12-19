# Agent guide: 11ty starter

Minimal 11ty (Eleventy v3) site: Nunjucks templates in `src/`, built to `_site/`.

## Pages

- `/`: `src/index.njk`
- `/posts/`: `src/posts.njk`
- `/posts/{slug}/`: one per Markdown file in `src/content/posts/`
- Every page uses `src/_includes/layout.njk`, which links the one stylesheet, `src/style.css`, and
  prints the page's `title` as its `<h1>`.

## Content model

- The Orso Content tab reads its collections from `orso.yml` (`content`). Edit it to add a
  collection or change a field.
- `posts` ← `src/content/posts/*.md`: `title`, `date` (`YYYY-MM-DD`), Markdown body. A post's slug
  is its file name without `.md`.
- `eleventy.config.js` builds `collections.posts` (newest first). `posts.11tydata.js` in the posts
  folder sets each post's layout and permalink (`/posts/<file name>/`).
- Posts are plain Markdown (`markdownTemplateEngine: false`): no Nunjucks or Liquid tags in posts.

## Conventions

- Keep it small: no CSS framework, UI library, linter or test framework. Style with the variables
  in `style.css` (`DESIGN.md`).
- Templates autoescape nothing: write `{{ value | escape }}` for text, `{{ content | safe }}` for HTML.
- Orso runs the `dev` command from `orso.yml`. Don't start a second dev server. Don't run
  `npm run build` after ordinary edits either: the dev server rebuilds on save.
- 11ty's dev server has no host option, so it listens on every network interface: other devices on
  the same network can open the dev preview on its port.
- `npm test` builds the site and checks it with Node's built-in `node --test` (`scripts/*.test.mjs`).

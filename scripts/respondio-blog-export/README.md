# respond.io blog export

Downloads respond.io's blog, categories, tags and authors into Markdown so a migration
can be tested against real content. The export is not committed (`blog-export/` is ignored).

## Setup

```sh
npm install --prefix scripts/respondio-blog-export
```

## Run

```sh
# A quick check: two English entries per collection
node scripts/respondio-blog-export/export.mjs --locale en --limit 2

# Everything
node scripts/respondio-blog-export/export.mjs

# Only posts, all locales
node scripts/respondio-blog-export/export.mjs --only posts
```

The default output is `./blog-export`. A full run fetches about 6,400 pages and their
images; the default rate is four page requests per second, with up to eight image
downloads in parallel. It resumes: rerun the same command and existing Markdown is skipped.

## Output

```
blog-export/
  posts/<locale>/<slug>.md
  categories/<locale>/<slug>.md
  tags/<locale>/<slug>.md
  authors/<locale>/<slug>.md
  images/<hash>-<name>.<ext>
  manifest.json
```

Posts carry the frontmatter the starter's `blog` collection expects (`title`,
`description`, `pubDate`, `coverImage`, `coverAlt`, `categories`, `tags`) plus `author`,
`locale`, `updated` and `sourceUrl`. Category and tag files carry `title` and
`description`; author files carry `name`, `bio` and `avatar`. Relationships stay in the
posts, so taxonomy pages can be built by filtering posts rather than maintaining a second
copy of every list.

Images are deduplicated by URL, resized to 1600px wide through respond.io's image proxy,
and referenced relatively (`../../images/...`). `--no-images` leaves the live CDN URLs in
place instead.

## Options

| Option | Meaning |
| --- | --- |
| `--out <dir>` | Output directory (default `./blog-export`) |
| `--locale <list>` | Comma-separated locales, e.g. `en,es,ar` (default all 13) |
| `--only <list>` | `posts,categories,tags,authors` (default all) |
| `--limit <n>` | Max entries per collection per locale |
| `--image-width <n>` | CDN width (default `1600`; `0` keeps originals) |
| `--no-images` | Keep remote image URLs |
| `--concurrency <n>` | Parallel page requests (default 4) |
| `--image-concurrency <n>` | Parallel image downloads (default 8) |
| `--delay <ms>` | Minimum gap between page requests (default 250) |
| `--force` | Overwrite existing Markdown |
| `--dry-run` | Print counts without fetching pages |

## Tests

```sh
npm test --prefix scripts/respondio-blog-export
```

The tests cover sitemap grouping, post/category/tag/author extraction, HTML-to-Markdown
(tables, lists, code, iframes), image rewriting, filename deduplication and frontmatter.

## Caveats

- The site is built with Builder.io; the extractor reads `article[builder-id] .builder-text`.
  A template change can break extraction, which is why the tests use fixtures.
- Category and tag descriptions are the site's own taglines, including the generic
  "Articles tagged with this keyword." for tags.
- Author role and social links are not exported: the source pages do not expose them as
  structured fields (the bio names the role in prose).
- Please keep the default rate limits when rerunning against the live site.

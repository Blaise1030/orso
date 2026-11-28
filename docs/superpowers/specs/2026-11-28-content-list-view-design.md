# Content list view: per-collection columns via `orso()` `view`

**Status:** draft design, awaiting review  
**Date:** 2026-11-28  
**Scope:** `packages/astro` (manifest), daemon content catalog + list API, `web` EntryList. Additive; sites without `view` keep today’s id-only list.

## Problem

Collection entry lists show only a humanized file id. Writers cannot scan titles, dates, or other frontmatter/data fields. Pages CMS solves this with a per-collection `view` block; orso has no equivalent. List summaries also omit file contents, so the UI cannot show field values even if columns were hard-coded.

## Goal

Let site authors declare list columns, primary label, sort options, and search/sort defaults on each collection through the existing Astro `orso()` integration. The CMS entry list becomes a configurable table backed by projected field values from markdown, JSON, and YAML entries.

## Non-goals (v1)

- Pages CMS `.pages.yml` / separate settings file
- Tree layout (`view.layout: tree`)
- Splitting preview-bridge injection out of `orso()`
- Server-side pagination or full-text search indexes
- Changing the editor field schema beyond what `view` references

## Config surface

Authors set optional `view` on each entry in `orso({ collections })` (alongside `collection` and `previewPath`). The Astro package copies it into `.astro/orso-content.json` unchanged in shape.

```ts
view?: {
  fields: string[] // column order; dotted paths allowed (e.g. author.name)
  primary?: string // main label / open target; default: "title" when listed in fields, else id
  sort?: string[] // sortable columns; default: view.fields
  search?: string[] // fields used by the filter box; default: view.fields + id
  default?: {
    sort?: string
    order?: "asc" | "desc"
    search?: string
  }
}
```

Semantics match Pages CMS `view` for these keys only. Unknown field paths are allowed at config time; list cells render empty when a path is missing on an entry.

Absent `view` → existing id-only `EntryList` behavior (no table).

## Formats and YAML kind

| Kind | How list values are sourced |
| --- | --- |
| `markdown` / `mdx` | YAML frontmatter → fields map (existing parse) |
| `json` | Whole document → fields map (existing) |
| `yaml` (new) | Whole `.yml` / `.yaml` document → fields map |

`orsoGlob` gains YAML support: infer `kind: "yaml"` from `*.yml` / `*.yaml` (or a single yaml filename), or accept explicit `kind: "yaml"`. Editable patterns expand to include those globs. YAML data collections are opt-in via loader config; existing MD/JSON collections are unchanged.

Nested paths use dot notation when projecting (`author.name`).

## Data flow

```
orso({ collections: { posts: { collection, view } } })
  → packages/astro writes view on the collection in .astro/orso-content.json
  → catalog list_collections exposes view on ContentCollection
  → list_entries parses each matching file, projects view.fields (+ primary/sort/search needs)
  → ContentEntrySummary includes values: Record<string, JsonValue>
  → EntryList renders a table from collection.view + entry.values
```

Full entry bodies are never included in list responses.

## API / type changes

**`ContentCollection`** — add optional `view` (same shape as config).

**`ContentEntrySummary`** — add `values: Record<string, JsonValue>` (may be empty). Existing fields (`collection`, `id`, `path`, `kind`) unchanged.

**`GET /api/content/entries`** — same route; richer summaries. Contract remains `{ entries: [...] }` plus the existing error envelope.

Parse failures for a single file: that entry still appears with `id`/`path`/`kind` and empty `values`; siblings are unaffected. Listing does not fail the whole collection.

## Caching

`list_entries` may become O(n) file reads. Cache projected summaries keyed by `(site prefix, path, mtime or content hash)`. Invalidate on create/update/rename/delete for that path (existing mutation/lifecycle hooks). Repeat opens of an unchanged collection should not re-parse every file.

## UI (`EntryList`)

When `collection.view` is present:

- Table columns = `view.fields` in order. Headers use schema field labels when available on `collection.fields`, else the path string.
- Primary column (`view.primary`, else `"title"` when listed in `view.fields`, else `id`) is the open affordance; row click / Open still navigates to the entry.
- Sort: headers limited to `view.sort` (or all `fields` if omitted); apply `default.sort` / `default.order` on first paint.
- Search: filter over `view.search` (or `fields` + `id`); apply `default.search` as the initial query when set.
- Cell display: scalars as text; booleans as Yes/No; dates as locale date when parseable; objects/arrays as short truncated JSON; missing → empty cell.

When `view` is absent: keep today’s filter-by-id list, kind icon, and row menu.

Row actions (Open, Copy link, Copy path, Rename, Delete) stay as today.

## Testing

| Layer | Coverage |
| --- | --- |
| `packages/astro` | `view` round-trips into the manifest; omitted `view` leaves prior shape unchanged; YAML kind inference / explicit kind |
| Daemon catalog | Project MD frontmatter, JSON, YAML; dotted paths; bad file does not drop siblings; cache hit and invalidate on save |
| Web | Table columns/sort/search/defaults from `view`; id-only fallback without `view` |

## Rollout

Additive only. Document a short blog-collection example (`fields: [title, date]`, default sort `date` desc) in the Astro package README or setup skill. No migration of existing projects.

## Open decisions resolved in brainstorming

- Config lives in `orso({ collections })`, not a Pages-style settings file.
- v1 = columns + sort/search defaults (not tree layout).
- Values from markdown, JSON, and YAML data files.
- Preview-bridge injection remains part of full `orso()`; not split in this work.

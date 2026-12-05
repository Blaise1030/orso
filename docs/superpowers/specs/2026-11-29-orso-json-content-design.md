# Content model in `orso.json` (structure, fields, list view)

**Status:** approved design, implementation plan in `docs/superpowers/plans/2026-11-29-orso-json-content.md`  
**Date:** 2026-11-29  
**Supersedes:** `docs/superpowers/specs/2026-11-28-content-list-view-design.md` (view on Astro `orso()` plugin)  
**Scope:** `orso.json` / settings, daemon content catalog + list/validate/save, web EntryList + types. Astro plugin unchanged except that CMS catalog prefers `orso.json` when `content` is set. Additive compat for sites without `content`.

## Problem

1. Collection lists only show file ids; authors cannot configure columns, sort, or search (Pages CMS `view`-style).
2. Collection structure and field schemas live in the Astro `orso()` integration and `.astro/orso-content.json`. That plugin is copy-distributed (`integrations/orso/`), so CMS features lag on upgrades and couple the product to Astro.
3. Supporting Next.js, 11ty, and other file-based sites needs a framework-neutral content config owned by the daemon/app.

## Goal

Make **`orso.json` the canonical CMS content model**: collections (paths, kinds), editor field schemas, and list `view`. The daemon catalogs, lists (with projected field values), validates, and saves from that config. Astro remains the first preview/dev adapter; other frameworks plug in later without a second CMS.

## Non-goals (v1)

- Codegen of Astro / Next / 11ty typed content configs from `orso.json` (Step 2 later)
- Splitting preview-bridge injection into a separate package
- Tree list layout
- Full Settings UI for authoring `content[]` (v1: edit `orso.json` + validation errors; UI optional follow-up)
- Moving `previewPath` (JS) into `orso.json`
- Removing the Astro plugin or `/__orso` for sites that still use the manifest-only path

## Config surface

Repo-root `orso.json` gains optional `content: ContentCollectionConfig[]`. Paths are relative to existing `root` (Astro/site folder).

```json
{
  "root": "site",
  "content": [
    {
      "name": "posts",
      "label": "Posts",
      "path": "src/content/posts",
      "pattern": "**/*.md",
      "kind": "markdown",
      "singleton": false,
      "fields": [
        { "name": "title", "type": "string", "required": true },
        { "name": "date", "type": "date" },
        { "name": "body", "type": "rich-text" }
      ],
      "view": {
        "fields": ["title", "date"],
        "primary": "title",
        "sort": ["date", "title"],
        "search": ["title"],
        "default": { "sort": "date", "order": "desc" }
      }
    }
  ]
}
```

### Collection keys

| Key | Required | Meaning |
| --- | --- | --- |
| `name` | yes | Stable id (API + routes) |
| `label` | no | Sidebar label; default `name` |
| `path` | yes | Directory (or file for singleton) under `root` |
| `pattern` | no | Glob under `path`; default by `kind` (e.g. `**/*.md`) |
| `kind` | no | `markdown` \| `mdx` \| `json` \| `yaml`; inferred from pattern when omitted |
| `singleton` | no | Single-entry collection |
| `fields` | no | Editor (+ list projection) schema; closed type set |
| `view` | no | List UI config |

### `view`

Same semantics as Pages CMS for these keys only:

```ts
view?: {
  fields: string[]
  primary?: string // default: "title" when listed in fields, else id
  sort?: string[] // default: view.fields
  search?: string[] // default: view.fields + id
  default?: { sort?: string; order?: "asc" | "desc"; search?: string }
}
```

Dotted paths allowed (`author.name`). Unknown paths → empty cells at list time.

### Field types

Closed set aligned with what the content editor already supports (string, number, boolean, date, text, rich-text, image, select, object, and list/repeat where the editor already has it). Exact enum locked to current editor/wire types during implementation — no inventing new widgets in v1.

No JavaScript in `orso.json` (no `previewPath` functions).

## Precedence / compat

| `orso.json` | CMS catalog source |
| --- | --- |
| `content` present (non-empty array) | **Only** `orso.json` — ignore `.astro/orso-content.json` for catalog |
| `content` omitted or `[]` | Today’s Astro manifest path unchanged |

Unknown top-level keys in `orso.json` remain preserved on save (existing settings behavior). Invalid `content` entries produce settings/catalog field errors; do not silently half-apply.

## Data flow

```
orso.json content[]
  → settings load / validate
  → catalog builds ContentCollection (fields + view)
  → list_entries: parse MD | JSON | YAML, project view → summary.values
  → EntryList table (or id-only if no view)
  → read/validate/save against orso.json fields (daemon), not /__orso
```

Manifest-only sites keep:

```
.astro/orso-content.json → catalog → /__orso validate/patch
```

## Formats

| Kind | List/editor values |
| --- | --- |
| `markdown` / `mdx` | YAML frontmatter → fields; body separate |
| `json` | Whole document → fields |
| `yaml` | Whole `.yml` / `.yaml` → fields (new kind) |

## API / types

- `ContentCollection`: add optional `view`; `fields` may originate from `orso.json` (same UI shape as today’s Zod projection consumers expect, or a thin adapter so the editor does not fork).
- `ContentEntrySummary`: add `values: Record<string, JsonValue>` (projected only; may be empty).
- `GET /api/content/entries`: same envelope; richer summaries.
- Parse failure per file: entry still listed; empty `values`; siblings unaffected.

## Caching

Cache projected list summaries by `(site prefix, path, mtime or content hash)`. Invalidate on create/update/rename/delete. List responses never include full bodies.

## UI

When `collection.view` is set:

- Table columns from `view.fields`; headers from field labels when available.
- Primary column is the open affordance (`view.primary`, else `"title"` if in `fields`, else `id`).
- Sort/search honor `view.sort` / `view.search` / `view.default`.
- Cells: scalars as text; booleans Yes/No; dates locale date when parseable; objects/arrays short truncated JSON; missing → empty.

When `view` absent: today’s id-only list.

Row actions unchanged. Settings panel need not edit `content[]` in v1.

## Astro plugin role (v1)

- Still used for preview bridge injection and for **manifest-only** sites (`/__orso`, Zod patch).
- Not the distribution vehicle for list `view` or collection structure when `content` is set.
- Site Astro `content.config` / Zod may remain for `getCollection` typing; it is not CMS-canonical and may lag (document alignment). Codegen is a later step.

## Multi-framework readiness

- `content` schema must not reference Astro APIs or imports.
- v1 runtime target remains Astro starters for preview/dev.
- Next.js / 11ty later: same `orso.json` + daemon; add preview inject adapter + starter only.

## Migration / rollout

- Additive: existing projects without `content` behave as today.
- Starter / `orso init`: seed example `content[]` matching the blog (or primary) collection paths.
- Document a short `view` example in settings/content docs.
- Mark the 2026-11-28 plugin-view spec superseded.

## Testing

| Layer | Coverage |
| --- | --- |
| Settings | Parse/validate `content[]`; reject bad kinds/missing name/path; preserve unknown keys |
| Catalog | Prefer `orso.json` when set; fallback to manifest when not; YAML kind |
| List | Projection for MD/JSON/YAML; dotted paths; bad file isolation; cache invalidate |
| Save/validate | Daemon validation against `orso.json` fields when `content` set |
| Web | Table from `view`; id-only fallback |

## Decisions (brainstorming)

- Approach A: `content` lives in `orso.json`, replaces CMS catalog when present.
- Fields and `view` both in `orso.json` (not Astro plugin).
- Canonical CMS config → enables non-Astro frameworks later; Astro first adapter.
- Step 1: no codegen; Step 2 later generates framework schemas from `orso.json`.

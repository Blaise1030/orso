# Content schema builder (Settings → reusable for Content)

**Status:** approved design (brainstorm 2026-11-29)  
**Date:** 2026-11-29  
**Extends:** `docs/superpowers/specs/2026-11-29-orso-json-content-design.md`  
**Scope:** Settings UI schema builder for `orso.json` `content` + `components`; daemon tree/catalog; Content sidebar nav. Builder is extractable for a later Content-module mount (not in this ship).

## Problem

`orso.json` can define collections, fields, and list `view`, but project Settings only edits site-builder keys (`root`, install/dev, merge, PR labels). Authors must hand-edit JSON to configure content. There is no Pages CMS–style schema builder, no `components`, and no `group` / `file` content tree.

## Goal

Ship a **one-shot** schema builder that edits `orso.json` as a form (Pages CMS structure: nested fields, `components`, content tree of `collection` | `file` | `group`, `view`). Persist through the existing settings Save/Discard/conflict flow. Catalog and Content sidebar consume the tree. Entry editor keeps **current** field widgets; unknown/extra field types remain unsupported/readonly.

## Non-goals (this ship)

- Mounting the builder inside the Content module (design for reuse; roll out later)
- New entry-editor widgets for Pages-only types (`block`, `code`, `file`, `uuid`, etc.)
- Codegen of framework content configs from `orso.json`
- Tree list layout for entries
- Importing `.pages.yml` wholesale

## Architecture

- **Canonical store:** repo-root `orso.json` keys `content` (tree) and `components` (reusable field defs).
- **UI shell (v1):** **Content** section in project Settings (`SettingsPanel`), same Save bar as today.
- **Reusable core:** `ContentSchemaBuilder` (and field/view subcomponents) with no Settings-only imports so Content can mount it later.
- **Persistence:** settings store drafts and round-trips `content` + `components` via `saveSettings`.
- **Daemon:** validate tree + components; resolve component refs into `FieldDescriptor`; catalog returns nav tree + flat editable leaves.

## Config shape

```json
{
  "components": {
    "seo": {
      "type": "object",
      "label": "SEO",
      "fields": [
        { "name": "title", "type": "string" },
        { "name": "description", "type": "text" }
      ]
    }
  },
  "content": [
    {
      "name": "blog",
      "label": "Blog",
      "type": "group",
      "content": [
        {
          "name": "posts",
          "label": "Posts",
          "type": "collection",
          "path": "src/content/posts",
          "pattern": "*.md",
          "kind": "markdown",
          "fields": [
            { "name": "title", "type": "string", "required": true },
            { "name": "seo", "component": "seo" },
            { "name": "body", "type": "rich-text" }
          ],
          "view": {
            "fields": ["title", "date"],
            "primary": "title",
            "sort": ["date"],
            "search": ["title"],
            "default": { "sort": "date", "order": "desc" }
          }
        },
        {
          "name": "about",
          "type": "file",
          "path": "src/data/about.json",
          "kind": "json",
          "fields": [{ "name": "title", "type": "string" }]
        }
      ]
    }
  ]
}
```

### Content nodes

| `type` | Meaning |
| --- | --- |
| `group` | Nav only: `name`, `label`, nested `content[]`. No path/fields/view. |
| `collection` | Many files under `path` + `pattern` / `kind`; `fields`, optional `view`. |
| `file` | Single file at `path`; catalog as singleton; open editor directly (no sibling create). |

**Back-compat:** omit `type` → treat as `collection` (flat entries from the prior spec). Empty or absent `content` still falls back to the Astro manifest.

### Fields

- Exactly one of `type` or `component` per field.
- Supported editor types remain the current set; map `text`→string, `select`→enum; `rich-text` only on `body`.
- Stored options (Pages-aligned): `label`, `description`, `required`, `hidden`, `readonly`, `pattern`. Entry form may ignore some until wired; `hidden` fields are omitted from the form; `readonly` display-only when wired.
- Nested `object` / `array` / `union` use nested `fields` (or existing descriptor shapes after resolve).
- Unknown type names preserved in JSON; entry form shows unsupported/readonly.

### Components

Top-level `components` object: name → field definition (same shape as a field, typically `object` with nested `fields`). Resolve at catalog/descriptor build time; field-level `label` may override.

## Settings UI

- Section **Content** below site-builder fields in `SettingsPanel`.
- **Left:** content tree (add group/collection/file, reorder, delete).
- **Right:** node editor (group vs collection/file fields + view for collections).
- **Components** tab/list: CRUD reusable defs with the same field editor.
- **Empty / manifest mode:** CTA to create `content: []` and enter the builder; until Save, Content keeps using the manifest.
- One Save writes full settings payload including `content` + `components`; daemon validation errors map to node/field rows.

## Daemon & catalog

- Validate unique names across the flattened tree; missing component refs and illegal fields → `invalid_settings`.
- `GET collections` (or extended response): nav tree for sidebar + flat editable collections/files for the editor.
- `file` → synthetic singleton entry; `from_settings: true`; local save without `/__orso` unchanged.
- Schema-only edits do not delete on-disk content files.
- After Save, existing `content.refresh` updates the Content module.

## Content module (this ship)

- Consume nav tree: nested groups; collections → EntryList; files → entry form.
- Do **not** mount the schema builder yet.

## Testing

- Settings parse/validate: group/file/components, back-compat flat collections, bad component refs.
- Catalog: tree shape, file singleton, component resolve into descriptors.
- Settings store round-trips `content` / `components` without dropping other keys.
- Builder unit tests: add/reorder/delete nodes and nested fields.
- Content nav renders groups; file leaf opens editor.

## Rollout

1. Daemon schema + catalog.
2. Settings store round-trip.
3. `ContentSchemaBuilder` + Settings mount.
4. Content sidebar tree.
5. Docs (packages/astro README + settings AGENTS if needed).

Later: mount the same builder in Content without changing `orso.json` shape.

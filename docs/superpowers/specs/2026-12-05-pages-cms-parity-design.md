# Pages CMS configuration parity for `orso.yml`

- Status: approved 2026-12-05
- Builds on: `2026-11-29-orso-json-content-design.md`, `2026-11-29-content-schema-builder-design.md`
- Reference: https://pagescms.org/docs/configuration/ (`.pages.yml`)

## Problem

`orso.yml` copied the shape of Pages CMS's `.pages.yml` (content nodes, fields, `components`, `view`, `operations`), but:

1. **Some documented features don't work.** `group` nodes are documented and planned but the daemon rejects them (`src/settings/mod.rs:586`). `text` renders single-line. `union` from `orso.yml` has no variants (`catalog.rs:316`). `color` is dropped as unsupported. `readonly` covers only some inputs and isn't enforced on save. `required`/`pattern` are checked on top-level fields only, and `pattern`'s message isn't shown in the form. `hidden` fields are likely deleted on save when `contentMerge: false`. `code`'s `language` isn't used.
2. **Whole areas are missing.** Uploads always go to `src/assets/<collection>/<entry>/` with an entry-relative path; there's no `media` config and no way to browse existing files. There's no `list:`/`options` field shape, multi-select, tree layout, icons, translations, actions or commit settings.
3. **Teams on Pages CMS can't switch** without rewriting their config.

## Goal

An `orso.yml` written to the Pages CMS documentation works in orso with the same meaning (Reading a standalone `.pages.yml` was dropped on 2026-12-06, #150: not planned.) orso keeps its own extras (`root`, `install`, `dev`, `prLabels`, `mergeMethod`, `preview`, `singleton`, `datagrid`), which Pages CMS ignores.

## Non-goals

- Pages CMS's hosted features: cache page, `large` batching, cloud (S3) media storage, roles, custom-field plugins.
- Reading or writing `.pages.yml` (dropped, #150). The Pages CMS keys are supported in `orso.yml` only.
- Translating orso's own interface.

## Compatibility rules

- **Both spellings are accepted** where orso and Pages CMS differ, with orso's written back on save unless the file used the other: `format` and `kind`; `options.values` and `values`; `list: true` / `list: {…}` and `type: array` + `items`; `settings.content.merge` and `contentMerge`.
- **Unknown keys are kept and warned about**, never dropped (already true for fields).
- ~~**`orso.yml` wins over `.pages.yml`** when both exist~~ (moot: `.pages.yml` isn't read, #150).
- Media paths: `input` is relative to the repo root (Pages CMS) — when `root` is set, a relative `input` is still resolved from the repo root, and the docs say so.

## User flows

Actors: **author** (edits content in orso), **developer** (writes `orso.yml` or `.pages.yml`).

### A. Fixes to existing behaviour
- A1. Developer adds `type: group` with nested `items`/`content` → author sees a collapsible heading in the Content sidebar with the nested collections under it.
- A2. Author opens an entry with a `text` field → edits it in a multi-line box; a `code` field with `language: css` → sees CSS highlighting.
- A3. Developer defines `type: union` (or `block`) with variants in `orso.yml` → author picks a variant and edits its fields. A `color` field → author picks a colour.
- A4. Field is `readonly` → every input type is disabled; a save that changes it anyway (API, stale form) is refused with a message.
- A5. Nested field is `required` or has `pattern: {regex, message}` → saving shows the message next to that field and nothing is written.
- A6. Field is `hidden` and `contentMerge: false` → after a save, the hidden value is still in the file.

### B. Media
- B1. Developer sets `media: {input: public/uploads, output: /uploads}` → author uploads an image → it's committed at `public/uploads/<name>` and the field stores `/uploads/<name>`. With no `media`, today's behaviour stays.
- B2. Author opens **Media** (sidebar) or the image field's picker → browses existing files in the library, uploads, deletes, and inserts an existing file into a field or the body.
- B3. Developer lists several named libraries with `categories`/`extensions`/`rename`, and a field sets `options.media: docs` (or `false`) → that field uploads to and browses only that library, with only allowed file types; names follow `rename`.

### C. Field shape
- C1. Field has `list: true` or `list: {min, max, collapsible: {collapsed, summary}}` → author adds, removes and reorders items within the limits; collapsed items show the summary.
- C2. Field uses `options: {values, multiple}` (select), `options.collection` (reference), `options.format` (code) → behaves as the flat orso keys do; `multiple: true` stores a list.
- C3. Field has `default` → new entries and new list items start with it (exists; covered by tests here so the Pages CMS spelling keeps working).

### D. Collections
- D1. Developer sets `view: {layout: tree, node: index.md, foldersFirst: true}` → author browses the collection as a folder tree and creates entries inside a folder.
- D2. `filename` uses `{primary}`, `{year}`…`{second}`, `{fields.x}` and a leading `/` → new entries get those names; invalid templates are rejected in Settings.
- D3. Node has `icon: News01` and `create: {label: Add a newsletter}` → sidebar shows the icon; the create button shows the label.

### E. Import
- E1 (dropped, #150). Developer opens a repo with `.pages.yml` and no `orso.yml` → Content works from it; Settings says "Using .pages.yml" and offers **Save as orso.yml**.

### F. Translations
- F1. Developer sets `i18n: {default: en, locales: [en, fr]}` and a collection with `i18n: {scheme: files, path: {type: filename, position: suffix}}` (or `folder`) → author switches language on an entry, sees which translations exist, and creates a missing one from the default.
- F2. Collection with `scheme: fields` and `localized: true` fields → author edits one value per language in the same file; shared fields edit once.

### G. Actions (dropped)
Out of scope as of 2026-12-06 (#153 closed as not planned): workflow buttons add GitHub Actions integration that would complicate the rest of the work. Kept for reference.

- G1. Developer adds `actions: [{name, label, workflow, fields?, confirm?}]` at the root, on a collection (`scope: collection|entry`), file or media library → author clicks the button, fills the form, confirms, and sees the run's status with a link to GitHub. The workflow gets a `payload` input.

### H. Commits
- H1. `settings.commit.templates` (with the Pages CMS tokens) and per-node `commit` → content saves, renames and deletes use those messages. `allowCustomMessage: true` → author can type the message on save. `identity` is accepted; orso always commits as the signed-in user, and the docs say so.

## Architecture notes

- **Parsing/validation:** `src/settings/mod.rs` (`ContentNode`, `validate_fields_array`), new `MediaConfig`, `I18nConfig`, `ActionConfig`, `CommitSettings` structs. Schema: `schemas/orso.schema.json` (also copied to templates).
- **Catalog → form:** `src/content/catalog.rs` (`fields_to_descriptor`), `web/src/modules/content/FrontmatterForm.vue`.
- **Saving:** `src/content/mutation.rs`, `validate.rs`, `shape.rs` (`retain_schema`), `images.rs` (upload placement moves behind a `MediaLibrary` resolver).
- **New daemon routes** (contracts in `docs/conventions/testing.md`): media list/upload/delete per library; action dispatch + run status (through `crate::github`).
- **Settings UI:** `web/src/modules/content-schema/` gains editors for media, i18n, actions and commit settings.
- **Docs:** `site/src/content/helpDocs/en/` gets one page per field type plus Media, Translations, Actions and a compact reference; each slice updates its pages.

## Testing

Each flow has an e2e spec under `e2e/specs/content/` (stubbed GitHub, bare remote, real daemon) plus unit tests for parsing, validation and save shaping. Config examples from the Pages CMS docs, written as `orso.yml`, are parsed in tests to prove compatibility.

## Decisions (were open questions, approved as proposed)

1. **Media path base with `root`:** resolve `input` from the repo root (Pages CMS meaning) or from `root` (orso's convention for content paths)? Proposed: repo root.
2. **Default `rename`:** Pages CMS keeps original names; orso today slugifies. Proposed: keep orso's slug behaviour when `media` is absent, Pages CMS's default when it's present.
3. **Actions permission** (moot, actions dropped): dispatching workflows needs the `workflow` scope or `actions:write`; sign-in via `gh` may already have it, device flow asks for `repo` only. Proposed: request it only when a project defines actions.

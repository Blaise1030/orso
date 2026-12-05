# Pages CMS parity — Slice Plan

- Spec: `docs/superpowers/specs/2026-12-05-pages-cms-parity-design.md`
- Feature branch: features/pages-cms-parity   # spec + plan committed here; final PR → main
- Base SHA: caee73ea (origin/main)
- Tracker: GitHub Issues, Blaise1030/orso — parent: #138 (https://github.com/Blaise1030/orso/issues/138)
- CI checks on PR: `.github/workflows/ci.yml` → Daemon, Web, Template (astro-starter), orso-astro package, Real Astro, e2e
- E2E: Playwright, specs in `e2e/specs/content/`, run with `just e2e`, conventions doc at `e2e/README.md` (+ `e2e/AGENTS.md`)
- Conventions source: `CLAUDE.md`, `docs/conventions/*.md`, `src/settings/AGENTS.md`, `web/src/modules/content/AGENTS.md`; exemplar spec `e2e/specs/content/content-editor.spec.ts`

Every slice also updates `schemas/orso.schema.json` (synced to templates) and the help pages for what it adds.

## Before starting
- Cut from `origin/main`. Local-only work on the author's `main` (canvas, comment pins, plugins) is not on this branch; merge `main` in once it lands.
- Spec open questions 1–3 are resolved as proposed (see the spec).

---

## Slice 1: Upload an image into the configured media folder (walking skeleton)
- Issue: #139 (https://github.com/Blaise1030/orso/issues/139)
- Depends on: none
- Flow: developer sets `media: {input: public/uploads, output: /uploads}` → author uploads an image in an entry and saves → file committed at `public/uploads/<name>`, field stores `/uploads/<name>`, preview shows it.
- E2E spec: `e2e/specs/content/media-library.spec.ts` — seed `orso.yml` with `media`; open posts entry; upload PNG to `image` field; save; assert file in the change branch at `public/uploads/`, frontmatter value `/uploads/…`; body image via the editor gets the same treatment. Second test: no `media` → old `src/assets/…` relative path.
- Unit tests: `media` parse (object, string shorthand, path normalisation, errors); resolver maps upload → `input` path + `output` value; collision suffixing kept; absent `media` = legacy path.
- Layers touched: `src/settings/mod.rs` (MediaConfig), `src/content/images.rs` (resolver), schema, `web/src/modules/content/ImageDialog.vue` (preview of `output` URLs), help page "Media".
- Out of scope: browsing, multiple libraries, rename/extension rules.
- Done when: e2e + unit tests pass locally, all CI checks green, PR closes the issue

## Slice 2: Browse and reuse files in the media library
- Issue: #140 (https://github.com/Blaise1030/orso/issues/140)
- Depends on: 1
- Flow: author opens **Media** in the Content sidebar, or **Choose existing** in an image field → sees the library's files with thumbnails, uploads, deletes, and inserts an existing file.
- E2E spec: `e2e/specs/content/media-library.spec.ts` — "browse": seed two images in `public/uploads`; open Media; see both; delete one (confirm); open an entry's image field → Choose existing → pick → save → value is `/uploads/b.png`.
- Unit tests: list route (paging, only inside `input`, path traversal refused); delete route (refuses outside library); picker state.
- Layers touched: new `GET/POST/DELETE /api/projects/{id}/media/{library}` in `src/content/` (+ `docs/conventions/testing.md` contract), `web/src/core/api.ts`, new `web/src/modules/content/MediaLibrary.vue`, picker in `ImageDialog.vue`.
- Out of scope: several libraries, file-type rules.
- Done when: e2e + unit tests pass locally, all CI checks green, PR closes the issue

## Slice 3: Separate media libraries with file-type and naming rules
- Issue: #141 (https://github.com/Blaise1030/orso/issues/141)
- Depends on: 2
- Flow: developer lists `media` libraries (`name`, `label`, `categories`/`extensions`, `rename`) and a `file` field sets `options.media: docs` → that field browses/uploads only the docs library and refuses other types; names follow `rename` (`false`/`safe`/`random`).
- E2E spec: `e2e/specs/content/media-library.spec.ts` — "libraries": two libraries; upload PDF to `brochure` (docs) → lands in docs folder with original name; PNG into it is refused with a message; `options.media: false` hides browse/upload.
- Unit tests: library selection (first by default, by name, `false`); categories → extensions table; extensions override categories; rename modes; daemon refuses disallowed types by bytes/extension.
- Layers touched: `src/settings/mod.rs`, `src/content/images.rs`, media routes, `FrontmatterForm.vue`, Settings media editor in `web/src/modules/content-schema/`.
- Out of scope: per-library commit messages and actions (slices 15, 16).
- Done when: e2e + unit tests pass locally, all CI checks green, PR closes the issue

## Slice 4: Group collections under headings in the Content sidebar
- Issue: #142 (https://github.com/Blaise1030/orso/issues/142)
- Depends on: none
- Flow: developer adds `type: group` with nested entries (`items`, or orso's `content`) → author sees a collapsible heading with those collections; Settings can create groups.
- E2E spec: `e2e/specs/content/content-structure.spec.ts` — "groups": seed a group "Docs" holding two collections; sidebar shows heading and both; collapse/expand; open one; Settings → add group → reload shows it.
- Unit tests: parse groups (both keys, nesting, unique names across groups, group with path rejected); catalog nav tree.
- Layers touched: `src/settings/mod.rs` (remove rejection), `src/content/catalog.rs`, `web/src/modules/content/ContentNavNodes.vue`, content-schema tree editor.
- Out of scope: icons (slice 11).
- Done when: e2e + unit tests pass locally, all CI checks green, PR closes the issue

## Slice 5: Edit multi-line text and highlighted code
- Issue: #143 (https://github.com/Blaise1030/orso/issues/143)
- Depends on: none
- Flow: author edits a `text` field in a multi-line box and a `code` field (`language` or `options.format`) with syntax highlighting.
- E2E spec: `e2e/specs/content/field-types.spec.ts` — "text and code": entry with `summary: text` and `css: code`; type a newline in summary, save, value keeps the newline; code editor shows CSS tokens.
- Unit tests: `text` maps to a textarea descriptor; code language from `language`/`options.format`.
- Layers touched: `catalog.rs`, `FrontmatterForm.vue` (reuse CodeMirror from `web/src/modules/files/`).
- Out of scope: other types.
- Done when: e2e + unit tests pass locally, all CI checks green, PR closes the issue

## Slice 6: Edit union and colour fields defined in orso.yml
- Issue: #144 (https://github.com/Blaise1030/orso/issues/144)
- Depends on: none
- Flow: developer defines `type: union` with variants (and `type: color`) → author picks a variant and edits its fields, and picks a colour.
- E2E spec: `e2e/specs/content/field-types.spec.ts` — "union and color": choose variant "video", fill `url`, save → file has `{type: video, url}`; switch variant keeps nothing stale; colour picker writes `#rrggbb`.
- Unit tests: union descriptor builds variants + discriminator from `fields`/`blocks`; `color` is a known type.
- Layers touched: `catalog.rs`, `FrontmatterForm.vue`.
- Out of scope: block list UX changes (slice 9).
- Done when: e2e + unit tests pass locally, all CI checks green, PR closes the issue

## Slice 7: Read-only fields can't be changed
- Issue: #145 (https://github.com/Blaise1030/orso/issues/145)
- Depends on: none
- Flow: field has `readonly: true` → every input type (incl. enum, date, reference, image, lists, union, nested) is disabled; a save that changes it anyway is refused with "<field> is read-only".
- E2E spec: `e2e/specs/content/field-validation.spec.ts` — "readonly": readonly date + nested readonly string are disabled; API save changing them returns 400 and the file is unchanged.
- Unit tests: readonly inherited by nested fields; daemon compares against the file on disk.
- Layers touched: `FrontmatterForm.vue`, `src/content/validate.rs`, `mutation.rs`.
- Out of scope: hidden/required (slice 8).
- Done when: e2e + unit tests pass locally, all CI checks green, PR closes the issue

## Slice 8: Required and pattern rules everywhere, hidden values kept
- Issue: #146 (https://github.com/Blaise1030/orso/issues/146)
- Depends on: none
- Flow: author saves with an empty nested required field or a value failing `pattern: {regex, message}` → the message shows on that field, nothing is written; with `contentMerge: false`, hidden fields survive saves.
- E2E spec: `e2e/specs/content/field-validation.spec.ts` — "required and pattern": nested `seo.title` empty → error under it; `sku` = "abc" → custom message; fix both → saves. "hidden": `contentMerge: false`, hidden `legacyId` still in file after save.
- Unit tests: nested required/pattern in `validate.rs`; error paths map to field paths; `retain_schema` keeps hidden keys.
- Layers touched: `validate.rs`, `shape.rs`, `catalog.rs`, `FrontmatterForm.vue` (field error display).
- Out of scope: list min/max (slice 9).
- Done when: e2e + unit tests pass locally, all CI checks green, PR closes the issue

## Slice 9: Repeatable fields and the `options` object
- Issue: #147 (https://github.com/Blaise1030/orso/issues/147)
- Depends on: 8 (shares field error display)
- Flow: field has `list: true` or `{min, max, collapsible: {collapsed, summary}}`; select has `options: {values, multiple}`; reference has `options.collection` → author adds/removes/reorders within limits, collapsed items show the summary, multi-select stores a list.
- E2E spec: `e2e/specs/content/field-types.spec.ts` — "lists and options": `faq` object list with min 1 / max 3 → can't remove the last or add a 4th; summary "1. Question"; drag to reorder; `tags` select multiple → saved as list.
- Unit tests: `list` ↔ `array`+`items` normalisation both ways; `options.*` ↔ flat keys; min/max validated on save; summary template.
- Layers touched: `src/settings/mod.rs`, `catalog.rs`, `validate.rs`, `FrontmatterForm.vue`, content-schema field editor.
- Out of scope: localized lists (slice 14).
- Done when: e2e + unit tests pass locally, all CI checks green, PR closes the issue

## Slice 10: Browse a collection as a folder tree
- Issue: #148 (https://github.com/Blaise1030/orso/issues/148)
- Depends on: none
- Flow: developer sets `view: {layout: tree, node: index.md, foldersFirst: true}` and `filename: '/{year}/{primary}.md'` → author browses folders, opens a folder's node entry, and creates entries whose names follow the template.
- E2E spec: `e2e/specs/content/content-structure.spec.ts` — "tree": seed `docs/a/index.md`, `docs/a/b.md`; tree shows folder a (folders first), node opens; New entry "Hello" → `docs/2026/hello.md`.
- Unit tests: tree building with `node`/`hideDirs`; filename tokens (`{primary}`, date/time parts, `{fields.x}`, leading `/`, invalid segments rejected).
- Layers touched: `catalog.rs`, `mutation.rs` (filename), `web/src/modules/content/EntryList.vue`, `filename.ts`.
- Out of scope: icons.
- Done when: e2e + unit tests pass locally, all CI checks green, PR closes the issue

## Slice 11: Icons and create labels in the sidebar
- Issue: #149 (https://github.com/Blaise1030/orso/issues/149)
- Depends on: 4
- Flow: node has `icon: News01` and `create: {label: Add a newsletter}` → sidebar shows the icon, the create button says "Add a newsletter".
- E2E spec: `e2e/specs/content/content-structure.spec.ts` — "icons": assert icon element and button text.
- Unit tests: Hugeicons PascalCase → `i-hugeicons-*` mapping, unknown → default.
- Layers touched: `settings/mod.rs`, `ContentNavNodes.vue`, `EntryList.vue`.
- Out of scope: none.
- Done when: e2e + unit tests pass locally, all CI checks green, PR closes the issue

## Slice 12: Open a repo that only has `.pages.yml` (dropped)
- Issue: #150 (https://github.com/Blaise1030/orso/issues/150), closed as not planned on 2026-12-06: not needed. Kept below for reference; don't build it.
- Depends on: 1, 3, 4, 9, 10 (the keys it maps must exist)
- Flow: developer opens a repo with `.pages.yml` and no `orso.yml` → Content works from it; Settings shows "Using .pages.yml" and **Save as orso.yml** writes an equivalent `orso.yml`.
- E2E spec: `e2e/specs/content/pages-yml.spec.ts` — seed the Pages CMS docs' example config; collections, media upload and a list field work; Save as orso.yml → file exists, Content unchanged.
- Unit tests: every example from the Pages CMS docs parses; unsupported keys (cache, large) warn and are kept; `orso.yml` wins when both exist.
- Layers touched: `src/settings/mod.rs` (`load`), Settings UI banner, help page "Coming from Pages CMS".
- Out of scope: writing `.pages.yml`.
- Done when: e2e + unit tests pass locally, all CI checks green, PR closes the issue

## Slice 13: Translate entries stored as separate files
- Issue: #151 (https://github.com/Blaise1030/orso/issues/151)
- Depends on: none
- Flow: developer sets root `i18n` and a collection `i18n: {scheme: files, path: {type: filename|folder, …}}` → author switches language on an entry, sees which translations exist, and creates a missing one from the default language.
- E2E spec: `e2e/specs/content/translations.spec.ts` — "files": `about.md` + `about.fr.md`; language menu shows EN ✓ FR ✓ DE –; create DE → `about.de.md` copied from EN; folder scheme variant.
- Unit tests: path rules (prefix/suffix, separators, omit/explicit, folder positions root/collection/parent/custom); reserved names with `omit`; locale overrides.
- Layers touched: new `src/content/i18n.rs`, `catalog.rs`, `mutation.rs`, `web/src/modules/content/` language switcher, Settings i18n editor.
- Out of scope: `fields` scheme.
- Done when: e2e + unit tests pass locally, all CI checks green, PR closes the issue

## Slice 14: Translate fields inside one file
- Issue: #152 (https://github.com/Blaise1030/orso/issues/152)
- Depends on: 13 (locale config + switcher), 9 (localized lists)
- Flow: collection with `scheme: fields` and `localized: true` fields → author edits one value per language; shared fields edit once.
- E2E spec: `e2e/specs/content/translations.spec.ts` — "fields": switch to FR, edit localized `title`, shared `price` unchanged → file has `title: {en, fr}`.
- Unit tests: data shapes for localized field/object/list/entry; nested `localized` rejected; required per language.
- Layers touched: `src/content/i18n.rs`, `shape.rs`, `FrontmatterForm.vue`.
- Out of scope: localized Markdown body (Pages CMS doesn't support it either).
- Done when: e2e + unit tests pass locally, all CI checks green, PR closes the issue

## Slice 15: Run a GitHub Actions workflow from a button (dropped)
- Issue: #153 (https://github.com/Blaise1030/orso/issues/153), closed as not planned on 2026-12-06: it adds GitHub Actions integration that would complicate the rest of the parity work. Kept below for reference; don't build it.
- Depends on: none (per-library placement after 3)
- Flow: developer adds `actions` (root, collection `scope: collection|entry`, file, media library) → author clicks, fills the form, confirms → sees the run's status and a link to GitHub; workflow receives `payload`.
- E2E spec: `e2e/specs/content/actions.spec.ts` — stub `workflow_dispatch` + runs API in `fixtures/githubStub.ts`; click "Deploy site", fill a select, confirm → stub received payload JSON with inputs/context; status goes queued → success.
- Unit tests: action config validation (scope rules per placement); payload builder; permission error when token lacks workflow scope.
- Layers touched: `src/github/` (dispatch, runs), new route under `src/content/` or `src/projects/`, `fixtures/githubStub.ts`, web action button + run panel.
- Out of scope: rerun/cancel permissions by role.
- Done when: e2e + unit tests pass locally, all CI checks green, PR closes the issue

## Slice 16: Commit messages from templates
- Issue: #154 (https://github.com/Blaise1030/orso/issues/154)
- Depends on: none
- Flow: `settings.commit.templates` (tokens `{action}`, `{path}`, `{filename}`, `{oldPath}`…, `{name}`, `{owner}`, `{repo}`, `{branch}`, `{userName}`, `{userEmail}`) and per-node `commit` → content create/update/rename/delete commits use them; `allowCustomMessage: true` adds a message box on save.
- E2E spec: `e2e/specs/content/commit-messages.spec.ts` — template "content: {action} {filename}"; create + rename → `git log` on the change branch shows both messages; custom message used when typed.
- Unit tests: token rendering; node override precedence; identity accepted and documented as ignored.
- Layers touched: `src/content/mutation.rs`, `lifecycle.rs`, `src/settings/mod.rs`, save dialog in `web/src/modules/content/`.
- Out of scope: checkpoint (assistant) commits keep their own messages.
- Done when: e2e + unit tests pass locally, all CI checks green, PR closes the issue

## Parallelism
Independent from the start: 1, 4, 5, 6, 7, 8, 10, 13, 16 (15 is dropped). Then 2 (after 1), 9 (after 8), 11 (after 4), 3 (after 2), 14 (after 13 and 9). 12 is dropped.

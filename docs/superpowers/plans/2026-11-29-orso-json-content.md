# orso.json content model Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make `orso.json` `content[]` the canonical CMS catalog (paths, fields, list `view`), with projected entry lists and daemon-local validate/save when that config is present.

**Architecture:** Settings parse/validate an optional `content` array. The content catalog prefers it over `.astro/orso-content.json`. List summaries gain projected `values`; EntryList becomes a `view`-driven table. Saves for `content`-backed collections render and write in the daemon without `/__orso`. Manifest-only sites keep today’s path.

**Tech Stack:** Rust (`settings`, `content/catalog`, `content/mutation`), Vue 3 + TypeScript (`EntryList`, types), Vitest, `cargo test`, shadcn-vue `Table`.

**Spec:** `docs/superpowers/specs/2026-11-29-orso-json-content-design.md`

## Global Constraints

- `content` omitted or `[]` → identical catalog/save behavior to today (Astro manifest + `/__orso`).
- Non-empty `content` → CMS catalog from `orso.json` only; ignore `.astro/orso-content.json` for that project.
- Field authoring types in `orso.json` normalize to the existing `FieldDescriptor` tree (`web/src/core/types.ts`); no new editor widgets in v1. Map `select`→`enum`. A field named `body` with type `rich-text` or `string` is the markdown/mdx body (omit from frontmatter `properties`); other `rich-text` values are rejected at settings validate.
- Kinds: `markdown` | `mdx` | `json` | `yaml`. Extend `supported()` patterns: `*.md` / `*.mdx` / `*.json` / `*.yml`|`*.yaml` (and single-file variants as today for json).
- `view` keys only: `fields`, `primary`, `sort`, `search`, `default.{sort,order,search}`. No tree layout.
- Paths in `content[].path` are relative to `settings.root`, then prefixed like manifest bases today (`site_prefix`).
- Unknown top-level `orso.json` keys stay preserved on save.
- No Settings UI for editing `content[]` in v1.
- Do not change Astro plugin distribution or bridge injection in this plan.
- Web tests: `pnpm -C web test -- <path>`. Rust: `cargo test --lib` and named integration tests. Prefer shadcn `Table` for the entry table (`pnpm -C web dlx shadcn-vue@latest add table` if missing).

## Review Focus

1. **`content: []` empty array** — must fall back to the Astro manifest, not an empty CMS catalog.
2. **Manifest still on disk while `content` is set** — catalog must not merge or prefer the manifest.
3. **Unparseable entry file among good siblings** — list returns all ids; bad file has empty `values`; HTTP 200.
4. **Save with `content` set and preview/`/__orso` down** — must succeed for that collection (daemon render path).
5. **Collection without `view`** — EntryList stays id-only; no blank table.

---

### Task 1: Parse and validate `content` in settings

**Files:**
- Modify: `src/settings.rs` (`ProjectSettings`, `validate`, `load`, unit tests)
- Modify: `web/src/core/types.ts` (`ProjectSettings` optional `content?` for typed settings doc if exposed; settings form may ignore it)
- Test: `src/settings.rs` `#[cfg(test)]`; extend `tests/settings.rs` if HTTP settings round-trip must preserve `content`

**Interfaces:**
- Produces:
  - `ContentViewDefault { sort: Option<String>, order: Option<String>, search: Option<String> }`
  - `ContentView { fields: Vec<String>, primary: Option<String>, sort: Option<Vec<String>>, search: Option<Vec<String>>, default: Option<ContentViewDefault> }`
  - `ContentCollectionConfig { name: String, label: Option<String>, path: String, pattern: Option<String>, kind: Option<String>, singleton: Option<bool>, fields: Option<Value>, view: Option<ContentView> }`
  - `ProjectSettings.content: Vec<ContentCollectionConfig>` (default empty)
  - `validate` rejects: missing `name`/`path`, duplicate `name`, invalid `kind`, `rich-text` on a field whose `name` is not `body`, non-object entries in `content`

- [ ] **Step 1: Write failing unit tests in `src/settings.rs`**

Names and assertions:
- `content_omitted_defaults_empty` — load `{}` → `settings.content` is empty
- `content_parses_blog_shape` — raw JSON with one posts collection (name/path/pattern/kind/fields/view as in the spec example) → equal structured `ContentCollectionConfig`
- `content_rejects_duplicate_names` — two entries named `posts` → `Err` with field error mentioning `content`
- `content_rejects_rich_text_unless_body` — field `{name:"summary", type:"rich-text"}` → `Err`
- `content_preserves_unknown_top_level_keys_on_save` — existing preserve-unknown behavior still holds when `content` is present

- [ ] **Step 2: Run tests — expect FAIL**

Run: `cargo test --lib content_omitted_defaults_empty content_parses_blog_shape content_rejects_duplicate_names -- --nocapture`
Expected: FAIL (types/fields missing)

- [ ] **Step 3: Implement types + validation in `src/settings.rs`**

Wire `content` through `validate`/`load`/`save` (serde on `ProjectSettings`). Keep other settings fields unchanged.

- [ ] **Step 4: Run tests — expect PASS**

Run: `cargo test --lib settings::tests -- --nocapture`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add src/settings.rs web/src/core/types.ts tests/settings.rs
git commit -m "feat(settings): parse orso.json content collections"
```

---

### Task 2: Catalog from `orso.json`

**Files:**
- Modify: `src/content/catalog.rs` (`ContentCollection`, `list_collections`, `supported`, `finish`)
- Create or modify helper in `src/content/` (e.g. `catalog.rs` private `from_settings`) to map `ContentCollectionConfig` → `ContentCollection`
- Test: `tests/content_catalog.rs`

**Interfaces:**
- Consumes: `ProjectSettings.content` from Task 1
- Produces:
  - `ContentCollection.view: Option<Value>` (or typed `ContentView` serialized with same camelCase/shape as config)
  - `ContentCollection.label: Option<String>` (optional; web may use `label ?? name`)
  - `list_collections`: if `!settings.content.is_empty()`, build from settings (loader `{ base, pattern }` with `site_prefix`); else existing `manifest()` path
  - `fields_to_descriptor(fields: &Value) -> Value` — wrap flat `[{name,type,...}]` into `{ type:"object", required:true, properties:{...} }` using FieldDescriptor types; strip `body` into absence from properties (body remains editor-side by kind)
  - `supported()` accepts `yaml` with `*.yml` / `*.yaml` / single yaml filename
  - Collections from settings: `editable`/`supported_for_editing` true when `supported()`; `has_preview_path` false; `hidden` false

- [ ] **Step 1: Write failing integration tests in `tests/content_catalog.rs`**

- `collections_from_orso_json_content` — project with `orso.json` `content: [{name:"posts", path:"src/content/blog", pattern:"*.md", kind:"markdown"}]` and **no** (or ignored) manifest → `GET`/`list_collections` returns `posts` with loader base under site prefix
- `collections_prefer_content_over_manifest` — both present with different names → only `content` names returned
- `empty_content_array_uses_manifest` — `content: []` + valid manifest → manifest collections
- `yaml_kind_is_supported` — `kind:"yaml", pattern:"*.yml"` → `supportedForEditing: true`

- [ ] **Step 2: Run — expect FAIL**

Run: `cargo test --test content_catalog collections_from_orso_json_content -- --nocapture`
Expected: FAIL

- [ ] **Step 3: Implement catalog preference + mapping**

Keep manifest cache behavior for the fallback path. Settings-backed catalog can skip manifest mtime cache or key cache on `orso.json` mtime+len.

- [ ] **Step 4: Run — expect PASS**

Run: `cargo test --test content_catalog -- --nocapture`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add src/content/catalog.rs tests/content_catalog.rs
git commit -m "feat(content): build catalog from orso.json content"
```

---

### Task 3: YAML parse/render + list value projection

**Files:**
- Modify: `src/content/catalog.rs` (`ContentEntrySummary`, `build_entry`, `list_entries`)
- Modify: `src/content/mutation.rs` (`render` for `yaml`)
- Test: `tests/content_catalog.rs` (and unit tests in `catalog.rs` if preferred for pure projection)

**Interfaces:**
- Produces:
  - `ContentEntrySummary.values: Map<String, Value>` (serde `values`, default empty)
  - `build_entry`: `kind == "yaml"` parses whole source as YAML object → `fields`; empty `body`
  - `project_values(fields: &Value, paths: &[String]) -> Map<String, Value>` — dotted path lookup; missing → omit or `Null` (pick omit; UI treats missing as empty)
  - `list_entries`: for each file, `build_entry` then project paths from `collection.view.fields` plus `primary`/`sort`/`search` as needed; on parse/read error still push summary with empty `values`
  - Cache projected summaries by `(site_prefix, rel_path, mtime_or_hash)`; clear entries for a path on successful save/rename/delete (call sites in `mutation.rs` / `lifecycle.rs`)

- [ ] **Step 1: Write failing tests**

- `summary_values_from_markdown_frontmatter` — file with `title`/`date` frontmatter + view fields `[title,date]` → summary.values contains both
- `summary_values_dotted_path` — `author: { name: "Ada" }` + path `author.name` → `"Ada"`
- `summary_values_empty_on_bad_file` — invalid JSON in a json collection → entry listed, `values` empty, sibling intact
- `yaml_build_entry_fields` — `key: value` yaml file → `fields.key == "value"`, empty body

- [ ] **Step 2: Run — expect FAIL**

Run: `cargo test --test content_catalog summary_values_from_markdown_frontmatter -- --nocapture`
Expected: FAIL

- [ ] **Step 3: Implement projection, yaml in `build_entry`/`render`, list cache + invalidation hooks**

- [ ] **Step 4: Run — expect PASS**

Run: `cargo test --test content_catalog -- --nocapture`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add src/content/catalog.rs src/content/mutation.rs src/content/lifecycle.rs tests/content_catalog.rs
git commit -m "feat(content): project list values and support yaml entries"
```

---

### Task 4: Daemon validate/save without `/__orso` for `content`-backed collections

**Files:**
- Modify: `src/content/mutation.rs` (`save_entry`)
- Optional small module: `src/content/validate.rs` for required-field checks against descriptor tree
- Test: `tests/content_mutation.rs`

**Interfaces:**
- Consumes: settings `content` non-empty containing `request.collection`
- Produces: `save_entry` branch:
  - If collection is settings-backed: do **not** require `content_endpoint`; apply fields/unset/body in process; `render(&kind, &merged_fields, body)`; light `validate_fields(&collection.fields, &merged)` (required keys present; wrong JSON types → `invalid_schema`); then existing write/checkpoint path
  - Else: existing `/__orso` `integration::patch` path unchanged
- `editable_collection` / reasons: settings-backed collections remain editable when preview is down

- [ ] **Step 1: Write failing tests in `tests/content_mutation.rs`**

- `save_settings_backed_without_preview` — `orso.json` content collection, no devserver endpoint → create/update markdown entry succeeds
- `save_settings_backed_requires_title` — required `title` missing → 422 / schema error
- `save_manifest_backed_still_needs_preview` — no `content` key, existing fixture → still errors with preview-down reason when endpoint missing

- [ ] **Step 2: Run — expect FAIL**

Run: `cargo test --test content_mutation save_settings_backed_without_preview -- --nocapture`
Expected: FAIL

- [ ] **Step 3: Implement local merge/validate/render branch in `save_entry`**

Merge update fields: start from parsed current frontmatter/JSON/YAML, apply `fields` + `unset`, then render. Create: render from request fields only.

- [ ] **Step 4: Run — expect PASS**

Run: `cargo test --test content_mutation save_settings_backed_without_preview save_settings_backed_requires_title save_manifest_backed_still_needs_preview -- --nocapture`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add src/content/mutation.rs src/content/validate.rs tests/content_mutation.rs
git commit -m "feat(content): save orso.json collections without preview endpoint"
```

---

### Task 5: Web types + list helpers for `view`

**Files:**
- Modify: `web/src/core/types.ts` (`ContentCollection`, `ContentEntrySummary`, kind union includes `yaml`)
- Modify: `web/src/modules/content/entryList.ts`
- Test: `web/src/modules/content/entryList.test.ts`

**Interfaces:**
- Produces:
  - `ContentView` type matching config
  - `ContentCollection.view?: ContentView`; `label?: string`
  - `ContentEntrySummary.values?: Record<string, unknown>`
  - `filterEntries(entries, query, view?)` — if view: case-insensitive match across `view.search ?? view.fields` values + `id`; else today’s id filter
  - `sortEntries(entries, view?, sortKey?, order?)` — honor view default or explicit key; compare scalar string/number; missing last
  - `primaryField(view): string` — `view.primary` ?? (`title` if in `fields`) ?? `id`
  - `formatCell(value: unknown): string` — boolean → `Yes`/`No`; Date-parseable string → locale date; object/array → truncated JSON; else `String(value)`; null/undefined → `""`

- [ ] **Step 1: Write failing tests in `entryList.test.ts`**

- filters by title value when `view.search` is `["title"]`
- sorts by date desc using `view.default`
- `formatCell` Yes/No and empty
- `primaryField` defaults

- [ ] **Step 2: Run — expect FAIL**

Run: `pnpm -C web test -- src/modules/content/entryList.test.ts`
Expected: FAIL

- [ ] **Step 3: Implement helpers + types**

- [ ] **Step 4: Run — expect PASS**

Run: `pnpm -C web test -- src/modules/content/entryList.test.ts`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add web/src/core/types.ts web/src/modules/content/entryList.ts web/src/modules/content/entryList.test.ts
git commit -m "feat(content): view-aware entry list helpers"
```

---

### Task 6: EntryList table UI

**Files:**
- Modify: `web/src/modules/content/EntryList.vue`
- Modify: `web/src/modules/content/EntryList.test.ts` (create if missing; drilldown plan had it — use/extend current test file)
- Add shadcn table under `web/src/components/ui/table` if absent
- Follow: `.claude/skills/using-shadcn-components/SKILL.md`

**Interfaces:**
- Consumes: Task 5 helpers; `collection.view`; `entries[].values`
- Behavior: if `collection.view?.fields?.length`, render table; else existing id list. Row click / primary cell → `open`. Keep filter input, create button, row `…` menu. Initial sort/search from `view.default`.

- [ ] **Step 1: Write failing component tests**

- with `view.fields: ["title","date"]` renders column headers and cell text from `values`
- without `view` still shows humanized id rows (regression)
- clicking a row emits `open` with id

- [ ] **Step 2: Run — expect FAIL**

Run: `pnpm -C web test -- src/modules/content/EntryList.test.ts`
Expected: FAIL

- [ ] **Step 3: Implement table + fallback in `EntryList.vue`**

- [ ] **Step 4: Run — expect PASS**

Run: `pnpm -C web test -- src/modules/content/EntryList.test.ts src/modules/content/entryList.test.ts`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add web/src/modules/content/EntryList.vue web/src/modules/content/EntryList.test.ts web/src/components/ui/table
git commit -m "feat(content): configurable entry list table from view"
```

---

### Task 7: Starter `orso.json` seed + docs touch

**Files:**
- Modify: `src/init.rs` (`starter_orso_json`)
- Modify: `src/init.rs` tests
- Modify: short note in `packages/astro/README.md` or `README.md` (one example `content` + `view` block; state manifest fallback)
- Optional: align in-repo `orso.json` only if needed for local site — prefer not to force-migrate `site/` in this task unless init/tests require it

**Interfaces:**
- `starter_orso_json` includes one `content` entry: `name: "posts"`, `path: "src/content/posts"`, `pattern: "*.md"`, `kind: "markdown"`, fields `title`/`date`, `view.fields: ["title","date"]`, `default.sort: "date"` / `order: "desc"` (matches `templates/astro-starter/src/content/collections.js`)

- [ ] **Step 1: Write failing init test**

- `starter_orso_json_includes_content_posts` — parsed JSON has `content[0].name === "posts"` and `view.fields` including `title`

- [ ] **Step 2: Run — expect FAIL**

Run: `cargo test --lib starter_orso_json_includes_content_posts -- --nocapture`
Expected: FAIL

- [ ] **Step 3: Implement seed + README example**

- [ ] **Step 4: Run — expect PASS**

Run: `cargo test --lib starter_orso_json -- --nocapture`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add src/init.rs packages/astro/README.md README.md
git commit -m "feat(init): seed orso.json content catalog example"
```

---

## Self-review (plan author)

| Spec requirement | Task |
| --- | --- |
| `orso.json` `content` schema + validate | 1 |
| Prefer `content` over manifest; `[]` fallback | 2 (+ Review Focus) |
| `view` on collections; list `values` projection | 2–3 |
| YAML kind | 2–3 |
| List cache + invalidate | 3 |
| Daemon save/validate without `/__orso` when `content` set | 4 |
| EntryList table + id-only fallback | 5–6 |
| Init seed + docs | 7 |
| No Settings UI / no codegen / no bridge split | omitted on purpose |

Review Focus items each have a named test in Tasks 2–4 and 6.

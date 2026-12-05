# Content schema builder Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Let authors configure `orso.json` `content` + `components` through a Settings form (Pages CMS–shaped tree, nested fields, view), with catalog/nav consuming groups and file singletons; keep the builder extractable for a later Content mount.

**Architecture:** Extend settings validation to a tagged content tree and `components` map. Catalog flattens editable leaves and returns a `nav` tree. Web settings store round-trips those keys. A Settings-agnostic `web/src/modules/content-schema/` module owns the builder UI; Settings mounts it; Content sidebar renders `nav`.

**Tech Stack:** Rust (`settings`, `content/catalog`, `http/content`), Vue 3 + Pinia + Vitest, existing Nuxt UI / shadcn-vue patterns in settings.

**Spec:** `docs/superpowers/specs/2026-11-29-content-schema-builder-design.md`

## Global Constraints

- Empty or absent `content` → Astro manifest catalog (unchanged).
- Omit `type` on a content node → treat as `collection` (back-compat with flat `ContentCollectionConfig`).
- Field editor types stay the current set; map `text`→string, `select`→enum; `rich-text` only on `body`.
- Unknown field `type` values are preserved in JSON; entry form shows `unsupported`/readonly.
- `ContentSchemaBuilder` must not import from `modules/settings` (Content can mount later).
- Do not mount the builder in Content in this plan.
- Unknown top-level `orso.json` keys stay preserved on save.
- Web tests: `pnpm -C web test -- <path>`. Rust: `cargo test --lib` / `--test content_catalog` / settings unit tests.

## Review Focus

1. **Flat legacy `content` without `type`** — still loads as collections; catalog unchanged for those projects.
2. **Save settings with only site-builder edits while `content` exists on disk** — must not drop `content`/`components`.
3. **Missing `component` ref** — Save returns `invalid_settings`; does not write.
4. **`type: "file"` leaf** — sidebar opens the entry form directly; no create-sibling control.
5. **Nested `group` with empty `content`** — validates; nav shows group with no children; no phantom collections.

## File structure

| Path | Responsibility |
| --- | --- |
| `src/settings.rs` | Parse/validate tree `content` + `components`; `ContentNode` replaces flat-only config |
| `src/content/catalog.rs` | Resolve components → descriptors; flatten leaves; build `nav` |
| `src/http/content.rs` | `GET` collections returns `{ collections, nav }` |
| `web/src/core/types.ts` | `ContentNode`, `ContentNavNode`, `components`, response shapes |
| `web/src/modules/settings/store.ts` | Draft + payload for `content` / `components` |
| `web/src/modules/content-schema/` | Pure model helpers + `ContentSchemaBuilder.vue` (+ field/view subcomponents) |
| `web/src/modules/settings/SettingsPanel.vue` | Mount builder in Content section |
| `web/src/modules/content/ContentPanel.vue` + `store.ts` | Render `nav`; file leaf → select entry |

---

### Task 1: Settings parse — content tree + components

**Files:**
- Modify: `src/settings.rs` (`ContentCollectionConfig` → `ContentNode`, `ProjectSettings.components`, `content_of`, unit tests)
- Modify: `web/src/core/types.ts` (`ContentNode`, `ProjectSettings.components?`)
- Test: `src/settings.rs` `#[cfg(test)]`

**Interfaces:**
- Produces:
  - `ContentNode { name, label?, type: "group"|"collection"|"file" (default collection), path?, pattern?, kind?, singleton?, fields?, view?, content?: Vec<ContentNode> }`
  - `ProjectSettings { …, content: Vec<ContentNode>, components: Map<String, Value> }` (components default empty; skip serialize if empty)
  - `content_of`: recursive validate; groups require no path; collection/file require path; unique names across flattened non-group and group names; `rich-text` only on `body`; field must have `type` xor `component`
  - Duplicate / missing path / bad component shape → field error key `"content"` or `"components"`

- [ ] **Step 1: Write failing unit tests**

- `content_group_and_file_parse` — spec example (group → posts collection + about file) → structured tree
- `content_omitted_type_is_collection` — flat `{name,path}` → `type == "collection"`
- `content_rejects_group_with_path` — group + path → Err
- `content_rejects_duplicate_names_nested` — same name in two nested collections → Err
- `components_parses_object` — `components.seo` object present on `ProjectSettings`
- `content_rejects_field_with_type_and_component` — both set → Err

- [ ] **Step 2: Run — expect FAIL**

Run: `cargo test --lib content_group_and_file_parse -- --nocapture`  
Expected: FAIL (types missing)

- [ ] **Step 3: Implement `ContentNode` + validation; update `collection_from_config` call sites to accept collection/file nodes only (temporary: flatten in settings tests only — catalog still uses old path until Task 3)**

Keep `ContentCollectionConfig` as a type alias or migrate call sites in the same commit so `cargo test --lib` compiles: prefer renaming to `ContentNode` and updating `catalog::collection_from_config` to read collection-shaped nodes (ignore groups by filtering in `list_collections` stub: `flatten_content` helper returning only collection/file).

- [ ] **Step 4: Run — expect PASS**

Run: `cargo test --lib settings::tests -- --nocapture`  
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add src/settings.rs src/content/catalog.rs web/src/core/types.ts
git commit -m "feat(settings): parse content tree and components in orso.json"
```

---

### Task 2: Resolve components + nested fields into descriptors

**Files:**
- Modify: `src/content/catalog.rs` (`fields_to_descriptor` → take components map; resolve `component`; nested `fields` arrays)
- Test: `tests/content_catalog.rs` and/or catalog unit tests

**Interfaces:**
- Consumes: `ProjectSettings.components`
- Produces: `fields_to_descriptor(fields: &Value, components: &Map<String, Value>) -> Result<Value, String>`
  - `component: "seo"` copies def from components (must exist); applies field-level `label` override into descriptor if present
  - Nested authoring `{ type:"object", fields:[...] }` → `{ type:"object", properties:{...} }`
  - `hidden: true` → omit from properties
  - Unknown `type` → `{ type:"unsupported", reason, required }`
  - Missing component → `Err` surfaced as settings/catalog error

- [ ] **Step 1: Write failing tests**

- `descriptor_resolves_component_ref`
- `descriptor_nests_object_fields`
- `descriptor_omits_hidden_fields`
- `descriptor_missing_component_errors`

- [ ] **Step 2: Run — expect FAIL**

Run: `cargo test --test content_catalog descriptor_resolves_component_ref -- --nocapture`  
Expected: FAIL

- [ ] **Step 3: Implement resolve + wire `collection_from_config` to pass `components`**

- [ ] **Step 4: Run — expect PASS**

Run: `cargo test --test content_catalog descriptor_ -- --nocapture`  
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add src/content/catalog.rs tests/content_catalog.rs
git commit -m "feat(content): resolve orso.json components into field descriptors"
```

---

### Task 3: Catalog flatten, file singleton, nav tree

**Files:**
- Modify: `src/content/catalog.rs` (`list_collections`, add `list_catalog` or extend return)
- Modify: `src/http/content.rs` (`collections` handler)
- Modify: `web/src/core/types.ts` (`ContentNavNode`, collections response)
- Test: `tests/content_catalog.rs`

**Interfaces:**
- Produces:
  - `ContentNavNode { name, label?, type: "group"|"collection"|"file", children?: ContentNavNode[] }`
  - `list_catalog(project) -> Result<(Vec<ContentCollection>, Vec<ContentNavNode>), ApiError>`
  - Flat `collections`: only `collection`/`file` nodes; `file` → `singleton: Some(file_id)` where id is file stem (or fixed id from filename without ext); `loader.base` = parent dir, `pattern` = filename
  - `nav`: mirrors settings tree (groups with children; leaves without children)
  - HTTP: `{ "collections": [...], "nav": [...] }`; when manifest fallback, `nav` is a flat list of collection nodes (one nav leaf per collection)
  - Settings validation: if any `component` ref used, refs must exist (call resolve during `content_of` or validate pass)

- [ ] **Step 1: Write failing tests**

- `catalog_flattens_group_children`
- `catalog_file_is_singleton`
- `catalog_nav_preserves_groups`
- `empty_content_array_uses_manifest` (still passes; nav flat)

- [ ] **Step 2: Run — expect FAIL**

Run: `cargo test --test content_catalog catalog_nav_preserves_groups -- --nocapture`  
Expected: FAIL

- [ ] **Step 3: Implement flatten + nav + HTTP shape**

- [ ] **Step 4: Run — expect PASS**

Run: `cargo test --test content_catalog -- --nocapture`  
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add src/content/catalog.rs src/http/content.rs tests/content_catalog.rs web/src/core/types.ts
git commit -m "feat(content): catalog nav tree and file singletons"
```

---

### Task 4: Settings store round-trips `content` + `components`

**Files:**
- Modify: `web/src/modules/settings/store.ts` (draft, `payload`, `apply`/`resetDraft`)
- Test: `web/src/modules/settings/store.test.ts`

**Interfaces:**
- Extends draft: `content: ContentNode[] | null` (`null` = omit/unset → do not write key; `[]` = write empty array / leave manifest mode after save semantics: writing `[]` is allowed), `components: Record<string, unknown> | null`
- `payload`: include `content`/`components` when draft has non-null values; when null, preserve existing keys from `d.settings` (same as unknown keys today)
- `dirty`: true when content/components differ from doc
- `setContent(nodes)`, `setComponents(map)` mutators

- [ ] **Step 1: Write failing tests**

- `payload_preserves_content_when_draft_null`
- `payload_writes_content_tree_when_set`
- `payload_preserves_components_when_unchanged`
- `dirty_when_content_edited`

- [ ] **Step 2: Run — expect FAIL**

Run: `pnpm -C web test -- src/modules/settings/store.test.ts`  
Expected: FAIL on new cases

- [ ] **Step 3: Implement draft/payload**

- [ ] **Step 4: Run — expect PASS**

Run: `pnpm -C web test -- src/modules/settings/store.test.ts`  
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add web/src/modules/settings/store.ts web/src/modules/settings/store.test.ts web/src/core/types.ts
git commit -m "feat(settings): round-trip content and components in settings draft"
```

---

### Task 5: Content-schema model helpers (pure TS)

**Files:**
- Create: `web/src/modules/content-schema/model.ts`
- Create: `web/src/modules/content-schema/model.test.ts`
- Create: `web/src/modules/content-schema/AGENTS.md` (one-liner: reusable schema builder; no settings imports)

**Interfaces:**
- `emptyCollection(): ContentNode`, `emptyFile()`, `emptyGroup()`, `emptyField()`, `emptyComponentDef()`
- `addChild(parent: ContentNode, child: ContentNode): ContentNode`
- `updateNode(tree: ContentNode[], path: number[], patch: Partial<ContentNode>): ContentNode[]`
- `removeNode(tree: ContentNode[], path: number[]): ContentNode[]`
- `moveNode(tree: ContentNode[], from: number[], to: number[]): ContentNode[]`
- `updateField(fields: unknown[], index: number, patch): unknown[]`
- `validateClient(tree, components): { path: string[]; message: string }[]` — duplicate names, missing path, type+component both set (mirror daemon rules enough for UX)

- [ ] **Step 1: Write failing tests for add/update/remove/move + validateClient duplicates**

- [ ] **Step 2: Run — expect FAIL**

Run: `pnpm -C web test -- src/modules/content-schema/model.test.ts`  
Expected: FAIL

- [ ] **Step 3: Implement helpers**

- [ ] **Step 4: Run — expect PASS**

- [ ] **Step 5: Commit**

```bash
git add web/src/modules/content-schema/
git commit -m "feat(content-schema): pure tree and field model helpers"
```

---

### Task 6: ContentSchemaBuilder UI + Settings mount

**Files:**
- Create: `web/src/modules/content-schema/ContentSchemaBuilder.vue`
- Create: `web/src/modules/content-schema/FieldSchemaEditor.vue`
- Create: `web/src/modules/content-schema/ViewSchemaEditor.vue`
- Create: `web/src/modules/content-schema/ContentSchemaBuilder.test.ts`
- Modify: `web/src/modules/settings/SettingsPanel.vue` (Content section)
- Modify: `web/src/modules/settings/SettingsPanel.test.ts`
- Skill: follow `.claude/skills/using-shadcn-components/SKILL.md` for controls

**Interfaces:**
- Props: `content: ContentNode[]`, `components: Record<string, unknown>`, `errors?: Record<string, string>`
- Emits: `update:content`, `update:components`
- Layout: left tree / right node editor / components tab (per spec)
- SettingsPanel: bind to store `setContent` / `setComponents`; empty CTA creates `content: []` then add first collection
- No import from `modules/settings` inside `content-schema/`

- [ ] **Step 1: Write failing component tests**

- renders tree labels
- add collection emits updated tree
- selecting collection shows path input
- components tab add emits components update

- [ ] **Step 2: Run — expect FAIL**

Run: `pnpm -C web test -- src/modules/content-schema/ContentSchemaBuilder.test.ts`  
Expected: FAIL

- [ ] **Step 3: Implement Vue components + mount in SettingsPanel**

- [ ] **Step 4: Run — expect PASS**

Run: `pnpm -C web test -- src/modules/content-schema/ContentSchemaBuilder.test.ts src/modules/settings/SettingsPanel.test.ts`  
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add web/src/modules/content-schema/ web/src/modules/settings/SettingsPanel.vue web/src/modules/settings/SettingsPanel.test.ts
git commit -m "feat(settings): mount content schema builder for orso.json"
```

---

### Task 7: Content sidebar nav + file leaves

**Files:**
- Modify: `web/src/modules/content/store.ts` (store `nav`, load from collections API)
- Modify: `web/src/modules/content/ContentPanel.vue` (nested nav; file → open singleton entry)
- Modify: `web/src/core/api.ts` if collections client types need `nav`
- Test: `web/src/modules/content/ContentPanel.test.ts`, store tests as needed

**Interfaces:**
- `collections` API client returns `{ collections, nav? }`; store keeps both; `validNav` filters unsupported leaves but keeps groups that still have valid descendants
- Group: non-button label or disclosure; collection: existing `openCollection`; file: `selectCollection` + auto `selectEntry` for singleton id
- Fallback: if `nav` absent, build flat nav from `collections` (manifest path)

- [ ] **Step 1: Write failing tests**

- sidebar renders nested group
- clicking file leaf opens entry (mock store)
- missing nav falls back to flat collections list

- [ ] **Step 2: Run — expect FAIL**

Run: `pnpm -C web test -- src/modules/content/ContentPanel.test.ts`  
Expected: FAIL

- [ ] **Step 3: Implement nav rendering + store**

- [ ] **Step 4: Run — expect PASS**

Run: `pnpm -C web test -- src/modules/content/ContentPanel.test.ts src/modules/content/store.ts` (store test path if present)  
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add web/src/modules/content/ web/src/core/api.ts web/src/core/types.ts
git commit -m "feat(content): nested nav for groups and file singletons"
```

---

### Task 8: Docs + starter example

**Files:**
- Modify: `packages/astro/README.md` (tree + components example; Settings UI mention)
- Modify: `src/init.rs` starter `orso.json` if it still uses flat-only content (optional `type: "collection"`; add a commented or second example only if it stays valid JSON — prefer one posts collection with explicit `"type":"collection"`)
- Modify: `web/src/modules/settings/AGENTS.md` (note Content section + content-schema module)

- [ ] **Step 1: Update docs/starter to match spec example shape (no broken JSON)**

- [ ] **Step 2: Run regression**

Run: `cargo test --lib settings::tests && cargo test --test content_catalog && pnpm -C web test -- src/modules/content-schema src/modules/settings/store.test.ts src/modules/settings/SettingsPanel.test.ts src/modules/content/ContentPanel.test.ts`  
Expected: PASS

- [ ] **Step 3: Commit**

```bash
git add packages/astro/README.md src/init.rs web/src/modules/settings/AGENTS.md
git commit -m "docs: content schema builder and tree-shaped orso.json"
```

---

## Self-review notes

- Spec coverage: settings UI, tree/components shape, daemon validate, catalog/nav, Content consume-only, tests, rollout order → Tasks 1–8.
- Builder not mounted in Content (explicit non-goal).
- Legacy flat content + save-without-dropping content covered in Review Focus + Tasks 1/4.

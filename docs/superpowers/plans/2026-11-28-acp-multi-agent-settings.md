# ACP multi-agent via Settings Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Let users add ACP Registry and local ACP assistants from Settings → Assistants, then start chats on them, with license ack and hash-pinned installs.

**Architecture:** Extend `agents.json` with optional metadata; merge file entries onto built-in defaults at load; add setup HTTP routes for registry cache/install and local argv upsert; grow AssistantSettings with an Add dialog; stop filtering the chat picker to only the four hard-coded ids. Phase 2 orchestration is not implemented.

**Tech Stack:** Rust daemon (`src/providers.rs`, `src/http/setup.rs`, new `src/runtime/acp_registry.rs`), Vue/Pinia settings + assistant modules, Vitest + `cargo test --lib`.

**Spec:** `docs/superpowers/specs/2026-11-28-acp-multi-agent-settings-design.md`

## Global Constraints

- Browser never speaks ACP; daemon only.
- Wire envelope stays `{error:{code,message}}`; provider list fields are additive only.
- No T3 Code branding or affiliation wording.
- Registry label in Add dialog: **"ACP Registry"** (approved exception to `rows.ts` “never show ACP” prose rule — that rule still applies to row descriptions and status copy).
- npx/uvx packages must be version-pinned; reject `@latest` and unpinned ranges.
- Binary installs verify SHA-256 when the registry supplies one.
- `POST .../acp-registry/{id}/add` requires `{ acceptLicense: true }` when the entry has `licenseUrl` (DimCode exempt).
- One ACP process per chat unchanged; no mid-chat provider switch; no delegate/child chats.
- Prefer extending `agents.json` over a second catalog file.

## Review Focus

- Empty or missing `agents.json` after first local add still lists all four built-ins (merge-on-load).
- Registry index fixture with an agent lacking host platform still omitted from `GET /api/setup/acp-registry`.
- Chat picker `ready` includes a user-added ready id that is not in the old `CHAT_PROVIDERS` four.
- Remove built-in via `DELETE /api/setup/agents/{id}` returns client error and leaves the file unchanged.
- License checkbox disabled path: Add stays disabled until checked when `licenseUrl` is present.

---

## File map

| File | Responsibility |
|------|----------------|
| `src/providers.rs` | `Provider` metadata fields; merge-on-load; parse/save/upsert/remove; reject `@latest` in acp argv |
| `src/runtime/acp_registry.rs` (new) | Fetch/cache registry JSON; filter platform; install binary/npx under `runtimes/acp-registry/<id>/<version>/` |
| `src/runtime/mod.rs` | Export the new module |
| `src/http/setup.rs` | Handlers: list registry, add registry, add local, delete user agent; extend `ProviderStatus` |
| `src/http/mod.rs` | Wire new routes |
| `src/http/chat.rs` | `list_providers` serializes additive metadata fields |
| `web/src/core/types.ts` | Wire types for registry agents, extended providers |
| `web/src/core/api.ts` | Client methods for new setup routes; widen `chatProviders` return type |
| `web/src/modules/assistant/rows.ts` | Badge/source on rows; Remove action; allow non-builtin ids in row builder |
| `web/src/modules/assistant/store.ts` | `addLocal`, `addRegistry`, `removeAgent` actions |
| `web/src/modules/settings/AddAssistantDialog.vue` (new) | Local + Registry tabs, license checkbox |
| `web/src/modules/settings/AssistantSettings.vue` | Add button, dialog, Remove on user rows |
| `web/src/modules/chat/providers.ts` | Drop hard filter that hides non-`CHAT_PROVIDERS` from `ready` |
| Tests colocated / `src/*/tests` as named per task | |

---

### Task 1: Extend `Provider` parse/save with merge-on-load

**Files:**
- Modify: `src/providers.rs`
- Test: `src/providers.rs` (`mod tests`)

**Interfaces:**
- Consumes: existing `parse` / `load` / `default_providers`
- Produces:
  - `Provider { id, command, acp, display_name: Option<String>, source: ProviderSource, registry_id: Option<String>, version: Option<String>, license: Option<String>, license_url: Option<String>, repository: Option<String>, accepted_license_at: Option<String> }`
  - `enum ProviderSource { Builtin, Local, Registry }` (serde: `"builtin"|"local"|"registry"`; omit/`builtin` for defaults)
  - `pub fn load(path: Option<&Path>) -> Result<Vec<Provider>, ApiError>` — **defaults first, file overlays by id, then appends unknown ids**
  - `pub fn save(path: &Path, providers: &[Provider]) -> Result<(), ApiError>` — writes only non-default-equivalent entries that have file-worthy overrides/metadata OR all user-sourced entries; simplest correct rule: write the full map of every provider that differs from pure defaults **or** has `source != Builtin`
  - `pub fn upsert_local(path: &Path, id: &str, display_name: &str, acp: Vec<String>) -> Result<Provider, ApiError>`
  - `pub fn remove_user(path: &Path, id: &str) -> Result<(), ApiError>` — Err if id is a built-in default id with no user overlay worth deleting, or if `source` would be Builtin-only
  - `pub fn reject_unpinned_acp(acp: &[String]) -> Result<(), String>` — errors if any arg is `@latest` or matches `pkg@latest`

- [ ] **Step 1: Write the failing tests**

```rust
#[test]
fn load_merges_file_onto_defaults() {
    let dir = tempfile::tempdir().unwrap();
    let path = dir.path().join("agents.json");
    std::fs::write(&path, r#"{"dsh":{"acp":["dsh","--profile","acp"],"displayName":"DSH","source":"local"}}"#).unwrap();
    let providers = load(Some(&path)).unwrap();
    assert!(providers.iter().any(|p| p.id == "cursor"));
    let dsh = providers.iter().find(|p| p.id == "dsh").unwrap();
    assert_eq!(dsh.acp, ["dsh", "--profile", "acp"]);
    assert_eq!(dsh.display_name.as_deref(), Some("DSH"));
    assert_eq!(dsh.source, ProviderSource::Local);
}

#[test]
fn rejects_latest_in_acp() {
    assert!(reject_unpinned_acp(&["npx".into(), "--yes".into(), "@x/y@latest".into()]).is_err());
}

#[test]
fn remove_user_rejects_builtin_id() {
    let dir = tempfile::tempdir().unwrap();
    let path = dir.path().join("agents.json");
    assert!(remove_user(&path, "claude").is_err());
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `cargo test --lib providers::tests::load_merges_file_onto_defaults providers::tests::rejects_latest_in_acp providers::tests::remove_user_rejects_builtin_id -- --nocapture`  
Expected: FAIL (missing types/fns or merge behavior)

- [ ] **Step 3: Implement metadata fields, merge `load`, `save`, `upsert_local`, `remove_user`, `reject_unpinned_acp`**

Keep legacy array/`{command,acp}` parse. Empty `acp` on unknown legacy ids remains allowed for parse compatibility; `upsert_local` requires non-empty `acp`. Update `parses_custom_registry` only if merge changes its expectations — prefer a new merge test over breaking the old parse unit test (parse can stay file-only; **merge lives in `load`**).

- [ ] **Step 4: Run tests to verify they pass**

Run: `cargo test --lib providers::`  
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add src/providers.rs
git commit -m "$(cat <<'EOF'
feat(providers): merge agents.json metadata onto built-in defaults

EOF
)"
```

---

### Task 2: ACP registry cache + install module

**Files:**
- Create: `src/runtime/acp_registry.rs`
- Modify: `src/runtime/mod.rs`
- Test: `src/runtime/acp_registry.rs` (`mod tests`) with fixture JSON under `src/runtime/testdata/acp-registry-fixture.json` (Create)

**Interfaces:**
- Consumes: runtime store root (`PathBuf`), host target string already used by managed runtimes
- Produces:
  - `pub struct RegistryAgent { pub id, name, description, version, license, license_url, repository, platforms: Vec<String> }`
  - `pub struct AcpRegistry { /* cache path + runtime root */ }`
  - `impl AcpRegistry { pub fn from_runtime_dir(runtime_dir: &Path) -> Self; pub fn list_cached_or_fetch(&self) -> Result<Vec<RegistryAgent>, ApiError>; pub fn list_for_platform(&self, platform: &str) -> Result<Vec<RegistryAgent>, ApiError>; pub fn install(&self, agent_id: &str, accept_license: bool) -> Result<InstalledAgent, ApiError>; }`
  - `pub struct InstalledAgent { pub id: String, pub version: String, pub acp: Vec<String>, pub license_url: Option<String>, pub display_name: String, pub repository: Option<String>, pub license: Option<String> }`
  - Official index URL constant: `https://cdn.agentclientprotocol.com/registry/v1/latest/registry.json`
  - Cache file: `{runtime_dir}/acp-registry/index-cache.json` with fetched-at; serve stale cache if fetch fails and cache age ≤ 24h
  - Install dir: `{runtime_dir}/acp-registry/{id}/{version}/`
  - Prefer `distribution.npx` (pinned) on all platforms when present; else binary for host platform with SHA-256 verify when field present

- [ ] **Step 1: Write the failing tests** (parse fixture, filter platform, refuse add without license when `license_url` set, reject `@latest` package in fixture mutation)

```rust
#[test]
fn filters_agents_missing_host_platform() { /* fixture has agent only linux-x86_64; platform darwin-aarch64 → omitted unless npx present */ }

#[test]
fn install_requires_license_ack_when_license_url_set() { /* accept_license false → ApiError */ }
```

Use fixture bytes only — no network in unit tests. Inject index via `AcpRegistry::from_index_json_for_test` or write cache file in tempdir.

- [ ] **Step 2: Run tests to verify they fail**

Run: `cargo test --lib acp_registry::`  
Expected: FAIL

- [ ] **Step 3: Implement `AcpRegistry`**

- [ ] **Step 4: Run tests to verify they pass**

Run: `cargo test --lib acp_registry::`  
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add src/runtime/acp_registry.rs src/runtime/mod.rs src/runtime/testdata/acp-registry-fixture.json
git commit -m "$(cat <<'EOF'
feat(runtime): cache and install ACP Registry agents

EOF
)"
```

---

### Task 3: Setup HTTP routes + status fields

**Files:**
- Modify: `src/http/setup.rs`
- Modify: `src/http/mod.rs`
- Modify: `src/http/chat.rs` (`list_providers` JSON)
- Test: `src/http/setup.rs` (`mod tests`) and/or `tests/setup.rs` if HTTP integration patterns already live there

**Interfaces:**
- Consumes: Task 1 `upsert_local` / `remove_user` / `save`; Task 2 `AcpRegistry`
- Produces routes:
  - `GET /api/setup/acp-registry` → `{ agents: [...] }`
  - `POST /api/setup/acp-registry/{id}/add` body `{ acceptLicense: bool }` → provider status JSON (same camelCase as one `ProviderStatus`, plus optional `source`/`licenseUrl`)
  - `POST /api/setup/agents/local` body `{ id, displayName, acp: string[] }` → provider status
  - `DELETE /api/setup/agents/{id}` → `{ deleted: id }`
- Extend `ProviderStatus` with optional `source: Option<String>`, `license_url: Option<String>` (`#[serde(skip_serializing_if = "Option::is_none")]`)
- Use `display_name` from `Provider` when set for `name`
- After registry install, upsert `agents.json` with `source: registry`, metadata, `accepted_license_at` ISO-8601 UTC, `acp` from `InstalledAgent`
- `list_providers` includes optional `displayName`, `source`, `licenseUrl`, `version` when present

- [ ] **Step 1: Write failing handler/unit tests** for local add validation (empty acp → 400), delete builtin → 400, add without acceptLicense → 400 (registry path with stub registry)

- [ ] **Step 2: Run tests to verify they fail**

Run: `cargo test --lib setup::` (and `cargo test --test setup` if applicable)  
Expected: FAIL

- [ ] **Step 3: Implement handlers + router wiring**

- [ ] **Step 4: Run tests to verify they pass**

Run: `cargo test --lib setup:: providers:: acp_registry::`  
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add src/http/setup.rs src/http/mod.rs src/http/chat.rs
git commit -m "$(cat <<'EOF'
feat(setup): APIs to add local and ACP Registry assistants

EOF
)"
```

---

### Task 4: Web wire types + API client

**Files:**
- Modify: `web/src/core/types.ts`
- Modify: `web/src/core/api.ts`
- Test: extend an existing api/types test if present; otherwise assert via store tests in Task 5

**Interfaces:**
- Consumes: Task 3 routes
- Produces:
  - `SetupProvider` gains optional `source?: "builtin" | "local" | "registry"`, `licenseUrl?: string | null`
  - `AcpRegistryAgent { id, name, description, version, license?, licenseUrl?, repository?, platforms: string[] }`
  - `api.acpRegistry(): Promise<AcpRegistryAgent[]>`
  - `api.addAcpRegistryAgent(id: string, acceptLicense: boolean): Promise<SetupProvider>`
  - `api.addLocalAgent(body: { id: string; displayName: string; acp: string[] }): Promise<SetupProvider>`
  - `api.removeAgent(id: string): Promise<{ deleted: string }>`
  - `chatProviders()` return type includes optional `displayName?`, `source?`, `licenseUrl?`, `version?`

- [ ] **Step 1: Add types and client methods**

- [ ] **Step 2: `pnpm -C web exec vue-tsc --noEmit` (or `pnpm -C web build` if that is the repo’s typecheck)**  
Expected: PASS for these types (or only pre-existing errors unrelated)

- [ ] **Step 3: Commit**

```bash
git add web/src/core/types.ts web/src/core/api.ts
git commit -m "$(cat <<'EOF'
feat(web): API client for ACP Registry and local assistants

EOF
)"
```

---

### Task 5: Assistant store + rows for user-added agents

**Files:**
- Modify: `web/src/modules/assistant/rows.ts`
- Modify: `web/src/modules/assistant/store.ts`
- Test: `web/src/modules/assistant/rows.test.ts`, `web/src/modules/assistant/store.test.ts`

**Interfaces:**
- Consumes: Task 4 API methods
- Produces:
  - `AssistantRow` gains `agentSource: "builtin" | "local" | "registry"` (default builtin) and `removable: boolean`
  - `RowAction` may include `"remove"` **or** Remove is a separate control in settings (prefer separate button; keep `RowAction` unchanged if cleaner)
  - `store.addLocalAgent(...)`, `store.addRegistryAgent(id, acceptLicense)`, `store.removeAgent(id)` — each reloads setup status on success
  - Row builder uses `provider.name` from daemon; description for registry/local: `"Third-party assistant."` / `"Local command."` (no “ACP”/“CLI” in row description)

- [ ] **Step 1: Write failing tests** for row badge/removable and store add/remove calling daemon mocks

- [ ] **Step 2: Run** `pnpm -C web test -- src/modules/assistant/rows.test.ts src/modules/assistant/store.test.ts`  
Expected: FAIL

- [ ] **Step 3: Implement**

- [ ] **Step 4: Run same tests**  
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add web/src/modules/assistant/rows.ts web/src/modules/assistant/rows.test.ts web/src/modules/assistant/store.ts web/src/modules/assistant/store.test.ts
git commit -m "$(cat <<'EOF'
feat(assistant): store actions for adding and removing user agents

EOF
)"
```

---

### Task 6: AddAssistantDialog + AssistantSettings UI

**Files:**
- Create: `web/src/modules/settings/AddAssistantDialog.vue`
- Create: `web/src/modules/settings/AddAssistantDialog.test.ts`
- Modify: `web/src/modules/settings/AssistantSettings.vue`
- Modify: `web/src/modules/settings/AssistantSettings.test.ts`

**Interfaces:**
- Consumes: Task 5 store actions; `api.acpRegistry`
- Produces: dialog with tabs/sections **Local command** and **ACP Registry**; license checkbox + disabled Add until checked when `licenseUrl` present; Settings **Add assistant** opens it; user rows show Local/Registry badge and Remove

Exact compliance sentence in dialog:  
`Registry assistants are third-party software. Review each agent’s license before adding it.`

- [ ] **Step 1: Write failing UI tests** (license gate; local submit calls `addLocalAgent`; remove calls `removeAgent`)

- [ ] **Step 2: Run** `pnpm -C web test -- src/modules/settings/AddAssistantDialog.test.ts src/modules/settings/AssistantSettings.test.ts`  
Expected: FAIL

- [ ] **Step 3: Implement dialog + wire Settings** (use existing Nuxt UI / shadcn-vue patterns already in settings)

- [ ] **Step 4: Run same tests**  
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add web/src/modules/settings/AddAssistantDialog.vue web/src/modules/settings/AddAssistantDialog.test.ts web/src/modules/settings/AssistantSettings.vue web/src/modules/settings/AssistantSettings.test.ts
git commit -m "$(cat <<'EOF'
feat(settings): Add assistant dialog for local and registry agents

EOF
)"
```

---

### Task 7: Chat provider picker includes user-added agents

**Files:**
- Modify: `web/src/modules/chat/providers.ts`
- Modify: `web/src/modules/chat/providers` tests if present (`store`/composer tests that assert `CHAT_PROVIDERS`)
- Test: `web/src/modules/chat/providers` — locate existing test file (`*.test.ts` near providers) or add `web/src/modules/chat/providers.test.ts`

**Interfaces:**
- Consumes: extended `chatProviders()` + assistant `chatReadyProviders`
- Produces: `ready` computed includes **any** chat-ready provider id from the assistant snapshot (or daemon list), not only `CHAT_PROVIDERS.includes(id)`. Keep `CHAT_PROVIDERS` only as a soft default-order hint if still useful, or stop using it as an allowlist.
- Prefer `displayName` from API when presenting labels where the picker currently uses id/maps.

- [ ] **Step 1: Write failing test** — snapshot marks `dsh` chatReady → `ready` includes `dsh`

- [ ] **Step 2: Run test**  
Expected: FAIL (filtered out by `CHAT_PROVIDERS`)

- [ ] **Step 3: Remove allowlist filter; show displayName when provided**

- [ ] **Step 4: Run** `pnpm -C web test -- src/modules/chat/`  
Expected: PASS for providers-related tests

- [ ] **Step 5: Commit**

```bash
git add web/src/modules/chat/providers.ts web/src/modules/chat/providers.test.ts
git commit -m "$(cat <<'EOF'
feat(chat): list user-added ACP assistants in the provider picker

EOF
)"
```

---

### Task 8: Docs touch-up + architecture check

**Files:**
- Modify: `docs/agent-runtimes.md` — short section on `acp-registry/` installs and Settings add flow
- Modify: spec status line to note Phase 1 planned
- Verify: `cargo test --test architecture` and `pnpm -C web test src/architecture.test.ts` if structural imports changed

- [ ] **Step 1: Update `docs/agent-runtimes.md` with registry install path and “no live CDN in unit tests” note**

- [ ] **Step 2: Run** `cargo test --test architecture` and `pnpm -C web test -- src/architecture.test.ts`  
Expected: PASS

- [ ] **Step 3: Commit**

```bash
git add docs/agent-runtimes.md docs/superpowers/specs/2026-11-28-acp-multi-agent-settings-design.md
git commit -m "$(cat <<'EOF'
docs: document ACP Registry installs beside managed runtimes

EOF
)"
```

---

## Spec coverage checklist

| Spec item | Task |
|-----------|------|
| Merge/extend `agents.json` metadata | 1 |
| Registry fetch/cache/install + SHA / pin | 2 |
| Setup APIs + additive provider fields | 3 |
| Web API/types | 4 |
| Assistant store/rows | 5 |
| Settings Add UX + license gate | 6 |
| Chat picker | 7 |
| Compliance copy / no T3 branding | 6 (+ Global Constraints) |
| Phase 2 orchestration | Explicitly omitted |
| `docs/agent-runtimes.md` | 8 |

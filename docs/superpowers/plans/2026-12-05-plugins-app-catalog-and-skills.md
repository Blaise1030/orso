# Partner Plugins — Plan 2: Catalog in the app and skill installs

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** orso fetches and checks the signed plugin catalog, shows it on a per-project **Plugins** tab, and installs or removes a plugin's skill in the project.

**Architecture:**
- A new `plugins` module (`src/plugins/`, `web/src/modules/plugins/`).
- The daemon fetches the catalog and its signature from the `plugins-api` Worker, then verifies the signature. A public key set through config overrides the compiled-in one.
- The daemon caches the last verified catalog under `runtime_dir/plugins/`. It falls back to a catalog compiled into the binary.
- Installing a skill downloads the tarball, checks its sha256, unpacks it safely into `{project}/.agents/skills/<id>/`, and records the install.
- The web tab lists entries with the Partner disclosure, and a Connect dialog opens the referral link and installs.

**Tech Stack:** Rust (axum 0.8, reqwest async, `ed25519-dalek` 2, `semver` 1, `sha2`, `flate2`, `tar`, `base64`), Vue 3 + `@nuxt/ui` 4 + TanStack Query, vitest, Playwright.

**Spec:** `docs/superpowers/specs/2026-12-05-partner-plugins-design.md`. This plan covers spec phasing slices 1–2. Slices 3–4 go in Plan 3: MCP secrets and `session/new` wiring, the index skill, `orso ctl suggest-plugin`, and `PartnerCard` in chat.

## Global Constraints

- **Catalog wire shape:** `{ "schema": 1, "generated_at": string, "entries": CatalogEntry[] }`. This is the format `services/plugins-api/src/catalog-types.ts` produces. Its JSON field names are snake_case (`when_to_suggest`, `referral_url`, `min_app_version`), and the Rust side must parse them as written.
- **Signature:** ed25519 over the exact bytes of the catalog body, as base64 (standard) text from `/v1/catalog.sig`. The public key is the raw 32-byte key, base64, from `services/plugins-api/catalog-public-key.txt`.
- **Routes:** `GET <origin>/v1/catalog` and `GET <origin>/v1/catalog.sig`.
- **Cache:** refresh after 24h. If the fetch or the signature check fails, use the last verified cache, then the bundled copy.
- **Entries this app version can't use:** an unknown `category`, a newer `min_app_version` or an unknown `mcp.transport` hides the entry. Don't treat these as errors.
- **`id`:** must match `^[a-z0-9-]{1,40}$`. Categories are `email` | `hosting` | `analytics` | `design`.
- **Featured-only entries:** `partner: null`, or `referral_url: null`, means featured only. These show no Partner badge and no disclosure.
- **Skill tarball:** it must match `skill.sha256`. Unpacking rejects absolute paths, `..`, and symlinks or hardlinks, and caps the total unpacked size at 5 MB. It writes only under `{project}/.agents/skills/<id>/`.
- **Disclosure:** the UI draws the Partner badge and disclosure line from catalog data, never from agent text.
- **Routes and errors:** new `/api/*` routes use the normal auth middleware and the standard error envelope `{"error":{"code","message",...}}`.
- **Tests:** never hit the network.
- **Placement:** follow `docs/conventions/architecture.md`. A new module gets every folder, an `AGENTS.md`/`CLAUDE.md` per folder, and CODEOWNERS lines in the same change. The new `AppState` field, the events and the `src/fs.rs` helper are Platform seams, so call them out in the PR.
- **UI kit:** the web UI uses `@nuxt/ui` components imported one by one (`@nuxt/ui/components/<Name>.vue`) and `i-hugeicons-*` icons, not shadcn.

## Decisions this plan adds (not in the spec)

- **Where the page lives.** The Plugins page is a **project tab** (`/p/:id/plugins`), because installs are per project. That also means `src/static.rs` needs no change.
- **Where data lives.** The cache and the install list go under `Config.runtime_dir`:
  - `runtime_dir/plugins/catalog-cache.json`
  - `runtime_dir/plugins/projects/<project-id>/installs.json`

  The spec said `~/.config/orso/projects/...`. `runtime_dir` is already the daemon's machine-local, test-overridable data root (`ORSO_RUNTIME_DIR`), and `~/.config/orso` has no shared helper. Plan 3's secrets follow the same root.
- **Catalog URL and key.**
  - The catalog URL is `Config.plugins_catalog_url: Option<String>`. It defaults to the compile-time `option_env!("ORSO_PLUGINS_CATALOG_URL")`, and the flag `--plugins-catalog-url` (env `ORSO_PLUGINS_CATALOG_URL`) overrides it.
  - `Config.plugins_public_key: Option<String>` (flag `--plugins-public-key`, env `ORSO_PLUGINS_PUBLIC_KEY`) overrides the compiled-in key.
  - If no URL or no usable key is available, the daemon does not fetch at all and serves the bundled catalog. This is today's state, because the committed key is the placeholder.
  - Local development with real entries: run the Worker with `wrangler dev` using the test key, then start orso with `ORSO_PLUGINS_CATALOG_URL=http://127.0.0.1:8787/v1/catalog` and `ORSO_PLUGINS_PUBLIC_KEY=<test public key>`.
- **Bundled catalog.** `src/plugins/bundled-catalog.json` is committed as an empty document and embedded with `include_str!`. Because it's compiled in, it's trusted without a signature. Release builds refresh it from the live Worker later; that's a Plan 3 follow-up.
- **API response shapes.** `GET /api/plugins/catalog` returns `{ "source": "remote"|"cache"|"bundled", "stale": bool, "entries": CatalogEntry[] }`, with entries in the catalog's own snake_case. The project install list returns `{ "installed": [{ "id", "installedAt" }], "skillFolders": string[] }` in camelCase, like the rest of the app's API. `skillFolders` lists catalog ids whose skill folder exists in the project.
- **Bad entries.** One malformed entry is skipped, and the rest of a verified catalog still shows.
- **Skill folder already present.** If `.agents/skills/<id>/` exists (for example, a teammate committed it), installing records the plugin and **leaves the files as they are**. Nothing is downloaded.
- **MCP entries.** Plan 2 installs the skill part of every entry. For entries with `mcp`, the dialog shows the line "Agent tools for this plugin arrive in a later update." Plan 3 adds key collection.
- **Referral link.** It opens with `window.open(url, "_blank", "noopener,noreferrer")`. The Tauri shell already routes that to the system browser (`open_external`).

## Review Focus

1. **A verified catalog with one malformed entry** shows every other entry, with no error. → Task 1.
2. **Network down and a stale cache:** the stale *verified* cache is served with `stale: true`, not the empty bundled catalog. → Task 2.
3. **A hostile tarball** (symlink, hardlink, `..`, absolute path, over 5 MB unpacked, wrong sha256) is rejected, nothing is written, and the project folder is untouched. → Task 3.
4. **Installing when `.agents/skills/<id>/` already exists** records the install and doesn't change any file. → Task 3.
5. **Today's placeholder key** means no fetch is attempted, the page loads instantly from the bundled catalog, and there's no crash or error state. → Tasks 2 and 4.

---

### Task 1: Catalog types, signature check and filtering (pure)

**Files:**
- Create: `src/plugins/mod.rs`, `src/plugins/catalog.rs`, `src/plugins/AGENTS.md`, `src/plugins/CLAUDE.md` (same content as AGENTS.md; copy how `src/github/` does it)
- Modify: `src/lib.rs` (add `pub mod plugins;` in alphabetical order)
- Modify: `Cargo.toml` (add `ed25519-dalek = "2"` and `semver = "1"`)
- Modify: `.github/CODEOWNERS`. Add a `# plugins` group under "Growth & docs" (next to `/services/plugins-api/`) with `/src/plugins/`, `/tests/plugins/`, `/web/src/modules/plugins/` and `/e2e/specs/plugins/`, aligned like the neighbouring lines.
- Test: unit tests inline in `src/plugins/catalog.rs`

**Interfaces (produces, `src/plugins/catalog.rs`, re-exported from `mod.rs`):**
- Serde types that mirror the Worker's types, keeping snake_case field names:
  - `pub struct CatalogEntry { id: String, name: String, category: Category, summary: String, when_to_suggest: String, logo: String, partner: Option<Partner>, skill: SkillRef, mcp: Option<McpSpec>, min_app_version: String }`
  - `pub enum Category { Email, Hosting, Analytics, Design }` (serde lowercase)
  - `pub struct Partner { referral_url: Option<String>, disclosure: String }`
  - `pub struct SkillRef { url: String, sha256: String }`
  - `pub enum McpSpec { Stdio { package: String, env: Vec<EnvVar> }, Http { url: String, env: Vec<EnvVar> } }` (internally tagged on `transport`, lowercase)
  - `pub struct EnvVar { name: String, label: String, secret: bool }`

  All fields are `pub`, and the types derive `Serialize, Deserialize, Clone, Debug, PartialEq`.
- `pub fn decode_public_key(b64: &str) -> Option<ed25519_dalek::VerifyingKey>`. Trim the input first. Return `None` for anything that isn't base64 of exactly 32 bytes, including `REPLACE_WITH_PRODUCTION_PUBLIC_KEY`.
- `pub fn compiled_public_key() -> Option<VerifyingKey>`. Wraps `decode_public_key(include_str!("../../services/plugins-api/catalog-public-key.txt"))`.
- `pub fn verify(body: &[u8], sig_b64: &str, key: &VerifyingKey) -> bool`. Uses `verify_strict`. A malformed signature returns `false` and never panics.
- `pub fn parse_entries(body: &str, app_version: &str) -> Result<Vec<CatalogEntry>, String>`:
  - Parse the document as `serde_json::Value`. Return `Err` if the JSON is invalid, `schema != 1`, or `entries` isn't an array.
  - Deserialize each entry on its own and skip entries that fail. This covers an unknown category or transport and missing fields.
  - Also skip entries whose `id` fails the regex, and entries whose `min_app_version` doesn't parse or is greater than `app_version` (`semver`).
  - Keep catalog order.

- [ ] **Step 1: Write the failing unit tests** in `catalog.rs` (`#[cfg(test)]`). Use the committed test keypair in `services/plugins-api/test/fixtures/`. The tests verify against `test-public-key.txt`, and sign with `ed25519_dalek::SigningKey` built from a fixed seed made inside the test. Don't parse the PEM.
  - `decode_public_key`: the placeholder → `None`; `""` → `None`; base64 of 31 bytes → `None`; the test public key → `Some`.
  - `compiled_public_key()` → `None`. This pins today's placeholder. Comment that this test changes when the real key lands.
  - `verify`:
    - a good signature → `true`
    - one body byte flipped → `false`
    - `sig_b64 = "!!"` → `false`
    - a signature from another key → `false`
  - `parse_entries`:
    - a valid two-entry document → 2 entries in order
    - `schema: 2` → `Err`
    - `entries: {}` → `Err`
    - invalid JSON → `Err`
    - three entries where the middle has `"category": "payments"` → the other 2 come back (Review Focus 1)
    - an entry missing `summary` → skipped
    - `"transport": "sse"` → skipped
    - `id: "Bad!"` → skipped
    - `min_app_version: "99.0.0"` with app `0.1.20` → skipped
    - `min_app_version: "0.1.20"` → kept
    - `min_app_version: "1.2"` → skipped
    - `partner: null` → kept, with `partner` `None`
    - `{ "referral_url": null, "disclosure": "" }` → kept
- [ ] **Step 2: Run `cargo test --lib plugins::`.** Expected: FAIL (module missing).
- [ ] **Step 3: Implement the types and functions above.** Write `AGENTS.md` (short): what the module owns, the data locations from "Decisions", that the catalog body is verified as received bytes, and that the bundled catalog comes from `bundled-catalog.json`.
- [ ] **Step 4: Run `cargo test --lib plugins:: && cargo clippy --all-targets --locked -- -D warnings`.** Expected: PASS. The `Cargo.lock` update comes from `cargo build`; never edit it by hand.
- [ ] **Step 5: Commit.** Message: `feat(plugins): catalog types, signature check and entry filtering`

---

### Task 2: Catalog source (fetch, cache, fallback) and `GET /api/plugins/catalog`

**Files:**
- Create: `src/plugins/source.rs`, `src/plugins/http.rs`, `src/plugins/bundled-catalog.json` (`{"schema":1,"generated_at":"1970-01-01T00:00:00.000Z","entries":[]}`)
- Modify: `src/config.rs`. Add `pub plugins_catalog_url: Option<String>` and `pub plugins_public_key: Option<String>`. In `Default`, set the URL to `option_env!("ORSO_PLUGINS_CATALOG_URL").map(String::from)` and the key to `None`.
- Modify: `src/main.rs`. Add `#[arg(long, env = "ORSO_PLUGINS_CATALOG_URL")] plugins_catalog_url: Option<String>` and `#[arg(long, env = "ORSO_PLUGINS_PUBLIC_KEY")] plugins_public_key: Option<String>` next to `runtime_dir`. A flag value overrides the default.
- Modify: `src/state.rs`. Add the field `pub plugins: Arc<crate::plugins::PluginCatalog>`, built in `with_options` from `config`.
- Modify: `src/http/mod.rs`. Add `pub use crate::plugins::http as plugins;` and `.route("/api/plugins/catalog", get(plugins::catalog))`.
- Modify: `docs/architecture.md` (the new `AppState` field, as `docs/CLAUDE.md` requires)
- Create: `tests/plugins/plugins.rs`, plus a `[[test]] name = "plugins" path = "tests/plugins/plugins.rs"` entry in `Cargo.toml`

**Interfaces:**
- Consumes (Task 1): `parse_entries`, `verify`, `decode_public_key`, `compiled_public_key`, `CatalogEntry`.
- Produces, in `src/plugins/source.rs`:
  - `pub struct PluginCatalog { /* url: Option<String>, key: Option<VerifyingKey>, cache_path: PathBuf, app_version: String, client: reqwest::Client */ }`
  - `PluginCatalog::new(config: &Config) -> Self`:
    - key: `config.plugins_public_key` decoded, else `compiled_public_key()`
    - `cache_path = config.runtime_dir.join("plugins/catalog-cache.json")`
    - `app_version = crate::version()`
    - client: `reqwest::Client` with user agent `concat!("orso/", env!("CARGO_PKG_VERSION"))` and a 15s timeout
  - `pub enum Source { Remote, Cache, Bundled }`, serde lowercase.
  - `pub struct CatalogView { pub source: Source, pub stale: bool, pub entries: Vec<CatalogEntry> }`, serialized as `{source, stale, entries}`.
  - `pub async fn PluginCatalog::view(&self) -> CatalogView`. It never errors. The order is:
    1. If there's no URL or no key, return bundled, `stale: false`.
    2. If the cache is fresh (under 24h) and still verifies, return `Cache` with `stale: false`.
    3. Otherwise fetch the body and the `.sig`. The `.sig` URL is the catalog URL with `.sig` appended.
       - On success, a verified body, and a successful parse, write the cache and return `Remote`.
    4. Otherwise, if the cache verifies and parses, return `Cache` with `stale: true` (Review Focus 2).
    5. Otherwise return bundled with `stale: true`.
  - `pub async fn PluginCatalog::entry(&self, id: &str) -> Option<CatalogEntry>`. Looks the id up in `view()`.
  - Cache file JSON: `{ "fetched_at": <unix secs>, "body": "<exact catalog text>", "sig": "<base64>" }`. Re-verify on every read, so a tampered cache is ignored. Write it with `crate::fs::write_private` (moved in Task 3). Until then, write with `std::fs::write` into a temp file and `rename`, and Task 3 switches it.
  - Bundled entries: `parse_entries(include_str!("bundled-catalog.json"), app_version)`, with no signature check.
- Produces, in `src/plugins/http.rs`: `pub async fn catalog(State(state): State<AppState>) -> Json<CatalogView>`.

- [ ] **Step 1: Write the failing integration tests** in `tests/plugins/plugins.rs`. Follow `tests/github/github.rs`:
  - Inline `AppState::with_scaffold_install(Config { runtime_dir: tmp, plugins_catalog_url: Some(..), plugins_public_key: Some(test_pub_b64), no_auth: true, ..Default::default() }, false)`.
  - A local `call(...)` helper.
  - A fake catalog server: an axum `Router` on `127.0.0.1:0` serving `/v1/catalog` and `/v1/catalog.sig`. The test controls the bodies and status through shared state, and counts requests.
  - Sign in the test with an `ed25519_dalek::SigningKey` from a fixed seed, and pass its public key through `plugins_public_key`.

  Cases:
  - `no_url_serves_bundled`: `plugins_catalog_url: None` → 200, `source: "bundled"`, `entries: []`, `stale: false`, and the fake server got 0 requests.
  - `placeholder_key_serves_bundled_without_fetching`: a URL is set and `plugins_public_key: None` (so the compiled placeholder applies) → bundled, and 0 requests (Review Focus 5).
  - `verified_remote_is_served_and_cached`: → `source: "remote"`, 1 entry. A second call → `source: "cache"`, and the server count is unchanged.
  - `bad_signature_falls_back`: signature from another key, no cache → `bundled`, `stale: true`.
  - `fetch_failure_uses_stale_verified_cache`:
    1. Seed the cache by writing a cache file with `fetched_at` 2 days old, a valid body and sig.
    2. The server returns 500.
    3. Expect `source: "cache"`, `stale: true`, and the seeded entry (Review Focus 2).
  - `tampered_cache_is_ignored`: a cache whose body was edited after signing, and the server is down → `bundled`.
  - `fresh_cache_skips_network`: a cache `fetched_at` now → `cache`, `stale: false`, and 0 requests.
- [ ] **Step 2: Run `cargo test --test plugins`.** Expected: FAIL (route missing).
- [ ] **Step 3: Implement** `source.rs`, `http.rs`, the config and flags, the `AppState` field and the route.
- [ ] **Step 4: Run `cargo test --test plugins && cargo test --lib plugins:: && cargo clippy --all-targets --locked -- -D warnings && cargo test --test architecture`.** Expected: PASS.
- [ ] **Step 5: Commit.** Message: `feat(plugins): fetch, verify and cache the catalog with a bundled fallback`

---

### Task 3: Skill install, uninstall and project install list

**Files:**
- Modify: `src/fs.rs`. Move `write_private` here from `src/github/mod.rs:3397` as `pub fn write_private(path: &Path, bytes: &[u8]) -> Result<(), ApiError>`. Name the temp file `<file_name>.tmp` in the same directory, so it isn't tied to `.json`. Keep the 0600, `create_new`, `sync_all` and rename steps. Update the github caller and move its unit test along with it.
- Modify: `src/plugins/source.rs` (cache writes switch to `crate::fs::write_private`)
- Create: `src/plugins/install.rs`
- Modify: `src/plugins/http.rs`. Add `installed`, `install` and `uninstall`.
- Modify: `src/http/mod.rs`. Add these routes:
  - `.route("/api/projects/{id}/plugins", get(plugins::installed))`
  - `.route("/api/projects/{id}/plugins/{plugin}", post(plugins::install).delete(plugins::uninstall))`
- Modify: `src/events.rs`. Add `pub const PLUGIN_INSTALLED: &str = "plugin.installed";` and `pub const PLUGIN_REMOVED: &str = "plugin.removed";`. The payload is `{ "projectId", "pluginId" }`, documented in the existing style.
- Test: `tests/plugins/plugins.rs` (extend), plus unit tests in `install.rs`

**Interfaces:**
- Consumes: `PluginCatalog::entry` (Task 2), `crate::http::project_dir(&state, id)`, and `state.events.emit`.
- Produces, in `src/plugins/install.rs`:
  - `pub const MAX_UNPACKED_BYTES: u64 = 5 * 1024 * 1024;`
  - `pub fn unpack_skill(tar_gz: &[u8], dest: &Path) -> Result<(), ApiError>`:
    - Unpack into a fresh temp dir that is a sibling of `dest` (`.<id>.partial-<rand>`).
    - Accept only regular files and directories. Reject symlinks, hardlinks and any other entry type.
    - Reject absolute paths and any `..` component.
    - Stop and reject once the running total of entry sizes passes `MAX_UNPACKED_BYTES`.
    - On success, rename the temp dir to `dest`. On any error, remove the temp dir.
    - Errors are `ApiError::badreq(..).with_reason("unsafe_skill")`.
  - `pub struct InstallRecord { pub id: String, pub installed_at: u64 }`, serialized camelCase (`installedAt`). The file `runtime_dir/plugins/projects/<project-id>/installs.json` holds `Vec<InstallRecord>`.
  - `pub async fn install(state: &AppState, project_id: &str, plugin_id: &str) -> Result<InstallRecord, ApiError>`. The order is:
    1. Look up the entry. An unknown id → `ApiError::enoent("no such plugin: {id}")`.
    2. Get `project_dir`.
    3. If the plugin is already in the install list, return the existing record (idempotent).
    4. If `.agents/skills/<id>/` exists, skip the download (Review Focus 4).
    5. Otherwise:
       - GET `skill.url`. A non-200 or a network error → `ApiError::new(ErrorCode::AgentErr, ..)`. If an error code fits better, pick it and record why in the report; don't add a new code.
       - Check sha256. A mismatch → `badreq` with reason `skill_hash_mismatch`, and nothing is written.
       - `unpack_skill` into `.agents/skills/<id>`, creating `.agents/skills` if needed.
    6. Append the record with `write_private`. If that fails and step 5 created the folder, remove the folder (rollback).
    7. Emit `PLUGIN_INSTALLED`.
  - `pub async fn uninstall(state: &AppState, project_id: &str, plugin_id: &str, remove_skill: bool) -> Result<(), ApiError>`:
    - Remove the record. If it was missing, that's still OK.
    - If `remove_skill`, delete `.agents/skills/<id>/` when it exists. Validate the id first with the Task 1 regex so the path can't escape.
    - Emit `PLUGIN_REMOVED`.
  - `pub async fn installed(state: &AppState, project_id: &str) -> Result<InstalledView, ApiError>`, where `InstalledView { installed: Vec<InstallRecord>, skill_folders: Vec<String> }` is serialized camelCase. `skill_folders` holds the catalog entry ids whose folder exists.
- HTTP handlers:
  - `installed`: `GET`, `Path(id)` → `Json<InstalledView>`.
  - `install`: `POST`, `Path((id, plugin))` → `Json<InstallRecord>`.
  - `uninstall`: `DELETE`, `Path((id, plugin))`, `Query` `{ removeSkill: Option<bool> }` (via `crate::http::query_or_badreq`) → `204`.
  - Every handler validates `plugin` with the id regex first, so a bad id → `BADREQ`.

- [ ] **Step 1: Write the failing tests.**
  - **Unit tests in `install.rs`.** Build tarballs in memory with `tar::Builder` and `flate2`:
    - a valid tree (`SKILL.md`, `refs/a.md`) unpacks
    - a symlink entry → `Err`, and `dest` doesn't exist
    - a hardlink → `Err`
    - the path `../x` → `Err`
    - `/etc/x` → `Err`. Write the raw header name bytes, since `tar::Builder` refuses absolute paths.
    - a file over 5 MB (sparse zeros, compresses small) → `Err`
    - the error leaves no `.partial` dir behind
  - **Integration tests in `tests/plugins/plugins.rs`.** Reuse the fake server from Task 2. It also serves `/v1/skills/<id>/<file>`, the catalog entry's `skill.url` points at it, and `sha256` is computed in the test. Create a project by writing a directory under `projects_dir` and registering it the way other module tests do; check `tests/settings/settings.rs` or `tests/github/github.rs` for the existing helper or route, and reuse it.
    - `install_writes_skill_and_record`: POST → 200 with `installedAt`. `SKILL.md` exists under `<project>/.agents/skills/resend/`. GET list → `installed[0].id == "resend"` and `skillFolders == ["resend"]`.
    - `install_is_idempotent`: a second POST → same `installedAt`, and the server's skill-download count is still 1.
    - `existing_folder_is_kept`: pre-create `.agents/skills/resend/SKILL.md` with "mine" → POST 200. The file still says "mine", and there were 0 skill downloads (Review Focus 4).
    - `hash_mismatch_writes_nothing`: wrong sha256 in the catalog → 400 `BADREQ` with reason `skill_hash_mismatch`. No `.agents/skills/resend`, and no installs record (Review Focus 3).
    - `unsafe_tarball_writes_nothing`: the served tarball has a symlink → 400 with reason `unsafe_skill`, and nothing is written.
    - `unknown_plugin_404`: POST `/plugins/nope` → 404 `ENOENT`.
    - `bad_plugin_id_400`: POST `/plugins/Bad!` (URL-encoded) → 400 `BADREQ`.
    - `uninstall_keeps_skill_by_default`: DELETE → 204. The list is empty, and the folder still exists.
    - `uninstall_remove_skill`: DELETE `?removeSkill=true` → 204, and the folder is gone.
    - `unknown_project_404`: GET `/api/projects/nope/plugins` → 404.
  - **Move `write_private`'s unit test to `src/fs.rs`,** and add a case for a non-`.json` target.
- [ ] **Step 2: Run `cargo test --test plugins && cargo test --lib plugins::`.** Expected: the new cases FAIL.
- [ ] **Step 3: Implement** the code above.
- [ ] **Step 4: Run `cargo test --test plugins && cargo test --test github && cargo test --lib && cargo clippy --all-targets --locked -- -D warnings && cargo fmt --check`.** Expected: PASS.
- [ ] **Step 5: Commit.** Message: `feat(plugins): install and remove plugin skills in a project`

---

### Task 4: Web — Plugins tab, cards and Connect dialog

**Files:**
- Modify: `web/src/core/types.ts`. Add hand-written mirrors:
  - `PluginCatalogEntry`: snake_case fields exactly as in the Rust/Worker types.
  - `PluginCatalogView { source: "remote"|"cache"|"bundled"; stale: boolean; entries: PluginCatalogEntry[] }`
  - `PluginInstallRecord { id: string; installedAt: number }`
  - `ProjectPlugins { installed: PluginInstallRecord[]; skillFolders: string[] }`
- Modify: `web/src/core/api.ts`. Add these methods, with `enc` on every path segment:
  - `pluginCatalog: () => json<PluginCatalogView>("GET", "/api/plugins/catalog")`
  - `projectPlugins: (projectId) => json<ProjectPlugins>("GET", \`/api/projects/${enc(projectId)}/plugins\`)`
  - `installPlugin: (projectId, pluginId) => json<PluginInstallRecord>("POST", …)`
  - `uninstallPlugin: (projectId, pluginId, removeSkill: boolean) => empty("DELETE", …, { query: { removeSkill } })`
- Create in `web/src/modules/plugins/`:
  - `index.ts`: `export const PluginsPanel = () => import("./PluginsPanel.vue");`
  - `queries.ts`
  - `PluginsPanel.vue`, `PluginCard.vue`, `ConnectDialog.vue`
  - `AGENTS.md`, `CLAUDE.md`
  - tests next to each file
- Modify: `web/src/router.ts`:
  - add `"plugins"` to `ProjectTab`
  - add the child route `{ path: "plugins", name: "project-plugins", component: PluginsPanel, props: (r) => ({ projectId: r.params.id as string }) }`
  - make `projectTabFromRoute` map `"project-plugins"` to `"plugins"`
- Modify: `web/src/lib/tabOrder.ts`. Add `"plugins"` to `DEFAULT_TAB_ORDER` before `"settings"`.
- Modify: `web/src/app/ProjectRail.vue`. Add `{ id: "plugins", label: "Plugins", icon: "i-hugeicons-puzzle" }` to `defaultTabs`. If that icon name doesn't exist in `@iconify-json/hugeicons`, pick the closest puzzle or plug icon and note it in the report.
- Modify: the existing tests that pin the tab list or order (`ProjectRail.test.ts`, `tabOrder` tests, `router` tests), only where they list every tab.

**Interfaces:**
- Consumes: the Task 2 and 3 routes through `useDaemon().api` (import from `@/infrastructure`).
- Produces, in `queries.ts` (TanStack Query, following `modules/review/queries.ts`):
  - `pluginKeys = { catalog: () => ["plugins","catalog"], project: (id: string) => ["plugins","project",id] }`
  - `usePluginCatalog()`
  - `useProjectPlugins(projectId: Ref<string> | string)`
  - `useInstallPlugin(projectId)` and `useUninstallPlugin(projectId)`. Both invalidate `pluginKeys.project(id)` on success.
- `PluginCard.vue`:
  - Props: `entry: PluginCatalogEntry`, `state: "available" | "installed" | "folder-only"`.
  - Emits: `connect`, `disconnect`.
  - Shows the logo `<img :src="entry.logo" alt="">`, the name, the summary and a category `UBadge`.
  - When `entry.partner?.referral_url` is set, it shows a `UBadge` with the text `Partner` and the line `entry.partner.disclosure`. Otherwise it shows neither.
  - The button reads **Connect** for `available`, **Connect to enable tools** for `folder-only`, and **Disconnect** for `installed`.
- `ConnectDialog.vue`:
  - Uses `UModal`. Props: `entry`, `open`, and `openUrl?: (url: string) => void`, defaulting to `(u) => window.open(u, "_blank", "noopener,noreferrer")`, the same test seam as `UpdateNotice.vue`.
  - Emits `confirm`, `update:open`.
  - Content, in order:
    1. the summary
    2. "Adds files to `.agents/skills/<id>/`"
    3. for entries with `mcp`, the line "Agent tools for this plugin arrive in a later update."
    4. the disclosure, when present
    5. the buttons: **Sign up with {name}** (only when `referral_url` is set; calls `openUrl(referral_url)`), **I already have an account** (skips signup), and **Connect** (emits `confirm`)
  - Show the install error message inline, and name the step in plain words. The API error `reason`s map to copy: `skill_hash_mismatch` → "The plugin download didn't match the catalog.", and `unsafe_skill` → "The plugin package contains files orso won't install." Anything else shows `errorMessage(e)` from `@orso/utils`.
- `PluginsPanel.vue`:
  - Prop: `projectId`. Loads the catalog and the project plugins.
  - Groups cards by category, in the order email, hosting, analytics, design.
  - When `stale` is true, shows a quiet notice: "Catalog may be out of date".
  - When `entries` is empty, shows: "No plugins yet. Partner plugins will appear here."
  - After a successful connect, shows "Connected — applies to new chats".
  - Disconnect asks with a `UModal`: "Also remove `.agents/skills/<id>/`? It's committed, so teammates may use it." with buttons **Keep files** and **Remove files**.
  - Installed records whose id isn't in the catalog get a plain row: the id, "No longer offered", and **Disconnect**.
  - Each card's `data-testid` is `plugin-card-<id>`.

- [ ] **Step 1: Write the failing tests** (vitest, happy-dom). Follow the `createFakeDaemon` and `queryPlugin()` patterns in `modules/github/store.test.ts` and `settings/AppSettingsPage.test.ts`.
  - **`PluginCard.test.ts`:**
    - with a `referral_url` → "Partner" and the disclosure text are rendered
    - with `partner: null` → neither is rendered
    - with `{ referral_url: null, disclosure: "x" }` → neither is rendered
    - the button label for each `state`
  - **`ConnectDialog.test.ts`:**
    - "Sign up with Resend" calls the injected `openUrl` with the referral URL
    - it isn't shown without a `referral_url`
    - "Connect" emits `confirm`
    - the MCP line is shown only when `entry.mcp` is set
  - **`PluginsPanel.test.ts`:**
    - an empty catalog → the empty-state text, and no error
    - a `stale: true` catalog → "Catalog may be out of date"
    - two entries in different categories → grouped in the stated order
    - connect calls `installPlugin(projectId, id)`, then "Connected — applies to new chats"
    - when install rejects with reason `skill_hash_mismatch` → the mapped copy is shown
    - `skillFolders: ["resend"]` with an empty `installed` → the card shows "Connect to enable tools"
    - disconnect, then "Keep files" → `uninstallPlugin(projectId, id, false)`
    - disconnect, then "Remove files" → `uninstallPlugin(projectId, id, true)`
    - an installed record whose id isn't in the catalog → a row with the id, the label "No longer offered" and a Disconnect button (spec Errors: plugin removed from catalog)
  - **Router and tab tests:** `projectTabFromRoute("project-plugins") === "plugins"`, and `"plugins"` is in `DEFAULT_TAB_ORDER` before `"settings"`.
- [ ] **Step 2: Run `pnpm -C web test -- modules/plugins`.** Expected: FAIL.
- [ ] **Step 3: Implement** the code above. The copy must match the strings above exactly.
- [ ] **Step 4: Run `pnpm -C web test && pnpm -C web build && pnpm -C web test src/architecture.test.ts`.** Expected: PASS.
- [ ] **Step 5: Commit.** Message: `feat(plugins): Plugins tab with partner disclosure and skill connect`

---

### Task 5: End-to-end spec

**Files:**
- Create: `e2e/fixtures/pluginsCatalogStub.ts`. A small Node HTTP server on `127.0.0.1:0`. It serves `/v1/catalog`, `/v1/catalog.sig` and `/v1/skills/resend/skill-1.0.0.tar.gz`. It signs the catalog with `node:crypto` (`generateKeyPairSync("ed25519")` per run, exporting the raw public key as base64 via JWK `x` → base64), and builds the skill entry's `sha256` from the fixture tarball `services/plugins-api/test/fixtures/skills/resend/skill-1.0.0.tar.gz`.
- Modify: `e2e/fixtures/daemon.ts` (`startorso`). Accept optional extra env and pass `ORSO_PLUGINS_CATALOG_URL` and `ORSO_PLUGINS_PUBLIC_KEY` to the daemon process. Keep the existing behaviour when they aren't given.
- Create: `e2e/specs/plugins/plugins.spec.ts`

**Interfaces:**
- Consumes: the Task 4 test ids (`workspace-tab-plugins` is assumed to follow the existing `workspace-tab-<id>` pattern; check `ProjectRail.vue`) and `plugin-card-resend`.

- [ ] **Step 1: Write the spec.**
  1. Start the stub and pass its env to the orso fixture. If the fixture can't take env per test, add a `plugins` option to the fixture following `github`'s pattern.
  2. Open `/p/<projectId>`, then click the Plugins tab.
  3. Expect `plugin-card-resend` to be visible with the text "Partner".
  4. Click Connect, then the dialog's Connect.
  5. Expect "Connected — applies to new chats".
  6. Expect the file `<projectDir>/.agents/skills/resend/SKILL.md` to exist (read it with `fs`).
- [ ] **Step 2: Run `just e2e` (or `pnpm -C e2e test -- specs/plugins`).** Expected: PASS. E2E isn't a must-pass check in `verification.md`. If the environment can't run Playwright, say so in the report with the error, and don't weaken the spec.
- [ ] **Step 3: Commit.** Message: `test(e2e): connect a partner plugin from the Plugins tab`

---

## After this plan

- **Plan 3 (spec slices 3–4):**
  - MCP key collection and secrets under `runtime_dir/plugins/secrets/`
  - `session_mcp_servers` and ACP `session/new` wiring, with log redaction
  - the index skill `orso-plugins/SKILL.md`
  - `orso ctl suggest-plugin`
  - `PartnerCard` in chat
  - refreshing `bundled-catalog.json` from the live Worker at release time
- **Human:** when the production key and Worker are live, set the release build's `ORSO_PLUGINS_CATALOG_URL` (compile-time env) so shipped apps fetch the live catalog.

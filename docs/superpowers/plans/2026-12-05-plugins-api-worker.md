# Partner Plugins — Plan 1: `plugins-api` Worker

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A Cloudflare Worker at `services/plugins-api/` that serves the signed partner-plugin catalog and skill tarballs. The catalog is hard-coded in source, then validated and signed in CI.

**Architecture:**
- A build script (Node 24, run as plain `.ts` through Node's built-in type stripping) validates `src/catalog.ts` against the tarballs in `skills/`.
- It serialises the catalog to JSON bytes once, signs those bytes with ed25519, and writes them into `src/generated/signed.ts`.
- The Worker only serves those bytes. Tarballs are Worker static assets behind a route the Worker owns (`run_worker_first`).
- There's no database.

**Tech Stack:** Cloudflare Workers, wrangler 4.149.0, TypeScript, Node 24 (`node:crypto`, `node:test`), vitest with `@cloudflare/vitest-pool-workers`, GitHub Actions.

**Spec:** `docs/superpowers/specs/2026-12-05-partner-plugins-design.md` (sections "Catalog" and "Backend"). Plan 2 (the app side, slices 1–4) comes after this one.

## Global Constraints

- Routes: `GET /v1/catalog`, `GET /v1/catalog.sig`, `GET /v1/skills/:id/:file`. Anything else returns `404`.
- `/v1/catalog`: `Content-Type: application/json`, `Cache-Control: public, max-age=3600`.
- `id` must match `^[a-z0-9-]{1,40}$`.
- `category` must be one of `email` | `hosting` | `analytics` | `design`.
- `mcp.transport` must be `stdio` | `http`.
  - stdio `package` must be an exact pinned version `name@x.y.z`. Reject `@latest`, ranges and tags.
  - `http` entries have a `url` and no `package`.
- `referral_url: null`, or `partner: null`, means featured only.
- Skill tarballs: the total unpacked size limit is 5 MB. CI checks the compressed file is ≤ 5 MB. The app (Plan 2) enforces the unpacked limit.
- Signing key: GitHub Actions secret `PLUGINS_CATALOG_SIGNING_KEY` (PKCS#8 PEM). The Worker never holds the private key.
- The Worker is separate from `site/`, with its own `wrangler.toml`, `AGENTS.md`, CODEOWNERS line and `deploy-plugins-api.yml`.
- The Worker must serve the signed bytes exactly as written. It never parses and re-serialises them.

## Decisions this plan adds (not in the spec)

- **Top-level wire shape:** `{ "schema": 1, "generated_at": "<ISO-8601>", "entries": CatalogEntry[] }`.
- **Signature format:** `/v1/catalog.sig` returns the base64 ed25519 signature as `text/plain`.
- **Public key file:** `services/plugins-api/catalog-public-key.txt` holds the raw 32-byte public key, base64, one line. Plan 2 compiles this into the app.
- **Skill references in source:** `catalog.ts` lists `skill: { file, sha256 }`. The build turns that into `skill.url = ${PLUGINS_API_ORIGIN}/v1/skills/<id>/<file>`. `PLUGINS_API_ORIGIN` is a GitHub Actions variable.
- **The catalog starts empty (`[]`).** Real entries need your affiliate referral URLs and written skills. Each one is added in its own PR using the spec's "Changing partners" flow, after this plan.
- **Generated files** (`generated/`, `src/generated/`) are gitignored. `generated/catalog.json` and `generated/catalog.json.sig` are the files Plan 2 bundles into the app.

## Review Focus

1. **Bytes served differ from bytes signed.** For example, a later change makes the Worker `JSON.parse` and re-stringify the catalog. Every app would then reject the catalog. → Task 3 checks byte-for-byte equality against `generated/catalog.json`.
2. **Signing with a key whose public half doesn't match the committed public key.** The app could never verify anything signed that way. → Task 2: the CLI refuses to sign.
3. **CI deploys with the signing key or origin missing,** producing an unsigned catalog or one with `undefined` URLs. → Task 2: the CLI exits non-zero with a named error.
4. **Encoded traversal on the skills route** (`/v1/skills/%2e%2e/x.tar.gz`, `/v1/skills/a/..%2f..%2fwrangler.toml`). These must return 404, never another file. → Task 3.
5. **An empty catalog** (the starting state) must still build, sign and serve a valid document with `entries: []`. → Tasks 2 and 3.

---

### Task 1: Scaffold the Worker and validate the catalog source

**Files:**
- Create: `services/plugins-api/package.json`, `tsconfig.json`, `.gitignore`, `skills/.gitkeep`
- Create: `services/plugins-api/src/catalog-types.ts`
- Create: `services/plugins-api/src/catalog.ts`
- Create: `services/plugins-api/scripts/validate.ts`
- Test: `services/plugins-api/scripts/validate.test.ts`, plus fixtures in `services/plugins-api/test/fixtures/skills/resend/skill-1.0.0.tar.gz` (a small real gzip tarball containing `SKILL.md`)

**Interfaces:**
- Produces, in `src/catalog-types.ts`:
  - `type Category = "email" | "hosting" | "analytics" | "design"`
  - `type McpSpec = { transport: "stdio"; package: string; env: EnvVar[] } | { transport: "http"; url: string; env: EnvVar[] }`
  - `type EnvVar = { name: string; label: string; secret: boolean }`
  - `type Partner = { referral_url: string | null; disclosure: string } | null`
  - `type SourceEntry = { id; name; category: Category; summary; when_to_suggest; logo; partner: Partner; skill: { file: string; sha256: string }; mcp?: McpSpec; min_app_version: string }`. Every unlisted field is `string`.
  - `type CatalogEntry = Omit<SourceEntry, "skill"> & { skill: { url: string; sha256: string } }`
  - `type CatalogDocument = { schema: 1; generated_at: string; entries: CatalogEntry[] }`
- Produces, in `src/catalog.ts`: `export const catalog: SourceEntry[] = []`
- Produces, in `scripts/validate.ts`: `validateCatalog(entries: SourceEntry[], skillsDir: string): string[]`. It returns human-readable errors, one per problem, each prefixed with the entry id. An empty array means valid.

`package.json` settings:
- `"type": "module"`, `"private": true`, `"engines": { "node": ">=24" }`
- Scripts:
  - `"test": "node --test 'scripts/**/*.test.ts' && vitest run"`
  - `"check": "node scripts/build-catalog.ts --check"`
  - `"build": "node scripts/build-catalog.ts"`
  - `"keygen": "node scripts/keygen.ts"`
  - `"deploy": "wrangler deploy"`
- Dev dependencies: `wrangler@4.149.0`, `vitest`, `@cloudflare/vitest-pool-workers`, `@cloudflare/workers-types`, `typescript`, `@types/node`. Use `npm` (as `site/` does), which creates `package-lock.json`.

`tsconfig.json`: `"allowImportingTsExtensions": true`, `"noEmit": true`, `"erasableSyntaxOnly": true`. Relative imports use `.ts` extensions.

- [ ] **Step 1: Write the failing tests** in `scripts/validate.test.ts` with `node:test` and `node:assert/strict`. Use a valid fixture entry (`id: "resend"`, `skill.file: "skill-1.0.0.tar.gz"`, with the correct sha256 of the fixture tarball) and mutate a copy for each case:
  - `valid entry → []`
  - `id "Resend!" → error contains "id"`
  - `id of 41 chars → error`
  - `category "payments" → error contains "category"`
  - `stdio package "resend-mcp@latest" → error contains "pinned"`. Also check `"resend-mcp@^1.4.2"` and `"resend-mcp"` are rejected, and that `"@scope/pkg@1.4.2"` and `"resend-mcp@1.4.2-beta.1"` are accepted.
  - `http transport without url, or with an http:// url → error`
  - `partner.referral_url "http://…" → error contains "https"`
  - `referral_url set with empty disclosure → error contains "disclosure"`
  - `partner null → []`
  - `skill.file missing from skills/<id>/ → error contains "not found"`
  - `sha256 mismatch → error contains "sha256"`
  - `skill.file "../x.tar.gz", or one not ending ".tar.gz" → error`
  - `tarball > 5 MB → error contains "5 MB"`. Generate a temporary file in `os.tmpdir()`; don't commit a large fixture.
  - `duplicate ids → error contains "duplicate"`
  - `min_app_version "1.2" → error`
  - `env name "resend_key" → error`. Env names must match `^[A-Z][A-Z0-9_]*$`.

- [ ] **Step 2: Run `npm --prefix services/plugins-api ci && node --test 'services/plugins-api/scripts/**/*.test.ts'`.** Expected: FAIL (`validate.ts` not found).

- [ ] **Step 3: Write the types, the empty `catalog.ts`, and `validateCatalog`** in the files above.
  - Package regex: `^(@[a-z0-9][a-z0-9._~-]*\/)?[a-z0-9][a-z0-9._~-]*@\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$`
  - File regex: `^[A-Za-z0-9._-]+\.tar\.gz$` with no `..`
  - Hash files with `node:crypto` `createHash("sha256")`.

- [ ] **Step 4: Run the tests again.** Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add services/plugins-api
git commit -m "feat(plugins-api): catalog types and source validation"
```

---

### Task 2: Build, sign and keygen CLI

**Files:**
- Create: `services/plugins-api/scripts/sign.ts`, `scripts/build-catalog.ts`, `scripts/keygen.ts`
- Create: `services/plugins-api/catalog-public-key.txt` (the production public key; see Step 6)
- Create: `services/plugins-api/test/fixtures/test-key.pem` and `test/fixtures/test-public-key.txt`. This is a test-only keypair, committed, and the file says so in a header comment line, which the PEM parser skips.
- Create: `services/plugins-api/test/fixtures/catalog.ts`, which exports `catalog: SourceEntry[]` with the one `resend` fixture entry from Task 1.
- Test: `services/plugins-api/scripts/sign.test.ts`, `scripts/build-catalog.test.ts`

**Interfaces:**
- Consumes: `SourceEntry`, `CatalogDocument`, `validateCatalog` from Task 1.
- Produces, in `scripts/sign.ts`:
  - `signBytes(bytes: Uint8Array, privateKeyPem: string): string`, returning base64
  - `verifyBytes(bytes: Uint8Array, signatureB64: string, publicKeyRawB64: string): boolean`
  - `publicKeyRawB64(privateKeyPem: string): string`
- Produces, in `scripts/build-catalog.ts`:
  - `buildDocument(entries: SourceEntry[], origin: string, generatedAt: string): string`. It returns the exact JSON text that gets signed, `JSON.stringify(doc)` with no whitespace.
  - CLI: `node scripts/build-catalog.ts [--check] [--source <file.ts>] [--skills-dir <dir>] [--public-key-file <file>] [--out <dir>]`
    - Defaults: `src/catalog.ts`, `skills`, `catalog-public-key.txt`, and `.`
    - Reads env `PLUGINS_CATALOG_SIGNING_KEY` and `PLUGINS_API_ORIGIN`.
  - The CLI writes `<out>/generated/catalog.json`, `<out>/generated/catalog.json.sig` and `<out>/src/generated/signed.ts`.
  - `signed.ts` exports `CATALOG_JSON: string` and `CATALOG_SIG: string`.
  - Task 3's Worker imports `src/generated/signed.ts`.

- [ ] **Step 1: Write the failing tests.**
  - **`sign.test.ts`:**
    - signing then verifying with the test fixture keys → `true`
    - flipping one byte of the data → `false`
    - a wrong public key → `false`
    - `publicKeyRawB64(test-key.pem)` equals `test-public-key.txt` (trimmed)
  - **`build-catalog.test.ts`:** spawn the CLI with `node:child_process` `spawnSync(process.execPath, [...])` into a `mkdtemp` out dir. Check:
    - **Fixture catalog + test key + origin `https://p.example`** → exit 0.
      - `catalog.json` parses to `schema: 1` and one entry with `skill.url === "https://p.example/v1/skills/resend/skill-1.0.0.tar.gz"`.
      - `verifyBytes(readFile(catalog.json), readFile(sig), testPub)` is `true`.
      - The `CATALOG_JSON` text in `signed.ts` is byte-identical to `catalog.json`. Import the generated module dynamically to check.
    - **Empty source (`src/catalog.ts`)** → exit 0, `entries: []`, and the signature verifies. (Review Focus 5.)
    - **`PLUGINS_CATALOG_SIGNING_KEY` unset** → non-zero exit, stderr contains `PLUGINS_CATALOG_SIGNING_KEY`, and no files are written. (Review Focus 3.)
    - **`PLUGINS_API_ORIGIN` unset, or not `https://`** → non-zero exit, stderr names it. `http://localhost…` is allowed for tests.
    - **Key whose public half ≠ `--public-key-file`** → non-zero exit, stderr contains `public key mismatch`. (Review Focus 2.)
    - **`--check` with no env set, on the fixture source** → exit 0 and nothing written.
    - **`--check` on a source with an invalid entry** → non-zero exit, with the `validateCatalog` errors printed one per line.
    - **`buildDocument` output** has no newline or indentation, and `generated_at` is the value passed in.

- [ ] **Step 2: Run `node --test 'services/plugins-api/scripts/**/*.test.ts'`.** Expected: FAIL (modules missing).

- [ ] **Step 3: Write `sign.ts`** with `node:crypto`:
  - `sign(null, bytes, createPrivateKey(pem))`
  - verify with `createPublicKey({ key: { kty: "OKP", crv: "Ed25519", x: base64url(raw) }, format: "jwk" })`
  - get the raw public key from `createPublicKey(priv).export({ format: "jwk" }).x`

- [ ] **Step 4: Write `build-catalog.ts`.** Order of operations:
  1. Parse the args.
  2. Dynamically `import()` the source module.
  3. `validateCatalog`. On errors, print them and exit 1.
  4. If `--check`, exit 0.
  5. Check the env vars.
  6. Check that the key matches the public key file.
  7. `buildDocument` with `new Date().toISOString()`.
  8. Sign.
  9. Write all three files.

  Write `signed.ts` with `JSON.stringify(text)` for each export, so the string literal round-trips exactly. Also write `keygen.ts`: generate an ed25519 keypair, print the PKCS#8 PEM to stdout, and print the raw base64 public key to stderr labelled `public key:`.

- [ ] **Step 5: Run the tests again.** Expected: PASS.

- [ ] **Step 6: Create the production key — human step.** Ask your human partner to:
  1. Run `npm --prefix services/plugins-api run keygen > /tmp/orso-catalog-key.pem`.
  2. Save the PEM as the repo secret `PLUGINS_CATALOG_SIGNING_KEY`.
  3. Delete `/tmp/orso-catalog-key.pem`.
  4. Paste the printed public key into `catalog-public-key.txt`.

  Never commit the private key, or print it into the session. Until the public key file exists, commit it containing the line `REPLACE_WITH_PRODUCTION_PUBLIC_KEY`. Signing then fails with `public key mismatch`, which is the intended block on deploying.

- [ ] **Step 7: Commit**

```bash
git add services/plugins-api
git commit -m "feat(plugins-api): validate, sign and build the catalog"
```

---

### Task 3: Worker routes

**Files:**
- Create: `services/plugins-api/wrangler.toml`, `wrangler.test.toml`, `vitest.config.ts`, `test/global-setup.ts`
- Create: `services/plugins-api/src/index.ts`
- Test: `services/plugins-api/test/worker.test.ts`

**Interfaces:**
- Consumes: `CATALOG_JSON` and `CATALOG_SIG` from `src/generated/signed.ts` (Task 2), and `verifyBytes` from `scripts/sign.ts`.
- Produces: `export default { fetch(request: Request, env: { ASSETS: Fetcher }): Promise<Response> }`.

`wrangler.toml`:

```toml
name = "orso-plugins-api"
main = "src/index.ts"
compatibility_date = "2026-09-01"
workers_dev = true

[assets]
directory = "./skills"
binding = "ASSETS"
run_worker_first = true
```

`wrangler.test.toml` is the same file, except `directory = "./test/fixtures/skills"`.

`vitest.config.ts`:
- Uses `defineWorkersConfig` with `poolOptions.workers.wrangler.configPath = "./wrangler.test.toml"`.
- `globalSetup: "./test/global-setup.ts"` runs the Task 2 CLI with:
  - `--source test/fixtures/catalog.ts`
  - `--skills-dir test/fixtures/skills`
  - `--public-key-file test/fixtures/test-public-key.txt`
  - env `PLUGINS_CATALOG_SIGNING_KEY` set to the contents of `test-key.pem`
  - env `PLUGINS_API_ORIGIN=https://p.example`

  This means `src/generated/signed.ts` exists before the Worker builds.

- [ ] **Step 1: Write the failing tests** in `test/worker.test.ts`, using `SELF.fetch` from `cloudflare:test`.
  - **`GET /v1/catalog`:**
    - returns 200
    - `content-type` starts with `application/json`
    - `cache-control === "public, max-age=3600"`
    - the body text `===` the global setup's `generated/catalog.json`. Pass the text through `provide`/`inject`. (Review Focus 1.)
  - **`GET /v1/catalog.sig`:**
    - returns 200 with `text/plain`
    - `verifyBytes(catalogBody, sigBody, testPub)` is `true`
  - **`GET /v1/skills/resend/skill-1.0.0.tar.gz`:**
    - returns 200 with `content-type: application/gzip`
    - its sha256 equals the fixture entry's `sha256`
  - **Skills route, 404 cases:**
    - unknown file in a known id
    - unknown id
    - `/v1/skills/RESEND/skill-1.0.0.tar.gz`
    - `/v1/skills/resend/SKILL.md`, which isn't `.tar.gz`
    - `/v1/skills/%2e%2e/skill-1.0.0.tar.gz`
    - `/v1/skills/resend/..%2f..%2fwrangler.toml`
    - `/v1/skills/resend/.gitkeep`

    (Review Focus 4.)
  - **Other 404s:**
    - `GET /`
    - `GET /v1/catalog/`
    - `GET /v1`
    - `POST /v1/catalog`
  - **`HEAD /v1/catalog`** → 200 with no body.

- [ ] **Step 2: Run `npm --prefix services/plugins-api test`.** Expected: the Worker tests FAIL (`src/index.ts` missing). The Task 1–2 tests still pass.

- [ ] **Step 3: Write `src/index.ts`.**
  - Match `new URL(request.url).pathname` exactly.
  - Only `GET`/`HEAD` reach a route.
  - For skills, match `^/v1/skills/([a-z0-9-]{1,40})/([A-Za-z0-9._-]+\.tar\.gz)$`, reject any `..`, then call `env.ASSETS.fetch(new Request(\`https://assets.local/${id}/${file}\`))`.
    - Pass a non-200 asset response through as 404.
    - On success, return a new response with `content-type: application/gzip` and `cache-control: public, max-age=31536000, immutable`.
  - Return `CATALOG_JSON` and `CATALOG_SIG` as-is. Don't parse them.

- [ ] **Step 4: Run `npm --prefix services/plugins-api test`.** Expected: PASS. Then, with `src/generated/signed.ts` still in place from the test run's global setup, run `npx --prefix services/plugins-api wrangler deploy --dry-run --config services/plugins-api/wrangler.toml`. Expected: the bundle builds with no errors.

- [ ] **Step 5: Commit**

```bash
git add services/plugins-api
git commit -m "feat(plugins-api): serve the signed catalog and skill tarballs"
```

---

### Task 4: CI, deploy workflow, ownership and docs

**Files:**
- Create: `.github/workflows/deploy-plugins-api.yml`
- Create: `services/plugins-api/AGENTS.md`
- Modify: `.github/workflows/ci.yml` (add a `plugins-api` job after the `package` job, around line 179)
- Modify: `.github/CODEOWNERS` (add `/services/plugins-api/  @Blaise1030` under the "Sites & onboarding" group, near line 82)
- Modify: `justfile` `test` recipe (add `npm --prefix services/plugins-api ci` and `npm --prefix services/plugins-api test`)
- Modify: `docs/conventions/verification.md` (add the row `| Plugins API Worker tests | npm --prefix services/plugins-api test | yes |` and add the `npm --prefix services/plugins-api ci` prerequisite)

**Interfaces:**
- Consumes: the `npm` scripts `test`, `check`, `build` and `deploy` from Tasks 1–3.

**The CI job** copies the shape of the `package` job:
- `working-directory: services/plugins-api`, Node 24, npm cache on its lockfile
- runs `npm ci`, then `npm test`, then `npm run check`

**`deploy-plugins-api.yml`:**
- **Triggers:**
  - `push` to `main` with paths `services/plugins-api/**` and the workflow file
  - `workflow_dispatch`
- **Concurrency:** group `deploy-plugins-api`, `cancel-in-progress: false`. Don't cancel a deploy halfway.
- **Permissions:** `contents: read`
- **Steps:**
  1. checkout
  2. setup-node 24
  3. `npm ci`
  4. `npm test`
  5. `npm run build`, with env:
     - `PLUGINS_CATALOG_SIGNING_KEY: ${{ secrets.PLUGINS_CATALOG_SIGNING_KEY }}`
     - `PLUGINS_API_ORIGIN: ${{ vars.PLUGINS_API_ORIGIN }}`
  6. `cloudflare/wrangler-action@v3`, with `wranglerVersion: "4.149.0"`, `workingDirectory: services/plugins-api`, `command: deploy`, and the same `CLOUDFLARE_API_TOKEN`/`CLOUDFLARE_ACCOUNT_ID` secrets as `deploy-site.yml`
  7. Upload `services/plugins-api/generated/` as a workflow artifact named `plugins-catalog`, kept 90 days. Plan 2's release build can use it as the bundled fallback.
- **Header comment:** list the one-time setup, in the same style as `deploy-site.yml`'s header:
  - secrets: `PLUGINS_CATALOG_SIGNING_KEY`, `CLOUDFLARE_API_TOKEN`, `CLOUDFLARE_ACCOUNT_ID`
  - variable: `PLUGINS_API_ORIGIN`, the Worker's `https://orso-plugins-api.<subdomain>.workers.dev` or a custom domain

**`AGENTS.md`** (short) covers:
- what the Worker serves
- that `src/catalog.ts` is the only place partners are defined
- how to add a partner:
  1. add `skills/<id>/<file>.tar.gz`
  2. add the entry with its `sha256` (`shasum -a 256`)
  3. `npm run check`
  4. open a PR
- never edit `src/generated/` or `generated/`
- never re-serialise the catalog in the Worker
- the private key exists only as a GitHub secret

- [ ] **Step 1: Write the CI job, the deploy workflow, `AGENTS.md`, CODEOWNERS, the justfile and `verification.md` changes** as specified above.

- [ ] **Step 2: Lint the workflows.** Run `npx --yes @action-validator/cli .github/workflows/deploy-plugins-api.yml && npx --yes @action-validator/cli .github/workflows/ci.yml`. Expected: no errors. If the validator can't run offline, run `python3 -c "import yaml,sys;[yaml.safe_load(open(f)) for f in sys.argv[1:]]" .github/workflows/deploy-plugins-api.yml .github/workflows/ci.yml` instead, and say that only the YAML syntax was checked.

- [ ] **Step 3: Run the Worker's checks.** Run `npm --prefix services/plugins-api ci && npm --prefix services/plugins-api test && npm --prefix services/plugins-api run check`. Expected: all pass, and `check` prints nothing and exits 0 on the empty catalog.

- [ ] **Step 4: Commit**

```bash
git add .github/workflows/deploy-plugins-api.yml .github/workflows/ci.yml .github/CODEOWNERS justfile docs/conventions/verification.md services/plugins-api/AGENTS.md
git commit -m "ci(plugins-api): test on PRs and deploy the signed catalog from main"
```

---

## After this plan

- **Human, one-time setup:**
  - Create the key (Task 2, Step 6).
  - Set `PLUGINS_API_ORIGIN`.
  - Run the deploy workflow once.
  - Check that `GET $PLUGINS_API_ORIGIN/v1/catalog` returns `entries: []`.
- **First partners:** one PR per partner, following `services/plugins-api/AGENTS.md`. These need your referral URLs and skill content.
- **Plan 2 (app):**
  - compile in `catalog-public-key.txt`
  - fetch `/v1/catalog` and `/v1/catalog.sig`
  - bundle the `plugins-catalog` artifact as the fallback
  - then the rest of spec slices 1–4

# services/plugins-api

Standalone Cloudflare Worker (`orso-plugins-api`, npm, Node 24.2+). It serves the signed partner-plugin
catalog (`/v1/catalog`, `/v1/catalog.sig`) and the partners' skill tarballs. Deployed by
`.github/workflows/deploy-plugins-api.yml` on merge to `main`.

## Rules
- `src/catalog.ts` is the only place partners are defined. First-party plugins the app also bundles
  (`contact-form`) are mirrored in `src/plugins/bundled-catalog.json` and `src/plugins/bundled-skills/`
  at the repo root: change both together, tarball and `sha256` included.
- Never edit `src/generated/` or `generated/`. `npm run build` writes them. `npm test` never does:
  it builds the fixture catalog into a temp folder (`test/test-build-dir.ts`).
- `types/generated/signed.d.ts` types `src/generated/signed.ts` for `npm run typecheck`. Keep the two
  in step if the build output changes.
- Never re-serialise the catalog in the Worker. It serves the exact signed bytes.
- The private signing key exists only as the GitHub secret `PLUGINS_CATALOG_SIGNING_KEY`. Never
  write it to a file, a log or a PR.
- `catalog-public-key.txt` is set once. Shipped apps compile it in, so replacing it breaks catalog
  verification in every installed app. Never re-run `keygen` to "fix" a `public key mismatch`: set
  the secret to the private half of the committed key instead. Change the key only through a
  planned rotation shipped with an app release.
- A new skill version gets a new tarball file name (e.g. `skill-1.1.0.tar.gz`). Tarballs are served
  `immutable` for a year, so never replace a tarball in place.
- `logo` is a `data:image/` URI, never a URL: a remote logo would let a partner see who opens the
  Plugins page.

## Add a partner
1. Add `skills/<id>/<file>.tar.gz`.
2. Add the entry to `src/catalog.ts` with its `sha256` (`shasum -a 256 skills/<id>/<file>.tar.gz`).
3. Run `npm run check` (validates only, needs no env) and `npm run typecheck`.
4. Open a PR. CI runs `npm test`, `npm run typecheck`, `npm run check` and a `wrangler deploy --dry-run`.

## Commands
- `npm test` runs the script tests and the Worker tests.
- `npm run typecheck` type-checks everything, `src/catalog.ts` included (the build only strips types).
- `npm run build` validates and signs. Needs `PLUGINS_CATALOG_SIGNING_KEY` and `PLUGINS_API_ORIGIN`
  (an origin only: no path, query or hash).
- `npm run deploy` runs `build` then `wrangler deploy`, so it never ships a stale or test build.
- `npm run keygen` creates a key pair, once, before the first deploy. Put the public half in
  `catalog-public-key.txt` and the private half in the GitHub secret. Until then `build` fails with
  `public key mismatch`.

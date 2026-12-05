# services/plugins-api

Standalone Cloudflare Worker (`orso-plugins-api`, npm, Node 24). It serves the signed partner-plugin
catalog (`/v1/catalog`, `/v1/catalog.sig`) and the partners' skill tarballs. Deployed by
`.github/workflows/deploy-plugins-api.yml` on merge to `main`.

## Rules
- `src/catalog.ts` is the only place partners are defined.
- Never edit `src/generated/` or `generated/`. `npm run build` writes them.
- Never re-serialise the catalog in the Worker. It serves the exact signed bytes.
- The private signing key exists only as the GitHub secret `PLUGINS_CATALOG_SIGNING_KEY`. Never
  write it to a file, a log or a PR.

## Add a partner
1. Add `skills/<id>/<file>.tar.gz`.
2. Add the entry to `src/catalog.ts` with its `sha256` (`shasum -a 256 skills/<id>/<file>.tar.gz`).
3. Run `npm run check` (validates only, needs no env).
4. Open a PR. CI runs `npm test` and `npm run check`.

## Commands
- `npm test` runs the script tests and the Worker tests.
- `npm run build` validates and signs. Needs `PLUGINS_CATALOG_SIGNING_KEY` and `PLUGINS_API_ORIGIN`.
- `npm run keygen` creates a key pair. Put the public half in `catalog-public-key.txt` and the
  private half in the GitHub secret. Until then `build` fails with `public key mismatch`.

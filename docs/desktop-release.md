# Desktop app

The Mac app is the Go daemon (`wails/`) with a Wails window around it, run in one process
(`wails/main.go`). Bundle identifier `io.github.blaise1030.orso`, icon `wails/build/icon.icns`
(its source is `wails/build/app-icon.svg`, written by `web/scripts/gen-icons.mjs`), one DMG per
architecture. Release builds are signed with a Developer ID certificate and notarized; local builds are
ad-hoc signed.

- Run it: `just wails`. Bundle `orso.app`, a DMG and an update zip: `just wails-build` (this Mac's
  architecture) or `just wails-build x86_64-apple-darwin`. Output:
  `target/wails/<target>/orso.app`, `orso-v<version>-<target>.dmg` and `orso-<target>.app.zip`, with the
  version from `package.json`.
- The script (`wails/scripts/bundle.sh`) builds the web app, embeds it with
  `go generate ./static`, builds with `-tags desktop,production` and
  `-X github.com/Blaise1030/orso/wails/platform.Version=<version>` (the one version the app,
  `/api/health` and agents' `clientInfo` report), writes `Info.plist`, signs, and puts the app in a copy of
  `wails/build/dmg/template.dmg`, which holds the install window's look (change `background.html`, then run
  `wails/scripts/dmg-layout.sh`). It needs Go, Node with pnpm and Xcode's command line tools; the
  `wails` CLI is not used.
- Launched from Finder, the app adds Homebrew and the system folders to `PATH`, and takes a free port when `127.0.0.1:7800` is in use.
- **Self-updating.** The app looks for the newest release at start and once a day, downloads its update zip
  and offers **Restart to update** (`wails/updates/AGENTS.md`). When it can't replace itself, such as a local
  build or an app opened from the DMG, it links the new DMG. A broken updater can't be fixed by an update, so run
  `wails/scripts/update-check.sh`, a real update, before a release that changes it.
- **Stopping a bad release.** Mark it as a pre-release on GitHub. Apps that haven't downloaded it stop being offered
  it. Apps showing **Restart to update** can still install it until they are quit. Apps already on it stay there:
  release a fix with a higher version. If the bad release broke the updater, people must install the fix by hand.
- **Update zip.** `orso-<target>.app.zip` is the file the self-updater downloads. It holds only `orso.app`.
  In a release, the app inside is signed, notarized and stapled.
  `.github/scripts/check-update-zip.sh` checks each zip in the release workflow: its checksum, its contents,
  Orso's signature (the same rule the app uses, read from `wails/updates/genuine.go`), the stapled ticket,
  the version, the chip and that it names the oldest macOS it opens on. If a check fails, the build fails and nothing is attached to the release.
  Its test, `check-update-zip.test.sh`, needs a Mac; `ci.yml` runs it.
- **Testing updates.** Two overrides for `bundle.sh`, for local builds only: `BUNDLE_VERSION` replaces the
  version from `package.json`. `SKIP_NOTARIZE=1` signs with `SIGN_IDENTITY` but does not notarize or staple,
  so the `NOTARY_*` variables are not needed.
- **Signing.** With `SIGN_IDENTITY`, `NOTARY_KEY`, `NOTARY_KEY_ID` and `NOTARY_ISSUER` set (see the top of
  `bundle.sh`), the script signs with the hardened runtime, has Apple notarize the DMG and staples the ticket
  to the DMG and the app.
  CI sets them from repository secrets, and fails without them:
  `MACOS_CERT_P12` (base64 of the Developer ID Application certificate and its private key),
  `MACOS_CERT_PASSWORD`, `NOTARY_KEY_P8` (the App Store Connect API key file's text), `NOTARY_KEY_ID` and
  `NOTARY_ISSUER`. The certificate expires on 2028-01-22: create a new one and replace the first two before then.
  To try signing without touching a release, run the workflow by hand with **attach** off.
- It has no native webview snapshot, so review screenshots in the app are taken the same way as
  in a browser.
- Releases ship it. `.github/workflows/desktop-release.yml` (called by `release.yml`; run it
  by hand to backfill a release) runs `.github/scripts/release-dmg.sh`, which builds
  `orso-v<version>-<target>.dmg` for Apple Silicon and Intel plus a versionless
  `orso-<target>.dmg` alias that the site's `releases/latest/download` links and the app's
  update check link, and `orso-<target>.app.zip`. Each has a `.sha256`. The job
  runs `go vet` and `go test` on Apple Silicon and cross-compiles the Intel build. `release.yml`
  publishes nothing until both architectures build, so a Mac job that fails or never gets a runner holds the release: choose
  **Re-run failed jobs** on that run.
- **Nightly.** `.github/workflows/nightly.yml` builds `main` every night as the `nightly` pre-release
  (`<next patch>-nightly.<date>`), the CLI and the signed Mac app. It is skipped when `main` hasn't changed or its
  `CI passed` check isn't green. Only one is kept. Stable installs are never offered it, and a nightly doesn't
  update itself. The Mac app is **orso nightly** (`io.github.blaise1030.orso.nightly`, purple icon
  `wails/build/icon-nightly.icns`), so it sits beside the stable one, but both use the same projects and settings.
- The CLI tarballs (`release.yml`, `.github/scripts/release-cli.sh`) are the same Go daemon,
  `wails/cmd/orso`, cross-built for macOS and Linux with `CGO_ENABLED=0`.
- No release dry run exists: `.github/scripts/release-check.sh` builds every asset locally and
  checks the names, checksums, DMG `Info.plist`, update zip, `install.sh`, the Homebrew formula and the
  workflows.

